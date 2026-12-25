package jma

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBouyomiPacket(t *testing.T) {
	text := "千葉県、気象警報・注意報。"
	b := SpeechPacket(text)
	if binary.LittleEndian.Uint16(b) != 1 || binary.LittleEndian.Uint16(b[2:]) != 65535 || b[10] != 0 || int(binary.LittleEndian.Uint32(b[11:])) != len([]byte(text)) || string(b[15:]) != text {
		t.Fatal("invalid TCP talk packet")
	}
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	got := make(chan []byte, 1)
	go func() {
		c, e := ln.Accept()
		if e != nil {
			return
		}
		defer c.Close()
		c.SetReadDeadline(time.Now().Add(time.Second))
		v, _ := io.ReadAll(c)
		got <- v
	}()
	if e = Speak(context.Background(), ln.Addr().String(), text); e != nil {
		t.Fatal(e)
	}
	select {
	case v := <-got:
		if string(v) != string(b) {
			t.Fatal("wire packet differs")
		}
	case <-time.After(time.Second):
		t.Fatal("no packet received")
	}
}
func TestAnnouncementTextAndBounds(t *testing.T) {
	s, e := NewStore("../../public/data/JPN.json", "demo")
	if e != nil {
		t.Fatal(e)
	}
	r := official(t, "legacy")
	r.Headline = "土砂災害に警戒してください。"
	var p Prefecture
	for _, v := range s.Prefs {
		if v.ISO == "JP-29" {
			p = v
		}
	}
	n := MakeAnnouncement(r, p)
	if !strings.HasPrefix(n.Speech, "奈良県、気象警報・注意報。2011年9月3日 12:00") || !strings.Contains(n.Speech, r.Headline) || p.Bounds[0] >= p.Bounds[2] {
		t.Fatalf("%+v", n)
	}
}
func TestBootstrapAndDeduplication(t *testing.T) {
	s, e := NewStore("../../public/data/JPN.json", "demo")
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	s.OnUpdate = func(r Report) { calls++ }
	r := official(t, "legacy")
	s.Apply(r)
	s.Arm()
	s.Apply(r)
	if calls != 0 {
		t.Fatal("startup or duplicate announced")
	}
	old := r
	r.Issued = r.Issued.Add(time.Minute)
	s.Apply(r)
	s.Apply(old)
	if calls != 1 {
		t.Fatal(calls)
	}
	r.Cancelled = true
	r.Issued = r.Issued.Add(time.Minute)
	r.Covered = nil
	s.OnUpdate = func(r Report) {
		calls++
		if len(r.Covered) == 0 {
			t.Fatal("cancelled scope lost")
		}
	}
	s.Apply(r)
	if calls != 2 {
		t.Fatal(calls)
	}
}
func TestQueueCoalescingAndExpiry(t *testing.T) {
	a := NewAnnouncer("test")
	if a.Duration != time.Minute {
		t.Fatal("focus must be one minute")
	}
	a.Duration = 30 * time.Millisecond
	var count atomic.Int32
	a.Send = func(context.Context, string, string) error { count.Add(1); return nil }
	a.Enqueue(Announcement{ID: "old", ISO: "JP-12"})
	a.Enqueue(Announcement{ID: "new", ISO: "JP-12", Speech: "test warning"})
	if a.State().Pending != 1 {
		t.Fatal("pending report not replaced")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go a.Run(ctx)
	deadline := time.After(time.Second)
	for a.State().Active == nil {
		select {
		case <-deadline:
			t.Fatal("not activated")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	if a.State().Active.ID != "new" {
		t.Fatal("old pending report shown")
	}
	a.Enqueue(Announcement{ID: "new", ISO: "JP-12"})
	time.Sleep(70 * time.Millisecond)
	if a.State().Active != nil || count.Load() != 1 {
		t.Fatal("event did not expire or duplicate speech")
	}
}

func TestEEWReportsAllReachSpeechInOrder(t *testing.T) {
	a := NewAnnouncer("test")
	a.Duration = time.Minute
	spoken := make(chan string, 4)
	a.Send = func(_ context.Context, _, speech string) error { spoken <- speech; return nil }
	a.Enqueue(Announcement{ID: "weather", ISO: "JP-12", Kind: "weather", Speech: "weather"})
	for i, speech := range []string{"first", "second", "final"} {
		a.EnqueueEEW(Announcement{ID: fmt.Sprintf("eew:event:%d", i+1), ISO: "eew:event", Kind: "eew-speech", Speech: speech})
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go a.Run(ctx)
	for _, want := range []string{"first", "second", "final"} {
		select {
		case got := <-spoken:
			if got != want { t.Fatalf("speech order: got %q, want %q", got, want) }
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for %q", want)
		}
	}
}
