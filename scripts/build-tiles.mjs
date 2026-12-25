import {readFile,writeFile,mkdir} from 'node:fs/promises';
import geojsonvt from 'geojson-vt';
import vtpbf from 'vt-pbf';
const root=new URL('../public/',import.meta.url);
const catalog=JSON.parse(await readFile(new URL('data/catalog.json',root),'utf8'));
const features=[];let id=0;
for(const c of catalog.countries){const geo=JSON.parse(await readFile(new URL('data/'+c.iso+'.json',root),'utf8')); const bounds=[180,90,-180,-90];c.regions=[];
 for(const f of geo.features){function visit(p){if(typeof p[0]==='number'){bounds[0]=Math.min(bounds[0],p[0]);bounds[1]=Math.min(bounds[1],p[1]);bounds[2]=Math.max(bounds[2],p[0]);bounds[3]=Math.max(bounds[3],p[1]);}else p.forEach(visit);}visit(f.geometry.coordinates);
 f.id=id++;f.properties={...f.properties,country:c.name,iso:c.iso};features.push(f);c.regions.push({id:f.properties.shapeID,name:f.properties.shapeName});}c.bounds=bounds;
}
const index=geojsonvt({type:'FeatureCollection',features},{maxZoom:6,indexMaxZoom:6,tolerance:1,extent:4096,buffer:64});
let count=0,bytes=0;
for(let z=0;z<=6;z++){for(let x=0;x<2**z;x++){const dir=new URL('tiles/'+z+'/'+x+'/',root);await mkdir(dir,{recursive:true});for(let y=0;y<2**z;y++){const tile=index.getTile(z,x,y);const buffer=vtpbf.fromGeojsonVt({regions:tile||{features:[]}});await writeFile(new URL(y+'.pbf',dir),buffer);count++;bytes+=buffer.length;}}console.log('Zoom '+z+' complete');}
await writeFile(new URL('data/catalog.json',root),JSON.stringify(catalog));console.log({count,bytes,regions:features.length});
