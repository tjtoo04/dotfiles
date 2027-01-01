package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Upload struct {
	ID        string
	Target    string
	Size      int64
	Overwrite bool
	tempPath  string
	finalPath string

	mu           sync.Mutex
	offset       atomic.Int64
	lastActivity atomic.Int64
}

func (u *Upload) touch() {
	u.lastActivity.Store(time.Now().UnixNano())
}

type createUploadRequest struct {
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	Overwrite bool   `json:"overwrite"`
}

type uploadResponse struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Offset   int64  `json:"offset"`
	Complete bool   `json:"complete"`
}

type pendingUpload struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Offset int64  `json:"offset"`
	Size   int64  `json:"size"`
}

type pendingListResponse struct {
	Uploads []pendingUpload `json:"uploads"`
}

func (s *Server) startCleaner() {
	go func() {
		ticker := time.NewTicker(s.cfg.CleanInterval)
		defer ticker.Stop()
		for {
			select {
			case <-s.stop:
				return
			case <-ticker.C:
				s.sweepExpired()
			}
		}
	}()
}

func (s *Server) uploadsSnapshot() []*Upload {
	s.uploadsMu.Lock()
	defer s.uploadsMu.Unlock()
	list := make([]*Upload, 0, len(s.uploads))
	for _, u := range s.uploads {
		list = append(list, u)
	}
	return list
}

// sweepExpired removes pending uploads older than the configured lifetime.
func (s *Server) sweepExpired() {
	cutoff := time.Now().Add(-s.cfg.UploadTTL)
	known := make(map[string]bool)
	for _, u := range s.uploadsSnapshot() {
		known[u.ID] = true
		if !u.mu.TryLock() {
			continue
		}
		last := time.Unix(0, u.lastActivity.Load())
		if last.After(cutoff) {
			u.mu.Unlock()
			continue
		}
		if err := os.Remove(u.tempPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			u.mu.Unlock()
			continue
		}
		s.removeUpload(u.ID)
		u.mu.Unlock()
	}
	entries, err := os.ReadDir(s.stagingPath())
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".part") {
			continue
		}
		if known[strings.TrimSuffix(name, ".part")] {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.ModTime().Before(cutoff) {
			continue
		}
		_ = os.Remove(filepath.Join(s.stagingPath(), name))
	}
}

func (s *Server) stagingPath() string {
	return filepath.Join(s.root, stagingDir)
}

func newUploadID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func (s *Server) handleUploadCreate(w http.ResponseWriter, r *http.Request) {
	var req createUploadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", msgInvalidJSON)
		return
	}
	if req.Path == "" || req.Size < 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "Path and a non-negative size are required")
		return
	}
	finalPath, err := resolveSafe(s.root, req.Path)
	if err != nil {
		writePathError(w, err)
		return
	}
	if finalPath == s.root {
		writeError(w, http.StatusBadRequest, "bad_path", "Upload target must be a file path")
		return
	}
	if info, err := os.Stat(finalPath); err == nil {
		if info.IsDir() {
			writeError(w, http.StatusBadRequest, "not_a_file", msgTargetIsFolder)
			return
		}
		if !req.Overwrite {
			writeError(w, http.StatusConflict, codeConflict, msgFileExists)
			return
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		writePathError(w, err)
		return
	}

	id, err := newUploadID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "Cannot create an upload ID")
		return
	}
	if err := os.MkdirAll(s.stagingPath(), 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "Cannot prepare the staging folder")
		return
	}
	tempPath := filepath.Join(s.stagingPath(), id+".part")
	f, err := os.OpenFile(tempPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "Cannot create the staging file")
		return
	}
	_ = f.Close()

	u := &Upload{
		ID:        id,
		Target:    req.Path,
		Size:      req.Size,
		tempPath:  tempPath,
		finalPath: finalPath,
	}
	u.touch()

	if req.Size == 0 {
		if err := s.finishUpload(u); err != nil {
			_ = os.Remove(tempPath)
			writeFinishError(w, err)
			return
		}
		s.publishChange(r, actionUploaded, req.Path)
		writeJSON(w, http.StatusCreated, uploadResponse{
			ID: id, Path: req.Path, Size: 0, Offset: 0, Complete: true,
		})
		return
	}

	s.uploadsMu.Lock()
	s.uploads[id] = u
	s.uploadsMu.Unlock()

	w.Header().Set("Location", "/api/uploads/"+id)
	writeJSON(w, http.StatusCreated, uploadResponse{
		ID: id, Path: req.Path, Size: req.Size, Offset: 0, Complete: false,
	})
}

func writeFinishError(w http.ResponseWriter, err error) {
	var pe *pathError
	if errors.As(err, &pe) {
		writePathError(w, err)
		return
	}
	writeError(w, http.StatusInternalServerError, "complete_failed", "Cannot finalize the upload")
}

func (s *Server) finishUpload(u *Upload) error {
	if info, err := os.Stat(u.finalPath); err == nil && info.IsDir() {
		return &pathError{status: 409, code: codeConflict, msg: msgTargetIsFolder}
	}
	if err := os.MkdirAll(filepath.Dir(u.finalPath), 0o755); err != nil {
		return err
	}
	return os.Rename(u.tempPath, u.finalPath)
}

