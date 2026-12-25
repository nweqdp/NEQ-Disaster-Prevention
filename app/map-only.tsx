import {useEEWSounds} from './eew-sounds';
import {useEEW,useEEWMap,type EEWReport} from './eew';
import EEWTestControls from './eew-test-controls';
import {useKmoniAlerts} from './kmoni-alerts';
'use client';

import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import type { Map as GLMap } from 'maplibre-gl';
import 'maplibre-gl/dist/maplibre-gl.css';
import './map-only.css';
import './warning-panel.css';
import './nerv-theme.css';
import './ui-revision.css';
import WarningPanel, { type WarningData, normalizeWarnings, WarningLevelLegend } from './warning-panel';

import {type Language, translate, prefectureName} from './language';
import LanguageMenu from './language-menu';
import {useUpdateFocus} from './update-focus';
import {EarthquakePanel,useEarthquakeMap} from './earthquake';
import {useKmoni,KmoniClock,kmoniHasCurrentDetection,readKmoniSource,KMONI_SOURCE_KEY,type KmoniSource} from './kmoni';
import {useTyphoonMap,type Typhoon} from './typhoon-map';
import {useTsunamiReplayMap,type TsunamiReplayFrame} from './tsunami-replay';
import {TsunamiPanel,useTsunamiState} from './tsunami';
import {LongPeriodPanel,useLongPeriod,useLongPeriodMap} from './long-period';
import {useWeatherRadar} from './weather-radar';
import {useMunicipalMap} from './municipal-map';
import {flashWilleTransition} from './wille-transition';
import MonitorReferenceUI from './monitor-reference-ui';
type AppView='home'|'earthquake'|'tsunami'|'weather';
function RailIcon({view}:{view:AppView}){
 const paths:Record<AppView,ReactNode>={
  home:<><path d="m3 10 9-7 9 7"/><path d="M5 9v11h14V9M9 20v-7h6v7"/></>,
  earthquake:<><circle cx="12" cy="12" r="9"/><path d="M4 13h4l2-5 3 9 2-4h5"/></>,
  tsunami:<><path d="M3 17c2.5 0 2.5-2 5-2s2.5 2 5 2 2.5-2 5-2 2.5 2 4 2"/><path d="M3 21c2.5 0 2.5-2 5-2s2.5 2 5 2 2.5-2 5-2 2.5 2 4 2M4 12a8 8 0 0 1 15-4l2 3h-6"/></>,
  weather:<><path d="M7 18h10a4 4 0 0 0 .4-8A6 6 0 0 0 6 11a3.5 3.5 0 0 0 1 7Z"/><path d="m9 20-1 2m6-2-1 2m6-2-1 2"/></>
 };
 return <svg viewBox="0 0 24 24" width="21" height="21" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{paths[view]}</svg>
}
const noTyphoons:Typhoon[]=[];
const weatherFillColor:any=['case',['boolean',['feature-state','hover'],false],'#4b706b','#3d4048'];


