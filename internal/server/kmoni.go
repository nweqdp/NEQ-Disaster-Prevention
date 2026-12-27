package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/gif"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type kmoniStation struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Lon  float64 `json:"lon"`
	Lat  float64 `json:"lat"`
	X    int     `json:"x"`
	Y    int     `json:"y"`
}
type kmoniPoint struct {
	Prefecture string   `json:"prefecture"`
	Intensity  *float64 `json:"intensity"`
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Lon        float64  `json:"lon"`
	Lat        float64  `json:"lat"`
	Color      string   `json:"color"`
	Available  bool     `json:"available"`
}
type kmoniState struct {
	Points []kmoniPoint `json:"points"`
	Time   time.Time    `json:"time"`
	Error  string       `json:"error"`
	Stale  bool         `json:"stale"`
	Source string       `json:"source"`
}
type kmoniMonitor struct {
	mu           sync.Mutex
	stations     []kmoniStation
	state        kmoniState
	requested    time.Time
	client       *http.Client
	clock        time.Time
	frameLag     time.Duration
	synced       time.Time
	syncedSource string
	source       string
}

const kmoniHost = "www.kmoni.bosai.go.jp"

// Kmoni's published `latest_time` commonly trails wall time by several
// seconds. Treat a frame as stale only after a full minute and a half; this
// keeps a normal delivery delay from turning every station gray.
const kmoniStaleAfter = 90 * time.Second

var errKmoniFrameMissing = errors.New("Kmoni HTTP 404")

func kmoniFrameFresh(now, frame time.Time) bool {
	age := now.Sub(frame)
	return !frame.IsZero() && age >= -5*time.Second && age <= kmoniStaleAfter
}

func kmoniShouldPublish(now, previous, next time.Time) bool {
	return kmoniFrameFresh(now, next) && (!kmoniFrameFresh(now, previous) || next.After(previous))
}

func registerKmoni(ctx context.Context, mux *http.ServeMux, path string) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	m := &kmoniMonitor{source: "kmoni", client: &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Host != kmoniHost || len(via) > 3 {
			return fmt.Errorf("unexpected Kmoni redirect")
		}
		return nil
	}}}
	if e = json.Unmarshal(b, &m.stations); e != nil {
		return e
	}
	if len(m.stations) < 100 {
		return fmt.Errorf("Kmoni station catalog incomplete")
	}
	seen := map[string]bool{}
	for _, s := range m.stations {
		if seen[s.ID] || s.ID == "" || s.Lat < 20 || s.Lat > 50 || s.Lon < 120 || s.Lon > 155 || s.X < 0 || s.X >= 352 || s.Y < 0 || s.Y >= 400 {
			return fmt.Errorf("invalid Kmoni station %s", s.ID)
		}
		seen[s.ID] = true
		m.state.Points = append(m.state.Points, kmoniPoint{ID: s.ID, Name: s.Name, Lon: s.Lon, Lat: s.Lat, Color: "#6d737c", Prefecture: strings.SplitN(s.Name, " ", 2)[0]})
	}
	m.state.Source = "kmoni"
	mux.HandleFunc("/api/kmoni", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			http.Error(w, "method not allowed", 405)
			return
		}
		m.mu.Lock()
		m.requested = time.Now()
		source := r.URL.Query().Get("source")
		if source == "" {
			source = "kmoni"
		}
		if source != "kmoni" {
			m.mu.Unlock()
			http.Error(w, "Unknown shaking monitor source", http.StatusBadRequest)
			return
		}
		if m.source != source {
			m.source = source
			m.state.Time = time.Time{}
			m.state.Error = ""
			m.state.Stale = true
			// Keep the API shape valid while the selected feed is loading. A nil
			// slice serializes as JSON null, but the UI expects an array.
			m.state.Points = make([]kmoniPoint, 0, len(m.stations))
			for _, station := range m.stations {
				m.state.Points = append(m.state.Points, kmoniPoint{
					ID: station.ID, Name: station.Name, Lon: station.Lon, Lat: station.Lat,
					Color: "#6d737c", Prefecture: strings.SplitN(station.Name, " ", 2)[0],
				})
			}
			m.state.Source = source
		}
		s := m.state
		s.Stale = !kmoniFrameFresh(time.Now(), s.Time)
		m.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(s)
	})
	go func() {
		timer := time.NewTicker(time.Second)
		defer timer.Stop()
		var lastFailureLog time.Time
		outageLogged := false
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			m.mu.Lock()
			active := time.Since(m.requested) < 5*time.Second
			source := m.source
			m.mu.Unlock()
			if !active {
				continue
			}
			err := m.poll(ctx, source)
			m.mu.Lock()
			fresh := kmoniFrameFresh(time.Now(), m.state.Time)
			if m.source == source {
				if err != nil {
					m.state.Error = err.Error()
				} else if fresh {
					m.state.Error = ""
				}
			}
			m.mu.Unlock()
			if err != nil && !fresh && ctx.Err() == nil && time.Since(lastFailureLog) >= time.Minute {
				log.Printf("Kmoni polling failed: %v", err)
				lastFailureLog = time.Now()
				outageLogged = true
			} else if err == nil && fresh && outageLogged {
				log.Print("Kmoni polling recovered")
				outageLogged = false
			}
		}
	}()
	return nil
}
func monitorEndpoint(source string) (string, string) {
	return "http://" + kmoniHost, "Kmoni"
}

