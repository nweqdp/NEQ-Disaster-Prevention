package server

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSpeechSettings(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	path := filepath.Join(t.TempDir(), "speech.json")
	service := newSpeech(path, "127.0.0.1:50001")
	payload := fmt.Sprintf(`{"engine":"bouyomi","port":%d,"rate":1.25,"pitch":0.9,"volume":0.6,"voice":2}`, listener.Addr().(*net.TCPAddr).Port)
	post := func(data string) int {
		r := httptest.NewRequest("POST", "/api/speech", strings.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		service.ServeHTTP(w, r)
		return w.Code
	}
	if post(payload) != 200 || post(strings.Replace(payload, "1.25", "4", 1)) != 400 {
		t.Fatal("settings validation failed")
	}
	service = newSpeech(path, "127.0.0.1:50001")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := service.send(ctx, "", "テスト"); err != nil {
		t.Fatal(err)
	}
	listener.(*net.TCPListener).SetDeadline(time.Now().Add(time.Second))
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	data, err := io.ReadAll(conn)
	if err != nil || len(data) < 15 {
		t.Fatal("missing speech packet")
	}
	for i, want := range []uint16{1, 125, 90, 60, 2} {
		if binary.LittleEndian.Uint16(data[i*2:]) != want {
			t.Fatal("incorrect speech parameter", i)
		}
	}
	listener.Close()
	if err := service.send(ctx, "", "fallback"); err != nil {
		t.Fatal(err)
	}
	items := service.drain()
	if len(items) != 1 || items[0].Text != "fallback" || len(service.drain()) != 0 {
		t.Fatal("fallback queue failed")
	}
	if post(strings.Replace(payload, "bouyomi", "system", 1)) != 200 {
		t.Fatal("system voice selection failed")
	}
	if err := service.send(ctx, "", "system"); err != nil || len(service.drain()) != 1 {
		t.Fatal("system speech failed")
	}
}
