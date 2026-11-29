package main

import (
	"strings"
	"unicode"

	pinyin "github.com/mozillazg/go-pinyin"
	"todox/internal/todo"
)

func phoneticIndex(tasks []todo.Task) map[int64]string {
	index := make(map[int64]string, len(tasks))
	full := pinyin.NewArgs()
	full.Fallback = func(value rune, _ pinyin.Args) []string {
		if unicode.IsLetter(value) || unicode.IsDigit(value) {
			return []string{string(unicode.ToLower(value))}
		}
		return nil
	}
	initials := full
	initials.Style = pinyin.FirstLetter
	for _, task := range tasks {
		index[task.ID] = strings.Join([]string{
			strings.Join(pinyin.LazyPinyin(task.Title, full), ""),
			strings.Join(pinyin.LazyPinyin(task.Title, initials), ""),
			strings.Join(pinyin.LazyPinyin(task.Source, full), ""),
			strings.Join(pinyin.LazyPinyin(task.Source, initials), ""),
		}, "\n")
	}
	return index
}
