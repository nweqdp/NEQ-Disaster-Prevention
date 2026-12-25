// Package jma decodes JMA reports using namespace-independent XML local names.
package jma

import (
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

type Node struct {
	XMLName  xml.Name
	Attr     []xml.Attr `xml:",any,attr"`
	Text     string     `xml:",chardata"`
	Children []Node     `xml:",any"`
}

func (n Node) Child(name string) Node {
	for _, c := range n.Children {
		if c.XMLName.Local == name {
			return c
		}
	}
	return Node{}
}
func (n Node) Value(name string) string { return strings.TrimSpace(n.Child(name).Text) }
func (n Node) Attribute(name string) string {
	for _, a := range n.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
func (n Node) Find(name string) []Node {
	var r []Node
	for _, c := range n.Children {
		if c.XMLName.Local == name {
			r = append(r, c)
		}
		r = append(r, c.Find(name)...)
	}
	return r
}

type Alert struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	AreaCode string `json:"areaCode"`
	Area     string `json:"area"`
	ISO      string `json:"iso"`
	Severity int    `json:"severity"`
	Level    int    `json:"level,omitempty"`
}
type Typhoon struct {
	Issued     string         `json:"issued"`
	Number     string         `json:"number"`
	NameKana   string         `json:"nameKana"`
	Position   *[2]float64    `json:"position"`
	Gust       string         `json:"gust"`
	Direction  string         `json:"direction"`
	Speed      string         `json:"speed"`
	Scale      string         `json:"scale"`
	Intensity  string         `json:"intensity"`
	Forecast   []TyphoonPoint `json:"forecast"`
	History    []TyphoonPoint `json:"history"`
	WindAreas  []WindArea     `json:"windAreas"`
	Speech     string         `json:"speech"`
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Time       string         `json:"time"`
	Location   string         `json:"location"`
	Pressure   string         `json:"pressure"`
	Wind       string         `json:"wind"`
	Coordinate string         `json:"coordinate"`
	Class      string         `json:"class"`
}
type Report struct {
	Key        string    `json:"key"`
	Title      string    `json:"title"`
	Time       time.Time `json:"time"`
	Issued     time.Time `json:"issued"`
	Headline   string    `json:"headline"`
	Alerts     []Alert   `json:"alerts"`
	Covered    []string  `json:"covered"`
	Typhoon    *Typhoon  `json:"typhoon,omitempty"`
	Cancelled  bool      `json:"cancelled"`
	Unknown    []string  `json:"unknown"`
	Downgraded []string  `json:"-"`
	AreaCodes  []string  `json:"areaCodes,omitempty"`
	ValidUntil time.Time `json:"validUntil,omitempty"`
}

func (r Report) IsTornado() bool { return strings.HasSuffix(r.Key, "|tornado") }

// Tornado notices have used more than one official title.  Treat both the
// established notice and the current disaster-prevention bulletin titles as
// the same alert family.
func IsTornadoTitle(title string) bool {
	return strings.Contains(title, "竜巻注意情報") || strings.Contains(title, "竜巻目撃") || strings.Contains(title, "気象防災速報（竜巻")
}

// National aggregate bulletins are current-state snapshots. JMA deliberately
// omits their headline text; regional bulletins carry the announcements.
func (r Report) IsAggregate() bool {
	return strings.Contains(r.Key, "集約通報") || strings.Contains(r.Title, "集約")
}

// Severity is display priority, not an evacuation level. Explicit R06 levels
// are retained separately; legacy warnings never receive an invented level.
func Severity(name string) (int, int) {
	for i, d := range []string{"２", "３", "４", "５"} {
		level := i + 2
		if strings.Contains(name, "レベル"+d) || strings.Contains(name, fmt.Sprint("レベル", level)) {
			return level - 1, level
		}
	}
	if strings.Contains(name, "特別警報") {
		return 4, 0
	}
	if strings.Contains(name, "危険警報") {
		return 3, 0
	}
	if strings.Contains(name, "警報") {
		return 2, 0
	}
	if strings.Contains(name, "注意報") {
		return 1, 0
	}
	return 0, 0
}

func Parse(r io.Reader, areas map[string]string, allowTest bool) (Report, error) {
	var root Node
	if err := xml.NewDecoder(io.LimitReader(r, 8<<20)).Decode(&root); err != nil {
		return Report{}, fmt.Errorf("decode XML: %w", err)
	}
	if root.XMLName.Local != "Report" {
		return Report{}, fmt.Errorf("expected JMA Report")
	}
	c, h := root.Child("Control"), root.Child("Head")
	if c.Value("Status") != "通常" && !allowTest {
		return Report{}, fmt.Errorf("non-operational report rejected: %s", c.Value("Status"))
	}
	t, err := time.Parse(time.RFC3339, h.Value("ReportDateTime"))
	if err != nil {
		return Report{}, fmt.Errorf("invalid report time: %w", err)
	}
	issued, err := time.Parse(time.RFC3339, c.Value("DateTime"))
	if err != nil {
		return Report{}, fmt.Errorf("invalid issue time: %w", err)
	}
	title := c.Value("Title")
	family := title
	if title == "気象特別警報・警報・注意報" || title == "気象警報・注意報（H27）" {
		family = "legacy-warnings"
	}
	p := Report{Key: c.Value("EditorialOffice") + "|" + family, Title: h.Value("Title"), Time: t, Issued: issued, Headline: h.Child("Headline").Value("Text"), Cancelled: h.Value("InfoType") == "取消", Alerts: []Alert{}, Covered: []string{}, Unknown: []string{}}
	if strings.Contains(title, "台風解析・予報") {
		p.Key = "typhoon|" + h.Value("EventID")
		if h.Value("EventID") == "" {
			return p, fmt.Errorf("missing typhoon event ID")
		}
		ty := ParseTyphoon(root)
		p.Typhoon = &ty
		return p, nil
	}
	if IsTornadoTitle(title) {
		p.Key = c.Value("EditorialOffice") + "|tornado"
		p.Title = "竜巻注意情報"
		p.ValidUntil, _ = time.Parse(time.RFC3339, h.Value("ValidDateTime"))
		// Prefer the most detailed tornado area list, just as warning reports do.
		var chosen Node
		best := 0
		for _, n := range h.Child("Headline").Find("Information") {
			typ := n.Attribute("type")
			if !strings.Contains(typ, "竜巻") {
				continue
			}
			rank := 1
			if strings.Contains(typ, "一次細分") {
				rank = 2
			}
			if strings.Contains(typ, "市町村") {
				rank = 3
			}
			if rank > best {
				chosen, best = n, rank
			}
		}
		if best == 0 && !p.Cancelled {
			return p, fmt.Errorf("no supported tornado area summary")
		}
		covered := map[string]bool{}
		seen := map[string]bool{}
		for _, item := range chosen.Children {
			if item.XMLName.Local != "Item" {
				continue
			}
			for _, a := range item.Find("Area") {
				code := a.Value("Code")
				iso, ok := areas[code]
				if !ok {
					p.Unknown = append(p.Unknown, code+" "+a.Value("Name"))
					continue
				}
				covered[iso] = true
				p.AreaCodes = append(p.AreaCodes, code)
				id := code + "|tornado"
				if seen[id] {
					continue
				}
				seen[id] = true
				p.Alerts = append(p.Alerts, Alert{Code: "tornado", Name: "竜巻注意情報", AreaCode: code, Area: a.Value("Name"), ISO: iso})
			}
		}
		for iso := range covered {
			p.Covered = append(p.Covered, iso)
		}
		sort.Strings(p.Covered)
		return p, nil
	}
	if !strings.Contains(title, "警報") || !strings.Contains(title, "注意報") {
		return p, fmt.Errorf("unsupported report: %s", title)
	}
	// R06 supplementary guidance is outside Head/Headline. Preserve the official
	// paragraphs for both the details panel and Bouyomi speech, without repeating
	// identical text or collecting unrelated nested area descriptions.
	parts := []string{}
	seenText := map[string]bool{}
	addText := func(text string) {
		text = strings.TrimSpace(text)
		if text != "" && !seenText[text] {
			parts = append(parts, text)
			seenText[text] = true
		}
	}
	addText(p.Headline)
	for _, comment := range root.Child("Body").Children {
		if comment.XMLName.Local == "Comment" {
			for _, text := range comment.Children {
				if text.XMLName.Local == "Text" {
					addText(text.Text)
				}
			}
		}
	}
	p.Headline = strings.Join(parts, "\n")
	// Headline is a full current-state summary. Pick one granularity only.
	var chosen Node
	best := 0
	for _, n := range h.Child("Headline").Find("Information") {
		typ := n.Attribute("type")
		rank := 0
		if strings.Contains(typ, "府県予報区") {
			rank = 1
		}
		if strings.Contains(typ, "一次細分") {
			rank = 2
		}
		if strings.Contains(typ, "市町村等をまとめた") {
			rank = 3
		}
		if strings.Contains(typ, "（市町村等）") {
			rank = 4
		}
		if rank > best {
			chosen = n
			best = rank
		}
	}
	if best == 0 {
		for _, n := range root.Child("Body").Find("Warning") {
			if strings.Contains(n.Attribute("type"), "市町村") {
				chosen = n
				best = 1
				break
			}
		}
	}
	if best == 0 && !p.Cancelled {
		return p, fmt.Errorf("no supported warning area summary")
	}
	seen := map[string]bool{}
	covered := map[string]bool{}
	for _, item := range chosen.Children {
		if item.XMLName.Local != "Item" {
			continue
		}
		aa := item.Find("Area")
		for _, a := range aa {
			code := a.Value("Code")
			iso, ok := areas[code]
			if !ok {
				p.Unknown = append(p.Unknown, code+" "+a.Value("Name"))
				continue
			}
			covered[iso] = true
			p.AreaCodes = append(p.AreaCodes, code)
			for _, k := range item.Children {
				if k.XMLName.Local != "Kind" {
					continue
				}
				status := k.Value("Status")
				if strings.Contains(status, "解除") || strings.Contains(status, "発表警報・注意報はなし") || k.Value("Code") == "00" {
					continue
				}
				sev, lev := Severity(k.Value("Name"))
				if sev == 0 {
					if k.Value("Name") != "" {
						p.Unknown = append(p.Unknown, "warning: "+k.Value("Name"))
					}
					continue
				}
				id := code + "|" + k.Value("Code")
				if seen[id] {
					continue
				}
				seen[id] = true
				p.Alerts = append(p.Alerts, Alert{k.Value("Code"), k.Value("Name"), code, a.Value("Name"), iso, sev, lev})
			}
		}
	}
	for iso := range covered {
		p.Covered = append(p.Covered, iso)
	}
	return p, nil
}
