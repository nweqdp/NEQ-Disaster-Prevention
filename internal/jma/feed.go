package jma

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type Poller struct {
	Client *http.Client
	Areas  map[string]string
	Store  *Store
	Seen   map[string]bool
}

// ErrCatchUpPending is normal progress, not a failed JMA update.
var ErrCatchUpPending = errors.New("more feed reports remain")

const feedBatchSize = 100

// Feed-derived URLs are restricted to JMA HTTPS hosts, including redirects.
func Allowed(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && (u.Host == "www.data.jma.go.jp" || u.Host == "www.jma.go.jp" || u.Host == "xml.kishou.go.jp") && u.User == nil
}
func Client() *http.Client {
	return &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || !Allowed(r.URL.String()) {
			return fmt.Errorf("unsafe redirect")
		}
		return nil
	}}
}
func (p *Poller) get(ctx context.Context, raw string) ([]byte, error) {
	if !Allowed(raw) {
		return nil, fmt.Errorf("unsupported JMA URL")
	}
	r, e := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if e != nil {
		return nil, e
	}
	r.Header.Set("User-Agent", "ADM1-JMA-Warning-Map/1.0")
	res, e := p.Client.Do(r)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("JMA HTTP %d", res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, (8<<20)+1))
	if len(b) > 8<<20 {
		return nil, fmt.Errorf("JMA response too large")
	}
	return b, e
}

type entry struct {
	ID      string `xml:"id"`
	Title   string `xml:"title"`
	Updated string `xml:"updated"`
	Author  string `xml:"author>name"`
	Links   []struct {
		Href string `xml:"href,attr"`
	} `xml:"link"`
}

func (p *Poller) Poll(ctx context.Context, feed string) error {
	if p.Seen == nil {
		p.Seen = make(map[string]bool)
	}
	b, e := p.get(ctx, feed)
	if e != nil {
		return e
	}
	var f struct {
		XMLName xml.Name `xml:"feed"`
		Entries []entry  `xml:"entry"`
	}
	if e = xml.Unmarshal(b, &f); e != nil {
		return e
	}
	sort.Slice(f.Entries, func(i, j int) bool { return f.Entries[i].Updated > f.Entries[j].Updated })
	// All unseen relevant entries are applied by report time; out-of-order delivery is safe.
	count := 0
	for _, v := range f.Entries {
		if !(strings.Contains(v.Title, "警報") && strings.Contains(v.Title, "注意報")) && !strings.Contains(v.Title, "台風解析・予報") && !IsTornadoTitle(v.Title) {
			continue
		}
		raw := v.ID
		for _, l := range v.Links {
			if strings.HasSuffix(l.Href, ".xml") {
				raw = l.Href
				break
			}
		}
		if p.Seen[raw] {
			continue
		}
		count++
		if count > feedBatchSize {
			return ErrCatchUpPending
		}
		b, e = p.get(ctx, raw)
		if e != nil {
			return e
		}
		r, err := Parse(strings.NewReader(string(b)), p.Areas, false)
		if err != nil {
			if strings.Contains(err.Error(), "non-operational") {
				p.Seen[raw] = true
				continue
			}
			return fmt.Errorf("%s: %w", v.Title, err)
		}
		p.Store.Apply(r)
		p.Seen[raw] = true
	}
	// Bound memory while retaining all IDs in the current feed.
	if len(p.Seen) > 10000 {
		next := map[string]bool{}
		for _, v := range f.Entries {
			if p.Seen[v.ID] {
				next[v.ID] = true
			}
			for _, l := range v.Links {
				if p.Seen[l.Href] {
					next[l.Href] = true
				}
			}
		}
		p.Seen = next
	}
	return nil
}
