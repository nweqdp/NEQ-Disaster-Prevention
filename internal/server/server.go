package server

import (
	"adm1warning/internal/eew"
	"adm1warning/internal/jma"
	"adm1warning/internal/sounds"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func Run(parent context.Context, args []string, ready func(http.Handler)) error {
	flags := flag.NewFlagSet("warning-map", flag.ContinueOnError)
	readyFile := flags.String("ready-file", "", "write bound address for desktop launcher")
	addr := flags.String("addr", "127.0.0.1:8080", "HTTP listen address")
	mode := flags.String("mode", "live", "live, files, or demo")
	web := flags.String("web", "web-dist", "built frontend directory")
	areasPath := flags.String("areas", "config/areas.json", "JMA area mapping")
	xmlDir := flags.String("xml-dir", "fixtures/demo", "XML directory for files/demo mode")
	cache := flags.String("cache", "work/jma-cache.json", "live report cache")
	interval := flags.Duration("poll", time.Minute, "feed poll interval (minimum 1m)")
	feed := flags.String("feed", "https://www.data.jma.go.jp/developer/xml/feed/extra.xml", "JMA short feed")
	bootstrap := flags.String("bootstrap", "https://www.data.jma.go.jp/developer/xml/feed/extra_l.xml", "JMA long feed")
	bouyomi := flags.String("bouyomi", "127.0.0.1:50001", "Bouyomi-chan TCP address; empty disables speech")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *bouyomi != "" {
		host, _, err := net.SplitHostPort(*bouyomi)
		if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
			return fmt.Errorf("bouyomi must be a loopback IP:port, e.g. 127.0.0.1:50001")
		}
	}
	if *mode != "live" && *mode != "files" && *mode != "demo" {
		return fmt.Errorf("invalid mode %q", *mode)
	}
	if *interval < time.Minute {
		return fmt.Errorf("poll interval must be at least 1m")
	}
	if *mode == "live" && (!jma.Allowed(*feed) || !jma.Allowed(*bootstrap)) {
		return fmt.Errorf("feed URLs must use official JMA HTTPS hosts")
	}
	if _, e := os.Stat(filepath.Join(*web, "index.html")); e != nil {
		return fmt.Errorf("frontend missing: run npm run build:go: %w", e)
	}
	b, e := os.ReadFile(*areasPath)
	if e != nil {
		return e
	}
	areas := map[string]string{}
	if e = json.Unmarshal(b, &areas); e != nil {
		return e
	}
	store, e := jma.NewStore(filepath.Join(*web, "data/JPN.json"), *mode)
	if e != nil {
		return e
	}
	if len(store.Prefs) != 47 {
		return fmt.Errorf("expected 47 Japanese ADM1 features, found %d", len(store.Prefs))
	}
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	soundManager, err := sounds.New(filepath.Join(filepath.Dir(*cache), "sounds"))
	if err != nil {
		return fmt.Errorf("sound settings: %w", err)
	}
	announcer := jma.NewAnnouncer(*bouyomi)
	speech := newSpeech(filepath.Join(filepath.Dir(*cache), "speech.json"), *bouyomi)
	announcer.Send = speech.send
	announcer.BeforeSpeak = func(ctx context.Context, n jma.Announcement) error {
		if n.Kind == "eew-speech" || n.Kind == "long-period" {
			return nil
		}
		if n.Kind == "earthquake" {
			return soundManager.Play(ctx, "earthquake", false)
		}
		key := fmt.Sprint(n.Severity + 1)
		if n.Kind == "tornado" {
			key = "tornado"
		}
		if n.Kind == "typhoon" {
			key = "typhoon"
		}
		if n.Downgraded {
			key = "cancellation"
		}
		if strings.HasPrefix(n.Kind, "tsunami-") {
			key = n.Kind
		}
		return soundManager.Play(ctx, key, false)
	}
	go announcer.Run(ctx)
	started := time.Now()
	store.OnUpdate = func(r jma.Report) {
		if *mode == "live" && r.Issued.Before(started) {
			return
		}
		if r.Typhoon != nil && r.Cancelled {
			announcer.CancelKey("typhoon:" + r.Typhoon.ID)
			return
		}
		if *mode == "live" && time.Since(r.Issued) > 10*time.Minute {
			return
		}
		if r.IsAggregate() {
			if len(r.Downgraded) > 0 {
				go func() {
					if err := soundManager.Play(ctx, "cancellation", false); err != nil {
						log.Printf("Cancellation sound: %v", err)
					}
				}()
			}
			return
		}
		if r.Typhoon != nil {
			if r.Typhoon.Position != nil {
				notice := jma.MakeTyphoonAnnouncement(*r.Typhoon)
				if *mode == "demo" {
					notice.Speech = "これはデモ用の台風情報です。" + notice.Speech
				}
				announcer.Enqueue(notice)
			}
			return
		}
		covered := map[string]bool{}
		for _, iso := range r.Covered {
			covered[iso] = true
		}
		for _, p := range store.Snapshot(3 * *interval).Prefectures {
			if covered[p.ISO] {
				log.Printf("Queue warning: %s issued=%s", p.ISO, r.Issued.Format(time.RFC3339))
				announcer.Enqueue(jma.MakeAnnouncement(r, p))
			}
		}
	}
	sources := &sourceControl{parent: ctx, source: "jma", live: *mode == "live"}
	earthquakeFeed := jma.NewEarthquakeFeed()
	if *mode == "live" {
		if e = os.MkdirAll(filepath.Dir(*cache), 0755); e != nil {
			return e
		}
		if e = store.Load(*cache); e != nil && !errors.Is(e, os.ErrNotExist) {
			log.Printf("Cache not loaded: %v", e)
		}
		store.Arm()
		sources.run = func(ctx context.Context, source, key string) {
			quakeDone := make(chan struct{})
			go func() { defer close(quakeDone); runEarthquakeSource(ctx, earthquakeFeed, source, key, sources.record) }()
			defer func() { <-quakeDone }()
			p := jma.Poller{Client: jma.Client(), Areas: areas, Store: store}
			long := true
			lastLong := time.Time{}
			timer := time.NewTimer(0)
			defer timer.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
				}
				target := *feed
				if long || time.Since(lastLong) >= time.Hour {
					target = *bootstrap
				}
				err := p.Poll(ctx, target)
				if ctx.Err() != nil {
					return
				}
				pending := errors.Is(err, jma.ErrCatchUpPending)
				msg := ""
				if err != nil && !pending {
					msg = err.Error()
					log.Print(msg)
				} else if !pending && target == *bootstrap {
					long = false
					lastLong = time.Now()
				}
				if err := store.Save(*cache); err != nil {
					msg = "Cache save failed: " + err.Error()
				}
				store.SetCheck(msg)
				if pending && msg == "" {
					timer.Reset(time.Second)
				} else {
					timer.Reset(*interval)
				}
			}
		}
	} else {
		files, err := filepath.Glob(filepath.Join(*xmlDir, "*.xml"))
		if err != nil {
			return err
		}
		if len(files) == 0 {
			return fmt.Errorf("no XML files in %s", *xmlDir)
		}
		for _, path := range files {
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			r, err := jma.Parse(f, areas, *mode == "demo")
			f.Close()
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			store.Apply(r)
		}
		store.SetCheck("")
		store.Arm()
		// Re-read local inputs so atomically replaced XML files trigger updates.
		go func() {
			timer := time.NewTicker(2 * time.Second)
			defer timer.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
					paths, err := filepath.Glob(filepath.Join(*xmlDir, "*.xml"))
					msg := ""
					if err != nil {
						msg = err.Error()
					}
					for _, path := range paths {
						f, err := os.Open(path)
						if err != nil {
							msg = err.Error()
							continue
						}
						r, err := jma.Parse(f, areas, *mode == "demo")
						f.Close()
						if err != nil {
							msg = err.Error()
							continue
						}
						store.Apply(r)
					}
					store.SetCheck(msg)
				}
			}
		}()
	}
	mux := http.NewServeMux()
	registerTsunami(ctx, mux, *mode, announcer, sources.current, *web)
	registerRadar(mux)
	if *mode == "live" {
		mux.Handle("/api/eew", eew.Start(ctx, func() string {
			sources.mu.Lock()
			defer sources.mu.Unlock()
			if sources.source == "dmdata" {
				return sources.key
			}
			return ""
		}, func(report eew.Report) {
			announcer.EnqueueEEW(jma.Announcement{Kind: "eew-speech", ID: fmt.Sprintf("eew:%s:%d:%t:%t", report.ID, report.Serial, report.Final, report.Cancelled), ISO: "eew:" + report.ID, Name: "緊急地震速報", Time: report.Issued, Speech: eew.Speech(report)})
		}))
	}
	if *mode == "live" {
		if err := registerKmoni(ctx, mux, filepath.Join(filepath.Dir(*areasPath), "kmoni-stations.json")); err != nil {
			return fmt.Errorf("Kmoni: %w", err)
		}
	}
	if err := registerEarthquakes(ctx, mux, announcer, *web, *mode, earthquakeFeed); err != nil {
		return err
	}
	if *mode == "live" {
		sources.switchTo("jma", "")
	}
	mux.HandleFunc("/api/municipal-boundaries", municipalBoundaries(filepath.Join(filepath.Dir(*cache), "municipal-boundaries"), filepath.Join(*web, "data", "municipal")))
	mux.Handle("/api/sounds", soundManager)
	mux.Handle("/api/speech", speech)
	mux.HandleFunc("/api/tsunami-notify", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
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
		var body struct{ ID, Key, Speech string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil || !strings.HasPrefix(body.Key, "tsunami-") || len(body.Speech) > 16000 {
			http.Error(w, "invalid tsunami notification", 400)
			return
		}
		announcer.Enqueue(jma.Announcement{Kind: body.Key, ID: "tsunami-simulation:" + body.ID, ISO: "tsunami", Name: "津波情報", Time: time.Now(), Warnings: []string{"津波情報"}, Speech: body.Speech})
		w.WriteHeader(http.StatusAccepted)
	})
	mux.Handle("/api/source", sources)
	mux.HandleFunc("/api/typhoon-focus", func(w http.ResponseWriter, r *http.Request) {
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
			ID string `json:"id"`
		}
		if e := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); e != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		for _, ty := range store.Snapshot(3 * *interval).Typhoons {
			if ty.ID == body.ID && ty.Position != nil {
				n := jma.MakeTyphoonAnnouncement(ty)
				if *mode == "demo" {
					n.Speech = "これはデモ用の台風情報です。" + n.Speech
				}
				announcer.Present(n)
				w.WriteHeader(http.StatusAccepted)
				return
			}
		}
		http.Error(w, "typhoon unavailable", 404)
	})
	mux.HandleFunc("/api/updates", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			http.Error(w, "method not allowed", 405)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(struct {
			jma.AnnouncementState
			Engine string       `json:"engine"`
			Speech []speechItem `json:"speech"`
		}{announcer.State(), speech.engine(), speech.drain()})
	})
	mux.HandleFunc("/api/repeat-weather-warning", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host != r.Host {
				http.Error(w, "origin rejected", http.StatusForbidden)
				return
			}
		}
		var body struct {
			ISO string `json:"iso"`
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") ||
			json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body) != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}

		notice, ok := store.ReplayWarning(body.ISO)
		if !ok {
			http.Error(w, "No warning bulletin available for this prefecture.", http.StatusNotFound)
			return
		}
		audioError := ""
		if err := announcer.BeforeSpeak(r.Context(), notice); err != nil {
			audioError = "Could not play the weather warning sound."
		}
		if *bouyomi != "" {
			if err := speech.send(r.Context(), *bouyomi, notice.Speech); err != nil && audioError == "" {
				audioError = "Bouyomi-chan is unavailable."
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			Notice     jma.Announcement `json:"notice"`
			AudioError string           `json:"audioError"`
		}{notice, audioError})
	})
	mux.HandleFunc("/api/preview-update", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method not allowed", 405)
			return
		}
		if *mode != "demo" {
			http.Error(w, "demo only", 403)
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
			ISO string `json:"iso"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		for _, p := range store.Snapshot(3 * *interval).Prefectures {
			if p.ISO == body.ISO {
				headline := "これは動作確認用のサンプルです。現在の気象情報ではありません。"
				if len(p.Explanations) > 0 {
					headline += "\n" + strings.Join(p.Explanations, "\n")
				}
				report := jma.Report{Key: "preview", Time: time.Now().UTC(), Issued: time.Now().UTC(), Headline: headline, Alerts: p.Alerts}
				announcer.Enqueue(jma.MakeAnnouncement(report, p))
				w.WriteHeader(http.StatusAccepted)
				return
			}
		}
		http.Error(w, "unknown prefecture", 400)
	})
	mux.HandleFunc("/api/warnings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			http.Error(w, "method not allowed", 405)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(store.Snapshot(3 * *interval))
	})
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		kmoni := "disabled"
		if *mode == "live" {
			kmoni = "enabled"
		}
		json.NewEncoder(w).Encode(map[string]string{"status": "ok", "mode": *mode, "kmoni": kmoni})
	})
	static := http.FileServer(http.Dir(*web))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" {
			http.Error(w, "method not allowed", 405)
			return
		}
		if strings.Contains(r.URL.Path, "..") {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/") && r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// Desktop releases are installed over earlier builds. Never let WebView2
		// reuse an old app shell or JavaScript bundle with a newer payload.
		if r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, ".html") || strings.HasSuffix(r.URL.Path, ".js") || strings.HasSuffix(r.URL.Path, ".css") {
			w.Header().Set("Cache-Control", "no-store")
		}
		static.ServeHTTP(w, r)
	})
	if ready != nil {
		ready(mux)
		<-ctx.Done()
		return nil
	}
	server := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(c)
	}()
	log.Printf("ADM1 warning map: http://%s (%s)", *addr, *mode)
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	if *readyFile != "" {
		if err := os.WriteFile(*readyFile, []byte(listener.Addr().String()), 0600); err != nil {
			return err
		}
		defer os.Remove(*readyFile)
	}
	e = server.Serve(listener)
	if errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return e
}
