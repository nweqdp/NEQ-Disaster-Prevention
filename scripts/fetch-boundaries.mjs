import {mkdir,writeFile,readFile} from 'node:fs/promises';
const base=new URL('../public/data/',import.meta.url); await mkdir(base,{recursive:true});
const endpoint='https://www.geoboundaries.org/api/current/gbOpen/ALL/ADM1/';
const raw=await (await fetch(endpoint)).json();
const metadata=raw.filter((m,i,a)=>a.findIndex(c=>c.boundaryISO===m.boundaryISO)===i);
let index=0,done=0; const results=[],failures=[];
async function worker(){while(index<metadata.length){const m=metadata[index++];let success=false;for(let attempt=0;attempt<3;attempt++){try{
 const file=new URL(m.boundaryISO+'.json',base);let geo;try{geo=JSON.parse(await readFile(file,'utf8'));}catch{
 const url=m.simplifiedGeometryGeoJSON.replace('github.com/wmgeolab/geoBoundaries/raw/','media.githubusercontent.com/media/wmgeolab/geoBoundaries/');
 const res=await fetch(url,{signal:AbortSignal.timeout(120000)});if(!res.ok)throw Error(res.status+' '+url);geo=await res.json();
 if(geo.type!=='FeatureCollection'||!geo.features.length)throw Error('Invalid geometry');await writeFile(file,JSON.stringify(geo));}
 results.push({iso:m.boundaryISO,name:m.boundaryName,count:geo.features.length,year:m.boundaryYearRepresented,type:m.boundaryCanonical,license:m.boundaryLicense,source:m.boundarySource,url:m.simplifiedGeometryGeoJSON,boundaryID:m.boundaryID});success=true;break;
 }catch(e){if(attempt===2)failures.push({iso:m.boundaryISO,error:String(e)});}}
 done++;if(done%20===0)console.log(done+'/'+metadata.length);
 }}
await Promise.all(Array.from({length:8},worker));results.sort((a,b)=>a.name.localeCompare(b.name));
await writeFile(new URL('catalog.json',base),JSON.stringify({endpoint,retrieved:new Date().toISOString(),countries:results,failures}));
console.log(JSON.stringify({countries:results.length,regions:results.reduce((n,c)=>n+c.count,0),failures}));if(failures.length)process.exitCode=1;
