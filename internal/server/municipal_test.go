package server

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestMunicipalReadsBundledMapOffline(t *testing.T) {
	dir := t.TempDir()
	body := `{"type":"FeatureCollection","features":[]}`
	if e := os.WriteFile(filepath.Join(dir, "01.json"), []byte(body), 0600); e != nil {
		t.Fatal(e)
	}
	w := httptest.NewRecorder()
	municipalBoundaries(t.TempDir(), dir)(w, httptest.NewRequest("GET", "/api/municipal-boundaries?pref=01", nil))
	if w.Code != 200 || w.Body.String() != body {
		t.Fatalf("bundled read failed: %d", w.Code)
	}
}
