package main

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readZip(t *testing.T, res *http.Response) map[string]struct {
	method uint16
	body   string
} {
	t.Helper()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read zip body: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("zip reader: %v", err)
	}
	out := make(map[string]struct {
		method uint16
		body   string
	})
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		out[f.Name] = struct {
			method uint16
			body   string
		}{f.Method, string(b)}
	}
	return out
}

func TestZipDownload(t *testing.T) {
	s, ts := newTestServer(t, nil)
	writeFile(t, s.Root(), "a.txt", "hello")
	writeFile(t, s.Root(), "dir/b.txt", "bee")
	writeFile(t, s.Root(), "dir/sub/c.txt", "see")
	if err := os.Mkdir(filepath.Join(s.Root(), "empty"), 0o755); err != nil {
		t.Fatal(err)
	}

	res := doReq(t, ts, "GET", "/api/zip?path=a.txt&path=dir", nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", res.StatusCode, readBody(t, res))
	}
	if ct := res.Header.Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("content-type = %q", ct)
	}
	if cd := res.Header.Get("Content-Disposition"); cd == "" {
		t.Fatalf("content-disposition is empty")
	}
	files := readZip(t, res)
	if len(files) != 3 {
		t.Fatalf("entries = %v", files)
	}
	for name, want := range map[string]string{"a.txt": "hello", "dir/b.txt": "bee", "dir/sub/c.txt": "see"} {
		got, ok := files[name]
		if !ok {
			t.Fatalf("missing entry %q in %v", name, files)
		}
		if got.body != want {
			t.Fatalf("entry %q body = %q, want %q", name, got.body, want)
		}
		if got.method != zip.Store {
			t.Fatalf("entry %q method = %d, want Store", name, got.method)
		}
	}

	res = doReq(t, ts, "GET", "/api/zip?path=empty", nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("empty folder status = %d", res.StatusCode)
	}
	if files := readZip(t, res); len(files) != 0 {
		t.Fatalf("empty folder entries = %v", files)
	}
}

func TestZipSkipsStaging(t *testing.T) {
	s, ts := newTestServer(t, nil)
	writeFile(t, s.Root(), "a.txt", "hello")
	up := createUpload(t, ts, "pending.bin", 10, false)
	patchUpload(t, ts, up.ID, 0, strings.NewReader("abc"))

	res := doReq(t, ts, "GET", "/api/zip?path=", nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("root zip status = %d, body = %s", res.StatusCode, readBody(t, res))
	}
	files := readZip(t, res)
	if len(files) != 1 || files["a.txt"].body != "hello" {
		t.Fatalf("root zip entries = %v", files)
	}
	for name := range files {
		if strings.Contains(name, stagingDir) {
			t.Fatalf("staging entry leaked: %q", name)
		}
	}
}

func TestZipErrors(t *testing.T) {
	s, ts := newTestServer(t, nil)
	writeFile(t, s.Root(), "a.txt", "hello")
	if res := doReq(t, ts, "GET", "/api/zip", nil, nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("no path status = %d", res.StatusCode)
	}
	if res := doReq(t, ts, "GET", "/api/zip?path=missing.txt", nil, nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("missing status = %d", res.StatusCode)
	}
	u := "/api/zip?path=" + url.QueryEscape("../secret.txt")
	if res := doReq(t, ts, "GET", u, nil, nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("traversal status = %d", res.StatusCode)
	}
}

func TestZipSkipsEscapingSymlink(t *testing.T) {
	root := newEscapeFixture(t)
	outside := filepath.Join(filepath.Dir(root), "outside")
	writeFile(t, outside, "secret.txt", "TOPSECRET")
	writeFile(t, root, "dir/ok.txt", "safe")
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "dir", "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	_, ts := startServer(t, Config{Root: root})

	res := doReq(t, ts, "GET", "/api/zip?path=dir", nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("dir status = %d", res.StatusCode)
	}
	files := readZip(t, res)
	if _, ok := files["dir/link.txt"]; ok {
		t.Fatalf("escaping symlink was included: %v", files)
	}
	if _, ok := files["dir/ok.txt"]; !ok {
		t.Fatalf("regular file missing: %v", files)
	}
	res = doReq(t, ts, "GET", "/api/zip?path=escape", nil, nil)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("escape dir status = %d", res.StatusCode)
	}
}
