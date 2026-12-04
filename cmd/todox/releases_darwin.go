package main

import (
	"runtime"
)

var buildChannel string

func isPreviewBuild() bool { return buildChannel == "preview" }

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

func (release todoRelease) executable() (todoReleaseAsset, bool) {
	return macAsset(release)
}
