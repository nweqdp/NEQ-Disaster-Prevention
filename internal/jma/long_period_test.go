package jma

import (
	"strings"
	"testing"
)

const longPeriodSample = `<Report xmlns:jmx_seis="urn:test"><Control><Title>長周期地震動に関する観測情報</Title><DateTime>2026-09-17T09:36:00+09:00</DateTime><Status>通常</Status></Control><Head><EventID>20260917183300</EventID><InfoType>発表</InfoType><Serial>1</Serial><Headline><Text>長周期地震動階級４を観測した地域があります。</Text></Headline></Head><Body><Earthquake><OriginTime>2026-09-17T18:33:00+09:00</OriginTime><Hypocenter><Area><Name>三陸沖</Name></Area></Hypocenter></Earthquake><Intensity><Observation><MaxLgInt>4</MaxLgInt><Pref><Name>宮城県</Name><Code>04</Code><MaxLgInt>4</MaxLgInt><Area><Name>宮城県北部</Name><Code>220</Code><MaxLgInt>4</MaxLgInt><IntensityStation><Name>登米市中田町</Name><Code>0421200</Code><LgInt>4</LgInt></IntensityStation></Area></Pref><Pref><Name>岩手県</Name><Code>03</Code><MaxLgInt>2</MaxLgInt><Area><Name>岩手県内陸南部</Name><Code>213</Code><MaxLgInt>2</MaxLgInt></Area></Pref></Observation></Intensity></Body></Report>`

func TestParseLongPeriodObservationAndSpeech(t *testing.T) {
	o, err := ParseLongPeriodObservation(strings.NewReader(longPeriodSample))
	if err != nil {
		t.Fatal(err)
	}
	if o.ID != "20260917183300" || o.MaxClass != "4" || len(o.Areas) != 2 || len(o.Stations) != 1 {
		t.Fatalf("unexpected observation: %+v", o)
	}
	speech := LongPeriodSpeech(o)
	for _, want := range []string{"18時33分ごろ", "ちょうしゅうきじしんどうが観測されました", "宮城県北部で、ちょうしゅうきじしんどう階級4を観測しました"} {
		if !strings.Contains(speech, want) {
			t.Fatalf("speech %q missing %q", speech, want)
		}
	}
}

func TestLongPeriodFeedRejectsDuplicate(t *testing.T) {
	o, _ := ParseLongPeriodObservation(strings.NewReader(longPeriodSample))
	f := NewEarthquakeFeed()
	updates := 0
	f.OnLongPeriodUpdate = func(LongPeriodObservation) { updates++ }
	if !f.ApplyLongPeriod(o) || f.ApplyLongPeriod(o) || updates != 1 {
		t.Fatalf("updates=%d", updates)
	}
}
