package server

import (
	"adm1warning/internal/jma"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type tsunamiArea struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Arrival string `json:"arrival"`
	Height  string `json:"height"`
}
type tsunamiObservation struct {
	Code   string   `json:"code"`
	Name   string   `json:"name"`
	Time   string   `json:"time"`
	Height string   `json:"height"`
	Lat    *float64 `json:"lat,omitempty"`
	Lon    *float64 `json:"lon,omitempty"`
}

var tsunamiCoordinate = regexp.MustCompile(`^([+-][0-9]+(?:\.[0-9]+)?)([+-][0-9]+(?:\.[0-9]+)?)(?:[+-][0-9]+(?:\.[0-9]+)?)?/$`)

func tsunamiPosition(station jma.Node) (*float64, *float64) {
	for _, n := range station.Find("Coordinate") {
		m := tsunamiCoordinate.FindStringSubmatch(strings.TrimSpace(n.Text))
		if m == nil {
			continue
		}
		lat, e1 := strconv.ParseFloat(m[1], 64)
		lon, e2 := strconv.ParseFloat(m[2], 64)
		if e1 == nil && e2 == nil && lat >= 20 && lat <= 50 && lon >= 120 && lon <= 155 {
			return &lat, &lon
		}
	}
	return nil, nil
}

type tsunamiState struct {
	Issued          string               `json:"issued"`
	ValidUntil      string               `json:"validUntil,omitempty"`
	SeaLevelExpired bool                 `json:"seaLevelExpired"`
	Title           string               `json:"title"`
	Areas           []tsunamiArea        `json:"areas"`
	Checked         string               `json:"checked"`
	Error           string               `json:"error"`
	Revision        string               `json:"revision"`
	Active          bool                 `json:"active"`
	Observations    []tsunamiObservation `json:"observations"`
	Source          string               `json:"source"`
	sequence        int
}

