package jma

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func referenceQuake(t *testing.T) Earthquake {
	t.Helper()
	f, e := os.Open("../../fixtures/earthquake-reference.xml")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	q, e := ParseEarthquake(f)
	if e != nil {
		t.Fatal(e)
	}
	return q
}

func TestOverseasEarthquakeRemainsVisibleAndSpoken(t *testing.T) {
	raw, err := os.ReadFile("../../fixtures/earthquake-reference.xml")
	if err != nil {
		t.Fatal(err)
	}
	q, err := ParseEarthquake(strings.NewReader(strings.ReplaceAll(string(raw), "震源・震度に関する情報", "遠地地震に関する情報")))
	if err != nil {
		t.Fatal(err)
	}
	q.Position = &[2]float64{-75, -15}
	q.Place = "南米西部"
	q.Areas = nil
	q.Cities = nil
	q.Prefectures = nil
	q.MaxIntensity = ""
	f := NewEarthquakeFeed()
	f.Apply(q)
	encoded, err := json.Marshal(f.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	var snapshot struct {
		Events []Earthquake `json:"events"`
	}
	if err := json.Unmarshal(encoded, &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Events) != 1 || snapshot.Events[0].Place != "南米西部" {
		t.Fatalf("overseas report filtered: %s", encoded)
	}
	if speech := EarthquakeSpeech(q); !strings.Contains(speech, "南米西部") || !strings.Contains(speech, "遠地地震に関する情報") {
		t.Fatal(speech)
	}
}
func TestEarthquakeReference(t *testing.T) {
	q := referenceQuake(t)
	if q.ID != "20220316233646" || q.Magnitude != "7.3" || q.MaxIntensity != "6+" || q.Position == nil || q.Position[0] != 141.7 || q.Depth == nil || *q.Depth != 60 {
		t.Fatalf("wrong earthquake: %+v", q)
	}
	if len(q.Cities) < 100 || len(q.Areas) < 20 {
		t.Fatal("observations lost")
	}
	b, e := os.ReadFile("../../public/data/earthquake-cities.json")
	if e != nil {
		t.Fatal(e)
	}
	var fc struct {
		Features []struct{ Properties struct{ Code string } }
	}
	if e = json.Unmarshal(b, &fc); e != nil {
		t.Fatal(e)
	}
	codes := map[string]bool{}
	for _, f := range fc.Features {
		codes[f.Properties.Code] = true
	}
	matched := 0
	for _, c := range q.Cities {
		if codes[c.Code] {
			matched++
		}
	}
	if matched < len(q.Cities)*98/100 {
		t.Fatalf("boundary matching %d/%d", matched, len(q.Cities))
	}
	t.Logf("JMA historical report: %d/%d municipalities match bundled geometry", matched, len(q.Cities))
}
func TestEarthquakeRevisions(t *testing.T) {
	f := NewEarthquakeFeed()
	q := referenceQuake(t)
	calls := 0
	f.OnUpdate = func(Earthquake) { calls++ }
	if !f.Apply(q) || f.Apply(q) {
		t.Fatal("duplicate accepted")
	}
	old := q
	old.Issued = old.Issued.Add(-time.Minute)
	old.Revision = "older"
	if f.Apply(old) {
		t.Fatal("older revision accepted")
	}
	q.Cancelled = true
	q.Issued = q.Issued.Add(time.Minute)
	q.Revision = "cancel"
	f.Apply(q)
	if _, ok := f.Get(q.ID); ok {
		t.Fatal("cancellation still visible")
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}
func TestEarthquakeRejectsInvalidReports(t *testing.T) {
	b, _ := os.ReadFile("../../fixtures/earthquake-reference.xml")
	for _, s := range []string{"<broken>", strings.Replace(string(b), "<Status>通常</Status>", "<Status>訓練</Status>", 1), strings.Replace(string(b), "<EventID>20220316233646</EventID>", "<EventID></EventID>", 1)} {
		if _, e := ParseEarthquake(strings.NewReader(s)); e == nil {
			t.Fatal("invalid report accepted")
		}
	}
}

func TestExternalEarthquakeReport(t *testing.T) {
	path := os.Getenv("JMA_TEST_REPORT")
	if path == "" {
		t.Skip("optional captured live report")
	}
	f, e := os.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	q, e := ParseEarthquake(f)
	if e != nil {
		t.Fatal(e)
	}
	if q.ID == "" || q.Position == nil || len(q.Cities) == 0 {
		t.Fatalf("incomplete combined report: %+v", q)
	}
	t.Logf("Captured JMA report: event=%s place=%s cities=%d maxIntensity=%s", q.ID, q.Place, len(q.Cities), q.MaxIntensity)
}
