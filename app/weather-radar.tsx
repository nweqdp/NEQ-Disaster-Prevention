import {useEffect,useState,type RefObject} from 'react';
import type {Map as GLMap,RasterTileSource} from 'maplibre-gl';

type RadarFrame={basetime:string;validtime:string};
export type RadarStatus={loading:boolean;updated:string;error:string};
const TIMES_URL='/api/radar/times';
const TILE_URL=(frame:RadarFrame)=>`/api/radar/tiles/${frame.basetime}/${frame.validtime}/{z}/{x}/{y}.png`;
const layerId='jma-radar-layer';
const sourceId='jma-radar';

function removeRadar(map:GLMap){
 if(map.getLayer(layerId))map.removeLayer(layerId);
 if(map.getSource(sourceId))map.removeSource(sourceId);
}

export function useWeatherRadar(map:RefObject<GLMap|null>,ready:boolean,enabled:boolean){
 const [status,setStatus]=useState<RadarStatus>({loading:false,updated:'',error:''});
 useEffect(()=>{
  const m=map.current;
  if(!enabled||!ready||!m){if(m)removeRadar(m);setStatus({loading:false,updated:'',error:''});return}
  let stopped=false;
  let lastFrame='';
  const update=async()=>{
   if(stopped)return;
   setStatus(current=>({...current,loading:!lastFrame,error:''}));
   try{
    const response=await fetch(TIMES_URL,{cache:'no-store'});
    if(!response.ok)throw Error(`JMA radar time list unavailable (${response.status})`);
    const frame=await response.json() as RadarFrame;
    if(!/^\d{14}$/.test(frame.basetime)||!/^\d{14}$/.test(frame.validtime))throw Error('JMA radar time list was invalid');
    const key=`${frame.basetime}/${frame.validtime}`;
    if(stopped)return;
    if(lastFrame!==key){
     const tiles=[TILE_URL(frame)];
     const source=m.getSource(sourceId) as RasterTileSource|undefined;
     if(source)source.setTiles(tiles);
     else{
      // Use the full published zoom range; the proxy falls back only when a
      // requested tile is missing or is an empty odd-zoom placeholder.
      m.addSource(sourceId,{type:'raster',tiles,tileSize:256,minzoom:4,maxzoom:9,attribution:'<a href="https://www.jma.go.jp/bosai/nowc/" target="_blank" rel="noopener">JMA High-resolution Precipitation Nowcasts</a>'});
      m.addLayer({id:layerId,type:'raster',source:sourceId,paint:{'raster-opacity':0.82,'raster-fade-duration':0,'raster-resampling':'linear'}},'borders');
     }
     lastFrame=key;
    }
    setStatus({loading:false,updated:frame.validtime,error:''});
   }catch(error){
    if(!stopped)setStatus(current=>({...current,loading:false,error:error instanceof Error?error.message:'JMA radar unavailable'}));
   }
  };
  void update();
  const timer=setInterval(()=>{if(!document.hidden)void update()},60_000);
  return()=>{stopped=true;clearInterval(timer);removeRadar(m)};
 },[enabled,ready,map]);
 return status;
}

export function formatRadarTime(value:string,language:'en'|'ja'){
 if(!value)return '';
 const iso=`${value.slice(0,4)}-${value.slice(4,6)}-${value.slice(6,8)}T${value.slice(8,10)}:${value.slice(10,12)}:${value.slice(12,14)}Z`;
 return new Intl.DateTimeFormat(language==='ja'?'ja-JP':'en-GB',{timeZone:'Asia/Tokyo',hour:'2-digit',minute:'2-digit',day:'2-digit',month:'short'}).format(new Date(iso))+' JST';
}
