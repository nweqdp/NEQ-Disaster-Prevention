package jma

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type IntensityArea struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	Intensity  string `json:"intensity"`
	Prefecture string `json:"prefecture,omitempty"`
}
type Earthquake struct {
	ID           string          `json:"id"`
	Revision     string          `json:"revision"`
	Title        string          `json:"title"`
	InfoType     string          `json:"infoType"`
	Issued       time.Time       `json:"issued"`
	Time         time.Time       `json:"time"`
	Place        string          `json:"place"`
	Magnitude    string          `json:"magnitude"`
	Position     *[2]float64     `json:"position"`
	Depth        *float64        `json:"depth"`
	MaxIntensity string          `json:"maxIntensity"`
	Areas        []IntensityArea `json:"areas"`
	Cities       []IntensityArea `json:"cities"`
	Prefectures  []IntensityArea `json:"prefectures"`
	Explanation  string          `json:"explanation"`
	Cancelled    bool            `json:"cancelled"`
}

var quakeCoordinate = regexp.MustCompile(`^([+-][0-9]+(?:\.[0-9]+)?)([+-][0-9]+(?:\.[0-9]+)?)([+-][0-9]+(?:\.[0-9]+)?)?/$`)
var errNonOperationalQuake = errors.New("not an operational earthquake report")

func ParseEarthquake(reader io.Reader) (Earthquake, error) {
	var root Node
	if err := xml.NewDecoder(io.LimitReader(reader, 8<<20)).Decode(&root); err != nil {
		return Earthquake{}, err
	}
	c, h, b := root.Child("Control"), root.Child("Head"), root.Child("Body")
	q := Earthquake{ID: h.Value("EventID"), Title: c.Value("Title"), InfoType: h.Value("InfoType"), Cancelled: h.Value("InfoType") == "取消", Areas: []IntensityArea{}, Cities: []IntensityArea{}}
	if c.Value("Status") != "通常" {
		return q, errNonOperationalQuake
	}
	if q.Title != "震度速報" && q.Title != "震源に関する情報" && q.Title != "震源・震度に関する情報" && q.Title != "遠地地震に関する情報" {
		return q, fmt.Errorf("unsupported earthquake report")
	}
	var err error
	q.Issued, err = time.Parse(time.RFC3339, c.Value("DateTime"))
	if err != nil {
		return q, fmt.Errorf("invalid earthquake issue time: %w", err)
	}
	if q.ID == "" {
		return q, fmt.Errorf("missing earthquake event ID")
	}
	q.Revision = q.ID + ":" + q.Title + ":" + q.Issued.Format(time.RFC3339Nano) + ":" + h.Value("Serial")
	q.Explanation = h.Child("Headline").Value("Text")
	for _, n := range b.Child("Comments").Find("Text") {
		if t := strings.TrimSpace(n.Text); t != "" {
			q.Explanation += "\n" + t
		}
	}
	eq := b.Child("Earthquake")
	q.Time, _ = time.Parse(time.RFC3339, eq.Value("OriginTime"))
	if q.Time.IsZero() {
		q.Time, _ = time.Parse(time.RFC3339, h.Value("TargetDateTime"))
	}
	area := eq.Child("Hypocenter").Child("Area")
	q.Place = area.Value("Name")
	q.Magnitude = eq.Value("Magnitude")
	for _, n := range area.Find("Coordinate") {
		m := quakeCoordinate.FindStringSubmatch(strings.TrimSpace(n.Text))
		if m == nil {
			continue
		}
		lat, _ := strconv.ParseFloat(m[1], 64)
		lon, _ := strconv.ParseFloat(m[2], 64)
		if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
			continue
		}
		q.Position = &[2]float64{lon, lat}
		if m[3] != "" {
			depth, _ := strconv.ParseFloat(m[3], 64)
			if depth <= 0 {
				km := -depth / 1000
				q.Depth = &km
			}
		}
		if n.Attribute("datum") == "世界測地系" {
			break
		}
	}
	ob := b.Child("Intensity").Child("Observation")
	q.MaxIntensity = ob.Value("MaxInt")
	for _, a := range ob.Find("Pref") {
		q.Prefectures = append(q.Prefectures, IntensityArea{Code: a.Value("Code"), Name: a.Value("Name"), Intensity: a.Value("MaxInt")})
	}
	for _, a := range ob.Find("Area") {
		q.Areas = append(q.Areas, IntensityArea{Code: a.Value("Code"), Name: a.Value("Name"), Intensity: a.Value("MaxInt")})
	}
	for _, a := range ob.Find("City") {
		q.Cities = append(q.Cities, IntensityArea{Code: a.Value("Code"), Name: a.Value("Name"), Intensity: a.Value("MaxInt")})
	}
	if q.Place == "" && len(q.Areas) > 0 {
		q.Place = q.Areas[0].Name
	}
	return q, nil
}

