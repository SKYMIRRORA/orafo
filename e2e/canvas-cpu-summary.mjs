// node e2e/canvas-cpu-summary.mjs <cpu-profile.json> <sourcemap-dist> <output.json>
// Diagnostic self/inclusive CPU samples are not ordinary interaction p95.
import fs from 'node:fs';
import path from 'node:path';
import { TraceMap,originalPositionFor } from '@jridgewell/trace-mapping';
const [input,dist,output]=process.argv.slice(2);
if(!input||!dist||!output)throw Error('Expected profile path, matching source-map build, and output path.');
const profile=JSON.parse(fs.readFileSync(input,'utf8')),maps=new Map(),nodes=new Map(profile.nodes.map(node=>[node.id,node])),parents=new Map(),frames=new Map();
for(const node of profile.nodes)for(const id of node.children??[])parents.set(id,node.id);
function frame(node){
 if(frames.has(node.id))return frames.get(node.id);
 const current=node.callFrame;let result=current.functionName||'(anonymous)';
 if(current.url.includes('/assets/')){
  const name=path.basename(new URL(current.url).pathname),file=path.join(dist,'assets',name+'.map');
  if(fs.existsSync(file)){let map=maps.get(name);if(!map){map=new TraceMap(JSON.parse(fs.readFileSync(file,'utf8')));maps.set(name,map);}const original=originalPositionFor(map,{line:current.lineNumber+1,column:current.columnNumber});result=`${original.source??name}:${original.line??current.lineNumber} ${original.name??current.functionName}`;}
 }
 frames.set(node.id,result);return result;
}
const self=new Map(),inclusive=new Map();
for(let i=0;i<profile.samples.length;i++){
 let id=profile.samples[i];const ms=profile.timeDeltas[i]/1000,key=frame(nodes.get(id));self.set(key,(self.get(key)??0)+ms);
 const seen=new Set();while(id){const key=frame(nodes.get(id));if(!seen.has(key))inclusive.set(key,(inclusive.get(key)??0)+ms);seen.add(key);id=parents.get(id);}
}
const top=(map,appOnly=false)=>[...map].filter(([key])=>!appOnly||key.includes('/web/')).sort((a,b)=>b[1]-a[1]).slice(0,25).map(([location,ms])=>({location,ms:Math.round(ms)}));
fs.writeFileSync(output,JSON.stringify({diagnosticOnly:true,self:top(self),appSelf:top(self,true),appInclusive:top(inclusive,true)},null,2)+'\n');
