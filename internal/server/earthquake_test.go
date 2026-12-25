package server

import (
	"adm1warning/internal/jma"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestEarthquakeFocus(t *testing.T) {
	bounds, e := earthquakeBounds("../../public")
	if e != nil {
		t.Fatal(e)
	}
	f, e := os.Open("../../fixtures/earthquake-reference.xml")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	q, e := jma.ParseEarthquake(f)
	if e != nil {
		t.Fatal(e)
	}
	n, ok := quakeNotice(q, bounds)
	if !ok || n.Kind != "earthquake" || n.Earthquake == nil || n.Bounds[0] >= 141.7 || n.Bounds[2] <= 141.7 || !strings.Contains(n.Speech, "マグニチュード") {
		t.Fatalf("invalid focus: %+v", n)
	}
}
func TestEarthquakeRouteMethods(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mux := http.NewServeMux()
	if e := registerEarthquakes(ctx, mux, jma.NewAnnouncer(""), "../../public", "files"); e != nil {
		t.Fatal(e)
	}
	for _, c := range []struct {
		method, path, origin, body string
		status                     int
	}{{"GET", "/api/earthquakes", "", "", 200}, {"POST", "/api/earthquakes", "", "", 405}, {"GET", "/api/earthquake-focus", "", "", 405}, {"POST", "/api/earthquake-focus", "https://evil.example", "{}", 403}, {"POST", "/api/earthquake-focus", "", "{bad", 400}, {"POST", "/api/earthquake-focus", "", "{\"id\":\"missing\"}", 404}} {
		r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		r.Header.Set("Origin", c.origin)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != c.status {
			t.Fatalf("%s %s got %d", c.method, c.path, w.Code)
		}
	}
}
