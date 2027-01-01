package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func createUploadBody(path string, size int64, overwrite bool) string {
	return `{"path":` + strconv.Quote(path) +
		`,"size":` + strconv.FormatInt(size, 10) +
		`,"overwrite":` + strconv.FormatBool(overwrite) + `}`
}

func createUpload(t *testing.T, ts *httptest.Server, path string, size int64, overwrite bool) uploadResponse {
	t.Helper()
	body := strings.NewReader(createUploadBody(path, size, overwrite))
	res := doReq(t, ts, "POST", "/api/uploads", body, map[string]string{"Content-Type": "application/json"})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", res.StatusCode, readBody(t, res))
	}
	var out uploadResponse
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	return out
}

func uploadHead(t *testing.T, ts *httptest.Server, id string) (int, int64, int64) {
	t.Helper()
	res := doReq(t, ts, "HEAD", "/api/uploads/"+id, nil, nil)
	off, _ := strconv.ParseInt(res.Header.Get("Upload-Offset"), 10, 64)
	length, _ := strconv.ParseInt(res.Header.Get("Upload-Length"), 10, 64)
	return res.StatusCode, off, length
}

func patchUpload(t *testing.T, ts *httptest.Server, id string, offset int64, body io.Reader) *http.Response {
	t.Helper()
	req, err := http.NewRequest("PATCH", ts.URL+"/api/uploads/"+id, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Upload-Offset", strconv.FormatInt(offset, 10))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("patch: %v", err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func pendingList(t *testing.T, ts *httptest.Server) []pendingUpload {
	t.Helper()
	res := doReq(t, ts, "GET", "/api/uploads", nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("pending list status = %d", res.StatusCode)
	}
	var out pendingListResponse
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatalf("decode pending list: %v", err)
	}
	return out.Uploads
}

func TestUploadFullFlow(t *testing.T) {
	s, ts := newTestServer(t, nil)
	up := createUpload(t, ts, "dir/a.txt", 5, false)
	if up.ID == "" || up.Complete || up.Offset != 0 || up.Size != 5 {
		t.Fatalf("create response = %+v", up)
	}
	status, off, length := uploadHead(t, ts, up.ID)
	if status != http.StatusOK || off != 0 || length != 5 {
		t.Fatalf("head = %d %d %d", status, off, length)
	}
	if res := doReq(t, ts, "GET", "/api/files/dir/a.txt", nil, nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("partial file is downloadable, status = %d", res.StatusCode)
	}
	if res := doReq(t, ts, "GET", "/api/list", nil, nil); strings.Contains(readBody(t, res), "dir") {
		t.Fatalf("partial upload shows in the root listing")
	}

	res := patchUpload(t, ts, up.ID, 0, strings.NewReader("hello"))
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("patch status = %d", res.StatusCode)
	}
	if res.Header.Get("Upload-Offset") != "5" {
		t.Fatalf("patch offset = %q", res.Header.Get("Upload-Offset"))
	}
	data, err := os.ReadFile(filepath.Join(s.Root(), "dir", "a.txt"))
	if err != nil {
		t.Fatalf("final file missing: %v", err)
	}
	if string(data) != "hello" {
		t.Fatalf("final content = %q", data)
	}
	if len(pendingList(t, ts)) != 0 {
		t.Fatalf("completed upload is still pending")
	}
	if status, _, _ := uploadHead(t, ts, up.ID); status != http.StatusNotFound {
		t.Fatalf("head after complete = %d", status)
	}
}

func TestUploadConflictAndOverwrite(t *testing.T) {
	s, ts := newTestServer(t, nil)
	writeFile(t, s.Root(), "a.txt", "old")
	body := strings.NewReader(createUploadBody("a.txt", 3, false))
	res := doReq(t, ts, "POST", "/api/uploads", body, map[string]string{"Content-Type": "application/json"})
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("conflict status = %d", res.StatusCode)
	}

	up := createUpload(t, ts, "a.txt", 3, true)
	res = patchUpload(t, ts, up.ID, 0, strings.NewReader("new"))
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("patch status = %d", res.StatusCode)
	}
	data, _ := os.ReadFile(filepath.Join(s.Root(), "a.txt"))
	if string(data) != "new" {
		t.Fatalf("overwritten content = %q", data)
	}

	if err := os.Mkdir(filepath.Join(s.Root(), "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	body = strings.NewReader(createUploadBody("folder", 3, true))
	res = doReq(t, ts, "POST", "/api/uploads", body, map[string]string{"Content-Type": "application/json"})
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("folder target status = %d", res.StatusCode)
	}
}

