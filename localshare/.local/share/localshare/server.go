package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	cookieName     = "localshare_token"
	headerAuth     = "X-Auth-Token"
	stagingDir     = ".localshare-uploads"
	defaultPort    = "8080"
	healthPath     = "/health"
	tokenPath      = "/api/token"
	codeUnauth     = "unauthorized"
	msgListFailure = "Cannot read the folder"

	headerUploadOffset    = "Upload-Offset"
	headerUploadLength    = "Upload-Length"
	codeConflict          = "conflict"
	codeUploadLocked      = "upload_locked"
	codeOffsetMismatch    = "offset_mismatch"
	msgInvalidJSON        = "invalid JSON body"
	msgUploadNotFound     = "Upload does not exist"
	msgUploadLocked       = "Another chunk is in progress"
	msgTargetIsFolder     = "Target is a folder"
	msgCloseStaged        = "Cannot close the staged file"
	msgFolderPathRequired = "Folder path is required"
	msgRemoveFolderFailed = "Cannot remove the folder"
	msgFileNotExists      = "File does not exist"
	msgFileExists         = "A file with that name exists"
)

type Config struct {
	Addr          string
	Port          string
	Root          string
	Token         string
	UploadTTL     time.Duration
	CleanInterval time.Duration
}

type Server struct {
	cfg  Config
	root string
	mux  *http.ServeMux

	uploadsMu sync.Mutex
	uploads   map[string]*Upload
	events    *eventHub

	stop     chan struct{}
	stopOnce sync.Once
}

type Entry struct {
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	Size      int64     `json:"size"`
	ModTime   time.Time `json:"modTime"`
	MediaType string    `json:"mediaType,omitempty"`
}

