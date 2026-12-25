import {useEffect,useRef,useState} from 'react';
import type {Map as GLMap,GeoJSONSource} from 'maplibre-gl';
import type {FeatureCollection,Feature,Geometry} from 'geojson';
import {intensityColors} from './earthquake';
import './eew-simulation.css';

const levels=['0','1','2','3','4','5-','5+','6-','6+','7'];
const captions=['0','1','2','3','4','5弱','5強','6弱','6強','7'];
type Scenario='normal'|'plum'|'cancel';
const stages=[0,6,16,28,40,52,60];
export function simulationReport(seconds:number,scenario:Scenario){
 const stage=stages.filter(t=>seconds>=t).length-1;
 return {stage,issued:stage>0,number:stage,final:seconds>=60,cancelled:scenario==='cancel'&&seconds>=40,plum:scenario==='plum',maximum:[0,4,5,7,8,8,8][stage],magnitude:[0,5.8,6.4,7.0,7.3,7.3,7.3][stage]};
}
// Deliberately synthetic, deterministic visual observations; not a ground-motion model.
export function simulatedRank(lon:number,lat:number,t:number){
 const distance=Math.hypot((lon-141.6)*.8,lat-37.8);
 const arrival=distance*7;
 if(t<arrival)return 0;
 const pulse=Math.max(0,1-Math.max(0,t-arrival-20)/38);
 return Math.min(9,Math.max(0,Math.round((9-distance*2)*pulse)));
}
function center(geometry:any):[number,number]{
 let w=180,s=90,e=-180,n=-90;const walk=(v:any)=>{if(!Array.isArray(v))return;if(typeof v[0]==='number'){w=Math.min(w,v[0]);s=Math.min(s,v[1]);e=Math.max(e,v[0]);n=Math.max(n,v[1])}else v.forEach(walk)};walk(geometry.coordinates);return [(w+e)/2,(s+n)/2];
}
export default function EEWSimulation({ja,onClose}:{ja:boolean;onClose:()=>void}){
 const host=useRef<HTMLDivElement>(null),map=useRef<GLMap|null>(null);
 const [ready,setReady]=useState(false),[error,setError]=useState(''),[seconds,setSeconds]=useState(0),[playing,setPlaying]=useState(false),[speed,setSpeed]=useState(1),[scenario,setScenario]=useState<Scenario>('normal');
 const geometry=useRef<Feature[]>([]);const report=simulationReport(seconds,scenario);
 useEffect(()=>{if(!playing)return;let last=performance.now();const timer=setInterval(()=>{const now=performance.now();const delta=(now-last)/1000;last=now;setSeconds(t=>Math.min(70,t+delta*speed))},100);return()=>clearInterval(timer)},[playing,speed]);
 useEffect(()=>{if(seconds>=70)setPlaying(false)},[seconds]);
 useEffect(()=>{let disposed=false;let instance:GLMap|undefined;const abort=new AbortController();
  Promise.all([import('maplibre-gl'),fetch('/data/earthquake.json',{signal:abort.signal}).then(r=>{if(!r.ok)throw Error('Offline boundaries unavailable');return r.json()})]).then(([lib,fc])=>{
   if(disposed||!host.current)return;
   geometry.current=fc.features.filter((f:Feature)=>{const [x,y]=center(f.geometry);return x>136&&x<146&&y>33&&y<43});
   const m=new lib.Map({container:host.current,style:{version:8,sources:{world:{type:'vector',tiles:[location.origin+'/tiles/{z}/{x}/{y}.pbf'],maxzoom:6}},layers:[{id:'background',type:'background',paint:{'background-color':'#17212b'}},{id:'land',type:'fill',source:'world','source-layer':'regions',paint:{'fill-color':'#343b40'}},{id:'borders',type:'line',source:'world','source-layer':'regions',paint:{'line-color':'#778089','line-width':.6}}]},center:[139,37],zoom:4,minZoom:2,maxZoom:8,attributionControl:false});
   map.current=m;instance=m;
   m.on('load',()=>{
    if(disposed)return;
    for(let rank=0;rank<levels.length;rank++){const canvas=document.createElement('canvas');canvas.width=48;canvas.height=48;const ctx=canvas.getContext('2d')!;ctx.fillStyle=intensityColors[levels[rank]]||'#68757f';ctx.beginPath();ctx.arc(24,24,20,0,Math.PI*2);ctx.fill();ctx.strokeStyle='#ffffff99';ctx.lineWidth=2;ctx.stroke();ctx.fillStyle=rank>=6?'#fff':'#14212a';ctx.font='bold 20px Arial';ctx.textAlign='center';ctx.textBaseline='middle';ctx.fillText(levels[rank],24,25);m.addImage('sim-'+rank,ctx.getImageData(0,0,48,48),{pixelRatio:2})}
    for(const id of ['sim-regions','sim-points','sim-epicenter'])m.addSource(id,{type:'geojson',data:{type:'FeatureCollection',features:[]}});
    m.addLayer({id:'sim-region-fill',type:'fill',source:'sim-regions',paint:{'fill-color':['get','color'],'fill-opacity':.72}});
    m.addLayer({id:'sim-region-line',type:'line',source:'sim-regions',paint:{'line-color':'#cbd1d4','line-width':.5}});
    m.addLayer({id:'sim-observations',type:'symbol',source:'sim-points',layout:{'icon-image':['concat','sim-',['to-string',['get','rank']]],'icon-allow-overlap':true,'icon-size':.85}});
    const c=document.createElement('canvas');c.width=64;c.height=64;const ctx=c.getContext('2d')!;for(const [color,width] of [['#fff',12],['#d4244b',6]] as const){ctx.strokeStyle=color;ctx.lineWidth=width;ctx.beginPath();ctx.moveTo(12,12);ctx.lineTo(52,52);ctx.moveTo(52,12);ctx.lineTo(12,52);ctx.stroke()}m.addImage('sim-cross',ctx.getImageData(0,0,64,64),{pixelRatio:2});
    m.addLayer({id:'sim-cross',type:'symbol',source:'sim-epicenter',layout:{'icon-image':'sim-cross','icon-allow-overlap':true}});
    setReady(true);
   });m.on('error',()=>{if(!disposed)setError(ja?'地図を読み込めません。':'Map could not load.')});
  }).catch(e=>{if(!disposed)setError(e.message)});
  return()=>{disposed=true;abort.abort();instance?.remove();map.current=null};
 },[]);
 useEffect(()=>{
  const m=map.current;if(!ready||!m)return;
  const points:Feature[]=[];
  for(let y=34;y<=41.5;y+=.28)for(let x=138;x<=144;x+=.32){const rank=simulatedRank(x,y,seconds);points.push({type:'Feature',geometry:{type:'Point',coordinates:[x,y]},properties:{rank}})}
  (m.getSource('sim-points') as GeoJSONSource).setData({type:'FeatureCollection',features:points});
  const features=geometry.current.map(f=>{const [x,y]=center(f.geometry);const distance=Math.hypot((x-141.6)*.8,y-37.8);const rank=report.issued&&!report.cancelled?Math.max(0,Math.min(report.maximum,Math.round(report.maximum-distance*1.5))):0;return {...f,properties:{...f.properties,color:intensityColors[levels[rank]]||'#343b40',rank}}}).filter(f=>f.properties.rank>0);
  (m.getSource('sim-regions') as GeoJSONSource).setData({type:'FeatureCollection',features});
  (m.getSource('sim-epicenter') as GeoJSONSource).setData({type:'FeatureCollection',features:report.issued&&!report.plum&&!report.cancelled?[{type:'Feature',properties:{},geometry:{type:'Point',coordinates:[141.6+(report.stage<3?.2:0),37.8]}}]:[]});
 },[ready,Math.floor(seconds),scenario]);
 useEffect(()=>{if(!ready||!map.current)return;map.current.fitBounds(report.issued?[[137,34],[145,42]]:[[126,29],[147,45]],{padding:{left:window.innerWidth<800?25:340,right:30,top:70,bottom:window.innerWidth<800?340:160},duration:800})},[ready,report.issued]);
 const restart=(s:Scenario)=>{setScenario(s);setSeconds(0);setPlaying(false)};
 return <div className="eew-simulation" role="dialog" aria-modal="true" aria-label={ja?'EEWシミュレーション':'EEW simulation'}>
  <div ref={host} className="sim-map"/>
  <div className="sim-banner">{ja?'訓練・シミュレーション — 実際の地震情報ではありません':'SIMULATION — NOT A REAL EARTHQUAKE'}<button onClick={onClose}>{ja?'終了':'Exit'}</button></div>
  <aside className="sim-panel"><div className="eyebrow">{ja?'合成テストデータ・オフライン':'SYNTHETIC TEST DATA · OFFLINE'}</div><h1>{report.issued?(report.cancelled?(ja?'取消報':'Cancelled'):ja?'緊急地震速報':'Earthquake early warning'):(ja?'揺れの検知':'Shaking detection')}</h1>
   <p>{report.issued?`${ja?'第':'Report '}${report.number}${ja?'報':''}${report.final?' · '+(ja?'最終報':'FINAL'):''}`:(ja?'EEW発表前':'Before EEW issuance')}</p>
   <h2>{report.plum?(ja?'福島県浜通りで揺れ':'Shaking in Fukushima Hamadori'):(ja?'福島県沖（架空）':'Off Fukushima (fictional)')}</h2>
   <div className="sim-intensity" style={{background:intensityColors[levels[report.maximum]]||'#52636a'}}><span>{ja?'推定最大震度':'Estimated maximum intensity'}</span><strong>{report.issued&&!report.cancelled?captions[report.maximum]:'—'}</strong></div>
   {report.plum?<p className="sim-plum">PLUM法<br/>{ja?'観測された揺れから震度を予測。震源・規模は推定していません。':'Intensity predicted from observed shaking. No hypocenter or magnitude estimate.'}</p>:<dl><div><dt>{ja?'マグニチュード':'Magnitude'}</dt><dd>{report.issued&&!report.cancelled?report.magnitude.toFixed(1):'—'}</dd></div><div><dt>{ja?'深さ':'Depth'}</dt><dd>{report.issued&&!report.cancelled?'30 km':'—'}</dd></div></dl>}
   <p>{report.cancelled?(ja?'このテストのEEWは取り消されました。観測表示は継続します。':'This test EEW was cancelled. Observations continue.'):(ja?'丸：模擬観測震度 ／ 面：模擬予測震度':'Dots: simulated observations / Areas: simulated predictions')}</p>
   <div className="sim-legend">{levels.slice(1).map((l,i)=><span key={l}><i style={{background:intensityColors[l]}}/>{captions[i+1]}</span>)}</div>
   <p className="sim-note">{ja?'観測点は架空の配置です。Kmoni・NIED・DMDATA・Wolfxの受信データではありません。':'Points are fictional. No Kmoni, NIED, DMDATA or Wolfx data is used.'}</p>
   {error&&<p role="alert">{error}</p>}
  </aside>
  <div className="sim-controls"><label>{ja?'シナリオ':'Scenario'} <select value={scenario} onChange={e=>restart(e.target.value as Scenario)}><option value="normal">{ja?'通常EEW → 最終報':'Normal EEW → Final report'}</option><option value="plum">{ja?'PLUM → 最終報':'PLUM → Final report'}</option><option value="cancel">{ja?'EEW → 取消':'EEW → Cancellation'}</option></select></label><button disabled={!ready||seconds>=70} onClick={()=>setPlaying(v=>!v)}>{playing?(ja?'一時停止':'Pause'):(ja?'再生':'Play')}</button><button disabled={!ready} onClick={()=>{setPlaying(false);setSeconds(stages.find(t=>t>seconds+.1)??70)}}>{ja?'次の報':'Next report'}</button><button onClick={()=>restart(scenario)}>{ja?'リセット':'Reset'}</button><label>{ja?'速度':'Speed'} <select value={speed} onChange={e=>setSpeed(Number(e.target.value))}>{[1,2,4].map(v=><option key={v} value={v}>{v}×</option>)}</select></label><label className="sim-timeline"><input aria-label={ja?'再生位置':'Playback position'} type="range" min="0" max="70" value={seconds} onChange={e=>{setPlaying(false);setSeconds(Number(e.target.value))}}/>{Math.floor(seconds)} / 70s</label></div>
  <small className="sim-credit">geoBoundaries · CC BY 4.0 / JMA boundaries · {ja?'模擬データ':'Synthetic data'}</small>
 </div>;
}
