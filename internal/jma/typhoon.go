package jma

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type WindAxis struct {
	Direction string  `json:"direction"`
	Radius    float64 `json:"radius"`
}
type WindArea struct {
	Type string     `json:"type"`
	Axes []WindAxis `json:"axes"`
}
type TyphoonPoint struct {
	Time      string      `json:"time"`
	Position  *[2]float64 `json:"position"`
	Radius    float64     `json:"radius"`
	Class     string      `json:"class"`
	Pressure  string      `json:"pressure"`
	Wind      string      `json:"wind"`
	Gust      string      `json:"gust"`
	Direction string      `json:"direction"`
	Speed     string      `json:"speed"`
	Location  string      `json:"location"`
}

var coordinatePattern = regexp.MustCompile(`^([+-]\d+(?:\.\d+)?)([+-]\d+(?:\.\d+)?)/$`)

func Position(value string) *[2]float64 {
	m := coordinatePattern.FindStringSubmatch(strings.TrimSpace(value))
	if len(m) != 3 {
		return nil
	}
	lat, _ := strconv.ParseFloat(m[1], 64)
	lon, _ := strconv.ParseFloat(m[2], 64)
	if math.Abs(lat) > 90 || math.Abs(lon) > 180 {
		return nil
	}
	return &[2]float64{lon, lat}
}
func nodeText(n Node) string {
	if s := strings.TrimSpace(n.Text); s != "" {
		return s
	}
	return n.Attribute("condition")
}
func property(n Node, name string) string {
	xs := n.Find(name)
	if len(xs) > 0 {
		return nodeText(xs[0])
	}
	return ""
}
func readPoint(mi Node) TyphoonPoint {
	p := TyphoonPoint{Time: mi.Value("DateTime"), Class: property(mi, "TyphoonClass")}
	for _, c := range mi.Find("CenterPart") {
		p.Location = c.Value("Location")
		for _, n := range append(c.Find("Coordinate"), c.Find("BasePoint")...) {
			if n.Attribute("type") == "中心位置（度）" {
				p.Position = Position(n.Text)
				break
			}
		}
		for _, n := range c.Find("Pressure") {
			if n.Attribute("unit") == "hPa" {
				p.Pressure = nodeText(n)
			}
		}
		for _, n := range c.Find("Direction") {
			if n.Attribute("type") == "移動方向" {
				p.Direction = nodeText(n)
			}
		}
		for _, n := range c.Find("Speed") {
			if n.Attribute("unit") == "km/h" {
				p.Speed = nodeText(n)
			}
		}
		for _, circle := range c.Find("ProbabilityCircle") {
			for _, n := range circle.Find("Radius") {
				if n.Attribute("unit") == "km" {
					p.Radius, _ = strconv.ParseFloat(strings.TrimSpace(n.Text), 64)
				}
			}
		}
	}
	for _, n := range mi.Find("WindSpeed") {
		if n.Attribute("unit") != "m/s" {
			continue
		}
		switch n.Attribute("type") {
		case "最大風速":
			p.Wind = nodeText(n)
		case "最大瞬間風速":
			p.Gust = nodeText(n)
		}
	}
	return p
}
func ParseTyphoon(root Node) Typhoon {
	h := root.Child("Head")
	ty := Typhoon{ID: h.Value("EventID"), Issued: h.Value("ReportDateTime"), Time: h.Value("TargetDateTime"), Forecast: []TyphoonPoint{}, History: []TyphoonPoint{}, WindAreas: []WindArea{}}
	var observed []Node
	for _, mi := range root.Child("Body").Find("MeteorologicalInfo") {
		typ := mi.Child("DateTime").Attribute("type")
		if strings.Contains(typ, "予報") {
			p := readPoint(mi)
			if p.Position != nil {
				ty.Forecast = append(ty.Forecast, p)
			}
		} else if typ == "実況" || typ == "推定" {
			observed = append(observed, mi)
		}
	}
	sort.Slice(observed, func(i, j int) bool {
		a, _ := time.Parse(time.RFC3339, observed[i].Value("DateTime"))
		b, _ := time.Parse(time.RFC3339, observed[j].Value("DateTime"))
		return a.Before(b)
	})
	for i, mi := range observed {
		for _, n := range mi.Find("TyphoonNamePart") {
			if n.Value("Name") != "" {
				ty.Name = n.Value("Name")
			}
			if n.Value("NameKana") != "" {
				ty.NameKana = n.Value("NameKana")
			}
			if n.Value("Number") != "" {
				ty.Number = n.Value("Number")
			}
			if ty.Name == "" {
				ty.Name = n.Value("Remark")
			}
		}
		p := readPoint(mi)
		if i < len(observed)-1 {
			if p.Position != nil {
				ty.History = append(ty.History, p)
			}
			continue
		}
		ty.Time = p.Time
		ty.Position = p.Position
		ty.Class = p.Class
		ty.Pressure = p.Pressure
		ty.Wind = p.Wind
		ty.Gust = p.Gust
		ty.Location = p.Location
		ty.Direction = p.Direction
		ty.Speed = p.Speed
		ty.Scale = property(mi, "AreaClass")
		ty.Intensity = property(mi, "IntensityClass")
		if ty.Position != nil {
			ty.Coordinate = fmt.Sprintf("%+.3f%+.3f/", ty.Position[1], ty.Position[0])
			for _, n := range mi.Find("Coordinate") {
				if n.Attribute("type") == "中心位置（度）" {
					ty.Coordinate = strings.TrimSpace(n.Text)
					break
				}
			}
		}
		for _, part := range mi.Find("WarningAreaPart") {
			area := WindArea{Type: part.Attribute("type"), Axes: []WindAxis{}}
			for _, axis := range part.Find("Axis") {
				d := property(axis, "Direction")
				for _, radius := range axis.Find("Radius") {
					if radius.Attribute("unit") == "km" {
						km, err := strconv.ParseFloat(strings.TrimSpace(radius.Text), 64)
						if err == nil && km > 0 && km < 5000 {
							area.Axes = append(area.Axes, WindAxis{d, km})
						}
					}
				}
			}
			if len(area.Axes) > 0 {
				ty.WindAreas = append(ty.WindAreas, area)
			}
		}
	}
	sort.Slice(ty.Forecast, func(i, j int) bool {
		a, _ := time.Parse(time.RFC3339, ty.Forecast[i].Time)
		b, _ := time.Parse(time.RFC3339, ty.Forecast[j].Time)
		return a.Before(b)
	})
	ty.Speech = TyphoonSpeech(ty)
	return ty
}
func TyphoonTitle(t Typhoon) string {
	n, err := strconv.Atoi(t.Number)
	if err == nil && n > 0 {
		return fmt.Sprintf("台風第%d号", n%100)
	}
	return "熱帯低気圧"
}
func isExtratropical(class string) bool {
	value := strings.ToUpper(strings.TrimSpace(class))
	return strings.Contains(value, "温帯低気圧") || strings.Contains(value, "(EX)")
}
func TyphoonSpeech(t Typhoon) string {
	title := TyphoonTitle(t)
	name := t.NameKana
	if name == "" {
		name = t.Name
	}
	subject := title
	if name != "" {
		subject += "（" + name + "）"
	}
	issued, _ := time.Parse(time.RFC3339, t.Issued)
	if isExtratropical(t.Class) {
		heading := title + "実況・予報"
		if !issued.IsZero() {
			heading += " " + issued.In(time.FixedZone("JST", 9*3600)).Format("2006年01月02日 15:04")
		}
		return heading + "。\n" + subject + "は、温帯低気圧に変わりました。"
	}
	header := title + "実況・予報"
	if !issued.IsZero() {
		header += " " + issued.In(time.FixedZone("JST", 9*3600)).Format("2006年01月02日 15:04")
	}
	location := t.Location
	if location == "" {
		location = "位置情報未受信"
	}
	movement := "移動方向と速度の情報はありません。"
	if strings.Contains(t.Speed, "停滞") {
		movement = "ほとんど停滞しています。"
	} else if t.Direction != "" && t.Direction != "不定" {
		if _, err := strconv.ParseFloat(t.Speed, 64); err == nil {
			movement = "1時間に" + t.Speed + "キロの速さで" + t.Direction + "に進んでいます。"
		} else if t.Speed != "" {
			movement = t.Speed + "、" + t.Direction + "に進んでいます。"
		} else {
			movement = t.Direction + "に進んでいます。移動速度の情報はありません。"
		}
	}
	return header + "。\n" + subject + "は、" + location + "を" + movement
}
func MakeTyphoonAnnouncement(t Typhoon) Announcement {
	bounds := [4]float64{180, 90, -180, -90}
	if t.Position == nil {
		return Announcement{}
	}
	center := t.Position[0]
	include := func(p *[2]float64, r float64) {
		if p == nil {
			return
		}
		x := p[0]
		for x-center > 180 {
			x -= 360
		}
		for x-center < -180 {
			x += 360
		}
		dy := math.Max(r/111.2, .3)
		dx := dy / math.Max(.2, math.Cos(p[1]*math.Pi/180))
		bounds[0] = math.Min(bounds[0], x-dx)
		bounds[1] = math.Min(bounds[1], p[1]-dy)
		bounds[2] = math.Max(bounds[2], x+dx)
		bounds[3] = math.Max(bounds[3], p[1]+dy)
	}
	radius := 100.0
	for _, area := range t.WindAreas {
		for _, axis := range area.Axes {
			radius = math.Max(radius, axis.Radius)
		}
	}
	include(t.Position, radius)
	for _, p := range t.Forecast {
		include(p.Position, p.Radius)
	}
	issued, _ := time.Parse(time.RFC3339, t.Issued)
	return Announcement{ID: "typhoon|" + t.ID + "|" + t.Issued, ISO: "typhoon:" + t.ID, Kind: "typhoon", Name: TyphoonTitle(t), Time: issued, Explanation: t.Speech, Speech: t.Speech, Bounds: bounds, Typhoon: &t, Warnings: []string{}}
}
