import {kmoniIntensityLabel} from './kmoni-alerts';
'use client';
import {useMemo} from 'react';
import type {KmoniState} from './kmoni';
import {KMONI_FRESH_MS,kmoniDetectionCluster} from './kmoni';

export default function MonitorReferenceUI({state,ja,eewActive,eewConnected}:{state:KmoniState;ja:boolean;eewActive:boolean;eewConnected:boolean}){
 const fresh=!state.stale&&!state.error&&!!state.time&&Date.now()-Date.parse(state.time)<KMONI_FRESH_MS;
 const detected=fresh&&state.detected;const cluster=useMemo(()=>detected?kmoniDetectionCluster(state.points):undefined,[detected,state.points,state.time]);
 const observedRows=useMemo(()=>{
  const areas=new Map<string,{max:number;count:number}>();if(!detected||!cluster)return [];
  for(const p of state.points){if(!p.available||p.intensity==null||!Number.isFinite(p.intensity)||p.intensity<0)continue;const north=(p.lat-cluster.center[1])*111,east=(p.lon-cluster.center[0])*111*Math.cos(cluster.center[1]*Math.PI/180);if(north*north+east*east>150*150)continue;const name=p.prefecture||p.name.split(' ')[0];const row=areas.get(name)||{max:0,count:0};row.max=Math.max(row.max,p.intensity);row.count++;areas.set(name,row)}
  return [...areas].sort((a,b)=>b[1].max-a[1].max);
 },[state.points,state.time,cluster,detected]);
 const lightShaking=state.detectionIntensity<0.5;
 return <>
  <aside className="kmoni-reference-summary" aria-label={ja?'強震モニタ概要':'Strong motion overview'}>
   {detected?<div className={'kmoni-reference-warning is-shaking'+(lightShaking?' is-light':'')} role="status"><strong>{lightShaking?(ja?'弱い揺れを検知':'Light shaking detected in'):(ja?'揺れを検知':'Shaking detected in')}</strong><span>{cluster&&[...new Set(cluster.points.map(p=>p.name.split(' ').slice(-1)[0]||p.name))].slice(0,4).join(' · ')}</span></div>:<div className={'kmoni-reference-warning '+(eewActive?'has-warning':'')} role="status">{!eewConnected?(ja?'緊急地震速報の状態を確認できません':'EEW status unavailable'):eewActive?(ja?'緊急地震速報 発表中':'Earthquake warning active'):(ja?'緊急地震速報は発表されていません':'No Earthquake Warning issued')}</div>}
   <div className="kmoni-reference-metrics"><div><small>{ja?'最大震度':'Max. Intensity'}</small><strong>{detected?kmoniIntensityLabel(state.detectionIntensity,ja):'—'}</strong></div><div><small>{ja?'最大加速度':'Max. Accel.'}</small><strong title={ja?'Kmoniリアルタイム震度画像には加速度値が含まれません':'Acceleration is not included in the Kmoni real-time intensity feed.'}>—</strong></div></div>
   <div className="kmoni-reference-scale"><strong>{ja?'リアルタイム震度':'Intensity'}</strong><div className="kmoni-reference-scale-body"><div className="kmoni-reference-scale-bar"/><div>{['7','6','5','4','3','2','1','0','-1','-2','-3'].map(v=><span key={v}>{v}</span>)}</div></div></div>
  </aside>
  {detected&&observedRows.length>0&&<aside className="kmoni-reference-observed" aria-label={ja?'周辺の観測震度':'Observed nearby intensity'}><strong>{ja?'観測震度':'Observed intensity'}</strong>{observedRows.map(([name,row])=><div key={name}><span>{kmoniIntensityLabel(row.max,ja)}</span><b>{name}</b></div>)}</aside>}
 </>;
}
