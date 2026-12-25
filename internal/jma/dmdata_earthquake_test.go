package jma

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestDMDATAEarthquakeDeliveryAndDedup(t *testing.T) {
	raw, err := os.ReadFile("../../fixtures/earthquake-reference.xml")
	if err != nil {
		t.Fatal(err)
	}
	feed := NewEarthquakeFeed()
	updates := 0
	feed.OnUpdate = func(q Earthquake) {
		updates++
		if !strings.Contains(EarthquakeSpeech(q), "マグニチュード") {
			t.Fatal("no speech")
		}
	}
	d := DMDATA{Key: "test-only", Earthquakes: feed}
	d.Transport = feedTransport(func(r *http.Request) (*http.Response, error) {
		body := string(raw)
		if r.URL.Path == "/v2/telegram" {
			if r.URL.Query().Get("classification") != "telegram.earthquake" {
				t.Fatal("wrong subscription")
			}
			body = `{"status":"ok","nextPooling":"next","items":[{"id":"one","url":"https://data.api.dmdata.jp/one","format":"xml","xmlReport":{"control":{"title":"震源・震度に関する情報"}}},{"id":"skip","format":"xml","xmlReport":{"control":{"title":"津波警報・注意報・予報"}}}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	for i := 0; i < 2; i++ {
		if err := d.Poll(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if updates != 1 || d.Cursor != "next" {
		t.Fatalf("updates=%d cursor=%s", updates, d.Cursor)
	}
}

func TestDMDATALongPeriodDelivery(t *testing.T) {
	feed := NewEarthquakeFeed()
	updates := 0
	feed.OnLongPeriodUpdate = func(o LongPeriodObservation) {
		updates++
		if o.MaxClass != "4" { t.Fatalf("class=%s", o.MaxClass) }
	}
	d := DMDATA{Key: "test-only", Earthquakes: feed}
	d.Transport = feedTransport(func(r *http.Request) (*http.Response, error) {
		body := longPeriodSample
		if r.URL.Path == "/v2/telegram" {
			body = `{"status":"ok","nextPooling":"next","items":[{"id":"lpgm-one","url":"https://data.api.dmdata.jp/lpgm-one","format":"xml","xmlReport":{"control":{"title":"長周期地震動に関する観測情報"}}}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	if err := d.Poll(context.Background()); err != nil { t.Fatal(err) }
	if updates != 1 { t.Fatalf("updates=%d", updates) }
}