func tsunamiText(n jma.Node, name string) string {
	for _, v := range n.Find(name) {
		if s := strings.TrimSpace(v.Text); s != "" {
			return s
		}
	}
	return ""
}
func tsunamiRank(s string) int {
	if strings.Contains(s, "大津波警報") {
		return 4
	}
	if strings.Contains(s, "津波警報") {
		return 3
	}
	if strings.Contains(s, "注意報") {
		return 2
	}
	return 1
}
func parseTsunami(r io.Reader) (tsunamiState, error) {
	var root jma.Node
	if err := xml.NewDecoder(io.LimitReader(r, 8<<20)).Decode(&root); err != nil {
		return tsunamiState{}, err
	}
	if root.XMLName.Local != "Report" {
		return tsunamiState{}, fmt.Errorf("expected JMA Report")
	}
	control, head, body := root.Child("Control"), root.Child("Head"), root.Child("Body")
	if control.Value("Status") != "通常" {
		return tsunamiState{}, fmt.Errorf("non-operational tsunami report")
	}
	title := control.Value("Title")
	if !strings.Contains(title, "津波") {
		return tsunamiState{}, fmt.Errorf("unsupported report: %s", title)
	}
	isForecast := strings.Contains(title, "津波警報・注意報・予報")
	reportTime := head.Value("ReportDateTime")
	serial := head.Value("Serial")
	sequence, _ := strconv.Atoi(serial)
	state := tsunamiState{Issued: reportTime, ValidUntil: head.Value("ValidDateTime"), Title: head.Value("Title"), Revision: title + ":" + reportTime + ":" + serial, Active: head.Value("InfoType") != "取消", Areas: []tsunamiArea{}, Observations: []tsunamiObservation{}, Source: "JMA", sequence: sequence}
	seen := map[string]bool{}
	for _, item := range body.Find("Item") {
		area := item.Child("Area")
		name, code := area.Value("Name"), area.Value("Code")
		if name == "" {
			continue
		}
		kind := ""
		lifted := false
		for _, k := range item.Find("Kind") {
			if name := k.Value("Name"); strings.Contains(name, "津波") {
				kind = name
				status := k.Value("Status")
				lifted = strings.Contains(status, "解除") || strings.Contains(status, "なし")
				break
			}
		}
		if lifted || strings.Contains(kind, "解除") || strings.Contains(kind, "なし") {
			continue
		}
		for _, candidate := range []string{"大津波警報", "津波警報", "津波注意報", "津波予報"} {
			if strings.Contains(kind, candidate) {
				kind = candidate
				break
			}
		}
		if kind == "津波予報" {
			kind = "海面変動"
		}
		if !strings.Contains(kind, "津波") && kind != "海面変動" {
			continue
		}
		arrival := tsunamiText(item.Child("FirstHeight"), "ArrivalTime")
		if arrival == "" {
			arrival = tsunamiText(item.Child("FirstHeight"), "Condition")
		}
		height := tsunamiText(item.Child("MaxHeight"), "TsunamiHeight")
		if height == "" {
			height = tsunamiText(item.Child("MaxHeight"), "Condition")
		}
		key := code + "|" + kind
		if !seen[key] {
			seen[key] = true
			state.Areas = append(state.Areas, tsunamiArea{code, name, kind, arrival, height})
		}
	}
	sort.SliceStable(state.Areas, func(i, j int) bool { return tsunamiRank(state.Areas[i].Kind) > tsunamiRank(state.Areas[j].Kind) })
	obsSeen := map[string]bool{}
	for _, station := range body.Find("Station") {
		name, code := station.Value("Name"), station.Value("Code")
		if name == "" {
			continue
		}
		observed := tsunamiText(station.Child("MaxHeight"), "DateTime")
		if observed == "" {
			observed = tsunamiText(station.Child("FirstHeight"), "ArrivalTime")
		}
		height := tsunamiText(station.Child("MaxHeight"), "TsunamiHeight")
		if height == "" {
			height = tsunamiText(station.Child("MaxHeight"), "Condition")
		}
		key := code + "|" + observed + "|" + height
		if !obsSeen[key] && (observed != "" || height != "") {
			obsSeen[key] = true
			lat, lon := tsunamiPosition(station)
			state.Observations = append(state.Observations, tsunamiObservation{Code: code, Name: name, Time: observed, Height: height, Lat: lat, Lon: lon})
		}
	}
	// VTSE41 is a complete current-state snapshot. A normal revision with no
	// remaining forecast areas means the final sea-level change/advisory/warning
	// was lifted even when InfoType is not the literal cancellation value.
	if isForecast && len(state.Areas) == 0 {
		state.Active = false
	}
	return state, nil
}

func tsunamiSpeech(state tsunamiState) string {
	parts := []string{}
	for _, kind := range []string{"大津波警報", "津波警報", "津波注意報", "海面変動"} {
		areas := []tsunamiArea{}
		for _, a := range state.Areas {
			if a.Kind == kind {
				areas = append(areas, a)
			}
		}
		if len(areas) == 0 {
			continue
		}
		names := make([]string, 0, len(areas))
		for _, a := range areas {
			names = append(names, a.Name)
		}
		spokenKind := kind
		if kind == "大津波警報" {
			spokenKind = "おおつなみ警報"
		}
		parts = append(parts, spokenKind+"が発表されました。対象地域は、"+strings.Join(names, "、")+"です。")
		for _, a := range areas {
			parts = append(parts, a.Name+"、到達予想時刻は"+tsunamiClock(a.Arrival)+"で、津波の高さは"+tsunamiHeight(a.Height)+"です。")
		}
	}
	return strings.Join(parts, "\n")
}

func tsunamiObservationSpeech(previous, next tsunamiState) string {
	seen := map[string]bool{}
	for _, o := range previous.Observations {
		seen[o.Code+"|"+o.Time+"|"+o.Height] = true
	}
	parts := []string{}
	for _, o := range next.Observations {
		key := o.Code + "|" + o.Time + "|" + o.Height
		if seen[key] {
			continue
		}
		parts = append(parts, "津波観測情報。"+tsunamiClock(o.Time)+"頃、津波が観測されました。"+o.Name+"、"+tsunamiHeight(o.Height)+"。")
	}
	return strings.Join(parts, "\n")
}

