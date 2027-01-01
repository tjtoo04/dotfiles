package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func createFolderBody(path string) string {
	return `{"path":` + strconv.Quote(path) + `}`
}

func postJSON(t *testing.T, ts *httptest.Server, url, body string) *http.Response {
	t.Helper()
	req := strings.NewReader(body)
	return doReq(t, ts, "POST", url, req, map[string]string{"Content-Type": "application/json"})
}

func TestCreateFolder(t *testing.T) {
	s, ts := newTestServer(t, nil)
	res := postJSON(t, ts, "/api/folders", createFolderBody("a/b/c"))
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", res.StatusCode, readBody(t, res))
	}
	info, err := os.Stat(filepath.Join(s.Root(), "a", "b", "c"))
	if err != nil || !info.IsDir() {
		t.Fatalf("folder not created: %v", err)
	}

	res = postJSON(t, ts, "/api/folders", createFolderBody("a/b/c"))
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("existing folder status = %d", res.StatusCode)
	}

	writeFile(t, s.Root(), "file.txt", "x")
	res = postJSON(t, ts, "/api/folders", createFolderBody("file.txt"))
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("file conflict status = %d", res.StatusCode)
	}

	for _, p := range []string{"", "../x", "/abs", stagingDir, "a/../b"} {
		res = postJSON(t, ts, "/api/folders", createFolderBody(p))
		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("path %q status = %d", p, res.StatusCode)
		}
	}
}

func TestDeleteFile(t *testing.T) {
	s, ts := newTestServer(t, nil)
	full := writeFile(t, s.Root(), "a.txt", "x")
	res := doReq(t, ts, "DELETE", "/api/files/a.txt", nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", res.StatusCode, readBody(t, res))
	}
	if _, err := os.Stat(full); !os.IsNotExist(err) {
		t.Fatalf("file still exists: %v", err)
	}
	if res := doReq(t, ts, "DELETE", "/api/files/a.txt", nil, nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("missing status = %d", res.StatusCode)
	}
}

func TestDeleteFolder(t *testing.T) {
	s, ts := newTestServer(t, nil)
	writeFile(t, s.Root(), "empty/.keep", "x")
	if err := os.Remove(filepath.Join(s.Root(), "empty", ".keep")); err != nil {
		t.Fatal(err)
	}
	res := doReq(t, ts, "DELETE", "/api/files/empty", nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("empty folder status = %d", res.StatusCode)
	}

	writeFile(t, s.Root(), "full/a.txt", "x")
	res = doReq(t, ts, "DELETE", "/api/files/full", nil, nil)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("non-empty status = %d", res.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(s.Root(), "full", "a.txt")); err != nil {
		t.Fatalf("non-empty folder was modified: %v", err)
	}

	res = doReq(t, ts, "DELETE", "/api/files/full?recursive=1", nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("recursive status = %d", res.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(s.Root(), "full")); !os.IsNotExist(err) {
		t.Fatalf("folder still exists: %v", err)
	}
}

func TestDeletePathSafety(t *testing.T) {
	root := newEscapeFixture(t)
	outsideDir := filepath.Join(filepath.Dir(root), "outside")
	writeFile(t, outsideDir, "secret.txt", "x")
	if err := os.Symlink(outsideDir, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	insideDir := filepath.Join(root, "inside")
	writeFile(t, root, "inside/keep.txt", "keep")
	if err := os.Symlink(insideDir, filepath.Join(root, "oklink")); err != nil {
		t.Fatal(err)
	}
	_, ts := startServer(t, Config{Root: root})

	res := postJSON(t, ts, "/api/folders", createFolderBody("escape/new"))
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("create under escape link status = %d", res.StatusCode)
	}

	for _, p := range []string{"../secret.txt", "%2e%2e/secret.txt", "inside/../secret.txt"} {
		res := doReq(t, ts, "DELETE", "/api/files/"+p, nil, nil)
		if res.StatusCode != http.StatusBadRequest && res.StatusCode != http.StatusNotFound {
			t.Fatalf("path %q status = %d", p, res.StatusCode)
		}
	}
	for _, p := range []string{stagingDir, "."} {
		res := doReq(t, ts, "DELETE", "/api/files/"+p, nil, nil)
		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("path %q status = %d", p, res.StatusCode)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "secret.txt")); err != nil {
		t.Fatalf("outside file was removed: %v", err)
	}
	res = doReq(t, ts, "DELETE", "/api/files/escape", nil, nil)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("escape link status = %d", res.StatusCode)
	}
	if _, err := os.Lstat(filepath.Join(root, "escape")); err != nil {
		t.Fatalf("escape link was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outsideDir, "secret.txt")); err != nil {
		t.Fatalf("outside file was removed: %v", err)
	}

	res = doReq(t, ts, "DELETE", "/api/files/oklink", nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("inside link status = %d", res.StatusCode)
	}
	if _, err := os.Lstat(filepath.Join(root, "oklink")); !os.IsNotExist(err) {
		t.Fatalf("link still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(insideDir, "keep.txt")); err != nil {
		t.Fatalf("inside target was removed: %v", err)
	}
}
