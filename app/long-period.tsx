import {useEffect,useState,type RefObject} from 'react';
import type {Map as GLMap} from 'maplibre-gl';
import type {Feature,FeatureCollection,Geometry} from 'geojson';

export type LongPeriodArea={code:string;name:string;class:string};
export type LongPeriodObservation={id:string;revision:string;issued:string;time:string;place:string;maxClass:string;areas:LongPeriodArea[];prefectures:LongPeriodArea[];stations:LongPeriodArea[];headline:string;cancelled:boolean};
export const longPeriodColors:Record<string,string>={'1':'#135bc8','2':'#ffe100','3':'#ff4b00','4':'#9b002b'};
type Boundaries=FeatureCollection<Geometry,{code:string;name?:string}>;
let regionBoundaries:Promise<Boundaries>|undefined;
const loadRegions=()=>regionBoundaries??=fetch('/data/earthquake.json').then(r=>{if(!r.ok)throw Error('Offline long-period boundaries unavailable');return r.json()});

export function useLongPeriod(){
 const [observation,setObservation]=useState<LongPeriodObservation>();const [error,setError]=useState('');
 useEffect(()=>{let stopped=false;const abort=new AbortController();const poll=async()=>{try{const r=await fetch('/api/earthquakes',{signal:abort.signal});if(!r.ok)throw Error('Long-period observation service unavailable');const d=await r.json();if(!stopped){setObservation(!d.longPeriod||d.longPeriod.cancelled?undefined:{...d.longPeriod,areas:d.longPeriod.areas??[],stations:d.longPeriod.stations??[],prefectures:d.longPeriod.prefectures??[]});setError('')}}catch(e){if(!stopped)setError((e as Error).message)}};poll();const timer=setInterval(poll,5000);return()=>{stopped=true;abort.abort();clearInterval(timer)}},[]);
 return {observation,error};
}

export function useLongPeriodMap(map:RefObject<GLMap|null>,ready:boolean,observation?:LongPeriodObservation){
 const [error,setError]=useState('');
 useEffect(()=>{const m=map.current;if(!ready||!m||!observation)return;let stopped=false;let popup:import('maplibre-gl').Popup|undefined;const original=m.getPaintProperty('regions','fill-color');m.setPaintProperty('regions','fill-color','#3d4048');
 const move=(e:import('maplibre-gl').MapMouseEvent)=>{const f=m.queryRenderedFeatures(e.point,{layers:['lpgm-fill']})[0];if(!f){popup?.remove();return}popup?.setLngLat(e.lngLat).setText(`${f.properties.name} · 長周期地震動階級 ${f.properties.class}`).addTo(m)};
 Promise.all([loadRegions(),import('maplibre-gl')]).then(([regions,lib])=>{if(stopped)return;const lookup=new Map(observation.areas.map(a=>[a.code,a]));const matched=new Set<string>();const features:Feature<Geometry>[]=[];for(const f of regions.features){const a=lookup.get(f.properties.code);if(a&&longPeriodColors[a.class]){matched.add(a.code);features.push({...f,properties:{...f.properties,...a}})}}const missing=observation.areas.filter(a=>!matched.has(a.code));if(missing.length)setError(`境界データなし / Unmapped areas: ${missing.map(a=>a.name).join('、')}`);m.addSource('lpgm-observation',{type:'geojson',data:{type:'FeatureCollection',features}});m.addLayer({id:'lpgm-fill',type:'fill',source:'lpgm-observation',paint:{'fill-color':['match',['get','class'],...Object.entries(longPeriodColors).flat(),'#555'] as any,'fill-opacity':1}});m.addLayer({id:'lpgm-outline',type:'line',source:'lpgm-observation',paint:{'line-color':'#f4f6f8','line-width':.8}});popup=new lib.Popup({closeButton:false,closeOnClick:false});m.on('mousemove',move)}).catch(e=>{if(!stopped)setError(e.message)});
 return()=>{stopped=true;popup?.remove();m.off('mousemove',move);if(m.getLayer('lpgm-outline'))m.removeLayer('lpgm-outline');if(m.getLayer('lpgm-fill'))m.removeLayer('lpgm-fill');if(m.getSource('lpgm-observation'))m.removeSource('lpgm-observation');m.setPaintProperty('regions','fill-color',original);setError('')}},[ready,observation?.revision]);
 return error;
}

export function LongPeriodPanel({observation,ja,error}:{observation?:LongPeriodObservation;ja:boolean;error?:string}){
 const date=(s:string)=>!s?'—':new Intl.DateTimeFormat(ja?'ja-JP':'en-GB',{timeZone:'Asia/Tokyo',month:'short',day:'numeric',hour:'2-digit',minute:'2-digit'}).format(new Date(s))+' JST';
 if(!observation)return <><header className="quake-panel-heading"><div className="eyebrow">DMDATA · JMA</div><h1>{ja?'長周期地震動観測情報':'Long-period ground motion'}</h1></header><p>{ja?'観測情報を受信待ち':'Waiting for an observation report'}</p>{error&&<p role="alert" className="quake-error">{error}</p>}</>;
 return <section className="lpgm-panel"><header className="quake-panel-heading"><div className="eyebrow">DMDATA · JMA</div><h1>{ja?'長周期地震動観測情報':'Long-period ground motion observation'}</h1></header><p>{date(observation.time)} · {observation.place}</p><div className="lpgm-maximum" style={{borderColor:longPeriodColors[observation.maxClass]}}><small>{ja?'最大長周期地震動階級':'Maximum LPGM class'}</small><strong style={{color:longPeriodColors[observation.maxClass]}}>{observation.maxClass}</strong></div><div className="quake-legend">{['1','2','3','4'].map(c=><span key={c}><i style={{background:longPeriodColors[c]}}/>{ja?'階級':'Class '}{c}</span>)}</div><p className="quake-note">{observation.headline}</p><div className="quake-areas">{observation.areas.map(a=><div key={a.code}><span>{a.name}</span><b style={{color:longPeriodColors[a.class]}}>{ja?'階級':'Class '}{a.class}</b></div>)}</div>{observation.stations.length>0&&<><h3>{ja?'観測点':'Stations'}</h3><div className="quake-areas">{observation.stations.map(a=><div key={a.code}><span>{a.name}</span><b style={{color:longPeriodColors[a.class]}}>{ja?'階級':'Class '}{a.class}</b></div>)}</div></>}{error&&<p role="alert" className="quake-error">{error}</p>}</section>;
}

