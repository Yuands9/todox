//go:build windows || darwin

package main

import (
	"testing"
	"time"

	"todox/internal/todo"
)

func TestSaveQuickEntry(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m := &model{store: store, settings: todo.DefaultSettings()}
	due := time.Now().AddDate(0, 0, 1).Format(todo.DateLayout)

	form := &taskForm{task: todo.Task{Title: "明天 上午9点 提醒发周报"}}
	m.draft = form
	m.saveTask(form)
	if len(m.tasks) != 1 || m.tasks[0].Title != "发周报" || m.tasks[0].Due != due ||
		time.Unix(m.tasks[0].ReminderAt, 0).Format(todo.TimestampLayout) != due+" 09:00" {
		t.Fatalf("quick entry save: %+v", m.tasks)
	}
	title := "明天 发周报"
	form = &taskForm{task: todo.Task{Title: title}, literalTitle: title}
	m.draft = form
	m.saveTask(form)
	if len(m.tasks) != 2 || m.tasks[0].Title != title || m.tasks[0].Due != "" || m.tasks[0].ReminderAt != 0 {
		t.Fatalf("save literal title: %+v", m.tasks)
	}
	manualDue := time.Now().AddDate(0, 0, 2).Format(todo.DateLayout)
	form = &taskForm{task: todo.Task{Title: "明天 9:00 提醒发周报", Due: manualDue}}
	m.draft = form
	m.saveTask(form)
	if len(m.tasks) != 3 || m.tasks[0].Due != manualDue || m.tasks[0].Title != "发周报" {
		t.Fatalf("save with manually set due date: %+v", m.tasks)
	}
}