func (s *Server) findUpload(id string) *Upload {
	s.uploadsMu.Lock()
	defer s.uploadsMu.Unlock()
	return s.uploads[id]
}

func (s *Server) removeUpload(id string) {
	s.uploadsMu.Lock()
	delete(s.uploads, id)
	s.uploadsMu.Unlock()
}

func (s *Server) handleUploadHead(w http.ResponseWriter, r *http.Request) {
	u := s.findUpload(r.PathValue("id"))
	if u == nil {
		writeError(w, http.StatusNotFound, "not_found", msgUploadNotFound)
		return
	}
	w.Header().Set(headerUploadOffset, strconv.FormatInt(u.offset.Load(), 10))
	w.Header().Set(headerUploadLength, strconv.FormatInt(u.Size, 10))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
}

func writeOffsetConflict(w http.ResponseWriter, offset int64, code, message string) {
	w.Header().Set(headerUploadOffset, strconv.FormatInt(offset, 10))
	writeError(w, http.StatusConflict, code, message)
}

func lockUpload(w http.ResponseWriter, u *Upload) bool {
	if u.mu.TryLock() {
		return true
	}
	writeOffsetConflict(w, u.offset.Load(), codeUploadLocked, msgUploadLocked)
	return false
}

func writeUploadOffset(w http.ResponseWriter, offset int64) {
	w.Header().Set(headerUploadOffset, strconv.FormatInt(offset, 10))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUploadPatch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	u := s.findUpload(id)
	if u == nil {
		writeError(w, http.StatusNotFound, "not_found", msgUploadNotFound)
		return
	}
	if !lockUpload(w, u) {
		return
	}
	defer u.mu.Unlock()

	rawOffset := r.Header.Get(headerUploadOffset)
	gotOffset, err := strconv.ParseInt(rawOffset, 10, 64)
	if rawOffset == "" || err != nil || gotOffset < 0 {
		writeError(w, http.StatusBadRequest, "bad_offset", "A valid Upload-Offset header is required")
		return
	}
	current := u.offset.Load()
	if gotOffset != current {
		writeOffsetConflict(w, current, codeOffsetMismatch, "Offset does not match the stored offset")
		return
	}

	f, err := os.OpenFile(u.tempPath, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writeError(w, http.StatusNotFound, "not_found", msgUploadNotFound)
			return
		}
		writeError(w, http.StatusInternalServerError, "internal", "Cannot open the staging file")
		return
	}
	remaining := u.Size - current
	// A read error keeps the bytes already written; the next offset query reports them.
	copyChunk(f, r.Body, u, remaining)
	offset := u.offset.Load()

	if offset >= u.Size {
		if err := f.Sync(); err != nil {
			_ = f.Close()
			writeError(w, http.StatusInternalServerError, "internal", "Cannot write the staged file")
			return
		}
		if err := f.Close(); err != nil {
			writeError(w, http.StatusInternalServerError, "internal", msgCloseStaged)
			return
		}
		if err := s.finishUpload(u); err != nil {
			writeFinishError(w, err)
			return
		}
		s.removeUpload(id)
		s.publishChange(r, actionUploaded, u.Target)
		writeUploadOffset(w, offset)
		return
	}
	if err := f.Close(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", msgCloseStaged)
		return
	}
	writeUploadOffset(w, offset)
}

const chunkBufferSize = 32 * 1024

// copyChunk appends request body bytes to f and advances the upload offset.
func copyChunk(f *os.File, body io.Reader, u *Upload, remaining int64) {
	buf := make([]byte, chunkBufferSize)
	var total int64
	for total < remaining {
		want := int64(len(buf))
		if remaining-total < want {
			want = remaining - total
		}
		n, readErr := body.Read(buf[:want])
		if n > 0 {
			written, writeErr := f.Write(buf[:n])
			if written > 0 {
				u.offset.Add(int64(written))
				u.touch()
				total += int64(written)
			}
			if writeErr != nil || int64(written) != int64(n) {
				return
			}
		}
		if readErr != nil {
			return
		}
	}
}

func (s *Server) handleUploadAbort(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	u := s.findUpload(id)
	if u == nil {
		writeError(w, http.StatusNotFound, "not_found", msgUploadNotFound)
		return
	}
	if !lockUpload(w, u) {
		return
	}
	defer u.mu.Unlock()
	if err := os.Remove(u.tempPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		writeError(w, http.StatusInternalServerError, "internal", "Cannot remove the staged file")
		return
	}
	s.removeUpload(id)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUploadList(w http.ResponseWriter, r *http.Request) {
	snapshot := s.uploadsSnapshot()
	items := make([]pendingUpload, 0, len(snapshot))
	for _, u := range snapshot {
		items = append(items, pendingUpload{
			ID: u.ID, Path: u.Target, Offset: u.offset.Load(), Size: u.Size,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Path != items[j].Path {
			return items[i].Path < items[j].Path
		}
		return items[i].ID < items[j].ID
	})
	writeJSON(w, http.StatusOK, pendingListResponse{Uploads: items})
}
