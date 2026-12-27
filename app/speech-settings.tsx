import {useEffect,useRef,useState} from 'react';
import './speech-settings.css';

type Settings={rate:number;pitch:number;volume:number;engine:'system'|'bouyomi';port:number;voice:number};
export function speakSystem(item:Settings & {text:string}){
 const utterance=new SpeechSynthesisUtterance(item.text);
 utterance.lang='ja-JP';
 utterance.rate=item.rate;
 utterance.pitch=item.pitch;
 utterance.volume=item.volume;
 window.speechSynthesis.speak(utterance);
}

export default function SpeechSettings({ja}:{ja:boolean}){
 const [settings,setSettings]=useState<Settings>();
 const [status,setStatus]=useState('');
 const [port,setPort]=useState('');
 const pending=useRef(Promise.resolve());
 useEffect(()=>{
  const abort=new AbortController();
  fetch('/api/speech',{signal:abort.signal}).then(response=>{
   if(!response.ok)throw Error();
   return response.json();
  }).then(value=>{setSettings(value);setPort(String(value.port))})
   .catch(()=>{if(!abort.signal.aborted)setStatus(ja?'音声設定を読み込めません':'Unable to load speech settings')});
  return ()=>abort.abort();
 },[ja]);
 if(!settings)return <p role="status">{status}</p>;
 const apply=(patch:Partial<Settings>,test=false)=>{
  const next={...settings,...patch};
  setSettings(next);
  setStatus('');
  pending.current=pending.current.then(async()=>{
   const response=await fetch('/api/speech',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({...next,test})});
   if(!response.ok)throw Error();
   if(test)setStatus(ja?'音声テストを送信しました':'Speech test sent');
  }).catch(()=>setStatus(ja?'音声設定を適用できません':'Could not apply speech settings'));
 };
 const controls=[
  ['rate',ja?'話速':'Speed',.5,3],['pitch',ja?'声高':'Pitch',.5,2],['volume',ja?'音量':'Volume',0,1]
 ] as const;
 const voices=ja?['棒読みちゃんの設定に準拠','女性1','女性2','男性1','男性2','中性','ロボット','機械1','機械2']:['Bouyomi-chan default','Female 1','Female 2','Male 1','Male 2','Neutral','Robot','Machine 1','Machine 2'];
 const validPort=/^\d+$/.test(port)&&Number(port)>0&&Number(port)<=65535;
 return <section className="speech-settings">
  <h3>{ja?'合成音声の調整':'Speech adjustments'}</h3>
  {controls.map(([key,label,min,max])=><div key={key} className="speech-adjust">
   <label>{label}<input type="number" min={min} max={max} step=".05" defaultValue={settings[key]} key={settings[key]} onBlur={e=>{
    const n=e.target.valueAsNumber;
    if(Number.isFinite(n)&&n>=min&&n<=max)apply({[key]:n});
    else e.target.value=String(settings[key]);
   }} onKeyDown={e=>{if(e.key==='Enter')e.currentTarget.blur()}}/></label>
   <input type="range" aria-label={label} min={min} max={max} step=".05" value={settings[key]} onChange={e=>apply({[key]:Number(e.target.value)})}/>
  </div>)}
  <button disabled={settings.engine==='bouyomi'&&!validPort} onClick={()=>apply({},true)}>{ja?'テスト':'Test'}</button>
  <p role="status">{status}</p>
  <h3>{ja?'音声合成エンジン':'Speech engine'}</h3>
  <label className="speech-choice"><input type="radio" name="engine" checked={settings.engine==='system'} onChange={()=>apply({engine:'system'})}/>{ja?'OS標準音声を使用':'Use system voice'}</label>
  <div className="speech-choice">
   <label><input type="radio" name="engine" checked={settings.engine==='bouyomi'} onChange={()=>apply({engine:'bouyomi'})}/>{ja?'棒読みちゃんを使用':'Use Bouyomi-chan'}</label>
   {settings.engine==='bouyomi'&&<>
    <label>{ja?'棒読みちゃんのポート番号':'Bouyomi-chan TCP port'}<input type="number" min={1} max={65535} value={port} onChange={e=>setPort(e.target.value)} onBlur={()=>{if(validPort)apply({port:Number(port)});else setPort(String(settings.port))}} onKeyDown={e=>{if(e.key==='Enter')e.currentTarget.blur()}}/></label>
    <label>{ja?'棒読みちゃんの音声':'Bouyomi-chan voice'}<select value={settings.voice} onChange={e=>apply({voice:Number(e.target.value)})}>{voices.map((voice,i)=><option value={i} key={i}>{voice}</option>)}</select></label>
    <p>{ja?'TCP連携のポート番号を指定してください。接続できない場合はOS標準音声を使用します。':'Enter the TCP port configured in Bouyomi-chan. If the connection fails, NEQ uses the system voice.'}</p>
   </>}
  </div>
  <h3>{ja?'通知音':'Notification sounds'}</h3>
 </section>
}