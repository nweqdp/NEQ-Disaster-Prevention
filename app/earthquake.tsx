import {EEWPanel,EEWOverview,eewStillActive,type EEWState} from './eew';
import {ShakingPanel} from './shaking';
import {kmoniHasCurrentDetection,type KmoniState} from './kmoni';
import {useEffect,useState,useRef,type RefObject,type CSSProperties} from 'react';
import type {Map as GLMap} from 'maplibre-gl';
import type {FeatureCollection,Feature,Geometry} from 'geojson';
import type {Language} from './language';
import './earthquake.css';
import {TsunamiPanel,type TsunamiState} from './tsunami';
import {LongPeriodPanel,type LongPeriodObservation} from './long-period';

type Area={code:string;name:string;intensity:string;prefecture?:string};
export type Earthquake={id:string;revision:string;title:string;issued:string;time:string;place:string;magnitude:string;position:[number,number]|null;depth:number|null;maxIntensity:string;areas:Area[];cities:Area[];prefectures?:Area[];explanation:string};
export const intensityColors:Record<string,string>={'1':'#85c5e8','2':'#278aaf','3':'#44ad94','4':'#edc039','5-':'#fb8c19','5+':'#ed4927','6-':'#ce171c','6+':'#ad005b','7':'#690054'};
const intensityOrder=['1','2','3','4','5-','5+','6-','6+','7'] as const;
const label=(s:string)=>s.replace('-','弱').replace('+','強');
type CityBoundaries=FeatureCollection<Geometry,{code:string;name:string}>;
type PrefectureBoundaries=FeatureCollection<Geometry,{shapeISO:string;shapeName:string}>;
let boundaries:Promise<CityBoundaries>|undefined;
function loadBoundaries(){return boundaries??=fetch('/data/earthquake-cities.json').then(async r=>{if(!r.ok)throw Error('Offline city intensity boundaries unavailable');const j=await r.json();if(!Array.isArray(j.features))throw Error('Invalid city intensity boundaries');return j as CityBoundaries})}
let prefectureBoundaries:Promise<PrefectureBoundaries>|undefined;
function loadPrefectureBoundaries(){return prefectureBoundaries??=fetch('/data/JPN.json').then(async r=>{if(!r.ok)throw Error('Offline prefecture boundaries unavailable');const j=await r.json();if(!Array.isArray(j.features))throw Error('Invalid prefecture boundaries');return j as PrefectureBoundaries})}
let areaBoundaries:Promise<CityBoundaries>|undefined;
function loadAreaBoundaries(){return areaBoundaries??=fetch('/data/earthquake.json').then(async r=>{if(!r.ok)throw Error('Offline regional intensity boundaries unavailable');const j=await r.json();if(!Array.isArray(j.features))throw Error('Invalid regional intensity boundaries');return j as CityBoundaries})}
function featureBounds(features:Feature<Geometry>[]):[[number,number],[number,number]]|undefined{let west=180,east=-180,south=90,north=-90;const scan=(v:any):void=>{if(Array.isArray(v)&&typeof v[0]==='number'&&typeof v[1]==='number'){west=Math.min(west,v[0]);east=Math.max(east,v[0]);south=Math.min(south,v[1]);north=Math.max(north,v[1])}else if(Array.isArray(v))for(const child of v)scan(child)};for(const f of features)if('coordinates'in f.geometry)scan(f.geometry.coordinates);if(!Number.isFinite(west)||west>east||south>north)return;const dx=Math.max(.75,east-west),dy=Math.max(.55,north-south);return[[west-dx*.08,south-dy*.08],[east+dx*.08,north+dy*.08]]}
export function useEarthquakeMap(map:RefObject<GLMap|null>,ready:boolean,q:Earthquake|undefined){
 const [error,setError]=useState('');
 useEffect(()=>{
  const m=map.current;if(!ready||!m||!q)return;
  let stopped=false;let marker:import('maplibre-gl').Marker|undefined;let popup:import('maplibre-gl').Popup|undefined;
  const move=(e:import('maplibre-gl').MapMouseEvent)=>{const f=m.queryRenderedFeatures(e.point,{layers:['quake-fill']})[0];if(!f){popup?.remove();return}popup?.setLngLat(e.lngLat).setText(`${f.properties.name} · 震度 ${label(f.properties.intensity)}`).addTo(m)};
  import('maplibre-gl').then(async lib=>{
   if(stopped)return;setError('');
   const cityReports=(q.cities||[]).filter(a=>intensityColors[a.intensity]);
   const prefectureReports=(q.prefectures||[]).filter(a=>intensityColors[a.intensity]);
   const areaReports=(q.areas||[]).filter(a=>intensityColors[a.intensity]);
   const rank=(value:string)=>intensityOrder.indexOf(value as typeof intensityOrder[number]);
   const match=(source:CityBoundaries,reports:Area[],matchNames:boolean)=>{
    const resolved=new Map<string,Area>();
    const add=(code:string,report:Area)=>{const previous=resolved.get(code);if(!previous||rank(report.intensity)>rank(previous.intensity))resolved.set(code,{...report,code})};
    for(const report of reports){let code=report.code||'';if(!code&&matchNames){let best='';for(const feature of source.features){const full=feature.properties.name||'';const local=full.replace(/^.{2,3}[都道府県]/,'').replace(/のうち/g,'');const pref=report.prefecture||'';const samePref=!pref||full.startsWith(pref)||full.startsWith(pref.replace(/[都道府県]$/,''));if(samePref&&local&&local.length>best.length&&report.name.includes(local)){best=local;code=feature.properties.code}}}if(code)add(code,report)}
    return source.features.flatMap(f=>{const a=resolved.get(f.properties.code);return a?[{...f,properties:{...f.properties,...a}}]:[]}) as Feature<Geometry>[];
   };
   let features:Feature<Geometry>[]=[];
   if(cityReports.length)features=match(await loadBoundaries(),cityReports,true);
   if(!features.length&&prefectureReports.length){
    const source=await loadPrefectureBoundaries();
    const intensities=new Map(prefectureReports.map(report=>[`JP-${report.code.padStart(2,'0')}`,report]));
    features=source.features.flatMap(f=>{const report=intensities.get(f.properties.shapeISO);return report?[{...f,properties:{code:report.code,name:report.name,intensity:report.intensity}}]:[]}) as Feature<Geometry>[];
   }
   if(!features.length&&areaReports.length)features=match(await loadAreaBoundaries(),areaReports,false);
   const reports=[...cityReports,...prefectureReports,...areaReports];
   if(reports.length&&!features.length)setError('Reported earthquake intensities could not be matched to the bundled boundaries.');
   m.addSource('quake-intensity',{type:'geojson',data:{type:'FeatureCollection',features}});
   const colors:any=['match',['get','intensity'],...Object.entries(intensityColors).flat(),'#555'];
   const fill={id:'quake-fill',type:'fill' as const,source:'quake-intensity',paint:{'fill-color':colors,'fill-opacity':1}};
   const outline={id:'quake-outline',type:'line' as const,source:'quake-intensity',paint:{'line-color':'#30353c','line-width':.7}};
   if(m.getLayer('borders'))m.addLayer(fill,'borders');else m.addLayer(fill);
   if(m.getLayer('kmoni-dots'))m.addLayer(outline,'kmoni-dots');else m.addLayer(outline);
   const bounds=featureBounds(features);if(bounds){const right=window.innerWidth<700?25:Math.min(window.innerWidth*.46,680)+60;m.fitBounds(bounds,{padding:{left:35,top:70,right,bottom:window.innerWidth<700?window.innerHeight*.46:45},maxZoom:7.2,duration:700})}
   popup=new lib.Popup({closeButton:false,closeOnClick:false});m.on('mousemove',move);
   if(q.position){const el=document.createElement('div');el.className='quake-epicenter';el.textContent='✕';el.title='震央 / Epicenter';marker=new lib.Marker({element:el}).setLngLat(q.position).addTo(m)}
  }).catch(e=>{if(!stopped)setError(e.message)});
  return()=>{stopped=true;marker?.remove();popup?.remove();m.off('mousemove',move);if(m.getLayer('quake-outline'))m.removeLayer('quake-outline');if(m.getLayer('quake-fill'))m.removeLayer('quake-fill');if(m.getSource('quake-intensity'))m.removeSource('quake-intensity');setError('')};
 },[ready,q?.revision]);
 return error;
}
export function EarthquakePanel({language,active,remaining,onClose,mapError,kmoni,shakingEpisode=0,shakingError="",eew,eewActive,eewError,weatherActive,onView,homeViewReset=0,layoutView='home',homeDashboard=false,tsunamiLive,longPeriod,longPeriodError}:{longPeriod?:LongPeriodObservation;longPeriodError?:string;homeViewReset?:number;homeDashboard?:boolean;layoutView?:'home'|'earthquake'|'tsunami'|'weather';weatherActive?:string;onView?:(view:string)=>void;eew?:EEWState;eewActive?:string;eewError?:string;shakingEpisode?:number;shakingError?:string;kmoni?:KmoniState;language:Language;active?:Earthquake;remaining:number;onClose:()=>void;mapError:string;tsunamiLive:TsunamiState}){
 const [tab,setTab]=useState<'weather'|'earthquakes'|'shaking'|'eew'|'tsunami'|'lpgm'>('weather');
 const [displayActive,setDisplayActive]=useState<Earthquake|undefined>(active);
 const [reportClosing,setReportClosing]=useState(false);
 useEffect(()=>{
  if(active){setDisplayActive(active);setReportClosing(false);return}
  if(!displayActive)return;
  setReportClosing(true);
  const timer=setTimeout(()=>{setDisplayActive(undefined);setReportClosing(false)},220);
  return()=>clearTimeout(timer);
 },[active?.revision,active?.id]);
 const startupTab=useRef(true);
 const detecting=!!kmoni&&kmoniHasCurrentDetection(kmoni);
 const layoutViewRef=useRef(layoutView);layoutViewRef.current=layoutView;
 const detectingRef=useRef(detecting);detectingRef.current=detecting;
 const beforeDetection=useRef<typeof tab>('weather');const wasDetecting=useRef(false);
 useEffect(()=>{if(detecting&&!wasDetecting.current){beforeDetection.current=tab;if(!active&&(!eewActive||eewActive==='undefined:undefined'))setTab('shaking')}else if(!detecting&&wasDetecting.current){setTab(current=>current==='shaking'?beforeDetection.current:current)}wasDetecting.current=detecting},[detecting,active?.revision,eewActive]);
 const shownTab=homeDashboard&&tab!=='lpgm'&&tab!=='eew'?'earthquakes':tab;
 useEffect(()=>{if(layoutView==='earthquake')setTab(current=>current==='lpgm'?'lpgm':'earthquakes');else if(layoutView==='tsunami')setTab('tsunami');else if(layoutView==='weather')setTab('weather');else if(detecting)setTab('shaking')},[layoutView,detecting]);
 useEffect(()=>{if(homeViewReset>0)setTab('weather')},[homeViewReset]);
 useEffect(()=>{if(active&&layoutView==='earthquake')setTab('earthquakes')},[active?.id,active?.revision,layoutView]);
 useEffect(()=>{if(weatherActive)setTab('weather')},[weatherActive]);
 useEffect(()=>{onView?.(tab)},[tab]);
 const hadEEW=useRef(false);
 useEffect(()=>{const current=!!eewActive&&eewActive!=='undefined:undefined';if(!startupTab.current){if(current)setTab('eew');else if(hadEEW.current)setTab(v=>v==='eew'?(detecting?'shaking':'earthquakes'):v)}hadEEW.current=current},[eewActive]);
 useEffect(()=>{startupTab.current=false},[]);
 const ja=language==='ja';const [data,setData]=useState<{events:Earthquake[];checked:string;error:string;source?:string}>({events:[],checked:'',error:''});const [error,setError]=useState('');const seenEarthquakeReports=useRef<Set<string>|null>(null);
 const [magnitudeFilter,setMagnitudeFilter]=useState(2.5);
 useEffect(()=>{let stopped=false;const abort=new AbortController();const poll=async()=>{try{const r=await fetch('/api/earthquakes',{signal:abort.signal});if(!r.ok)throw Error('Earthquake service unavailable');const d=await r.json();if(!Array.isArray(d.events))throw Error('Invalid earthquake response');if(!stopped){const signatures=d.events.map((q:Earthquake)=>`${q.id}:${q.revision||q.issued||q.time}`);if(seenEarthquakeReports.current===null)seenEarthquakeReports.current=new Set(signatures);else{const seen=seenEarthquakeReports.current;const hasNewReport=signatures.some((signature:string)=>!seen.has(signature));for(const signature of signatures)seen.add(signature);if(seen.size>1000)seenEarthquakeReports.current=new Set([...seen].slice(-500));if(hasNewReport&&layoutViewRef.current!=='weather'&&!detectingRef.current)setTab('earthquakes')}setData(d);setError('')}}catch(e){if(!stopped)setError((e as Error).message)}};poll();const timer=setInterval(poll,15000);return()=>{stopped=true;abort.abort();clearInterval(timer)}},[]);
 const date=(s:string)=>!s||s.startsWith('0001')?'—':new Intl.DateTimeFormat(ja?'ja-JP':'en-GB',{timeZone:'Asia/Tokyo',month:'short',day:'numeric',hour:'2-digit',minute:'2-digit'}).format(new Date(s))+' JST';
 const open=async(id:string)=>{try{const r=await fetch('/api/earthquake-focus',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id})});if(!r.ok)throw Error(await r.text());setError('')}catch(e){setError((e as Error).message)}};
 const provider=data.source?.toLowerCase()==='p2pquake'?'P2PQuake':data.source==='dmdata'?'DMDATA · JMA':'JMA';
 const activeEEW=eewStillActive(eew?.reports[0]);const tabs=(layoutView==='earthquake'||homeDashboard)?<div className="quake-tabs quake-subtabs" role="tablist"><button role="tab" aria-selected={shownTab==='earthquakes'} onClick={()=>setTab('earthquakes')}>{ja?'地震情報':'Earthquake information'}</button><button role="tab" aria-selected={shownTab==='lpgm'} onClick={()=>setTab('lpgm')}>{ja?'長周期地震動':'LPGM'}</button></div>:null;
 const report=active||displayActive;
 const dismissReport=()=>{if(reportClosing)return;setReportClosing(true);setTimeout(()=>{setTab('weather');onView?.('weather');onClose()},220)};
 // Home owns the monitor and weather panels; report browsing belongs to Quake.
 // Keep only the EEW summary available over Home while its alert is active.
 if(layoutView==='home'&&!homeDashboard&&shownTab!=='eew')return null;
 if(layoutView==='weather')return null;
 if(layoutView==='tsunami')return <aside className="quake-list">
  <TsunamiPanel ja={ja} live={tsunamiLive} simulate={false}/>
 </aside>;
 if(report&&tab==='earthquakes')return <aside key={report.revision||report.id} className={`quake-details pgr-report-card${reportClosing?' is-closing':''}`} aria-label={ja?'地震情報':'Earthquake details'}>
  <div className="pgr-report-content">
  {tabs}<div className="quake-report-pills"><span>{ja?'速報':'PRELIMINARY'}</span><span>{ja?'地震情報':'EARTHQUAKE INFORMATION'}</span><span>{provider}</span></div><div className="quake-heading"><span>{ja?'地震・震度情報（速報）':'EARTHQUAKE · PRELIMINARY REPORT'}</span><span>{remaining}s</span></div>
  <h1>{report.place|| (ja?'震源調査中':'Location pending')}</h1>
  <p>{date(report.time)}</p>
  <div className="quake-metrics"><div><small>{ja?'マグニチュード':'Magnitude'}</small><strong>M {report.magnitude||'—'}</strong></div><div><small>{ja?'最大震度':'Maximum intensity'}</small><strong style={{color:intensityColors[report.maxIntensity]}}>{label(report.maxIntensity)||'—'}</strong></div><div><small>{ja?'深さ':'Depth'}</small><strong>{report.depth==null?'—':`${report.depth} km`}</strong></div></div>
  <p className="quake-explanation">{report.explanation}</p>
  <small>{ja?'発表':'Issued'} {date(report.issued)}</small>
  <h3>{ja?'観測震度':'Observed JMA intensity'}</h3>
  <div className="quake-legend">{intensityOrder.map(i=><span key={i}><i style={{background:intensityColors[i]}}/>{label(i)}</span>)}</div>
  <p className="quake-note">{ja?'色はこの報告で確認された最大震度です。色のない地域は、この報告に震度データがありません。':'Colors show the maximum observed intensity in this report. Uncolored areas have no intensity data in this report.'}</p>
  {!(report.cities||[]).length&&<p className="quake-note">{ja?'市町村情報未発表：都道府県の震度を表示':'Municipal observations pending: showing prefecture-level intensity.'}</p>}
  {(mapError||error)&&<p role="alert">{mapError||error}</p>}
  <div className="quake-areas">{((report.cities||[]).length?(report.cities||[]):(report.prefectures||[]).length?(report.prefectures||[]):(report.areas||[])).map(a=><div key={a.code}><span>{a.name}</span><b style={{color:intensityColors[a.intensity]}}>{label(a.intensity)}</b></div>)}</div>
  <button onClick={dismissReport}>{ja?'気象警報の地図に戻る':'Return to weather map'}</button>
  <p className="quake-note"><a href="https://www.data.jma.go.jp/developer/gis.html" target="_blank" rel="noreferrer">{ja?'震度・境界データ：気象庁（簡略化）':'Intensity and boundaries: JMA (simplified)'}</a></p>
  </div>
 </aside>;
 if(shownTab==='eew'&&eew)return <>
  <aside className="quake-list eew-overview" aria-label={ja?'緊急地震速報の概要':'Earthquake early warning overview'}>{tabs}<div key={shownTab} className="pgr-tab-content"><EEWOverview state={eew} ja={ja}/></div></aside>
  <aside className="eew-detail-overlay" aria-label={ja?'緊急地震速報の詳細':'Earthquake early warning details'}><EEWPanel state={eew} ja={ja}/>{eewError&&<p className="quake-error" role="alert">{eewError}</p>}</aside>
 </>;
 const monitorDashboard=shownTab==='weather'||shownTab==='shaking'&&detecting;
 return <aside className={`quake-list${homeDashboard?' home-quake-list':''}${monitorDashboard?' weather-dashboard-nav':''}`} aria-label={ja?'最近の地震':'Recent earthquakes'}>
  {tabs}
  <div key={shownTab} className="pgr-tab-content">
  {shownTab==='weather'?<p>{ja?'気象警報・注意報は右側のパネルに表示します。':'Weather warnings are displayed in the right panel.'}</p>:shownTab==='lpgm'?<LongPeriodPanel observation={longPeriod} ja={ja} error={longPeriodError||mapError}/>:shownTab==='tsunami'?<TsunamiPanel ja={ja} live={tsunamiLive}/>:kmoni&&shownTab==='shaking'?<><ShakingPanel state={kmoni} ja={ja}/>{shakingError&&<p role="alert">{shakingError}</p>}</>:<>
  <section className="quake-filter" aria-label={ja?'マグニチュードで絞り込む':'Filter by magnitude'}><span>{ja?'マグニチュード':'MAGNITUDE'}</span>{[2.5,4.5,6].map(min=>{const selected=magnitudeFilter===min;return <button key={min} aria-pressed={selected} onClick={()=>setMagnitudeFilter(selected?0:min)}>M{min.toFixed(1)}+</button>})}</section>
  <small className="quake-checked">{ja?'最終確認':'Checked'} {date(data.checked)} · {provider}</small>
  {(error||data.error)&&<p className="quake-error" role="alert">{ja?'地震情報を更新できません。':'Unable to refresh earthquakes.'}<br/>{error||data.error}</p>}
  {(()=>{const weekAgo=Date.now()-7*24*60*60*1000;const events=data.events.filter(q=>{const t=Date.parse(q.time);const m=Number.parseFloat(q.magnitude);return Number.isFinite(t)&&t>=weekAgo&&t<=Date.now()&&(magnitudeFilter===0||Number.isFinite(m)&&m>=magnitudeFilter)});return <>{!events.length&&<p>{data.events.length?(ja?'条件に合う地震情報はありません。':'No earthquakes match this filter.'):(ja?'地震情報を受信待ち':'Waiting for earthquake reports')}</p>}<div className="quake-events">{events.map(q=><button key={q.id} onClick={()=>open(q.id)}><span className="quake-intensity" style={{'--quake-color':intensityColors[q.maxIntensity]||'#d4d7dc'} as CSSProperties}>{label(q.maxIntensity)||'—'}</span><span className="quake-event-main"><strong>{q.place||q.title}</strong><small>{date(q.time)}</small><small>{q.depth==null?'—':ja?`深さ ${q.depth} km`:`Depth ${q.depth} km`}</small></span><span className="quake-event-side"><b>M{q.magnitude||'—'}</b><small>{provider}</small></span></button>)}</div></>})()}
 </>}
  </div>
 </aside>;
}
