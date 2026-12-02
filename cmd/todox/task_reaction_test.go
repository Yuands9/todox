package main

import (
	"testing"

	"todox/internal/desktop"
	"todox/internal/todo"
)

func TestTaskSaveReaction(t *testing.T) {
	done := todo.Step{Position: 3, Title: "已保存的步骤", Done: true}
	open := todo.Step{Position: 5, Title: "另一条步骤"}
	older := todo.Task{State: todo.Pending, Steps: []todo.Step{done, open}}
	newlyDone := open
	newlyDone.Done = true
	for _, tc := range []struct {
		name  string
		after todo.Task
		want  desktop.BallReaction
	}{
		{"started", todo.Task{State: todo.Active}, desktop.BallStarted},
		{"completed with a step", todo.Task{State: todo.Done, Steps: []todo.Step{newlyDone}}, desktop.BallCompleted},
		{"paused", todo.Task{State: todo.Paused}, desktop.BallPaused},
		{"step checked while another removed", todo.Task{Steps: []todo.Step{newlyDone}}, desktop.BallStepCompleted},
		{"new checked step", todo.Task{Steps: []todo.Step{{Position: -1, Title: "新增", Done: true}}}, desktop.BallStepCompleted},
		{"blank step", todo.Task{Steps: []todo.Step{{Position: -1, Title: " ", Done: true}}}, 0},
		{"unchecked", todo.Task{Steps: []todo.Step{open}}, 0},
		{"reordered and renamed", todo.Task{Steps: []todo.Step{open, {Position: done.Position, Title: "更名", Done: true}}}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := taskSaveReaction(older, tc.after); got != tc.want {
				t.Errorf("got %d, want %d", got, tc.want)
			}
		})
	}
	for _, state := range []todo.State{todo.Pending, todo.Active, todo.Done, todo.Paused} {
		if taskStateReaction(state, state) != 0 {
			t.Fatalf("unchanged state %v played a reaction", state)
		}
	}
}
