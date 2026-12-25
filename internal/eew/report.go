package eew

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

type Range struct {
	From string `json:"from"`
	To   string `json:"to"`
}
type Region struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	Intensity  Range  `json:"forecastMaxInt"`
	LongPeriod *Range `json:"forecastMaxLgInt"`
}
type Report struct {
	ID         string      `json:"id"`
	Serial     int         `json:"serial"`
	Origin     *time.Time  `json:"origin"`
	Issued     time.Time   `json:"issued"`
	Source     string      `json:"source"`
	Warning    *bool       `json:"warning"`
	Final      bool        `json:"final"`
	Cancelled  bool        `json:"cancelled"`
	Plum       bool        `json:"plum"`
	Place      string      `json:"place"`
	Position   *[2]float64 `json:"position"`
	Magnitude  *float64    `json:"magnitude"`
	Depth      *float64    `json:"depth"`
	Intensity  Range       `json:"intensity"`
	LongPeriod *Range      `json:"longPeriod"`
	Regions    []Region    `json:"regions"`
}

func number(s *string) *float64 {
	if s == nil {
		return nil
	}
	v, e := strconv.ParseFloat(*s, 64)
	if e != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}
func position(lon, lat *float64) *[2]float64 {
	if lon == nil || lat == nil || *lon < -180 || *lon > 180 || *lat < -90 || *lat > 90 || (*lon == 0 && *lat == 0) {
		return nil
	}
	return &[2]float64{*lon, *lat}
}
func ParseDM(b []byte) (Report, error) {
	var v struct {
		Status, Type, EventID, SerialNo, ReportDateTime string
		Body                                            struct {
			IsLastInfo, IsCanceled bool
			IsWarning              *bool
			Earthquake             struct {
				OriginTime string
				Condition  string
				Hypocenter struct {
					Name       string
					Coordinate struct{ Latitude, Longitude struct{ Value *string } }
					Depth      struct{ Value *string }
				}
				Magnitude struct{ Value *string }
			}
			Intensity struct {
				ForecastMaxInt   Range
				ForecastMaxLgInt *Range
				Regions          []Region
			}
		}
	}
	if e := json.Unmarshal(b, &v); e != nil {
		return Report{}, e
	}
	if v.Status != "通常" || !strings.HasPrefix(v.Type, "緊急地震速報") {
		return Report{}, fmt.Errorf("non-operational EEW")
	}
	serial, e := strconv.Atoi(v.SerialNo)
	if e != nil {
		return Report{}, fmt.Errorf("invalid report number")
	}
	issued, e := time.Parse(time.RFC3339, v.ReportDateTime)
	if e != nil || v.EventID == "" {
		return Report{}, fmt.Errorf("invalid EEW header")
	}
	eq := v.Body.Earthquake
	r := Report{ID: v.EventID, Serial: serial, Issued: issued, Source: "DMDATA", Warning: v.Body.IsWarning, Final: v.Body.IsLastInfo, Cancelled: v.Body.IsCanceled, Plum: eq.Condition == "仮定震源要素", Place: eq.Hypocenter.Name, Intensity: v.Body.Intensity.ForecastMaxInt, LongPeriod: v.Body.Intensity.ForecastMaxLgInt, Regions: v.Body.Intensity.Regions}
	if r.Plum && !r.Cancelled {
		// PLUM reports have no hypocenter-derived warning flag. Classify the
		// EEW level from the predicted maximum intensity instead: 5- or higher
		// is a warning; 4 or lower remains a forecast.
		warning := intensityRank(r.Intensity) >= intensityRanks["5-"]
		r.Warning = &warning
	}
	if !r.Plum && !r.Cancelled {
		if origin, err := time.Parse(time.RFC3339, eq.OriginTime); err == nil {
			r.Origin = &origin
		}
		r.Position = position(number(eq.Hypocenter.Coordinate.Longitude.Value), number(eq.Hypocenter.Coordinate.Latitude.Value))
		r.Magnitude = number(eq.Magnitude.Value)
		r.Depth = number(eq.Hypocenter.Depth.Value)
	}
	if r.Plum {
		r.Place = ""
	}
	if r.Cancelled {
		r.Position = nil
		r.Regions = nil
	}
	return r, nil
}
func ParseWolf(b []byte) (Report, error) {
	var v struct {
		IsWarn                                                       *bool
		EventID, AnnouncedTime, OriginTime, Hypocenter, MaxIntensity string
		Serial                                                       int
		Latitude, Longitude, Magnitude, Magunitude, Depth            *float64
		IsTraining, IsAssumption, IsFinal, IsCancel                  bool
		Issue                                                        struct{ Status string }
		WarnArea                                                     []struct{ Chiiki, Shindo1, Shindo2 string }
	}
	if e := json.Unmarshal(b, &v); e != nil {
		return Report{}, e
	}
	if v.IsTraining || v.EventID == "" || v.Serial < 1 || v.Issue.Status != "通常" {
		return Report{}, fmt.Errorf("non-operational Wolfx EEW")
	}
	issued, e := time.ParseInLocation("2006/01/02 15:04:05", v.AnnouncedTime, time.FixedZone("JST", 9*3600))
	if e != nil {
		issued, e = time.ParseInLocation("2006-01-02 15:04:05", v.AnnouncedTime, time.FixedZone("JST", 9*3600))
	}
	if e != nil {
		return Report{}, e
	}
	normalize := func(s string) string { return strings.NewReplacer("弱", "-", "強", "+", "以上", "over").Replace(s) }
	r := Report{ID: v.EventID, Serial: v.Serial, Issued: issued, Source: "Wolfx", Warning: v.IsWarn, Final: v.IsFinal, Cancelled: v.IsCancel, Plum: v.IsAssumption, Place: v.Hypocenter, Intensity: Range{normalize(v.MaxIntensity), normalize(v.MaxIntensity)}}
	if !r.Plum && !r.Cancelled {
		for _, layout := range []string{"2006/01/02 15:04:05", "2006-01-02 15:04:05", time.RFC3339} {
			if origin, err := time.ParseInLocation(layout, v.OriginTime, time.FixedZone("JST", 9*3600)); err == nil {
				r.Origin = &origin
				break
			}
		}
		r.Position = position(v.Longitude, v.Latitude)
		r.Magnitude = v.Magnitude
		if r.Magnitude == nil {
			r.Magnitude = v.Magunitude
		}
		r.Depth = v.Depth
	} else {
		r.Place = ""
	}
	if !r.Cancelled {
		for _, a := range v.WarnArea {
			r.Regions = append(r.Regions, Region{Name: a.Chiiki, Intensity: Range{normalize(a.Shindo2), normalize(a.Shindo1)}})
		}
	}
	return r, nil
}

