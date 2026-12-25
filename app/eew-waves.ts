import {useEffect,type RefObject} from 'react';
import type {Map as GLMap,GeoJSONSource} from 'maplibre-gl';
import type {FeatureCollection,Geometry} from 'geojson';
import type {EEWReport} from './eew';
// Illustrative homogeneous-medium speeds, not JMA travel-time forecasts.
export const waveSpeeds={P:6,S:3.5};
export const eewMagnitudeBands=[
 {label:'1–3.9',color:'#36c98f'},
 {label:'4–4.9',color:'#f2cd46'},
 {label:'5–5.9',color:'#ff963c'},
 {label:'6–6.9',color:'#ed3b32'},
 {label:'7+',color:'#c026d3'},
] as const;
export function magnitudeColor(magnitude:number|null|undefined){
 if(magnitude==null||!Number.isFinite(magnitude))return '#ffa348';
 if(magnitude<4)return eewMagnitudeBands[0].color;
 if(magnitude<5)return eewMagnitudeBands[1].color;
 if(magnitude<6)return eewMagnitudeBands[2].color;
 if(magnitude<7)return eewMagnitudeBands[3].color;
 return eewMagnitudeBands[4].color;
}
export function waveRadius(seconds:number,depth:number,speed:number){
 if(!Number.isFinite(seconds)||!Number.isFinite(depth)||seconds<0||depth<0||speed<=0)return 0;
 const distance=seconds*speed;return distance>depth?Math.sqrt(distance*distance-depth*depth):0;
}
export function waveCircle(center:[number,number],radius:number):[number,number][]{
 const rad=Math.PI/180,lat=center[1]*rad,lon=center[0]*rad,d=radius/6371;
 const points:[number,number][]=[];
 for(let i=0;i<=128;i++){const bearing=i/128*2*Math.PI;const y=Math.asin(Math.sin(lat)*Math.cos(d)+Math.cos(lat)*Math.sin(d)*Math.cos(bearing));const x=lon+Math.atan2(Math.sin(bearing)*Math.sin(d)*Math.cos(lat),Math.cos(d)-Math.sin(lat)*Math.sin(y));points.push([x/rad,y/rad])}return points;
}
export function waveFeatures(report:EEWReport|undefined,now:number):FeatureCollection<Geometry>{
 const features:FeatureCollection<Geometry>={type:'FeatureCollection',features:[]};
 if(!report||report.plum||report.cancelled||!report.position||!report.position.every(Number.isFinite)||report.depth==null||!Number.isFinite(report.depth)||report.depth<0||!report.origin)return features;
 const seconds=(now-Date.parse(report.origin))/1000;if(!Number.isFinite(seconds)||seconds<0||seconds>600)return features;
 const sColor=magnitudeColor(report.magnitude);
 const pRadius=waveRadius(seconds,report.depth,waveSpeeds.P);
 if(pRadius>.05)features.features.push({type:'Feature',geometry:{type:'LineString',coordinates:waveCircle(report.position,pRadius)},properties:{wave:'P',color:'#53ddff'}});
 const sRadius=waveRadius(seconds,report.depth,waveSpeeds.S);
 if(sRadius>.05){
  const ring=waveCircle(report.position,sRadius);
  features.features.push({type:'Feature',geometry:{type:'Polygon',coordinates:[ring]},properties:{wave:'S-area',color:sColor}});
  features.features.push({type:'Feature',geometry:{type:'LineString',coordinates:ring},properties:{wave:'S',color:sColor}});
 }
 return features;
}
export function useEEWWaves(map:RefObject<GLMap|null>,ready:boolean,report:EEWReport|undefined){
 useEffect(()=>{const m=map.current;if(!ready||!m||!report||report.plum||report.cancelled)return;
 m.addSource('eew-waves',{type:'geojson',data:waveFeatures(report,Date.now())});
 m.addLayer({id:'eew-s-wave-fill',type:'fill',source:'eew-waves',filter:['==',['get','wave'],'S-area'],paint:{'fill-color':['get','color'],'fill-opacity':.34}});
 m.addLayer({id:'eew-p-wave',type:'line',source:'eew-waves',filter:['==',['get','wave'],'P'],paint:{'line-color':'#53ddff','line-width':2,'line-dasharray':[3,2]}});
 m.addLayer({id:'eew-s-wave',type:'line',source:'eew-waves',filter:['==',['get','wave'],'S'],paint:{'line-color':['get','color'],'line-width':3}});
 // Ten updates per second; geographic radius does not depend on zoom.
 const timer=setInterval(()=>{if(document.hidden)return;const src=m.getSource('eew-waves') as GeoJSONSource|undefined;src?.setData(waveFeatures(report,Date.now()))},100);
 return()=>{clearInterval(timer);for(const id of ['eew-p-wave','eew-s-wave','eew-s-wave-fill'])if(m.getLayer(id))m.removeLayer(id);if(m.getSource('eew-waves'))m.removeSource('eew-waves')};
 },[ready,report?.id,report?.serial,report?.issued,report?.origin,report?.depth,report?.plum,report?.cancelled,report?.position?.[0],report?.position?.[1]]);
}




