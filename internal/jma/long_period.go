package jma

import (
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

const LongPeriodTitle = "長周期地震動に関する観測情報"

type LongPeriodArea struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Class string `json:"class"`
}

type LongPeriodObservation struct {
	ID          string           `json:"id"`
	Revision    string           `json:"revision"`
	Issued      time.Time        `json:"issued"`
	Time        time.Time        `json:"time"`
	Place       string           `json:"place"`
	MaxClass    string           `json:"maxClass"`
	Areas       []LongPeriodArea `json:"areas"`
	Prefectures []LongPeriodArea `json:"prefectures"`
	Stations    []LongPeriodArea `json:"stations"`
	Headline    string           `json:"headline"`
	Cancelled   bool             `json:"cancelled"`
}

func ParseLongPeriodObservation(reader io.Reader) (LongPeriodObservation, error) {
	var root Node
	if err := xml.NewDecoder(io.LimitReader(reader, 8<<20)).Decode(&root); err != nil {
		return LongPeriodObservation{}, err
	}
	c, h, b := root.Child("Control"), root.Child("Head"), root.Child("Body")
	o := LongPeriodObservation{ID: h.Value("EventID"), Cancelled: h.Value("InfoType") == "取消"}
	if c.Value("Status") != "通常" {
		return o, errNonOperationalQuake
	}
	if c.Value("Title") != LongPeriodTitle {
		return o, fmt.Errorf("unsupported long-period ground-motion report")
	}
	var err error
	o.Issued, err = time.Parse(time.RFC3339, c.Value("DateTime"))
	if err != nil {
		return o, fmt.Errorf("invalid long-period issue time: %w", err)
	}
	if o.ID == "" {
		return o, fmt.Errorf("missing long-period event ID")
	}
	o.Revision = o.ID + ":" + o.Issued.Format(time.RFC3339Nano) + ":" + h.Value("Serial")
	o.Headline = h.Child("Headline").Value("Text")
	eq := b.Child("Earthquake")
	o.Time, _ = time.Parse(time.RFC3339, eq.Value("OriginTime"))
	o.Place = eq.Child("Hypocenter").Child("Area").Value("Name")
	ob := b.Child("Intensity").Child("Observation")
	o.MaxClass = ob.Value("MaxLgInt")
	valid := func(class string) bool { return class == "1" || class == "2" || class == "3" || class == "4" }
	for _, n := range ob.Find("Pref") {
		if class := n.Value("MaxLgInt"); valid(class) {
			o.Prefectures = append(o.Prefectures, LongPeriodArea{n.Value("Code"), n.Value("Name"), class})
		}
	}
	for _, n := range ob.Find("Area") {
		if class := n.Value("MaxLgInt"); valid(class) {
			o.Areas = append(o.Areas, LongPeriodArea{n.Value("Code"), n.Value("Name"), class})
		}
	}
	for _, n := range ob.Find("IntensityStation") {
		if class := n.Value("LgInt"); valid(class) {
			o.Stations = append(o.Stations, LongPeriodArea{n.Value("Code"), n.Value("Name"), class})
		}
	}
	if !o.Cancelled && len(o.Areas) == 0 && len(o.Prefectures) == 0 && len(o.Stations) == 0 {
		return o, fmt.Errorf("long-period report has no class 1-4 observations")
	}
	return o, nil
}

func LongPeriodSpeech(o LongPeriodObservation) string {
	if o.Cancelled {
		return "ちょうしゅうきじしんどう観測情報の取消。"
	}
	parts := []string{"ちょうしゅうきじしんどう観測情報。"}
	if !o.Time.IsZero() {
		parts = append(parts, o.Time.In(time.FixedZone("JST", 9*3600)).Format("15時04分")+"ごろ、ちょうしゅうきじしんどうが観測されました。")
	}
	groups := map[string][]string{}
	source := o.Areas
	if len(source) == 0 {
		source = o.Prefectures
	}
	for _, area := range source {
		groups[area.Class] = append(groups[area.Class], area.Name)
	}
	for _, class := range []string{"4", "3", "2", "1"} {
		if len(groups[class]) > 0 {
			sort.Strings(groups[class])
			parts = append(parts, strings.Join(groups[class], "、")+"で、ちょうしゅうきじしんどう階級"+class+"を観測しました。")
		}
	}
	return strings.Join(parts, "")
}