type listResponse struct {
	Path    string  `json:"path"`
	Entries []Entry `json:"entries"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type apiErrorBody struct {
	Error apiError `json:"error"`
}

func defaultConfig() Config {
	return Config{
		Addr:          "0.0.0.0",
		Port:          defaultPort,
		Root:          "/usr/share/localshare",
		UploadTTL:     24 * time.Hour,
		CleanInterval: time.Hour,
	}
}

func New(cfg *Config) (*Server, error) {
	def := defaultConfig()
	if cfg.Root == "" {
		cfg.Root = def.Root
	}
	if cfg.Port == "" {
		cfg.Port = def.Port
	}
	if cfg.Addr == "" {
		cfg.Addr = def.Addr
	}
	if cfg.UploadTTL <= 0 {
		cfg.UploadTTL = def.UploadTTL
	}
	if cfg.CleanInterval <= 0 {
		cfg.CleanInterval = def.CleanInterval
	}
	if err := os.MkdirAll(cfg.Root, 0o755); err != nil {
		return nil, err
	}
	root, err := filepath.EvalSymlinks(cfg.Root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(root, stagingDir), 0o755); err != nil {
		return nil, err
	}
	s := &Server{cfg: *cfg, root: root, uploads: make(map[string]*Upload), events: newEventHub(), stop: make(chan struct{})}
	s.routes()
	s.startCleaner()
	return s, nil
}

func (s *Server) Root() string { return s.root }

// Stop ends the background cleanup task.
func (s *Server) Stop() {
	s.stopOnce.Do(func() { close(s.stop) })
}

func (s *Server) routes() {
	s.mux = http.NewServeMux()
	s.mux.HandleFunc("GET /{$}", s.handleIndex)
	s.mux.HandleFunc("GET "+fontPathPrefix+"{name}", s.handleFont)
	s.mux.HandleFunc("GET "+healthPath, s.handleHealth)
	s.mux.HandleFunc("POST "+tokenPath, s.handleToken)
	s.mux.HandleFunc("GET /api/list", s.handleList)
	s.mux.HandleFunc("GET /api/files/{path...}", s.handleDownload)
	s.mux.HandleFunc("GET /api/zip", s.handleZip)
	s.mux.HandleFunc("DELETE /api/files/{path...}", s.handleDelete)
	s.mux.HandleFunc("POST /api/folders", s.handleCreateFolder)
	s.mux.HandleFunc("POST /api/uploads", s.handleUploadCreate)
	s.mux.HandleFunc("GET /api/uploads", s.handleUploadList)
	s.mux.HandleFunc("GET /api/events", s.handleEvents)
	s.mux.HandleFunc("HEAD /api/uploads/{id}", s.handleUploadHead)
	s.mux.HandleFunc("PATCH /api/uploads/{id}", s.handleUploadPatch)
	s.mux.HandleFunc("DELETE /api/uploads/{id}", s.handleUploadAbort)
}

// Handler returns the HTTP handler with token enforcement when a token is set.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		public := r.URL.Path == healthPath || r.URL.Path == tokenPath || r.URL.Path == "/" || strings.HasPrefix(r.URL.Path, fontPathPrefix)
		if s.cfg.Token != "" && !public {
			if !s.tokenOK(r) {
				writeError(w, http.StatusUnauthorized, codeUnauth, "Token is missing or wrong")
				return
			}
		}
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) tokenOK(r *http.Request) bool {
	got := r.Header.Get(headerAuth)
	if got == "" {
		if c, err := r.Cookie(cookieName); err == nil {
			got = c.Value
		}
	}
	if got == "" {
		return false
	}
	return s.tokenMatches(got)
}

func (s *Server) tokenMatches(got string) bool {
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.Token)) == 1
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(indexHTML)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleToken(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Token == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", msgInvalidJSON)
		return
	}
	if !s.tokenMatches(body.Token) {
		writeError(w, http.StatusUnauthorized, codeUnauth, "Token is wrong")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    body.Token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	rel := r.URL.Query().Get("path")
	dir, err := resolveSafe(s.root, rel)
	if err != nil {
		writePathError(w, err)
		return
	}
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writeError(w, http.StatusNotFound, "not_found", "Folder does not exist")
			return
		}
		writeError(w, http.StatusInternalServerError, "list_failed", msgListFailure)
		return
	}
	if !info.IsDir() {
		writeError(w, http.StatusBadRequest, "not_a_folder", "path is not a folder")
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "list_failed", msgListFailure)
		return
	}
	resp := listResponse{Path: strings.TrimPrefix(rel, "/"), Entries: make([]Entry, 0, len(entries))}
	for _, de := range entries {
		name := de.Name()
		if rel == "" && name == stagingDir {
			continue
		}
		full := filepath.Join(dir, name)
		if de.Type()&fs.ModeSymlink != 0 {
			entryRel := name
			if rel != "" {
				entryRel = strings.TrimSuffix(rel, "/") + "/" + name
			}
			if _, err := resolveSafe(s.root, entryRel); err != nil {
				continue
			}
		}
		fi, err := os.Stat(full)
		if err != nil {
			continue
		}
		entry := Entry{Name: name, ModTime: fi.ModTime().UTC(), Size: fi.Size()}
		if fi.IsDir() {
			entry.Type = "dir"
			entry.Size = 0
		} else {
			entry.Type = "file"
			entry.MediaType = mime.TypeByExtension(filepath.Ext(name))
			if entry.MediaType == "" {
				entry.MediaType = "application/octet-stream"
			}
		}
		resp.Entries = append(resp.Entries, entry)
	}
	sort.Slice(resp.Entries, func(i, j int) bool {
		a, b := resp.Entries[i], resp.Entries[j]
		if a.Type != b.Type {
			return a.Type == "dir"
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	rel := r.PathValue("path")
	if rel == "" {
		writeError(w, http.StatusBadRequest, "bad_path", "file path is missing")
		return
	}
	full, err := resolveSafe(s.root, rel)
	if err != nil {
		writePathError(w, err)
		return
	}
	f, err := os.Open(full)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writeError(w, http.StatusNotFound, "not_found", msgFileNotExists)
			return
		}
		writeError(w, http.StatusInternalServerError, "open_failed", "Cannot open the file")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "open_failed", "Cannot read the file")
		return
	}
	if info.IsDir() {
		writeError(w, http.StatusBadRequest, "not_a_file", "path is a folder")
		return
	}
	w.Header().Set("ETag", fileETag(info))
	if info.Size() == 0 && r.Header.Get("Range") != "" {
		w.Header().Set("Content-Range", "bytes */0")
		writeError(w, http.StatusRequestedRangeNotSatisfiable, "range_not_satisfiable", "requested range is not satisfiable")
		return
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

func fileETag(info fs.FileInfo) string {
	return fmt.Sprintf(`"%x-%x"`, info.Size(), info.ModTime().UnixNano())
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, apiErrorBody{Error: apiError{Code: code, Message: message}})
}

func writePathError(w http.ResponseWriter, err error) {
	var pe *pathError
	if errors.As(err, &pe) {
		writeError(w, pe.status, pe.code, pe.msg)
		return
	}
	if errors.Is(err, fs.ErrNotExist) {
		writeError(w, http.StatusNotFound, "not_found", msgFileNotExists)
		return
	}
	if errors.Is(err, syscall.ENOTDIR) {
		writeError(w, http.StatusBadRequest, "bad_path", "invalid path")
		return
	}
	writeError(w, http.StatusInternalServerError, "internal", "internal error")
}
