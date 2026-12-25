package sounds

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Setting struct {
	Enabled bool   `json:"enabled"`
	Volume  int    `json:"volume"`
	Name    string `json:"name"`
	File    string `json:"-"`
}
type Manager struct {
	mu       sync.Mutex
	play     sync.Mutex
	dir      string
	settings map[string]Setting
}

var Keys = []string{"2", "3", "4", "5", "cancellation", "tornado", "typhoon", "earthquake", "kmoni-1", "kmoni-2", "kmoni-3", "kmoni-4", "kmoni-5-", "kmoni-5+", "kmoni-6-", "kmoni-6+", "kmoni-7", "eew-forecast", "eew-warning", "eew-cancellation", "tsunami-sea-level", "tsunami-advisory", "tsunami-warning", "tsunami-major", "tsunami-update", "tsunami-observation", "tsunami-downgrade", "tsunami-lifted"}

func New(dir string) (*Manager, error) {
	m := &Manager{dir: dir, settings: map[string]Setting{}}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	for _, key := range Keys {
		m.settings[key] = Setting{Volume: 80}
	}
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err == nil {
		if err = json.Unmarshal(b, &m.settings); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return m, nil
}
func (m *Manager) Play(ctx context.Context, key string, preview bool) error {
	m.mu.Lock()
	s, ok := m.settings[key]
	m.mu.Unlock()
	if !ok || s.Name == "" || (!preview && !s.Enabled) {
		return nil
	}
	m.play.Lock()
	defer m.play.Unlock()
	return playFile(ctx, filepath.Join(m.dir, key+strings.ToLower(filepath.Ext(s.Name))), s.Volume)
}
func (m *Manager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == "GET" {
		m.mu.Lock()
		defer m.mu.Unlock()
		json.NewEncoder(w).Encode(m.settings)
		return
	}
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
	var body struct {
		Key     string `json:"key"`
		Enabled bool   `json:"enabled"`
		Volume  int    `json:"volume"`
		Name    string `json:"name"`
		Data    []byte `json:"data"`
		Preview bool   `json:"preview"`
		Trigger bool   `json:"trigger"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 12<<20)).Decode(&body); err != nil {
		http.Error(w, "Invalid sound settings", 400)
		return
	}
	valid := false
	for _, key := range Keys {
		if key == body.Key {
			valid = true
		}
	}
	if !valid || body.Volume < 0 || body.Volume > 100 {
		http.Error(w, "Invalid sound slot or volume", 400)
		return
	}
	if body.Trigger && !strings.HasPrefix(body.Key, "kmoni-") && !strings.HasPrefix(body.Key, "tsunami-") && body.Key != "eew-forecast" && body.Key != "eew-warning" && body.Key != "eew-cancellation" {
		http.Error(w, "Invalid shaking sound", 400)
		return
	}
	if body.Preview || body.Trigger {
		if err := m.Play(r.Context(), body.Key, !body.Trigger); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		fmt.Fprint(w, "{}")
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.settings[body.Key]
	s.Enabled = body.Enabled
	s.Volume = body.Volume
	if len(body.Data) > 0 {
		ext := strings.ToLower(filepath.Ext(body.Name))
		if (ext != ".wav" && ext != ".mp3") || len(body.Data) > 8<<20 {
			http.Error(w, "Choose a WAV or MP3 under 8 MB", 400)
			return
		}
		file := filepath.Join(m.dir, body.Key+ext)
		if err := os.WriteFile(file, body.Data, 0600); err != nil {
			http.Error(w, "Could not save sound", 500)
			return
		}
		s.Name = filepath.Base(body.Name)
	}
	old := m.settings[body.Key]
	m.settings[body.Key] = s
	b, _ := json.Marshal(m.settings)
	path := filepath.Join(m.dir, "settings.json")
	if err := os.WriteFile(path+".tmp", b, 0600); err != nil {
		m.settings[body.Key] = old
		http.Error(w, "Could not save settings", 500)
		return
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		m.settings[body.Key] = old
		http.Error(w, "Could not save settings", 500)
		return
	}
	json.NewEncoder(w).Encode(m.settings)
}
