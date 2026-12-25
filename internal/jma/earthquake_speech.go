package jma

import (
	"fmt"
	"strings"
	"time"
)

// EarthquakeSpeech only speaks values and guidance supplied in this revision.
// In particular, absent tsunami information must never imply no tsunami risk.
func EarthquakeSpeech(q Earthquake) string {
	if q.Cancelled {
		return "地震情報の取消。"
	}
	title := q.Title
	if title == "震源・震度に関する情報" || title == "" {
		title = "地震情報"
	}
	parts := []string{title + "。"}
	if !q.Time.IsZero() {
		parts = append(parts, q.Time.In(time.FixedZone("JST", 9*3600)).Format("15時04分")+"ごろ地震がありました。")
	}
	if q.Title != "震度速報" {
		if q.Place != "" {
			parts = append(parts, "震源地は"+q.Place+"。")
		}
		if q.Depth != nil {
			if *q.Depth == 0 {
				parts = append(parts, "震源の深さはごく浅い。")
			} else {
				parts = append(parts, fmt.Sprintf("震源の深さは%gキロメートル。", *q.Depth))
			}
		}
		if q.Magnitude != "" && q.Magnitude != "NaN" {
			parts = append(parts, "地震の規模を示すマグニチュードは"+q.Magnitude+"と推定されています。")
		}
	}
	seen := map[string]bool{}
	for _, text := range strings.Split(q.Explanation, "\n") {
		text = strings.TrimSpace(text)
		if text != "" && !seen[text] {
			parts = append(parts, text)
			seen[text] = true
		}
	}
	if q.Title != "震源に関する情報" {
		label := func(s string) string { return strings.NewReplacer("-", "弱", "+", "強").Replace(s) }
		if q.MaxIntensity != "" {
			parts = append(parts, "最大震度"+label(q.MaxIntensity)+"を観測しました。")
		}
		appendGroups := func(areas []IntensityArea) {
			for _, intensity := range []string{"7", "6+", "6-", "5+", "5-", "4", "3", "2", "1"} {
				names := []string{}
				used := map[string]bool{}
				for _, a := range areas {
					if a.Intensity == intensity && a.Name != "" && !used[a.Name] {
						names = append(names, a.Name)
						used[a.Name] = true
					}
				}
				if len(names) > 0 {
					parts = append(parts, "震度"+label(intensity)+"を"+strings.Join(names, "、")+"で観測しました。")
				}
			}
		}
		if len(q.Prefectures) > 0 {
			appendGroups(q.Prefectures)
		} else {
			appendGroups(q.Areas)
		}
		if len(q.Cities) > 0 {
			parts = append(parts, "市町村ごとの観測震度です。")
			appendGroups(q.Cities)
		}
	}
	return strings.Join(parts, "\n")
}
