package jma

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DMDATA supplies the same JMA XML to the existing parser and deduplicating store.
type DMDATA struct {
	Earthquakes  *EarthquakeFeed
	Progress     func(int)
	ResumeCursor string
	Pool         string
	Key          string
	Store        *Store
	Areas        map[string]string
	Seen         map[string]bool
	Cursor       string
	Since        string
	NextDelay    time.Duration
	Transport    http.RoundTripper
}

func (d *DMDATA) get(ctx context.Context, raw string) ([]byte, error) {
	timer := time.NewTimer(600 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || (u.Host != "api.dmdata.jp" && u.Host != "data.api.dmdata.jp") {
		return nil, fmt.Errorf("invalid DMDATA endpoint")
	}
	client := &http.Client{Transport: d.Transport, Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, e := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if e != nil {
		return nil, e
	}
	r.SetBasicAuth(d.Key, "")
	res, e := client.Do(r)
	if e != nil {
		return nil, fmt.Errorf("DMDATA connection failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		var body struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(res.Body, 8192)).Decode(&body)
		message := body.Error.Message
		if d.Key != "" {
			for _, secret := range []string{d.Key, base64.StdEncoding.EncodeToString([]byte(d.Key + ":")), url.QueryEscape(d.Key)} {
				message = strings.ReplaceAll(message, secret, "[redacted]")
			}
		}
		if len(message) > 400 {
			message = message[:400]
		}
		return nil, fmt.Errorf("DMDATA HTTP %d: %s", res.StatusCode, message)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, (8<<20)+1))
	if len(b) > 8<<20 {
		return nil, fmt.Errorf("DMDATA response too large")
	}
	return b, e
}

func (d *DMDATA) Poll(ctx context.Context) error {
	if d.Seen == nil {
		d.Seen = map[string]bool{}
	}
	// A bounded recent window avoids downloading historical subscription archives.
	if d.Since == "" {
		// The API's datetime query uses an unzoned timestamp, not RFC3339.
		d.Since = time.Now().UTC().Add(-15*time.Minute).Format("2006-01-02T15:04:05") + "~"
	}
	classification := "telegram.weather"
	if d.Earthquakes != nil {
		classification = "telegram.earthquake"
	}
	q := url.Values{"classification": {classification}, "xmlReport": {"true"}, "formatMode": {"raw"}, "test": {"no"}, "limit": {"100"}, "datetime": {d.Since}}
	cursor := d.Cursor
	if d.ResumeCursor != "" {
		cursor = d.ResumeCursor
	}
	pool := d.Pool
	started := time.Now()
	processed := 0
	var reportError error
	for page := 0; page < 10; page++ {
		if cursor != "" {
			q.Set("cursorToken", cursor)
		}
		b, e := d.get(ctx, "https://api.dmdata.jp/v2/telegram?"+q.Encode())
		if e != nil {
			return e
		}
		var list struct {
			Status   string `json:"status"`
			Next     string `json:"nextToken"`
			Pool     string `json:"nextPooling"`
			Interval int    `json:"nextPoolingInterval"`
			Items    []struct {
				ID     string `json:"id"`
				URL    string `json:"url"`
				Format string `json:"format"`
				XML    struct {
					Control struct {
						Title string `json:"title"`
					} `json:"control"`
				} `json:"xmlReport"`
			} `json:"items"`
		}
		if e = json.Unmarshal(b, &list); e != nil {
			return e
		}
		if list.Status != "ok" {
			return fmt.Errorf("DMDATA rejected request; check subscription and API permissions")
		}
		if pool == "" {
			pool = list.Pool
			d.Pool = pool
		}
		if d.Progress != nil {
			d.Progress(processed)
		}
		d.NextDelay = time.Duration(list.Interval) * time.Millisecond
		for _, item := range list.Items {
			title := item.XML.Control.Title
			supported := strings.Contains(title, "台風解析・予報") || IsTornadoTitle(title) || (strings.Contains(title, "警報") && strings.Contains(title, "注意報"))
			if d.Earthquakes != nil {
				supported = title == "震度速報" || title == "震源に関する情報" || title == "震源・震度に関する情報" || title == "遠地地震に関する情報" || title == LongPeriodTitle
			}
			if item.Format != "xml" || !supported || d.Seen[item.ID] {
				continue
			}
			if time.Since(started) > 10*time.Second {
				d.ResumeCursor = cursor
				return ErrCatchUpPending
			}
			b, e = d.get(ctx, item.URL)
			if e != nil {
				return e
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if d.Earthquakes != nil {
				if title == LongPeriodTitle {
					observation, err := ParseLongPeriodObservation(strings.NewReader(string(b)))
					if err != nil {
						reportError = fmt.Errorf("DMDATA long-period report %s: %w", item.ID, err)
						continue
					}
					d.Earthquakes.ApplyLongPeriod(observation)
					d.Seen[item.ID] = true
					processed++
					continue
				}
				quake, err := ParseEarthquake(strings.NewReader(string(b)))
				if err != nil {
					reportError = fmt.Errorf("DMDATA earthquake report %s: %w", item.ID, err)
					continue
				}
				d.Earthquakes.Apply(quake)
				d.Seen[item.ID] = true
				processed++
				continue
			}
			report, e := Parse(strings.NewReader(string(b)), d.Areas, false)
			if e != nil {
				reportError = fmt.Errorf("DMDATA %s (report %s): %w", title, item.ID, e)
				continue
			}
			d.Store.Apply(report)
			d.Seen[item.ID] = true
			processed++
			if d.Progress != nil {
				d.Progress(processed)
			}
		}
		if list.Next == "" {
			if reportError != nil {
				return reportError
			}
			d.Cursor = pool
			d.ResumeCursor = ""
			d.Pool = ""
			return nil
		}
		cursor = list.Next
		d.ResumeCursor = cursor
	}
	return ErrCatchUpPending
}
