import {useEffect,useRef,useState,type RefObject} from 'react';
import type {Map as GLMap} from 'maplibre-gl';
import type {Typhoon} from './typhoon-map';
import type {Earthquake} from './earthquake';

import {speakSystem} from './speech-settings';
export type UpdateNotice={id:string;iso:string;kind?:string;earthquake?:Earthquake;typhoon?:Typhoon;name:string;time:string;explanation:string;warnings:string[];areas?:string[];severity:number;speech:string;expires:string;bounds:[number,number,number,number]};
type UpdateState={engine?:string;active:UpdateNotice|null;pending:number;ttsEnabled:boolean;ttsError:string};
export function useUpdateFocus(map:RefObject<GLMap|null>,ready:boolean,onSelect:(iso:string)=>void,hideWeather=false,suspended=false,suspendWeather=false,hideEarthquakes=false){
 const [state,setState]=useState<UpdateState>({active:null,pending:0,ttsEnabled:false,ttsError:''});
 const [error,setError]=useState('');const [remaining,setRemaining]=useState(0);
 const dismissed=useRef('');const [dismissedID,setDismissedID]=useState('');
 const focused=useRef(false);const latest=useRef(state);latest.current=state;
 const returnHome=()=>{map.current?.fitBounds([[122,24],[147,47]],{padding:{left:30,top:65,bottom:window.innerWidth<700?window.innerHeight*.46:35,right:window.innerWidth<700?30:390},duration:500});onSelect('')};
 useEffect(()=>{let stopped=false;let timer:ReturnType<typeof setTimeout>;const abort=new AbortController();const poll=async()=>{try{const r=await fetch('/api/updates',{signal:abort.signal});if(!r.ok)throw Error('Update service unavailable');const next=await r.json();if(!('active' in next))throw Error('Invalid update response');if(!stopped){setState(next);setError('');for(const item of next.speech??[])speakSystem(item)}}catch{if(!stopped)setError('Update service unavailable')}finally{if(!stopped)timer=setTimeout(poll,1000)}};poll();return()=>{stopped=true;abort.abort();clearTimeout(timer)}},[]);
 const available=suspended||state.active?.id===dismissedID?null:state.active;
 const earthquakeNotice=available?.earthquake?available:null;
 const active=hideEarthquakes&&earthquakeNotice?null:((hideWeather||suspendWeather)&&available&&!available.earthquake&&!available.typhoon)?null:available;
 useEffect(()=>{
  if(!ready||!map.current)return;
  const n=active;
  if(!n||n.id===dismissed.current||Date.parse(n.expires)<=Date.now())return;
  const [w,s,e,north]=n.bounds||[];
  const validBounds=[w,s,e,north].every(Number.isFinite)&&w<e&&s<north;
  focused.current=true;onSelect(n.iso);
  const right=window.innerWidth<700?25:window.innerWidth>=1000?Math.min(window.innerWidth*.46,680)+60:390;
  // Resize/padding follows the wider explanation panel without recreating the map.
  // Keep the alert framed beside the detail panel. Earthquakes with a known
  // epicenter get a closer local view instead of fitting every reported municipality.
  const padding={left:35,top:70,right,bottom:window.innerWidth<700?window.innerHeight*.46:45};
  const epicenter=n.earthquake?.position;
  if(epicenter&&epicenter.every(Number.isFinite)){
   const [lon,lat]=epicenter;
   map.current.fitBounds([[lon-.42,lat-.32],[lon+.42,lat+.32]],{padding,maxZoom:9,duration:800});
  }else if(validBounds) map.current.fitBounds([[w,s],[e,north]],{padding,maxZoom:7.5,duration:800});
  const finish=()=>{if(focused.current){focused.current=false;setRemaining(0);dismissed.current=n.id;setDismissedID(n.id);returnHome()}};
  const tick=()=>setRemaining(Math.max(0,Math.ceil((Date.parse(n.expires)-Date.now())/1000)));tick();
  const counter=setInterval(tick,1000);const end=setTimeout(finish,Math.max(0,Date.parse(n.expires)-Date.now()));
  return()=>{clearInterval(counter);clearTimeout(end)};
 },[active?.id,ready,hideWeather,suspendWeather]);
 // Handle the server clearing its event before the local expiry timer runs.
 useEffect(()=>{if(suspended||suspendWeather){focused.current=false;return}if(!active&&focused.current){focused.current=false;setRemaining(0);returnHome()}},[active?.id,dismissedID,suspended,suspendWeather]);
 const cancel=()=>{if(state.active){dismissed.current=state.active.id;setDismissedID(state.active.id)}focused.current=false;setRemaining(0);returnHome()};
 useEffect(()=>()=>{focused.current=false},[]);
 return {active,earthquakeNotice,remaining,pending:state.pending,engine:state.engine,ttsEnabled:state.ttsEnabled,ttsError:state.ttsError,error,cancel};
}