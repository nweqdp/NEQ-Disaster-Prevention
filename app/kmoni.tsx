import {useEffect,useRef,useState,type RefObject} from 'react';
import type {Map as GLMap,GeoJSONSource} from 'maplibre-gl';
export type Point={prefecture:string;intensity:number|null;id:string;name:string;lon:number;lat:number;color:string;available:boolean};
export type KmoniSource='kmoni';
export const KMONI_SOURCE_KEY='neq-shaking-monitor-source';
export function readKmoniSource():KmoniSource{return 'kmoni'}
export function kmoniSourceName(_source?:KmoniSource){return 'Kmoni'}
export type KmoniState={time:string;error:string;stale:boolean;points:Point[];detected:boolean;detectionIntensity:number;source?:KmoniSource};
export function kmoniDetectionCluster(points:Point[]){
 const seen=new Set<string>();
 const candidates=points.filter(p=>{
  if(!p||typeof p!=='object')return false;
  const valid= p.available===true&&typeof p.id==='string'&&p.id.trim().length>0&&typeof p.name==='string'&&p.name.trim().length>0&&
   Number.isFinite(p.lon)&&p.lon>=122&&p.lon<=154&&Number.isFinite(p.lat)&&p.lat>=24&&p.lat<=46&&
   typeof p.intensity==='number'&&Number.isFinite(p.intensity)&&p.intensity>=0&&p.intensity<=7;
  if(!valid||seen.has(p.id))return false;
  seen.add(p.id);return true;
 });
 const buckets=new Map<string,Point[]>();const cell=(n:number)=>Math.floor(n/.35);
 for(const p of candidates){const key=`${cell(p.lat)}:${cell(p.lon)}`;const list=buckets.get(key)||[];list.push(p);buckets.set(key,list)}
 let best:Point[]=[];let bestPeak=-1;
 for(const p of candidates){const near:Point[]=[];const y=cell(p.lat),x=cell(p.lon);
  for(let dy=-2;dy<=2;dy++)for(let dx=-2;dx<=2;dx++)for(const q of buckets.get(`${y+dy}:${x+dx}`)||[]){const north=(q.lat-p.lat)*111;const east=(q.lon-p.lon)*111*Math.cos(p.lat*Math.PI/180);if(north*north+east*east<=50*50)near.push(q)}
  const peak=Math.max(...near.map(q=>q.intensity||0));if(near.length>best.length||(near.length===best.length&&peak>bestPeak)){best=near;bestPeak=peak}
 }
 if(best.length<3)return undefined;
 let weight=0,lon=0,lat=0;for(const p of best){const w=Math.max(.5,p.intensity||0);weight+=w;lon+=p.lon*w;lat+=p.lat*w}
 const signature=`${Math.round(lon/weight*2)/2}:${Math.round(lat/weight*2)/2}`;
 const station=[...best].sort((a,b)=>(b.intensity||0)-(a.intensity||0)||a.id.localeCompare(b.id))[0];
 return {center:[lon/weight,lat/weight] as [number,number],station:{id:station.id,name:station.name,lon:station.lon,lat:station.lat},points:best,count:best.length,peak:bestPeak,signature};
}
// Match the server's 90-second Kmoni freshness allowance. Frames are often
// delivered several seconds late, so a shorter UI-only limit misses events.
export const KMONI_FRESH_MS=90_000;
const KMONI_POLL_INTERVAL_MS=1000;
const KMONI_REQUEST_TIMEOUT_MS=8000;
export const KMONI_DOT_SIZE_EVENT='neq-kmoni-dot-size-change';
export const KMONI_DOT_SIZE_KEY='neq-kmoni-dot-size';
export function readKmoniDotSize(){try{const n=Number(localStorage.getItem(KMONI_DOT_SIZE_KEY));return Number.isFinite(n)&&n>=1&&n<=8?n:2.5}catch{return 2.5}}
const kmoniDotRadius=(size:number)=>['interpolate',['linear'],['zoom'],3,size*.68,5,size,8,size*1.6] as any;
export function kmoniHasCurrentDetection(state:KmoniState){const time=Date.parse(state.time);const age=Date.now()-time;return state.detected&&!state.stale&&!state.error&&Number.isFinite(time)&&age>=-5000&&age<KMONI_FRESH_MS}
export function useKmoni(map:RefObject<GLMap|null>,ready:boolean,enabled:boolean,visible=true,source:KmoniSource='kmoni'){
 const visibleRef=useRef(visible);visibleRef.current=visible;
 const [state,setState]=useState<KmoniState>({time:'',error:'',stale:true,points:[],detected:false,detectionIntensity:0,source});
 useEffect(()=>{
  const m=map.current;if(!ready||!m||!enabled)return;
  setState({time:'',error:'',stale:true,points:[],detected:false,detectionIntensity:0,source});
  let stopped=false;
  let timer:ReturnType<typeof setTimeout>|undefined;
  let request:AbortController|undefined;
  let retryImmediately=false;
  let lastTime='';let paintedStale=false;let candidateKey='';let candidateFrames=0;let candidatePeak=0;let belowThresholdFrames=0;let confirmed=false;let confirmedPeak=0;
  m.addSource('kmoni-stations',{type:'geojson',data:{type:'FeatureCollection',features:[]}});
  const setDotSize=(size:number)=>{if(m.getLayer('kmoni-dots'))m.setPaintProperty('kmoni-dots','circle-radius',kmoniDotRadius(size))};
  m.addLayer({id:'kmoni-dots',type:'circle',source:'kmoni-stations',paint:{'circle-radius':kmoniDotRadius(readKmoniDotSize()),'circle-color':['get','color'],'circle-stroke-color':'#111820','circle-stroke-width':1,'circle-opacity':1}});
  m.addLayer({id:'kmoni-focus',type:'circle',source:'kmoni-stations',filter:['==',['get','id'],'__no_station__'],paint:{'circle-radius':12,'circle-color':'rgba(0,0,0,0)','circle-stroke-color':'#ffffff','circle-stroke-width':3,'circle-opacity':1}});
  const onDotSize=(event:Event)=>setDotSize(Number((event as CustomEvent).detail));window.addEventListener(KMONI_DOT_SIZE_EVENT,onDotSize);
  const paintFreshness=(isStale:boolean)=>{if(paintedStale===isStale)return;paintedStale=isStale;if(m.getLayer('kmoni-dots'))m.setPaintProperty('kmoni-dots','circle-color',isStale?'#6d737c':['get','color']);if(isStale&&m.getSource('kmoni-stations'))(m.getSource('kmoni-stations') as GeoJSONSource).setData({type:'FeatureCollection',features:[]})};const stale=()=>{paintFreshness(true);candidateKey='';candidateFrames=0;belowThresholdFrames=0;confirmed=false;confirmedPeak=0};
  const poll=async()=>{
   clearTimeout(timer);
   if(stopped||document.hidden||request)return;
   const currentRequest=new AbortController();
   request=currentRequest;
   const deadline=setTimeout(()=>currentRequest.abort(),KMONI_REQUEST_TIMEOUT_MS);
   try{
    const r=await fetch('/api/kmoni?source='+source,{signal:currentRequest.signal,cache:'no-store'});if(!r.ok)throw Error(kmoniSourceName(source)+' service unavailable');
    const next:KmoniState=await r.json();if(!Array.isArray(next.points))throw Error('Invalid '+kmoniSourceName(source)+' response');if(stopped)return;
    if(next.stale)stale();
    else if(next.time!==lastTime){
     const frameTime=Date.parse(next.time);const age=Date.now()-frameTime;const frameValid=next.stale===false&&Number.isFinite(frameTime)&&age>=-5000&&age<KMONI_FRESH_MS;const cluster=frameValid?kmoniDetectionCluster(next.points):undefined;
     if(cluster){
      const sameCluster=candidateFrames>0&&cluster.signature===candidateKey;
      candidateFrames=sameCluster?candidateFrames+1:1;
      candidatePeak=sameCluster?Math.max(candidatePeak,cluster.peak):cluster.peak;
      candidateKey=cluster.signature;
      belowThresholdFrames=0;
      if(candidateFrames>=3){
       confirmed=true;
       confirmedPeak=Math.max(confirmedPeak,candidatePeak);
      }
     }
     else{candidateFrames=0;candidateKey='';if(!frameValid){belowThresholdFrames=0;confirmed=false;confirmedPeak=0}else if(confirmed&&++belowThresholdFrames>=3){confirmed=false;confirmedPeak=0}}
    }
    const current={...next,detected:confirmed,detectionIntensity:confirmed?confirmedPeak:0};
    setState(previous=>previous.time===current.time&&previous.stale===current.stale&&previous.error===current.error&&previous.detected===current.detected&&previous.detectionIntensity===current.detectionIntensity?previous:current);
    if(!next.stale&&(next.time!==lastTime||paintedStale)){
     (m.getSource('kmoni-stations') as GeoJSONSource).setData({type:'FeatureCollection',features:next.points.map(p=>({type:'Feature',id:p.id,geometry:{type:'Point',coordinates:[p.lon,p.lat]},properties:{id:p.id,name:p.name,color:p.available?p.color:'#6d737c',available:p.available,intensity:p.intensity}}))});
     if(m.getLayer('kmoni-dots')){m.setLayoutProperty('kmoni-dots','visibility',visibleRef.current?'visible':'none');m.moveLayer('kmoni-dots')}
     if(m.getLayer('kmoni-focus')){m.setLayoutProperty('kmoni-focus','visibility',visibleRef.current?'visible':'none');m.moveLayer('kmoni-focus')}
     lastTime=next.time;
    }
    paintFreshness(next.stale);
   }catch(e){
    if(!stopped&&!document.hidden){
     const error=currentRequest.signal.aborted?'Kmoni request timed out':(e as Error).message;
     setState(s=>({...s,error,stale:true,detected:false,detectionIntensity:0}));
     stale();
    }
   }finally{
    clearTimeout(deadline);
    request=undefined;
    if(!stopped&&!document.hidden)timer=setTimeout(poll,retryImmediately?0:KMONI_POLL_INTERVAL_MS);
    retryImmediately=false;
   }
  };
  const reconnect=()=>{
   if(stopped||document.hidden)return;
   if(request){retryImmediately=true;return}
   void poll();
  };
  const onVisibilityChange=()=>{
   if(document.hidden){clearTimeout(timer);stale();return}
   reconnect();
  };
  document.addEventListener('visibilitychange',onVisibilityChange);
  window.addEventListener('online',reconnect);
  void poll();
  return()=>{
   stopped=true;
   request?.abort();
   clearTimeout(timer);
   document.removeEventListener('visibilitychange',onVisibilityChange);
   window.removeEventListener('online',reconnect);
   window.removeEventListener(KMONI_DOT_SIZE_EVENT,onDotSize);
   if(m.getLayer('kmoni-focus'))m.removeLayer('kmoni-focus');
   if(m.getLayer('kmoni-dots'))m.removeLayer('kmoni-dots');
   if(m.getSource('kmoni-stations'))m.removeSource('kmoni-stations');
  };
 },[ready,enabled,source]);
 useEffect(()=>{const m=map.current;if(ready&&enabled&&m?.getLayer('kmoni-dots')){m.setLayoutProperty('kmoni-dots','visibility',visible?'visible':'none');if(m.getLayer('kmoni-focus'))m.setLayoutProperty('kmoni-focus','visibility',visible?'visible':'none');if(visible){m.moveLayer('kmoni-dots');if(m.getLayer('kmoni-focus'))m.moveLayer('kmoni-focus')}}},[ready,enabled,visible]);
 return state;
}
export function KmoniStatus({state,ja}:{state:KmoniState;ja:boolean}){
 const fresh=!state.stale&&!state.error;const time=state.time&&!state.time.startsWith('0001')?new Date(state.time).toLocaleTimeString(ja?'ja-JP':'en-GB',{timeZone:'Asia/Tokyo',hour12:false}):'—';
 const label=kmoniSourceName(state.source);const href='https://www.kmoni.bosai.go.jp/';
 return <div className="kmoni-status" title={state.error||(ja?`防災科研 ${label} の地表リアルタイム震度。灰色は未受信・更新停止。`:`NIED ${label} surface real-time intensity. Gray means unavailable or stale.`)} role="status"><i style={{background:fresh?'#73d5ac':'#d5b16b'}}/><a href={href} target="_blank" rel="noreferrer">{label} · NIED</a><span>{fresh?(ja?'受信中':'Receiving'):(ja?'受信待ち・更新遅延':'Waiting / stale')} · {time} JST</span></div>;
}

export function KmoniClock({state,ja}:{state:KmoniState;ja:boolean}){
 const parsed=state.time?.startsWith('0001-')?NaN:Date.parse(state.time);
 const stamp=Number.isFinite(parsed)?new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Tokyo',year:'numeric',month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit',second:'2-digit',hourCycle:'h23'}).format(new Date(parsed)).replaceAll('-','/').replace(',',''):'----/--/-- --:--:--';
 return <div className="kmoni-clock" title={state.error||undefined} aria-label={ja?'Kmoni 時刻':'Kmoni time'}><small>{ja?'KMONI 時刻':'KMONI TIME'}</small><time dateTime={Number.isFinite(parsed)?new Date(parsed).toISOString():undefined}>{stamp}</time></div>;
}
