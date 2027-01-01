package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"strconv"
	"strings"
)

type createFolderRequest struct {
	Path string `json:"path"`
}

func (s *Server) handleCreateFolder(w http.ResponseWriter, r *http.Request) {
	var req createFolderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", msgInvalidJSON)
		return
	}
	rel := strings.TrimSuffix(req.Path, "/")
	if rel == "" {
		writeError(w, http.StatusBadRequest, "bad_path", msgFolderPathRequired)
		return
	}
	full, err := resolveSafe(s.root, rel)
	if err != nil {
		writePathError(w, err)
		return
	}
	if info, err := os.Stat(full); err == nil {
		if !info.IsDir() {
			writeError(w, http.StatusConflict, codeConflict, msgFileExists)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	} else if !errors.Is(err, fs.ErrNotExist) {
		writePathError(w, err)
		return
	}
	if err := os.MkdirAll(full, 0o755); err != nil {
		writePathError(w, err)
		return
	}
	s.publishChange(r, actionCreated, rel)
	writeJSON(w, http.StatusCreated, map[string]string{"path": rel})
}

func parseRecursive(v string) bool {
	b, err := strconv.ParseBool(v)
	return err == nil && b
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	rel := r.PathValue("path")
	entry, err := resolveEntry(s.root, rel)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writeError(w, http.StatusNotFound, "not_found", msgFileNotExists)
			return
		}
		writePathError(w, err)
		return
	}
	info, err := os.Lstat(entry)
	if err != nil {
		writePathError(w, err)
		return
	}
	if info.IsDir() && info.Mode()&fs.ModeSymlink == 0 {
		if !parseRecursive(r.URL.Query().Get("recursive")) {
			entries, err := os.ReadDir(entry)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "delete_failed", msgListFailure)
				return
			}
			if len(entries) > 0 {
				writeError(w, http.StatusConflict, "not_empty", "Folder is not empty")
				return
			}
			err = os.Remove(entry)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "delete_failed", msgRemoveFolderFailed)
				return
			}
			s.publishChange(r, actionDeleted, rel)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if err := os.RemoveAll(entry); err != nil {
			writeError(w, http.StatusInternalServerError, "delete_failed", msgRemoveFolderFailed)
			return
		}
		s.publishChange(r, actionDeleted, rel)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := os.Remove(entry); err != nil {
		writeError(w, http.StatusInternalServerError, "delete_failed", "Cannot remove the file")
		return
	}
	s.publishChange(r, actionDeleted, rel)
	w.WriteHeader(http.StatusNoContent)
}
