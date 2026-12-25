package jma

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestTyphoonFiveDay(t *testing.T) {
	r := official(t, "typhoon-five-day")
	ty := r.Typhoon
	if ty.Position == nil || ty.Position[0] != 143 || ty.Speed != "20" || len(ty.Forecast) < 4 || ty.Forecast[0].Radius != 110 {
		t.Fatalf("bad five-day decode: %+v", ty)
	}
	if ty.Forecast[0].Position == nil || ty.Gust != "23" {
		t.Fatal("forecast or gust missing")
	}
}
func TestCoordinateValidation(t *testing.T) {
	for _, v := range []string{"+2530+13030/", "+91.0+140.0/", "bogus", "+25.0+181.0/"} {
		if Position(v) != nil {
			t.Fatal(v)
		}
	}
	p := Position("-25.5-170.0/")
	if p == nil || p[0] != -170 || p[1] != -25.5 {
		t.Fatal(p)
	}
}
func TestTyphoonSpeech(t *testing.T) {
	ty := Typhoon{Number: "2624", NameKana: "クロヴァン", Issued: "2026-09-06T21:41:00+09:00", Location: "南大東島の西約50km", Direction: "北東", Speed: "10"}
	s := TyphoonSpeech(ty)
	for _, x := range []string{"台風第24号実況・予報 2026年09月06日 21:41", "台風第24号（クロヴァン）", "1時間に10キロの速さで北東"} {
		if !strings.Contains(s, x) {
			t.Fatal(s)
		}
	}
	ty.Speed = "ほとんど停滞"
	if !strings.Contains(TyphoonSpeech(ty), "ほとんど停滞しています") {
		t.Fatal("stationary handling")
	}
}
func TestTyphoonAutomaticCallback(t *testing.T) {
	s, e := NewStore("../../public/data/JPN.json", "demo")
	if e != nil {
		t.Fatal(e)
	}
	r := official(t, "typhoon-five-day")
	s.Apply(r)
	calls := 0
	s.OnUpdate = func(p Report) { calls++ }
	s.Arm()
	s.Apply(r)
	r.Time = r.Time.Add(time.Minute)
	r.Issued = r.Issued.Add(time.Minute)
	s.Apply(r)
	if calls != 1 {
		t.Fatal(calls)
	}
	n := MakeTyphoonAnnouncement(*r.Typhoon)
	if n.Kind != "typhoon" || n.Typhoon == nil || n.Bounds[0] >= n.Bounds[2] {
		t.Fatal(n)
	}
}
func TestManualTyphoonPreempts(t *testing.T) {
	a := NewAnnouncer("")
	a.Duration = time.Second
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.Enqueue(Announcement{ID: "warning", ISO: "JP-12"})
	go a.Run(ctx)
	deadline := time.Now().Add(time.Second)
	for a.State().Active == nil && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	a.Present(Announcement{ID: "typhoon", ISO: "typhoon:24", Kind: "typhoon"})
	deadline = time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		n := a.State().Active
		if n != nil && n.Kind == "typhoon" {
			a.CancelKey("typhoon:24")
			if a.State().Active != nil {
				t.Fatal("cancel failed")
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("manual click did not preempt")
}
