import { Menu } from '@base-ui/react/menu';
import {useEffect,useState} from 'react';
import SoundSettings from './sound-settings';
import SourceSettings from './source-settings';
import type { Language } from './language';
import {KMONI_DOT_SIZE_EVENT,KMONI_DOT_SIZE_KEY,readKmoniDotSize,type KmoniSource} from './kmoni';
import {flashWilleTransition} from './wille-transition';

export default function LanguageMenu({language,onChange,onSimulation,kmoni,onKmoni,monitorSource,onMonitorSourceChange,uiScale,onUiScaleChange}:{language:Language;onChange:(language:Language)=>void;onSimulation?:()=>void;kmoni?:boolean;onKmoni?:()=>void;monitorSource:KmoniSource;onMonitorSourceChange:(source:KmoniSource)=>void;uiScale:number;onUiScaleChange:(scale:number)=>void}) {
 const [sounds,setSounds]=useState(false);
 const [source,setSource]=useState(false);
 const [menuOpen,setMenuOpen]=useState(false);
 const [dotSize,setDotSize]=useState(readKmoniDotSize);
 useEffect(()=>setDotSize(readKmoniDotSize()),[]);
 const changeDotSize=(size:number)=>{setDotSize(size);try{localStorage.setItem(KMONI_DOT_SIZE_KEY,String(size))}catch{}window.dispatchEvent(new CustomEvent(KMONI_DOT_SIZE_EVENT,{detail:size}))};
 useEffect(()=>{
  if(!menuOpen&&!sounds&&!source)return;
  const frame=requestAnimationFrame(()=>{
   const surface=document.querySelector<HTMLElement>(menuOpen?'.map-menu-popup':'.sound-dialog');
   if(surface)flashWilleTransition(surface,true);
  });
  return()=>cancelAnimationFrame(frame);
 },[menuOpen,sounds,source]);
 return <div className="map-menu">
  <Menu.Root open={menuOpen} onOpenChange={setMenuOpen}>
   <Menu.Trigger className="map-menu-trigger" aria-label="Menu / メニュー">
    <span aria-hidden="true">☰</span> {language==='ja'?'メニュー':'Menu'}
   </Menu.Trigger>
   <Menu.Portal>
    <Menu.Positioner side="bottom" align="start" sideOffset={8} style={{zIndex:100}}>
     <Menu.Popup className="map-menu-popup">
      <Menu.Group>
       <Menu.GroupLabel className="map-menu-heading">Language / 言語</Menu.GroupLabel>
       <Menu.RadioGroup value={language} onValueChange={value=>onChange(value as Language)}>
        <Menu.RadioItem className="map-menu-option" value="ja" lang="ja"><span>日本語</span><Menu.RadioItemIndicator>✓</Menu.RadioItemIndicator></Menu.RadioItem>
        <Menu.RadioItem className="map-menu-option" value="en" lang="en"><span>English</span><Menu.RadioItemIndicator>✓</Menu.RadioItemIndicator></Menu.RadioItem>
       </Menu.RadioGroup>
      </Menu.Group>
      <div className="map-menu-size-control" onPointerDown={event=>event.stopPropagation()} onKeyDown={event=>event.stopPropagation()}>
       <label htmlFor="neq-ui-scale"><span>{language==='ja'?'UIサイズ':'UI size'}</span><output>{Math.round(uiScale*100)}%</output></label>
       <input id="neq-ui-scale" type="range" min="75" max="140" step="5" value={Math.round(uiScale*100)} onChange={event=>onUiScaleChange(Number(event.target.value)/100)} aria-label={language==='ja'?'UIサイズ':'UI size'}/>
       <small>{language==='ja'?'変更は自動保存されます':'Saved automatically'}</small>
      </div>
      {onKmoni&&<div className="map-menu-size-control" onPointerDown={event=>event.stopPropagation()} onKeyDown={event=>event.stopPropagation()}>
       <label htmlFor="neq-kmoni-dot-size"><span>{language==='ja'?'Kmoni 観測点サイズ':'Kmoni station size'}</span><output>{dotSize.toFixed(1)}</output></label>
       <input id="neq-kmoni-dot-size" type="range" min="1" max="8" step="0.5" value={dotSize} onChange={event=>changeDotSize(Number(event.target.value))} aria-label={language==='ja'?'Kmoni 観測点サイズ':'Kmoni station size'}/>
       <small>{language==='ja'?'変更は自動保存されます':'Saved automatically'}</small>
      </div>}
      <Menu.Item className="map-menu-option" onClick={()=>setSounds(true)}>{language==='ja'?'通知音の設定':'Sound settings'}</Menu.Item>
      {onKmoni&&<Menu.Item className="map-menu-option" onClick={onKmoni}>{language==='ja'?'Kmoni 観測点':'Kmoni stations'} {kmoni?'✓':''}</Menu.Item>}
      {onSimulation&&<Menu.Item className="map-menu-option" onClick={onSimulation}>{language==='ja'?'EEWシミュレーション':'EEW simulation'}</Menu.Item>}
      <Menu.Item className="map-menu-option" onClick={()=>setSource(true)}>{language==='ja'?'データ配信元':'Data source'}</Menu.Item>
     </Menu.Popup>
    </Menu.Positioner>
   </Menu.Portal>
  </Menu.Root>
  {sounds&&<SoundSettings ja={language==='ja'} onClose={()=>setSounds(false)}/>}
  {source&&<SourceSettings ja={language==='ja'} onClose={()=>setSource(false)} monitorSource={monitorSource} onMonitorSourceChange={onMonitorSourceChange}/>}
 </div>;
}
