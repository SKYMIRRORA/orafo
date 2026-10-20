// Design consistency checks only. No API calls, real media, or domain writes.
import { readFileSync } from 'node:fs';
import assert from 'node:assert/strict';

const caseUrl = new URL('./creation-case-30s.json', import.meta.url);
const original = JSON.parse(readFileSync(caseUrl, 'utf8'));

function validate(c) {
  let checks = 0;
  const check = (condition, message) => { assert.ok(condition, message); checks++; };
  check(c.designOnly && !c.apiPayload && c.mediaData === 'synthetic-not-generated', 'fixture must not claim real media or an API payload');
  check(c.brief.timebase === 1000 && c.brief.targetDurationTick === 30000, '30s at 1000 ticks/s');
  check(c.shots.length === 6 && c.entities.characters.length === 2 && c.entities.scenes.length === 2, 'six shots, two characters, two scenes');
  check(c.referenceTasks.length === 4 && c.keyframeTasks.length === 6 && c.videoTasks.length === 6 && c.speechTasks.length === 3, 'production counts');
  check(!c.brief.narration && c.brief.backgroundMusic === null, 'no added narration or music');
  check(c.capabilities.image.internalReferenceRole === 'object' && c.capabilities.image.outboundFormat === 'ordered-image-data-url-array-without-role-field', 'semantic image roles, internal object role, and ordered wire images are distinct');
  check(c.capabilities.video.firstFrameCount === 1 && !c.capabilities.video.lastFrameSupported, 'single first frame, no unsupported last-frame control');

  const tasks = [...c.referenceTasks, ...c.speechTasks, ...c.keyframeTasks, ...c.videoTasks];
  const byId = new Map(tasks.map(t => [t.id, t]));
  const shots = new Map(c.shots.map(s => [s.id, s]));
  const entities = new Set([...c.entities.characters, ...c.entities.scenes].map(e => e.id));
  check(byId.size === tasks.length, 'unique task identities');
  check(new Set(tasks.map(t => t.output)).size === tasks.length, 'unique output slots');
  check(shots.size === 6, 'unique shot identities');
  const slicedIds = c.executionSlices.flatMap(s => s.taskIds);
  check(slicedIds.length === tasks.length && new Set(slicedIds).size === tasks.length, 'each task has one bounded execution slice');
  for (const slice of c.executionSlices) {
    check(slice.taskIds.length <= 16 && slice.maximumParallelism >= 1 && slice.maximumParallelism <= 4, `bounded slice ${slice.id}`);
    for (const id of slice.taskIds) check(byId.has(id), `known slice task ${id}`);
  }
  check(c.quantityConfirmation.required && c.quantityConfirmation.status === 'not-granted-by-this-design-fixture', 'design fixture does not grant quantity confirmation');
  check(c.quantityConfirmation.plannedImageOutputs === c.referenceTasks.length + c.keyframeTasks.length && c.quantityConfirmation.plannedVideoRequests === c.videoTasks.length && c.quantityConfirmation.plannedSpeechRequests === c.speechTasks.length, 'confirmation matches planned counts');
  check(c.quantityConfirmation.syntheticRequestedVideoTick === c.videoTasks.reduce((total, t) => total + t.requestedDurationTick, 0), 'confirmation uses requested quantity, not source or output length');
  const refIds = new Set(c.referenceTasks.map(t => t.id));
  for (const t of c.referenceTasks) check(entities.has(t.entity), `reference entity ${t.entity}`);
  const visiting = new Set();
  const visited = new Set();
  function visit(id) {
    check(byId.has(id), `known dependency ${id}`);
    check(!visiting.has(id), `acyclic dependency ${id}`);
    if (visited.has(id)) return;
    visiting.add(id);
    for (const parent of byId.get(id).dependsOn) visit(parent);
    visiting.delete(id);
    visited.add(id);
  }
  for (const t of tasks) visit(t.id);

  let cursor = 0;
  const expectedLines = [];
  for (const shot of c.shots) {
    check(shot.startTick === cursor && shot.durationTick === 5000, `contiguous five-second shot ${shot.id}`);
    cursor += shot.durationTick;
    check(entities.has(shot.sceneId), `scene exists for ${shot.id}`);
    check(shot.referenceTaskIds.length <= c.capabilities.image.maximumReferences, `reference capacity ${shot.id}`);
    check(new Set(shot.referenceTaskIds).size === shot.referenceTaskIds.length, `no duplicate reference ${shot.id}`);
    for (const id of shot.referenceTaskIds) check(refIds.has(id), `known reference ${id}`);
    expectedLines.push(...shot.lineIds);
    const key = c.keyframeTasks.find(t => t.shotId === shot.id);
    const video = c.videoTasks.find(t => t.shotId === shot.id);
    check(key && video, `keyframe/video slots ${shot.id}`);
    check(JSON.stringify(key.referenceTaskIds) === JSON.stringify(shot.referenceTaskIds), `shown and actual planned refs agree ${shot.id}`);
    for (const id of key.referenceTaskIds) check(key.dependsOn.includes(id), `keyframe waits for ${id}`);
    for (const id of shot.lineIds) check(key.dependsOn.includes(`tts:${id}`), `timing prerequisite ${id}`);
    check(video.firstFrameTaskId === key.id && video.dependsOn.includes(key.id), `bound first frame ${shot.id}`);
    const seconds = video.requestedDurationTick / c.brief.timebase;
    for (const range of Object.values(c.capabilities.video.durationSeconds)) check(Number.isInteger(seconds) && seconds >= range[0] && seconds <= range[1], `local adapter duration range ${shot.id}`);
  }
  check(cursor === c.brief.targetDurationTick, 'planned total duration');
  check(new Set(expectedLines).size === 3 && expectedLines.length === 3, 'exactly three nonduplicated dialogue lines');
  check(c.entities.props[0].firstLitShot === 'S5' && !c.entities.props[0].standaloneImageReference, 'lamp is first lit at S5, within scene reference');
  check(shots.get('S3').lampState === 'absent' && shots.get('S5').lampState === 'first-lit-by-girl-left-hand', 'lamp story-state assertions');

  cursor = 0;
  check(c.timeline.clips.length === 6 && new Set(c.timeline.clips.map(t => t.id)).size === 6, 'six distinct clip usages');
  for (const clip of [...c.timeline.clips].sort((a, b) => a.startTick - b.startTick)) {
    const shot = shots.get(clip.shotId);
    const source = byId.get(clip.videoTaskId);
    check(source && source.shotId === clip.shotId, `clip source matches ${clip.id}`);
    check(clip.startTick === cursor && clip.startTick === shot.startTick && clip.durationTick === shot.durationTick, `timeline coverage ${clip.id}`);
    check(clip.sourceInTick >= 0 && clip.sourceInTick + clip.durationTick <= source.syntheticSourceDurationTick, `no source shortage ${clip.id}`);
    cursor += clip.durationTick;
  }
  check(cursor === c.brief.targetDurationTick, 'timeline total');
  check(c.timeline.captions.length === 3, 'three captions');
  for (const line of c.speechTasks) {
    const shot = shots.get(line.shotId);
    const caption = c.timeline.captions.find(t => t.lineId === line.lineId);
    check(expectedLines.includes(line.lineId) && shot.lineIds.includes(line.lineId), `line belongs to shot ${line.lineId}`);
    check(line.timelineStartTick >= shot.startTick && line.timelineStartTick + line.syntheticDurationTick <= shot.startTick + shot.durationTick, `speech fits shot ${line.lineId}`);
    check(caption && caption.audioTaskId === line.id && caption.text === line.text, `caption source/text ${line.lineId}`);
    check(caption.startTick === line.timelineStartTick && caption.endTick === line.timelineStartTick + line.syntheticDurationTick, `caption timing ${line.lineId}`);
  }
  const reviewIds = c.reviewBatches.flatMap(b => b.items);
  check(new Set(reviewIds).size === tasks.length && reviewIds.length === tasks.length, 'all candidate tasks reviewed once');
  for (const id of reviewIds) check(byId.has(id), `known reviewed task ${id}`);
  for (const batch of c.reviewBatches) check(batch.mode === 'explicit-user-selection', 'no invented automatic adoption');
  const edit = c.editScenarios.find(e => e.id === 'third-shot-motion-only');
  check(edit.newProviderTasks.length === 1 && edit.newProviderTasks[0] === 'video:S3', 'motion-only edit generates one video');
  check(edit.replaceClipIds.length === 1 && edit.replaceClipIds[0] === 'C3' && edit.keptFirstFrame === 'key:S3', 'motion-only edit reuses first frame, replaces one usage');
  check(edit.tailFrameDependentShots.length === 0 && !c.videoTasks.some(t => t.dependsOn.some(id => id.startsWith('video:'))), 'base case has no invented sequential tail-frame dependency');
  check(!edit.newProviderTasks.some(id => edit.preserveTaskIds.includes(id)), 'preserved tasks are not regenerated');
  check(c.capabilities.render.compileOwner === 'backend' && c.capabilities.render.pageIntegration === 'stopped', 'render is backend-owned and not claimed integrated');
  return checks;
}

const checks = validate(original);
const rejected = [];
const mutations = {
  'fourth-reference': c => c.shots[2].referenceTaskIds.push('ref:doorstep'),
  'short-source-black-gap': c => { c.videoTasks[2].syntheticSourceDurationTick = 4600; },
  'overlong-dialogue': c => { c.speechTasks[2].syntheticDurationTick = 7000; },
  'dependency-cycle': c => c.referenceTasks[0].dependsOn.push('key:S1'),
  'whole-film-redo-for-local-edit': c => c.editScenarios[0].newProviderTasks.push('video:S1')
};
for (const [name, mutate] of Object.entries(mutations)) {
  const changed = structuredClone(original);
  mutate(changed);
  assert.throws(() => validate(changed), undefined, `${name} must be rejected`);
  rejected.push(name);
}
console.log(JSON.stringify({ designOnly: true, caseId: original.id, checksPassed: checks, deliberatelyInvalidCasesRejected: rejected, notVerified: ['real-provider-output', 'actual-voice-availability', 'Go-HTTP-contract', 'domain-adoption', 'renderer', 'creative-quality'] }, null, 2));
