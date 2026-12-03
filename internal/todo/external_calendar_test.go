package todo

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestCalendarSubscriptionReusesCacheAndKeepsEventsOnFailure(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var requests atomic.Int32
	var failing atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if failing.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:sync\r\nSUMMARY:订阅例会\r\nDTSTART:20261203T090000Z\r\nRRULE:FREQ=DAILY;COUNT=3\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	}))
	defer server.Close()
	previous := calendarClient
	client := server.Client()
	client.CheckRedirect, client.Timeout = previous.CheckRedirect, previous.Timeout
	calendarClient = client
	defer func() { calendarClient = previous }()
	if err := store.SetCalendarSubscription(server.URL); err != nil {
		t.Fatal(err)
	}
	for _, day := range []string{"2026-12-03", "2026-12-04"} {
		agenda := store.CalendarAgenda(context.Background(), day, time.UTC, false)
		if len(agenda.Events) != 1 || agenda.Events[0].Title != "订阅例会" || agenda.Problem != "" {
			t.Fatalf("subscription on %s: %+v", day, agenda)
		}
	}
	if count := requests.Load(); count != 1 {
		t.Fatalf("moving between dates re-downloaded the feed %d times", count)
	}
	failing.Store(true)
	agenda := store.CalendarAgenda(context.Background(), "2026-12-05", time.UTC, true)
	if len(agenda.Events) != 1 || agenda.Problem == "" || requests.Load() != 2 {
		t.Fatalf("failed refresh discarded the recent feed: %+v", agenda)
	}
	if err := store.SetCalendarSubscription(""); err != nil {
		t.Fatal(err)
	}
	if agenda := store.CalendarAgenda(context.Background(), "2026-12-05", time.UTC, false); len(agenda.Events) != 0 || agenda.Problem != "" {
		t.Fatalf("removed subscription still visible: %+v", agenda)
	}
}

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
