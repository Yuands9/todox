package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/vivaui/viva/app/proxy"
)

const maxUpdateBytes = 128 << 20

func verifyStagedTodoUpdate(path string, asset todoReleaseAsset) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	digest := sha256.New()
	size, err := io.Copy(digest, io.LimitReader(file, asset.Size+1))
	if err != nil {
		return err
	}
	if size != asset.Size || "sha256:"+hex.EncodeToString(digest.Sum(nil)) != strings.ToLower(asset.Digest) {
		return errors.New("已下载的文件发生变化，请重新下载")
	}
	return validateDesktopUpdate(path)
}

var todoUpdateTransport = func() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = func(request *http.Request) (*url.URL, error) {
		return proxy.SystemProxyContext(request.Context(), request.URL)
	}
	return transport
}()

func updateHTTP(timeout time.Duration, hosts ...string) *http.Client {
	return &http.Client{Transport: todoUpdateTransport, Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 6 || req.URL.Scheme != "https" || req.URL.User != nil {
			return errors.New("更新链接跳转无效")
		}
		for _, host := range hosts {
			if req.URL.Host == host {
				return nil
			}
		}
		return errors.New("更新链接跳转到未知地址")
	}}
}

var githubUpdateHTTP = updateHTTP(3*time.Minute, "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com")

func receiveVerifiedUpdate(ctx context.Context, client *http.Client, target string, asset todoReleaseAsset, path string, progress io.Writer) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("更新服务器返回 HTTP %d", response.StatusCode)
	}
	if response.ContentLength >= 0 && response.ContentLength != asset.Size {
		return errors.New("更新文件大小与发布记录不一致")
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, hash, progress), io.LimitReader(response.Body, asset.Size+1))
	if err != nil {
		return err
	}
	if size != asset.Size || "sha256:"+hex.EncodeToString(hash.Sum(nil)) != strings.ToLower(asset.Digest) {
		return errors.New("更新文件的大小或 SHA-256 校验失败")
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return nil
}
