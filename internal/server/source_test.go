package server

import (
	"adm1warning/internal/jma"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestEarthquakeWorkerReflectsSelectedProvider(t *testing.T) {
	for _, tc := range []struct{ selected, want string }{{"dmdata", "dmdata"}, {"jma", "p2pquake"}} {
		feed := jma.NewEarthquakeFeed()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		runEarthquakeSource(ctx, feed, tc.selected, "test-key")
		encoded, err := json.Marshal(feed.Snapshot())
		if err != nil {
			t.Fatal(err)
		}
		var snapshot struct {
			Source string `json:"source"`
		}
		if err := json.Unmarshal(encoded, &snapshot); err != nil {
			t.Fatal(err)
		}
		if got := snapshot.Source; got != tc.want {
			t.Fatalf("selected %s: source=%s, want %s", tc.selected, got, tc.want)
		}
	}
}

func TestSourceSwitchStopsPreviousAndNeverReturnsKey(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var active atomic.Int32
	var overlap atomic.Bool
	started := make(chan string, 3)
	s := &sourceControl{parent: ctx, live: true, run: func(ctx context.Context, source, key string) {
		if active.Add(1) != 1 {
			overlap.Store(true)
		}
		started <- source
		<-ctx.Done()
		active.Add(-1)
	}}
	s.switchTo("jma", "")
	<-started
	r := httptest.NewRequest("POST", "http://localhost/api/source", strings.NewReader(`{"source":"dmdata","key":"test-secret"}`))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 200 || strings.Contains(w.Body.String(), "test-secret") {
		t.Fatal(w.Body.String())
	}
	select {
	case source := <-started:
		if source != "dmdata" {
			t.Fatal(source)
		}
	case <-time.After(time.Second):
		t.Fatal("new worker not started")
	}
	if overlap.Load() {
		t.Fatal("providers overlapped")
	}
	s.cancel()
	<-s.done
}
