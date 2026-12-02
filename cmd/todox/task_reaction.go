package main

import (
	"strings"

	"todox/internal/desktop"
	"todox/internal/todo"
)

func taskStateReaction(before, after todo.State) desktop.BallReaction {
	if before != after {
		switch after {
		case todo.Active:
			return desktop.BallStarted
		case todo.Done:
			return desktop.BallCompleted
		case todo.Paused:
			return desktop.BallPaused
		}
	}
	return 0
}

func taskSaveReaction(before, after todo.Task) desktop.BallReaction {
	if reaction := taskStateReaction(before.State, after.State); reaction != 0 {
		return reaction
	}
	if len(after.Steps) == 0 {
		return 0
	}
	// Editors retain each stored position until save, including when a row
	// before it is removed. New rows have no stored position.
	done := make(map[int]bool, len(before.Steps))
	for _, step := range before.Steps {
		if step.Position >= 0 {
			done[step.Position] = step.Done
		}
	}
	for _, step := range after.Steps {
		if step.Done && !done[step.Position] && strings.TrimSpace(step.Title) != "" {
			return desktop.BallStepCompleted
		}
	}
	return 0
}
