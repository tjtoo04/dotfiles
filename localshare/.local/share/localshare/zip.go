package main

import (
	"archive/zip"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type zipItem struct {
	name       string
	sourcePath string
}

func (s *Server) handleZip(w http.ResponseWriter, r *http.Request) {
	paths := r.URL.Query()["path"]
	if len(paths) == 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "One or more path parameters are required")
		return
	}
	items := make([]zipItem, 0)
	seen := make(map[string]bool)
	add := func(name, full string) {
		if seen[name] {
			return
		}
		seen[name] = true
		items = append(items, zipItem{name: name, sourcePath: full})
	}
	for _, rel := range paths {
		baseRel := strings.TrimSuffix(rel, "/")
		full, err := resolveSafe(s.root, baseRel)
		if err != nil {
			writePathError(w, err)
			return
		}
		info, err := os.Stat(full)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				writeError(w, http.StatusNotFound, "not_found", msgFileNotExists)
				return
			}
			writePathError(w, err)
			return
		}
		if !info.IsDir() {
			if info.Mode().IsRegular() {
				add(baseRel, full)
			}
			continue
		}
		err = filepath.WalkDir(full, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			rootRel, err := filepath.Rel(s.root, p)
			if err != nil {
				return err
			}
			if isStagingRel(filepath.ToSlash(rootRel)) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			sub, err := filepath.Rel(full, p)
			if err != nil {
				return err
			}
			add(path.Join(baseRel, filepath.ToSlash(sub)), p)
			return nil
		})
		if err != nil {
			writePathError(w, err)
			return
		}
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="localshare.zip"`)
	zw := zip.NewWriter(w)
	for _, item := range items {
		// An entry can vanish after validation; omit it from the stream.
		info, err := os.Stat(item.sourcePath)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			continue
		}
		hdr.Name = item.name
		hdr.Method = zip.Store
		dst, err := zw.CreateHeader(hdr)
		if err != nil {
			return
		}
		src, err := os.Open(item.sourcePath)
		if err != nil {
			continue
		}
		_, err = io.Copy(dst, src)
		_ = src.Close()
		if err != nil {
			return
		}
	}
	_ = zw.Close()
}
