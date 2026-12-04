//go:build windows || darwin

package main

import (
	"testing"
	"time"

	"todox/internal/todo"
)

func TestQuietEndBoundaries(t *testing.T) {
	location := time.FixedZone("local", 8*60*60)
	parse := func(value string) time.Time {
		t.Helper()
		if value == "" {
			return time.Time{}
		}
		at, err := time.ParseInLocation(todo.TimestampLayout, value, location)
		if err != nil {
			t.Fatal(err)
		}
		return at
	}
	for _, test := range []struct {
		name, start, end, now, want string
	}{
		{"before same-day start", "09:00", "17:30", "2026-12-01 08:59", ""},
		{"at same-day start", "09:00", "17:30", "2026-12-01 09:00", "2026-12-01 17:30"},
		{"at same-day end", "09:00", "17:30", "2026-12-01 17:30", ""},
		{"at overnight start", "23:01", "08:00", "2026-12-01 23:01", "2026-12-02 08:00"},
		{"at midnight", "23:01", "08:00", "2026-12-02 00:00", "2026-12-02 08:00"},
		{"at overnight end", "23:01", "08:00", "2026-12-02 08:00", ""},
		{"disabled", "", "", "2026-12-02 00:00", ""},
		{"equal endpoints", "08:00", "08:00", "2026-12-02 08:00", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			settings := todo.Settings{QuietStart: test.start, QuietEnd: test.end}
			if got, want := quietEnd(settings, parse(test.now)), parse(test.want); !got.Equal(want) {
				t.Fatalf("quietEnd = %v, want %v", got, want)
			}
		})
	}
}
