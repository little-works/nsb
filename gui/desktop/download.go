package desktop

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"nsb/core"
)

type DownloadProgress struct{ Downloaded, Total atomic.Int64 }
type Release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Size   int64  `json:"size"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

// githubRequest attaches GITHUB_TOKEN to GitHub hosts, covering the release API and asset downloads.
func githubRequest(ctx context.Context, raw string) (*http.Request, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "NSB/0.1.0")
	u, e := neturl.Parse(raw)
	if e != nil {
		return req, nil
	}
	h := u.Hostname()
	if h != "github.com" && !strings.HasSuffix(h, ".github.com") && h != "githubusercontent.com" && !strings.HasSuffix(h, ".githubusercontent.com") {
		return req, nil
	}
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req, nil
}

func githubDownload(ctx context.Context, url string, limit int64, progress *DownloadProgress) ([]byte, error) {
	req, e := githubRequest(ctx, url)
	if e != nil {
		return nil, e
	}
	resp, e := (&http.Client{Timeout: 10 * time.Minute}).Do(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		if resp.StatusCode == http.StatusForbidden && os.Getenv("GITHUB_TOKEN") == "" {
			return nil, fmt.Errorf("GitHub HTTP 403: set GITHUB_TOKEN to raise the quota")
		}
		return nil, fmt.Errorf("GitHub HTTP %d", resp.StatusCode)
	}
	if progress != nil {
		progress.Total.Store(resp.ContentLength)
		progress.Downloaded.Store(0)
	}
	var b bytes.Buffer
	reader := io.LimitReader(resp.Body, limit+1)
	buf := make([]byte, 64<<10)
	for {
		n, err := reader.Read(buf)
		if n > 0 {
			b.Write(buf[:n])
			if progress != nil {
				progress.Downloaded.Add(int64(n))
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if int64(b.Len()) > limit {
		return nil, fmt.Errorf("download exceeds limit")
	}
	return b.Bytes(), nil
}
func LatestRelease(ctx context.Context) (Release, error) {
	var release Release
	b, e := githubDownload(ctx, "https://api.github.com/repos/SagerNet/sing-box/releases/latest", 2<<20, nil)
	if e != nil {
		return release, e
	}
	e = json.Unmarshal(b, &release)
	return release, e
}
func (k *Kernel) Download(ctx context.Context, progress *DownloadProgress) error {
	binary, e := k.fetchBinary(ctx, progress)
	if e != nil {
		return e
	}
	return k.Install(ctx, binary)
}

// fetchBinary downloads and verifies the release archive without touching the running kernel.
func (k *Kernel) fetchBinary(ctx context.Context, progress *DownloadProgress) ([]byte, error) {
	release, e := LatestRelease(ctx)
	if e != nil {
		return nil, e
	}
	osName, arch := runtime.GOOS, runtime.GOARCH
	ext := ".tar.gz"
	if osName == "windows" {
		ext = ".zip"
	}
	name := assetName(release.Tag, osName, arch)
	var archiveURL, checksumURL, digest string
	var expectedSize int64
	for _, a := range release.Assets {
		if a.Name == name {
			archiveURL, expectedSize, digest = a.URL, a.Size, a.Digest
		}
		if strings.Contains(a.Name, "checksum") {
			checksumURL = a.URL
		}
	}
	if archiveURL == "" {
		return nil, fmt.Errorf("no sing-box release for %s/%s", osName, arch)
	}
	var checksums []byte
	if !strings.HasPrefix(digest, "sha256:") && checksumURL != "" {
		if checksums, e = githubDownload(ctx, checksumURL, 2<<20, nil); e != nil {
			return nil, e
		}
	}
	expected := assetChecksum(digest, checksums, name)
	if len(checksums) > 0 && expected == "" {
		return nil, fmt.Errorf("checksum for %s not found", name)
	}
	if expected != "" && len(expected) != 64 {
		return nil, fmt.Errorf("invalid checksum for %s", name)
	}
	archivePath := filepath.Join(k.dir, "tmp", name)
	archive, cached := cachedArchive(archivePath, expectedSize)
	if cached && expected != "" && sha256hex(archive) != expected {
		_ = os.Remove(archivePath)
		archive, cached = nil, false
	}
	if cached {
		if progress != nil {
			progress.Total.Store(int64(len(archive)))
			progress.Downloaded.Store(int64(len(archive)))
		}
	} else {
		archive, e = githubDownload(ctx, archiveURL, 256<<20, progress)
		if e != nil {
			return nil, e
		}
		if expectedSize > 0 && int64(len(archive)) != expectedSize {
			return nil, fmt.Errorf("download size mismatch")
		}
		if expected != "" && sha256hex(archive) != expected {
			return nil, fmt.Errorf("sing-box checksum mismatch")
		}
		if e = core.AtomicWrite(archivePath, archive); e != nil {
			return nil, e
		}
	}
	binary, e := extractBinary(archive, ext)
	if e != nil {
		return nil, e
	}
	return binary, nil
}

// assetChecksum prefers the GitHub asset digest and falls back to a checksums asset.
func assetChecksum(digest string, checksums []byte, name string) string {
	if strings.HasPrefix(digest, "sha256:") {
		return strings.ToLower(strings.TrimPrefix(digest, "sha256:"))
	}
	for _, line := range strings.Split(string(checksums), "\n") {
		parts := strings.Fields(line)
		if len(parts) >= 2 && strings.TrimPrefix(parts[1], "*") == name {
			return strings.ToLower(parts[0])
		}
	}
	return ""
}

// assetName matches the release asset naming, where 32-bit ARM is published as armv7.
func assetName(version, osName, arch string) string {
	if arch == "arm" {
		arch = "armv7"
	}
	ext := ".tar.gz"
	if osName == "windows" {
		ext = ".zip"
	}
	return "sing-box-" + strings.TrimPrefix(version, "v") + "-" + osName + "-" + arch + ext
}

// cachedArchive reuses a previously downloaded release when its size matches the published asset.
func cachedArchive(path string, size int64) ([]byte, bool) {
	if size <= 0 {
		return nil, false
	}
	info, e := os.Stat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() != size {
		return nil, false
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, false
	}
	return b, true
}

func sha256hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (k *Kernel) Install(ctx context.Context, binary []byte) error {
	if k.Running() {
		return fmt.Errorf("stop the kernel before installing an update")
	}
	if e := os.MkdirAll(filepath.Dir(k.Binary()), 0700); e != nil {
		return e
	}
	stage, e := os.CreateTemp(filepath.Dir(k.Binary()), "sing-box-*.exe")
	if e != nil {
		return e
	}
	staged := stage.Name()
	defer os.Remove(staged)
	if _, e = stage.Write(binary); e != nil {
		stage.Close()
		return e
	}
	if e = stage.Close(); e != nil {
		return e
	}
	if e = makeExecutable(staged); e != nil {
		return e
	}
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	check := exec.CommandContext(checkCtx, staged, "version")
	hideCommand(check)
	if output, err := check.Output(); err != nil || !strings.Contains(string(output), "sing-box") {
		return fmt.Errorf("downloaded kernel failed its version check")
	}
	if old, err := os.ReadFile(k.Binary()); err == nil {
		if e = core.AtomicWrite(k.Binary()+".previous", old); e != nil {
			return e
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if e = core.AtomicWrite(k.Binary(), binary); e != nil {
		return e
	}
	return makeExecutable(k.Binary())
}
func extractBinary(data []byte, ext string) ([]byte, error) {
	read := func(r io.Reader) ([]byte, error) {
		b, e := io.ReadAll(io.LimitReader(r, 128<<20+1))
		if len(b) > 128<<20 {
			return nil, fmt.Errorf("kernel binary too large")
		}
		return b, e
	}
	if ext == ".zip" {
		z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if e != nil {
			return nil, e
		}
		for _, f := range z.File {
			if path.Base(f.Name) == "sing-box.exe" && !f.FileInfo().IsDir() {
				r, e := f.Open()
				if e != nil {
					return nil, e
				}
				b, e := read(r)
				r.Close()
				return b, e
			}
		}
	} else {
		g, e := gzip.NewReader(bytes.NewReader(data))
		if e != nil {
			return nil, e
		}
		defer g.Close()
		t := tar.NewReader(g)
		for {
			h, e := t.Next()
			if e == io.EOF {
				break
			}
			if e != nil {
				return nil, e
			}
			if path.Base(h.Name) == "sing-box" && h.Typeflag == tar.TypeReg {
				return read(t)
			}
		}
	}
	return nil, fmt.Errorf("archive contains no sing-box binary")
}
