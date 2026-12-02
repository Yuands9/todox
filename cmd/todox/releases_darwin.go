package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"runtime"
	"strings"
)

func macProduct() (string, string) {
	if buildChannel == "preview" {
		return "TodoX-Preview", "io.github.yuands9.todox.preview"
	}
	return "TodoX", "io.github.yuands9.todox"
}

func macAsset(release todoRelease) (todoReleaseAsset, bool) {
	product, _ := macProduct()
	if release.Draft || release.PreRelease || !newerThanTodo(release.Tag) {
		return todoReleaseAsset{}, false
	}
	for _, name := range []string{product + "-macos-" + runtime.GOARCH + ".zip", product + "-macos-universal.zip"} {
		for _, a := range release.Assets {
			hash, ok := strings.CutPrefix(a.Digest, "sha256:")
			digest, err := hex.DecodeString(hash)
			if ok && err == nil && len(digest) == sha256.Size && a.Size > 0 && a.Size <= maxUpdateBytes &&
				a.Name == name && a.State == "uploaded" && a.URL == todoGitHub+"/releases/download/"+release.Tag+"/"+name {
				return a, true
			}
		}
	}
	return todoReleaseAsset{}, false
}

func findMacRelease(ctx context.Context, tag string) (todoRelease, todoReleaseAsset, error) {
	releases, err := readTodoReleases(ctx, todoReleaseAPI+"?per_page=20")
	for _, release := range releases {
		if tag != "" && tag != release.Tag {
			continue
		}
		if asset, ok := macAsset(release); ok {
			return release, asset, nil
		}
	}
	return todoRelease{}, todoReleaseAsset{}, err
}

func macRelease() (any, error) {
	release, _, err := findMacRelease(macContext, "")
	if err != nil || release.Tag == "" {
		return map[string]string{}, err
	}
	return map[string]string{"tag": release.Tag, "notes": release.Notes, "url": todoGitHub + "/releases/tag/" + release.Tag}, nil
}