func TestUploadZeroByte(t *testing.T) {
	s, ts := newTestServer(t, nil)
	up := createUpload(t, ts, "empty.txt", 0, false)
	if !up.Complete {
		t.Fatalf("zero-byte upload not complete: %+v", up)
	}
	info, err := os.Stat(filepath.Join(s.Root(), "empty.txt"))
	if err != nil || info.Size() != 0 {
		t.Fatalf("empty file missing or wrong size: %v", err)
	}
	if status, _, _ := uploadHead(t, ts, up.ID); status != http.StatusNotFound {
		t.Fatalf("zero-byte head status = %d", status)
	}
	if len(pendingList(t, ts)) != 0 {
		t.Fatalf("zero-byte upload is pending")
	}
}

func TestUploadOffsetMismatch(t *testing.T) {
	_, ts := newTestServer(t, nil)
	up := createUpload(t, ts, "a.bin", 10, false)
	res := patchUpload(t, ts, up.ID, 3, strings.NewReader("abc"))
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("mismatch status = %d", res.StatusCode)
	}
	if res.Header.Get("Upload-Offset") != "0" {
		t.Fatalf("mismatch header = %q", res.Header.Get("Upload-Offset"))
	}
	res = patchUpload(t, ts, up.ID, 0, strings.NewReader("abc"))
	if res.StatusCode != http.StatusNoContent || res.Header.Get("Upload-Offset") != "3" {
		t.Fatalf("good chunk = %d %q", res.StatusCode, res.Header.Get("Upload-Offset"))
	}
	if res := patchUpload(t, ts, up.ID, 0, strings.NewReader("abc")); res.StatusCode != http.StatusConflict {
		t.Fatalf("replayed chunk status = %d", res.StatusCode)
	}
}

type failReader struct {
	data []byte
	read bool
}

func (r *failReader) Read(p []byte) (int, error) {
	if !r.read {
		r.read = true
		n := copy(p, r.data)
		return n, nil
	}
	return 0, errors.New("connection lost")
}

