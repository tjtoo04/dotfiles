package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitUntil(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not met before the timeout")
}

func TestDefaultUploadTTL(t *testing.T) {
	s, err := New(&Config{Root: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	if s.cfg.UploadTTL != 24*time.Hour {
		t.Fatalf("default TTL = %v", s.cfg.UploadTTL)
	}
}

func fastCleanupConfig(c *Config) {
	c.UploadTTL = 60 * time.Millisecond
	c.CleanInterval = 10 * time.Millisecond
}

func TestExpiredUploadCleanup(t *testing.T) {
	s, ts := newTestServer(t, fastCleanupConfig)
	writeFile(t, s.Root(), "keep.txt", "keep me")
	up := createUpload(t, ts, "a.bin", 10, false)
	patchUpload(t, ts, up.ID, 0, strings.NewReader("abc"))

	waitUntil(t, 2*time.Second, func() bool {
		status, _, _ := uploadHead(t, ts, up.ID)
		return status == 404
	})
	if len(pendingList(t, ts)) != 0 {
		t.Fatalf("expired upload is still in the pending list")
	}
	entries, err := os.ReadDir(filepath.Join(s.Root(), stagingDir))
	if err != nil || len(entries) != 0 {
		t.Fatalf("staging entries = %v, err = %v", entries, err)
	}
	data, err := os.ReadFile(filepath.Join(s.Root(), "keep.txt"))
	if err != nil || string(data) != "keep me" {
		t.Fatalf("final file changed: %q, err = %v", data, err)
	}
}

func TestLockedUploadNotCleaned(t *testing.T) {
	s, ts := newTestServer(t, fastCleanupConfig)
	up := createUpload(t, ts, "a.bin", 4, false)
	br := &blockReader{first: []byte("ab"), second: []byte("cd"), release: make(chan struct{})}
	done := make(chan *http.Response, 1)
	go func() { done <- patchUpload(t, ts, up.ID, 0, br) }()

	waitUntil(t, 2*time.Second, func() bool {
		_, off, _ := uploadHead(t, ts, up.ID)
		return off == 2
	})
	time.Sleep(200 * time.Millisecond)
	status, off, _ := uploadHead(t, ts, up.ID)
	if status != 200 || off != 2 {
		t.Fatalf("locked upload was removed or changed: status %d offset %d", status, off)
	}
	close(br.release)
	res := <-done
	if res.StatusCode != 204 {
		t.Fatalf("patch status = %d", res.StatusCode)
	}
	data, err := os.ReadFile(filepath.Join(s.Root(), "a.bin"))
	if err != nil || string(data) != "abcd" {
		t.Fatalf("final content = %q, err = %v", data, err)
	}
}

func TestOrphanStagingFileCleaned(t *testing.T) {
	s, _ := newTestServer(t, fastCleanupConfig)
	old := writeFile(t, s.stagingPath(), "orphan.part", "old")
	fresh := writeFile(t, s.stagingPath(), "fresh.part", "new")
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 2*time.Second, func() bool {
		_, err := os.Stat(old)
		return os.IsNotExist(err)
	})
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("fresh orphan was removed: %v", err)
	}
}

func TestRecentWriteActivityNotCleaned(t *testing.T) {
	_, ts := newTestServer(t, func(c *Config) {
		c.UploadTTL = 100 * time.Millisecond
		c.CleanInterval = 10 * time.Millisecond
	})
	up := createUpload(t, ts, "slow.bin", 6, false)
	for i := 0; i < 5; i++ {
		time.Sleep(50 * time.Millisecond)
		res := patchUpload(t, ts, up.ID, int64(i), strings.NewReader("x"))
		if res.StatusCode != 204 {
			t.Fatalf("patch %d status = %d; upload was cleaned during activity", i, res.StatusCode)
		}
	}
	res := patchUpload(t, ts, up.ID, 5, strings.NewReader("y"))
	if res.StatusCode != 204 {
		t.Fatalf("final patch status = %d", res.StatusCode)
	}
}
