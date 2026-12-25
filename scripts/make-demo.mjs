// Synthetic, explicitly labelled reports exercise the same Go XML ingestion path.
import fs from 'node:fs';
const rows=[['080000','茨城県','11','大雨注意報'],['090000','栃木県','14','雷注意報'],['100000','群馬県','14','雷注意報'],['110000','埼玉県','03','大雨警報'],['120000','千葉県','33','大雨特別警報'],['130000','東京都','03','大雨警報'],['140000','神奈川県','14','雷注意報'],['220000','静岡県','15','強風注意報']];
fs.mkdirSync('fixtures/demo',{recursive:true});
for(const [code,name,kind,label] of rows){fs.writeFileSync('fixtures/demo/'+code+'.xml',`<?xml version="1.0" encoding="UTF-8"?><Report xmlns="http://xml.kishou.go.jp/jmaxml1/"><Control><Title>気象特別警報・警報・注意報</Title><DateTime>2026-09-06T03:00:00Z</DateTime><Status>訓練</Status><EditorialOffice>DEMO ${name}</EditorialOffice></Control><Head xmlns="http://xml.kishou.go.jp/jmaxml1/informationBasis1/"><Title>${name} DEMO</Title><ReportDateTime>2026-09-06T12:00:00+09:00</ReportDateTime><InfoType>発表</InfoType><Headline><Text>DEMO — synthetic data, not current weather.</Text><Information type="気象警報・注意報（府県予報区等）"><Item><Kind><Name>${label}</Name><Code>${kind}</Code></Kind><Areas><Area><Name>${name}</Name><Code>${code}</Code></Area></Areas></Item></Information></Headline></Head></Report>`)}
let ty=fs.readFileSync('fixtures/official/typhoon.xml','utf8').replace('<Status>通常</Status>','<Status>訓練</Status>');
fs.writeFileSync('fixtures/demo/typhoon.xml',ty);