func tsunamiClock(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "未定"
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.In(time.FixedZone("JST", 9*60*60)).Format("15時04分")
	}
	return raw
}

func tsunamiHeight(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "不明"
	}
	raw = strings.ReplaceAll(raw, "m", "メートル")
	raw = strings.ReplaceAll(raw, "ｍ", "メートル")
	return raw
}
func tsunamiSound(previous, next tsunamiState) string {
	if previous.Active && !next.Active {
		return "tsunami-lifted"
	}
	if len(next.Observations) > len(previous.Observations) {
		return "tsunami-observation"
	}
	max := func(s tsunamiState) int {
		r := 0
		for _, a := range s.Areas {
			if tsunamiRank(a.Kind) > r {
				r = tsunamiRank(a.Kind)
			}
		}
		return r
	}
	a, b := max(previous), max(next)
	if a > 0 && b < a {
		return "tsunami-downgrade"
	}
	if a > 0 {
		return "tsunami-update"
	}
	switch b {
	case 4:
		return "tsunami-major"
	case 3:
		return "tsunami-warning"
	case 2:
		return "tsunami-advisory"
	default:
		return "tsunami-sea-level"
	}
}
func mergeTsunami(current, parsed tsunamiState) tsunamiState {
	// Observation bulletins do not necessarily repeat the active forecast
	// areas. Keep the warning/advisory state until an explicit forecast
	// revision or cancellation replaces it.
	if parsed.Active && len(parsed.Areas) == 0 && len(parsed.Observations) > 0 {
		parsed.Areas = append([]tsunamiArea{}, current.Areas...)
		parsed.Active = current.Active
		parsed.ValidUntil = current.ValidUntil
		parsed.SeaLevelExpired = current.SeaLevelExpired
	}
	if parsed.Active && len(parsed.Observations) == 0 && len(current.Observations) > 0 {
		parsed.Observations = append([]tsunamiObservation{}, current.Observations...)
	}
	return parsed
}

// A VTSE41 sea-level-change-only forecast has no separate cancellation
// bulletin. DMDATA/JMA specifies its expiry in Head/ValidDateTime; honor that
// source timestamp exactly and remove only the sea-level-change areas.
func expireTsunamiSeaLevel(state tsunamiState, now time.Time) tsunamiState {
	if !state.Active || state.ValidUntil == "" || len(state.Areas) == 0 {
		return state
	}
	hasSeaLevel := false
	for _, area := range state.Areas {
		if area.Kind == "海面変動" {
			hasSeaLevel = true
			break
		}
	}
	if !hasSeaLevel {
		return state
	}
	validUntil, err := time.Parse(time.RFC3339, state.ValidUntil)
	if err != nil || now.Before(validUntil) {
		return state
	}
	areas := state.Areas[:0]
	for _, area := range state.Areas {
		if area.Kind != "海面変動" {
			areas = append(areas, area)
		}
	}
	state.Areas = areas
	state.SeaLevelExpired = true
	if len(state.Areas) == 0 {
		state.Active = false
	}
	return state
}

func tsunamiReportIsFresh(raw string) bool {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return false
	}
	age := time.Since(t)
	return age >= -time.Minute && age <= 15*time.Minute
}

