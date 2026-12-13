package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenAPIYAML(t *testing.T) {
	server := &Server{}

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/openapi.yaml", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/yaml") {
		t.Errorf("content type = %q, want application/yaml", ct)
	}

	onDisk, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.yaml"))
	if err != nil {
		t.Fatalf("read repository spec: %v", err)
	}
	if !bytes.Equal(rec.Body.Bytes(), onDisk) {
		t.Error("served spec differs from api/openapi.yaml")
	}
}

func TestDocsPage(t *testing.T) {
	server := &Server{}

	for _, target := range []string{"/api/docs", "/api/docs/"} {
		rec := httptest.NewRecorder()
		server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", target, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Errorf("%s content type = %q, want text/html", target, ct)
		}
		if target == "/api/docs" && !strings.Contains(rec.Body.String(), "/api/openapi.yaml") {
			t.Error("docs page does not point at /api/openapi.yaml")
		}
	}

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/docs/swagger-ui-bundle.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("bundle status = %d, want 200", rec.Code)
	}
}
