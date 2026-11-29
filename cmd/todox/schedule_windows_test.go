package main

import (
	"testing"
	"time"

	"todox/internal/todo"
)

func TestExternalScheduleKeepsDraftInSync(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now()
	first := now.AddDate(0, 0, 1).Format(todo.DateLayout)
	scheduled := now.AddDate(0, 0, 2).Format(todo.DateLayout)
	local := now.AddDate(0, 0, 3).Format(todo.DateLayout)
	id, err := store.Save(todo.Task{Title: "排期测试", Due: first}, now)
	if err != nil {
		t.Fatal(err)
	}
	m := &model{store: store}
	m.reload()
	if !m.openTask(id) || !m.setDue(id, scheduled) {
		t.Fatalf("could not open and schedule the task: %s", m.problem)
	}
	if m.draft.task.Due != scheduled || m.draft.dirty() {
		t.Fatal("the external date did not update the untouched draft field")
	}
	m.undoScheduling()
	if m.draft.task.Due != first || m.draft.dirty() {
		t.Fatal("undo did not restore the draft date")
	}
	m.draft.task.Due = local
	if !m.setDue(id, scheduled) || m.draft.task.Due != local || m.draft.original.Due != scheduled || !m.draft.dirty() {
		t.Fatal("external scheduling discarded an explicitly edited draft date")
	}
}