func registerTsunami(ctx context.Context, mux *http.ServeMux, mode string, announcer *jma.Announcer, provider func() (string, string), web ...string) {
	var mu sync.RWMutex
	state := tsunamiState{Areas: []tsunamiArea{}, Observations: []tsunamiObservation{}, Source: "P2PQuake"}
	codes := loadTsunamiAreaCodes(web)
	if mode == "live" {
		go func() {
			client := jma.Client()
			p2pSeen := map[string]bool{}
			dmdataSeen := map[string]bool{}
			dmdataCursor := ""
			lastProvider := ""
			timer := time.NewTimer(0)
			defer timer.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
				}
				selected, key := provider()
				if selected != "dmdata" {
					selected = "jma"
				}
				mu.Lock()
				if selected != lastProvider {
					label := "P2PQuake"
					if selected == "dmdata" {
						label = "DMDATA"
					}
					state = tsunamiState{Areas: []tsunamiArea{}, Observations: []tsunamiObservation{}, Source: label, Checked: time.Now().Format(time.RFC3339)}
					lastProvider = selected
				}
				current := state
				mu.Unlock()
				pollCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
				var reports []tsunamiState
				var err error
				if selected == "dmdata" {
					reports, err = pollDMDATATsunami(pollCtx, client, key, dmdataSeen, &dmdataCursor)
				} else {
					var next tsunamiState
					next, err = pollP2PTsunami(pollCtx, client, p2pSeen, codes, current)
					if err == nil && next.Revision != current.Revision {
						reports = []tsunamiState{next}
					}
				}
				cancel()
				mu.Lock()
				if err != nil {
					state.Error = err.Error()
				} else {
					for _, received := range reports {
						next := expireTsunamiSeaLevel(mergeTsunami(state, received), time.Now())
						changed := next.Issued != "" && next.Revision != state.Revision
						previous := state
						state = next
						if !changed {
							continue
						}
						if !tsunamiReportIsFresh(next.Issued) {
							continue
						}
						kind := tsunamiSound(previous, next)
						speech := tsunamiSpeech(next)
						if kind == "tsunami-observation" {
							speech = tsunamiObservationSpeech(previous, next)
						}
						if speech == "" && !next.Active {
							speech = "津波警報・注意報は解除されました。"
						}
						announcer.Enqueue(jma.Announcement{Kind: kind, ID: "tsunami:" + next.Revision, ISO: "tsunami", Name: "津波情報", Time: time.Now(), Warnings: []string{next.Title}, Speech: speech})
					}
					state.Error = ""
				}
				state = expireTsunamiSeaLevel(state, time.Now())
				state.Checked = time.Now().Format(time.RFC3339)
				mu.Unlock()
				timer.Reset(5 * time.Second)
			}
		}()
	}
	mux.HandleFunc("/api/tsunami", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			http.Error(w, "method not allowed", 405)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		mu.RLock()
		defer mu.RUnlock()
		_ = json.NewEncoder(w).Encode(state)
	})
}

func loadTsunamiAreaCodes(web []string) map[string]string {
	result := map[string]string{}
	if len(web) == 0 {
		return result
	}
	b, err := os.ReadFile(filepath.Join(web[0], "data", "tsunami-areas.json"))
	if err != nil {
		return result
	}
	var geo struct {
		Features []struct {
			Properties struct{ Code, Name string } `json:"properties"`
		} `json:"features"`
	}
	if json.Unmarshal(b, &geo) != nil {
		return result
	}
	for _, f := range geo.Features {
		result[f.Properties.Name] = f.Properties.Code
	}
	return result
}

