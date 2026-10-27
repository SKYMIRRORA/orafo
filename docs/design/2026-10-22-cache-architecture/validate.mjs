// Checks this design's structure and references only. Does not execute domain APIs.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const dir=path.dirname(fileURLToPath(import.meta.url));
const root=path.resolve(dir,'../../..');
const spec=JSON.parse(fs.readFileSync(path.join(dir,'contracts.json'),'utf8'));
assert.equal(spec.kind,'orafo.cache.architecture.design');
assert.equal(spec.progress,'只定规则');
assert.equal(spec.sourceBaselines.runtimeVerified,false);
const unique=rows=>{const ids=rows.map(row=>row.id);assert.equal(new Set(ids).size,ids.length,'duplicate ID');return new Map(rows.map(row=>[row.id,row]));};
const policies=unique(spec.policies),adapters=unique(spec.adapters),stages=unique(spec.stages),invariants=unique(spec.invariants),cases=unique(spec.cases);
assert.equal(spec.decisions.replayOnReconnect,false);
assert.equal(spec.decisions.genericMutationEndpoint,false);
assert.equal(spec.decisions.offlinePrivateReadingDefault,false);
assert.equal(spec.decisions.feedSequence,'per_authorized_audience_and_generation');
for(const id of ['protected_draft','protected_journal'])assert.equal(policies.get(id).evictable,false);
assert.equal(policies.get('protected_journal').autoReplay,false);
assert.equal(policies.get('protected_journal').retainsUncertain,true);
assert.equal(policies.get('validated_read_dto').requiresServerWhitelistDTO,true);
assert.equal(policies.get('validated_read_dto').rawExecutionPayloadAllowed,false);
assert.equal(policies.get('live_sensitive').persistence,'deny');
for(const row of spec.adapters){
  assert.ok(policies.has(row.policyId),row.id);assert.ok(policies.has(row.recoveryPolicyId),row.id);
  assert.equal(row.mutationOwner,'original_domain_client');assert.equal(row.implementedRegistration,false);
  for(const field of ['authorityId','dataEpoch','workspaceId','actorId'])assert.ok(row.requiredScope.includes(field),`${row.id} ${field}`);
  assert.ok(row.versionFields.length&&row.tags.length,row.id);for(const id of row.stages)assert.ok(stages.has(id),id);
}
const visiting=new Set(),done=new Set();
function visit(id){assert.ok(stages.has(id),id);assert.ok(!visiting.has(id),`dependency cycle ${id}`);if(done.has(id))return;visiting.add(id);const row=stages.get(id);assert.equal(row.runtimeVerified,false);for(const dep of row.dependsOn)visit(dep);visiting.delete(id);done.add(id);}
for(const id of stages.keys())visit(id);
const used=new Set(),usedAdapters=new Set();
for(const row of spec.cases){
  assert.equal(row.status,'not_run');assert.ok(row.scenario&&row.expected);
  for(const id of row.adapterIds){assert.ok(adapters.has(id),id);usedAdapters.add(id);}
  for(const id of row.stageIds)assert.ok(stages.has(id),id);
  for(const id of row.invariantIds){assert.ok(invariants.has(id),id);used.add(id);}
  const source=fs.readFileSync(path.join(root,row.source.path),'utf8');assert.ok(source.split(/\r?\n/).includes(row.source.anchor),row.id);
}
for(const id of invariants.keys())assert.ok(used.has(id),`unmapped invariant ${id}`);
for(const id of adapters.keys())assert.ok(usedAdapters.has(id),`unmapped adapter ${id}`);
const catalog=JSON.parse(fs.readFileSync(path.join(root,'docs/design/feature-details-foundation.json'),'utf8'));
unique(spec.operations);
for(const row of spec.operations){
  const item=catalog.items.find(item=>item.id===row.id);assert.ok(item,`unregistered operation ${row.id}`);
  // The specification is the original design snapshot. Later catalog progress
  // belongs to the current authoritative ledger and must not be forced back to
  // design-only to make this structural check pass. Scenarios stay NOT-RUN.
  assert.equal(row.progress,'只定规则');
  assert.ok(['只定规则','库里有','有边界','能走'].includes(item.progress),`invalid current progress ${row.id}`);
  assert.equal(item.title,row.title);
  assert.equal(item.source.path,row.source.path);assert.equal(item.source.anchor,row.source.anchor);
}
const delivery=fs.readFileSync(path.join(dir,'04-delivery.md'),'utf8');
assert.deepEqual([...delivery.matchAll(/^\| (CA-\d{2}) \|/gm)].map(match=>match[1]),[...cases.keys()]);
for(const file of fs.readdirSync(dir).filter(name=>name.endsWith('.md'))){
  const text=fs.readFileSync(path.join(dir,file),'utf8');
  for(const match of text.matchAll(/\]\(([^\s)]+)\)/g)){
    const href=match[1];if(/^(https?:|#)/.test(href))continue;
    const target=path.resolve(dir,decodeURI(href.split('#')[0]));assert.ok(fs.existsSync(target),`${file}: missing ${href}`);
  }
}
console.log(`Design structure PASS: ${adapters.size} adapters, ${policies.size} policies, ${stages.size} acyclic stages, ${cases.size} NOT-RUN scenarios, ${invariants.size} mapped invariants; no runtime validation claimed.`);
