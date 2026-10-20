import fs from 'node:fs';import vm from 'node:vm';import assert from 'node:assert/strict';import test from 'node:test';import crypto from 'node:crypto';
import {validateRequest} from './request.mjs';
const uuid=()=>crypto.randomUUID(),hash='a'.repeat(64),book=uuid(),panel=uuid(),place=uuid();
const profile={digest:hash,fonts:[]};
function request(){return{schemaVersion:1,renderId:uuid(),sourceDigest:hash,profileDigest:hash,page:{entityId:uuid(),revision:1,properties:{width:120,height:120,background:'#ffffff',comic:{schemaVersion:1,role:'page',partRevisions:{},page:{bookEntityId:book,readingOrder:[place]}},elements:[{id:place,type:'panel',x:0,y:0,width:120,height:120,opacity:1,rotation:0,placement:{sourceEntityId:panel,empty:false,clipToFrame:true,fit:'contain',borderColor:'#000000',borderWidth:0}}]}},panels:[{entityId:panel,revision:1,properties:{width:120,height:90,background:'#ffffff',comic:{schemaVersion:1,role:'panel',partRevisions:{},panel:{visualAction:'原稿',anchors:[]}},elements:[]}}],images:[],fonts:[],modes:['composite','artwork','lettering']};}
test('crop first then uniform cover centered; contain keeps full Panel',()=>{const context=vm.createContext({});vm.runInContext(fs.readFileSync(new URL('./comic.bundle.js',import.meta.url),'utf8'),context);const fn=context.OrafoComic.placementTransform;
 const c=fn({x:10,y:20,width:120,height:60},{width:120,height:90},'crop',{x:30,y:0,width:60,height:90});assert.equal(c.scale,2);assert.equal(c.x,10);assert.equal(c.y,-40);assert.equal(c.width,120);assert.equal(c.height,180);assert.equal(c.source.x,30);
 const a=fn({x:0,y:0,width:120,height:120},{width:120,height:90},'contain');assert.equal(a.scale,1);assert.equal(a.y,15);assert.equal(a.height,90);
 assert.throws(()=>fn({x:0,y:0,width:120,height:120},{width:120,height:90},'crop',{x:100,y:0,width:60,height:90}));
});
test('valid closed source and same Panel independent placements',()=>{let v=request();validateRequest(v,profile);const l=structuredClone(v.page.properties.elements[0]);l.id=uuid();l.placement.fit='crop';l.placement.sourceCrop={x:20,y:5,width:70,height:70};v.page.properties.elements.push(l);v.page.properties.comic.page.readingOrder.unshift(l.id);validateRequest(v,profile);assert.equal(v.panels.length,1)});
for(const [name,mutate]of Object.entries({
 'external URL':v=>v.page.properties.url='https://invalid.test/x',
 'HTML layer':v=>v.page.properties.elements.push({type:'html',html:'<img src=x>'}),
 'arbitrary path':v=>v.page.properties.elements[0].path='M0,0L1,1',
 'recursive panel':v=>v.panels[0].properties.elements=structuredClone(v.page.properties.elements),
 'crop outside original':v=>{let p=v.page.properties.elements[0].placement;p.fit='crop';p.sourceCrop={x:110,y:0,width:20,height:30}},
 'missing reading placement':v=>v.page.properties.comic.page.readingOrder=[],
 'unconsumed panel':v=>{let p=structuredClone(v.panels[0]);p.entityId=uuid();v.panels.push(p)},
 'foreign profile':v=>v.profileDigest='b'.repeat(64),
 'null layer':v=>v.page.properties.elements[0].hidden=null,
 'extra browser argument':v=>v.browserArgs=['--disable-web-security'],
 'unknown output mode':v=>v.modes=['svg'],
 'cumulative pixels':v=>{v.page.properties.width=8192;v.page.properties.height=4096;v.panels[0].properties.width=8192;v.panels[0].properties.height=4096},
}))test('rejects '+name,()=>{const v=request();mutate(v);assert.throws(()=>validateRequest(v,profile))});