func TestUploadResumeAfterDrop(t *testing.T) {
	s, ts := newTestServer(t, nil)
	up := createUpload(t, ts, "a.bin", 10, false)

	req, err := http.NewRequest("PATCH", ts.URL+"/api/uploads/"+up.ID, &failReader{data: []byte("abcd")})
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Upload-Offset", "0")
	_, _ = http.DefaultClient.Do(req)

	var off int64
	waitUntil(t, 2*time.Second, func() bool {
		_, off, _ = uploadHead(t, ts, up.ID)
		return off > 0
	})
	if off != 4 {
		t.Fatalf("offset after drop = %d, want 4", off)
	}

	var res *http.Response
	for i := 0; i < 100; i++ {
		res = patchUpload(t, ts, up.ID, off, strings.NewReader("efghij"))
		if res.StatusCode != http.StatusConflict {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if res.StatusCode != http.StatusNoContent || res.Header.Get("Upload-Offset") != "10" {
		t.Fatalf("resume = %d %q", res.StatusCode, res.Header.Get("Upload-Offset"))
	}
	data, err := os.ReadFile(filepath.Join(s.Root(), "a.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "abcdefghij" {
		t.Fatalf("content = %q", data)
	}
}

func TestUploadAbort(t *testing.T) {
	_, ts := newTestServer(t, nil)
	up := createUpload(t, ts, "a.bin", 10, false)
	patchUpload(t, ts, up.ID, 0, strings.NewReader("abc"))
	res := doReq(t, ts, "DELETE", "/api/uploads/"+up.ID, nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("abort status = %d", res.StatusCode)
	}
	if status, _, _ := uploadHead(t, ts, up.ID); status != http.StatusNotFound {
		t.Fatalf("head after abort = %d", status)
	}
	if len(pendingList(t, ts)) != 0 {
		t.Fatalf("aborted upload is pending")
	}
}

func TestUploadPendingList(t *testing.T) {
	_, ts := newTestServer(t, nil)
	upB := createUpload(t, ts, "b.bin", 10, false)
	upA := createUpload(t, ts, "a.bin", 8, false)
	patchUpload(t, ts, upB.ID, 0, strings.NewReader("12345"))

	items := pendingList(t, ts)
	if len(items) != 2 {
		t.Fatalf("pending = %+v", items)
	}
	if items[0].Path != "a.bin" || items[0].Offset != 0 || items[0].Size != 8 {
		t.Fatalf("first = %+v", items[0])
	}
	if items[1].Path != "b.bin" || items[1].Offset != 5 || items[1].Size != 10 || items[1].ID != upB.ID {
		t.Fatalf("second = %+v", items[1])
	}
	patchUpload(t, ts, upA.ID, 0, strings.NewReader("12345678"))
	if items := pendingList(t, ts); len(items) != 1 || items[0].ID != upB.ID {
		t.Fatalf("pending after complete = %+v", items)
	}
}

type blockReader struct {
	first   []byte
	second  []byte
	release chan struct{}
	step    int
}

func (r *blockReader) Read(p []byte) (int, error) {
	switch r.step {
	case 0:
		r.step++
		return copy(p, r.first), nil
	case 1:
		<-r.release
		r.step++
		return copy(p, r.second), nil
	default:
		return 0, io.EOF
	}
}

func TestUploadConcurrentChunkLock(t *testing.T) {
	s, ts := newTestServer(t, nil)
	up := createUpload(t, ts, "a.bin", 4, false)
	br := &blockReader{first: []byte("ab"), second: []byte("cd"), release: make(chan struct{})}
	done := make(chan *http.Response, 1)
	go func() {
		res := patchUpload(t, ts, up.ID, 0, br)
		done <- res
	}()

	waitUntil(t, 2*time.Second, func() bool {
		_, off, _ := uploadHead(t, ts, up.ID)
		return off == 2
	})
	res := patchUpload(t, ts, up.ID, 2, strings.NewReader("cd"))
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("locked status = %d", res.StatusCode)
	}
	if res.Header.Get("Upload-Offset") != "2" {
		t.Fatalf("locked offset header = %q", res.Header.Get("Upload-Offset"))
	}
	close(br.release)
	first := <-done
	if first.StatusCode != http.StatusNoContent {
		t.Fatalf("first status = %d", first.StatusCode)
	}
	data, err := os.ReadFile(filepath.Join(s.Root(), "a.bin"))
	if err != nil || string(data) != "abcd" {
		t.Fatalf("content = %q, err = %v", data, err)
	}
}

func TestStagingHiddenAndBlocked(t *testing.T) {
	s, ts := newTestServer(t, nil)
	up := createUpload(t, ts, "nested/dir/f.txt", 10, false)
	patchUpload(t, ts, up.ID, 0, strings.NewReader("abc"))

	res := doReq(t, ts, "GET", "/api/list", nil, nil)
	if strings.Contains(readBody(t, res), stagingDir) {
		t.Fatalf("staging folder shows in the listing")
	}
	if res := doReq(t, ts, "GET", "/api/list?path="+stagingDir, nil, nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("staging list status = %d", res.StatusCode)
	}
	entries, err := os.ReadDir(filepath.Join(s.Root(), stagingDir))
	if err != nil || len(entries) != 1 {
		t.Fatalf("staging entries = %v, err = %v", entries, err)
	}
	if res := doReq(t, ts, "GET", "/api/files/"+stagingDir+"/"+up.ID+".part", nil, nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("staging download status = %d", res.StatusCode)
	}

	patchUpload(t, ts, up.ID, 3, strings.NewReader("defghij"))
	if _, err := os.Stat(filepath.Join(s.Root(), "nested", "dir", "f.txt")); err != nil {
		t.Fatalf("parent folders were not created: %v", err)
	}
}

func TestUploadPathSafety(t *testing.T) {
	_, ts := newTestServer(t, nil)
	cases := []string{"../evil", "/abs/path", stagingDir + "/x", "", "a/../b"}
	for _, p := range cases {
		body := strings.NewReader(createUploadBody(p, 1, false))
		res := doReq(t, ts, "POST", "/api/uploads", body, map[string]string{"Content-Type": "application/json"})
		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("path %q status = %d", p, res.StatusCode)
		}
	}

	root := newEscapeFixture(t)
	outside := filepath.Join(filepath.Dir(root), "outside")
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	_, ts2 := startServer(t, Config{Root: root})
	body := strings.NewReader(createUploadBody("escape/x.bin", 1, false))
	res := doReq(t, ts2, "POST", "/api/uploads", body, map[string]string{"Content-Type": "application/json"})
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("symlink upload status = %d", res.StatusCode)
	}
}
