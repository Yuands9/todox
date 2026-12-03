package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework Carbon -framework ApplicationServices -framework UserNotifications -framework Security -framework Quartz -framework Vision -framework ImageIO -framework UniformTypeIdentifiers -framework ServiceManagement
#include <stdlib.h>
#include "mac_darwin.h"
char *TXRecognize(void *bytes, size_t length);
*/
import "C"

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unsafe"

	"todox/internal/desktop"
	"todox/internal/organize"
	"todox/internal/todo"
)

var buildChannel string

var db *todo.Store
var settingsLock sync.Mutex
var macContext = context.Background()
var requestGate sync.RWMutex
var restoreLock sync.Mutex
var dataChanges sync.RWMutex
var preparedRestore *todo.Restore
var restorePath string
var backupChange = make(chan struct{}, 1)

// The native editor owns one AI draft at a time. Register before dispatching
// the worker so closing the window can cancel even a request still in the queue.
var draftAI struct {
	sync.Mutex
	id     int64
	ctx    context.Context
	cancel context.CancelFunc
}

func init() { runtime.LockOSThread() }
func defaults() todo.Settings {
	s := todo.DefaultSettings()
	if buildChannel == "preview" {
		s.Hotkey = ""
		s.CaptureHotkey = ""
		s.ShowBall = false
		s.AutoUpdate = false
	}
	return s
}
func main() {
	initMacUpdateHandshake()
	dir := flag.String("data-dir", "", "数据目录")
	version := flag.Bool("version", false, "显示版本号")
	flag.Parse()
	if *version {
		fmt.Println(todoVersion)
		return
	}
	err := runMac(*dir)
	if errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EROFS) {
		message := C.CString(fmt.Sprintf("无法写入 TodoX 数据目录。请在 Finder 的“显示简介 → 共享与权限”中检查当前账号对该目录及其上一级目录的访问权限。原数据仍保留。\n%v", err))
		C.TXShowStartupError(message)
		C.free(unsafe.Pointer(message))
	}
	if err == nil {
		err = finishMacInstall()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "TodoX:", err)
		os.Exit(1)
	}
}
func runMac(dir string) error {
	if dir == "" {
		home, err := macAccountHome()
		if err != nil {
			return err
		}
		name := "TodoX"
		if buildChannel == "preview" {
			name += "-Preview"
		}
		dir, err = macTodoXDataRoot(home, name)
		if err != nil {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dir, ".instance.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return err
		}
		name := C.CString(dir)
		defer C.free(unsafe.Pointer(name))
		C.TXActivateExisting(name)
		return nil
	}
	// The instance lock above also owns this temporary directory. A later launch
	// reclaims screenshots, Quick Look files and SQLite snapshots after a forced quit.
	workDir, err := prepareMacWorkDir(dir)
	if err != nil {
		return err
	}
	defer os.RemoveAll(workDir)
	db, err = todo.Open(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SnapshotTempDir = workDir
	db.NewExportTempDir = func(destination string) (string, error) { return macExportTempDir(workDir, destination) }
	ctx, cancel := context.WithCancel(context.Background())
	macContext = ctx
	var workers sync.WaitGroup
	workers.Go(func() { backupLoop(ctx) })
	C.TXRun()
	cancel()
	workers.Wait()
	// Drain active model calls, exports and backups before closing the database.
	requestGate.Lock()
	defer requestGate.Unlock()
	discardPreparedRestore()
	return nil
}
func macDraftDirectory(dataDir string) string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("io.github.yuands9.todox.draft-%x", sha256.Sum256([]byte(dataDir))))
}

func prepareMacWorkDir(dataDir string) (string, error) {
	path := macDraftDirectory(dataDir)
	if err := os.RemoveAll(path); err != nil {
		return "", fmt.Errorf("清理暂存目录: %w", err)
	}
	return path, os.MkdirAll(path, 0700)
}

func macExportTempDir(workDir, destination string) (string, error) {
	parent, err := filepath.Abs(filepath.Dir(destination))
	if err != nil {
		return "", err
	}
	var work, target syscall.Stat_t
	if err := syscall.Stat(workDir, &work); err != nil {
		return "", err
	}
	if err := syscall.Stat(parent, &target); err != nil {
		return "", err
	}
	if work.Dev == target.Dev {
		return os.MkdirTemp(workDir, "export-")
	}
	return macReplacementDirectory(parent)
}

