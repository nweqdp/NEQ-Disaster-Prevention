package jma

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type feedTransport func(*http.Request) (*http.Response, error)

func (f feedTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFeedCatchUpContinuesWithoutRepeatingReports(t *testing.T) {
	var feed strings.Builder
	feed.WriteString("<feed>")
	for i := 0; i < feedBatchSize+1; i++ {
		fmt.Fprintf(&feed, "<entry><id>https://www.data.jma.go.jp/%d.xml</id><title>気象警報・注意報</title></entry>", i)
	}
	feed.WriteString("</feed>")
	fetched := 0
	p := Poller{Client: &http.Client{Transport: feedTransport(func(r *http.Request) (*http.Response, error) {
		body := feed.String()
		if r.URL.Path != "/feed.xml" {
			fetched++
			body = "<Report><Control><Status>訓練</Status></Control></Report>"
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}
	url := "https://www.data.jma.go.jp/feed.xml"
	if err := p.Poll(context.Background(), url); !errors.Is(err, ErrCatchUpPending) {
		t.Fatalf("first batch: %v", err)
	}
	if fetched != feedBatchSize {
		t.Fatalf("fetched %d", fetched)
	}
	if err := p.Poll(context.Background(), url); err != nil {
		t.Fatal(err)
	}
	if fetched != feedBatchSize+1 {
		t.Fatalf("repeated downloads: %d", fetched)
	}
	if err := p.Poll(context.Background(), url); err != nil {
		t.Fatal(err)
	}
	if fetched != feedBatchSize+1 {
		t.Fatal("completed reports fetched again")
	}
	p.Client.Transport = feedTransport(func(*http.Request) (*http.Response, error) { return nil, errors.New("connection failed") })
	if err := p.Poll(context.Background(), url); err == nil || errors.Is(err, ErrCatchUpPending) {
		t.Fatalf("network failure hidden: %v", err)
	}
}
