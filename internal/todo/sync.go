package todo

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type syncState struct {
	Folder string
	Head   string
	Hash   string
}

type SyncRevision struct {
	ID      string
	Parents []string
	Time    time.Time
	Hash    string
}

type SyncResult struct {
	Message string
	Heads   []SyncRevision
}

const syncSettingsKey = "sync_folder"

func (store *Store) SyncFolder() (string, error) {
	var state syncState
	err := store.GetJSON(syncSettingsKey, &state)
	return state.Folder, err
}

// Sync exchanges immutable snapshots so providers with eventual consistency
// can deliver concurrent offline versions without overwriting either one.
func (store *Store) Sync(ctx context.Context, folder, choice string) (SyncResult, error) {
	folder = strings.TrimSpace(folder)
	if folder == "" {
		return SyncResult{}, store.SetJSON(syncSettingsKey, syncState{})
	}
	root, err := filepath.Abs(folder)
	if err != nil {
		return SyncResult{}, err
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return SyncResult{}, errors.New("请选择可访问的同步文件夹")
	}
	directory := filepath.Join(root, "TodoX-sync")
	if err := os.Mkdir(directory, 0700); err != nil && !os.IsExist(err) {
		return SyncResult{}, err
	}
	var state syncState
	if err := store.GetJSON(syncSettingsKey, &state); err != nil {
		return SyncResult{}, err
	}
	if state.Folder != root {
		state = syncState{Folder: root}
	}
	revisions, heads, err := readSyncRevisions(directory)
	if err != nil {
		return SyncResult{}, err
	}
	if state.Head != "" && revisions[state.Head].ID == "" {
		return SyncResult{}, errors.New("同步文件夹缺少本机上次使用的版本，等待网盘下载完成后重试")
	}
	if err := store.SetJSON(syncSettingsKey, state); err != nil {
		return SyncResult{}, err
	}
	temporary, err := os.MkdirTemp(store.SnapshotTempDir, "todox-sync-")
	if err != nil {
		return SyncResult{}, err
	}
	defer os.RemoveAll(temporary)
	snapshot := filepath.Join(temporary, "todox.db")
	if err := store.Snapshot(ctx, snapshot); err != nil {
		return SyncResult{}, err
	}
	localHash, err := syncFingerprint(ctx, snapshot, true)
	if err != nil {
		return SyncResult{}, err
	}
	parents := make([]string, 0, len(heads))
	for _, head := range heads {
		parents = append(parents, head.ID)
	}
	if choice != "" && choice != "local" && !slices.Contains(parents, choice) {
		return SyncResult{}, errors.New("共享版本已变化，请重新同步后选择")
	}
	head := SyncRevision{}
	if len(heads) == 1 {
		head = heads[0]
	}
	var message string
	switch {
	case choice == "local" || len(heads) == 0 || head.ID != "" && head.ID == state.Head && state.Hash != localHash:
		head, err = store.publishSync(ctx, directory, snapshot, localHash, parents)
		message = "已将本机改动写入同步文件夹"
	case choice != "" || head.ID != "" && state.Hash == localHash && head.Hash != localHash:
		if choice != "" {
			head = revisions[choice]
		}
		incoming, err := store.PrepareRestore(ctx, filepath.Join(directory, head.ID+".zip"))
		if err != nil {
			return SyncResult{}, err
		}
		defer incoming.Close()
		hash, err := syncFingerprint(ctx, incoming.path, false)
		if err != nil || hash != head.Hash {
			return SyncResult{}, errors.New("共享版本校验失败，请等待网盘下载完成后重试")
		}
		if len(heads) > 1 {
			head, err = store.publishSync(ctx, directory, incoming.path, hash, parents)
			if err != nil {
				return SyncResult{}, err
			}
		}
		message = "已采用共享版本"
		if hash != localHash {
			if err := store.applyRestore(ctx, incoming, true); err != nil {
				return SyncResult{}, err
			}
			message = "已接收共享版本，原数据已备份"
		}
	case head.ID != "" && localHash == head.Hash:
		message = "本机和共享版本一致"
	default:
		if state.Head != "" && state.Hash != localHash {
			branch, err := store.publishSync(ctx, directory, snapshot, localHash, []string{state.Head})
			if err != nil {
				return SyncResult{}, err
			}
			heads = append(heads, branch)
			state.Head, state.Hash = branch.ID, branch.Hash
			if err := store.SetJSON(syncSettingsKey, state); err != nil {
				return SyncResult{}, err
			}
		}
		return SyncResult{Message: "检测到不同版本，请选择本机版本或接收一个共享版本", Heads: heads}, nil
	}
	if err != nil {
		return SyncResult{}, err
	}
	return SyncResult{Message: message}, store.SetJSON(syncSettingsKey, syncState{Folder: root, Head: head.ID, Hash: head.Hash})
}

