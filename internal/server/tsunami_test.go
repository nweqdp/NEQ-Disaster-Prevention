package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type tsunamiTransport func(*http.Request) (*http.Response, error)

func (f tsunamiTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestParseTsunamiLevelsAndObservation(t *testing.T) {
	xml := `<Report><Control><Status>通常</Status><Title>津波警報・注意報・予報</Title></Control><Head><ReportDateTime>2026-09-16T09:00:00+09:00</ReportDateTime><Title>津波情報</Title><InfoType>発表</InfoType></Head><Body><Item><Area><Name>岩手県</Name><Code>210</Code></Area><Kind><Name>大津波警報</Name></Kind><FirstHeight><ArrivalTime>2026-09-16T09:10:00+09:00</ArrivalTime></FirstHeight><MaxHeight><TsunamiHeight>3m</TsunamiHeight></MaxHeight></Item><Item><Area><Name>小笠原諸島</Name><Code>321</Code></Area><Kind><Name>津波予報</Name></Kind></Item><Station><Name>宮古</Name><Code>001</Code><MaxHeight><DateTime>2026-09-16T09:12:00+09:00</DateTime><TsunamiHeight>1.2m</TsunamiHeight></MaxHeight></Station></Body></Report>`
	s, e := parseTsunami(strings.NewReader(xml))
	if e != nil {
		t.Fatal(e)
	}
	if !s.Active || len(s.Areas) != 2 || s.Areas[0].Kind != "大津波警報" || s.Areas[1].Kind != "海面変動" {
		t.Fatalf("areas=%+v", s.Areas)
	}
	if len(s.Observations) != 1 || s.Observations[0].Name != "宮古" || s.Observations[0].Height != "1.2m" {
		t.Fatalf("observations=%+v", s.Observations)
	}
}

func TestTsunamiEmptyResponseUsesArrays(t *testing.T) {
	mux := http.NewServeMux()
	registerTsunami(context.Background(), mux, "demo", nil, func() (string, string) { return "jma", "" })
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/tsunami", nil))
	var state struct {
		Areas        []tsunamiArea        `json:"areas"`
		Observations []tsunamiObservation `json:"observations"`
		Source       string               `json:"source"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.Areas == nil || state.Observations == nil || state.Source != "P2PQuake" {
		t.Fatalf("invalid empty state: %+v", state)
	}
}

func TestDMDATATsunamiForecastDelivery(t *testing.T) {
	report := `<Report><Control><Status>通常</Status><Title>津波警報・注意報・予報</Title></Control><Head><ReportDateTime>2026-09-30T10:00:00+09:00</ReportDateTime><Title>津波警報・注意報・予報</Title><InfoType>発表</InfoType><Serial>2</Serial></Head><Body><Item><Area><Name>岩手県</Name><Code>210</Code></Area><Kind><Name>大津波警報</Name></Kind><FirstHeight><ArrivalTime>2026-09-30T10:10:00+09:00</ArrivalTime></FirstHeight><MaxHeight><TsunamiHeight>3m</TsunamiHeight></MaxHeight></Item></Body></Report>`
	client := &http.Client{Transport: tsunamiTransport(func(r *http.Request) (*http.Response, error) {
		body := report
		if r.URL.Host == "api.dmdata.jp" {
			if r.URL.Query().Get("type") != "VTSE41,VTSE51,VTSE52" {
				t.Fatalf("type=%q", r.URL.Query().Get("type"))
			}
			if !strings.HasPrefix(r.Header.Get("Authorization"), "Basic ") {
				t.Fatal("missing authorization")
			}
			body = `{"status":"ok","nextPooling":"pool-1","items":[{"id":"tsunami-1","url":"https://data.api.dmdata.jp/tsunami-1","format":"xml","head":{"type":"VTSE41"}}]}`
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	seen := map[string]bool{}
	cursor := ""
	reports, err := pollDMDATATsunami(context.Background(), client, "test-key", seen, &cursor)
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 || reports[0].Source != "DMDATA" || reports[0].Areas[0].Kind != "大津波警報" || cursor != "pool-1" {
		t.Fatalf("reports=%+v cursor=%q", reports, cursor)
	}
}

func TestTsunamiTransitionSounds(t *testing.T) {
	major := tsunamiState{Active: true, Areas: []tsunamiArea{{Kind: "大津波警報"}}}
	advisory := tsunamiState{Active: true, Areas: []tsunamiArea{{Kind: "津波注意報"}}}
	if got := tsunamiSound(tsunamiState{}, major); got != "tsunami-major" {
		t.Fatal(got)
	}
	if got := tsunamiSound(major, advisory); got != "tsunami-downgrade" {
		t.Fatal(got)
	}
	if got := tsunamiSound(advisory, tsunamiState{Active: false}); got != "tsunami-lifted" {
		t.Fatal(got)
	}
}

func TestParseTsunamiEmptyForecastClearsSeaLevelChange(t *testing.T) {
	xml := `<Report><Control><Status>通常</Status><Title>津波警報・注意報・予報</Title></Control><Head><ReportDateTime>2026-09-30T15:00:00+09:00</ReportDateTime><Title>津波警報・注意報・予報</Title><InfoType>発表</InfoType><Serial>3</Serial></Head><Body><Item><Area><Name>小笠原諸島</Name><Code>321</Code></Area><Kind><Name>津波予報</Name><Status>解除</Status></Kind></Item></Body></Report>`
	s, err := parseTsunami(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	if s.Active || len(s.Areas) != 0 {
		t.Fatalf("active=%v areas=%+v", s.Active, s.Areas)
	}
}

func TestOldSeaLevelForecastRemainsUntilExplicitLifting(t *testing.T) {
	xml := `<Report><Control><Status>通常</Status><Title>津波警報・注意報・予報</Title></Control><Head><ReportDateTime>2026-10-10T03:37:00+09:00</ReportDateTime><Title>津波警報・注意報・予報</Title><InfoType>発表</InfoType></Head><Body><Item><Area><Name>岩手県</Name><Code>210</Code></Area><Kind><Name>津波予報</Name></Kind></Item></Body></Report>`
	forecast, err := parseTsunami(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	state := mergeTsunami(tsunamiState{}, forecast)
	if !state.Active || len(state.Areas) != 1 || strings.Contains(state.Revision, "expired") {
		t.Fatalf("active forecast incorrectly cleared: %+v", state)
	}
	observation := tsunamiState{Active: true, Observations: []tsunamiObservation{{Name: "宮古", Height: "0.1m"}}}
	state = mergeTsunami(state, observation)
	if !state.Active || len(state.Areas) != 1 {
		t.Fatal("observation cleared forecast")
	}
	lifted, err := parseTsunami(strings.NewReader(strings.Replace(xml, "<Name>津波予報</Name>", "<Name>津波予報</Name><Status>解除</Status>", 1)))
	if err != nil {
		t.Fatal(err)
	}
	state = mergeTsunami(state, lifted)
	if state.Active || len(state.Areas) != 0 {
		t.Fatal("explicit lifting did not clear forecast")
	}
}
func TestTsunamiSpeechIsNaturalJapanese(t *testing.T) {
	s := tsunamiState{Areas: []tsunamiArea{{Name: "岩手県", Kind: "大津波警報", Arrival: "2011-03-11T06:00:00Z", Height: "6m"}, {Name: "宮城県", Kind: "大津波警報", Arrival: "2011-03-11T06:00:00Z", Height: "6m"}}}
	got := tsunamiSpeech(s)
	for _, want := range []string{"おおつなみ警報が発表されました。対象地域は、岩手県、宮城県です。", "到達予想時刻は15時00分", "津波の高さは6メートルです"} {
		if !strings.Contains(got, want) {
			t.Fatalf("speech %q missing %q", got, want)
		}
	}
}

func TestTsunamiObservationSpeechOnlyReadsNewResults(t *testing.T) {
	old := tsunamiObservation{Code: "1", Name: "宮古市", Time: "2011-03-11T07:00:00Z", Height: "0.10m"}
	newResult := tsunamiObservation{Code: "2", Name: "石巻市", Time: "2011-03-11T08:00:00Z", Height: "0.19m"}
	got := tsunamiObservationSpeech(tsunamiState{Observations: []tsunamiObservation{old}}, tsunamiState{Observations: []tsunamiObservation{old, newResult}})
	if strings.Contains(got, "宮古市") || !strings.Contains(got, "津波観測情報。17時00分頃、津波が観測されました。石巻市、0.19メートル。") {
		t.Fatal(got)
	}
}