export default function MapOnly() {
  const [simulation,setSimulation]=useState(false);
  const tsunamiLive=useTsunamiState();
  const [testReport,setTestReport]=useState<EEWReport|undefined>();
  const [live,setLive]=useState(false);
  const [kmoni,setKmoni]=useState(true);
  const [monitorSource,setMonitorSource]=useState<KmoniSource>('kmoni');
  useEffect(()=>{const abort=new AbortController();fetch('/api/health',{signal:abort.signal}).then(r=>r.json()).then(d=>{setLive(d.mode==='live'&&d.kmoni==='enabled')}).catch(()=>{});return()=>abort.abort()},[]);
  const [language,setLanguage]=useState<Language>('ja');
  useEffect(()=>setMonitorSource(readKmoniSource()),[]);
  const languageRef=useRef<Language>('ja');
  languageRef.current=language;
  const t=(text:string)=>translate(language,text);
  useEffect(()=>{try{const saved=localStorage.getItem('jma-language');if(saved==='en'||saved==='ja')setLanguage(saved)}catch{}},[]);
  useEffect(()=>{document.documentElement.lang=language;document.title=language==='ja'?'気象警報・注意報 · ADM1 世界地図':'JMA Weather Warnings · ADM1 World Map';if(tooltip.current)tooltip.current.hidden=true},[language]);
  const changeLanguage=(next:Language)=>{setLanguage(next);try{localStorage.setItem('jma-language',next)}catch{}};
  const changeMonitorSource=(next:KmoniSource)=>{setMonitorSource(next);try{localStorage.setItem(KMONI_SOURCE_KEY,next)}catch{}};
  const host = useRef<HTMLDivElement>(null);
  const tooltip = useRef<HTMLDivElement>(null);
  const map = useRef<GLMap | null>(null);
  const [status, setStatus] = useState('Loading ADM1 boundaries…');
  const [data,setData]=useState<WarningData|null>(null);
  const [error,setError]=useState('');
  const [cityMapError,setCityMapError]=useState('');
  const [panelView,setPanelView]=useState('weather');
  const [requestedView,setAppView]=useState<AppView>('home');
  const [tsunamiUntil,setTsunamiUntil]=useState(0);
  const hasTsunami=tsunamiLive.active&&tsunamiLive.areas.length>0;
  const warningRank=hasTsunami?Math.max(0,...tsunamiLive.areas.map(area=>
    area.kind.includes('大津波警報')?2:area.kind.includes('警報')?1:0
  )):0;
  const previousRank=useRef(0);
  useEffect(()=>{
    if(warningRank>previousRank.current)setTsunamiUntil(Date.now()+120000);
    previousRank.current=warningRank;
  },[warningRank]);
  const tsunamiPriority=tsunamiUntil>0;
  const appView=tsunamiPriority?'tsunami':requestedView;
  const [earthquakeDisplayActive,setEarthquakeDisplayActive]=useState(false);
  const [homeViewReset,setHomeViewReset]=useState(0);
  const [uiScale,setUiScale]=useState(1);
  useEffect(()=>{try{const stored=Number(localStorage.getItem('neq-ui-scale'));if(Number.isFinite(stored)&&stored>=.75&&stored<=1.4)setUiScale(stored)}catch{}},[]);
  useEffect(()=>{document.documentElement.style.setProperty('--neq-ui-scale',String(uiScale));try{localStorage.setItem('neq-ui-scale',String(uiScale))}catch{}},[uiScale]);
  const previousTransitionState=useRef<{panelView:string;earthquakeRevision?:string;eewReport?:string;weatherUpdate?:string;tsunamiRevision?:string;longPeriodRevision?:string}|undefined>();
  const runWilleTransition=()=>{
    // The earthquake report owns its PGR slit-unfold lifecycle. Applying the
    // older WILLE animation here would replace its transform animation.
    const panels=[...document.querySelectorAll<HTMLElement>('.warning-panel,.quake-list,.eew-detail-overlay')];
    panels.forEach((panel,index)=>flashWilleTransition(panel,index===0));
  };
  // Show live JMA precipitation whenever the Weather view is selected. The
  // panel toggle still lets users hide it, and the hook removes it elsewhere.
  const [radarEnabled,setRadarEnabled]=useState(true);
  const longPeriod=useLongPeriod();
  const [selected,setSelected]=useState<string>('');
  const [repeatPrefecture,setRepeatPrefecture]=useState('');
  const [ready,setReady]=useState(false);
  const receivedEEW=useEEW(live);
  useEffect(()=>{if(receivedEEW.active){setTestReport(undefined);setSimulation(false)}},[receivedEEW.active?.id]);
  const eewSoundError=useEEWSounds(receivedEEW.state.reports[0]?.cancelled?receivedEEW.state.reports[0]:receivedEEW.active);
  const activeTest=receivedEEW.active?undefined:testReport;
  const eew={active:receivedEEW.active||activeTest,state:activeTest?{reports:[activeTest],connected:true,source:'SIMULATION',message:'',checked:activeTest.issued}:receivedEEW.state};
  const focus=useUpdateFocus(map,ready,setSelected,false,!!eew.active||tsunamiPriority,false,appView==='weather');
  const earthquake=focus.active?.earthquake;
  const showingEarthquakeReport=appView==='earthquake'&&!!earthquake;
  const showKmoniStations=appView!=='weather'&&!showingEarthquakeReport;
  const kmoniState=useKmoni(map,ready,kmoni&&live,showKmoniStations,monitorSource);
  const detectionActive=kmoni&&live&&kmoniHasCurrentDetection(kmoniState);
  const [announcementReturn,setAnnouncementReturn]=useState<{view:'earthquake'|'weather';expiresAt:number}|null>(null);
  const lastAutoWeatherNotice=useRef('');
  useEffect(()=>{
    if(!tsunamiPriority&&(receivedEEW.active||(detectionActive&&!focus.earthquakeNotice)))setAppView('home')
  },[receivedEEW.active?.id,receivedEEW.active?.serial,detectionActive]);
  const lastAutoEarthquakeNotice=useRef('');
  useEffect(()=>{
    const notice=focus.earthquakeNotice;
    if(!notice||notice.id===lastAutoEarthquakeNotice.current)return;
    const expiresAt=Date.parse(notice.expires);
    if(!(expiresAt>Date.now()))return;
    lastAutoEarthquakeNotice.current=notice.id;
    setAppView('earthquake');
    setPanelView('earthquakes');
    setAnnouncementReturn({view:'earthquake',expiresAt});
  },[focus.earthquakeNotice]);
  useEffect(()=>{
    const notice=focus.active;
    if(tsunamiPriority||!notice||notice.earthquake||notice.typhoon||notice.id===lastAutoWeatherNotice.current)return;
    const expiresAt=Date.parse(notice.expires);
    if(!(expiresAt>Date.now()))return;
    lastAutoWeatherNotice.current=notice.id;
    setRepeatPrefecture('');
    setAppView('weather');
    setPanelView('weather');
    setAnnouncementReturn({view:'weather',expiresAt});
  },[focus.active?.id]);
  const monitorDashboardActive=appView==='home'&&live&&kmoni&&!earthquake&&!eew.active;
  useEffect(()=>{setEarthquakeDisplayActive(!!earthquake)},[earthquake?.revision,earthquake?.id]);
  const transitionState={panelView,earthquakeRevision:earthquake?.revision,eewReport:eew.active?`${eew.active.id}:${eew.active.serial}`:undefined,weatherUpdate:focus.active?`${focus.active.id}:${focus.active.time}`:undefined,tsunamiRevision:tsunamiLive.active?tsunamiLive.revision:undefined,longPeriodRevision:panelView==='lpgm'?longPeriod.observation?.revision:undefined};
  useEffect(()=>{
    const previous=previousTransitionState.current;
    const changed=!!previous&&(previous.panelView!==transitionState.panelView||previous.earthquakeRevision!==transitionState.earthquakeRevision&&!!transitionState.earthquakeRevision||previous.eewReport!==transitionState.eewReport&&!!transitionState.eewReport||previous.weatherUpdate!==transitionState.weatherUpdate&&!!transitionState.weatherUpdate||previous.tsunamiRevision!==transitionState.tsunamiRevision&&!!transitionState.tsunamiRevision||previous.longPeriodRevision!==transitionState.longPeriodRevision&&!!transitionState.longPeriodRevision);
    if(changed)runWilleTransition();
    previousTransitionState.current=transitionState;
  },[transitionState.panelView,transitionState.earthquakeRevision,transitionState.eewReport,transitionState.weatherUpdate,transitionState.tsunamiRevision,transitionState.longPeriodRevision]);
  // Draw the observed-intensity shakemap whenever an earthquake report is
  // focused, independent of the tab callback timing.
  const quakeMapError=useEarthquakeMap(map,ready,earthquake);
  // Show the JMA radar only while the Weather panel is selected.
  const radarStatus=useWeatherRadar(map,ready,radarEnabled&&appView==='weather'&&!earthquake);
  const longPeriodMapError=useLongPeriodMap(map,ready,appView==='earthquake'&&panelView==='lpgm'?longPeriod.observation:undefined);
  const displayedKmoni=kmoniState;
  const shakingAlert=useKmoniAlerts(map,displayedKmoni,kmoni&&live,!!focus.active||!!eew.active||tsunamiPriority);
  const eewError=useEEWMap(map,ready,eew.active);
  const tsunamiMapFrame=useMemo<TsunamiReplayFrame|undefined>(()=>tsunamiLive.active?{time:tsunamiLive.issued,finished:false,observations:tsunamiLive.observations.filter(o=>o.lat!=null&&o.lon!=null).map(o=>({code:o.code,name:o.name,lat:o.lat!,lon:o.lon!,firstWaveAt:o.time,maximumAt:o.time,maximumHeight:Number.parseFloat(o.height)||null,exceededGauge:o.height.includes('以上')})),areas:tsunamiLive.areas.map(a=>({code:a.code,name:a.name,level:(a.kind.includes('大津波')?'major_warning':a.kind.includes('警報')?'warning':a.kind.includes('注意報')?'advisory':'sea_level') as 'major_warning'|'warning'|'advisory'|'sea_level'}))}:undefined,[tsunamiLive.active,tsunamiLive.revision,tsunamiLive.source]);
  useTsunamiReplayMap(map,ready,tsunamiMapFrame);

  const [typhoonError,setTyphoonError]=useState('');
  useTyphoonMap(map,ready,data?.typhoons||noTyphoons,language,setTyphoonError);
  useEffect(()=>{
    let disposed=false; const controller=new AbortController();
    const refresh=async()=>{try{const response=await fetch('/api/warnings',{signal:controller.signal});if(!response.ok)throw Error('Warning service unavailable');const next=await response.json();if(!Array.isArray(next.prefectures))throw Error('Invalid warning response');if(!disposed){setData(normalizeWarnings(next));setError('')}}catch(e){if(!disposed)setError(e instanceof Error?e.message:'Warning service unavailable')}};
    refresh();const timer=setInterval(refresh,30000);return()=>{disposed=true;controller.abort();clearInterval(timer)};
  },[focus.active?.id]);
  const hideWeatherForEarthquakeView=!!earthquake||appView!=='weather';
  useMunicipalMap(map,ready,data,appView==='weather'&&!earthquake,setCityMapError);
  // Warning colors are drawn over the affected city boundaries, so keep the
  // prefecture base neutral on every tab.
  useEffect(()=>{const m=map.current;if(ready&&m?.getLayer('regions'))m.setPaintProperty('regions','fill-color',hideWeatherForEarthquakeView?'#3d4048':weatherFillColor)},[ready,panelView,earthquake?.revision]);
  const home=useCallback(()=>{
    setAnnouncementReturn(null);
    setAppView('home');
    setPanelView('weather');
    setHomeViewReset(v=>v+1);
    map.current?.fitBounds([[122,24],[147,47]],{padding:{left:58,top:40,bottom:window.innerWidth<700?window.innerHeight*.28:35,right:window.innerWidth<700?24:330},duration:500});
  },[]);
  const announcementSuspended=!!eew.active||tsunamiPriority;
  useEffect(()=>{
    if(!announcementReturn)return;
    if(announcementSuspended||appView!==announcementReturn.view){
      setAnnouncementReturn(null);
      return;
    }
    const timer=setTimeout(home,Math.max(0,announcementReturn.expiresAt-Date.now()));
    return()=>clearTimeout(timer);
  },[announcementReturn,announcementSuspended,appView,home]);
  useEffect(()=>{
    if(!tsunamiUntil)return;
    const finish=()=>{
      setTsunamiUntil(0);
      home();
    };
    if(!hasTsunami){finish();return}
    const timer=setTimeout(finish,Math.max(0,tsunamiUntil-Date.now()));
    return()=>clearTimeout(timer);
  },[tsunamiUntil,hasTsunami]);

  const observation=longPeriod.observation;
  const reportKey=observation?JSON.stringify([observation.id,observation.revision,observation.issued]):'';
  const displayedReport=useRef('');
  const [reportSeconds,setReportSeconds]=useState(0);
  const canShowReport=appView==='earthquake'&&!!observation&&!tsunamiPriority&&!eew.active&&!earthquake;
  useEffect(()=>{
    if(!canShowReport||!observation||reportKey===displayedReport.current)return;
    const age=Date.now()-Date.parse(observation.issued);
    if(!Number.isFinite(age)||age>600000)return;
    displayedReport.current=reportKey;
    setReportSeconds(60);
  },[reportKey,canShowReport]);
  useEffect(()=>{
    if(reportSeconds<=0)return;
    const timer=setTimeout(()=>setReportSeconds(value=>Math.max(0,value-1)),1000);
    return()=>clearTimeout(timer);
  },[reportSeconds]);
  const showReport=canShowReport&&reportSeconds>0;
  const selectAppView=(view:AppView)=>{
    if(tsunamiPriority)return;
    setAnnouncementReturn(null);
    setRepeatPrefecture('');if(view==='home'){home();return}setAppView(view);if(view==='earthquake')setPanelView('earthquakes');else if(view==='tsunami')setPanelView('tsunami');else setPanelView('weather')};
  useEffect(() => {
    let disposed = false;
    let instance: GLMap | undefined;
    let observer: ResizeObserver | undefined;
    let frame = 0;
    let loaded = false;
    let startupTimer:ReturnType<typeof setTimeout>|undefined;
    import('maplibre-gl').then(lib => {
      if (disposed || !host.current) return;
      const m = new lib.Map({
        container: host.current,
        style: {
          version: 8,
          sources: { adm1: { type: 'vector', tiles: [location.origin + '/tiles/{z}/{x}/{y}.pbf'], minzoom: 0, maxzoom: 6, promoteId: 'shapeID', attribution: '<a href="https://www.geoboundaries.org/" target="_blank" rel="noopener">geoBoundaries gbOpen</a> · Simplified ADM1 · <a href="https://creativecommons.org/licenses/by/4.0/" target="_blank" rel="noopener">CC BY 4.0</a>' } },
          layers: [
            { id: 'ocean', type: 'background', paint: { 'background-color': '#202123' } },
            { id: 'regions', type: 'fill', source: 'adm1', 'source-layer': 'regions', paint: { 'fill-color': weatherFillColor, 'fill-opacity': 1 } },
            { id: 'borders', type: 'line', source: 'adm1', 'source-layer': 'regions', paint: { 'line-color': ['case', ['boolean', ['feature-state', 'hover'], false], '#65c4b7', '#656870'], 'line-width': ['interpolate', ['linear'], ['zoom'], 0, 0.35, 3, 0.6, 7, 1], 'line-opacity': 0.8 } }
          ]
        },
        // The JMA radar tile set starts at zoom 4; keep Home and zoom-out
        // within the range where the overlay has source tiles.
        center: [136, 36], zoom: 4, minZoom: 4, maxZoom: 9,
        renderWorldCopies: true, dragRotate: false, pitchWithRotate: false,
        fadeDuration: 0, attributionControl: false, maxTileCacheSize: 128
      });
      instance = m; map.current = m;
      // A usable first frame can be rendered while vector tiles are still
      // loading, so neither global idle nor full style load is guaranteed.
      m.once('render',()=>setStatus(''));
      startupTimer=setTimeout(()=>{if(map.current===m)setStatus('')},2000);
      m.touchZoomRotate.disableRotation();
      m.addControl(new lib.AttributionControl({ compact: false }));
      m.on('load', () => { loaded=true;setStatus('');setReady(true);m.fitBounds([[122,24],[147,47]],{padding:{left:58,top:40,bottom:window.innerWidth<700?window.innerHeight*.28:35,right:window.innerWidth<700?24:330},duration:0}); });
      // Live Kmoni and warning layers can keep MapLibre from ever becoming
      // globally idle. The base style's load event is the correct signal that
      // the ADM1 map is ready for use.
      m.on('error', () => {if(!loaded)setStatus('Map data could not load. Reload to retry.')});
      let last: string | number | undefined;
      let point: { x: number; y: number } | undefined;
      const clear = () => {
        if (last !== undefined) m.setFeatureState({ source: 'adm1', sourceLayer: 'regions', id: last }, { hover: false });
        last = undefined;
        if (tooltip.current) tooltip.current.hidden = true;
        m.getCanvas().style.cursor = '';
      };
      const pick = () => {
        frame = 0;
        if (!point || m.isMoving() || !m.isStyleLoaded()) return;
        const feature = m.queryRenderedFeatures([point.x, point.y], { layers: ['regions'] })[0];
        if (!feature) { clear(); return; }
        if (last !== feature.id) {
          clear(); last = feature.id;
          if (last !== undefined) m.setFeatureState({ source: 'adm1', sourceLayer: 'regions', id: last }, { hover: true });

        }
        if(tooltip.current)tooltip.current.textContent=feature.properties.shapeGroup==='JPN'?prefectureName(feature.properties.shapeISO,feature.properties.shapeName,languageRef.current)+(languageRef.current==='ja'?' · 日本':' · Japan'):feature.properties.shapeName+' · '+feature.properties.country;
        const label = tooltip.current;
        if (label) {
          label.hidden = false;
          const container=m.getContainer();
          const avoidNavigation=point.y<155&&point.x<365;
          const x=avoidNavigation?Math.min(375,container.clientWidth-label.offsetWidth-12):Math.max(8,Math.min(point.x+15,container.clientWidth-label.offsetWidth-12));
          const y=avoidNavigation?Math.min(155,container.clientHeight-label.offsetHeight-35):Math.max(8,Math.min(point.y+17,container.clientHeight-label.offsetHeight-35));
          label.style.transform = `translate(${x}px,${y}px)`;
        }
        m.getCanvas().style.cursor = 'pointer';
      };
      m.on('mousemove', e => { point = e.point; if (!frame) frame = requestAnimationFrame(pick); });
      m.on('click', e => { point = e.point; pick();const f=m.queryRenderedFeatures(e.point,{layers:['regions']})[0];setSelected(f?.properties.shapeGroup==='JPN'?f.properties.shapeISO:''); });
      m.on('movestart', clear);
      m.getCanvas().addEventListener('mouseleave', clear);
      observer = new ResizeObserver(() => m.resize()); observer.observe(host.current);
    }).catch(() => setStatus('Unable to start the map. WebGL is required.'));
    return () => { disposed = true; if(startupTimer)clearTimeout(startupTimer);cancelAnimationFrame(frame); observer?.disconnect(); instance?.remove(); map.current = null; setReady(false); };
  }, []);
  const repeating=appView==='weather'&&repeatPrefecture!==''&&repeatPrefecture===selected;
  const openRepeatDetails=(iso:string)=>{
    setAnnouncementReturn(null);
    setAppView('weather');
    setPanelView('weather');
    setSelected(iso);
    setRepeatPrefecture(iso);
    const bounds=data?.prefectures.find(p=>p.iso===iso)?.bounds;
    if(!bounds||!bounds.every(Number.isFinite))return;
    const [west,south,east,north]=bounds;
    if(west>=east||south>=north)return;
    const right=window.innerWidth<=560?20:Math.min(390,window.innerWidth*.34)+36;
    map.current?.fitBounds([[west,south],[east,north]],{
      padding:{left:65,right,top:55,bottom:65},maxZoom:8,duration:800,
    });
  };
  return <main className={'map-only app-view-'+appView+(focus.active||repeating?' update-focused':'')+(monitorDashboardActive?' monitor-dashboard':'')+(detectionActive?' shaking-live':'')} aria-label={t('ADM1 World Map')}>
    <div className="map-only-canvas" ref={host} />
    <nav className="view-rail" aria-label={language==='ja'?'画面切替':'Views'}>
      {(['home','earthquake','tsunami','weather'] as AppView[]).map((view,i)=><button key={view} type="button" aria-label={language==='ja'?['ホーム','地震情報','津波情報','気象警報'][i]:['Home','Earthquake information','Tsunami information','Weather warnings'][i]} title={language==='ja'?['ホーム','地震情報','津波情報','気象警報'][i]:['Home','Earthquake information','Tsunami information','Weather warnings'][i]} aria-pressed={appView===view} onClick={()=>selectAppView(view)}><RailIcon view={view}/><span>{language==='ja'?['ホーム','地震','津波','気象'][i]:['Home','Quake','Tsunami','Weather'][i]}</span></button>)}
    </nav>
    <LanguageMenu language={language} onChange={changeLanguage} onSimulation={()=>{if(!receivedEEW.active)setSimulation(true)}} kmoni={kmoni} onKmoni={live?()=>setKmoni(v=>!v):undefined} monitorSource={monitorSource} onMonitorSourceChange={changeMonitorSource} uiScale={uiScale} onUiScaleChange={setUiScale}/>
    {live&&kmoni&&!showingEarthquakeReport&&<KmoniClock state={kmoniState} ja={language==='ja'}/>}
    <div className="home-instruments">
    {monitorDashboardActive&&<MonitorReferenceUI state={kmoniState} ja={language==='ja'} eewActive={!!eew.active} eewConnected={eew.state.connected}/>}
    {appView==='home'&&hasTsunami&&!eew.active&&<aside className="home-tsunami">
      <TsunamiPanel ja={language==='ja'} live={tsunamiLive} simulate={false}/>
    </aside>}
    </div>
    {showReport&&<aside className="lpgm-notice" key={reportKey} aria-live="polite">
      <header><strong>{language==='ja'?'長周期地震動':'Long-period ground motion'}</strong>
        <span>{reportSeconds}s</span>
        <button type="button" onClick={()=>setReportSeconds(0)}>{language==='ja'?'閉じる':'Close'}</button>
      </header>
      <LongPeriodPanel observation={observation} ja={language==='ja'} error={longPeriod.error}/>
    </aside>}
    {simulation&&<EEWTestControls map={map} ready={ready} ja={language==='ja'} running={!!activeTest} onStart={setTestReport} onStop={()=>setTestReport(undefined)} onClose={()=>{setTestReport(undefined);setSimulation(false)}}/>}
    <div ref={tooltip} className="region-tooltip" role="status" hidden />
    {status && <div className="map-loading" role="status">{t(status)}</div>}
    {typhoonError&&<div className="map-loading" role="alert">{typhoonError}</div>}
    {cityMapError&&appView==='weather'&&<div className="map-loading" role="alert">{cityMapError}</div>}
    <div className="weather-stack">
    {<EarthquakePanel layoutView={appView} homeDashboard={monitorDashboardActive&&!detectionActive} longPeriod={longPeriod.observation} longPeriodError={longPeriod.error||longPeriodMapError} tsunamiLive={tsunamiLive} onView={setPanelView} homeViewReset={homeViewReset} weatherActive={focus.active&&!focus.active.earthquake&&!focus.active.typhoon?focus.active.id:undefined} eew={eew.state} eewActive={eew.active?.id+':'+eew.active?.serial} eewError={eewError||eewSoundError} shakingEpisode={shakingAlert.episode} shakingError={shakingAlert.error} kmoni={kmoni&&live?displayedKmoni:undefined} language={language} active={earthquake} remaining={focus.remaining} onClose={focus.cancel} mapError={quakeMapError}/>}
    {!eew.active&&!earthquake&&(appView==='weather'||appView==='home'&&monitorDashboardActive&&!detectionActive||focus.active?.typhoon)&&<WarningPanel data={data} error={error} selected={selected} onSelect={iso=>{setRepeatPrefecture('');setSelected(iso)}} onRepeat={openRepeatDetails} repeating={repeating} language={language} focus={repeating?{...focus,active:null}:focus} showRadar={appView==='weather'} radarEnabled={radarEnabled} radarStatus={radarStatus} onToggleRadar={()=>setRadarEnabled(value=>!value)}/>}
    {!eew.active&&!earthquake&&appView==='weather'&&<WarningLevelLegend data={data} language={language}/>}
    </div>
    {eew.active&&<div className="eew-map-label">{eew.active.test?'TEST · EEW':'EEW'} · {eew.active.plum?'PLUM法 · '+(language==='ja'?'予測対象地域':'Predicted regions'):(language==='ja'?'推定震央':'Estimated epicenter')}{!eew.active.plum&&eew.active.origin&&eew.active.depth!=null&&<small style={{display:'block',marginTop:5}}><span style={{color:'#53ddff'}}>━ P</span> · <span style={{color:'#ffa348'}}>━ S</span> · {language==='ja'?'簡易推定':'Approximate'}</small>}</div>}
    <nav className="minimal-controls" aria-label={t('Map controls')}>
      <button title={t('Zoom in')} aria-label={t('Zoom in')} onClick={() => map.current?.zoomIn()}>+</button>
      <button title={t('Zoom out')} aria-label={t('Zoom out')} onClick={() => map.current?.zoomOut()}>−</button>
      <button title={t('Japan home view')} aria-label={t('Japan home view')} onClick={()=>{focus.cancel();home()}}>⌂</button>
    </nav>
  </main>;
}








