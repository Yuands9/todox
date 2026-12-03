package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type updateTestTransport func(*http.Request) (*http.Response, error)

func (transport updateTestTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestUpdateClientsUseRequestContextForProxyLookup(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, route := range []struct {
		name, address string
		client        *http.Client
	}{
		{"检查更新", todoReleaseAPI, todoReleaseHTTP},
		{"GitHub 下载", todoGitHub, githubUpdateHTTP},
		{"CNB 下载", todoCNB, cnbUpdateHTTP},
	} {
		t.Run(route.name, func(t *testing.T) {
			transport, ok := route.client.Transport.(*http.Transport)
			if !ok || transport.Proxy == nil {
				t.Fatal("the update client has no proxy resolver")
			}
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, route.address, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := transport.Proxy(request); !errors.Is(err, context.Canceled) {
				t.Fatalf("proxy lookup did not stop after cancellation: %v", err)
			}
		})
	}
}

func TestTodoReleaseUsesCNBWhenGitHubIsUnavailable(t *testing.T) {
	previous := todoReleaseHTTP
	t.Cleanup(func() { todoReleaseHTTP = previous })

	const tag, name = "v99.0.0", "TodoX.exe"
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("todo")))
	page := fmt.Sprintf(`<script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"releasesDetailData":{"release":{
		"tagRef":"refs/tags/%s","assets":[
			{"name":"%s","path":"/yuands9/todox/-/releases/download/%s/%s","hashAlgo":"sha256","hashValue":"%s","sizeInByte":4},
			{"name":"wrong.exe","path":"/another-repository/wrong.exe","hashAlgo":"sha256","hashValue":"%s","sizeInByte":4}
		]}}}}}</script>`, tag, name, tag, name, digest, digest)
	todoReleaseHTTP = &http.Client{
		CheckRedirect: previous.CheckRedirect,
		Transport: updateTestTransport(func(request *http.Request) (*http.Response, error) {
			response := &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Request: request}
			value := ""
			switch request.URL.String() {
			case todoReleaseAPI + "?per_page=20":
				response.StatusCode = http.StatusServiceUnavailable
			case todoCNB + "/-/badge/release.link":
				response.StatusCode = http.StatusFound
				response.Header.Set("Location", cnbReleaseTag+tag)
			case cnbReleaseTag + tag:
				value = page
			default:
				t.Fatalf("unexpected URL %s", request.URL)
			}
			response.Body = io.NopCloser(strings.NewReader(value))
			return response, nil
		}),
	}
	releases, err := checkTodoReleases(t.Context(), "")
	if err != nil || len(releases) != 1 {
		t.Fatalf("CNB release = %+v, %v", releases, err)
	}
	release := releases[0]
	asset, ok := release.updateAsset(name)
	if !ok || !release.Mirror || release.Tag != tag || len(release.Assets) != 1 || asset.Digest != "sha256:"+digest {
		t.Fatalf("invalid CNB update: %+v %+v", release, asset)
	}
}

func TestTodoDownloadRetriesVerifiedPackageOnCNB(t *testing.T) {
	github, cnb := githubUpdateHTTP, cnbUpdateHTTP
	t.Cleanup(func() { githubUpdateHTTP, cnbUpdateHTTP = github, cnb })
	githubUpdateHTTP = &http.Client{Transport: updateTestTransport(func(request *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusBadGateway, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	const content = "todo"
	cnbUpdateHTTP = &http.Client{Transport: updateTestTransport(func(request *http.Request) (*http.Response, error) {
		if request.URL.String() != todoCNB+"/-/releases/download/v99.0.0/TodoX.exe" {
			t.Fatalf("unexpected mirror URL %s", request.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, ContentLength: int64(len(content)),
			Body: io.NopCloser(strings.NewReader(content))}, nil
	})}
	path := filepath.Join(t.TempDir(), "update")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	asset := todoReleaseAsset{Name: "TodoX.exe", Size: int64(len(content)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(content)))}
	switched := false
	if err := downloadTodoRelease(t.Context(), todoRelease{Tag: "v99.0.0"}, asset, path, io.Discard, false, func(mirror bool) {
		switched = mirror
	}); err != nil || !switched {
		t.Fatalf("download did not switch to CNB: %t, %v", switched, err)
	}
	asset.Digest = "sha256:" + strings.Repeat("0", 64)
	if err := downloadTodoRelease(t.Context(), todoRelease{Tag: "v99.0.0"}, asset, path, io.Discard, false, nil); err == nil {
		t.Fatal("accepted a mismatched CNB package")
	}
}
