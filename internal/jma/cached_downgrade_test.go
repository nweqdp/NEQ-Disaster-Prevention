package jma

import (
	"testing"
	"time"
)

func TestTokyoCachedDowngrade(t *testing.T) {
	s := &Store{Prefs: []Prefecture{{ISO: "JP-13"}}}
	if err := s.Load("../../fixtures/tokyo-downgrade-cache.json"); err != nil {
		t.Fatal(err)
	}
	p := s.Snapshot(time.Hour).Prefectures[0]
	t.Logf("Tokyo severity=%d alerts=%d", p.Severity, len(p.Alerts))
	if p.Severity != 3 {
		t.Fatal("expected current level 4, without obsolete level 5 or legacy downgrade")
	}
}

func TestNewPrefecturalHazardReplacesOldAggregateAcrossPrefecture(t *testing.T) {
	t0 := time.Date(2026, 9, 8, 6, 0, 0, 0, time.FixedZone("JST", 9*3600))
	s := &Store{Prefs: []Prefecture{{ISO: "JP-12"}}, Reports: map[string]Report{
		"national|気象警報・注意報（Ｒ０６）（集約通報）": {
			Key: "national|気象警報・注意報（Ｒ０６）（集約通報）", Time: t0,
			Covered: []string{"JP-12"}, Alerts: []Alert{{Name: "レベル４土砂災害危険警報", AreaCode: "1223800", ISO: "JP-12"}},
		},
		"chiba|気象警報・注意報（Ｒ０６）（土砂）": {
			Key: "chiba|気象警報・注意報（Ｒ０６）（土砂）", Time: t0.Add(72 * time.Hour),
			Covered: []string{"JP-12"}, AreaCodes: []string{"1220200"}, Alerts: []Alert{{Name: "レベル２土砂災害注意報", AreaCode: "1220200", ISO: "JP-12"}},
		},
	}}
	p := s.Snapshot(time.Hour).Prefectures[0]
	if p.Severity != 1 {
		t.Fatalf("expected Chiba level 2 after downgrade, got severity=%d alerts=%+v", p.Severity, p.Alerts)
	}
}
