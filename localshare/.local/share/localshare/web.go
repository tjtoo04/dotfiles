package main

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed web/index.html
var indexHTML []byte

//go:embed web/fonts/*.woff2
var fontFiles embed.FS

const (
	fontPathPrefix  = "/fonts/"
	fontContentType = "font/woff2"
)

// handleFont serves an embedded font file with long-term caching.
func (s *Server) handleFont(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !fs.ValidPath(name) || name == "." {
		http.NotFound(w, r)
		return
	}
	data, err := fontFiles.ReadFile("web/fonts/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", fontContentType)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(data)
}
