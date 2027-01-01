package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, root, rel, content string) string {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return full
}

func TestDownloadFullAndHead(t *testing.T) {
	s, ts := newTestServer(t, nil)
	writeFile(t, s.Root(), "dir/hello.txt", "0123456789")

	res := doReq(t, ts, "GET", "/api/files/dir/hello.txt", nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if got := readBody(t, res); got != "0123456789" {
		t.Fatalf("body = %q", got)
	}
	if res.Header.Get("Accept-Ranges") != "bytes" {
		t.Fatalf("accept-ranges = %q", res.Header.Get("Accept-Ranges"))
	}
	etag := res.Header.Get("ETag")
	if etag == "" || !strings.HasPrefix(etag, `"`) {
		t.Fatalf("etag = %q", etag)
	}
	if res.Header.Get("Last-Modified") == "" {
		t.Fatalf("last-modified is empty")
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("content-type = %q", ct)
	}

	head := doReq(t, ts, "HEAD", "/api/files/dir/hello.txt", nil, nil)
	if head.StatusCode != http.StatusOK {
		t.Fatalf("head status = %d", head.StatusCode)
	}
	if body := readBody(t, head); body != "" {
		t.Fatalf("head body = %q", body)
	}
	if head.Header.Get("Content-Length") != "10" {
		t.Fatalf("content-length = %q", head.Header.Get("Content-Length"))
	}
	if head.Header.Get("ETag") != etag {
		t.Fatalf("head etag = %q, want %q", head.Header.Get("ETag"), etag)
	}
}

func TestDownloadRange(t *testing.T) {
	s, ts := newTestServer(t, nil)
	writeFile(t, s.Root(), "hello.txt", "0123456789")

	res := doReq(t, ts, "GET", "/api/files/hello.txt", nil, map[string]string{"Range": "bytes=2-5"})
	if res.StatusCode != http.StatusPartialContent {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if got := readBody(t, res); got != "2345" {
		t.Fatalf("body = %q", got)
	}
	if cr := res.Header.Get("Content-Range"); cr != "bytes 2-5/10" {
		t.Fatalf("content-range = %q", cr)
	}

	res = doReq(t, ts, "GET", "/api/files/hello.txt", nil, map[string]string{"Range": "bytes=100-200"})
	if res.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("unsatisfiable status = %d", res.StatusCode)
	}
	if cr := res.Header.Get("Content-Range"); cr != "bytes */10" {
		t.Fatalf("unsatisfiable content-range = %q", cr)
	}
}

func TestDownloadIfRange(t *testing.T) {
	s, ts := newTestServer(t, nil)
	writeFile(t, s.Root(), "hello.txt", "0123456789")
	etag := doReq(t, ts, "HEAD", "/api/files/hello.txt", nil, nil).Header.Get("ETag")
	if etag == "" {
		t.Fatal("etag is empty")
	}

	res := doReq(t, ts, "GET", "/api/files/hello.txt", nil, map[string]string{"Range": "bytes=0-3", "If-Range": etag})
	if res.StatusCode != http.StatusPartialContent {
		t.Fatalf("matching if-range status = %d", res.StatusCode)
	}
	if got := readBody(t, res); got != "0123" {
		t.Fatalf("body = %q", got)
	}

	res = doReq(t, ts, "GET", "/api/files/hello.txt", nil, map[string]string{"Range": "bytes=0-3", "If-Range": `"other"`})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("stale if-range status = %d", res.StatusCode)
	}
	if got := readBody(t, res); got != "0123456789" {
		t.Fatalf("stale if-range body = %q", got)
	}
}

func TestDownloadConditional(t *testing.T) {
	s, ts := newTestServer(t, nil)
	writeFile(t, s.Root(), "hello.txt", "0123456789")
	etag := doReq(t, ts, "HEAD", "/api/files/hello.txt", nil, nil).Header.Get("ETag")

	res := doReq(t, ts, "GET", "/api/files/hello.txt", nil, map[string]string{"If-None-Match": etag})
	if res.StatusCode != http.StatusNotModified {
		t.Fatalf("if-none-match status = %d", res.StatusCode)
	}
	lastMod := doReq(t, ts, "HEAD", "/api/files/hello.txt", nil, nil).Header.Get("Last-Modified")
	res = doReq(t, ts, "GET", "/api/files/hello.txt", nil, map[string]string{"If-Modified-Since": lastMod})
	if res.StatusCode != http.StatusNotModified {
		t.Fatalf("if-modified-since status = %d", res.StatusCode)
	}
}

func TestDownloadEmptyFileRange(t *testing.T) {
	s, ts := newTestServer(t, nil)
	writeFile(t, s.Root(), "empty.txt", "")
	res := doReq(t, ts, "GET", "/api/files/empty.txt", nil, map[string]string{"Range": "bytes=0-0"})
	if res.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("empty file range status = %d", res.StatusCode)
	}
}

func TestDownloadETagChanges(t *testing.T) {
	s, ts := newTestServer(t, nil)
	full := writeFile(t, s.Root(), "hello.txt", "0123456789")
	oldETag := doReq(t, ts, "HEAD", "/api/files/hello.txt", nil, nil).Header.Get("ETag")

	writeFile(t, s.Root(), "hello.txt", "abcdefghijklmno")
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(full, future, future); err != nil {
		t.Fatal(err)
	}
	res := doReq(t, ts, "HEAD", "/api/files/hello.txt", nil, nil)
	newETag := res.Header.Get("ETag")
	if newETag == "" || newETag == oldETag {
		t.Fatalf("etag did not change: old %q new %q", oldETag, newETag)
	}

	res = doReq(t, ts, "GET", "/api/files/hello.txt", nil, map[string]string{"Range": "bytes=0-3", "If-Range": oldETag})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("stale range status = %d", res.StatusCode)
	}
	if got := readBody(t, res); got != "abcdefghijklmno" {
		t.Fatalf("body = %q", got)
	}
}

func TestDownloadErrors(t *testing.T) {
	s, ts := newTestServer(t, nil)
	writeFile(t, s.Root(), "dir/file.txt", "x")
	if res := doReq(t, ts, "GET", "/api/files/missing.txt", nil, nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("missing status = %d", res.StatusCode)
	}
	if res := doReq(t, ts, "GET", "/api/files/dir", nil, nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("folder status = %d", res.StatusCode)
	}
}

func TestDownloadPathTraversalRejected(t *testing.T) {
	root := newEscapeFixture(t)
	outside := filepath.Join(filepath.Dir(root), "outside")
	writeFile(t, outside, "secret.txt", secretBody)
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	_, ts := startServer(t, Config{Root: root})

	urls := []string{
		"/api/files/..%2fsecret.txt",
		"/api/files/%2e%2e%2fsecret.txt",
		"/api/files/../secret.txt",
	}
	for _, u := range urls {
		res := doReq(t, ts, "GET", u, nil, nil)
		if res.StatusCode == http.StatusOK {
			t.Fatalf("%s status = 200", u)
		}
		if strings.Contains(readBody(t, res), secretBody) {
			t.Fatalf("%s leaked the outside file", u)
		}
	}
	res := doReq(t, ts, "GET", "/api/files/escape/secret.txt", nil, nil)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("symlink status = %d, want 403", res.StatusCode)
	}
}
