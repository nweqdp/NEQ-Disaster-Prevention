import {useEffect,useRef,type RefObject} from 'react';
import type {Map as GLMap,Marker,GeoJSONSource} from 'maplibre-gl';
import type {Feature,FeatureCollection,Geometry} from 'geojson';
import type {Language} from './language';

export type TyphoonPoint={time:string;position:[number,number]|null;radius:number;class:string;pressure:string;wind:string;gust:string;direction:string;speed:string;location:string};
export type Typhoon={id:string;name:string;nameKana:string;number:string;time:string;issued:string;position:[number,number]|null;coordinate:string;location:string;pressure:string;wind:string;gust:string;class:string;scale:string;intensity:string;direction:string;speed:string;forecast:TyphoonPoint[];history:TyphoonPoint[];windAreas:{type:string;axes:{direction:string;radius:number}[]}[];speech:string};
export function isExtratropical(ty:Pick<Typhoon,'class'>){const value=String(ty.class||'').toUpperCase();return value.includes('温帯低気圧')||value.includes('(EX)')}
export function typhoonName(ty:Typhoon,language:Language){const n=Number(ty.number)%100;const name=language==='ja'?(ty.nameKana||ty.name):ty.name;if(isExtratropical(ty)){const former=n?(language==='ja'?`台風第${n}号`:`Typhoon ${n}`):'';return language==='ja'?`温帯低気圧${former?'（元'+former+(name?'・'+name:'')+'）':''}`:`Extratropical low${former?' (formerly '+former+(name?' · '+name:'')+')':''}`}const prefix=n?(language==='ja'?`台風第${n}号`:`Typhoon ${n}`):(language==='ja'?'熱帯低気圧':'Tropical depression');return prefix+(name?' · '+name:'')}
export function typhoonReportHeading(ty:Typhoon,language:Language){const n=Number(ty.number)%100;const issued=new Date(ty.issued);if(!n||!Number.isFinite(issued.getTime()))return typhoonName(ty,language);if(language==='ja')return `台風第${n}号実況・予報 ${new Intl.DateTimeFormat('ja-JP',{timeZone:'Asia/Tokyo',year:'numeric',month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit',hourCycle:'h23'}).format(issued)}`;const parts=new Intl.DateTimeFormat('en-US',{timeZone:'Asia/Tokyo',hour:'numeric',minute:'2-digit',month:'numeric',day:'numeric',hour12:false}).formatToParts(issued);const get=(type:string)=>parts.find(part=>part.type===type)?.value||'';return `Typhoon No.${n} Report-${Number(get('hour'))}:${get('minute')}, ${get('month')}/${get('day')}`}
export function typhoonDowngradeText(ty:Typhoon,language:Language){const n=Number(ty.number)%100;const name=language==='ja'?(ty.nameKana||ty.name):ty.name;const former=n?(language==='ja'?`台風第${n}号`:`Typhoon No.${n}`):(language==='ja'?'台風':'Typhoon');const label=name?`（${name}）`:'';return language==='ja'?`${former}${label}は、温帯低気圧に変わりました。`:`${former}${name?` (${name})`:''} has been downgraded to an extra-tropical low/depression.`}
export async function focusTyphoon(id:string){const r=await fetch('/api/typhoon-focus',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id})});if(!r.ok)throw Error('Typhoon detail service unavailable')}
const rad=Math.PI/180;
export function destination(p:[number,number],km:number,bearing:number):[number,number]{const d=km/6371.0088,b=bearing*rad,lat=p[1]*rad,lon=p[0]*rad;const y=Math.asin(Math.sin(lat)*Math.cos(d)+Math.cos(lat)*Math.sin(d)*Math.cos(b));const x=lon+Math.atan2(Math.sin(b)*Math.sin(d)*Math.cos(lat),Math.cos(d)-Math.sin(lat)*Math.sin(y));return [x/rad,y/rad]}
function unwrap(p:[number,number],around:number):[number,number]{let x=p[0];while(x-around>180)x-=360;while(x-around< -180)x+=360;return [x,p[1]]}
function ring(p:[number,number],radius:number){return Array.from({length:121},(_,i)=>unwrap(destination(p,radius,i*3),p[0]))}
const bearings:Record<string,number>={'北':0,'北東':45,'東':90,'南東':135,'南':180,'南西':225,'西':270,'北西':315};
export function typhoonFeatures(typhoons:Typhoon[]):FeatureCollection{
 const features:Feature<Geometry>[]=[];const add=(kind:string,coordinates:number[][])=>{if(coordinates.length>1)features.push({type:'Feature',properties:{kind},geometry:{type:'LineString',coordinates}})};
 for(const ty of typhoons){if(!ty.position)continue;const current=ty.position;
  add('history',[...(ty.history||[]).filter(p=>p.position).map(p=>unwrap(p.position!,current[0])),current]);
  add('track',[current,...(ty.forecast||[]).filter(p=>p.position).map(p=>unwrap(p.position!,current[0]))]);
  for(const p of ty.forecast||[]){if(p.position&&p.radius>0&&p.radius<5000)add('forecast',ring(unwrap(p.position,current[0]),p.radius))}
  for(const area of ty.windAreas||[]){if(!area.axes.length)continue;const first=area.axes[0];let center=current,radius=first.radius;
   if(area.axes.length>1){const second=area.axes[1];const direction=bearings[first.direction];const opposite=bearings[second.direction];if(direction===undefined||opposite===undefined||Math.abs(direction-opposite)!==180)continue;radius=(first.radius+second.radius)/2;center=destination(current,(first.radius-second.radius)/2,direction)}
   if(radius>0)add(area.type==='強風域'?'gale':'storm',ring(center,radius));
  }
 }
 return {type:'FeatureCollection',features};
}
export function useTyphoonMap(map:RefObject<GLMap|null>,ready:boolean,typhoons:Typhoon[],language:Language,onError:(message:string)=>void){
 const markers=useRef<Marker[]>([]);
 useEffect(()=>{if(!ready||!map.current)return;const m=map.current;let disposed=false;
  import('maplibre-gl').then(lib=>{if(disposed)return;
   if(!m.getSource('typhoons')){m.addSource('typhoons',{type:'geojson',data:{type:'FeatureCollection',features:[]}});
    for(const [kind,color,width,dash] of [['history','#5598ff',2,null],['track','#ffffff',1.3,null],['gale','#f2e700',2,null],['storm','#ff6547',2,null],['forecast','#ffffff',1.5,[3,2]]] as const){m.addLayer({id:'typhoon-'+kind,type:'line',source:'typhoons',filter:['==',['get','kind'],kind],paint:{'line-color':color,'line-width':width,...(dash?{'line-dasharray':[...dash]}:{})}})}
   }
   (m.getSource('typhoons') as GeoJSONSource).setData(typhoonFeatures(typhoons));
   for(const ty of typhoons){if(!ty.position)continue;
    const button=document.createElement('button');button.type='button';button.className='typhoon-marker';button.setAttribute('aria-label',typhoonName(ty,language));
    const cross=document.createElement('span');cross.className='typhoon-center';cross.textContent='×';cross.setAttribute('aria-hidden','true');const label=document.createElement('span');label.className='typhoon-map-name';label.textContent=typhoonName(ty,language);button.append(cross,label);
    button.addEventListener('click',e=>{e.stopPropagation();focusTyphoon(ty.id).then(()=>onError('')).catch(()=>onError(language==='ja'?'台風の詳細を開けません。':'Could not open typhoon details.'))});
    markers.current.push(new lib.Marker({element:button,anchor:'left',offset:[-10,0]}).setLngLat(ty.position).addTo(m));
    for(const p of ty.forecast||[]){if(!p.position)continue;const el=document.createElement('span');el.className='typhoon-time-label';el.textContent=new Date(p.time).toLocaleString(language==='ja'?'ja-JP':'en-GB',{timeZone:'UTC',month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit'})+' UTC';markers.current.push(new lib.Marker({element:el,anchor:'left',offset:[7,3]}).setLngLat(p.position).addTo(m))}
   }
  }).catch(()=>onError(language==='ja'?'台風の地図を描画できません。':'Could not draw typhoon data.'));
  return()=>{disposed=true;markers.current.forEach(m=>m.remove());markers.current=[]};
 },[map,ready,typhoons,language,onError]);
}

export function TyphoonDetails({ty,language}:{ty:Typhoon;language:Language}){
 const ja=language==='ja';const missing=ja?'情報なし':'Not provided';const value=(s:string,unit='')=>s?s+unit:missing;
 const rows=[[ja?'階級':'Grade',value(ty.class)],[ja?'大きさ':'Scale',value(ty.scale)],[ja?'強さ':'Intensity',value(ty.intensity)],[ja?'中心気圧':'Central pressure',value(ty.pressure,' hPa')],[ja?'最大風速':'Maximum sustained wind',value(ty.wind,' m/s')],[ja?'最大瞬間風速':'Maximum gust',value(ty.gust,' m/s')],[ja?'移動方向':'Direction',value(ty.direction)],[ja?'移動速度':'Movement speed',value(ty.speed,/^\d/.test(ty.speed)?' km/h':'')]];
 return <><h3>{isExtratropical(ty)?typhoonReportHeading(ty,language):typhoonName(ty,language)}</h3><p className="timestamp">{ja?'実況時刻':'Observation'}: {new Date(ty.time).toLocaleString(ja?'ja-JP':'en-GB',{timeZone:'Asia/Tokyo'})} JST</p><p className="jma-explanation" lang={isExtratropical(ty)&&!ja?'en':'ja'}>{isExtratropical(ty)?typhoonDowngradeText(ty,language):ty.speech}</p><dl className="typhoon-details">{rows.map(([label,val])=><div key={label}><dt>{label}</dt><dd>{val}</dd></div>)}</dl><p className="fine-print">{ja?'黄：強風域、赤：暴風域、白破線：予報円、白実線：予報中心の経路、青：受信済みの過去の経路。予報円は中心が入る確率70%の範囲です。':'Yellow: gale area. Red: storm area. Dashed white: 70% probability circles for the center. White line: forecast centers. Blue: received past track.'}</p>{!!ty.forecast?.length&&<><h2 className="forecast-heading">{ja?'今後の予報':'Forecast'}</h2>{ty.forecast.map(p=><article className="forecast-row" key={p.time}><time>{new Date(p.time).toLocaleString(ja?'ja-JP':'en-GB',{timeZone:'Asia/Tokyo',month:'short',day:'2-digit',hour:'2-digit',minute:'2-digit'})} JST</time><span>{p.class} · {value(p.pressure,' hPa')} · {value(p.wind,' m/s')}</span><span>{p.direction} {value(p.speed,/^\d/.test(p.speed)?' km/h':'')}</span></article>)}</>}</>;
}
