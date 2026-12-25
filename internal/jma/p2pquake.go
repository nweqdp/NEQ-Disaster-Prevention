package jma

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const p2pTimeLayout = "2006/01/02 15:04:05"

func p2pTime(raw string) time.Time {
	loc := time.FixedZone("JST", 9*60*60)
	for _, layout := range []string{"2006/01/02 15:04:05.999", p2pTimeLayout} {
		if t, err := time.ParseInLocation(layout, raw, loc); err == nil {
			return t
		}
	}
	return time.Time{}
}

func p2pIntensity(scale int) string {
	switch scale {
	case 10:
		return "1"
	case 20:
		return "2"
	case 30:
		return "3"
	case 40:
		return "4"
	case 45, 46:
		return "5-"
	case 50:
		return "5+"
	case 55:
		return "6-"
	case 60:
		return "6+"
	case 70:
		return "7"
	}
	return ""
}

func p2PClient() *http.Client {
	return &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || r.URL.Scheme != "https" || r.URL.Host != "api.p2pquake.net" {
			return fmt.Errorf("unsafe P2PQuake redirect")
		}
		return nil
	}}
}

// PollP2P loads P2PQuake code 551. P2PQuake does not expose JMA area codes,
// so station/area names remain available while the epicentre drives map focus.
func (f *EarthquakeFeed) PollP2P(ctx context.Context) error {
	// P2PQuake history supports offset pagination and keeps roughly one week
	// available. Fetch that window in small batches at startup so the live
	// update loop stays responsive while the earthquake panel fills in.
	offset := 0
	backfill := !f.p2pBackfilled
	if backfill {
		offset = f.p2pOffset
	}
	const pageSize = 100
	const pagesPerPoll = 1
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	for page := 0; page < pagesPerPoll; page++ {
		if !backfill {
			offset = 0
		}
		endpoint := fmt.Sprintf("https://api.p2pquake.net/v2/history?codes=551&limit=%d&offset=%d", pageSize, offset)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "NEQ-Disaster-Prevention/0.31")
		res, err := p2PClient().Do(req)
		if err != nil {
			return fmt.Errorf("P2PQuake earthquake connection failed: %w", err)
		}
		if res.StatusCode != http.StatusOK {
			res.Body.Close()
			return fmt.Errorf("P2PQuake earthquake HTTP %d", res.StatusCode)
		}
		var rows []struct {
			ID         string                               `json:"id"`
			Code       int                                  `json:"code"`
			Issue      struct{ Time, Type, Correct string } `json:"issue"`
			Earthquake struct {
				Time            string `json:"time"`
				DomesticTsunami string `json:"domesticTsunami"`
				Hypocenter      struct {
					Name                           string `json:"name"`
					Latitude, Longitude, Magnitude float64
					Depth                          int
				} `json:"hypocenter"`
				MaxScale int `json:"maxScale"`
			} `json:"earthquake"`
			Points []struct {
				Pref, Addr string
				IsArea     bool
				Scale      int
			} `json:"points"`
			Comments struct {
				FreeForm string `json:"freeFormComment"`
			} `json:"comments"`
		}
		if err = json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&rows); err != nil {
			return err
		}
		res.Body.Close()
		oldest := time.Time{}
		for i := len(rows) - 1; i >= 0; i-- {
			r := rows[i]
			issued := p2pTime(r.Issue.Time)
			if !issued.IsZero() && (oldest.IsZero() || issued.Before(oldest)) {
				oldest = issued
			}
			if r.Code != 551 || f.Seen[r.ID] {
				continue
			}
			origin := p2pTime(r.Earthquake.Time)
			if issued.IsZero() {
				continue
			}
			title := map[string]string{"ScalePrompt": "震度速報", "Destination": "震源に関する情報", "ScaleAndDestination": "震源・震度に関する情報", "DetailScale": "震源・震度に関する情報", "Foreign": "遠地地震に関する情報"}[r.Issue.Type]
			if title == "" {
				f.Seen[r.ID] = true
				continue
			}
			eventID := origin.Format("20060102150405")
			if eventID == "00010101000000" {
				eventID = r.ID
			}
			explanation := strings.TrimSpace(r.Comments.FreeForm)
			tsunamiText := map[string]string{
				"None":         "この地震による津波の心配はありません。",
				"Checking":     "津波の有無については現在調査中です。今後の情報に警戒してください。",
				"NonEffective": "若干の海面変動が予想されますが、被害の心配はありません。",
				"Watch":        "津波注意報が発表されています。海岸や川の河口から離れてください。",
				"Warning":      "津波警報等が発表されています。海岸や川の河口から離れてください。",
			}[r.Earthquake.DomesticTsunami]
			if tsunamiText != "" && !strings.Contains(explanation, "津波") {
				if explanation != "" {
					explanation += "\n"
				}
				explanation += tsunamiText
			}
			q := Earthquake{ID: eventID, Revision: "p2p:" + r.ID, Title: title, Issued: issued, Time: origin, Place: r.Earthquake.Hypocenter.Name, Magnitude: strconv.FormatFloat(r.Earthquake.Hypocenter.Magnitude, 'f', 1, 64), MaxIntensity: p2pIntensity(r.Earthquake.MaxScale), Explanation: explanation, Areas: []IntensityArea{}, Cities: []IntensityArea{}, Prefectures: []IntensityArea{}}
			if r.Earthquake.Hypocenter.Latitude >= -90 && r.Earthquake.Hypocenter.Latitude <= 90 && r.Earthquake.Hypocenter.Longitude >= -180 && r.Earthquake.Hypocenter.Longitude <= 180 && r.Earthquake.Hypocenter.Latitude != -200 {
				q.Position = &[2]float64{r.Earthquake.Hypocenter.Longitude, r.Earthquake.Hypocenter.Latitude}
				if r.Earthquake.Hypocenter.Depth >= 0 {
					d := float64(r.Earthquake.Hypocenter.Depth)
					q.Depth = &d
				}
			}
			prefs := map[string]string{}
			for _, p := range r.Points {
				v := IntensityArea{Name: p.Addr, Prefecture: p.Pref, Intensity: p2pIntensity(p.Scale)}
				if p.IsArea {
					q.Areas = append(q.Areas, v)
				} else {
					q.Cities = append(q.Cities, v)
				}
				if old, ok := prefs[p.Pref]; !ok || strings.Compare(old, v.Intensity) < 0 {
					prefs[p.Pref] = v.Intensity
				}
			}
			for name, intensity := range prefs {
				q.Prefectures = append(q.Prefectures, IntensityArea{Name: name, Intensity: intensity})
			}
			f.Apply(q)
			f.Seen[r.ID] = true
		}
		if !backfill {
			return nil
		}
		if len(rows) < pageSize || !oldest.IsZero() && oldest.Before(cutoff) {
			f.p2pBackfilled = true
			f.p2pOffset = 0
			return nil
		}
		offset += len(rows)
		f.p2pOffset = offset
	}
	// Continue the initial history load on the next short worker cycle.
	return ErrCatchUpPending
}
