import { describe, expect, it } from 'vitest';
import { activeCamera, appendPath, createBox, dot, dumpBoxes, figureParts, frameSize, groundHit, groupActors, loadBoxes, normalize, orbitCamera, pickActorId, projectPoint, removeActors, samplePath, stageFromPreset, sub, translateActors, visibleActors } from './director-stage';
import { hotTemplates, visibleHotTemplates } from './hot-templates';
import { getSkill } from '../studio';

describe('director stage', () => {
 it('keeps a blank stage to one camera and puts the duel camera over the near figure', () => {
  const blank = stageFromPreset('blank');
  expect(blank.actors.filter(item => item.kind === 'figure')).toHaveLength(0);
  expect(blank.actors.filter(item => item.kind === 'camera')).toHaveLength(1);
  const duel = stageFromPreset('duel');
  const near = duel.actors.find(item => item.id === 'duel-a');
  const far = duel.actors.find(item => item.id === 'duel-b');
  const camera = duel.actors.find(item => item.id === 'duel-cam');
  expect(near && far && camera).toBeTruthy();
  if (!near || !far || !camera) return;
  const nearDistance = Math.hypot(camera.position.x - near.position.x, camera.position.z - near.position.z);
  const farDistance = Math.hypot(camera.position.x - far.position.x, camera.position.z - far.position.z);
  expect(nearDistance).toBeLessThan(farDistance);
  expect(dot(normalize(sub(far.position, camera.position)), normalize(sub(camera.aim, camera.position)))).toBeGreaterThan(0.75);
  expect(figureParts('crouch').find(part => part.s.y > 0.3 && part.c.y < 1)?.c.y ?? 1).toBeLessThan(figureParts('stand').find(part => part.c.y > 1.4)?.c.y ?? 0);
 });

 it('projects the look target near the frame center and hits the ground from that view', () => {
  const camera = orbitCamera({ yaw: 0.4, pitch: 0.5, distance: 8, target: { x: 0, y: 0.8, z: 0 } }, 42, 16 / 9);
  const frame = { x: 0, y: 0, width: 1280, height: 720 };
  const projected = projectPoint(camera.target, camera, frame);
  expect(projected.visible).toBe(true);
  expect(projected.x).toBeGreaterThan(600);
  expect(projected.x).toBeLessThan(680);
  expect(projected.y).toBeGreaterThan(320);
  expect(projected.y).toBeLessThan(400);
  const ground = { x: 0.4, y: 0, z: -0.2 };
  const groundPoint = projectPoint(ground, camera, frame);
  const hit = groundHit(camera, frame, groundPoint.x, groundPoint.y, 0);
  expect(hit).toBeTruthy();
  expect(Math.hypot(hit!.x - ground.x, hit!.z - ground.z)).toBeLessThan(0.05);
  expect(frameSize('16:9')).toEqual({ width: 1280, height: 720 });
  expect(frameSize('9:16').height).toBeGreaterThan(frameSize('9:16').width);
 });

 it('picks the visible figure, skips a hidden one, and moves a group together', () => {
  const stage = stageFromPreset('duel');
  const camera = orbitCamera(stage.orbit, 42, 16 / 9);
  const frame = { x: 0, y: 0, width: 960, height: 540 };
  const near = stage.actors.find(item => item.id === 'duel-a');
  expect(near).toBeTruthy();
  if (!near) return;
  const point = projectPoint({ x: near.position.x, y: 1.05, z: near.position.z }, camera, frame);
  expect(pickActorId(stage, camera, frame, point.x, point.y)).toBe('duel-a');
  const hidden = { ...stage, actors: stage.actors.map(item => item.id === 'duel-a' ? { ...item, hidden: true } : item) };
  expect(pickActorId(hidden, camera, frame, point.x, point.y)).not.toBe('duel-a');
  const grouped = groupActors(stage, ['duel-a', 'duel-b']);
  const moved = translateActors(grouped, ['duel-a', 'duel-b'], { x: 1, y: 0, z: -0.5 });
  expect(moved.actors.find(item => item.id === 'duel-a')?.position.x).toBeCloseTo((near.position.x + 1), 5);
  expect(visibleActors(moved).some(item => item.id === 'duel-cam')).toBe(true);
  expect(activeCamera(removeActors(moved, ['duel-cam']))?.id).not.toBe('duel-cam');
 });

 it('stores a path and round-trips saved stages without keeping broken records', () => {
  const stage = appendPath(appendPath(stageFromPreset('push'), { x: 1, y: 4, z: 1 }), { x: 1.02, y: 0, z: 1.02 });
  const start = samplePath(stage.path, 0, stage.pathHeight);
  const end = samplePath(stage.path, 1, stage.pathHeight);
  expect(start?.at.z).toBeCloseTo(stage.path[0].z, 5);
  expect(start?.at.y).toBe(stage.pathHeight);
  expect(end?.at.z).toBeCloseTo(stage.path[stage.path.length - 1].z, 5);
  const saved = loadBoxes(dumpBoxes([createBox('line'), stageFromPreset('blank')]));
  expect(saved).toHaveLength(2);
  expect(saved.some(item => item.actors.some(actor => actor.kind === 'figure'))).toBe(true);
  expect(loadBoxes('{')).toEqual([]);
  expect(loadBoxes(JSON.stringify({ boxes: [{ id: 'x', name: '坏', actors: [] }] }))).toEqual([]);
 });
});

describe('hot templates', () => {
 it('splits recommend, drama and music without dangling skills', () => {
  expect(visibleHotTemplates('recommend').some(item => item.id === 'stage-duel')).toBe(true);
  expect(visibleHotTemplates('recommend').some(item => item.action.type === 'skill' && item.action.skillId === 'story-short')).toBe(true);
  expect(visibleHotTemplates('music').map(item => item.id)).toEqual(['skill-music']);
  expect(visibleHotTemplates('drama').every(item => item.category === 'drama')).toBe(true);
  for (const item of hotTemplates) {
   if (item.action.type === 'skill') expect(getSkill(item.action.skillId)?.name).toBeTruthy();
  }
  expect(visibleHotTemplates('play').some(item => item.action.type === 'director')).toBe(true);
 });
});
