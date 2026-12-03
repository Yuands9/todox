package todo

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExternalCalendarShowsRecurringAndAllDayEvents(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	path := filepath.Join(dir, "planning.ics")
	content := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//TodoX//Test//EN\r\n" +
		"BEGIN:VEVENT\r\nUID:meeting\r\nSUMMARY:项目例会\r\nDTSTART:20261203T090000Z\r\nDTEND:20261203T100000Z\r\nRRULE:FREQ=WEEKLY;COUNT=3\r\nEXDATE:20261210T090000Z\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:travel\r\nSUMMARY:出差\r\nDTSTART;VALUE=DATE:20261217\r\nDTEND;VALUE=DATE:20261219\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if err := store.SetCalendarFile(path); err != nil {
		t.Fatal(err)
	}
	zone, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	if events, err := store.ExternalEvents("2026-12-10", zone); err != nil || len(events) != 0 {
		t.Fatalf("excluded occurrence: %+v, %v", events, err)
	}
	if events, err := store.ExternalEvents("2026-12-17", zone); err != nil || len(events) != 2 || events[0].Time != "全天" || events[1].Time != "17:00" {
		t.Fatalf("events: %+v, %v", events, err)
	}
	if events, err := store.ExternalEvents("2026-12-18", zone); err != nil || len(events) != 1 || events[0].Title != "出差" {
		t.Fatalf("multi-day event: %+v, %v", events, err)
	}
}
