package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNoStoreJSONOnlyAffectsJSON(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html>"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "data", "catalog.json"), []byte(`{"count":0}`), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	handler := noStoreJSON(http.FileServer(http.Dir(dir)))

	tests := []struct {
		path      string
		wantCode  int
		wantCache string
	}{
		{"/", http.StatusOK, ""},
		{"/index.html", http.StatusMovedPermanently, ""}, // http.FileServer canonicalises to /
		{"/data/catalog.json", http.StatusOK, "no-store"},
		{"/missing.json", http.StatusNotFound, "no-store"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if rec.Code != tt.wantCode {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantCode)
			}
			if got := rec.Header().Get("Cache-Control"); got != tt.wantCache {
				t.Errorf("Cache-Control = %q, want %q", got, tt.wantCache)
			}
		})
	}
}
