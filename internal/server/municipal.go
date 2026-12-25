package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
)

// Boundary requests are local-only. Missing files never trigger network access.
func municipalBoundaries(dir, bundled string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			http.Error(w, "method not allowed", 405)
			return
		}
		pref, e := strconv.Atoi(r.URL.Query().Get("pref"))
		if e != nil || pref < 1 || pref > 47 {
			http.Error(w, "invalid prefecture", 400)
			return
		}
		name := fmt.Sprintf("%02d.json", pref)
		for _, root := range []string{bundled, dir} {
			file := filepath.Join(root, name)
			if _, e := os.Stat(file + ".invalid"); e == nil {
				http.Error(w, "Installed files are prefecture shapes, not municipal boundaries. Using offline ADM1 map.", 422)
				return
			}
			if info, e := os.Stat(file); e == nil && !info.IsDir() {
				w.Header().Set("Content-Type", "application/geo+json")
				w.Header().Set("Cache-Control", "public, max-age=86400")
				http.ServeFile(w, r, file)
				return
			}
		}
		http.Error(w, "Municipal map not installed. Offline prefecture map remains available.", 404)
	}
}
