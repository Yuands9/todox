package todo

import (
	"archive/zip"
	"context"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const SyncHistoryKeep = 3
const retiredSyncArchiveSize = 22 // A ZIP with no entries and no archive comment.

func syncHistorySize(folder string) (int64, error) {
	if folder == "" {
		return 0, nil
	}
	entries, err := os.ReadDir(filepath.Join(folder, syncDirectoryName))
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var total int64
	for _, entry := range entries {
		name := entry.Name()
		extension := filepath.Ext(name)
		id := strings.TrimSuffix(name, extension)
		if !entry.Type().IsRegular() || len(id) != 32 || extension != ".zip" && extension != ".json" {
			continue
		}
		if _, err := hex.DecodeString(id); err != nil {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return total, err
		}
		total += info.Size()
	}
	return total, nil
}

// CompactSyncHistory retires old snapshot contents after their history has
// converged. Manifests remain as parents for devices that are still offline.
// The ZIP placeholder also satisfies the existence check in older clients.
func (store *Store) CompactSyncHistory(ctx context.Context, expectedFolder string) (int64, error) {
	folder, err := store.SyncFolder()
	if err != nil || folder == "" {
		return 0, err
	}
	if folder != expectedFolder {
		return 0, errors.New("同步文件夹已经变更，请刷新占用后再试")
	}
	directory := filepath.Join(folder, syncDirectoryName)
	revisions, heads, err := readSyncRevisions(directory)
	if err != nil || len(heads) == 0 {
		return 0, err
	}
	if len(heads) != 1 {
		return 0, errors.New("请先解决同步冲突，再整理历史快照")
	}
	keep := make(map[string]bool)
	level := []string{heads[0].ID}
	for depth := 0; depth < SyncHistoryKeep && len(level) != 0; depth++ {
		var next []string
		for _, id := range level {
			if !keep[id] {
				keep[id] = true
				next = append(next, revisions[id].Parents...)
			}
		}
		level = next
	}
	if len(keep) == len(revisions) {
		return 0, nil
	}
	verified, err := store.prepareSyncRevision(ctx, directory, heads[0])
	if err != nil {
		return 0, err
	}
	verified.Close()
	var saved int64
	for id := range revisions {
		if keep[id] {
			continue
		}
		if err := ctx.Err(); err != nil {
			return saved, err
		}
		path := filepath.Join(directory, id+".zip")
		info, err := os.Lstat(path)
		if err != nil {
			return saved, err
		}
		if !info.Mode().IsRegular() || info.Size() <= retiredSyncArchiveSize {
			continue
		}
		if err := store.retireSyncArchive(path); err != nil {
			return saved, err
		}
		saved += info.Size() - retiredSyncArchiveSize
	}
	return saved, nil
}

func (store *Store) retireSyncArchive(path string) error {
	file, cleanup, err := store.CreateExportFile(path, ".todox-sync-history-*.tmp")
	if err != nil {
		return err
	}
	defer cleanup()
	if err := zip.NewWriter(file).Close(); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
