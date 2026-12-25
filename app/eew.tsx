import {eewMagnitudeBands,useEEWWaves} from './eew-waves';
import {useEffect,useRef,useState,type RefObject} from 'react';
import type {Map as GLMap} from 'maplibre-gl';
import {intensityColors} from './earthquake';
type Range={from:string;to:string};
export type EEWReport={id:string;test?:boolean;warning?:boolean|null;serial:number;issued:string;origin?:string|null;source:string;final:boolean;cancelled:boolean;plum:boolean;place:string;position:[number,number]|null;magnitude:number|null;depth:number|null;intensity:Range;longPeriod:Range|null;regions:{code:string;name:string;forecastMaxInt:Range;forecastMaxLgInt:Range|null}[]|null};
export type EEWState={reports:EEWReport[];connected:boolean;source:string;message:string;checked:string};
const label=(s:string)=>s?.replace('-','弱').replace('+','強')||'—';
const range=(r:Range|null|undefined)=>!r?.from?'—':r.to==='over'?label(r.from)+'以上':!r.to||r.from===r.to?label(r.from):label(r.from)+'–'+label(r.to);
export function eewStillActive(r:EEWReport|undefined,now=Date.now()){
 if(!r||r.cancelled)return false;
 const issued=Date.parse(r.issued);
 return Number.isFinite(issued)&&issued<=now+10000&&now-issued<(r.final?60000:180000);
}
export function useEEW(enabled:boolean){
 const [state,setState]=useState<EEWState>({reports:[],connected:false,source:'',message:'',checked:''});
 const [now,setNow]=useState(Date.now());
 useEffect(()=>{if(!enabled)return;let stopped=false;let timer:ReturnType<typeof setTimeout>;const abort=new AbortController();const poll=async()=>{try{const r=await fetch('/api/eew',{signal:abort.signal});if(!r.ok)throw Error('EEW connection unavailable');const d=await r.json();if(!Array.isArray(d.reports))throw Error('Invalid EEW response');if(!stopped)setState(d)}catch(e){if(!stopped)setState(s=>({...s,connected:false,message:String(e)}))}finally{if(!stopped){setNow(Date.now());timer=setTimeout(poll,500)}}};poll();return()=>{stopped=true;abort.abort();clearTimeout(timer)}},[enabled]);
 const active=enabled?state.reports.find(r=>eewStillActive(r,now)):undefined;
 return {state,active};
}
export function EEWOverview({state,ja}:{state:EEWState;ja:boolean}){
 const [now,setNow]=useState(Date.now());
 useEffect(()=>{const timer=setInterval(()=>setNow(Date.now()),1000);return()=>clearInterval(timer)},[]);
 const r=state.reports[0];const active=eewStillActive(r,now);const source=r?.source||state.source||'—';
 const remaining=r?Math.max(0,Math.ceil(((r.final?60000:180000)-(now-Date.parse(r.issued)))/1000)):0;
 const updated=r?.issued&&Number.isFinite(Date.parse(r.issued))?new Intl.DateTimeFormat(ja?'ja-JP':'en-GB',{timeZone:'Asia/Tokyo',hour:'2-digit',minute:'2-digit',second:'2-digit',hour12:false}).format(new Date(r.issued))+' JST':'—';
 return <section className="eew-overview-card">
  <header><span className="eyebrow">{ja?'緊急地震速報':'EARTHQUAKE EARLY WARNING'}</span><b data-active={active||undefined}>{active?`${Math.floor(remaining/60)}:${String(remaining%60).padStart(2,'0')}`:state.connected?(ja?'待機中':'STANDBY'):(ja?'接続確認中':'CONNECTING')}</b></header>
  <h2>{active?(r?.cancelled?(ja?'取消報':'Cancelled'):r?.plum?(ja?'PLUM法による予測':'PLUM estimate'):r?.place|| (ja?'震源地情報なし':'Location pending')):(ja?'有効なEEWはありません':'No active EEW')}</h2>
  <p className="eew-overview-kind">{active?`${source} · ${r?.warning===true?(ja?'警報':'WARNING'):r?.warning===false?(ja?'予報':'FORECAST'):(ja?'緊急地震速報':'EARTHQUAKE EARLY WARNING')}`:(ja?'速報を受信するとここに表示します':'EEW reports will appear here automatically')}</p>
  <div className="eew-overview-stats"><div><small>{ja?'情報源':'SOURCE'}</small><strong>{source}</strong></div><div><small>{ja?'報':'REPORT'}</small><strong>{active&&r?`#${r.serial}`:'—'}</strong></div><div><small>{ja?'推定震度':'EST. INTENSITY'}</small><strong>{active&&r&&!r.cancelled?range(r.intensity):'—'}</strong></div></div>
  <div className="eew-overview-update">{active&&r&&!r.cancelled?`${r.magnitude==null?'M—':`M${r.magnitude.toFixed(1)}`} · ${r.depth==null?'—':`${r.depth} km`} · ${ja?'更新':'Updated'} ${updated}`:(ja?'緊急地震速報を受信待ち':'Waiting for an early-warning report…')}</div>
  {active&&<div className="eew-overview-progress"><i style={{width:`${Math.max(0,Math.min(100,remaining/(r?.final?60:180)*100))}%`}}/></div>}
  <small className="eew-overview-note">{ja?'続報を受信すると表示を更新します。':'Each updated report refreshes this view. After three minutes without an update, the panel returns to standby.'}</small>
  {state.message&&<p className="quake-error" role="alert">{state.message}</p>}
 </section>
}
export function EEWPanel({state,ja}:{state:EEWState;ja:boolean}){
 const r=state.reports[0];const recent=eewStillActive(r);const missing=ja?'情報なし':'Not supplied';
 const issued=r?.issued&&Number.isFinite(Date.parse(r.issued))?new Intl.DateTimeFormat(ja?'ja-JP':'en-GB',{timeZone:'Asia/Tokyo',hour:'2-digit',minute:'2-digit',second:'2-digit',hour12:false}).format(new Date(r.issued))+' JST':'—';
 const kind=r?.cancelled?(ja?'取消':'Cancelled'):r?.warning===true?(ja?'警報':'Warning'):r?.warning===false?(ja?'予報':'Forecast'):(ja?'緊急地震速報':'Earthquake early warning');
 const accent=r?.cancelled?'#aeb8c4':r?.warning===true?'#ff5b64':r?.warning===false?'#ffdc4e':'#64cce8';
 return <section className="eew-panel">
  <header className="eew-header">
   <div><div className="eyebrow">{ja?'緊急地震速報':'EARTHQUAKE EARLY WARNING'}</div><h1>{ja?'緊急地震速報':'Earthquake early warning'}</h1></div>
   <span className="eew-status-dot" data-online={state.connected||undefined} aria-label={state.connected?(ja?'接続中':'Connected'):(ja?'未接続':'Disconnected')}/>
  </header>
  <div className="eew-status-strip" style={{'--eew-accent':accent} as React.CSSProperties}>
   <strong>{r?.test?'TEST · EEW':kind}</strong>
   <span>{r?`${ja?'第':'Report '}${r.serial}${ja?'報':''}`:state.connected?(ja?'受信待機中':'CONNECTED · AWAITING REPORT'):(ja?'接続待ち':'CONNECTING')}</span>
   {r?.final&&!r.cancelled&&<span className="eew-chip">{ja?'最終報':'FINAL'}</span>}
  </div>
  {state.message&&<p className="quake-error eew-error" role="alert">{state.message}</p>}
  {!r?<div className="eew-empty"><span className="eew-pulse"/><strong>{ja?'緊急地震速報を受信待ち':'Waiting for an EEW report'}</strong><p>{state.source||'EEW'} · {state.connected?(ja?'受信待機中':'Connection ready'):(ja?'接続を確認中':'Checking connection')}</p></div>:<>
   <div className="eew-location"><small>{ja?'震源・予測対象':'LOCATION'}</small><h2>{r.cancelled?(ja?'緊急地震速報は取り消されました':'The EEW was cancelled'):r.plum?(ja?'PLUM法による予測':'PLUM estimate'):r.place||missing}</h2><div className="eew-issued">{ja?'発表':'ISSUED'} {issued} <span>·</span> {r.source}</div></div>
   <div className="eew-hero-metrics">
    <div><small>{ja?'推定マグニチュード':'MAGNITUDE'}</small><strong>{r.magnitude==null?'—':`M${r.magnitude}`}</strong></div>
    <div><small>{ja?'震源の深さ':'DEPTH'}</small><strong>{r.depth==null?'—':`${r.depth} km`}</strong></div>
    <div><small>{ja?'最大予測震度':'EST. INTENSITY'}</small><strong className="eew-intensity" style={{color:accent}}>{r.cancelled?'—':range(r.intensity)}</strong></div>
   </div>
   {!r.cancelled&&<div className="eew-wave-strip"><span><i className="eew-wave-p"/>P {ja?'波':'wave'} · 6 km/s</span><span><i className="eew-wave-s"/>S {ja?'波':'wave'} · 3.5 km/s</span><small>{ja?'簡易伝播モデル':'APPROXIMATE MODEL'}</small><div className="eew-mag-legend"><span>{ja?'S波円の色 · M':'S-wave circle · M'}</span>{eewMagnitudeBands.map(b=><span key={b.label}><i style={{background:b.color}}/>{b.label}</span>)}</div></div>}
   <div className="eew-report-meta"><span>{ja?'報告番号':'REPORT'} <b>#{r.serial}</b></span><span>{r.final?(ja?'最終報':'FINAL REPORT'):(ja?'更新報':'UPDATE')}</span><span>{recent?(ja?'地図表示中':'MAP ACTIVE'):(ja?'地図表示終了':'MAP DISPLAY ENDED')}</span></div>
   {r.plum&&<p className="quake-note">{ja?'地域の揺れから予測。仮定された位置は震央として表示しません。':'Region-based prediction. An assumed position is not shown as an epicenter.'}</p>}
   <details className="eew-details" open>
    <summary>{ja?'予測情報と対象地域':'Forecast details and regions'} <span>{r.regions?.length||0}</span></summary>
    <dl><div><dt>{ja?'推定震央':'Estimated epicenter'}</dt><dd>{r.cancelled?'—':r.plum?(ja?'決定せず（PLUM法）':'Undetermined (PLUM)'):r.position?`${r.position[1].toFixed(3)}°, ${r.position[0].toFixed(3)}°`:missing}</dd></div><div><dt>{ja?'予測長周期地震動階級':'Estimated long-period class'}</dt><dd>{r.longPeriod?range(r.longPeriod):missing}</dd></div></dl>
    {r.cancelled?<p className="eew-cancel-note">{ja?'この報告は取り消されました。地震動が観測されたことを示すものではありません。':'This report has been cancelled; it does not confirm that shaking occurred.'}</p>:<div className="eew-region-list">{!r.regions?.length&&<p>{missing}</p>}{r.regions?.map((a,i)=><div className="eew-region" key={a.code||i}><strong>{a.name}</strong><b>{range(a.forecastMaxInt)}</b>{a.forecastMaxLgInt&&<small>{ja?'長周期':'LPGM'} {range(a.forecastMaxLgInt)}</small>}</div>)}</div>}
   </details>
   <p className="quake-note eew-disclaimer">{ja?'予測値です。観測震度とは異なります。P波・S波の表示は到達時刻の予報ではありません。':'Forecast estimates are not observed intensity. P and S wave graphics are not arrival-time forecasts.'}</p>
  </>}
 </section>
}
export function useEEWMap(map:RefObject<GLMap|null>,ready:boolean,report:EEWReport|undefined){
 useEEWWaves(map,ready,report);
 const [error,setError]=useState('');const saved=useRef<{center:[number,number];zoom:number;bearing:number;pitch:number}|null>(null);
 useEffect(()=>{if(report||!saved.current)return;map.current?.easeTo({...saved.current,duration:600});saved.current=null},[!!report]);
 useEffect(()=>{const m=map.current;if(!ready||!m||!report)return;let stopped=false;let marker:import('maplibre-gl').Marker|undefined;const abort=new AbortController();setError('');
 Promise.all([fetch('/data/earthquake.json',{signal:abort.signal}).then(r=>{if(!r.ok)throw Error('EEW region boundaries unavailable');return r.json()}),import('maplibre-gl')]).then(([fc,lib])=>{if(stopped)return;const matched=new Set<string>();const features=fc.features.flatMap((f:any)=>{const a=report.regions?.find(a=>a.code? a.code===f.properties.code:a.name===f.properties.name);if(!a)return [];matched.add(a.code||a.name);return [{...f,properties:{...f.properties,intensity:a.forecastMaxInt.to==='over'?a.forecastMaxInt.from:a.forecastMaxInt.to||a.forecastMaxInt.from}}]});
 const missing=report.regions?.filter(a=>!matched.has(a.code||a.name));if(missing?.length)setError('地域境界なし / Unmapped: '+missing.map(a=>a.name).join('、'));
 m.addSource('eew-regions',{type:'geojson',data:{type:'FeatureCollection',features}});m.addLayer({id:'eew-region-fill',type:'fill',source:'eew-regions',paint:{'fill-color':['match',['get','intensity'],...Object.entries(intensityColors).flat(),'#999'] as any,'fill-opacity':.65}});m.addLayer({id:'eew-region-line',type:'line',source:'eew-regions',paint:{'line-color':'#fff','line-width':1.4}});
 if(m.getLayer('eew-s-wave-fill')&&m.getLayer('eew-region-line'))m.moveLayer('eew-s-wave-fill','eew-region-line');for(const id of ['eew-p-wave','eew-s-wave'])if(m.getLayer(id))m.moveLayer(id);
 const bounds=new lib.LngLatBounds();function extend(coords:any){if(typeof coords[0]==='number'){bounds.extend([coords[0],coords[1]]);return}coords.forEach(extend)}features.forEach((f:any)=>extend(f.geometry.coordinates));
 if(!report.plum&&report.position){const p=report.position;const el=document.createElement('div');el.className='eew-epicenter';el.textContent='✕';el.title='推定震央 / Estimated epicenter: '+report.place;marker=new lib.Marker({element:el}).setLngLat(p).addTo(m);bounds.extend([p[0]-.5,p[1]-.5]);bounds.extend([p[0]+.5,p[1]+.5])}
 if(!bounds.isEmpty()){if(!saved.current){const c=m.getCenter();saved.current={center:[c.lng,c.lat],zoom:m.getZoom(),bearing:m.getBearing(),pitch:m.getPitch()}}m.fitBounds(bounds,{padding:{left:window.innerWidth<700?25:340,right:report.test&&window.innerWidth>=1000?380:40,top:80,bottom:80},maxZoom:7,duration:600})}
 }).catch(e=>{if(!stopped)setError(String(e))});return()=>{stopped=true;abort.abort();marker?.remove();for(const id of ['eew-region-line','eew-region-fill'])if(m.getLayer(id))m.removeLayer(id);if(m.getSource('eew-regions'))m.removeSource('eew-regions')};
 },[ready,report?.id,report?.serial,report?.source,report?.issued]);return error;
}

