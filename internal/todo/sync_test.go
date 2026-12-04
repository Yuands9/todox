package todo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFolderSyncCarriesSubtaskScheduleAndKeepsCalendarSubscriptionLocal(t *testing.T) {
	ctx, directory := context.Background(), t.TempDir()
	first, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if err := first.SetCalendarSubscription("https://example.test/personal.ics?key=private"); err != nil {
		t.Fatal(err)
	}
	if err := second.SetCalendarSubscription("https://example.test/team.ics"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	parent, err := first.Save(Task{Title: "共享父任务"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.Save(Task{Title: "共享子任务", ParentID: parent, ScheduledAt: "2026-12-03 09:00", DurationMinutes: 30}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Sync(ctx, directory, ""); err != nil {
		t.Fatal(err)
	}
	review, err := second.Sync(ctx, directory, "")
	if err != nil || len(review.Heads) != 1 {
		t.Fatalf("initial sync review: %+v, %v", review, err)
	}
	if _, err := second.Sync(ctx, directory, review.Heads[0].ID); err != nil {
		t.Fatal(err)
	}
	items, err := second.Subtasks(parent)
	if err != nil || len(items) != 1 || items[0].ScheduledAt != "2026-12-03 09:00" || items[0].DurationMinutes != 30 {
		t.Fatalf("received child: %+v, %v", items, err)
	}
	if address, err := second.CalendarSubscription(); err != nil || address != "https://example.test/team.ics" {
		t.Fatalf("calendar subscription was overwritten: %q, %v", address, err)
	}
}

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
	first.SnapshotTempDir = filepath.Join(folder, "no-snapshot-directory")
	if result := sync(first, ""); result.Message != "本机和共享版本一致" {
		t.Fatalf("unchanged task library needed a snapshot: %+v", result)
	}
}

func TestSyncAttachmentHashMatchesEarlierVersion(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	_, err = store.Save(Task{Title: "附件", Attachments: []Attachment{{Name: `引号"与 < > &.txt`, Data: []byte{0, 1, 2, 3}}}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`INSERT INTO attachments(task_id,name,data) VALUES (1,'空附件',X'')`); err != nil {
		t.Fatal(err)
	}
	previous := testSyncAttachmentDigest(t, store, false)
	if current := testSyncAttachmentDigest(t, store, true); !bytes.Equal(current, previous) {
		t.Fatalf("streaming digest %x differs from the older encoding %x", current, previous)
	}
}

func TestCompactSyncHistoryKeepsRecentSnapshotsAndOfflineParents(t *testing.T) {
	ctx, folder := context.Background(), t.TempDir()
	first, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	sync := func(store *Store, choice string) SyncResult {
		t.Helper()
		result, err := store.Sync(ctx, folder, choice)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	now := time.Now()
	if _, err := first.Save(Task{Title: "共享附件", Attachments: []Attachment{{Name: "example.txt", Data: []byte("样本附件")}}}, now); err != nil {
		t.Fatal(err)
	}
	sync(first, "")
	initial := sync(second, "").Heads[0]
	sync(second, initial.ID)
	for _, name := range []string{"新任务一", "新任务二", "新任务三", "新任务四"} {
		if _, err := first.Save(Task{Title: name}, now); err != nil {
			t.Fatal(err)
		}
		sync(first, "")
	}
	before, err := syncHistorySize(folder)
	if err != nil {
		t.Fatal(err)
	}
	freed, err := first.CompactSyncHistory(ctx, folder)
	if err != nil || freed <= 0 {
		t.Fatalf("freed=%d, err=%v", freed, err)
	}
	after, err := syncHistorySize(folder)
	if err != nil || before-after != freed {
		t.Fatalf("unexpected sync size: before=%d after=%d freed=%d err=%v", before, after, freed, err)
	}
	dir := filepath.Join(folder, syncDirectoryName)
	revisions, heads, err := readSyncRevisions(dir)
	if err != nil || len(revisions) != 5 || len(heads) != 1 || revisions[initial.ID].ID == "" {
		t.Fatalf("sync graph changed: revisions=%d heads=%d err=%v", len(revisions), len(heads), err)
	}
	full := 0
	for id := range revisions {
		info, err := os.Stat(filepath.Join(dir, id+".zip"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() > retiredSyncArchiveSize {
			full++
		}
	}
	if full != SyncHistoryKeep {
		t.Fatalf("retained %d complete archives", full)
	}
	if freed, err := first.CompactSyncHistory(ctx, folder); err != nil || freed != 0 {
		t.Fatalf("repeating history cleanup: %d, %v", freed, err)
	}
	if _, err := second.Save(Task{Title: "从旧版本离线新增"}, now); err != nil {
		t.Fatal(err)
	}
	conflict := sync(second, "")
	if len(conflict.Heads) != 2 {
		t.Fatalf("offline edits should still create a conflict: %+v", conflict)
	}
	if _, err := first.CompactSyncHistory(ctx, folder); err == nil {
		t.Fatal("history cleanup should wait until the conflict is resolved")
	}
	sync(second, heads[0].ID)
	tasks, err := second.Tasks()
	if err != nil || len(tasks) != 5 {
		t.Fatalf("receiving the current full snapshot: tasks=%d err=%v", len(tasks), err)
	}
}

func BenchmarkSyncAttachmentHash(b *testing.B) {
	store, err := Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	const size = 16 << 20
	_, err = store.Save(Task{Title: "文件", Attachments: []Attachment{{Name: "sample.bin", Size: size, Data: make([]byte, size)}}}, time.Now())
	if err != nil {
		b.Fatal(err)
	}
	for _, name := range []string{"EarlierEncoding", "Streaming"} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				testSyncAttachmentDigest(b, store, name == "Streaming")
			}
		})
	}
}

func testSyncAttachmentDigest(t testing.TB, store *Store, streaming bool) []byte {
	t.Helper()
	rows, err := store.db.Query(`SELECT * FROM attachments ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	digest := sha256.New()
	if streaming {
		if err := hashSyncAttachments(rows, digest); err != nil {
			t.Fatal(err)
		}
		return digest.Sum(nil)
	}
	encoder := json.NewEncoder(digest)
	for rows.Next() {
		var id, taskID, name, data any
		if err := rows.Scan(&id, &taskID, &name, &data); err != nil {
			t.Fatal(err)
		}
		if err := encoder.Encode([]any{id, taskID, name, data}); err != nil {
			t.Fatal(err)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return digest.Sum(nil)
}
