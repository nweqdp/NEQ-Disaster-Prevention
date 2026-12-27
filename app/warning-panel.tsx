import {type Typhoon,TyphoonDetails,typhoonName,focusTyphoon,isExtratropical} from './typhoon-map';
import {type Language, translate, prefectureName} from './language';
import {useLayoutEffect,useRef,useState} from 'react';
import type {UpdateNotice,useUpdateFocus} from './update-focus';
import {formatRadarTime,type RadarStatus} from './weather-radar';
export const severityColors:Record<number,string>={0:'#c8c8cb',1:'#f2e700',2:'#ff2800',3:'#aa00aa',4:'#0c000c'};
type Alert={code:string;name:string;area:string;areaCode:string;severity:number;level?:number};
export type Prefecture={iso:string;name:string;shapeID:string;severity:number;known:boolean;updated:string;bounds?:[number,number,number,number];alerts:Alert[];explanations?:string[]};
export type WarningData={mode:string;checked:string;stale:boolean;error:string;unknown:string[];prefectures:Prefecture[];typhoons:Typhoon[]};
const labels=['No warnings or advisories','Level 2 Advisory / Advisory','Level 3 Warning / Warning','Level 4 Urgent Warning','Level 5 Emergency Warning / Emergency Warning'];
// Also classify reports from an already-running older server using their original names.
export function normalizeWarnings(data:WarningData):WarningData {
 return {...data,prefectures:data.prefectures.map(p=>{
  const alerts=p.alerts.map(a=>{
   const level=a.name.match(/レベル([２３４５2345])/);
   const severity=level?'２３４５'.includes(level[1])?'２３４５'.indexOf(level[1])+1:Number(level[1])-1:a.name.includes('特別警報')?4:a.name.includes('危険警報')?3:a.severity;
   return {...a,severity};
  });
  return {...p,alerts,severity:Math.max(0,...alerts.map(a=>a.severity))};
 })};
}
function time(value:string,language:Language){return value&&!value.startsWith('0001')?new Date(value).toLocaleString(language==='ja'?'ja-JP':'en-GB',{timeZone:'Asia/Tokyo',month:'short',day:'2-digit',hour:'2-digit',minute:'2-digit'})+(language==='ja'?'（日本時間）':' JST'):translate(language,'Not yet received')}
export default function WarningPanel({data,error,selected,onSelect,onRepeat,repeating,language,focus,showRadar,radarEnabled,radarStatus,onToggleRadar}:{data:WarningData|null;error:string;selected:string;onSelect:(iso:string)=>void;onRepeat:(iso:string)=>void;repeating:boolean;language:Language;focus:ReturnType<typeof useUpdateFocus>;showRadar:boolean;radarEnabled:boolean;radarStatus:RadarStatus;onToggleRadar:()=>void}){
 const [bulletin,setBulletin]=useState<UpdateNotice>(); const [repeatBusy,setRepeatBusy]=useState(false);
 const [repeatStatus,setRepeatStatus]=useState<{iso:string;text:string}>();
 const repeatWarning=async(iso:string)=>{
  onRepeat(iso);
  setRepeatBusy(true);
  setRepeatStatus(undefined);
  try{
   const response=await fetch('/api/repeat-weather-warning',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({iso})});
   if(!response.ok)throw Error(await response.text());
   const result:{notice:UpdateNotice;audioError:string}=await response.json();
   setBulletin(result.notice);
   if(result.audioError)setRepeatStatus({iso,text:result.audioError});
  }catch(error){
   setRepeatStatus({iso,text:language==='ja'?'読み上げできませんでした。':(error instanceof Error&&error.message.trim()||'Could not repeat the warning.')});
  }finally{setRepeatBusy(false)}
 };
 const [previewError,setPreviewError]=useState('');
 const preview=async()=>{try{const r=await fetch('/api/preview-update',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({iso:selected||'JP-12'})});if(!r.ok)throw Error();setPreviewError('')}catch{setPreviewError(language==='ja'?'プレビューを開始できません。最新版のサーバーを起動してください。':'Could not start preview. Start the updated server.')}};
 const t=(text:string)=>translate(language,text);
 const radarTime=formatRadarTime(radarStatus.updated,language);
 const name=(p:Prefecture)=>prefectureName(p.iso,p.name,language);
 const active=data?.prefectures.filter(p=>p.severity>0).sort((a,b)=>b.severity-a.severity||a.iso.localeCompare(b.iso))||[];
 const chosen=data?.prefectures.find(p=>p.iso===selected);
 const repeatNotice=repeating&&bulletin?.iso===selected?bulletin:null;
 const notice=repeatNotice||focus.active;
 const panel=useRef<HTMLElement>(null);
 useLayoutEffect(()=>{
  if(panel.current)panel.current.scrollTop=0;
 },[repeating,notice?.id]);
 return <aside ref={panel} className="warning-panel weather-dashboard-panel" aria-label={t('Weather warnings and typhoon information')}>
  {(error||data?.error)&&<div className="service-error" role="alert">{t('Unable to update warning data.')} {t('Last received reports remain visible.')}<details><summary>{t('Technical details')}</summary>{error?t(error):data?.error}</details></div>}
  {data?.mode==='demo'&&<p className="demo-notice">{t('Illustrative warnings only. These are not current weather conditions.')}</p>}
  {focus.error&&<p className="service-error">{language==='ja'?'自動ズーム機能に接続できません。最新版のサーバーを起動してください。':'Auto-focus service unavailable. Start the updated server.'}</p>}
  {data?.mode==='demo'&&<><button className="preview-update" onClick={preview}>{language==='ja'?'更新をプレビュー（60秒・読み上げ）':'Preview update (60s + speech)'}</button>{previewError&&<p role="alert">{previewError}</p>}</>}
  {repeating&&!repeatNotice&&<section className="update-explanation">
   <p role="status">{repeatBusy?(language==='ja'?'気象情報を取得中…':'Loading weather bulletin…'):repeatStatus?.text}</p>
   <button type="button" className="text-button" onClick={()=>onSelect('')}>{language==='ja'?'全体表示に戻る':'Return to overview'}</button>
  </section>}
  {notice&&!notice.earthquake&&<section className="update-explanation" aria-live="polite">
   <div className="section-title"><h2>{notice.typhoon?(isExtratropical(notice.typhoon)?(language==='ja'?'温帯低気圧の実況・予報':'Extratropical low conditions & forecast'):(language==='ja'?'台風の実況・予報':'Typhoon conditions & forecast')):(language==='ja'?'新しい気象情報':'New weather update')}</h2>{!repeatNotice&&<span>{focus.remaining}{language==='ja'?'秒後に戻ります':'s remaining'}</span>}</div>
   {notice.typhoon?<TyphoonDetails ty={notice.typhoon} language={language}/>:<><h3>{prefectureName(notice.iso, data?.prefectures.find(p=>p.iso===notice?.iso)?.name||notice.name,language)}</h3>
   <p className="timestamp">{t('Issued')} {time(notice.time,language)}</p>
   <p className="update-kinds" lang="ja"><span className="swatch" style={{background:severityColors[notice.severity]}}/> {t(labels[notice.severity]||labels[0])} · {(notice.warnings||[]).join('、')}</p>
   {notice.areas?.length? <p lang="ja">{notice.areas.join("、")}</p>:null}
   <h2>{language==='ja'?'解説':'Explanation'}</h2><p className="jma-explanation" lang="ja">{notice.explanation}</p></>}
   <button className="text-button" onClick={repeatNotice?()=>onSelect(''):focus.cancel}>{language==='ja'?'全体表示に戻る':'Return to overview'}</button>
   {repeatNotice&&<button type="button" className="text-button" disabled={repeatBusy} onClick={()=>void repeatWarning(repeatNotice.iso)}>{language==='ja'?'警報・注意報を再読み上げ':'Repeat warning information'}</button>}
   {repeatNotice&&repeatStatus?.iso===repeatNotice.iso&&<p role="status">{repeatStatus.text}</p>}
   {!repeatNotice&&focus.pending>0&&<p className="fine-print">{focus.pending} {language==='ja'?'件の更新が待機中':'updates queued'}</p>}
  </section>}
  <section className="prefecture-section"><div className="section-title"><h2>{chosen?name(chosen):t('Warnings & advisories')}</h2>{chosen?<button className="text-button" onClick={()=>onSelect('')}>{t('All regions')}</button>:<span>{active.length} {t('prefectures')}</span>}</div>
   <label className="sr-only" htmlFor="prefecture">{t('Choose prefecture')}</label><select id="prefecture" value={selected} onChange={e=>onSelect(e.target.value)}><option value="">{t('All affected prefectures')}</option>{data?.prefectures.map(p=><option key={p.iso} value={p.iso}>{name(p)}</option>)}</select>
   {chosen&&chosen.alerts.length>0&&<button type="button" className="text-button" disabled={repeatBusy} onClick={()=>void repeatWarning(chosen.iso)}>{language==='ja'?'警報・注意報を再読み上げ':'Repeat warning information'}</button>}
   {chosen&&repeatStatus?.iso===chosen.iso&&<p role="status">{repeatStatus.text}</p>}
   {!data?<p className="empty-state">{t('Connecting to the warning service…')}</p>:chosen?<><p className="timestamp">{t('Issued')} {time(chosen.updated,language)}</p>{chosen.alerts.length?chosen.alerts.map((a,i)=><article className="alert-row" key={a.areaCode+a.code+i}><span className="swatch" style={{background:severityColors[a.severity]}}/><div><strong lang="ja">{a.name}</strong><p lang="ja">{a.area}</p></div></article>):<p className="empty-state">{t(chosen.known?'No active warnings in received reports.':'No report received for this prefecture.')}</p>}</>:active.length?active.map(p=><button className="prefecture-row" key={p.iso} onClick={()=>onSelect(p.iso)}><span className="swatch" style={{background:severityColors[p.severity]}}/><span><strong>{name(p).replace(' Prefecture','')}</strong><small lang="ja">{[...new Set(p.alerts.map(a=>a.name))].join(' · ')}</small></span><span aria-hidden="true">›</span></button>):<p className="empty-state">{t('No active warnings in the reports received so far.')}</p>}
   {chosen&&!focus.active&&chosen.explanations?.map((text,i)=><p className="jma-explanation" lang="ja" key={i}>{text}</p>)}
   {data&&<p className="fine-print">{data.prefectures.filter(p=>p.known).length} / 47 {t('prefectures covered by received reports. Gray regions have no active mapped warning.')}</p>}
  </section>
  {showRadar&&<section className="radar-control" aria-label={language==='ja'?'気象庁レーダー':'JMA radar'}><div><strong>{language==='ja'?'雨雲レーダー':'Rain radar'}</strong><small>{language==='ja'?'気象庁・降水ナウキャスト':'JMA high-resolution precipitation'}</small></div><button type="button" aria-pressed={radarEnabled} onClick={onToggleRadar}>{radarEnabled?(language==='ja'?'レーダーを隠す':'Hide radar'):(language==='ja'?'レーダーを表示':'Show radar')}</button>{radarEnabled&&<p role="status" aria-live="polite">{radarStatus.error?(language==='ja'?'レーダーを取得できません：':'Radar unavailable: ')+radarStatus.error:radarStatus.loading?(language==='ja'?'レーダーを読み込み中…':'Loading radar…'):(language==='ja'?'更新':'Updated')+' '+radarTime}</p>}<a href="https://www.jma.go.jp/bosai/nowc/" target="_blank" rel="noreferrer">{language==='ja'?'気象庁の雨雲レーダー ↗':'JMA radar ↗'}</a></section>}
  <p className="fine-print">{focus.ttsEnabled?(focus.engine==='system'?(language==='ja'?'読み上げ：OS標準音声':'Speech: System voice'):language==='ja'?'読み上げ：棒読みちゃん':'Speech: Bouyomi-chan'):(language==='ja'?'読み上げ：無効':'Speech: disabled')}{focus.ttsError&&(language==='ja'?' — 接続できません。棒読みちゃんを起動し、TCP連携を有効にしてください。':' — Connection failed. Start Bouyomi-chan and enable TCP integration.')}</p>
  <section><h2>{t('Typhoon information')}</h2>{data?.typhoons.length?data.typhoons.map(ty=><article className="typhoon" key={ty.id}><button className="typhoon-panel-link" onClick={()=>focusTyphoon(ty.id).catch(()=>setPreviewError(language==='ja'?'台風の詳細を開けません。':'Could not open typhoon details.'))}>{typhoonName(ty,language)} ↗</button><p lang="ja">{ty.class} · {ty.location}</p><div className="typhoon-stats"><span>{ty.pressure?ty.pressure+' hPa':t('Pressure unavailable')}</span><span>{ty.wind?ty.wind+' m/s':t('Wind unavailable')}</span></div><p className="timestamp">{time(ty.time,language)}</p></article>):<p className="empty-state">{t('No recent typhoon report received.')}</p>}</section>
  {!!data?.unknown?.length&&<p className="service-error">{data.unknown.length} {t('unrecognized area or warning entries could not be mapped.')}</p>}
  <footer><a href="https://www.jma.go.jp/bosai/warning/" target="_blank" rel="noreferrer">{t('Official JMA warnings ↗')}</a></footer>
 </aside>
}

export function WarningLevelLegend({data,language}:{data:WarningData|null;language:Language}){
 const t=(text:string)=>translate(language,text);
 const active=data?.prefectures.filter(p=>p.severity>0)||[];
 const citySeverity=new Map<string,number>();
 for(const prefecture of active)for(const alert of prefecture.alerts)if(alert.severity>0)citySeverity.set(alert.areaCode,Math.max(citySeverity.get(alert.areaCode)||0,alert.severity));
 const count=(severity:number)=>severity===0?(data?.prefectures.filter(p=>p.known&&p.severity===0).length||0):[...citySeverity.values()].filter(value=>value===severity).length;
 return <aside className="warning-level-legend" aria-label={t('Warning levels')}>
  <strong>{t('Warning levels')}</strong>
  {[4,3,2,1,0].map(severity=><div key={severity}><span className="swatch" style={{background:severityColors[severity]}}/><span>{t(labels[severity])}</span><b>{count(severity)}</b></div>)}
  <p>{language==='ja'?'地図は警報対象の市町村を色分けします。警報レベルは避難情報を意味しません。':'The map colors municipalities named in warning reports. Warning levels are not evacuation instructions.'}</p>
 </aside>
}