func readSyncRevisions(directory string) (map[string]SyncRevision, []SyncRevision, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, nil, err
	}
	revisions := make(map[string]SyncRevision)
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || len(id) != 32 || entry.IsDir() {
			continue
		}
		if _, err := hex.DecodeString(id); err != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
			return nil, nil, errors.New("无法读取同步版本信息")
		}
		data, err := os.ReadFile(filepath.Join(directory, entry.Name()))
		var revision SyncRevision
		if err != nil || json.Unmarshal(data, &revision) != nil || revision.ID != id || len(revision.Hash) != 64 {
			return nil, nil, errors.New("同步版本信息尚未就绪")
		}
		if _, err := os.Stat(filepath.Join(directory, id+".zip")); err != nil {
			return nil, nil, errors.New("同步版本尚未下载完成")
		}
		revisions[id] = revision
	}
	used := make(map[string]bool)
	for _, revision := range revisions {
		for _, parent := range revision.Parents {
			if revisions[parent].ID == "" {
				return nil, nil, errors.New("同步历史尚未下载完成")
			}
			used[parent] = true
		}
	}
	var heads []SyncRevision
	for id, revision := range revisions {
		if !used[id] {
			heads = append(heads, revision)
		}
	}
	if len(revisions) > 0 && len(heads) == 0 {
		return nil, nil, errors.New("同步版本关系无效")
	}
	slices.SortFunc(heads, func(a, b SyncRevision) int { return b.Time.Compare(a.Time) })
	return revisions, heads, nil
}

func (store *Store) publishSync(ctx context.Context, dir, snapshot, hash string, parents []string) (SyncRevision, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return SyncRevision{}, err
	}
	revision := SyncRevision{ID: hex.EncodeToString(bytes[:]), Parents: parents, Time: time.Now(), Hash: hash}
	if err := store.writeBackup(ctx, snapshot, filepath.Join(dir, revision.ID+".zip")); err != nil {
		return SyncRevision{}, err
	}
	path := filepath.Join(dir, revision.ID+".json")
	file, cleanup, err := store.CreateExportFile(path, ".todox-sync-*.tmp")
	if err != nil {
		return SyncRevision{}, err
	}
	defer cleanup()
	if err := json.NewEncoder(file).Encode(revision); err != nil {
		return SyncRevision{}, err
	}
	if err := file.Close(); err != nil {
		return SyncRevision{}, err
	}
	return revision, os.Rename(file.Name(), path)
}

func syncFingerprint(ctx context.Context, snapshot string, stripSettings bool) (string, error) {
	mode := "ro"
	if stripSettings {
		mode = "rw"
	}
	database, err := openDatabase(snapshot, mode)
	if err != nil {
		return "", err
	}
	defer database.Close()
	if stripSettings {
		if _, err := database.ExecContext(ctx, `PRAGMA secure_delete=ON; DELETE FROM settings WHERE key <> 'task_filters'; VACUUM;`); err != nil {
			return "", err
		}
	}
	hash := sha256.New()
	encoder := json.NewEncoder(hash)
	queries := []string{
		`SELECT ` + strings.Replace(taskFields, ",reminder_at,notified", "", 1) + ` FROM tasks ORDER BY id`,
		`SELECT * FROM task_categories ORDER BY id`, `SELECT * FROM task_stages ORDER BY id`,
		`SELECT * FROM task_steps ORDER BY task_id,position`, `SELECT * FROM attachments ORDER BY id`,
		`SELECT task_id,due FROM task_reminders ORDER BY task_id,due`, `SELECT * FROM projects ORDER BY id`,
		`SELECT * FROM project_phases ORDER BY id`, `SELECT * FROM project_events ORDER BY id`,
		`SELECT value FROM settings WHERE key='task_filters'`,
	}
	for _, query := range queries {
		fmt.Fprintln(hash, query)
		rows, err := database.QueryContext(ctx, query)
		if err != nil {
			return "", err
		}
		columns, err := rows.Columns()
		if err != nil {
			rows.Close()
			return "", err
		}
		values, targets := make([]any, len(columns)), make([]any, len(columns))
		for index := range targets {
			targets[index] = &values[index]
		}
		for rows.Next() {
			if err := rows.Scan(targets...); err != nil {
				rows.Close()
				return "", err
			}
			if err := encoder.Encode(values); err != nil {
				rows.Close()
				return "", err
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
