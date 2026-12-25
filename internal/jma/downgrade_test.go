package jma

import (
	"testing"
	"time"
)

func TestDowngradeReplacesStaleAggregate(t *testing.T) {
	now := time.Now()
	s := &Store{Reports: map[string]Report{}, Prefs: []Prefecture{{ISO: "JP-13"}}}
	s.Apply(Report{Key: "気象庁本庁|集約通報", Time: now, Issued: now, Covered: []string{"JP-13"}, Alerts: []Alert{{ISO: "JP-13", AreaCode: "13101", Code: "x", Name: "レベル5土砂災害特別警報"}}})
	var notice Report
	s.OnUpdate = func(r Report) { notice = r }
	s.Arm()
	r := Report{Key: "東京地方気象台|気象警報・注意報（Ｒ０６）（土砂）", Time: now.Add(time.Minute), Issued: now.Add(time.Minute), Covered: []string{"JP-13"}, AreaCodes: []string{"13101"}, Alerts: []Alert{{ISO: "JP-13", AreaCode: "13101", Code: "y", Name: "レベル3土砂災害警報"}}}
	s.Apply(r)
	p := s.Snapshot(time.Hour).Prefectures[0]
	if p.Severity != 2 || len(p.Alerts) != 1 {
		t.Fatalf("stale level 5 survived: %+v", p)
	}
	if !MakeAnnouncement(notice, p).Downgraded {
		t.Fatal("no cancellation sound signal")
	}
	r.Time = r.Time.Add(time.Minute)
	r.Issued = r.Time
	r.Alerts = nil
	s.Apply(r)
	if p := s.Snapshot(time.Hour).Prefectures[0]; p.Severity != 0 || len(p.Alerts) != 0 {
		t.Fatal("lifted warning still on map")
	}
}

func TestRegionalClearDoesNotClearOtherHokkaidoAreas(t *testing.T) {
	now := time.Now()
	s := &Store{Reports: map[string]Report{}, Prefs: []Prefecture{{ISO: "JP-01"}}}
	s.Apply(Report{Key: "本庁|集約通報", Time: now, Covered: []string{"JP-01"}, Alerts: []Alert{{ISO: "JP-01", AreaCode: "A", Name: "レベル5土砂災害特別警報"}, {ISO: "JP-01", AreaCode: "B", Name: "レベル4土砂災害危険警報"}}})
	s.Apply(Report{Key: "稚内|（土砂）", Time: now.Add(time.Minute), Covered: []string{"JP-01"}, AreaCodes: []string{"A"}})
	p := s.Snapshot(time.Hour).Prefectures[0]
	if len(p.Alerts) != 1 || p.Alerts[0].AreaCode != "B" {
		t.Fatalf("unrelated area lost: %+v", p.Alerts)
	}
}
