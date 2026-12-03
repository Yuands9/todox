package main

import (
	"context"
	"runtime"
)

func macProduct() (string, string) {
	if buildChannel == "preview" {
		return "TodoX-Preview", "io.github.yuands9.todox.preview"
	}
	return "TodoX", "io.github.yuands9.todox"
}

func macAsset(release todoRelease) (todoReleaseAsset, bool) {
	product, _ := macProduct()
	for _, name := range []string{product + "-macos-" + runtime.GOARCH + ".zip", product + "-macos-universal.zip"} {
		if asset, ok := release.updateAsset(name); ok {
			return asset, true
		}
	}
	return todoReleaseAsset{}, false
}

func findMacRelease(ctx context.Context, tag string) (todoRelease, todoReleaseAsset, error) {
	releases, err := checkTodoReleases(ctx, tag)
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
	return map[string]string{"tag": release.Tag, "notes": release.Notes, "url": release.pageURL()}, nil
}
