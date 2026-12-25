import {useEffect,useRef,type RefObject} from 'react';
import type {GeoJSONSource,Map as GLMap,MapLayerMouseEvent,Popup} from 'maplibre-gl';
import type {WarningData} from './warning-panel';
import {severityColors} from './warning-panel';

type CityProperties={code:string;name?:string;severity?:number};
type CityCollection=GeoJSON.FeatureCollection<GeoJSON.Geometry,CityProperties>;
let cityBoundaries:Promise<CityCollection>|undefined;
function loadCityBoundaries(){
 return cityBoundaries??=fetch('/data/earthquake-cities.json').then(async response=>{
  if(!response.ok)throw Error('City warning boundaries unavailable');
  const geo=await response.json() as CityCollection;
  if(!Array.isArray(geo.features))throw Error('Invalid city warning boundaries');
  return geo;
 }).catch(error=>{cityBoundaries=undefined;throw error});
}

export function useMunicipalMap(map:RefObject<GLMap|null>,ready:boolean,data:WarningData|null,enabled:boolean,onError:(message:string)=>void){
 const latest=useRef({data,onError});
 latest.current={data,onError};
 const boundaries=useRef<CityCollection|null>(null);
 const popup=useRef<Popup|null>(null);

 useEffect(()=>{
  const m=map.current;
  if(!ready||!m||!enabled)return;
  let stopped=false;
  const paint=()=>{
   const base=boundaries.current;
   const source=m.getSource('weather-cities') as GeoJSONSource|undefined;
   if(!base||!source)return;
   const severityByCode=new Map<string,number>();
   const severityByPrefix=new Map<string,number>();
   for(const prefecture of latest.current.data?.prefectures||[])for(const alert of prefecture.alerts){
    const code=String(alert.areaCode||'');
    if(alert.severity<=0||!/^[0-9]{5,7}$/.test(code))continue;
    if(code.length===5)severityByPrefix.set(code,Math.max(severityByPrefix.get(code)||0,alert.severity));
    else severityByCode.set(code,Math.max(severityByCode.get(code)||0,alert.severity));
   }
   const features=base.features.flatMap(feature=>{
    const code=String(feature.properties?.code||'');
    const severity=Math.max(severityByCode.get(code)||0,severityByPrefix.get(code.slice(0,5))||0);
    return severity?[{...feature,properties:{...feature.properties,code,severity}}]:[];
   });
   source.setData({type:'FeatureCollection',features});
   const hasWarnings=(latest.current.data?.prefectures||[]).some(p=>p.alerts.some(a=>a.severity>0));
   latest.current.onError(hasWarnings&&!features.length?'No city boundary matches the current warning areas.':'');
  };
  const click=async(event:MapLayerMouseEvent)=>{
   const feature=event.features?.[0];
   if(!feature)return;
   popup.current?.remove();
   const code=String(feature.properties?.code||'');
   const rows=(latest.current.data?.prefectures||[]).flatMap(p=>p.alerts.filter(a=>a.areaCode===code||(a.areaCode.length===5&&code.startsWith(a.areaCode))));
   const lib=await import('maplibre-gl');
   if(stopped)return;
   const content=document.createElement('div');
   content.style.cssText='color:#17202a;max-width:280px';
   const title=document.createElement('strong');
   title.textContent=String(feature.properties?.name||code);
   content.append(title);
   const details=document.createElement('p');
   details.textContent=rows.length?[...new Set(rows.map(row=>row.name+' · '+row.area))].join('\n'):'No current warning report for this city';
   content.append(details);
   popup.current=new lib.Popup().setLngLat(event.lngLat).setDOMContent(content).addTo(m);
  };
  const hover=()=>{m.getCanvas().style.cursor='pointer'};
  const leave=()=>{m.getCanvas().style.cursor=''};
  const setup=async()=>{
   try{
    const base=await loadCityBoundaries();
    if(stopped)return;
    boundaries.current=base;
    m.addSource('weather-cities',{type:'geojson',data:{type:'FeatureCollection',features:[]},attribution:'Municipal boundaries: JMA simplified intensity areas'});
    m.addLayer({id:'weather-cities-fill',type:'fill',source:'weather-cities',paint:{'fill-color':['match',['get','severity'],1,severityColors[1],2,severityColors[2],3,severityColors[3],4,severityColors[4],'#3d4048'],'fill-opacity':.86}},'borders');
    m.addLayer({id:'weather-cities-outline',type:'line',source:'weather-cities',paint:{'line-color':'#28303a','line-width':['interpolate',['linear'],['zoom'],3,.35,7,.75],'line-opacity':.9}},'borders');
    m.on('click','weather-cities-fill',click);
    m.on('mouseenter','weather-cities-fill',hover);
    m.on('mouseleave','weather-cities-fill',leave);
    paint();
   }catch(error){if(!stopped)latest.current.onError(String(error))}
  };
  void setup();
  return()=>{
   stopped=true;
   popup.current?.remove();popup.current=null;
   m.off('click','weather-cities-fill',click);
   m.off('mouseenter','weather-cities-fill',hover);
   m.off('mouseleave','weather-cities-fill',leave);
   m.getCanvas().style.cursor='';
   if(m.getLayer('weather-cities-outline'))m.removeLayer('weather-cities-outline');
   if(m.getLayer('weather-cities-fill'))m.removeLayer('weather-cities-fill');
   if(m.getSource('weather-cities'))m.removeSource('weather-cities');
   boundaries.current=null;
  };
 },[ready,enabled,map]);

 useEffect(()=>{
  if(!ready||!enabled)return;
  const m=map.current;
  if(m?.getSource('weather-cities')&&boundaries.current){
   const base=boundaries.current;
   const severityByCode=new Map<string,number>();
   const severityByPrefix=new Map<string,number>();
   for(const prefecture of data?.prefectures||[])for(const alert of prefecture.alerts){
    const code=String(alert.areaCode||'');
    if(alert.severity<=0||!/^[0-9]{5,7}$/.test(code))continue;
    if(code.length===5)severityByPrefix.set(code,Math.max(severityByPrefix.get(code)||0,alert.severity));
    else severityByCode.set(code,Math.max(severityByCode.get(code)||0,alert.severity));
   }
   const features=base.features.flatMap(feature=>{
    const code=String(feature.properties?.code||'');
    const severity=Math.max(severityByCode.get(code)||0,severityByPrefix.get(code.slice(0,5))||0);
    return severity?[{...feature,properties:{...feature.properties,code,severity}}]:[];
   });
   (m.getSource('weather-cities') as GeoJSONSource).setData({type:'FeatureCollection',features});
   const hasWarnings=(data?.prefectures||[]).some(p=>p.alerts.some(a=>a.severity>0));
   onError(hasWarnings&&!features.length?'No city boundary matches the current warning areas.':'');
  }
 },[ready,enabled,data,onError,map]);
}
