package server

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

type kmoniTransport func(*http.Request) (*http.Response, error)

func (f kmoniTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestKmoniRecoversFromMissingLatestImage(t *testing.T) {
	latest := time.Now().In(time.FixedZone("JST", 9*3600)).Truncate(time.Second).Add(-6 * time.Second)
	var imageBytes bytes.Buffer
	img := image.NewPaletted(image.Rect(0, 0, 352, 400), color.Palette{color.RGBA{0, 43, 231, 255}})
	if err := gif.Encode(&imageBytes, img, nil); err != nil {
		t.Fatal(err)
	}
	var requests int
	m := &kmoniMonitor{source: "kmoni", stations: []kmoniStation{{ID: "sample"}}}
	m.client = &http.Client{Transport: kmoniTransport(func(req *http.Request) (*http.Response, error) {
		status := http.StatusOK
		var body io.Reader = bytes.NewReader(imageBytes.Bytes())
		if strings.HasSuffix(req.URL.Path, "latest.json") {
			body = strings.NewReader(`{"latest_time":"` + latest.Format("2006/01/02 15:04:05") + `"}`)
		} else {
			requests++
			if strings.Contains(req.URL.Path, latest.Format("20060102150405")) {
				status = http.StatusNotFound
			}
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(body)}, nil
	})}
	if err := m.poll(context.Background(), "kmoni"); err != nil {
		t.Fatal(err)
	}
	if requests != 2 || !m.state.Time.Equal(latest.Add(-time.Second)) || !m.state.Points[0].Available {
		t.Fatalf("expected the previous station image, got %d requests at %s", requests, m.state.Time)
	}
	m.synced = m.synced.Add(-2 * time.Second)
	if err := m.poll(context.Background(), "kmoni"); err != nil {
		t.Fatal(err)
	}
	if requests != 3 || !m.state.Time.Equal(latest.Add(time.Second)) {
		t.Fatal("polling did not continue using the working delay")
	}
}

func TestKmoniColorsAndUnavailable(t *testing.T) {
	img := image.NewPaletted(image.Rect(0, 0, 352, 400), color.Palette{color.RGBA{0, 0, 0, 0}, color.RGBA{0, 43, 231, 255}})
	img.SetColorIndex(4, 5, 1)
	var b bytes.Buffer
	if err := gif.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	points, err := sampleKmoni(b.Bytes(), []kmoniStation{{ID: "sample", X: 4, Y: 5}, {ID: "missing", X: 6, Y: 5}})
	if err != nil {
		t.Fatal(err)
	}
	if points[0].Color != "#002be7" || !points[0].Available || points[1].Available {
		t.Fatal(points)
	}
	if points[0].Intensity == nil || *points[0].Intensity != -2.4 || points[1].Intensity != nil {
		t.Fatal("invalid intensity estimate", points)
	}
	b.Reset()
	gif.Encode(&b, image.NewPaletted(image.Rect(0, 0, 2, 2), img.Palette), nil)
	if _, err := sampleKmoni(b.Bytes(), nil); err == nil {
		t.Fatal("changed image layout accepted")
	}
}
func TestKmoniCatalog(t *testing.T) {
	b, err := os.ReadFile("../../config/kmoni-stations.json")
	if err != nil {
		t.Fatal(err)
	}
	var stations []kmoniStation
	if err = json.Unmarshal(b, &stations); err != nil {
		t.Fatal(err)
	}
	if len(stations) != 1632 {
		t.Fatal(len(stations))
	}
	for _, s := range stations {
		if s.X < 0 || s.X >= 352 || s.Y < 0 || s.Y >= 400 || s.Lat < 20 || s.Lat > 50 {
			t.Fatal(s)
		}
	}
}
func TestKmoniNormalDeliveryDelayIsFresh(t *testing.T) {
	m := &kmoniMonitor{state: kmoniState{Time: time.Now().Add(-20 * time.Second)}}
	m.mu.Lock()
	s := m.state
	s.Stale = time.Since(s.Time) > kmoniStaleAfter
	m.mu.Unlock()
	if s.Stale {
		t.Fatal("ordinary Kmoni delivery delay was marked stale")
	}
	old := time.Now().Add(-kmoniStaleAfter - time.Second)
	if time.Since(old) <= kmoniStaleAfter {
		t.Fatal("old frame was not stale")
	}
}
func TestKmoniRecoversFromInvalidPreviousTimestamp(t *testing.T) {
	now := time.Date(2026, 12, 24, 3, 0, 0, 0, time.UTC)
	next := now.Add(-10 * time.Second)
	future := now.Add(time.Hour)
	if !kmoniShouldPublish(now, future, next) {
		t.Fatal("valid frame could not replace a previous frame ahead of the clock")
	}
	if kmoniShouldPublish(now, now.Add(-9*time.Second), next) {
		t.Fatal("an older frame replaced a valid newer frame")
	}
	if kmoniShouldPublish(now, time.Time{}, future) {
		t.Fatal("an invalid future frame was accepted")
	}
}

func TestKmoniCapturedFrame(t *testing.T) {
	path := os.Getenv("KMONI_TEST_FRAME")
	if path == "" {
		t.Skip("optional captured frame")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	catalog, _ := os.ReadFile("../../config/kmoni-stations.json")
	var stations []kmoniStation
	json.Unmarshal(catalog, &stations)
	points, err := sampleKmoni(b, stations)
	if err != nil {
		t.Fatal(err)
	}
	active := 0
	for _, p := range points {
		if p.Available {
			active++
		}
	}
	if active < 1000 {
		t.Fatalf("too few mapped colors: %d", active)
	}
	t.Logf("%d of %d stations have a color in captured frame", active, len(points))
}
func TestKmoniLive(t *testing.T) {
	if os.Getenv("KMONI_TEST_LIVE") == "" {
		t.Skip("optional live connection test")
	}
	catalog, _ := os.ReadFile("../../config/kmoni-stations.json")
	m := &kmoniMonitor{source: "kmoni"}
	json.Unmarshal(catalog, &m.stations)
	m.client = &http.Client{Timeout: 5 * time.Second}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := m.poll(ctx, "kmoni"); err != nil {
		t.Fatal(err)
	}
	if m.state.Time.IsZero() || len(m.state.Points) != 1632 {
		t.Fatal("no live station frame")
	}
	t.Log(m.state.Time)
}
