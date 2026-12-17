package server

// mihomo bootstrap: the proxy pool needs the mihomo core, but Windows
// installers and source checkouts do not ship it. Previously enabling the pool
// only failed with "找不到 mihomo", leaving the whole feature unusable.
// ensureMihomoBinary downloads the pinned official release once, verifies the
// SHA-256, extracts it under <dataDir>/tools/mihomo/ and returns its path.

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const mihomoPinnedVersion = "v1.19.35"

type mihomoRelease struct {
	asset  string
	sha256 string
}

// Digests are of the official GitHub release assets (not of the extracted
// binaries). Update both the version and these digests together.
var mihomoPinnedReleases = map[string]mihomoRelease{
	"windows/amd64": {"mihomo-windows-amd64-v1.19.35.zip", "802bfedf75c9ae55dbf8140941467dffb38750e802a2332dc3f6ad66fc436a18"},
	"linux/amd64":   {"mihomo-linux-amd64-v1.19.35.gz", "1230ba33f77f9da3a79583a4ebaacf12c4fb61884a4e9f178e96ced3f685f72a"},
	"linux/arm64":   {"mihomo-linux-arm64-v1.19.35.gz", "c905e5b269be631c0b0335ea23e26693d168f01ffc6bedcd818f6e7fa86fcf94"},
	"darwin/amd64":  {"mihomo-darwin-amd64-v1.19.35.gz", "ead02f9ad65da4d19419a28010c5b08196af80a7861bf947a8eb58682879c0b1"},
	"darwin/arm64":  {"mihomo-darwin-arm64-v1.19.35.gz", "82964a173f0c8741e22cf361dd9b78da1e8840c02ec0a1af6b5aa849a684aed7"},
}

var mihomoEnsureMu sync.Mutex

func mihomoBinaryName() string {
	name := "mihomo-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

func (s *Server) ensureMihomoBinary() (string, error) {
	if p := s.mihomoBin(); p != "" {
		return p, nil
	}
	mihomoEnsureMu.Lock()
	defer mihomoEnsureMu.Unlock()
	if p := s.mihomoBin(); p != "" {
		return p, nil
	}
	key := runtime.GOOS + "/" + runtime.GOARCH
	rel, ok := mihomoPinnedReleases[key]
	if !ok {
		return "", fmt.Errorf("找不到 mihomo，且当前平台 %s 没有内置下载清单；请手动把 %s 放到 %s", key, mihomoBinaryName(), filepath.Join(s.dataDir, "tools", "mihomo"))
	}
	dir := filepath.Join(s.dataDir, "tools", "mihomo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建 mihomo 目录失败: %w", err)
	}
	final := filepath.Join(dir, mihomoBinaryName())
	url := "https://github.com/MetaCubeX/mihomo/releases/download/" + mihomoPinnedVersion + "/" + rel.asset
	log.Printf("[proxy-pool] 未找到 mihomo，开始下载 %s", url)
	client := &http.Client{Timeout: 5 * time.Minute}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "ARTEX-mihomo-bootstrap")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("下载 mihomo 失败（可手动放置到 %s）: %w", final, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载 mihomo 返回 HTTP %d（可手动放置到 %s）", resp.StatusCode, final)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 160<<20))
	if err != nil {
		return "", fmt.Errorf("读取 mihomo 下载失败: %w", err)
	}
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if got != rel.sha256 {
		return "", fmt.Errorf("mihomo 下载校验失败：期望 sha256 %s，实际 %s", rel.sha256, got)
	}
	tmp := final + ".download"
	_ = os.Remove(tmp)
	var bin []byte
	if strings.HasSuffix(rel.asset, ".zip") {
		zr, zerr := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if zerr != nil {
			return "", fmt.Errorf("mihomo 压缩包无效: %w", zerr)
		}
		for _, f := range zr.File {
			if strings.EqualFold(filepath.Base(f.Name), mihomoBinaryName()) && !f.FileInfo().IsDir() {
				rc, oerr := f.Open()
				if oerr != nil {
					return "", oerr
				}
				bin, err = io.ReadAll(io.LimitReader(rc, 128<<20))
				rc.Close()
				break
			}
		}
	} else {
		gz, gerr := gzip.NewReader(bytes.NewReader(data))
		if gerr != nil {
			return "", fmt.Errorf("mihomo 压缩包无效: %w", gerr)
		}
		bin, err = io.ReadAll(io.LimitReader(gz, 128<<20))
		gz.Close()
	}
	if err != nil {
		return "", fmt.Errorf("解压 mihomo 失败: %w", err)
	}
	if len(bin) == 0 {
		return "", fmt.Errorf("mihomo 压缩包里没有 %s", mihomoBinaryName())
	}
	if err := os.WriteFile(tmp, bin, 0o755); err != nil {
		return "", err
	}
	_ = os.Chmod(tmp, 0o755)
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("安装 mihomo 失败: %w", err)
	}
	log.Printf("[proxy-pool] mihomo %s 已安装到 %s", mihomoPinnedVersion, final)
	return final, nil
}
