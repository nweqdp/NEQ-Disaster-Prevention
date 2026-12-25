package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// The previous worker is fully stopped before a replacement is started.
type sourceControl struct {
	mu       sync.Mutex
	parent   context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	source   string
	key      string
	run      func(context.Context, string, string)
	live     bool
	statusMu sync.Mutex
	checked  time.Time
	state    string
	message  string
}

func (s *sourceControl) current() (string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.source, s.key
}

func (s *sourceControl) record(state, message string) {
	s.statusMu.Lock()
	defer s.statusMu.Unlock()
	s.state = state
	s.message = message
	s.checked = time.Now()
}

func (s *sourceControl) switchTo(source, key string) {
	if s.cancel != nil {
		s.cancel()
		<-s.done
	}
	s.source = source
	s.key = key
	s.record("connecting", "")
	ctx, cancel := context.WithCancel(s.parent)
	s.cancel = cancel
	s.done = make(chan struct{})
	go func() { defer close(s.done); s.run(ctx, source, key) }()
}
func (s *sourceControl) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Method == "POST" {
		if !s.live {
			http.Error(w, "Data source switching requires live mode", 400)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, e := url.Parse(origin)
			if e != nil || u.Host != r.Host {
				http.Error(w, "origin rejected", 403)
				return
			}
		}
		var v struct {
			Source string `json:"source"`
			Key    string `json:"key"`
		}
		if e := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&v); e != nil {
			http.Error(w, "Invalid settings", 400)
			return
		}
		if v.Source != "jma" && v.Source != "dmdata" {
			http.Error(w, "Unknown source", 400)
			return
		}
		key := strings.TrimSpace(v.Key)
		if key == "" {
			key = s.key
		}
		if v.Source == "dmdata" && key == "" {
			http.Error(w, "Enter your DMDATA API key", 400)
			return
		}
		s.switchTo(v.Source, key)
	} else if r.Method != "GET" {
		http.Error(w, "method not allowed", 405)
		return
	}
	s.statusMu.Lock()
	defer s.statusMu.Unlock()
	state := s.state
	message := s.message
	if state == "connecting" && time.Since(s.checked) > 30*time.Second {
		state = "error"
		message = "Connection check timed out. Apply and connect to retry."
	}
	if state == "catchup" && time.Since(s.checked) > 90*time.Second {
		state = "stale"
		message = "Weather catch-up stopped reporting progress. Apply and connect to retry."
	}
	if state == "active" && time.Since(s.checked) > 3*time.Minute {
		state = "stale"
	}
	if !s.live {
		state = "inactive"
	}
	json.NewEncoder(w).Encode(map[string]any{"source": s.source, "hasKey": s.key != "", "live": s.live, "state": state, "checked": s.checked, "message": message})
}
