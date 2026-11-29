package main

import (
	"strings"
	"testing"

	"todox/internal/todo"
)

func TestTitleAndSourcePhonetics(t *testing.T) {
	index := phoneticIndex([]todo.Task{{ID: 1, Title: "整理桌面", Source: "工作"}})
	for _, query := range []string{"zhenglizhuomian", "zlzm", "gongzuo", "gz"} {
		if !strings.Contains(index[1], query) {
			t.Fatalf("missing %q from the search index %q", query, index[1])
		}
	}
}
