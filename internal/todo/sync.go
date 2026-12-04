package todo

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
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
const syncDirectoryName = "TodoX-sync"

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
	directory := filepath.Join(root, syncDirectoryName)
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
	localHash, err := store.localSyncFingerprint(ctx)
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
		head, err = store.publishLocalSync(ctx, directory, localHash, parents)
		message = "已将本机改动写入同步文件夹"
	case choice != "" || head.ID != "" && state.Hash == localHash && head.Hash != localHash:
		if choice != "" {
			head = revisions[choice]
		}
		incoming, err := store.prepareSyncRevision(ctx, directory, head)
		if err != nil {
			return SyncResult{}, err
		}
		defer incoming.Close()
		hash := head.Hash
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
			branch, err := store.publishLocalSync(ctx, directory, localHash, []string{state.Head})
			if err != nil {
				return SyncResult{}, err
			}
			heads = append(heads, branch)
			state.Head, state.Hash = branch.ID, branch.Hash
		}
		return SyncResult{Message: "检测到不同版本，请选择本机版本或接收一个共享版本", Heads: heads}, store.SetJSON(syncSettingsKey, state)
	}
	if err != nil {
		return SyncResult{}, err
	}
	return SyncResult{Message: message}, store.SetJSON(syncSettingsKey, syncState{Folder: root, Head: head.ID, Hash: head.Hash})
}

func (store *Store) prepareSyncRevision(ctx context.Context, directory string, revision SyncRevision) (*Restore, error) {
	incoming, err := store.PrepareRestore(ctx, filepath.Join(directory, revision.ID+".zip"))
	if err != nil {
		return nil, err
	}
	database, err := openDatabase(incoming.path, "ro")
	if err != nil {
		incoming.Close()
		return nil, err
	}
	hash, err := syncFingerprint(ctx, database)
	database.Close()
	if err != nil || hash != revision.Hash {
		incoming.Close()
		return nil, errors.New("共享版本校验失败，请等待网盘下载完成后重试")
	}
	return incoming, nil
}

func (store *Store) localSyncFingerprint(ctx context.Context) (string, error) {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	return syncFingerprint(ctx, tx)
}

func (store *Store) publishLocalSync(ctx context.Context, directory, expectedHash string, parents []string) (SyncRevision, error) {
	temporary, err := os.MkdirTemp(store.SnapshotTempDir, "todox-sync-")
	if err != nil {
		return SyncRevision{}, err
	}
	defer os.RemoveAll(temporary)
	snapshot := filepath.Join(temporary, "todox.db")
	if err := store.Snapshot(ctx, snapshot); err != nil {
		return SyncRevision{}, err
	}
	database, err := openDatabase(snapshot, "rw")
	if err != nil {
		return SyncRevision{}, err
	}
	if _, err := database.ExecContext(ctx, `PRAGMA secure_delete=ON; DELETE FROM settings WHERE key <> 'task_filters'; VACUUM;`); err != nil {
		database.Close()
		return SyncRevision{}, err
	}
	hash, err := syncFingerprint(ctx, database)
	database.Close()
	if err != nil {
		return SyncRevision{}, err
	}
	if hash != expectedHash {
		return SyncRevision{}, errors.New("同步期间任务资料已变化，请重试")
	}
	return store.publishSync(ctx, directory, snapshot, hash, parents)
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
			info, err := os.Stat(filepath.Join(directory, id+".zip"))
			if err != nil || info.Size() <= retiredSyncArchiveSize {
				return nil, nil, errors.New("最新同步版本尚未下载完成，请等待网盘同步后重试")
			}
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

func syncFingerprint(ctx context.Context, database interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (string, error) {
	hash := sha256.New()
	encoder := json.NewEncoder(hash)
	queries := []string{
		`SELECT ` + strings.Replace(taskFieldsV7, ",reminder_at,notified", "", 1) + ` FROM tasks ORDER BY id`,
		`SELECT * FROM task_categories ORDER BY id`, `SELECT * FROM task_stages ORDER BY id`,
		`SELECT * FROM task_steps ORDER BY task_id,position`, `SELECT * FROM attachments ORDER BY id`,
		`SELECT task_id,due FROM task_reminders ORDER BY task_id,due`, `SELECT * FROM projects ORDER BY id`,
		`SELECT * FROM project_phases ORDER BY id`, `SELECT * FROM project_events ORDER BY id`,
		`SELECT value FROM settings WHERE key='task_filters'`,
	}
	var version int
	if err := database.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return "", err
	}
	if version >= 8 {
		const editedTasks = ` FROM tasks WHERE scheduled_at<>'' OR duration_minutes<>0 OR parent_id IS NOT NULL`
		var extended bool
		if err := database.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1`+editedTasks+`)`).Scan(&extended); err != nil {
			return "", err
		}
		if extended {
			queries = append(queries, `SELECT id,scheduled_at,duration_minutes,parent_id`+editedTasks+` ORDER BY id`)
		}
	}
	for _, query := range queries {
		fmt.Fprintln(hash, query)
		rows, err := database.QueryContext(ctx, query)
		if err != nil {
			return "", err
		}
		if query == `SELECT * FROM attachments ORDER BY id` {
			err := hashSyncAttachments(rows, hash)
			rows.Close()
			if err != nil {
				return "", err
			}
			continue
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

func hashSyncAttachments(rows *sql.Rows, digest hash.Hash) error {
	var id, taskID int64
	var name string
	var data sql.RawBytes
	for rows.Next() {
		if err := rows.Scan(&id, &taskID, &name, &data); err != nil {
			return err
		}
		// Match the JSON row written by older builds without allocating a second
		// copy of the attachment or a buffer for its full base64 representation.
		prefix, err := json.Marshal([]any{id, taskID, name})
		if err != nil {
			return err
		}
		digest.Write(prefix[:len(prefix)-1])
		io.WriteString(digest, `,"`)
		encoded := base64.NewEncoder(base64.StdEncoding, digest)
		if _, err := encoded.Write(data); err != nil {
			return err
		}
		if err := encoded.Close(); err != nil {
			return err
		}
		io.WriteString(digest, "\"]\n")
	}
	return rows.Err()
}
