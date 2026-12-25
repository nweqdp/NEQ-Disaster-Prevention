package eew

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

type Service struct {
	mu       sync.Mutex
	reports  map[string]Report
	dm       bool
	wolf     bool
	dmError  string
	checked  time.Time
	OnReport func(Report)
}
type Snapshot struct {
	Reports   []Report  `json:"reports"`
	Connected bool      `json:"connected"`
	Source    string    `json:"source"`
	Message   string    `json:"message"`
	Checked   time.Time `json:"checked"`
}

func (s *Service) Apply(r Report) {
	s.mu.Lock()
	if s.reports == nil {
		s.reports = map[string]Report{}
	}
	old, ok := s.reports[r.ID]
	if ok && (r.Serial < old.Serial || r.Issued.Before(old.Issued) || (r.Serial == old.Serial && (!r.Cancelled || old.Cancelled) && (!r.Final || old.Final) && (old.Source == "DMDATA" || r.Source == old.Source))) {
		s.mu.Unlock()
		return
	}
	s.reports[r.ID] = r
	for id, v := range s.reports {
		if time.Since(v.Issued) > 24*time.Hour {
			delete(s.reports, id)
		}
	}
	onReport := s.OnReport
	s.mu.Unlock()
	if onReport != nil {
		onReport(r)
	}
}
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "method not allowed", 405)
		return
	}
	s.mu.Lock()
	snap := Snapshot{Reports: []Report{}, Connected: s.dm || s.wolf, Source: "Wolfx", Message: s.dmError, Checked: s.checked}
	if s.dm {
		snap.Source = "DMDATA"
	}
	for _, v := range s.reports {
		snap.Reports = append(snap.Reports, v)
	}
	s.mu.Unlock()
	sort.Slice(snap.Reports, func(i, j int) bool { return snap.Reports[i].Issued.After(snap.Reports[j].Issued) })
	if len(snap.Reports) > 10 {
		snap.Reports = snap.Reports[:10]
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(snap)
}
func Start(ctx context.Context, key func() string, onReport ...func(Report)) *Service {
	s := &Service{reports: map[string]Report{}}
	if len(onReport) > 0 {
		s.OnReport = onReport[0]
	}
	go func() {
		for ctx.Err() == nil {
			s.wolfStream(ctx)
			if !pause(ctx, 10*time.Second) {
				return
			}
		}
	}()
	go func() {
		var current string
		var cancel context.CancelFunc
		var done chan struct{}
		defer func() {
			if cancel != nil {
				cancel()
			}
		}()
		for ctx.Err() == nil {
			next := key()
			if next != current {
				if cancel != nil {
					cancel()
					<-done
					cancel = nil
				}
				current = next
				s.mu.Lock()
				s.dm = false
				s.dmError = ""
				s.mu.Unlock()
				if next != "" {
					child, c := context.WithCancel(ctx)
					cancel = c
					done = make(chan struct{})
					finished := done
					go func(secret string) {
						defer close(finished)
						for child.Err() == nil {
							err := s.dmStream(child, secret)
							s.mu.Lock()
							s.dm = false
							if err != nil && child.Err() == nil {
								s.dmError = err.Error() + " · Wolfx backup"
							}
							s.mu.Unlock()
							if !pause(child, 15*time.Second) {
								return
							}
						}
					}(next)
				}
			}
			if !pause(ctx, time.Second) {
				return
			}
		}
	}()
	return s
}
func pause(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
func closeOnCancel(ctx context.Context, c *websocket.Conn) func() {
	stop := context.AfterFunc(ctx, func() { c.Close() })
	return func() {
		stop()
		c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
		c.Close()
	}
}
func (s *Service) wolfStream(ctx context.Context) {
	c, _, err := (&websocket.Dialer{HandshakeTimeout: 8 * time.Second}).DialContext(ctx, "wss://ws-api.wolfx.jp/jma_eew", nil)
	if err != nil {
		return
	}
	defer closeOnCancel(ctx, c)()
	c.SetReadLimit(2 << 20)
	s.mu.Lock()
	s.wolf = true
	s.checked = time.Now()
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.wolf = false; s.mu.Unlock() }()
	for {
		c.SetReadDeadline(time.Now().Add(90 * time.Second))
		_, b, e := c.ReadMessage()
		if e != nil {
			return
		}
		s.mu.Lock()
		s.checked = time.Now()
		primary := s.dm
		s.mu.Unlock()
		if primary {
			continue
		}
		r, e := ParseWolf(b)
		if e == nil {
			s.Apply(r)
		}
	}
}
func (s *Service) dmStream(ctx context.Context, key string) error {
	body := `{"classifications":["eew.forecast"],"types":["VXSE45"],"test":"no","appName":"JMA Map EEW","formatMode":"json"}`
	req, _ := http.NewRequestWithContext(ctx, "POST", "https://api.dmdata.jp/v2/socket", strings.NewReader(body))
	req.SetBasicAuth(key, "")
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("DMDATA EEW connection failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("DMDATA EEW HTTP %d (check EEW subscription and socket permissions)", res.StatusCode)
	}
	var ticket struct {
		Status    string
		Websocket struct {
			URL      string
			Protocol []string
		}
	}
	if json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&ticket) != nil || ticket.Status != "ok" {
		return fmt.Errorf("DMDATA EEW ticket rejected")
	}
	u, e := url.Parse(ticket.Websocket.URL)
	if e != nil || u.Scheme != "wss" || u.User != nil || !strings.HasSuffix(u.Hostname(), ".api.dmdata.jp") {
		return fmt.Errorf("invalid EEW endpoint")
	}
	c, _, err := (&websocket.Dialer{HandshakeTimeout: 8 * time.Second, Subprotocols: []string{"dmdata.v2"}}).DialContext(ctx, u.String(), nil)
	if err != nil {
		return fmt.Errorf("DMDATA EEW socket failed")
	}
	defer closeOnCancel(ctx, c)()
	c.SetReadLimit(4 << 20)
	s.mu.Lock()
	s.dm = true
	s.dmError = ""
	s.checked = time.Now()
	s.mu.Unlock()
	for {
		c.SetReadDeadline(time.Now().Add(120 * time.Second))
		_, b, e := c.ReadMessage()
		if e != nil {
			return fmt.Errorf("DMDATA EEW disconnected")
		}
		var envelope struct {
			Type                                string
			PingID                              json.RawMessage
			Format, Compression, Encoding, Body string
			Head                                struct{ Test bool }
		}
		if json.Unmarshal(b, &envelope) != nil {
			continue
		}
		s.mu.Lock()
		s.checked = time.Now()
		s.mu.Unlock()
		if envelope.Type == "ping" {
			c.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if c.WriteJSON(map[string]any{"type": "pong", "pingId": envelope.PingID}) != nil {
				return fmt.Errorf("DMDATA EEW heartbeat failed")
			}
			continue
		}
		if envelope.Type == "error" {
			return fmt.Errorf("DMDATA EEW service error")
		}
		if envelope.Type != "data" || envelope.Head.Test || envelope.Format != "json" {
			continue
		}
		payload := []byte(envelope.Body)
		if envelope.Encoding == "base64" {
			payload, e = base64.StdEncoding.DecodeString(envelope.Body)
			if e != nil {
				continue
			}
		}
		if envelope.Compression == "gzip" {
			z, e := gzip.NewReader(bytes.NewReader(payload))
			if e != nil {
				continue
			}
			payload, e = io.ReadAll(io.LimitReader(z, (4<<20)+1))
			z.Close()
			if e != nil || len(payload) > 4<<20 {
				continue
			}
		} else if envelope.Compression != "" {
			continue
		}
		r, e := ParseDM(payload)
		if e == nil {
			s.Apply(r)
		}
	}
}
