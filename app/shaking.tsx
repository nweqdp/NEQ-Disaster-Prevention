import {kmoniIntensityLabel} from './kmoni-alerts';
import {useState} from 'react';
import {KMONI_FRESH_MS,KMONI_DOT_SIZE_EVENT,KMONI_DOT_SIZE_KEY,readKmoniDotSize,kmoniDetectionCluster,kmoniSourceName,type KmoniState} from './kmoni';
export function shakingLevel(v:number){return v>=5.5?4:v>=3.5?3:v>=0.5?2:v>=0?1:0}
const english=['No shaking detected','Light Shaking Detected','Shaking Detected','Strong Shaking Detected','Major Earthquake Shaking Detected'];
const japanese=['揺れは検知されていません','微弱な揺れを検知','揺れを検知','強い揺れを検知','大きな地震の揺れを検知'];
const colors=['#9eabb6','#65c7ac','#edc039','#ff883c','#ed477e'];
export function ShakingPanel({state,ja}:{state:KmoniState;ja:boolean}){
 const [dotSize,setDotSize]=useState(readKmoniDotSize);
 const changeDotSize=(value:number)=>{setDotSize(value);try{localStorage.setItem(KMONI_DOT_SIZE_KEY,String(value))}catch{}window.dispatchEvent(new CustomEvent(KMONI_DOT_SIZE_EVENT,{detail:value}))};
 const fresh=!state.stale&&!state.error&&Date.now()-Date.parse(state.time)<KMONI_FRESH_MS&&state.points.some(p=>p.available&&p.intensity!=null);
 const cluster=state.detected?kmoniDetectionCluster(state.points):undefined;
 const observed=new Map<string,{max:number;count:number}>();
 if(fresh&&state.detected&&cluster)for(const p of state.points){
  if(!p.available||p.intensity==null||!Number.isFinite(p.intensity)||p.intensity<0)continue;
  const north=(p.lat-cluster.center[1])*111,east=(p.lon-cluster.center[0])*111*Math.cos(cluster.center[1]*Math.PI/180);
  if(north*north+east*east>150*150)continue;
  const name=p.prefecture||p.name.split(' ')[0];const row=observed.get(name)||{max:0,count:0};row.max=Math.max(row.max,p.intensity);row.count++;observed.set(name,row);
 }
 const observedRows=[...observed].sort((a,b)=>b[1].max-a[1].max);
 const prefs=new Map<string,{max:number;count:number}>();
 if(fresh)for(const p of state.points){if(!p.available||p.intensity==null||!Number.isFinite(p.intensity)||p.intensity<0)continue;const name=p.prefecture||p.name.split(' ')[0];const row=prefs.get(name)||{max:0,count:0};row.max=Math.max(row.max,p.intensity);row.count++;prefs.set(name,row)}
 const rows=[...prefs].sort((a,b)=>b[1].max-a[1].max);const level=state.detected?shakingLevel(state.detectionIntensity):0;
 return <section className="shaking-panel"><div className="eyebrow">NIED · {kmoniSourceName(state.source).toUpperCase()}</div><h1>{ja?'揺れ検知':'Shaking detection'}</h1>
  {state.detected&&cluster&&fresh&&<div className="shaking-live-alert" role="status"><strong>{ja?'揺れを検知':'Shaking detected'}</strong><span>{cluster.station.name}</span></div>}
  <p role="status" className="shaking-message" style={{borderColor:colors[level],color:fresh?colors[level]:undefined}}>{!fresh?(ja?'受信待ち・更新遅延':'Waiting for fresh readings'):(ja?japanese[level]:english[level])}</p>
  <small>{state.time&&!state.time.startsWith('0001')?new Date(state.time).toLocaleTimeString(ja?'ja-JP':'en-GB',{timeZone:'Asia/Tokyo',hour12:false})+' JST':'—'}</small>
  {fresh&&<div className="shaking-summary"><div><small>{ja?'最大震度':'MAX. INTENSITY'}</small><strong>{state.detected?kmoniIntensityLabel(state.detectionIntensity,ja):'—'}</strong></div><div><small>{ja?'最大加速度':'MAX. ACCEL.'}</small><strong title={ja?'現在のKmoni画像フィードには加速度値が含まれません':'Acceleration is not included in the current Kmoni image feed.'}>—</strong></div><div><small>{ja?'検知観測点':'DETECTING STATIONS'}</small><strong>{state.detected&&cluster?cluster.count:'—'}</strong></div></div>}
  <div className="kmoni-intensity-legend" aria-label={ja?'リアルタイム震度 -3から7':'Real-time intensity, -3 to 7'}><span>{ja?'リアルタイム震度':'Intensity'}</span><div className="kmoni-intensity-gradient"/><div className="kmoni-intensity-ticks"><span>7</span><span>6</span><span>5</span><span>4</span><span>3</span><span>2</span><span>1</span><span>0</span><span>-1</span><span>-2</span><span>-3</span></div></div>
  <p className="quake-note">{ja?'検知には震度0以上の観測点が50km以内に3点以上、3フレーム連続で必要です。震度0は「弱い揺れ」として表示します。強震モニタ画像からの推定で、地震の確定情報ではありません。':`Detection requires readings of 0 or higher from at least 3 stations within 50 km for 3 consecutive frames. Intensity 0 is shown as light shaking. This is an estimate from ${kmoniSourceName(state.source)}, not a confirmed earthquake report.`}</p>
  {state.detected&&observedRows.length>0&&<><h2 className="shaking-observed-title">{ja?'周辺の観測震度':'Observed intensity nearby'}</h2>{observedRows.map(([name,row])=><div className="shaking-prefecture" key={name}><strong>{name}</strong><span style={{color:colors[shakingLevel(row.max)]}}>{kmoniIntensityLabel(row.max,ja)}</span><small>{row.count} {ja?'観測点 · Kmoni推定値':'stations · Kmoni estimate'}</small></div>)}</>}
  <label className="kmoni-size-control"><span>{ja?'観測点ドットの大きさ':'Station dot size'}</span><output>{dotSize.toFixed(1)} px</output><input aria-label={ja?'観測点ドットの大きさ':'Station dot size'} type="range" min="1" max="8" step="0.5" value={dotSize} onChange={e=>changeDotSize(Number(e.target.value))}/><span className="kmoni-size-range"><small>{ja?'小':'Smaller'}</small><small>{ja?'大':'Larger'}</small></span></label>
  {fresh&&!rows.length&&<p className="quake-note">{ja?'震度0以上の有効な観測点はありません。':'No valid station readings are at or above 0.'}</p>}{rows.map(([name,row])=><div className="shaking-prefecture" key={name}><strong>{name}</strong><span style={{color:colors[shakingLevel(row.max)]}}>{row.max.toFixed(1)}</span><small>{row.count} {ja?'観測点 · 推定震度':'stations · estimated intensity'}</small></div>)}<p className="quake-note">{ja?'地図上の灰色の観測点は0未満または有効な読み取りなしです。':'Gray map stations are below 0 or have no valid reading.'}</p></section>
}
