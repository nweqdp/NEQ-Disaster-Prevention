package jma

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestAggregateUpdatesMapWithoutBlankAnnouncements(t *testing.T) {
	s := &Store{Reports: map[string]Report{}, Prefs: []Prefecture{{ISO: "JP-02"}}}
	var notices []Report
	s.OnUpdate = func(r Report) { notices = append(notices, r) }
	s.Arm()
	r := Report{Key: "気象庁本庁|気象警報・注意報（Ｒ０６）（集約通報）", Title: "警戒・注意事項集約定時通報", Time: time.Now(), Issued: time.Now(), Covered: []string{"JP-02"}, Alerts: []Alert{{ISO: "JP-02", AreaCode: "02201", Code: "20", Name: "濃霧注意報"}}}
	s.Apply(r)
	r.Time = r.Time.Add(time.Minute)
	r.Issued = r.Time
	s.Apply(r)
	if len(notices) != 0 {
		t.Fatal("scheduled aggregate queued a blank warning")
	}
	if len(s.Snapshot(time.Hour).Prefectures[0].Alerts) != 1 {
		t.Fatal("aggregate did not update map")
	}
	r.Key = "青森地方気象台|気象警報・注意報（Ｒ０６）（その他注意報）"
	r.Title = "青森県気象警報・注意報"
	r.Headline = "青森県では、濃霧による視程障害に注意してください。"
	s.Apply(r)
	if len(notices) != 1 {
		t.Fatal("regional warning was suppressed")
	}
	a := MakeAnnouncement(notices[0], s.Prefs[0])
	if a.Explanation != r.Headline || !strings.Contains(a.Speech, r.Headline) {
		t.Fatal("official explanation missing from display or speech")
	}
}

func TestWarningSupplementaryCommentInDisplayAndSpeech(t *testing.T) {
	b, err := os.ReadFile("../../fixtures/official/r06.xml")
	if err != nil {
		t.Fatal(err)
	}
	const extra = "補足情報のテスト本文。"
	xml := strings.Replace(string(b), "</Body>", "<Comment><Text>"+extra+"</Text><Text>"+extra+"</Text></Comment></Body>", 1)
	r, err := Parse(strings.NewReader(xml), areas(t), false)
	if err != nil {
		t.Fatal(err)
	}
	a := MakeAnnouncement(r, Prefecture{ISO: "JP-01", Name: "Hokkaido"})
	if strings.Count(a.Explanation, extra) != 1 || strings.Count(a.Speech, extra) != 1 {
		t.Fatal("supplementary guidance omitted or duplicated")
	}
}
