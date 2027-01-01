package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const secretBody = "TOPSECRET"

func startServer(t *testing.T, cfg Config) (*Server, *httptest.Server) {
	t.Helper()
	s, err := New(&cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	t.Cleanup(s.Stop)
	return s, ts
}

func newTestServer(t *testing.T, mutate func(*Config)) (*Server, *httptest.Server) {
	t.Helper()
	cfg := Config{
		Root:          t.TempDir(),
		UploadTTL:     time.Hour,
		CleanInterval: time.Hour,
	}
	if mutate != nil {
		mutate(&cfg)
	}
	return startServer(t, cfg)
}

// newEscapeFixture builds a shared folder with a sibling secret outside it.
func newEscapeFixture(t *testing.T) (root string) {
	t.Helper()
	parent := t.TempDir()
	root = filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "secret.txt"), []byte(secretBody), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func doReq(t *testing.T, ts *httptest.Server, method, rawURL string, body io.Reader, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, ts.URL+rawURL, body)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, rawURL, err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func readBody(t *testing.T, res *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(b)
}

func TestIndexServed(t *testing.T) {
	_, ts := newTestServer(t, nil)
	res := doReq(t, ts, "GET", "/", nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("content-type = %q", ct)
	}
	if body := readBody(t, res); !strings.Contains(body, "LocalShare") {
		t.Fatalf("page does not contain title")
	}
}

func TestFontsServed(t *testing.T) {
	_, ts := newTestServer(t, func(c *Config) { c.Token = secretBody })
	for _, name := range []string{"ibm-plex-sans-latin.woff2", "ibm-plex-mono-latin.woff2"} {
		res := doReq(t, ts, "GET", "/fonts/"+name, nil, nil)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s status = %d", name, res.StatusCode)
		}
		if ct := res.Header.Get("Content-Type"); ct != fontContentType {
			t.Fatalf("%s content-type = %q", name, ct)
		}
		if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "immutable") {
			t.Fatalf("%s cache-control = %q", name, cc)
		}
		if len(readBody(t, res)) < 1000 {
			t.Fatalf("%s body too small", name)
		}
	}
	if res := doReq(t, ts, "GET", "/fonts/missing.woff2", nil, nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("missing font status = %d", res.StatusCode)
	}
}

func TestHealth(t *testing.T) {
	_, ts := newTestServer(t, nil)
	res := doReq(t, ts, "GET", "/health", nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}
	var body map[string]string
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("body = %v", body)
	}
}

func TestList(t *testing.T) {
	s, ts := newTestServer(t, nil)
	if err := os.WriteFile(filepath.Join(s.Root(), "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(s.Root(), "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Root(), "sub", "b.bin"), []byte("xyz"), 0o644); err != nil {
		t.Fatal(err)
	}

	res := doReq(t, ts, "GET", "/api/list", nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", res.StatusCode, readBody(t, res))
	}
	var out listResponse
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Path != "" || len(out.Entries) != 2 {
		t.Fatalf("out = %+v", out)
	}
	if out.Entries[0].Name != "sub" || out.Entries[0].Type != "dir" {
		t.Fatalf("first entry = %+v", out.Entries[0])
	}
	if out.Entries[1].Name != "a.txt" || out.Entries[1].Type != "file" || out.Entries[1].Size != 5 {
		t.Fatalf("second entry = %+v", out.Entries[1])
	}
	if out.Entries[1].MediaType != "text/plain; charset=utf-8" {
		t.Fatalf("media type = %q", out.Entries[1].MediaType)
	}

	res = doReq(t, ts, "GET", "/api/list?path=sub", nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}
	out = listResponse{}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Path != "sub" || len(out.Entries) != 1 || out.Entries[0].Name != "b.bin" {
		t.Fatalf("out = %+v", out)
	}
	if out.Entries[0].MediaType != "application/octet-stream" {
		t.Fatalf("media type = %q", out.Entries[0].MediaType)
	}
}

