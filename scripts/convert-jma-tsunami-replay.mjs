import fs from 'node:fs';
import path from 'node:path';

const [catalogPath,stationPath,areasPath,outPath]=process.argv.slice(2);
if(!outPath)throw new Error('usage: node convert-jma-tsunami-replay.mjs dat97_20.txt stat_j.txt tsunami-areas.json output.json');
const decoder=new TextDecoder('shift_jis'),catalog=decoder.decode(fs.readFileSync(catalogPath)).split(/\r?\n/),stationText=decoder.decode(fs.readFileSync(stationPath)),areaGeo=JSON.parse(fs.readFileSync(areasPath,'utf8'));
const areaNames=new Map(areaGeo.features.map(f=>[f.properties.code,f.properties.name]));
const stations=new Map();
for(const line of stationText.split(/\r?\n/)){const m=line.match(/^(\d{5})\s+(.+?)\s+(\d{2})\s+(\d{2})\s+(\d{3})\s+(\d{2})\s+.+?\s+(\d{3})\s*$/);if(m)stations.set(m[1],{code:m[1],name:m[2].trim(),lat:+m[3]+(+m[4]/60),lon:+m[5]+(+m[6]/60),areaCode:m[7]})}
const begin=catalog.findIndex(x=>x.startsWith('TE20110311')),end=catalog.findIndex((x,i)=>i>begin&&x.startsWith('T'));
if(begin<0)throw new Error('2011-03-11 event not found');const block=catalog.slice(begin,end<0?catalog.length:end);
const isoDayTime=value=>{value=value.trim();if(!/^\d{6}$/.test(value))return null;return new Date(`2011-03-${value.slice(0,2)}T${value.slice(2,4)}:${value.slice(4,6)}:00+09:00`)};
const officialUpdateDays=new Map([['1514','11'],['1530','11'],['1608','11'],['1847','11'],['2135','11'],['2253','11'],['0320','12'],['1350','12'],['2020','12'],['0730','13'],['1758','13']]);
const nextClock=(value,after)=>{value=value.trim();if(!/^\d{4}$/.test(value))return null;const day=officialUpdateDays.get(value);if(day)return new Date(`2011-03-${day}T${value.slice(0,2)}:${value.slice(2,4)}:00+09:00`);let d=new Date(after);d.setHours(+value.slice(0,2),+value.slice(2,4),0,0);if(d<after)d.setDate(d.getDate()+1);return d};
const level=v=>({'1':'advisory','2':'warning','3':'major_warning'}[v]||'none');
const height=raw=>{raw=raw.trim();if(!raw)return null;const exceeded=raw.endsWith('+');const n=Number(raw.replace('+',''));return Number.isFinite(n)?{meters:n/10,exceeded}:null};
const changes=[];
for(const line of block.filter(x=>x.startsWith('F'))){const code=line.slice(1,4),issued=isoDayTime(line.slice(5,11)),cancelled=isoDayTime(line.slice(11,17));if(!issued)continue;changes.push({time:issued,code,level:level(line[17]),height:height(line.slice(24,27)),arrival:isoDayTime(line.slice(18,24))});let cursor=issued;for(const [a,g,arr,h] of [[51,55,56,62],[65,69,70,76],[79,83,84,90]]){const t=nextClock(line.slice(a,g),cursor);if(!t)continue;cursor=t;changes.push({time:t,code,level:level(line[g]),height:height(line.slice(h,h+3)),arrival:isoDayTime(line.slice(arr,arr+6))})}if(cancelled)changes.push({time:cancelled,code,level:'none',height:null,arrival:null})}
changes.sort((a,b)=>a.time-b.time);const state=new Map(),warnings=[];
for(let i=0;i<changes.length;){const time=changes[i].time;while(i<changes.length&&+changes[i].time===+time){const c=changes[i++];if(c.level==='none')state.delete(c.code);else state.set(c.code,c)}warnings.push({time:time.toISOString(),areas:[...state.values()].map(a=>({code:a.code,name:areaNames.get(a.code)||a.code,level:a.level,expectedHeight:a.height,arrival:a.arrival?.toISOString()||null})).sort((a,b)=>a.code.localeCompare(b.code))})}
const codeByName=new Map([...areaNames].map(([code,name])=>[name,code]));
// The historical bulletin uses the former wording. The current official GIS
// calls the same forecast area 「奄美群島・トカラ列島」.
codeByName.set('奄美諸島・トカラ列島',codeByName.get('奄美群島・トカラ列島'));
const names=s=>s.split('、').filter(Boolean);
const officialState=(time,major,warning,advisory)=>({time:new Date(time).toISOString(),areas:[...names(major).map(name=>[name,'major_warning']),...names(warning).map(name=>[name,'warning']),...names(advisory).map(name=>[name,'advisory'])].map(([name,level])=>({code:codeByName.get(name)||'',name,level,expectedHeight:null,arrival:null})).sort((a,b)=>a.code.localeCompare(b.code))});
const authoritativeLater=[
 officialState('2011-03-12T13:50:00+09:00','青森県太平洋沿岸、岩手県、宮城県、福島県','北海道太平洋沿岸東部、北海道太平洋沿岸中部、北海道太平洋沿岸西部、茨城県、三重県南部、和歌山県、高知県、宮崎県、鹿児島県東部、種子島・屋久島地方、奄美諸島・トカラ列島','北海道日本海沿岸北部、北海道日本海沿岸南部、オホーツク海沿岸、青森県日本海沿岸、陸奥湾、千葉県九十九里・外房、千葉県内房、東京湾内湾、伊豆諸島、小笠原諸島、相模湾・三浦半島、静岡県、愛知県外海、伊勢・三河湾、大阪府、兵庫県瀬戸内海沿岸、淡路島南部、徳島県、愛媛県宇和海沿岸、長崎県西方、熊本県天草灘沿岸、大分県瀬戸内海沿岸、大分県豊後水道沿岸、鹿児島県西部、沖縄本島地方、宮古島・八重山地方'),
 officialState('2011-03-12T20:20:00+09:00','','青森県太平洋沿岸、岩手県、宮城県、福島県','北海道太平洋沿岸東部、北海道太平洋沿岸中部、北海道太平洋沿岸西部、茨城県、千葉県九十九里・外房、千葉県内房、東京湾内湾、伊豆諸島、小笠原諸島、静岡県、愛知県外海、三重県南部、和歌山県、徳島県、愛媛県宇和海沿岸、高知県、宮崎県、鹿児島県東部、鹿児島県西部、種子島・屋久島地方、奄美諸島・トカラ列島'),
 officialState('2011-03-13T07:30:00+09:00','','','北海道太平洋沿岸東部、北海道太平洋沿岸中部、北海道太平洋沿岸西部、青森県太平洋沿岸、岩手県、宮城県、福島県、茨城県、千葉県九十九里・外房、伊豆諸島、小笠原諸島、三重県南部、和歌山県、高知県、宮崎県')
];
for(const replacement of authoritativeLater){const i=warnings.findIndex(x=>x.time===replacement.time);if(i>=0)warnings[i]=replacement;else warnings.push(replacement)}warnings.sort((a,b)=>a.time.localeCompare(b.time));
for(const snapshot of warnings)for(const area of snapshot.areas)if(!area.code)throw new Error(`forecast-area code not found: ${area.name}`);
const observations=[];
for(const line of block.filter(x=>x.startsWith('I'))){const stationCode=line.slice(1,6),s=stations.get(stationCode);if(!s)continue;const firstAt=isoDayTime(line.slice(25,31)),maxAt=isoDayTime(line.slice(45,51)),rawHeight=line.slice(55,59).trim(),n=Number(rawHeight);observations.push({...s,level:level(line[9]),instrument:line[10].trim()||null,firstWaveAt:firstAt?.toISOString()||null,polarity:line[31]==='U'?'push':line[31]==='D'?'draw':null,maximumAt:maxAt?.toISOString()||null,maximumHeight:Number.isFinite(n)?n/100:null,exceededGauge:line[62]==='E'})}
const result={schema:'neq-tsunami-replay-v1',eventId:'20110311144618',name:'平成23年（2011年）東北地方太平洋沖地震',source:'気象庁 津波データ・気象庁技術報告第133号',earthquake:{time:'2011-03-11T14:46:18+09:00',place:'三陸沖',magnitude:9.0,depthKm:24,position:[142.86,38.103]},warnings,observations:observations.sort((a,b)=>(a.firstWaveAt||'').localeCompare(b.firstWaveAt||''))};
fs.mkdirSync(path.dirname(outPath),{recursive:true});fs.writeFileSync(outPath,JSON.stringify(result));console.log(`${warnings.length} warning snapshots, ${observations.length} stations -> ${outPath}`);
