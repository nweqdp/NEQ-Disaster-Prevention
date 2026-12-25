import fs from 'node:fs';
import path from 'node:path';

const [shpPath,dbfPath,outPath]=process.argv.slice(2);
if(!shpPath||!dbfPath||!outPath)throw new Error('usage: node convert-tsunami-shapefile.mjs input.shp input.dbf output.geojson');
const shp=fs.readFileSync(shpPath),dbf=fs.readFileSync(dbfPath),decoder=new TextDecoder('utf-8');
const count=dbf.readUInt32LE(4),headerSize=dbf.readUInt16LE(8),recordSize=dbf.readUInt16LE(10),fields=[];
for(let p=32;p<headerSize-1;p+=32){const name=dbf.subarray(p,p+11).toString('ascii').replaceAll('\0','');fields.push({name,length:dbf[p+16]})}
const records=[];
for(let i=0;i<count;i++){let p=headerSize+i*recordSize+1;const row={};for(const f of fields){row[f.name]=decoder.decode(dbf.subarray(p,p+f.length)).trim();p+=f.length}records.push(row)}
const distance=(p,a,b)=>{const dx=b[0]-a[0],dy=b[1]-a[1];if(!dx&&!dy)return Math.hypot(p[0]-a[0],p[1]-a[1]);const t=Math.max(0,Math.min(1,((p[0]-a[0])*dx+(p[1]-a[1])*dy)/(dx*dx+dy*dy)));return Math.hypot(p[0]-a[0]-t*dx,p[1]-a[1]-t*dy)};
function simplify(points,tolerance=.004){if(points.length<3)return points;let max=0,index=0;for(let i=1;i<points.length-1;i++){const d=distance(points[i],points[0],points.at(-1));if(d>max){max=d;index=i}}if(max<=tolerance)return [points[0],points.at(-1)];return [...simplify(points.slice(0,index+1),tolerance).slice(0,-1),...simplify(points.slice(index),tolerance)]}
const features=[];let offset=100,index=0;
while(offset+8<=shp.length&&index<records.length){const words=shp.readInt32BE(offset+4),start=offset+8,end=start+words*2,type=shp.readInt32LE(start);if(type===3){const partsCount=shp.readInt32LE(start+36),pointCount=shp.readInt32LE(start+40),parts=[];for(let i=0;i<partsCount;i++)parts.push(shp.readInt32LE(start+44+i*4));const pointStart=start+44+partsCount*4,lines=[];for(let i=0;i<partsCount;i++){const from=parts[i],to=i+1<partsCount?parts[i+1]:pointCount,points=[];for(let j=from;j<to;j++)points.push([+shp.readDoubleLE(pointStart+j*16).toFixed(5),+shp.readDoubleLE(pointStart+j*16+8).toFixed(5)]);const line=simplify(points);if(line.length>1)lines.push(line)}features.push({type:'Feature',properties:{code:records[index].code,name:records[index].name,nameKana:records[index].namekana},geometry:{type:'MultiLineString',coordinates:lines}})}offset=end;index++}
const result={type:'FeatureCollection',features};fs.mkdirSync(path.dirname(outPath),{recursive:true});fs.writeFileSync(outPath,JSON.stringify(result));console.log(`${features.length} areas -> ${outPath} (${(fs.statSync(outPath).size/1048576).toFixed(2)} MB)`);
