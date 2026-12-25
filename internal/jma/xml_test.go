package jma

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func areas(t *testing.T) map[string]string {
	t.Helper()
	b, e := os.ReadFile("../../config/areas.json")
	if e != nil {
		t.Fatal(e)
	}
	a := map[string]string{}
	if e = json.Unmarshal(b, &a); e != nil {
		t.Fatal(e)
	}
	return a
}
func official(t *testing.T, name string) Report {
	t.Helper()
	f, e := os.Open("../../fixtures/official/" + name + ".xml")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	r, e := Parse(f, areas(t), false)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestOfficialLegacy(t *testing.T) {
	r := official(t, "legacy")
	if len(r.Alerts) == 0 {
		t.Fatal("missing alerts")
	}
	max := 0
	for _, a := range r.Alerts {
		if a.ISO != "JP-29" {
			t.Fatal(a)
		}
		if a.Severity > max {
			max = a.Severity
		}
		if a.Level != 0 {
			t.Fatal("invented legacy level")
		}
	}
	if max != 4 {
		t.Fatal(max)
	}
}
func TestOfficialR06(t *testing.T) {
	r := official(t, "r06")
	levels := map[int]bool{}
	for _, a := range r.Alerts {
		if a.ISO != "JP-01" {
			t.Fatal(a)
		}
		levels[a.Level] = true
	}
	if !levels[4] || !levels[3] || !levels[2] {
		t.Fatal(levels)
	}
}
func TestOfficialTyphoon(t *testing.T) {
	r := official(t, "typhoon")
	if r.Typhoon == nil || r.Typhoon.Pressure != "994" || r.Typhoon.Coordinate != "+20.0+132.8/" || r.Typhoon.Wind != "15" {
		t.Fatalf("%+v", r.Typhoon)
	}
}
func TestAreaCoverage(t *testing.T) {
	a := areas(t)
	for code, iso := range map[string]string{"011000": "JP-01", "0121400": "JP-01", "130010": "JP-13", "460040": "JP-46", "474000": "JP-47"} {
		if a[code] != iso {
			t.Fatal(code, a[code])
		}
	}
}
func TestReplacementAndOrder(t *testing.T) {
	s, e := NewStore("../../public/data/JPN.json", "demo")
	if e != nil {
		t.Fatal(e)
	}
	r := official(t, "r06")
	s.Apply(r)
	old := r
	r.Time = r.Time.Add(time.Hour)
	r.Issued = r.Issued.Add(time.Hour)
	r.Alerts = nil
	s.Apply(r)
	s.Apply(old)
	if s.Snapshot(time.Minute).Prefectures[0].Severity != 0 {
		t.Fatal("stale warning restored")
	}
	other := old
	other.Key = "different Hokkaido office"
	s.Apply(other)
	if s.Snapshot(time.Minute).Prefectures[0].Severity != 3 {
		t.Fatal("office reports not aggregated")
	}
	other.Cancelled = true
	other.Time = other.Time.Add(2 * time.Hour)
	s.Apply(other)
	if s.Snapshot(time.Minute).Prefectures[0].Severity != 0 {
		t.Fatal("cancellation failed")
	}
}
func TestRejectMalformedAndTest(t *testing.T) {
	for _, x := range []string{"<bad>", "<Report><Control><Status>訓練</Status></Control></Report>"} {
		if _, e := Parse(strings.NewReader(x), areas(t), false); e == nil {
			t.Fatal("accepted invalid report")
		}
	}
}
func TestSeverity(t *testing.T) {
	for _, c := range []struct {
		name string
		s, l int
	}{{"雷注意報", 1, 0}, {"暴風警報", 2, 0}, {"大雨特別警報", 4, 0}, {"レベル４土砂災害危険警報", 3, 4}, {"レベル５高潮特別警報", 4, 5}} {
		s, l := Severity(c.name)
		if s != c.s || l != c.l {
			t.Fatal(c, s, l)
		}
	}
}
func TestURLRestriction(t *testing.T) {
	for _, u := range []string{"http://www.jma.go.jp/x", "https://evil.example/x", "https://www.jma.go.jp@evil.example/x"} {
		if Allowed(u) {
			t.Fatal(u)
		}
	}
	if !Allowed("https://www.data.jma.go.jp/developer/xml/feed/extra.xml") {
		t.Fatal("valid JMA URL rejected")
	}
}