func pollP2PTsunami(ctx context.Context, client *http.Client, seen map[string]bool, codes map[string]string, current tsunamiState) (tsunamiState, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.p2pquake.net/v2/history?codes=552&limit=100", nil)
	if err != nil {
		return current, err
	}
	req.Header.Set("User-Agent", "NEQ-Disaster-Prevention/0.31")
	client = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || r.URL.Scheme != "https" || r.URL.Host != "api.p2pquake.net" {
			return fmt.Errorf("unsafe P2PQuake redirect")
		}
		return nil
	}}
	res, err := client.Do(req)
	if err != nil {
		return current, fmt.Errorf("P2PQuake tsunami connection failed: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return current, fmt.Errorf("P2PQuake tsunami HTTP %d", res.StatusCode)
	}
	var rows []struct {
		ID        string                              `json:"id"`
		Code      int                                 `json:"code"`
		Cancelled bool                                `json:"cancelled"`
		Issue     struct{ Source, Time, Type string } `json:"issue"`
		Areas     []struct {
			Grade       string                                  `json:"grade"`
			Immediate   bool                                    `json:"immediate"`
			Name        string                                  `json:"name"`
			FirstHeight struct{ ArrivalTime, Condition string } `json:"firstHeight"`
			MaxHeight   struct {
				Description string   `json:"description"`
				Value       *float64 `json:"value"`
			} `json:"maxHeight"`
		} `json:"areas"`
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&rows); err != nil {
		return current, err
	}
	chosen := -1
	for i, row := range rows {
		if row.Code != 552 {
			continue
		}
		if chosen < 0 && !seen[row.ID] {
			chosen = i
		}
		seen[row.ID] = true
	}
	if chosen >= 0 {
		row := rows[chosen]
		issued, e := time.ParseInLocation("2006/01/02 15:04:05", row.Issue.Time, time.FixedZone("JST", 9*60*60))
		if e != nil {
			return current, e
		}
		next := tsunamiState{Issued: issued.Format(time.RFC3339), Title: "津波警報・注意報・予報", Revision: "p2p:" + row.ID, Active: !row.Cancelled, Areas: []tsunamiArea{}, Observations: []tsunamiObservation{}, Source: "P2PQuake"}
		for _, a := range row.Areas {
			kind := map[string]string{"MajorWarning": "大津波警報", "Warning": "津波警報", "Watch": "津波注意報", "Unknown": "海面変動"}[a.Grade]
			if kind == "" {
				continue
			}
			arrival := a.FirstHeight.ArrivalTime
			if arrival == "" {
				arrival = a.FirstHeight.Condition
			}
			height := a.MaxHeight.Description
			if height == "" && a.MaxHeight.Value != nil {
				height = strconv.FormatFloat(*a.MaxHeight.Value, 'f', -1, 64) + "m"
			}
			next.Areas = append(next.Areas, tsunamiArea{Code: codes[a.Name], Name: a.Name, Kind: kind, Arrival: arrival, Height: height})
		}
		return next, nil
	}
	return current, nil
}

