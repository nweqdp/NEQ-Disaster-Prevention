package eew

import (
	"context"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

const fixture = `{"status":"通常","type":"緊急地震速報（地震動予報）","eventId":"test","serialNo":"2","reportDateTime":"2026-09-07T12:00:00+09:00","body":{"isLastInfo":true,"earthquake":{"condition":"CONDITION","hypocenter":{"name":"千葉県東方沖","coordinate":{"latitude":{"value":"35.5"},"longitude":{"value":"140.5"}},"depth":{"value":"10"}},"magnitude":{"value":"5.6"}},"intensity":{"forecastMaxInt":{"from":"5-","to":"5+"},"forecastMaxLgInt":{"from":"2","to":"3"},"regions":[{"code":"251","name":"千葉県北東部","forecastMaxInt":{"from":"5-","to":"5+"}}]}}}`

func TestConventionalAndPLUM(t *testing.T) {
	r, e := ParseDM([]byte(strings.ReplaceAll(fixture, "CONDITION", "")))
	if e != nil {
		t.Fatal(e)
	}
	if r.Position == nil || r.Position[0] != 140.5 || r.Magnitude == nil || *r.Magnitude != 5.6 || !r.Final || r.Serial != 2 || r.LongPeriod.To != "3" {
		t.Fatal(r)
	}
	p, e := ParseDM([]byte(strings.ReplaceAll(fixture, "CONDITION", "仮定震源要素")))
	if e != nil {
		t.Fatal(e)
	}
	if !p.Plum || p.Position != nil || p.Depth != nil || p.Magnitude != nil || p.Place != "" || len(p.Regions) != 1 {
		t.Fatal("assumed epicenter exposed", p)
	}
	if _, e := ParseDM([]byte(strings.ReplaceAll(fixture, "通常", "訓練"))); e == nil {
		t.Fatal("training accepted")
	}
}
func TestCancellationAndOrdering(t *testing.T) {
	s := &Service{}
	now := time.Now()
	r := Report{ID: "event", Issued: now, Serial: 2, Source: "DMDATA", Final: true}
	s.Apply(r)
	old := r
	old.Serial = 1
	s.Apply(old)
	if s.reports[r.ID].Serial != 2 {
		t.Fatal("regression")
	}
	r.Cancelled = true
	s.Apply(r)
	old.Serial = 2
	old.Source = "Wolfx"
	s.Apply(old)
	if !s.reports[r.ID].Cancelled {
		t.Fatal("cancellation resurrected")
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "/api/eew", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"cancelled":true`) {
		t.Fatal(w.Body.String())
	}
}
func TestWolfxAssumptionAndLegacyMagnitude(t *testing.T) {
	b := `{"Issue":{"Status":"通常"},"EventID":"test","Serial":1,"AnnouncedTime":"2026/09/07 12:00:00","Latitude":35,"Longitude":140,"Magunitude":5.5,"isAssumption":false,"MaxIntensity":"5強","isFinal":true}`
	r, e := ParseWolf([]byte(b))
	if e != nil || r.Magnitude == nil || *r.Magnitude != 5.5 || r.Intensity.To != "5+" || !r.Final {
		t.Fatal(r, e)
	}
	r, e = ParseWolf([]byte(strings.Replace(b, `"isAssumption":false`, `"isAssumption":true`, 1)))
	if e != nil || r.Position != nil || r.Magnitude != nil || !r.Plum || r.LongPeriod != nil {
		t.Fatal(r, e)
	}
}
func TestLiveWolfSocket(t *testing.T) {
	if os.Getenv("EEW_TEST_LIVE") == "" {
		t.Skip("opt-in live connection")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s := &Service{}
	s.wolfStream(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.checked.IsZero() {
		t.Fatal("Wolfx connection not established")
	}
}

func TestOriginTimeForWaves(t *testing.T) {
	raw := strings.Replace(fixture, `"condition":"CONDITION"`, `"condition":"","originTime":"2026-09-07T11:59:40+09:00"`, 1)
	r, e := ParseDM([]byte(raw))
	if e != nil || r.Origin == nil || r.Issued.Sub(*r.Origin) != 20*time.Second {
		t.Fatal("origin time lost", r, e)
	}
	r, e = ParseDM([]byte(strings.Replace(raw, `"condition":""`, `"condition":"仮定震源要素"`, 1)))
	if e != nil || r.Origin != nil {
		t.Fatal("PLUM origin exposed", r, e)
	}
	w := `{"Issue":{"Status":"通常"},"EventID":"test","Serial":1,"AnnouncedTime":"2026/09/07 12:00:00","OriginTime":"2026/09/07 11:59:40","Latitude":35,"Longitude":140}`
	r, e = ParseWolf([]byte(w))
	if e != nil || r.Origin == nil || r.Issued.Sub(*r.Origin) != 20*time.Second {
		t.Fatal("Wolfx origin time lost", r, e)
	}
}

func TestWarningClassification(t *testing.T) {
	for _, kind := range []string{"true", "false"} {
		b := strings.Replace(fixture, `"isLastInfo":true`, `"isLastInfo":true,"isWarning":`+kind, 1)
		r, e := ParseDM([]byte(b))
		if e != nil || r.Warning == nil || *r.Warning != (kind == "true") {
			t.Fatal(r, e)
		}
	}
	r, e := ParseDM([]byte(fixture))
	if e != nil || r.Warning != nil {
		t.Fatal("unknown classification changed", r, e)
	}
}

func TestEEWSpeechTemplates(t *testing.T) {
	low := Report{Serial: 1, Place: "三陸沖", Intensity: Range{From: "3", To: "3"}}
	if got := Speech(low); got != "第1報。三陸沖で地震。推定最大震度3。" {
		t.Fatal(got)
	}
	low.Final = true
	if got := Speech(low); got != "最終報。三陸沖での地震。推定最大震度3。" {
		t.Fatal(got)
	}
	strong := Report{Serial: 1, Place: "三陸沖", Intensity: Range{From: "5-", To: "5-"}, LongPeriod: &Range{From: "3", To: "3"}, Regions: []Region{{Name: "岩手県沿岸北部"}, {Name: "宮城県北部"}, {Name: "秋田県内陸南部"}, {Name: "山形県庄内"}}}
	want := "緊急地震速報：岩手県、宮城県、秋田県、山形県、強い揺れに警戒してください。第1報。三陸沖で地震。推定最大震度5弱。推定最大長周期地震動3。"
	if got := Speech(strong); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
