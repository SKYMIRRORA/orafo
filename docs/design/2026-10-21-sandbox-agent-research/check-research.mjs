import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const directory=path.dirname(fileURLToPath(import.meta.url));
const expected=['README.md','01-manus-evidence.md','02-sandbox-gap.md','03-agent-gap.md','04-system-design.md','05-evaluation.md'];
let localLinks=0;
for(const filename of expected) {
  const file=path.join(directory,filename);
  assert.ok(fs.existsSync(file),`Missing research document: ${filename}`);
  const text=fs.readFileSync(file,'utf8');
  assert.match(text,/R-1018-12/,`Missing requirement boundary: ${filename}`);
  assert.ok(!text.includes('cite'),'Internal web references must be usable source links');
  for(const match of text.matchAll(/\]\(([^)]+)\)/g)) {
    const href=match[1].replace(/^<|>$/g,'').split('#')[0];
    if(!href||/^[a-z][a-z0-9+.-]*:/i.test(href))continue;
    assert.ok(fs.existsSync(path.resolve(path.dirname(file),decodeURIComponent(href))),`Missing local link ${filename}: ${href}`);
    localLinks++;
  }
}
const catalog=JSON.parse(fs.readFileSync(path.join(directory,'acceptance-cases.json'),'utf8'));
assert.equal(catalog.requirementId,'R-1018-12');
assert.equal(catalog.status,'planned_not_run');
const ids=new Set(),layers=new Set();
for(const item of catalog.cases) {
  assert.match(item.id,/^E\d{2}$/); assert.ok(!ids.has(item.id),'Duplicate case'); ids.add(item.id);
  for(const key of ['layer','action','fault','oracle'])assert.ok(typeof item[key]==='string'&&item[key].trim(),`Missing ${key}: ${item.id}`);
  for(const key of ['preconditions','evidence'])assert.ok(Array.isArray(item[key])&&item[key].length&&item[key].every(value=>typeof value==='string'&&value.trim()),`Missing ${key}: ${item.id}`);
  assert.equal(item.status,'planned_not_run','Static catalog cannot turn planned scenarios into runtime passes');
  layers.add(item.layer);
}
assert.equal(ids.size,24);
const evaluation=fs.readFileSync(path.join(directory,'05-evaluation.md'),'utf8');
for(const id of ids)assert.ok(evaluation.includes(`| ${id} |`),`Missing human-readable acceptance case ${id}`);
const root=path.resolve(directory,'../../..');
for(const file of ['README.md','AGENTS.md','CLAUDE.md','docs/design/2026-10-需求台账.md','docs/design/2026-10-20-module-progress.md','docs/design/2026-10-19-features-and-progress.md']) {
  const text=fs.readFileSync(path.join(root,file),'utf8');
  assert.match(text,/R-1018-12/); assert.ok(text.includes('2026-10-21-sandbox-agent-research/README.md'),`Missing current research registry link: ${file}`);
}
const details=JSON.parse(fs.readFileSync(path.join(root,'docs/design/feature-details-foundation.json'),'utf8')).items;
const ownDetails=details.filter(item=>/^D-SBX-/.test(item.id));
assert.equal(ownDetails.length,7);
const detailIDs=new Set(ownDetails.map(item=>item.id));
assert.equal(detailIDs.size,7);
for(const item of ownDetails) {
  // Subsequent W0..W5 implementation has its own receipts. The research
  // scenario catalog above remains planned; this check never awards a runtime pass.
  if (['D-SBX-001','D-SBX-002'].includes(item.id)) assert.equal(item.progress,'有边界');
  else if (['D-SBX-003','D-SBX-004','D-SBX-005','D-SBX-006'].includes(item.id)) assert.ok(['库里有','有边界'].includes(item.progress));
  else assert.equal(item.progress,'只定规则');
  assert.equal(item.parentName,'素材检查');
  const sourceLines=fs.readFileSync(path.join(root,item.source.path),'utf8').split(/\r?\n/);
  const matches=sourceLines.filter(text=>text.trim()===item.source.anchor);
  assert.equal(matches.length,1,`Ambiguous detail anchor: ${item.id}`);
  assert.equal(sourceLines[item.source.line-1]?.trim(),item.source.anchor,`Stale detail line: ${item.id}`);
  for(const relation of item.relations??[])assert.ok(detailIDs.has(relation.targetId)&&relation.type==='required'&&relation.targetId!==item.id,`Invalid design dependency: ${item.id}`);
}
const visiting=new Set(),visited=new Set(),byID=new Map(ownDetails.map(item=>[item.id,item]));
function visit(id){assert.ok(!visiting.has(id),'Design dependency cycle');if(visited.has(id))return;visiting.add(id);for(const relation of byID.get(id).relations??[])visit(relation.targetId);visiting.delete(id);visited.add(id);}
for(const id of detailIDs)visit(id);
console.log(JSON.stringify({status:'passed_static_research_checks_only',documents:expected.length,localLinks,plannedCases:ids.size,layers:layers.size,registryFiles:6,operationEntries:7,laterImplementationEntries:6,businessOrIsolationTestsRunByThisChecker:0,manusAccountTrialsRun:0}));
