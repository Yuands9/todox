package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const cnbReleaseTag = todoCNB + "/-/releases/tag/"

var cnbUpdateHTTP = updateHTTP(time.Minute, "cnb.cool", "asset.cnb.cool")
var cnbReleaseData = regexp.MustCompile(`(?s)<script\b[^>]*\bid="__NEXT_DATA__"[^>]*>(.*?)</script>`)

func (release todoRelease) assetURL(name string) string {
	if release.Mirror {
		return todoCNB + "/-/releases/download/" + release.Tag + "/" + name
	}
	return todoGitHub + "/releases/download/" + release.Tag + "/" + name
}

func (release todoRelease) pageURL() string {
	if release.Mirror {
		return cnbReleaseTag + url.PathEscape(release.Tag)
	}
	return todoGitHub + "/releases/tag/" + url.PathEscape(release.Tag)
}

func (release todoRelease) updateAsset(name string) (todoReleaseAsset, bool) {
	if release.Draft || release.PreRelease || !newerThanTodo(release.Tag) {
		return todoReleaseAsset{}, false
	}
	for _, asset := range release.Assets {
		if asset.Name != name || asset.State != "uploaded" || asset.URL != release.assetURL(name) ||
			asset.Size <= 0 || asset.Size > maxUpdateBytes {
			continue
		}
		hash, ok := strings.CutPrefix(asset.Digest, "sha256:")
		if digest, err := hex.DecodeString(hash); ok && err == nil && len(digest) == sha256.Size {
			return asset, true
		}
	}
	return todoReleaseAsset{}, false
}

func checkTodoReleases(ctx context.Context, tag string) ([]todoRelease, error) {
	attempt, cancel := context.WithTimeout(ctx, 6*time.Second)
	releases, err := readTodoReleases(attempt, todoReleaseAPI+"?per_page=20")
	cancel()
	if err == nil {
		if tag == "" {
			return releases, nil
		}
		for _, release := range releases {
			if release.Tag == tag {
				return []todoRelease{release}, nil
			}
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	release, mirrorErr := readCNBTodoRelease(ctx, tag)
	if mirrorErr != nil {
		if err == nil {
			return nil, mirrorErr
		}
		return nil, fmt.Errorf("无法读取发布记录：%w", errors.Join(err, mirrorErr))
	}
	return []todoRelease{release}, nil
}

func readCNBTodoRelease(ctx context.Context, tag string) (todoRelease, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	get := func(target string) (*http.Response, error) {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("User-Agent", "TodoX/"+todoVersion)
		return todoReleaseHTTP.Do(request)
	}
	if tag == "" {
		response, err := get(todoCNB + "/-/badge/release.link")
		if err != nil {
			return todoRelease{}, fmt.Errorf("无法连接 CNB：%w", err)
		}
		response.Body.Close()
		switch response.StatusCode {
		case http.StatusMovedPermanently, http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		default:
			return todoRelease{}, fmt.Errorf("CNB 发布入口返回 HTTP %d", response.StatusCode)
		}
		location, err := response.Location()
		if err != nil || location.User != nil || location.RawQuery != "" || location.Fragment != "" {
			return todoRelease{}, errors.New("CNB 发布入口跳转无效")
		}
		tag, _ = strings.CutPrefix(location.String(), cnbReleaseTag)
	}
	if _, valid := releaseVersion(tag); !valid {
		return todoRelease{}, errors.New("CNB 发布入口未返回正式版本")
	}
	response, err := get(cnbReleaseTag + tag)
	if err != nil {
		return todoRelease{}, fmt.Errorf("无法连接 CNB：%w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return todoRelease{}, fmt.Errorf("CNB 发布页返回 HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if err != nil {
		return todoRelease{}, err
	}
	return parseCNBTodoRelease(body, tag)
}

func parseCNBTodoRelease(body []byte, tag string) (todoRelease, error) {
	var data struct {
		Props struct {
			PageProps struct {
				ReleasesDetailData struct {
					Release struct {
						TagRef, Body          string
						IsPrerelease, IsDraft bool
						PublishedAt           time.Time
						Assets                []struct {
							Name, Path, HashAlgo, HashValue string
							SizeInByte                      int64
						}
					}
				}
			}
		}
	}
	match := cnbReleaseData.FindSubmatch(body)
	if len(match) != 2 || json.Unmarshal(match[1], &data) != nil {
		return todoRelease{}, errors.New("无法读取 CNB 发布信息")
	}
	record := data.Props.PageProps.ReleasesDetailData.Release
	if record.TagRef != "refs/tags/"+tag || record.IsDraft || record.IsPrerelease {
		return todoRelease{}, errors.New("CNB 未提供对应的公开正式版本")
	}
	release := todoRelease{Tag: tag, Notes: record.Body, Published: record.PublishedAt, Mirror: true}
	for _, asset := range record.Assets {
		target := release.assetURL(asset.Name)
		address, err := url.Parse(target)
		if err == nil && address.Path == asset.Path && !strings.ContainsAny(asset.Name, "/?#") {
			release.Assets = append(release.Assets, todoReleaseAsset{
				Name: asset.Name, State: "uploaded", URL: target,
				Size: asset.SizeInByte, Digest: strings.ToLower(asset.HashAlgo + ":" + asset.HashValue),
			})
		}
	}
	return release, nil
}

func downloadTodoRelease(ctx context.Context, release todoRelease, asset todoReleaseAsset, path string, progress io.Writer, preferMirror bool, switched func(bool)) error {
	mirror := release.Mirror || preferMirror
	target := todoCNB + "/-/releases/download/" + release.Tag + "/" + asset.Name
	github := todoGitHub + "/releases/download/" + release.Tag + "/" + asset.Name
	if mirror {
		err := receiveVerifiedUpdate(ctx, cnbUpdateHTTP, target, asset, path, progress)
		if err == nil || ctx.Err() != nil || release.Mirror {
			return err
		}
		if switched != nil {
			switched(false)
		}
		return receiveVerifiedUpdate(ctx, githubUpdateHTTP, github, asset, path, progress)
	}
	err := receiveVerifiedUpdate(ctx, githubUpdateHTTP, github, asset, path, progress)
	if err == nil || ctx.Err() != nil {
		return err
	}
	if switched != nil {
		switched(true)
	}
	mirrorErr := receiveVerifiedUpdate(ctx, cnbUpdateHTTP, target, asset, path, progress)
	if mirrorErr != nil {
		return errors.Join(err, mirrorErr)
	}
	return nil
}
