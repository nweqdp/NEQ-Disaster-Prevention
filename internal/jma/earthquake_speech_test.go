package jma

import (
	"strings"
	"testing"
	"time"
)

func TestEarthquakeSpeechReportTypes(t *testing.T) {
	depth := 10.0
	q := Earthquake{Title: "震源・震度に関する情報", Time: time.Date(2026, 9, 8, 14, 21, 0, 0, time.UTC), Place: "熊本県熊本地方", Depth: &depth, Magnitude: "3.8", MaxIntensity: "3", Explanation: "この地震による津波の心配はありません。", Prefectures: []IntensityArea{{Name: "熊本県", Intensity: "3"}, {Name: "宮崎県", Intensity: "1"}}, Cities: []IntensityArea{{Name: "熊本市中央区", Intensity: "3"}, {Name: "宮崎市", Intensity: "1"}}}
	s := EarthquakeSpeech(q)
	for _, want := range []string{"地震情報。", "23時21分ごろ", "震源地は熊本県熊本地方", "10キロメートル", "マグニチュードは3.8", q.Explanation, "震度3を熊本県", "震度3を熊本市中央区", "震度1を宮崎市"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in %s", want, s)
		}
	}
	q.Title = "震源に関する情報"
	if strings.Contains(EarthquakeSpeech(q), "観測しました") {
		t.Fatal("hypocenter bulletin speaks inherited observations")
	}
	q.Title = "震度速報"
	q.Explanation = "津波の有無については現在調査中です。"
	s = EarthquakeSpeech(q)
	if strings.Contains(s, "マグニチュード") || strings.Contains(s, "震源地は") || strings.Contains(s, "心配はありません") || !strings.Contains(s, q.Explanation) {
		t.Fatal(s)
	}
	q.Explanation = ""
	if strings.Contains(EarthquakeSpeech(q), "津波") {
		t.Fatal("invented tsunami statement")
	}
}

func TestEarthquakeSpeechIntensityOrder(t *testing.T) {
	q := Earthquake{Cities: []IntensityArea{{Name: "弱い町", Intensity: "5-"}, {Name: "強い町", Intensity: "6+"}}}
	s := EarthquakeSpeech(q)
	if !strings.Contains(s, "震度6強") || !strings.Contains(s, "震度5弱") || strings.Index(s, "強い町") > strings.Index(s, "弱い町") {
		t.Fatal(s)
	}
}
