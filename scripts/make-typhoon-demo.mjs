// Synthetic TRAINING report based on the user's layout / announcement example.
import fs from 'node:fs';
const point=(when,type,lat,lon,radius=0)=>`<MeteorologicalInfo><DateTime type="${type}">${when}</DateTime><Item>
<Kind><Property><TyphoonNamePart><Name>KROVANH</Name><NameKana>クロヴァン</NameKana><Number>2624</Number></TyphoonNamePart></Property></Kind>
<Kind><Property><ClassPart><jmx_eb:TyphoonClass>台風(TS)</jmx_eb:TyphoonClass><jmx_eb:AreaClass>大型</jmx_eb:AreaClass><jmx_eb:IntensityClass>強い</jmx_eb:IntensityClass></ClassPart></Property></Kind>
<Kind><Property><CenterPart>${radius?`<ProbabilityCircle><jmx_eb:BasePoint type="中心位置（度）">+${lat}+${lon}/</jmx_eb:BasePoint><jmx_eb:Axes><jmx_eb:Axis><jmx_eb:Radius unit="km">${radius}</jmx_eb:Radius></jmx_eb:Axis></jmx_eb:Axes></ProbabilityCircle>`:`<jmx_eb:Coordinate type="中心位置（度）">+${lat}+${lon}/</jmx_eb:Coordinate>`}<Location>南大東島の西約50km</Location><jmx_eb:Direction type="移動方向">北東</jmx_eb:Direction><jmx_eb:Speed unit="km/h">10</jmx_eb:Speed><jmx_eb:Pressure unit="hPa">970</jmx_eb:Pressure></CenterPart></Property></Kind>
<Kind><Property><WindPart><jmx_eb:WindSpeed type="最大風速" unit="m/s">35</jmx_eb:WindSpeed><jmx_eb:WindSpeed type="最大瞬間風速" unit="m/s">50</jmx_eb:WindSpeed></WindPart>${radius?'':`<WarningAreaPart type="強風域"><jmx_eb:Circle><jmx_eb:Axes><jmx_eb:Axis><jmx_eb:Direction>北</jmx_eb:Direction><jmx_eb:Radius unit="km">350</jmx_eb:Radius></jmx_eb:Axis><jmx_eb:Axis><jmx_eb:Direction>南</jmx_eb:Direction><jmx_eb:Radius unit="km">280</jmx_eb:Radius></jmx_eb:Axis></jmx_eb:Axes></jmx_eb:Circle></WarningAreaPart><WarningAreaPart type="暴風域"><jmx_eb:Circle><jmx_eb:Axes><jmx_eb:Axis><jmx_eb:Direction condition="全域"/><jmx_eb:Radius unit="km">70</jmx_eb:Radius></jmx_eb:Axis></jmx_eb:Axes></jmx_eb:Circle></WarningAreaPart>`}</Property></Kind>
</Item></MeteorologicalInfo>`;
const xml=`<?xml version="1.0" encoding="UTF-8"?><Report xmlns="http://xml.kishou.go.jp/jmaxml1/"><Control><Title>台風解析・予報情報（５日予報）（Ｈ３０）</Title><DateTime>2026-09-06T12:41:00Z</DateTime><Status>訓練</Status><EditorialOffice>DEMO</EditorialOffice></Control><Head><Title>デモ 台風実況・予報</Title><ReportDateTime>2026-09-06T21:41:00+09:00</ReportDateTime><TargetDateTime>2026-09-06T21:00:00+09:00</TargetDateTime><EventID>DEMO-TC2624</EventID><InfoType>発表</InfoType><Headline><Text>これは架空の動作確認用データです。実際の台風情報ではありません。</Text></Headline></Head><Body xmlns:jmx_eb="http://xml.kishou.go.jp/jmaxml1/elementBasis1/"><MeteorologicalInfos type="台風情報">
${point('2026-09-06T09:00:00+09:00','実況',24.0,130.0)}
${point('2026-09-06T15:00:00+09:00','実況',24.8,130.3)}
${point('2026-09-06T21:00:00+09:00','実況',25.8,130.7)}
${point('2026-09-07T09:00:00+09:00','予報 １２時間後',26.7,131.3,70)}
${point('2026-09-07T21:00:00+09:00','予報 ２４時間後',27.9,132.1,110)}
</MeteorologicalInfos></Body></Report>`;
fs.writeFileSync('fixtures/demo/typhoon.xml',xml);
