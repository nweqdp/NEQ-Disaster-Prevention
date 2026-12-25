package server

import (
	"adm1warning/internal/jma"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Bounds are derived from the same bundled polygons used by the renderer.
func earthquakeBounds(web string) (map[string][4]float64, error) {
	result := map[string][4]float64{}
	for _, name := range []string{"earthquake.json", "earthquake-cities.json", "JPN.json"} {
		b, err := os.ReadFile(filepath.Join(web, "data", name))
		if err != nil {
			return nil, err
		}
		var fc struct {
			Features []struct {
				Properties struct {
					Code     string `json:"code"`
					ShapeISO string `json:"shapeISO"`
				}
				Geometry struct{ Coordinates any }
			}
		}
		if err = json.Unmarshal(b, &fc); err != nil {
			return nil, err
		}
		for _, f := range fc.Features {
			box := [4]float64{180, 90, -180, -90}
			var visit func(any)
			visit = func(v any) {
				a, ok := v.([]any)
				if !ok {
					return
				}
				if len(a) >= 2 {
					if x, ok := a[0].(float64); ok {
						if y, ok := a[1].(float64); ok {
							box[0] = min(box[0], x)
							box[1] = min(box[1], y)
							box[2] = max(box[2], x)
							box[3] = max(box[3], y)
							return
						}
					}
				}
				for _, c := range a {
					visit(c)
				}
			}
			visit(f.Geometry.Coordinates)
			if box[0] < box[2] {
				code := f.Properties.Code
				if code == "" {
					code = f.Properties.ShapeISO
				}
				if code != "" {
					result[code] = box
				}
			}
		}
	}
	return result, nil
}
func quakeNotice(q jma.Earthquake, bounds map[string][4]float64) (jma.Announcement, bool) {
	box := [4]float64{180, 90, -180, -90}
	extend := func(b [4]float64) {
		box[0] = min(box[0], b[0])
		box[1] = min(box[1], b[1])
		box[2] = max(box[2], b[2])
		box[3] = max(box[3], b[3])
	}
	if q.Position != nil {
		p := q.Position
		extend([4]float64{p[0] - .5, p[1] - .5, p[0] + .5, p[1] + .5})
	}
	for _, list := range [][]jma.IntensityArea{q.Areas, q.Cities} {
		for _, a := range list {
			if b, ok := bounds[a.Code]; ok {
				extend(b)
			}
		}
	}
	for _, a := range q.Prefectures {
		code := strings.TrimSpace(a.Code)
		if len(code) < 2 {
			code = strings.Repeat("0", 2-len(code)) + code
		}
		if b, ok := bounds["JP-"+code]; ok {
			extend(b)
		}
	}
	if box[0] >= box[2] {
		return jma.Announcement{}, false
	}
	return jma.Announcement{Kind: "earthquake", Earthquake: &q, ID: q.Revision, ISO: "earthquake:" + q.ID, Name: q.Place, Time: q.Time, Explanation: q.Explanation, Speech: jma.EarthquakeSpeech(q), Bounds: box}, true
}
func registerEarthquakes(ctx context.Context, mux *http.ServeMux, announcer *jma.Announcer, web, mode string, supplied ...*jma.EarthquakeFeed) error {
	bounds, err := earthquakeBounds(web)
	if err != nil {
		return fmt.Errorf("earthquake boundaries: %w", err)
	}
	feed := jma.NewEarthquakeFeed()
	if len(supplied) > 0 {
		feed = supplied[0]
	}
	started := time.Now()
	feed.OnUpdate = func(q jma.Earthquake) {
		if q.Cancelled {
			announcer.CancelKey("earthquake:" + q.ID)
			return
		}
		if q.Issued.Before(started) || time.Since(q.Issued) > 10*time.Minute {
			return
		}
		if len(q.Areas) == 0 && q.Position == nil {
			return
		}
		if n, ok := quakeNotice(q, bounds); ok {
			if q.InfoType == "訂正" {
				n.Speech = "地震情報に訂正がありました。\n" + n.Speech
			}
			announcer.PresentUpdate(n)
		}
	}
	feed.OnLongPeriodUpdate = func(o jma.LongPeriodObservation) {
		if o.Cancelled {
			announcer.CancelKey("long-period:" + o.ID)
			return
		}
		if o.Issued.Before(started) || time.Since(o.Issued) > 10*time.Minute {
			return
		}
		announcer.Enqueue(jma.Announcement{Kind: "long-period", ID: o.Revision, ISO: "long-period:" + o.ID, Name: jma.LongPeriodTitle, Time: o.Time, Speech: jma.LongPeriodSpeech(o)})
	}
	if mode == "live" {
		if len(supplied) == 0 {
			go runEarthquakeSource(ctx, feed, "jma", "")
		}
	} else if mode == "demo" {
		f, e := os.Open("fixtures/earthquake-reference.xml")
		if e != nil {
			return e
		}
		q, e := jma.ParseEarthquake(f)
		f.Close()
		if e != nil {
			return e
		}
		feed.Apply(q)
		feed.Check(nil)
	}
	mux.HandleFunc("/api/earthquakes", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			http.Error(w, "method not allowed", 405)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(feed.Snapshot())
	})
	mux.HandleFunc("/api/earthquake-focus", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method not allowed", 405)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, e := url.Parse(origin)
			if e != nil || u.Host != r.Host {
				http.Error(w, "origin rejected", 403)
				return
			}
		}
		var request struct {
			ID string `json:"id"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&request) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		q, ok := feed.Get(request.ID)
		if !ok {
			http.Error(w, "earthquake unavailable", 404)
			return
		}
		n, ok := quakeNotice(q, bounds)
		if !ok {
			http.Error(w, "location not yet reported", 409)
			return
		}
		announcer.Present(n)
		w.WriteHeader(202)
	})
	return nil
}
