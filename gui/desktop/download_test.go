package desktop

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestKernelDownloadIntegrityAndPreservation(t *testing.T) {
	k := helperKernel(t)
	original, e := os.ReadFile(k.Binary())
	if e != nil {
		t.Fatal(e)
	}
	var archive bytes.Buffer
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		ext = ".zip"
		z := zip.NewWriter(&archive)
		w, e := z.Create("release/sing-box.exe")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write(original); e != nil {
			t.Fatal(e)
		}
		if e = z.Close(); e != nil {
			t.Fatal(e)
		}
	} else {
		g := gzip.NewWriter(&archive)
		z := tar.NewWriter(g)
		if e = z.WriteHeader(&tar.Header{Name: "release/sing-box", Mode: 0700, Size: int64(len(original))}); e != nil {
			t.Fatal(e)
		}
		if _, e = z.Write(original); e != nil {
			t.Fatal(e)
		}
		if e = z.Close(); e != nil {
			t.Fatal(e)
		}
		if e = g.Close(); e != nil {
			t.Fatal(e)
		}
	}
	name := "sing-box-1.0.0-" + runtime.GOOS + "-" + runtime.GOARCH + ext
	sum := sha256.Sum256(archive.Bytes())
	badChecksum := false
	archiveHits := 0
	transport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = transport })
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var b []byte
		switch {
		case strings.Contains(r.URL.Path, "releases/latest"):
			b = []byte(fmt.Sprintf(`{"tag_name":"v1.0.0","assets":[{"name":%q,"browser_download_url":"https://example.test/archive","size":%d},{"name":"checksums.txt","browser_download_url":"https://example.test/checksums"}]}`, name, archive.Len()))
		case r.URL.Path == "/checksums":
			hash := fmt.Sprintf("%x", sum)
			if badChecksum {
				hash = strings.Repeat("0", 64)
			}
			b = []byte(hash + "  " + name)
		case r.URL.Path == "/archive":
			archiveHits++
			b = archive.Bytes()
		default:
			t.Fatalf("unexpected URL %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b)), Header: make(http.Header), ContentLength: int64(len(b))}, nil
	})
	var progress DownloadProgress
	if e = k.Download(context.Background(), &progress); e != nil {
		t.Fatal(e)
	}
	installed, e := os.ReadFile(k.Binary())
	if e != nil || !bytes.Equal(original, installed) {
		t.Fatal("installed binary mismatch", e)
	}
	if progress.Downloaded.Load() != int64(archive.Len()) {
		t.Fatal("download progress mismatch")
	}
	if backup, e := os.ReadFile(k.Binary() + ".previous"); e != nil || !bytes.Equal(backup, original) {
		t.Fatal("previous kernel not preserved", e)
	}
	cached, e := os.ReadFile(filepath.Join(k.dir, "tmp", name))
	if e != nil || !bytes.Equal(cached, archive.Bytes()) {
		t.Fatal("release archive not cached", e)
	}
	if e = k.Download(context.Background(), &progress); e != nil {
		t.Fatal(e)
	}
	if archiveHits != 1 {
		t.Fatalf("cached release downloaded again: %d", archiveHits)
	}
	badChecksum = true
	if e = k.Download(context.Background(), &progress); e == nil {
		t.Fatal("invalid checksum accepted")
	}
	if archiveHits != 2 {
		t.Fatalf("corrupt cache was not replaced: %d", archiveHits)
	}
	installed, _ = os.ReadFile(k.Binary())
	if !bytes.Equal(original, installed) {
		t.Fatal("failed download replaced working kernel")
	}
}
func TestArchiveExtraction(t *testing.T) {
	for _, ext := range []string{".zip", ".tar.gz"} {
		if _, e := extractBinary([]byte("broken"), ext); e == nil {
			t.Fatal("corrupt archive accepted")
		}
	}
}

func TestGitHubTokenHeader(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "secret-token")
	for _, tc := range []struct {
		url   string
		wants bool
	}{
		{"https://api.github.com/repos/SagerNet/sing-box/releases/latest", true},
		{"https://github.com/SagerNet/sing-box/releases/download/v1.0.0/sing-box.zip", true},
		{"https://objects.githubusercontent.com/assets/sing-box.zip", true},
		{"https://example.test/archive", false},
	} {
		req, e := githubRequest(context.Background(), tc.url)
		if e != nil {
			t.Fatal(e)
		}
		if got := req.Header.Get("Authorization") == "Bearer secret-token"; got != tc.wants {
			t.Fatalf("%s: token sent=%v", tc.url, got)
		}
	}
	t.Setenv("GITHUB_TOKEN", "")
	req, e := githubRequest(context.Background(), "https://api.github.com/x")
	if e != nil {
		t.Fatal(e)
	}
	if req.Header.Get("Authorization") != "" {
		t.Fatal("token sent without GITHUB_TOKEN")
	}
}

func TestLatestKernelVersionCache(t *testing.T) {
	var hits int32
	transport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = transport })
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		atomic.AddInt32(&hits, 1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"tag_name":"v1.2.3"}`)), Header: make(http.Header)}, nil
	})
	m := &Manager{}
	for i := 0; i < 2; i++ {
		tag, e := m.LatestKernelVersion(context.Background())
		if e != nil || tag != "v1.2.3" {
			t.Fatalf("%q %v", tag, e)
		}
	}
	if hits != 1 {
		t.Fatalf("cached lookup hit GitHub %d times", hits)
	}
	if _, e := m.RefreshLatestKernelVersion(context.Background()); e != nil {
		t.Fatal(e)
	}
	if hits != 2 {
		t.Fatalf("refresh did not bypass cache: %d", hits)
	}
	m.releaseAt = time.Now().Add(-2 * time.Hour)
	if _, e := m.LatestKernelVersion(context.Background()); e != nil {
		t.Fatal(e)
	}
	if hits != 3 {
		t.Fatalf("expired cache not refreshed: %d", hits)
	}
}

func TestKernelAssetName(t *testing.T) {
	for _, tc := range []struct{ tag, osName, arch, want string }{
		{"v1.2.3", "windows", "amd64", "sing-box-1.2.3-windows-amd64.zip"},
		{"v1.2.3", "linux", "arm", "sing-box-1.2.3-linux-armv7.tar.gz"},
		{"v1.2.3", "darwin", "arm64", "sing-box-1.2.3-darwin-arm64.tar.gz"},
	} {
		if got := assetName(tc.tag, tc.osName, tc.arch); got != tc.want {
			t.Fatalf("%s: got %s", tc.want, got)
		}
	}
}

func TestAssetChecksum(t *testing.T) {
	name := "sing-box-1.2.3-windows-amd64.zip"
	sum := strings.Repeat("a", 64)
	if got := assetChecksum("sha256:"+sum, nil, name); got != sum {
		t.Fatalf("digest ignored: %q", got)
	}
	checksums := []byte(strings.Repeat("b", 64) + "  " + name + "\n")
	if got := assetChecksum("", checksums, name); got != strings.Repeat("b", 64) {
		t.Fatalf("checksums fallback: %q", got)
	}
	if got := assetChecksum("", nil, name); got != "" {
		t.Fatalf("missing checksum: %q", got)
	}
}