func pollDMDATATsunami(ctx context.Context, client *http.Client, key string, seen map[string]bool, cursor *string) ([]tsunamiState, error) {
	if strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("DMDATA API key is not configured")
	}
	get := func(raw string) ([]byte, error) {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.User != nil || (u.Host != "api.dmdata.jp" && u.Host != "data.api.dmdata.jp") {
			return nil, fmt.Errorf("invalid DMDATA endpoint")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
		if err != nil {
			return nil, err
		}
		req.SetBasicAuth(key, "")
		res, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("DMDATA tsunami connection failed")
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("DMDATA tsunami HTTP %d", res.StatusCode)
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, (8<<20)+1))
		if len(body) > 8<<20 {
			return nil, fmt.Errorf("DMDATA tsunami response too large")
		}
		return body, err
	}
	q := url.Values{"type": {"VTSE41,VTSE51,VTSE52"}, "xmlReport": {"true"}, "formatMode": {"raw"}, "test": {"no"}, "limit": {"100"}}
	if *cursor != "" {
		q.Set("cursorToken", *cursor)
	} else {
		q.Set("datetime", time.Now().UTC().Add(-7*24*time.Hour).Format("2006-01-02T15:04:05")+"~")
	}
	body, err := get("https://api.dmdata.jp/v2/telegram?" + q.Encode())
	if err != nil {
		return nil, err
	}
	var list struct {
		Status string `json:"status"`
		Pool   string `json:"nextPooling"`
		Items  []struct {
			ID     string `json:"id"`
			URL    string `json:"url"`
			Format string `json:"format"`
			Head   struct {
				Type string `json:"type"`
			} `json:"head"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	if list.Status != "ok" {
		return nil, fmt.Errorf("DMDATA rejected tsunami request; check earthquake/tsunami subscription and API permissions")
	}
	reports := []tsunamiState{}
	for _, item := range list.Items {
		if item.Format != "xml" || seen[item.ID] || (item.Head.Type != "VTSE41" && item.Head.Type != "VTSE51" && item.Head.Type != "VTSE52") {
			continue
		}
		raw, err := get(item.URL)
		if err != nil {
			return nil, err
		}
		parsed, err := parseTsunami(strings.NewReader(string(raw)))
		if err != nil {
			return nil, fmt.Errorf("DMDATA tsunami report %s: %w", item.ID, err)
		}
		parsed.Source = "DMDATA"
		seen[item.ID] = true
		reports = append(reports, parsed)
	}
	if list.Pool != "" {
		*cursor = list.Pool
	}
	sort.SliceStable(reports, func(i, j int) bool {
		if reports[i].Issued == reports[j].Issued {
			return reports[i].sequence < reports[j].sequence
		}
		return reports[i].Issued < reports[j].Issued
	})
	return reports, nil
}

func pollTsunami(ctx context.Context, client *http.Client, seen map[string]bool, current tsunamiState) (tsunamiState, error) {
	get := func(raw string) ([]byte, error) {
		if !jma.Allowed(raw) {
			return nil, fmt.Errorf("unsupported JMA URL")
		}
		req, e := http.NewRequestWithContext(ctx, "GET", raw, nil)
		if e != nil {
			return nil, e
		}
		req.Header.Set("User-Agent", "NEQ-Disaster-Prevention/0.12")
		res, e := client.Do(req)
		if e != nil {
			return nil, e
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return nil, fmt.Errorf("JMA HTTP %d", res.StatusCode)
		}
		return io.ReadAll(io.LimitReader(res.Body, 8<<20))
	}
	b, err := get("https://www.data.jma.go.jp/developer/xml/feed/eqvol.xml")
	if err != nil {
		return current, err
	}
	var feed struct {
		Entries []struct {
			ID      string `xml:"id"`
			Title   string `xml:"title"`
			Updated string `xml:"updated"`
			Links   []struct {
				Href string `xml:"href,attr"`
			} `xml:"link"`
		} `xml:"entry"`
	}
	if err = xml.Unmarshal(b, &feed); err != nil {
		return current, err
	}
	// Apply every unseen bulletin in chronological order.  The feed is normally
	// newest-first; returning after the first unseen entry caused a fresh app to
	// apply the cancellation and then overwrite it with an older forecast on the
	// following poll.
	sort.Slice(feed.Entries, func(i, j int) bool { return feed.Entries[i].Updated < feed.Entries[j].Updated })
	next := current
	found := false
	for _, entry := range feed.Entries {
		if !strings.Contains(entry.Title, "津波") {
			continue
		}
		raw := entry.ID
		for _, l := range entry.Links {
			if strings.HasSuffix(l.Href, ".xml") {
				raw = l.Href
				break
			}
		}
		if seen[raw] {
			continue
		}
		report, e := get(raw)
		if e != nil {
			return current, e
		}
		parsed, e := parseTsunami(strings.NewReader(string(report)))
		seen[raw] = true
		if e != nil {
			continue
		}
		// Observation bulletins do not necessarily repeat the active forecast
		// areas. Keep the warning/advisory state until JMA explicitly cancels it.
		if parsed.Active && len(parsed.Areas) == 0 && len(parsed.Observations) > 0 {
			parsed.Areas = append([]tsunamiArea{}, next.Areas...)
			parsed.Active = next.Active
		}
		if parsed.Active && len(parsed.Observations) == 0 && len(next.Observations) > 0 {
			parsed.Observations = append([]tsunamiObservation{}, next.Observations...)
		}
		parsed.Error = ""
		next = parsed
		found = true
	}
	if found {
		return next, nil
	}
	current.Error = ""
	return current, nil
}
