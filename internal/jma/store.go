package jma

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type Prefecture struct {
	ISO          string     `json:"iso"`
	Name         string     `json:"name"`
	ShapeID      string     `json:"shapeID"`
	Severity     int        `json:"severity"`
	Known        bool       `json:"known"`
	Updated      time.Time  `json:"updated"`
	Alerts       []Alert    `json:"alerts"`
	Bounds       [4]float64 `json:"bounds"`
	Explanations []string   `json:"explanations"`
}
type Snapshot struct {
	Mode        string       `json:"mode"`
	Checked     time.Time    `json:"checked"`
	Error       string       `json:"error"`
	Stale       bool         `json:"stale"`
	Prefectures []Prefecture `json:"prefectures"`
	Typhoons    []Typhoon    `json:"typhoons"`
	Unknown     []string     `json:"unknown"`
}
type Store struct {
	mu       sync.RWMutex
	Reports  map[string]Report
	Prefs    []Prefecture
	Checked  time.Time
	Error    string
	Mode     string
	OnUpdate func(Report)
	armed    bool
}

func NewStore(geoPath, mode string) (*Store, error) {
	b, e := os.ReadFile(geoPath)
	if e != nil {
		return nil, e
	}
	var geo struct {
		Features []struct {
			Geometry struct {
				Coordinates json.RawMessage `json:"coordinates"`
			} `json:"geometry"`
			Properties struct {
				ISO  string `json:"shapeISO"`
				Name string `json:"shapeName"`
				ID   string `json:"shapeID"`
			}
		}
	}
	if e = json.Unmarshal(b, &geo); e != nil {
		return nil, e
	}
	s := &Store{Reports: map[string]Report{}, Mode: mode}
	for _, f := range geo.Features {
		p := f.Properties
		bounds := [4]float64{180, 90, -180, -90}
		var coords any
		if e := json.Unmarshal(f.Geometry.Coordinates, &coords); e != nil {
			return nil, e
		}
		var visit func(any)
		visit = func(v any) {
			xs, ok := v.([]any)
			if !ok {
				return
			}
			if len(xs) >= 2 {
				if x, ok := xs[0].(float64); ok {
					y, ok := xs[1].(float64)
					if !ok {
						return
					}
					if x < bounds[0] {
						bounds[0] = x
					}
					if y < bounds[1] {
						bounds[1] = y
					}
					if x > bounds[2] {
						bounds[2] = x
					}
					if y > bounds[3] {
						bounds[3] = y
					}
					return
				}
			}
			for _, x := range xs {
				visit(x)
			}
		}
		visit(coords)
		s.Prefs = append(s.Prefs, Prefecture{ISO: p.ISO, Name: p.Name, ShapeID: p.ID, Alerts: []Alert{}, Bounds: bounds, Explanations: []string{}})
	}
	sort.Slice(s.Prefs, func(i, j int) bool { return s.Prefs[i].ISO < s.Prefs[j].ISO })
	return s, nil
}
func (s *Store) Apply(p Report) {
	s.mu.Lock()
	old, ok := s.Reports[p.Key]
	// Rehydrate typhoon geometry from the feed after upgrading an older cache,
	// without treating the same report as a new announcement.
	if ok && p.Time.Equal(old.Time) && p.Issued.Equal(old.Issued) && p.Typhoon != nil && old.Typhoon != nil && old.Typhoon.Position == nil && p.Typhoon.Position != nil {
		s.Reports[p.Key] = p
		s.mu.Unlock()
		return
	}
	if ok && (p.Time.Before(old.Time) || (p.Time.Equal(old.Time) && !p.Issued.After(old.Issued))) {
		s.mu.Unlock()
		return
	}
	if p.Typhoon != nil && old.Typhoon != nil && old.Typhoon.Position != nil {
		history := append([]TyphoonPoint{}, p.Typhoon.History...)
		history = append(history, old.Typhoon.History...)
		if old.Typhoon.Time != p.Typhoon.Time {
			history = append(history, TyphoonPoint{Time: old.Typhoon.Time, Position: old.Typhoon.Position})
		}
		sort.Slice(history, func(i, j int) bool { return history[i].Time < history[j].Time })
		unique := []TyphoonPoint{}
		for _, point := range history {
			if len(unique) == 0 || unique[len(unique)-1].Time != point.Time {
				unique = append(unique, point)
			}
		}
		if len(unique) > 72 {
			unique = unique[len(unique)-72:]
		}
		p.Typhoon.History = unique
	}
	before := s.snapshotLocked(time.Hour)
	s.Reports[p.Key] = p
	after := s.snapshotLocked(time.Hour)
	for i, pref := range after.Prefectures {
		if pref.Severity < before.Prefectures[i].Severity {
			p.Downgraded = append(p.Downgraded, pref.ISO)
		}
	}
	armed, callback := s.armed, s.OnUpdate
	s.mu.Unlock()
	if armed && callback != nil && (!p.IsAggregate() || len(p.Downgraded) > 0) {
		if p.Cancelled && len(p.Covered) == 0 {
			p.Covered = old.Covered
		}
		callback(p)
	}
}
func (s *Store) Arm() { s.mu.Lock(); s.armed = true; s.mu.Unlock() }
func (s *Store) SetCheck(err string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Checked = time.Now().UTC()
	s.Error = err
}
func (s *Store) Save(path string) error {
	s.mu.RLock()
	b, e := json.Marshal(s.Reports)
	s.mu.RUnlock()
	if e != nil {
		return e
	}
	if e = os.WriteFile(path+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(path+".tmp", path)
}
func (s *Store) Load(path string) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	var reports map[string]Report
	if e = json.Unmarshal(b, &reports); e != nil {
		return e
	}
	s.mu.Lock()
	s.Reports = reports
	s.mu.Unlock()
	return nil
}

