package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	todoGitHub         = "https://github.com/Yuands9/todox"
	todoCNB            = "https://cnb.cool/yuands9/todox"
	todoReleaseAPI     = "https://api.github.com/repos/Yuands9/todox/releases"
	updateStartupDelay = 10 * time.Second
	updateInterval     = 6 * time.Hour
)

var todoVersion = "0.2.28"
var todoBuild = "本地开发构建"

type todoRelease struct {
	Tag        string    `json:"tag_name"`
	Notes      string    `json:"body"`
	Published  time.Time `json:"published_at"`
	Draft      bool      `json:"draft"`
	PreRelease bool      `json:"prerelease"`
	Assets     []todoReleaseAsset
	Mirror     bool `json:"-"`
}

type todoReleaseAsset struct {
	Name, Digest, State string
	Size                int64
	URL                 string `json:"browser_download_url"`
}

var todoReleaseHTTP = &http.Client{
	Transport:     todoUpdateTransport,
	Timeout:       12 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func readTodoReleasePage(ctx context.Context, target string) ([]todoRelease, bool, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, false, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "TodoX/"+todoVersion)
	response, err := todoReleaseHTTP.Do(request)
	if err != nil {
		return nil, false, fmt.Errorf("无法连接发布服务器：%w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil, false, fmt.Errorf("暂时无法读取 TodoX 的 GitHub 发布仓库")
	}
	if response.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("无法读取发布记录（HTTP %d）", response.StatusCode)
	}
	var releases []todoRelease
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&releases); err != nil {
		return nil, false, fmt.Errorf("无法读取发布记录：%w", err)
	}
	more := slices.ContainsFunc(response.Header.Values("Link"), func(link string) bool {
		return strings.Contains(link, `rel="next"`)
	})
	return releases, more, nil
}

func readTodoReleases(ctx context.Context, target string) ([]todoRelease, error) {
	releases, _, err := readTodoReleasePage(ctx, target)
	if err != nil {
		return nil, err
	}
	var stable []todoRelease
	for _, release := range releases {
		if !release.Draft && !release.PreRelease && release.Tag != "" {
			stable = append(stable, release)
		}
	}
	slices.SortStableFunc(stable, func(a, b todoRelease) int {
		left, _ := releaseVersion(a.Tag)
		right, _ := releaseVersion(b.Tag)
		for i := range left {
			if left[i] != right[i] {
				if left[i] > right[i] {
					return -1
				}
				return 1
			}
		}
		return 0
	})
	return stable, nil
}

func releaseVersion(tag string) ([3]int, bool) {
	var version [3]int
	parts := strings.Split(strings.TrimPrefix(tag, "v"), ".")
	if len(parts) != len(version) {
		return version, false
	}
	for i, part := range parts {
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 || strconv.Itoa(value) != part {
			return version, false
		}
		version[i] = value
	}
	return version, true
}

func newerThanTodo(tag string) bool {
	version, valid := releaseVersion(tag)
	if !valid {
		return false
	}
	current, _ := releaseVersion(todoVersion)
	for i, value := range version {
		if value != current[i] {
			return value > current[i]
		}
	}
	return false
}
