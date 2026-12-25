import {useEffect,useRef,useState,type RefObject} from 'react';
import type {Map as GLMap} from 'maplibre-gl';
import {KMONI_FRESH_MS,kmoniDetectionCluster,type KmoniState} from './kmoni';
export const kmoniCategories=['','1','2','3','4','5-','5+','6-','6+','7'];
export function intensityRank(value:number){if(!Number.isFinite(value)||value<0.5)return 0;return value<1.5?1:value<2.5?2:value<3.5?3:value<4.5?4:value<5?5:value<5.5?6:value<6?7:value<6.5?8:9}
export function kmoniIntensityLabel(value:number,ja:boolean){
 const label=kmoniCategories[intensityRank(value)]||'0';
 return ja?label.replace('-','弱').replace('+','強'):label;
}
export function useKmoniAlerts(map:RefObject<GLMap|null>,state:KmoniState,enabled:boolean,otherFocus:boolean){
 const [error,setError]=useState('');const [episode,setEpisode]=useState(0);
 const tracker=useRef({peak:0,quiet:0,last:'',signature:'',focusPending:false});
 const camera=useRef<{center:[number,number];zoom:number;bearing:number;pitch:number}|null>(null);
 const focusedStation=useRef<string|undefined>(undefined);
 const end=useRef<ReturnType<typeof setTimeout>|undefined>(undefined);
 const clearStationFocus=()=>{const m=map.current;focusedStation.current=undefined;if(m?.getLayer('kmoni-focus'))m.setFilter('kmoni-focus',['==',['get','id'],'__no_station__'])};
 const restore=()=>{clearTimeout(end.current);clearStationFocus();const c=camera.current;camera.current=null;if(c)map.current?.easeTo({...c,duration:600})};
 useEffect(()=>{if(!enabled){restore();tracker.current={peak:0,quiet:0,last:'',signature:'',focusPending:false}}return()=>{}},[enabled]);
 useEffect(()=>{if(otherFocus){clearTimeout(end.current);camera.current=null;clearStationFocus();if(tracker.current.peak>0)tracker.current.focusPending=true}},[otherFocus]);
 useEffect(()=>()=>{clearTimeout(end.current)},[]);
 useEffect(()=>{
  if(!enabled)return;
  const t=tracker.current;
  if(state.stale||state.error||!state.time||Date.now()-Date.parse(state.time)>KMONI_FRESH_MS){restore();t.peak=0;t.quiet=0;t.last='';t.signature='';t.focusPending=false;return}
  if(t.last===state.time&&!t.focusPending)return;if(Date.parse(state.time)-Date.parse(t.last)>3000)t.quiet=0;t.last=state.time;
  const cluster=state.detected?kmoniDetectionCluster(state.points):undefined;
  const rank=cluster?intensityRank(state.detectionIntensity):0;
  if(!cluster){if(!t.quiet)t.quiet=Date.parse(state.time);if(Date.parse(state.time)-t.quiet>=3000){t.peak=0;t.signature='';t.focusPending=false;restore()}return}
  t.quiet=0;const escalated=rank>t.peak;const newCluster=!!cluster&&cluster.signature!==t.signature;if(cluster)t.signature=cluster.signature;if(escalated){t.peak=rank;setEpisode(n=>n+1);setError('');fetch('/api/sounds',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({key:'kmoni-'+kmoniCategories[rank],trigger:true})}).then(async r=>{if(!r.ok)throw Error(await r.text())}).catch(e=>setError(String(e)))}
  if(escalated||newCluster)t.focusPending=true;
  const m=map.current;if(!m||otherFocus)return;
  if(!t.focusPending)return;
  t.focusPending=false;
  if(!camera.current){const c=m.getCenter();camera.current={center:[c.lng,c.lat],zoom:m.getZoom(),bearing:m.getBearing(),pitch:m.getPitch()}}
  const station=cluster?.station;if(!station)return;
  clearStationFocus();focusedStation.current=station.id;
  if(m.getLayer('kmoni-focus')){m.setFilter('kmoni-focus',['==',['get','id'],station.id]);m.moveLayer('kmoni-dots');m.moveLayer('kmoni-focus')}
  // Center the map on the strongest validated station itself, rather than the
  // weighted center of a cluster, so the user can identify the detecting site.
  m.easeTo({center:[station.lon,station.lat],zoom:9,bearing:0,pitch:0,duration:800});
  clearTimeout(end.current);
 },[state,enabled,otherFocus]);
 return {error,episode};
}