// ReplayWarning selects one bulletin for the prefecture's highest active warning level.
func (s *Store) ReplayWarning(iso string) (Announcement, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot := s.snapshotLocked(0)
	for _, p := range snapshot.Prefectures {
		if p.ISO != iso || len(p.Alerts) == 0 {
			continue
		}
		active := make(map[string]bool)
		for _, a := range p.Alerts {
			if a.Severity == p.Severity {
				active[a.AreaCode+"|"+a.Code+"|"+a.Name] = true
			}
		}
		var latest *Report
		for _, report := range s.Reports {
			if report.Cancelled || report.Typhoon != nil {
				continue
			}
			if latest != nil && (report.Time.Before(latest.Time) ||
				(report.Time.Equal(latest.Time) && (report.Issued.Before(latest.Issued) ||
					(report.Issued.Equal(latest.Issued) && report.Key <= latest.Key)))) {
				continue
			}
			for _, a := range report.Alerts {
				if a.ISO == iso && active[a.AreaCode+"|"+a.Code+"|"+a.Name] {
					selected := report
					latest = &selected
					break
				}
			}
		}
		if latest != nil {
			return MakeAnnouncement(*latest, p), true
		}
	}
	return Announcement{}, false
}

func (s *Store) Snapshot(staleAfter time.Duration) Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshotLocked(staleAfter)
}
func (s *Store) snapshotLocked(staleAfter time.Duration) Snapshot {
	out := Snapshot{Mode: s.Mode, Checked: s.Checked, Error: s.Error, Stale: s.Checked.IsZero() || time.Since(s.Checked) > staleAfter || s.Error != "", Prefectures: append([]Prefecture{}, s.Prefs...), Typhoons: []Typhoon{}, Unknown: []string{}}
	byISO := map[string]int{}
	for i, p := range out.Prefectures {
		byISO[p.ISO] = i
	}
	seen := map[string]bool{}
	for _, r := range s.Reports {
		out.Unknown = append(out.Unknown, r.Unknown...)
		if r.Cancelled {
			continue
		}
		if r.Typhoon != nil {
			if time.Since(r.Time) < 24*time.Hour || s.Mode == "demo" {
				out.Typhoons = append(out.Typhoons, *r.Typhoon)
			}
			continue
		}
		for _, iso := range r.Covered {
			if i, ok := byISO[iso]; ok {
				p := &out.Prefectures[i]
				p.Known = true
				if r.Headline != "" {
					p.Explanations = append(p.Explanations, r.Headline)
				}
				if r.Time.After(p.Updated) {
					p.Updated = r.Time
				}
			}
		}
		newer := []Report{}
		for _, n := range s.Reports {
			if !n.Cancelled && n.Typhoon == nil && (n.Time.After(r.Time) || (n.Time.Equal(r.Time) && n.Issued.After(r.Issued))) && (n.IsAggregate() || r.IsAggregate() || strings.Split(n.Key, "|")[0] == strings.Split(r.Key, "|")[0]) {
				newer = append(newer, n)
			}
		}
		for _, a := range r.Alerts {
			// H27 and R06 are parallel products, not successive revisions.
			// Once R06 covers this prefecture, its explicit levels take priority.
			if legacyReport(r) {
				modern := false
				for _, n := range s.Reports {
					if n.Cancelled || !strings.Contains(n.Key, "Ｒ０６") {
						continue
					}
					for _, iso := range n.Covered {
						if iso == a.ISO {
							modern = true
						}
					}
				}
				if modern {
					continue
				}
			}
			if superseded(r, a, newer) {
				continue
			}
			// Reclassify persisted reports when the display categories change.
			a.Severity, a.Level = Severity(a.Name)
			i, ok := byISO[a.ISO]
			if !ok {
				out.Unknown = append(out.Unknown, a.ISO)
				continue
			}
			p := &out.Prefectures[i]
			if a.Severity > p.Severity {
				p.Severity = a.Severity
			}
			id := a.AreaCode + "|" + a.Code
			if !seen[id] {
				p.Alerts = append(p.Alerts, a)
				seen[id] = true
			}
		}
	}
	for i := range out.Prefectures {
		sort.Strings(out.Prefectures[i].Explanations)
		sort.Slice(out.Prefectures[i].Alerts, func(a, b int) bool {
			x, y := out.Prefectures[i].Alerts[a], out.Prefectures[i].Alerts[b]
			if x.Severity != y.Severity {
				return x.Severity > y.Severity
			}
			return x.AreaCode+x.Code < y.AreaCode+y.Code
		})
	}
	sort.Slice(out.Typhoons, func(i, j int) bool { return out.Typhoons[i].ID < out.Typhoons[j].ID })
	return out
}