func TestListErrors(t *testing.T) {
	s, ts := newTestServer(t, nil)
	if err := os.WriteFile(filepath.Join(s.Root(), "a.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := doReq(t, ts, "GET", "/api/list?path=missing", nil, nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("missing status = %d", res.StatusCode)
	}
	if res := doReq(t, ts, "GET", "/api/list?path=a.txt", nil, nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("file status = %d", res.StatusCode)
	}
}

func TestAuth(t *testing.T) {
	_, ts := newTestServer(t, func(c *Config) { c.Token = "secret" })

	if res := doReq(t, ts, "GET", "/health", nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", res.StatusCode)
	}
	if res := doReq(t, ts, "GET", "/", nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("index status = %d", res.StatusCode)
	}
	if res := doReq(t, ts, "GET", "/api/list", nil, nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no token status = %d", res.StatusCode)
	}
	if res := doReq(t, ts, "GET", "/api/list", nil, map[string]string{headerAuth: "wrong"}); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d", res.StatusCode)
	}
	if res := doReq(t, ts, "GET", "/api/list", nil, map[string]string{headerAuth: "secret"}); res.StatusCode != http.StatusOK {
		t.Fatalf("header token status = %d", res.StatusCode)
	}
	if res := doReq(t, ts, "GET", "/api/list", nil, map[string]string{"Cookie": cookieName + "=secret"}); res.StatusCode != http.StatusOK {
		t.Fatalf("cookie token status = %d", res.StatusCode)
	}

	bad := strings.NewReader(`{"token":"nope"}`)
	if res := doReq(t, ts, "POST", "/api/token", bad, nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad token status = %d", res.StatusCode)
	}
	good := strings.NewReader(`{"token":"secret"}`)
	res := doReq(t, ts, "POST", "/api/token", good, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("token status = %d", res.StatusCode)
	}
	cookies := res.Cookies()
	if len(cookies) != 1 || cookies[0].Name != cookieName || cookies[0].Value != "secret" {
		t.Fatalf("cookies = %v", cookies)
	}
}

func TestNewCreatesRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "a", "b", "localshare")
	_, ts := startServer(t, Config{Root: root})
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("root not created: %v", err)
	}
	if res := doReq(t, ts, "GET", "/health", nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}
}

func TestPathTraversalRejected(t *testing.T) {
	root := newEscapeFixture(t)
	_, ts := startServer(t, Config{Root: root})

	paths := []string{"../secret.txt", "..", "../", "a/../../secret.txt", "./..", "a//b", "/etc/passwd"}
	for _, p := range paths {
		u := "/api/list?path=" + url.QueryEscape(p)
		res := doReq(t, ts, "GET", u, nil, nil)
		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("path %q status = %d", p, res.StatusCode)
		}
		if strings.Contains(readBody(t, res), secretBody) {
			t.Fatalf("path %q leaked the outside file", p)
		}
	}
	// Encoded traversal in the query string.
	res := doReq(t, ts, "GET", "/api/list?path=%2e%2e%2fsecret.txt", nil, nil)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("encoded path status = %d", res.StatusCode)
	}
}

func TestSymlinkEscapeRejected(t *testing.T) {
	root := newEscapeFixture(t)
	outside := filepath.Join(filepath.Dir(root), "outside")
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte(secretBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(root, "inside")
	if err := os.Mkdir(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(inside, filepath.Join(root, "ok")); err != nil {
		t.Fatal(err)
	}
	_, ts := startServer(t, Config{Root: root})

	res := doReq(t, ts, "GET", "/api/list?path=escape", nil, nil)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("escape status = %d", res.StatusCode)
	}
	if strings.Contains(readBody(t, res), secretBody) {
		t.Fatalf("symlink leaked the outside dir")
	}
	res = doReq(t, ts, "GET", "/api/list?path=escape/secret.txt", nil, nil)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("escape child status = %d", res.StatusCode)
	}
	res = doReq(t, ts, "GET", "/api/list?path=ok", nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("inside symlink status = %d", res.StatusCode)
	}
}
