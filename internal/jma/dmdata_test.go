package jma

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestDMDATAQueryAndErrorRedaction(t *testing.T) {
	d := DMDATA{Key: "test-secret"}
	d.Transport = feedTransport(func(r *http.Request) (*http.Response, error) {
		stamp := strings.TrimSuffix(r.URL.Query().Get("datetime"), "~")
		if _, err := time.Parse("2006-01-02T15:04:05", stamp); err != nil {
			t.Fatal(err)
		}
		key, password, ok := r.BasicAuth()
		if !ok || key != d.Key || password != "" {
			t.Fatal("missing basic auth")
		}
		return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"Invalid datetime test-secret"}}`))}, nil
	})
	err := d.Poll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Invalid datetime") || strings.Contains(err.Error(), d.Key) {
		t.Fatalf("bad error: %v", err)
	}
}
