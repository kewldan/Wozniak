package api

import (
	"embed"
	"io/fs"
	"log"
	"net/http"

	apispec "github.com/kewldan/Wozniak/api"
)

//go:embed docs
var docsContent embed.FS

var docsFiles = http.FileServer(http.FS(mustSub(docsContent, "docs")))

func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}

func (s *Server) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")

	if _, err := w.Write(apispec.OpenAPI); err != nil {
		log.Printf("write openapi: %v", err)
	}
}

func (s *Server) handleDocs(w http.ResponseWriter, r *http.Request) {
	page, err := docsContent.ReadFile("docs/index.html")
	if err != nil {
		log.Printf("read docs page: %v", err)
		writeProblem(w, internalProblem())
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	if _, err := w.Write(page); err != nil {
		log.Printf("write docs page: %v", err)
	}
}
