import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';

// Offline design material only. Never reads environment files or calls services.
const root = path.resolve(import.meta.dirname, '../..');
const out = path.relative(root, import.meta.dirname).split(path.sep).join('/');
const sha = value => crypto.createHash('sha256').update(value).digest('hex');
const read = relative => fs.readFileSync(path.resolve(root, relative));
const json = relative => JSON.parse(read(relative));
const pin = relative => { const data = read(relative); return { path: relative, bytes: data.length, sha256: sha(data) }; };
const assert = (condition, message) => { if (!condition) throw new Error(message); };
const saveNew = (name, value) => fs.writeFileSync(path.join(import.meta.dirname, name), `${JSON.stringify(value, null, 2)}\n`, {flag:'wx'});

const protectedPaths = [
  'docs/requirements-evidence.json', 'docs/requirements-inventory.json', 'docs/requirements-matrix.md',
  'evidence/project-start-20261003/release-result.json',
];
const protectedBefore = protectedPaths.map(pin);
const inv = json('docs/requirements-inventory.json');
assert(inv.requirementCount === 313 && inv.sectionCount === 440, 'Unexpected requirement baseline');
assert(pin(protectedPaths[3]).sha256 === '2610bbd4afb6bc2b5fbbed475430a3e3996874e1bfb8ebb7bee3244adf10a1c0', 'Material baseline mismatch');
const manifests = [
  { role:'backend', root:'.local/backend-build-project-recipe-candidate-v1', expected:'a736dbad87525c149a2b1621d44eef446babd37ad7d5c1e19d5b8f74a969fb11', count:623 },
  { role:'frontend', root:'.local/frontend-build-material-start-candidate-v3', expected:'7f48ad8f8b83de91f9e365ed35bb08d7ae008f4ec1bda189ffbe72a57aa5f879', count:1002 },
];
for (const manifest of manifests) {
  assert(pin(`${manifest.root}/source-manifest.json`).sha256 === manifest.expected, `${manifest.role} manifest identity mismatch`);
  manifest.entries = json(`${manifest.root}/source-manifest.json`).files;
  assert(manifest.entries.length === manifest.count, `${manifest.role} count mismatch`);
}
const evidence = [
  ['backend','internal/data/templates.go','27-39','Existing narrative initialization creates four 4-second shot/placeholder pairs.'],
  ['backend','internal/data/project_creation.go','15-20,51-61,94-105','Creation preserves original name/kind/description and operation identity.'],
  ['backend','internal/data/store.go','396-417','Creation copies description into initial Brief.goal and initializes the selected template.'],
  ['backend','internal/domain/script.go','9-107,216','Structured block/scene/requirement/proposal/link types and existing block kinds.'],
  ['backend','internal/data/script.go','95-178,369-435,508-527','Existing initialization, saved projection, shot proposal/apply and result-only receipt.'],
  ['backend','internal/data/commands.go','495-509,1153','Existing commands and generic undo restriction.'],
  ['backend','internal/httpapi/script.go','1-110','Existing parse, revision and command read APIs.'],
  ['backend','internal/domain/project_recipe.go','1-100','Material recipe contract is product-card-specific; no story mutation through it.'],
  ['backend','internal/harness/tools.go','20-25','Current tool registry.'],
  ['backend','internal/harness/text_revision_types.go','1-250','H1 requires existing versioned text targets.'],
  ['backend','internal/harness/text_revision_repository.go',null,'Reusable durable run/proposal repository pattern.'],
  ['backend','internal/harness/text_revision_admission.go',null,'Reusable original admission identity pattern.'],
  ['backend','internal/harness/text_revision_tools.go',null,'Proposal-only tool pattern; no story tool currently exists.'],
  ['backend','internal/harness/text_revision_projection.go',null,'H1 projection/binding remains separately typed.'],
  ['backend','internal/harness/text_revision_handoff.go',null,'Original result and return-to-agent pattern.'],
  ['backend','internal/harness/text_revision_http.go','90-217','Existing H1 routes are not story routes.'],
  ['backend','internal/gateway/gateway.go','125-140','Text provider configuration field names, not secret values.'],
  ['backend','cmd/api/runtime.go','1-60','API Gateway/Temporal wiring.'],
  ['backend','cmd/worker/main.go','54-75,127-138','Worker uses gateway.FromEnv and durable Harness activities.'],
  ['frontend','studio/src/ProjectCreationDialog.tsx',null,'Existing creation surface and journal.'],
  ['frontend','studio/src/projectCreation.ts',null,'Original request and read-only recovery.'],
  ['frontend','studio/src/useLocalDraftJournal.ts',null,'Existing scoped local draft pattern.'],
  ['frontend','studio/src/ScriptStudio.tsx',null,'Existing structured editing, shot proposals and actual Take coverage confirmation.'],
  ['frontend','studio/src/ScriptFileIO.tsx',null,'Existing script file entry remains supported.'],
  ['frontend','studio/src/HarnessTextCreationFlow.tsx','58-60','Capabilities-based service readiness.'],
  ['frontend','studio/src/HarnessTextProposalStart.tsx',null,'H1 cannot start from zero existing text targets.'],
  ['frontend','studio/src/harnessTextRunModel.ts',null,'Frozen run identity and bounded generation.'],
  ['frontend','studio/src/harnessTextProposalClient.ts',null,'Typed proposal client.'],
  ['frontend','studio/src/harnessTextRunSubmission.test.ts',null,'Reusable meaningful submission-failure cases.'],
  ['frontend','studio/src/textRevisionQueue.ts',null,'Existing serialization and recovery pattern.'],
  ['frontend','studio/src/MediaProductionDialog.tsx',null,'Downstream media entry.'],
  ['frontend','studio/src/ReferenceProductionDialog.tsx',null,'Downstream reference entry.'],
  ['frontend','studio/src/TakeCompare.tsx',null,'Downstream candidate comparison.'],
  ['frontend','studio/src/Workbench.tsx',null,'Existing object and timeline surfaces.'],
  ['frontend','studio/src/Runtime.tsx',null,'Model and service readiness repair surface.'],
].map(([role,file,lines,claim]) => {
  const manifest = manifests.find(x=>x.role===role);
  const entry = manifest.entries.find(x=>x.path===file);
  assert(entry, `Source not in frozen manifest: ${role}/${file}`);
  const actual = pin(`${manifest.root}/${file}`);
  assert(actual.sha256===entry.sha256 && actual.bytes===entry.bytes, `Source mismatch: ${actual.path}`);
  return {...actual, role, lines, claim};
});
const sourceSpecs = inv.sources.map(source => {
  const p = pin(`../${source.path}`);
  assert(p.sha256 === source.sha256, `Spec changed: ${source.path}`);
  return {...p, inventorySource:source.path};
});
const scope = {
  'PF01.2': ['direct','One-sentence input, original identity, editable outline and stable resume only.','Other starting modes and complete four-entry journey remain.'],
  'PF07.1': ['direct','New story lands in existing structured ScriptDocument with stable scene/block IDs.','Full format interchange, split/merge lineage and large-script concurrency remain.'],
  'PF07.3': ['direct','Batch suggested shots link to confirmed script requirements and anchors.','Real-media reviewed coverage, clip source ranges and complete narrative coverage remain.'],
  'A01': ['direct','A proposal can be inspected, explicitly applied atomically and safely undone as a group.','Other object types and real creative outputs remain.'],
  'P02': ['parent-goal','This is only the editable story and scene/shot preparation stage.','Character/location direction, trials, real media/audio, rough cut and exported playable film remain.'],
  'UTD01': ['parent-goal','A one-sentence entry has honest saved input and a clear next action.','Other task recipes, preview bypass and full task switching remain.'],
};
const requirementRows = Object.entries(scope).map(([id,[relationship,proposedScope,stillRequired]]) => {
  const r=inv.requirements.find(x=>x.id===id); assert(r,`Missing requirement ${id}`);
  return {id,relationship,currentStatus:r.status,proposedRegistryWrite:false,statusAfterThisDraft:r.status,requirementRowSHA256:sha(JSON.stringify(r)),sourceClauses:r.occurrences,proposedScope,stillRequired,existingRemaining:r.remaining};
});
const explicitlyNotSatisfied = ['PF12.1','AI04','PX01'].map(id => {const r=inv.requirements.find(x=>x.id===id);return {id,currentStatus:r.status,sourceClauses:r.occurrences,reason:'No completion or status change is claimed by this design draft.'};});
const requirements = {schemaVersion:1,kind:'design-only-requirements-draft',implemented:false,productComplete:false,sourceInventory:pin('docs/requirements-inventory.json'),requirementRows,explicitlyNotSatisfied,registrationAllowed:false};
const sourceEvidence = {schemaVersion:1,kind:'offline-design-source-evidence',specs:sourceSpecs,materialCanonical:protectedBefore[3],manifests:manifests.map(x=>({role:x.role,...pin(`${x.root}/source-manifest.json`),files:x.count})),sourceFiles:evidence,configurationCodeOnly:['scripts/import-provider-config.mjs','scripts/run-native-binary.mjs','deploy/compose.yaml'].map(pin),credentialSourcePathOnly:'C:/Users/qianye/projects/SY/SY/backend/.env',credentialFileRead:false,networkOrServicesUsed:false};
const contract = pin(`${out}/contract.md`);
assert(contract.bytes > 10000, 'Missing full contract');
saveNew('requirements-draft.json',requirements);
saveNew('source-evidence.json',sourceEvidence);
const protectedAfter=protectedPaths.map(pin);
assert(JSON.stringify(protectedBefore)===JSON.stringify(protectedAfter),'Protected artifact changed while producing offline design');
const counts={}; for(const r of inv.requirements) counts[r.status]=(counts[r.status]||0)+1;
saveNew('result.json',{schemaVersion:1,status:'PASS',meaning:'Offline references and unchanged baseline verified; product is not implemented by this artifact.',implemented:false,productComplete:false,formalMutation:false,providerCall:false,contract,requirements:pin(`${out}/requirements-draft.json`),sourceEvidence:pin(`${out}/source-evidence.json`),producer:pin(`${out}/seal-draft.mjs`),checks:{allReferencedFrozenFilesMatchManifest:evidence.length,allFourSpecsMatchInventory:sourceSpecs.length,protectedBytesUnchanged:protectedBefore,requirementCount:inv.requirementCount,sectionCount:inv.sectionCount,statusCounts:counts}});
console.log(JSON.stringify({result:pin(`${out}/result.json`),contract,requirements:pin(`${out}/requirements-draft.json`),sourceEvidence:pin(`${out}/source-evidence.json`)}));