// EarthquakeFeed is separate from the weather feed. Revisions replace the same
// event, while unrelated events remain available in the recent history.
type EarthquakeFeed struct {
	source             string
	mu                 sync.Mutex
	events             map[string]Earthquake
	checked            time.Time
	problem            string
	Seen               map[string]bool
	p2pBackfilled      bool
	p2pOffset          int
	OnUpdate           func(Earthquake)
	longPeriod         *LongPeriodObservation
	OnLongPeriodUpdate func(LongPeriodObservation)
}

func (f *EarthquakeFeed) ApplyLongPeriod(o LongPeriodObservation) bool {
	f.mu.Lock()
	if f.longPeriod != nil && (f.longPeriod.Revision == o.Revision || !o.Issued.After(f.longPeriod.Issued)) {
		f.mu.Unlock()
		return false
	}
	f.longPeriod = &o
	f.mu.Unlock()
	if f.OnLongPeriodUpdate != nil {
		f.OnLongPeriodUpdate(o)
	}
	return true
}

func NewEarthquakeFeed() *EarthquakeFeed {
	return &EarthquakeFeed{events: map[string]Earthquake{}, Seen: map[string]bool{}}
}
func (f *EarthquakeFeed) SetSource(source string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.source = source
	f.checked = time.Time{}
	f.problem = ""
}
func (f *EarthquakeFeed) Apply(q Earthquake) bool {
	f.mu.Lock()
	old, exists := f.events[q.ID]
	if exists && (!q.Issued.After(old.Issued) || old.Revision == q.Revision) {
		f.mu.Unlock()
		return false
	}
	// Keep earlier hypocenter details when a subsequent intensity-only report arrives.
	if exists && !q.Cancelled {
		if q.Title == "震源に関する情報" && len(q.Areas) == 0 {
			q.Areas, q.Cities, q.Prefectures, q.MaxIntensity = old.Areas, old.Cities, old.Prefectures, old.MaxIntensity
		}
		if q.Position == nil {
			q.Position = old.Position
			q.Depth = old.Depth
			q.Magnitude = old.Magnitude
			if old.Position != nil {
				q.Place = old.Place
				q.Time = old.Time
			}
		}
		if q.Time.IsZero() {
			q.Time = old.Time
		}
	}
	f.events[q.ID] = q
	if len(f.events) > 2000 {
		var oldest string
		var t time.Time
		for id, v := range f.events {
			if oldest == "" || v.Issued.Before(t) {
				oldest = id
				t = v.Issued
			}
		}
		delete(f.events, oldest)
	}
	f.mu.Unlock()
	if f.OnUpdate != nil {
		f.OnUpdate(q)
	}
	return true
}
func (f *EarthquakeFeed) Snapshot() any {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := []Earthquake{}
	for _, q := range f.events {
		if !q.Cancelled && (len(q.Areas) > 0 || len(q.Cities) > 0 || q.Position != nil) {
			list = append(list, q)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Time.After(list[j].Time) })
	return struct {
		Source     string                 `json:"source"`
		Events     []Earthquake           `json:"events"`
		Checked    time.Time              `json:"checked"`
		Error      string                 `json:"error"`
		LongPeriod *LongPeriodObservation `json:"longPeriod,omitempty"`
	}{f.source, list, f.checked, f.problem, f.longPeriod}
}
func (f *EarthquakeFeed) Get(id string) (Earthquake, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	q, ok := f.events[id]
	return q, ok && !q.Cancelled
}
func (f *EarthquakeFeed) Check(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checked = time.Now()
	f.problem = ""
	if err != nil {
		f.problem = err.Error()
	}
}
func (f *EarthquakeFeed) Poll(ctx context.Context, feed string) error {
	p := Poller{Client: Client()}
	data, err := p.get(ctx, feed)
	if err != nil {
		return err
	}
	var atom struct {
		XMLName xml.Name `xml:"feed"`
		Entries []entry  `xml:"entry"`
	}
	if err = xml.Unmarshal(data, &atom); err != nil {
		return err
	}
	sort.Slice(atom.Entries, func(i, j int) bool { return atom.Entries[i].Updated > atom.Entries[j].Updated })
	var last error
	for _, e := range atom.Entries {
		if e.Title != "震度速報" && e.Title != "震源に関する情報" && e.Title != "震源・震度に関する情報" && e.Title != "遠地地震に関する情報" {
			continue
		}
		raw := e.ID
		for _, l := range e.Links {
			if strings.HasSuffix(l.Href, ".xml") {
				raw = l.Href
				break
			}
		}
		if f.Seen[raw] {
			continue
		}
		b, err := p.get(ctx, raw)
		if err != nil {
			last = err
			continue
		}
		q, err := ParseEarthquake(strings.NewReader(string(b)))
		if errors.Is(err, errNonOperationalQuake) {
			f.Seen[raw] = true
			continue
		}
		if err != nil {
			last = err
			continue
		}
		f.Apply(q)
		f.Seen[raw] = true
	}
	// Keep seen URLs bounded to the feed window; event revision checks remain authoritative.
	if len(f.Seen) > 2000 {
		f.Seen = map[string]bool{}
	}
	return last
}