// A newer complete summary, or a newer report for the same hazard and area,
// replaces older state even when the new report contains no active alerts.
func superseded(r Report, a Alert, newer []Report) bool {
	for _, n := range newer {
		if legacyReport(n) && !legacyReport(r) {
			continue
		}
		covered := false
		for _, iso := range n.Covered {
			if iso == a.ISO {
				covered = true
			}
		}
		if !covered {
			continue
		}
		if n.IsAggregate() {
			return true
		}
		// A national aggregate is only a snapshot. A newer prefectural R06
		// hazard bulletin replaces that hazard for the entire prefecture,
		// including municipalities omitted because their warning was lifted.
		// Requiring the same municipality code here retained obsolete severe
		// warnings from old aggregate snapshots after a downgrade.
		if r.IsAggregate() && n.Time.Sub(r.Time) > 24*time.Hour {
			for _, hazard := range []string{"土砂", "大雨", "洪水", "暴風", "大雪", "波浪", "高潮"} {
				if strings.Contains(n.Key, "（"+hazard+"）") && strings.Contains(a.Name, hazard) {
					return true
				}
			}
			if strings.Contains(n.Key, "（その他注意報）") {
				for _, hazard := range []string{"雷", "濃霧", "乾燥", "なだれ", "低温", "霜", "着氷", "着雪", "融雪"} {
					if strings.Contains(a.Name, hazard) {
						return true
					}
				}
			}
		}
		sameOffice := strings.Split(n.Key, "|")[0] == strings.Split(r.Key, "|")[0]
		areaCovered := sameOffice
		for _, code := range n.AreaCodes {
			if r.IsAggregate() && code == a.AreaCode {
				areaCovered = true
			}
		}
		if !areaCovered {
			continue
		}
		if strings.Contains(n.Key, "legacy-warnings") || strings.Contains(n.Key, "Ｈ２７") || strings.Contains(n.Key, "H27") {
			return true
		}
		for _, hazard := range []string{"土砂", "大雨", "洪水", "暴風", "大雪", "波浪", "高潮"} {
			if strings.Contains(n.Key, "（"+hazard+"）") && strings.Contains(a.Name, hazard) {
				return true
			}
		}
		if strings.Contains(n.Key, "（その他注意報）") {
			for _, hazard := range []string{"雷", "濃霧", "乾燥", "なだれ", "低温", "霜", "着氷", "着雪", "融雪"} {
				if strings.Contains(a.Name, hazard) {
					return true
				}
			}
		}
	}
	return false
}

func legacyReport(r Report) bool {
	return strings.Contains(r.Key, "legacy-warnings") || strings.Contains(r.Key, "Ｈ２７") || strings.Contains(r.Key, "H27")
}
