//go:build windows || darwin

package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func TestWorkbenchCalendarAlignsWeekdaysAndKeepsScheduling(t *testing.T) {
	for _, width := range []int{660, 1040} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			store, err := todo.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			month := time.Date(2026, time.December, 1, 0, 0, 0, 0, time.Local)
			const originalDue = "2026-12-03"
			task := todo.Task{Title: "日历排期待办", Due: originalDue, Urgent: true}
			task.ID, err = store.Save(task, month)
			if err != nil {
				t.Fatal(err)
			}
			tasks := []todo.Task{task}
			for id := int64(100); id <= 110; id++ {
				tasks = append(tasks, todo.Task{ID: id, Title: "当天已有排期", Due: originalDue})
			}
			m := &model{store: store, theme: seriesTheme(false), tab: "日历", filter: "全部",
				calendarMonth: month, calendarDay: month.AddDate(0, 0, 2), tasks: tasks}
			page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, false) }})
			session, err := headless.Open(ui.Configure(page, app.Config{Width: width, Height: 660}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			bounds := func(name string) gfx.Rect {
				t.Helper()
				hit, err := session.Locate(name)
				if err != nil {
					t.Fatal(err)
				}
				return hit.Bounds
			}
			headerCenters := make(map[string]float32)
			for _, label := range session.Snapshot().Labels {
				if len([]rune(label.Value)) == 1 {
					headerCenters[label.Value] = label.Bounds.X + label.OriginX + label.FontSize/2
				}
			}
			first := calendarFirstDay(month)
			for day, name := range calendarWeekdays {
				base := bounds("button:" + first.AddDate(0, 0, day).Format(todo.DateLayout))
				center, found := headerCenters[name]
				if !found || base.X+base.Width/2 < center-1 || base.X+base.Width/2 > center+1 {
					t.Fatalf("weekday %s does not align with its date cells: header=%g, cell=%+v", name, center, base)
				}
				for week := 1; week < 6; week++ {
					key := first.AddDate(0, 0, week*7+day).Format(todo.DateLayout)
					cell := bounds("button:" + key)
					if cell.X != base.X || cell.Width != base.Width || cell.Height != base.Height {
						t.Fatalf("date %s breaks column %s: first=%+v, actual=%+v", key, name, base, cell)
					}
				}
			}
			if err := session.ClickLabel("安排 " + task.Title); err != nil {
				t.Fatal(err)
			}
			const newDue = "2026-12-11"
			if err := session.ClickLabel("button:" + newDue); err != nil {
				t.Fatal(err)
			}
			if saved, err := store.Task(task.ID); err != nil || saved.Due != newDue || m.schedulingTaskID != 0 {
				t.Fatalf("calendar did not schedule the selected task: due=%q, %v", saved.Due, err)
			}
			if err := session.ClickLabel("button:撤销排期"); err != nil {
				t.Fatal(err)
			}
			if saved, err := store.Task(task.ID); err != nil || saved.Due != originalDue {
				t.Fatalf("undo did not restore the due date: due=%q, %v", saved.Due, err)
			}
			const draggedDue = "2026-12-09"
			from, to := bounds("安排 "+task.Title), bounds("button:"+draggedDue)
			if err := session.Press(from.X+from.Width/2, from.Y+from.Height/2); err != nil {
				t.Fatal(err)
			}
			if err := session.Move(to.X+to.Width/2, to.Y+to.Height/2); err != nil {
				t.Fatal(err)
			}
			if err := session.Release(to.X+to.Width/2, to.Y+to.Height/2); err != nil {
				t.Fatal(err)
			}
			if saved, err := store.Task(task.ID); err != nil || saved.Due != draggedDue {
				t.Fatalf("calendar drop did not schedule the task: due=%q, %v", saved.Due, err)
			}
			if err := session.ClickLabel("button:下月"); err != nil {
				t.Fatal(err)
			}
			if m.calendarMonth.Month() != time.January || !session.HasText("2027 年 01 月") {
				t.Fatal("next-month control did not switch the visible calendar")
			}
			if err := session.ClickLabel("button:周视图"); err != nil {
				t.Fatal(err)
			}
			if !m.calendarWeek || !session.HasText("2026-12-28 至 01-03") {
				t.Fatal("week view did not retain the current month position")
			}
			bounds("button:2027-01-01")
			if _, err := session.Locate("button:2027-01-04"); err == nil {
				t.Fatal("day from the next week is visible")
			}
			if err := session.ClickLabel("button:下周"); err != nil {
				t.Fatal(err)
			}
			bounds("button:2027-01-04")
		})
	}
}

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
