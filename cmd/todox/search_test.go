//go:build windows || darwin

package main

import (
	"strings"
	"testing"

	"todox/internal/todo"
)

func TestTitleAndSourcePhonetics(t *testing.T) {
	index := taskPhonetics(todo.Task{Title: "整理桌面", Source: "工作"})
	for _, query := range []string{"zhenglizhuomian", "zlzm", "gongzuo", "gz"} {
		if !strings.Contains(index, query) {
			t.Fatalf("missing %q from the search index %q", query, index)
		}
	}
}
