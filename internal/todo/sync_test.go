package todo

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestFolderSyncPreservesOfflineVersionsAndDeviceSettings(t *testing.T) {
	ctx, folder := context.Background(), t.TempDir()
	newDevice := func() *Store {
		store, err := Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { store.Close() })
		return store
	}
	first, second := newDevice(), newDevice()
	settings := DefaultSettings()
	settings.Theme = "dark"
	if err := second.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	save := func(store *Store, title string) {
		if _, err := store.Save(Task{Title: title}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	sync := func(store *Store, choice string) SyncResult {
		result, err := store.Sync(ctx, folder, choice)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	save(first, "共享任务")
	if result := sync(first, ""); len(result.Heads) != 0 {
		t.Fatalf("first publish: %+v", result)
	}
	review := sync(second, "")
	if len(review.Heads) != 1 {
		t.Fatalf("first join: %+v", review)
	}
	publicCopy, err := second.PrepareRestore(ctx, filepath.Join(folder, "TodoX-sync", review.Heads[0].ID+".zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer publicCopy.Close()
	copyDB, err := openDatabase(publicCopy.path, "ro")
	if err != nil {
		t.Fatal(err)
	}
	var count int
	err = copyDB.QueryRow(`SELECT count(*) FROM settings WHERE key<>'task_filters'`).Scan(&count)
	copyDB.Close()
	if err != nil || count != 0 {
		t.Fatalf("device settings in shared snapshot: %d, %v", count, err)
	}
	sync(second, review.Heads[0].ID)
	if current, err := second.Settings(); err != nil || current.Theme != "dark" {
		t.Fatalf("local settings: %+v, %v", current, err)
	}
	save(first, "第一台离线新增")
	save(second, "第二台离线新增")
	sync(first, "")
	conflict := sync(second, "")
	if len(conflict.Heads) != 2 {
		t.Fatalf("offline changes should produce two heads: %+v", conflict)
	}
	sync(second, "local")
	if result := sync(first, ""); len(result.Heads) != 0 {
		t.Fatalf("resolved remote update: %+v", result)
	}
	if tasks, err := first.Tasks(); err != nil || len(tasks) != 2 || tasks[0].Title != "第二台离线新增" {
		t.Fatalf("synced tasks: %+v, %v", tasks, err)
	}
	old, err := filepath.Glob(filepath.Join(folder, "TodoX-sync", "*.zip"))
	if err != nil || len(old) != 4 {
		t.Fatalf("history did not preserve both versions: %v, %v", old, err)
	}
}