func (m *kmoniMonitor) get(ctx context.Context, source, path string) ([]byte, error) {
	baseURL, label := monitorEndpoint(source)
	r, e := http.NewRequestWithContext(ctx, "GET", baseURL+path, nil)
	if e != nil {
		return nil, e
	}
	r.Header.Set("User-Agent", "JMA-Weather-Map-Private-Viewer/1.0")
	if path == "/webservice/server/pros/latest.json" {
		r.Header.Set("Cache-Control", "no-cache")
	}
	res, e := m.client.Do(r)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound && strings.HasSuffix(path, ".gif") {
		return nil, fmt.Errorf("%w for %s", errKmoniFrameMissing, path)
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("%s HTTP %d for %s", label, res.StatusCode, path)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 1<<20+1))
	if len(b) > 1<<20 {
		return nil, fmt.Errorf("Kmoni frame too large")
	}
	return b, e
}
func (m *kmoniMonitor) poll(ctx context.Context, source string) error {
	_, label := monitorEndpoint(source)
	if m.syncedSource != source {
		m.synced = time.Time{}
		m.clock = time.Time{}
		m.frameLag = 0
		m.syncedSource = source
	}
	if m.synced.IsZero() || time.Since(m.synced) > 30*time.Second {
		b, e := m.get(ctx, source, "/webservice/server/pros/latest.json")
		if e != nil {
			return e
		}
		var v struct {
			Latest string `json:"latest_time"`
		}
		if e = json.Unmarshal(b, &v); e != nil {
			return e
		}
		t, e := time.ParseInLocation("2006/01/02 15:04:05", v.Latest, time.FixedZone("JST", 9*3600))
		if e != nil {
			return fmt.Errorf("invalid %s timestamp", label)
		}
		if !kmoniFrameFresh(time.Now(), t) {
			return fmt.Errorf("%s feed timestamp %s is outside the freshness window", label, t.Format(time.RFC3339))
		}
		m.clock = t
		// Probe closer to the live edge after a successful run of delayed frames.
		if m.frameLag > 0 && !m.synced.IsZero() {
			m.frameLag -= time.Second
		}
		m.synced = time.Now()
	}
	latest := m.clock.Add(time.Since(m.synced)).Truncate(time.Second)
	m.mu.Lock()
	previous := m.state.Time
	m.mu.Unlock()
	now := time.Now()
	if !kmoniFrameFresh(now, latest) {
		m.synced = time.Time{}
		return fmt.Errorf("%s estimated frame timestamp is outside the freshness window", label)
	}
	// The published clock sometimes advances ahead of the station image.
	// Limit each poll to two image requests and remember the working delay.
	var b []byte
	var e error
	var t time.Time
	for attempt := 0; attempt < 2; attempt++ {
		t = latest.Add(-m.frameLag)
		if !kmoniFrameFresh(now, t) {
			m.frameLag = 0
			m.synced = time.Time{}
			return fmt.Errorf("%s delayed frame is outside the freshness window", label)
		}
		if !kmoniShouldPublish(now, previous, t) {
			// A delayed frame can be older than the last published one. Recheck
			// the server clock instead of extrapolating past the live edge.
			if !latest.After(previous) || m.frameLag > 0 {
				m.synced = time.Time{}
			}
			return nil
		}
		path := "/data/map_img/RealTimeImg/jma_s/" + t.Format("20060102") + "/" + t.Format("20060102150405") + ".jma_s.gif"
		b, e = m.get(ctx, source, path)
		if e == nil {
			break
		}
		if !errors.Is(e, errKmoniFrameMissing) || m.frameLag >= 60*time.Second {
			m.frameLag = 0
			m.synced = time.Time{}
			return e
		}
		m.frameLag = min(60*time.Second, max(time.Second, m.frameLag*2))
	}
	if e != nil {
		// Retain the learned delay and resync before the next attempt.
		m.synced = time.Time{}
		return e
	}
	points, e := sampleKmoni(b, m.stations)
	if e != nil {
		m.synced = time.Time{}
		return e
	}
	m.mu.Lock()
	if m.source != source {
		m.mu.Unlock()
		return nil
	}
	m.state.Points = points
	m.state.Time = t
	m.state.Source = source
	m.mu.Unlock()
	return nil
}
func sampleKmoni(b []byte, stations []kmoniStation) ([]kmoniPoint, error) {
	cfg, e := gif.DecodeConfig(bytes.NewReader(b))
	if e != nil {
		return nil, e
	}
	if cfg.Width != 352 || cfg.Height != 400 {
		return nil, fmt.Errorf("Kmoni image layout changed")
	}
	img, e := gif.Decode(bytes.NewReader(b))
	if e != nil {
		return nil, e
	}
	points := make([]kmoniPoint, 0, len(stations))
	for _, s := range stations {
		r, g, b, a := img.At(s.X, s.Y).RGBA()
		color := "#6d737c"
		available := a > 0 && (r != g || g != b)
		if available {
			color = fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
		}
		var intensity *float64
		if v, ok := kmoniIntensityColors[color]; available && ok {
			intensity = &v
		}
		points = append(points, kmoniPoint{ID: s.ID, Name: s.Name, Lon: s.Lon, Lat: s.Lat, Color: color, Available: available, Intensity: intensity, Prefecture: strings.SplitN(s.Name, " ", 2)[0]})
	}
	return points, nil
}