var intensityRanks = map[string]int{"0": 0, "unknown": 0, "1": 1, "2": 2, "3": 3, "4": 4, "5-": 5, "5+": 6, "6-": 7, "6+": 8, "7": 9, "over": 10}

func maxIntensity(r Range) string {
	from := strings.TrimSpace(r.From)
	to := strings.TrimSpace(r.To)
	if to == "over" {
		return from
	}
	if strings.HasSuffix(to, "以上") {
		if from != "" {
			return from
		}
		return strings.TrimSuffix(to, "以上")
	}
	if intensityRank(Range{To: to}) > intensityRank(Range{To: from}) {
		return to
	}
	if from != "" && !strings.EqualFold(from, "unknown") {
		return from
	}
	return to
}

func intensityRank(r Range) int {
	value := strings.TrimSpace(r.To)
	if value == "" || strings.EqualFold(value, "unknown") || value == "over" || strings.HasSuffix(value, "以上") {
		value = strings.TrimSpace(r.From)
	}
	value = strings.TrimSuffix(value, "以上")
	value = strings.NewReplacer("５", "5", "６", "6", "弱", "-", "強", "+").Replace(value)
	return intensityRanks[value]
}

func spokenIntensity(value string) string {
	if value == "" || strings.EqualFold(value, "unknown") {
		return "不明"
	}
	return strings.NewReplacer("5-", "5弱", "5+", "5強", "6-", "6弱", "6+", "6強", "over", "7以上").Replace(value)
}

func eewPrefectures(regions []Region) []string {
	prefNames := []string{"北海道", "青森県", "岩手県", "宮城県", "秋田県", "山形県", "福島県", "茨城県", "栃木県", "群馬県", "埼玉県", "千葉県", "東京都", "神奈川県", "新潟県", "富山県", "石川県", "福井県", "山梨県", "長野県", "岐阜県", "静岡県", "愛知県", "三重県", "滋賀県", "京都府", "大阪府", "兵庫県", "奈良県", "和歌山県", "鳥取県", "島根県", "岡山県", "広島県", "山口県", "徳島県", "香川県", "愛媛県", "高知県", "福岡県", "佐賀県", "長崎県", "熊本県", "大分県", "宮崎県", "鹿児島県", "沖縄県"}
	seen := map[string]bool{}
	out := []string{}
	for _, region := range regions {
		for _, pref := range prefNames {
			if strings.Contains(region.Name, pref) && !seen[pref] {
				seen[pref] = true
				out = append(out, pref)
				break
			}
		}
	}
	return out
}

// Speech returns the Japanese EEW text sent to Bouyomi-chan.
func Speech(r Report) string {
	if r.Cancelled {
		return "先ほどの緊急地震速報は取り消されました。"
	}
	place := strings.TrimSpace(r.Place)
	if place == "" {
		if r.Plum {
			place = "PLUM法の対象地域"
		} else {
			place = "震源地不明"
		}
	}
	report := fmt.Sprintf("第%d報。", r.Serial)
	if r.Final {
		report = "最終報。"
	}
	quake := place + "で地震。"
	if r.Final {
		quake = place + "での地震。"
	}
	maximum := maxIntensity(r.Intensity)
	category := ""
	if r.Plum && r.Warning != nil {
		if *r.Warning {
			category = "緊急地震速報、警報。"
		} else {
			category = "緊急地震速報、予報。"
		}
	}
	text := category + report + quake + "推定最大震度" + spokenIntensity(maximum) + "。"
	if intensityRanks[maximum] >= intensityRanks["5-"] {
		prefs := eewPrefectures(r.Regions)
		areas := strings.Join(prefs, "、")
		if areas == "" {
			names := []string{}
			for _, region := range r.Regions {
				if region.Name != "" {
					names = append(names, region.Name)
				}
			}
			areas = strings.Join(names, "、")
		}
		if areas != "" {
			text = "緊急地震速報：" + areas + "、強い揺れに警戒してください。" + text
		}
		if r.LongPeriod != nil {
			value := maxIntensity(*r.LongPeriod)
			if value != "" && value != "unknown" {
				text += "推定最大長周期地震動" + spokenIntensity(value) + "。"
			}
		}
	}
	return text
}