func macReplacementDirectory(parent string) (string, error) {
	cParent := C.CString(parent)
	defer C.free(unsafe.Pointer(cParent))
	var message *C.char
	path := C.TXReplacementDirectory(cParent, &message)
	if path == nil {
		defer C.free(unsafe.Pointer(message))
		return "", errors.New(C.GoString(message))
	}
	defer C.free(unsafe.Pointer(path))
	return C.GoString(path), nil
}

func backupLoop(ctx context.Context) {
	for {
		delay := 24 * time.Hour
		dataChanges.RLock()
		s, err := db.SettingsWithDefaults(defaults())
		if err == nil && (s.AutoBackup == "daily" || s.AutoBackup == "weekly") {
			days := 1
			if s.AutoBackup == "weekly" {
				days = 7
			}
			delay = time.Until(time.Unix(s.LastBackup, 0).AddDate(0, 0, days))
			if delay <= 0 {
				now := time.Now()
				if err = db.AutomaticBackup(ctx, now, max(1, min(s.BackupKeep, 100))); err == nil {
					update, _ := json.Marshal(map[string]int64{"last_backup": now.Unix()})
					err = patchSettings(update, nil)
				}
				if err != nil {
					fmt.Fprintln(os.Stderr, "TodoX 自动备份:", err)
					delay = 5 * time.Minute
				} else {
					dataChanges.RUnlock()
					continue
				}
			}
		}
		dataChanges.RUnlock()
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-backupChange:
			timer.Stop()
		case <-timer.C:
		}
	}
}
func patchSettings(patch json.RawMessage, stages []todo.Stage) error {
	settingsLock.Lock()
	defer settingsLock.Unlock()
	s, err := db.SettingsWithDefaults(defaults())
	if err != nil {
		return err
	}
	if len(patch) > 0 {
		if err = json.Unmarshal(patch, &s); err != nil {
			return err
		}
	}
	for _, clock := range []string{s.QuietStart, s.QuietEnd} {
		if clock != "" {
			if _, err = time.Parse("15:04", clock); err != nil {
				return errors.New("免打扰时间请使用 HH:mm")
			}
		}
	}
	if (s.QuietStart == "") != (s.QuietEnd == "") || s.QuietStart != "" && s.QuietStart == s.QuietEnd {
		return errors.New("请填写不同的免打扰起止时间，或同时留空")
	}
	if stages != nil {
		return db.SaveConfiguration(s, stages)
	}
	return db.SaveSettings(s)
}

type request struct {
	feedback                                                                   *desktop.BallReaction // Optional metadata for the native bridge after a successful write.
	JobID                                                                      int64
	ID, StageID, ProjectID, PhaseID, BeforeID, AttachmentID, At, Occurrence    int64
	State                                                                      todo.State
	Position                                                                   int
	Done, Archived, Urgent, Planned, ShiftReminders                            bool
	Hidden, Refresh                                                            bool
	X, Y                                                                       float64
	Query, Date, FromDate, Reason, Notes, Path, SourcePath, Text, Key, Headers string
	Profile                                                                    *todo.AIProfile
	Paths, PhaseNames                                                          []string
	IDs                                                                        []int64
	View                                                                       todo.TaskFilter
	Task                                                                       todo.Task
	Category                                                                   todo.Category
	Phase                                                                      todo.ProjectPhase
	Project                                                                    todo.Project
	Settings                                                                   json.RawMessage
	Stages                                                                     []todo.Stage
}

//export TXRequest
func TXRequest(operation, arguments *C.char) *C.char {
	requestGate.RLock()
	defer requestGate.RUnlock()
	if macContext.Err() != nil {
		return C.CString(`{"error":"TodoX 正在退出"}`)
	}
	var r request
	var reaction desktop.BallReaction
	r.feedback = &reaction
	err := json.Unmarshal([]byte(C.GoString(arguments)), &r)
	var result any
	if err == nil {
		result, err = r.execute(C.GoString(operation))
	}
	if errors.Is(err, context.Canceled) && C.GoString(operation) == "organize" {
		return C.CString(`{}`)
	}
	reply := map[string]any{"value": result}
	if err != nil {
		reply = map[string]any{"error": err.Error()}
	} else {
		if result == nil {
			reply["value"] = true
		}
		if reaction != 0 {
			reply["reaction"] = reaction
		}
	}
	data, err := json.Marshal(reply)
	if err != nil {
		return C.CString(`{"error":"无法编码数据"}`)
	}
	return C.CString(string(data))
}

