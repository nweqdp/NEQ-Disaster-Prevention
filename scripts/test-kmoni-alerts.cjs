const fs=require('fs'),ts=require('typescript'),assert=require('node:assert/strict');
const js=ts.transpileModule(fs.readFileSync('app/kmoni-alerts.ts','utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS}}).outputText;
let slots=[],cursor=0,effects=[],moves=[],returns=[],sounds=[],timers=new Map(),nextTimer=0,now=Date.now();
const react={useRef(v){const i=cursor++;return slots[i]??={current:v}},useState(v){const i=cursor++;if(!(i in slots))slots[i]=v;return [slots[i],n=>{slots[i]=typeof n==='function'?n(slots[i]):n}]},useEffect(fn,deps){const i=cursor++;const old=slots[i];if(!old||!deps||deps.some((x,j)=>x!==old.deps[j])){effects.push(()=>{old?.cleanup?.();slots[i]={deps,cleanup:fn()}})}}};
const out={};const clock={now:()=>now,parse:Date.parse};
new Function('exports','require','fetch','setTimeout','clearTimeout','window','Date',js)(out,()=>react,(url,o)=>{sounds.push(JSON.parse(o.body).key);return Promise.resolve({ok:true})},(f)=>{const id=++nextTimer;timers.set(id,f);return id},id=>timers.delete(id),{innerWidth:1200},clock);
for(const [v,rank] of [[0,0],[.49,0],[.5,1],[1.5,2],[2.5,3],[3.5,4],[4.5,5],[5,6],[5.5,7],[6,8],[6.5,9],[NaN,0]])assert.equal(out.intensityRank(v),rank);
const map={current:{getCenter:()=>({lng:138,lat:36}),getZoom:()=>4,getBearing:()=>0,getPitch:()=>0,easeTo:x=>{if(x.center?.[0]===138)returns.push(x);else moves.push(x)}}};
function frame(value,{stale=false,enabled=true,focus=false,advance=1000}={}){now+=advance;cursor=0;effects=[];out.useKmoniAlerts(map,{time:new Date(now).toISOString(),stale,error:'',points:[{available:true,intensity:value,prefecture:'東京都',lon:139.7,lat:35.6}]},enabled,focus);effects.forEach(f=>f())}
frame(.4);assert.equal(moves.length,0);frame(.5);assert.deepEqual(sounds,['kmoni-1']);assert.deepEqual(moves[0].center,[139.7,35.6]);assert.equal(moves[0].zoom,9);frame(.8);frame(.8);assert.equal(sounds.length,1);frame(5);assert.equal(sounds.at(-1),'kmoni-5+');assert.equal(moves.length,2);frame(6.5,{stale:true});assert.equal(sounds.length,2);
[...timers.values()].forEach(f=>f());assert.equal(returns.length,1);assert.equal(returns[0].zoom,4);
for(let i=0;i<12;i++)frame(0);frame(.5);assert.equal(sounds.length,3);frame(1.5,{focus:true});assert.equal(sounds.at(-1),'kmoni-2');assert.equal(moves.length,3);frame(2.5,{enabled:false});assert.equal(sounds.length,4);
console.log('Kmoni thresholds, deduplication, escalation, stale exclusion, quiet reset, camera restore and focus priority passed.');
