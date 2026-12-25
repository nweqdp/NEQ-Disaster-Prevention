package jma

import (
	"strings"
	"testing"
	"time"
)

func TestParseTornadoNoticeAndSpeech(t *testing.T) {
	xml := `<?xml version="1.0"?><Report><Control><Title>竜巻注意情報</Title><DateTime>2026-09-14T17:10:00+09:00</DateTime><Status>通常</Status><EditorialOffice>横浜地方気象台</EditorialOffice></Control><Head><Title>神奈川県竜巻注意情報</Title><ReportDateTime>2026-09-14T17:10:00+09:00</ReportDateTime><ValidDateTime>2026-09-14T18:10:00+09:00</ValidDateTime><Headline><Text>神奈川県は、竜巻などの激しい突風が発生しやすい気象状況になっています。頑丈な建物内に移動するなど安全確保に努めてください。</Text><Information type="竜巻注意情報（府県予報区）"><Item><Area><Name>神奈川県</Name><Code>140000</Code></Area></Item></Information></Headline></Head><Body/></Report>`
	r, err := Parse(strings.NewReader(xml), map[string]string{"140000": "JP-14"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !r.IsTornado() || len(r.Covered) != 1 || r.Covered[0] != "JP-14" {
		t.Fatalf("unexpected tornado report: %#v", r)
	}
	if got := r.ValidUntil.In(time.FixedZone("JST", 9*3600)).Format("2日15:04"); got != "14日18:10" {
		t.Fatalf("valid until = %s", got)
	}
	n := MakeAnnouncement(r, Prefecture{ISO: "JP-14", Name: "Kanagawa", Bounds: [4]float64{138, 35, 140, 36}})
	if n.Kind != "tornado" {
		t.Fatalf("announcement kind = %q", n.Kind)
	}
	for _, want := range []string{"神奈川県 竜巻注意情報", "頑丈な建物", "この情報は14日18:10まで有効です。"} {
		if !strings.Contains(n.Speech, want) {
			t.Fatalf("speech missing %q: %s", want, n.Speech)
		}
	}
}

func TestTornadoTitleVariants(t *testing.T) {
	for _, title := range []string{"竜巻注意情報", "気象防災速報（竜巻注意）", "気象防災速報（竜巻目撃）"} {
		if !IsTornadoTitle(title) {
			t.Fatalf("not tornado title: %s", title)
		}
	}
}
