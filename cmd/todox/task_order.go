package main

import (
	"cmp"

	"todox/internal/todo"
)

func compareTaskOrder(a, b todo.Task, sortByDue bool) int {
	aDone, bDone := a.State == todo.Done, b.State == todo.Done
	if aDone != bDone {
		if aDone {
			return 1
		}
		return -1
	}
	if aDone {
		if order := cmp.Compare(b.CompletedAt, a.CompletedAt); order != 0 {
			return order
		}
	} else {
		if a.Urgent != b.Urgent {
			if a.Urgent {
				return -1
			}
			return 1
		}
		if sortByDue {
			if order := compareDue(a, b); order != 0 {
				return order
			}
		}
	}
	if order := cmp.Compare(b.CreatedAt, a.CreatedAt); order != 0 {
		return order
	}
	return cmp.Compare(b.ID, a.ID)
}

func compareDue(a, b todo.Task) int {
	if a.Due == "" && b.Due != "" {
		return 1
	}
	if b.Due == "" && a.Due != "" {
		return -1
	}
	return cmp.Compare(a.Due, b.Due)
}
