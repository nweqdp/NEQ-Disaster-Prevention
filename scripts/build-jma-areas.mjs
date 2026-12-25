// Rebuild after downloading JMA's official area.json to the supplied path.
import fs from 'node:fs';
const source=JSON.parse(fs.readFileSync(process.argv[2],'utf8'));
const result={};
for(const group of ['offices','class10s','class15s','class20s']) {
 for(const [code] of Object.entries(source[group]||{})) {
  const prefix=Number(code.slice(0,2));
  if(prefix<1||prefix>47) throw Error('Unexpected prefecture prefix: '+code);
  result[code]='JP-'+code.slice(0,2);
 }
}
fs.mkdirSync('config',{recursive:true});
fs.writeFileSync('config/areas.json',JSON.stringify(result,null,2)+'\n');
console.log('Mapped',Object.keys(result).length,'official JMA areas');