func (r request) execute(op string) (any, error) {
	// The pre-restore snapshot and the replacement transaction must describe a
	// single point in the app's history, even if a reminder fires during restore.
	switch op {
	case "restore", "sync":
		dataChanges.Lock()
		defer dataChanges.Unlock()
	case "saveTask", "saveStages", "saveCategory", "deleteCategory", "moveCategory", "setCategoryHidden", "state", "urgent", "archive", "delete", "restoreTask", "purgeTask", "planToday", "skipOccurrence", "schedule", "taskBatch", "saveTaskFilter", "removeTaskFilter", "setCalendarFile", "setCalendarSubscription", "step", "nextStep", "reminder", "notified", "saveProject", "savePhase", "completePhase", "reopenPhase", "noteProject", "saveSettings", "saveBallPosition", "compactStorage", "backup":
		if !dataChanges.TryRLock() {
			return nil, errors.New("备份恢复中，请在恢复完成后重试")
		}
		defer dataChanges.RUnlock()
	}
	now := time.Now()
	switch op {
	case "draftDirectory":
		return filepath.Join(macDraftDirectory(db.Dir), "editor"), nil
	case "dataDir":
		return db.Dir, nil
	case "syncFolder":
		return db.SyncFolder()
	case "sync":
		return db.Sync(macContext, r.Path, r.Text)
	case "version":
		return todoVersion, nil
	case "update":
		return macRelease()
	case "updateReady":
		confirmMacUpdateStartup()
		return nil, nil
	case "installUpdate":
		return nil, prepareMacInstall(r.Text)
	case "sources":
		return db.Sources()
	case "tasks":
		query := strings.ToLower(strings.TrimSpace(r.Query))
		var tasks []todo.Task
		var err error
		if query == "" {
			tasks, err = db.TaskPreviews()
		} else {
			tasks, err = db.Tasks()
		}
		if err != nil {
			return nil, err
		}
		tasks = slices.DeleteFunc(tasks, func(task todo.Task) bool { return !r.View.Matches(task, now) })
		if query != "" {
			phoneticQuery := strings.Join(strings.Fields(query), "")
			tasks = slices.DeleteFunc(tasks, func(t todo.Task) bool {
				return !matchesTaskText(t, query) && !strings.Contains(taskPhonetics(t), phoneticQuery)
			})
			for index := range tasks {
				tasks[index].Notes = tasks[index].PreviewNotes()
			}
		}
		s, err := db.SettingsWithDefaults(defaults())
		if err != nil {
			return nil, err
		}
		slices.SortStableFunc(tasks, func(a, b todo.Task) int {
			return compareTaskOrder(a, b, s.SortByDue)
		})
		return append([]todo.Task{}, tasks...), nil
	case "task":
		return db.Task(r.ID)
	case "subtasks":
		return db.Subtasks(r.ID)
	case "taskSummary":
		task, err := db.TaskSummary(r.ID)
		if errors.Is(err, sql.ErrNoRows) {
			return map[string]any{}, nil
		}
		return task, err
	case "todaySuggestions":
		tasks, err := db.TaskPreviews()
		if err != nil {
			return nil, err
		}
		return todo.TodaySuggestions(tasks, now), nil
	case "calendarFile":
		return db.CalendarFile()
	case "setCalendarFile":
		return nil, db.SetCalendarFile(r.Path)
	case "calendarSubscription":
		return db.CalendarSubscription()
	case "setCalendarSubscription":
		return nil, db.SetCalendarSubscription(r.Text)
	case "calendarAgenda":
		return db.CalendarAgenda(macContext, r.Date, now.Location(), r.Refresh), nil
	case "saveTask":
		var total int64
		for _, a := range r.Task.Attachments {
			total += a.Size
		}
		for _, path := range r.Paths {
			b, err := readFileLimit(path, min(todo.MaxAttachmentBytes, todo.MaxTaskAttachmentBytes-total))
			if err != nil {
				return nil, err
			}
			total += int64(len(b))
			r.Task.Attachments = append(r.Task.Attachments, todo.Attachment{Name: filepath.Base(path), Data: b, Size: int64(len(b))})
		}
		if r.feedback != nil && slices.ContainsFunc(r.Task.Steps, func(s todo.Step) bool { return s.Done }) {
			var before todo.Task
			if r.Task.ID != 0 {
				var err error
				before, err = db.Task(r.Task.ID)
				if err != nil {
					return nil, err
				}
			}
			// SaveWithPriority edits task details and steps; state changes use SetState.
			r.Task.State = before.State
			*r.feedback = taskSaveReaction(before, r.Task)
		}
		return db.SaveWithPriority(r.Task, now)
	case "state":
		if r.feedback != nil {
			before, err := db.TaskSummary(r.ID)
			if err != nil {
				return nil, err
			}
			*r.feedback = taskStateReaction(before.State, r.State)
			if before.State == todo.Active && r.State == todo.Active && r.StageID != before.StageID {
				*r.feedback = desktop.BallProgress
			}
		}
		return nil, db.SetState(r.ID, r.State, r.StageID, now)
	case "urgent":
		return nil, db.SetUrgent(r.ID, r.Urgent)
	case "archive":
		return nil, db.Archive(r.ID, r.Archived)
	case "delete":
		return nil, db.TrashTask(r.ID, now)
	case "trashedTasks":
		return db.TrashedTasks()
	case "restoreTask":
		return nil, db.RestoreTask(r.ID)
	case "purgeTask":
		return nil, db.PurgeTask(r.ID)
	case "planToday":
		return nil, db.PlanToday(r.ID, r.Planned, now)
	case "skipOccurrence":
		return nil, db.SkipOccurrence(r.ID, now)
	case "taskFilters":
		return db.SavedTaskFilters()
	case "saveTaskFilter":
		return nil, db.SaveTaskFilter(r.View)
	case "removeTaskFilter":
		return nil, db.RemoveTaskFilter(r.Text)
	case "taskBatch":
		return nil, db.ApplyTaskBatch(r.IDs, r.Text, r.Date, r.Category.ID)
	case "schedule":
		if r.ShiftReminders {
			return nil, db.Reschedule(r.ID, r.FromDate, r.FromDate, r.Date, now.Location())
		}
		return nil, db.Schedule(r.ID, r.Date)
	case "step":
		if r.feedback != nil && r.Done {
			task, err := db.Task(r.ID)
			if err != nil {
				return nil, err
			}
			if slices.ContainsFunc(task.Steps, func(s todo.Step) bool { return s.Position == r.Position && !s.Done }) {
				*r.feedback = desktop.BallStepCompleted
			}
		}
		return nil, db.SetStepDone(r.ID, r.Position, r.Done)
	case "nextReminder":
		return db.NextReminder(r.ID, r.At)
	case "nextStep":
		_, changed, err := db.CompleteNextStep(r.ID)
		if changed && r.feedback != nil {
			*r.feedback = desktop.BallStepCompleted
		}
		return changed, err
	case "reminder":
		if r.Occurrence != 0 {
			return nil, db.SnoozeReminder(r.ID, r.Occurrence, r.At)
		}
		return nil, db.SetReminder(r.ID, r.At)
	case "notified":
		return nil, db.MarkNotified(r.ID, r.At)
	case "exportAttachment":
		if err := checkExportDestination(db.Dir, r.Path); err != nil {
			return nil, err
		}
		if r.SourcePath != "" {
			data, err := readFileLimit(r.SourcePath, todo.MaxAttachmentBytes)
			if err != nil {
				return nil, err
			}
			return nil, exportFile(r.Path, data)
		}
		a, err := db.Attachment(r.ID, r.AttachmentID)
		if err != nil {
			return nil, err
		}
		return nil, exportFile(r.Path, a.Data)
	case "stages":
		return db.Stages()
	case "saveStages":
		if err := db.SaveStages(r.Stages); err != nil {
			return nil, err
		}
		return db.Stages()
	case "categories":
		return db.Categories()
	case "categoryColors":
		return todo.CategoryColors(), nil
	case "saveCategory":
		return db.SaveCategory(r.Category)
	case "deleteCategory":
		return nil, db.DeleteCategory(r.ID)
	case "moveCategory":
		return nil, db.MoveCategory(r.ID, r.BeforeID)
	case "setCategoryHidden":
		return nil, db.SetCategoryHidden(r.ID, r.Hidden)
	case "projects":
		p, err := db.Projects()
		return append([]todo.Project{}, p...), err
	case "saveProject":
		if r.Project.ID == 0 && r.feedback != nil {
			*r.feedback = desktop.BallStarted
		}
		return db.SaveProject(r.Project, r.PhaseNames, now)
	case "savePhase":
		return nil, db.SaveProjectPhase(r.Phase, r.Reason, now)
	case "completePhase":
		return nil, db.CompleteProjectPhase(r.ProjectID, r.PhaseID, r.Notes, now)
	case "reopenPhase":
		return nil, db.ReopenProjectPhase(r.ProjectID, r.PhaseID, now)
	case "events":
		events, more, err := db.ProjectEvents(r.ProjectID, r.BeforeID)
		return map[string]any{"events": append([]todo.ProjectEvent{}, events...), "more": more}, err
	case "noteProject":
		return nil, db.NoteProject(r.ProjectID, r.Notes, now)
	case "settings":
		s, err := db.SettingsWithDefaults(defaults())
		s.AIProfiles = s.ModelProfiles()
		return s, err
	case "shortcutDefaults":
		s := defaults()
		return map[string]string{"hotkey": s.Hotkey, "capture_hotkey": s.CaptureHotkey}, nil
	case "saveSettings":
		err := patchSettings(r.Settings, r.Stages)
		if err == nil {
			select {
			case backupChange <- struct{}{}:
			default:
			}
		}
		return nil, err
	case "storage":
		return db.StorageDetails()
	case "compactStorage":
		return nil, db.CompactStorage(macContext)
	case "backup":
		if err := checkExportDestination(db.Dir, r.Path); err != nil {
			return nil, err
		}
		return nil, db.Backup(macContext, r.Path)
	case "inspectRestore":
		restoreLock.Lock()
		defer restoreLock.Unlock()
		discardPreparedRestore()
		b, err := db.PrepareRestore(macContext, r.Path)
		if err != nil {
			return nil, err
		}
		preparedRestore, restorePath = b, r.Path
		return b.Info, nil
	case "cancelRestore":
		restoreLock.Lock()
		defer restoreLock.Unlock()
		discardPreparedRestore()
		return nil, nil
	case "restore":
		restoreLock.Lock()
		defer restoreLock.Unlock()
		if preparedRestore == nil || restorePath != r.Path {
			discardPreparedRestore()
			b, err := db.PrepareRestore(macContext, r.Path)
			if err != nil {
				return nil, err
			}
			preparedRestore, restorePath = b, r.Path
		}
		defer discardPreparedRestore()
		settingsLock.Lock()
		defer settingsLock.Unlock()
		err := db.ApplyRestore(macContext, preparedRestore)
		if err == nil {
			select {
			case backupChange <- struct{}{}:
			default:
			}
		}
		return nil, err
	case "ballPosition":
		pos := map[string]float64{}
		err := db.GetJSON("macBallPosition", &pos)
		return pos, err
	case "saveBallPosition":
		return nil, db.SetJSON("macBallPosition", map[string]float64{"x": r.X, "y": r.Y})
	case "parse":
		t := todo.Task{Title: r.Text}
		if q, ok := todo.ParseQuickEntry(r.Text, now); ok {
			t.Title = q.Title
			t.Due = q.Due
			if !q.Reminder.IsZero() {
				t.ReminderAt = q.Reminder.Unix()
			}
		}
		return t, nil
	case "beginOrganize":
		draftAI.Lock()
		defer draftAI.Unlock()
		if draftAI.cancel != nil {
			draftAI.cancel()
		}
		draftAI.id++
		draftAI.ctx, draftAI.cancel = context.WithCancel(macContext)
		return draftAI.id, nil
	case "cancelOrganize":
		draftAI.Lock()
		defer draftAI.Unlock()
		if r.JobID == draftAI.id && draftAI.cancel != nil {
			draftAI.cancel()
			draftAI.cancel, draftAI.ctx = nil, nil
		}
		return nil, nil
	case "organize", "models":
		if r.Profile == nil {
			return nil, errors.New("请先在设置中选择 AI 配置")
		}
		p := r.Profile
		headers, err := organize.ParseHeaders(r.Headers)
		if err != nil {
			return nil, err
		}
		c := organize.ModelConfig{Model: p.Model, Endpoint: p.Endpoint, Provider: p.Provider, CLIPath: p.CLIPath, Auth: p.Auth, Protocol: p.Protocol, Direct: p.Direct, Headers: headers, Key: r.Key}
		if op == "models" {
			models, err := c.Models(macContext)
			return append([]string{}, models...), err
		}
		draftAI.Lock()
		ctx := draftAI.ctx
		active := r.JobID == draftAI.id && ctx != nil
		draftAI.Unlock()
		if !active {
			return nil, context.Canceled
		}
		var image []byte
		if r.Path != "" {
			image, err = readFileLimit(r.Path, todo.MaxAttachmentBytes)
		} else if r.AttachmentID != 0 {
			var a todo.Attachment
			a, err = db.Attachment(r.ID, r.AttachmentID)
			image = a.Data
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, err
		}
		var draft organize.Draft
		mime := http.DetectContentType(image)
		useOCR := len(image) > 0 && (len(image) > organize.MaxImageBytes || (mime != "image/png" && mime != "image/jpeg" && mime != "image/webp") || organize.IsCLI(p.Provider))
		if !useOCR {
			draft, err = c.Extract(ctx, r.Text, image, now)
		}
		if ctx.Err() == nil && (useOCR || len(image) > 0 && organize.ImageRejected(err)) {
			recognized := C.TXRecognize(unsafe.Pointer(&image[0]), C.size_t(len(image)))
			if ctx.Err() != nil {
				C.free(unsafe.Pointer(recognized))
				return nil, ctx.Err()
			}
			if recognized == nil {
				return nil, errors.New("系统文字识别未能读出截图，请提供文字或更清晰的图片")
			}
			material := r.Text + "\n" + C.GoString(recognized)
			C.free(unsafe.Pointer(recognized))
			draft, err = c.Extract(ctx, material, nil, now)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, err
		}
		t := todo.Task{Title: draft.Title, Source: draft.Source, Notes: draft.Notes, Due: draft.Due}
		for _, title := range draft.Steps {
			t.Steps = append(t.Steps, todo.Step{Title: title})
		}
		return t, nil
	case "validateProfile":
		p := r.Profile
		if p == nil || strings.TrimSpace(p.Name) == "" {
			return nil, errors.New("请填写配置名称")
		}
		if len(p.Model) > 256 || strings.ContainsFunc(p.Model, unicode.IsControl) {
			return nil, errors.New("模型 ID 超长或包含控制字符")
		}
		if organize.IsCLI(p.Provider) {
			if p.CLIPath != "" {
				_, err := organize.CLIExecutable(p.Provider, p.CLIPath)
				return nil, err
			}
			return nil, nil
		}
		if _, err := organize.Endpoint(p.Endpoint); err != nil {
			return nil, err
		}
		if strings.TrimSpace(p.Model) == "" {
			return nil, errors.New("请输入模型 ID")
		}
		if len(r.Key) > 2048 || strings.ContainsFunc(r.Key, unicode.IsControl) {
			return nil, errors.New("API 密钥超长或包含控制字符")
		}
		_, err := organize.ParseHeaders(r.Headers)
		return nil, err
	}
	return nil, fmt.Errorf("无法识别操作 %q", op)
}
func readFileLimit(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("请选择普通文件")
	}
	if info.Size() > limit {
		return nil, errors.New("附件超过大小限制")
	}
	// Allocate once for the expected size and also reject files modified during the read.
	b := make([]byte, info.Size())
	if _, err = io.ReadFull(f, b); err != nil {
		return nil, err
	}
	var tail [1]byte
	if _, err = f.Read(tail[:]); err != io.EOF {
		return nil, errors.New("文件读取期间内容发生变化")
	}
	return b, nil
}

// Save panels can navigate into the data directory through a Finder alias or
// symlink. Compare the parent directory itself, including for future SQLite journals.
func checkExportDestination(dataDir, path string) error {
	name := strings.ToLower(filepath.Base(path))
	protectedDir := dataDir
	switch name {
	case "todox.db", "todox.db-wal", "todox.db-shm", "todox.db-journal", ".instance.lock":
	default:
		if !todo.IsManagedBackupName(name) {
			return nil
		}
		protectedDir = filepath.Join(dataDir, "backups")
	}
	protected, err := os.Stat(protectedDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	dir, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return err
	}
	if os.SameFile(dir, protected) {
		return errors.New("这个文件由 TodoX 管理，请更换导出位置或文件名")
	}
	return nil
}

func exportFile(path string, data []byte) error {
	f, cleanup, err := db.CreateExportFile(path, ".todox-export-*")
	if err != nil {
		return err
	}
	defer cleanup()
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func discardPreparedRestore() {
	if preparedRestore != nil {
		preparedRestore.Close()
		preparedRestore = nil
		restorePath = ""
	}
}
