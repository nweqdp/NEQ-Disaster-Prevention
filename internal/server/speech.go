package server

import (
	"adm1warning/internal/jma"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type speechSettings struct {
	Engine string  `json:"engine"`
	Port   int     `json:"port"`
	Voice  int     `json:"voice"`
	Rate   float64 `json:"rate"`
	Pitch  float64 `json:"pitch"`
	Volume float64 `json:"volume"`
}

func (s speechSettings) valid() bool {
	return (s.Engine == "system" || s.Engine == "bouyomi") && s.Port >= 1 && s.Port <= 65535 &&
		s.Voice >= 0 && s.Voice <= 8 && s.Rate >= .5 && s.Rate <= 3 && s.Pitch >= .5 && s.Pitch <= 2 && s.Volume >= 0 && s.Volume <= 1
}

type speechItem struct {
	speechSettings
	Text    string    `json:"text"`
	Created time.Time `json:"-"`
}

type speechService struct {
	mu         sync.Mutex
	path, host string
	settings   speechSettings
	pending    []speechItem
}

func newSpeech(path, address string) *speechService {
	host, port, _ := net.SplitHostPort(address)
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		n = 50001
	}
	s := &speechService{path: path, host: host, settings: speechSettings{"bouyomi", n, 0, 1, 1, 1}}
	var saved speechSettings
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &saved) == nil && saved.valid() {
		s.settings = saved
	}
	return s
}

func (s *speechService) send(ctx context.Context, _ string, text string) error {
	s.mu.Lock()
	settings := s.settings
	s.mu.Unlock()
	return s.speak(ctx, settings, text)
}

func (s *speechService) speak(ctx context.Context, settings speechSettings, text string) error {
	if s.host == "" || text == "" || settings.Volume == 0 {
		return nil
	}
	if settings.Engine == "bouyomi" {
		address := net.JoinHostPort(s.host, strconv.Itoa(settings.Port))
		err := jma.SpeakAdjusted(ctx, address, text, settings.Rate, settings.Pitch, settings.Volume, settings.Voice)
		if err == nil || ctx.Err() != nil {
			return err
		}
	}
	// WebView2 plays the system voice, including fallback when TCP is unavailable.
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.pending) >= 32 {
		s.pending = s.pending[1:]
	}
	s.pending = append(s.pending, speechItem{settings, text, time.Now()})
	return nil
}

func (s *speechService) drain() []speechItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	var items []speechItem
	for _, item := range s.pending {
		if time.Since(item.Created) < 15*time.Second {
			items = append(items, item)
		}
	}
	s.pending = nil
	return items
}

func (s *speechService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		s.mu.Lock()
		defer s.mu.Unlock()
		json.NewEncoder(w).Encode(s.settings)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Host != r.Host {
			http.Error(w, "origin rejected", 403)
			return
		}
	}
	var request struct {
		speechSettings
		Test bool `json:"test"`
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&request) != nil || !request.valid() {
		http.Error(w, "Invalid speech settings", 400)
		return
	}
	if request.Test {
		if s.host == "" {
			http.Error(w, "Speech disabled", 409)
			return
		}
		s.speak(r.Context(), request.speechSettings, "音声のテストです。")
	} else {
		s.mu.Lock()
		defer s.mu.Unlock()
		data, _ := json.Marshal(request.speechSettings)
		if err := os.WriteFile(s.path+".tmp", data, 0600); err != nil || os.Rename(s.path+".tmp", s.path) != nil {
			http.Error(w, "Unable to save speech settings", 500)
			return
		}
		s.settings = request.speechSettings
	}
	json.NewEncoder(w).Encode(request.speechSettings)
}
func (s *speechService) engine() string { s.mu.Lock(); defer s.mu.Unlock(); return s.settings.Engine }
