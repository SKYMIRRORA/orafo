import {parseDirectorMesh,parseDirectorEnvironment,type DirectorMesh,type DirectorEnvironment} from './director-imports';
export type Vec3 = { x: number; y: number; z: number };
export type Pose = 'stand' | 'crouch' | 'face' | 'lookback' | 'walk' | 'watch' | 'sit' | 'kneel';
export type ActorKind = 'figure' | 'box' | 'cylinder' | 'camera' | 'crowd';
export type StageRatio = '16:9' | '9:16' | '1:1' | '2.35:1';
export type DirectorPreset = 'blank' | 'duel' | 'line' | 'multi' | 'push';
export type StageTool = 'move' | 'rotate' | 'scale' | 'path';

export type Actor = {
 mesh?:DirectorMesh;
 id: string;
 name: string;
 kind: ActorKind;
 color: string;
 position: Vec3;
 rotationY: number;
 scale: number;
 size: Vec3;
 pose: Pose;
 hidden: boolean;
 groupId: string | null;
 fov: number;
 aim: Vec3;
 crowd: number;
};

export type StageGroup = { id: string; name: string; hidden: boolean };

export type Orbit = { yaw: number; pitch: number; distance: number; target: Vec3 };

export type Stage = {
 environment?:DirectorEnvironment;
 id: string;
 name: string;
 actors: Actor[];
 groups: StageGroup[];
 path: Vec3[];
 pathHeight: number;
 ratio: StageRatio;
 activeCameraId: string | null;
 orbit: Orbit;
 updatedAt: number;
};

export type DrawCamera = { eye: Vec3; target: Vec3; fov: number; aspect: number };

export const DIRECTOR_BOXES_KEY = 'orafo.director.boxes.v1';
export const DIRECTOR_PRESET_KEY = 'orafo.director.preset';
export const poseNames: Record<Pose, string> = {
 stand: '站立',
 crouch: '半蹲',
 face: '伸手',
 lookback: '回头',
 walk: '行走',
 watch: '观察',
 sit: '坐下',
 kneel: '单膝',
};
export const directorPresets: { id: DirectorPreset; name: string; summary: string }[] = [
 { id: 'blank', name: '空白片场', summary: '只有一台机位，人和道具自己摆' },
 { id: 'duel', name: '双人肩后', summary: '一人在前景，机位从肩后看向对面' },
 { id: 'line', name: '四人队列', summary: '四个体态和一面矮墙，用来定队形' },
 { id: 'multi', name: '同一场多机位', summary: '人不动，正面和侧面各一台机位' },
 { id: 'push', name: '推近轨迹', summary: '一条靠近人物的机位轨迹，只预演素模' },
];

const kinds = new Set<ActorKind>(['figure', 'box', 'cylinder', 'camera', 'crowd']);
const poses = new Set<Pose>(['stand', 'crouch', 'face', 'lookback', 'walk', 'watch', 'sit', 'kneel']);
const ratios = new Set<StageRatio>(['16:9', '9:16', '1:1', '2.35:1']);
const figureColors = ['#d7b59a', '#8fb8c9', '#c9a27a', '#b7c4a4', '#d2b0c4'];

export function v(x: number, y: number, z: number): Vec3 {
 return { x, y, z };
}
export function add(a: Vec3, b: Vec3): Vec3 {
 return { x: a.x + b.x, y: a.y + b.y, z: a.z + b.z };
}
export function sub(a: Vec3, b: Vec3): Vec3 {
 return { x: a.x - b.x, y: a.y - b.y, z: a.z - b.z };
}
export function scale(a: Vec3, n: number): Vec3 {
 return { x: a.x * n, y: a.y * n, z: a.z * n };
}
export function dot(a: Vec3, b: Vec3): number {
 return a.x * b.x + a.y * b.y + a.z * b.z;
}
export function cross(a: Vec3, b: Vec3): Vec3 {
 return { x: a.y * b.z - a.z * b.y, y: a.z * b.x - a.x * b.z, z: a.x * b.y - a.y * b.x };
}
export function length(a: Vec3): number {
 return Math.hypot(a.x, a.y, a.z);
}
export function normalize(a: Vec3): Vec3 {
 const n = length(a);
 return n < 1e-6 ? { x: 0, y: 0, z: 1 } : scale(a, 1 / n);
}
export function lerp(a: number, b: number, t: number): number {
 return a + (b - a) * t;
}

export function yawToward(from: Vec3, to: Vec3): number {
 return Math.atan2(-(to.x - from.x), to.z - from.z) * 180 / Math.PI;
}

export function frameSize(ratio: StageRatio): { width: number; height: number } {
 if (ratio === '9:16') return { width: 720, height: 1280 };
 if (ratio === '1:1') return { width: 960, height: 960 };
 if (ratio === '2.35:1') return { width: 1280, height: 545 };
 return { width: 1280, height: 720 };
}

export function frameAspect(ratio: StageRatio): number {
 const size = frameSize(ratio);
 return size.width / size.height;
}

export function fitFrame(canvasWidth: number, canvasHeight: number, ratio: StageRatio): { x: number; y: number; width: number; height: number } {
 const target = frameAspect(ratio);
 const canvas = canvasWidth / Math.max(1, canvasHeight);
 if (canvas > target) {
  const width = canvasHeight * target;
  return { x: (canvasWidth - width) / 2, y: 0, width, height: canvasHeight };
 }
 const height = canvasWidth / target;
 return { x: 0, y: (canvasHeight - height) / 2, width: canvasWidth, height };
}

function finite(value: unknown, fallback: number): number {
 return typeof value === 'number' && Number.isFinite(value) ? value : fallback;
}
function vec(value: unknown, fallback: Vec3): Vec3 {
 if (!value || typeof value !== 'object') return fallback;
 const item = value as Partial<Vec3>;
 return { x: finite(item.x, fallback.x), y: finite(item.y, fallback.y), z: finite(item.z, fallback.z) };
}
function idOf(prefix: string): string {
 return `${prefix}-${Math.random().toString(36).slice(2, 8)}`;
}

export function orbitCamera(orbit: Orbit, fov: number, aspect: number): DrawCamera {
 const pitch = Math.min(1.2, Math.max(0.08, orbit.pitch));
 const distance = Math.min(28, Math.max(1.6, orbit.distance));
 const eye = {
  x: orbit.target.x + distance * Math.cos(pitch) * Math.sin(orbit.yaw),
  y: orbit.target.y + distance * Math.sin(pitch),
  z: orbit.target.z + distance * Math.cos(pitch) * Math.cos(orbit.yaw),
 };
 return { eye, target: orbit.target, fov, aspect };
}

function actor(partial: Partial<Actor> & Pick<Actor, 'id' | 'name' | 'kind'>): Actor {
 const position = partial.position ?? v(0, 0, 0);
 return {
  id: partial.id,
  name: partial.name,
  kind: partial.kind,
  color: partial.color ?? '#d7b59a',
  position,
  rotationY: partial.rotationY ?? 0,
  scale: partial.scale ?? 1,
  size: partial.size ?? v(1, 1, 1),
  pose: partial.pose ?? 'stand',
  hidden: partial.hidden ?? false,
  groupId: partial.groupId ?? null,
  fov: partial.fov ?? 35,
  aim: partial.aim ?? add(position, v(0, 1.1, -2)),
  crowd: partial.crowd ?? (partial.kind === 'crowd' ? 4 : 1),
  ...(partial.mesh?{mesh:partial.mesh}:{}),
 };
}

function cameraAt(id: string, name: string, eye: Vec3, aim: Vec3, fov = 35): Actor {
 return actor({ id, name, kind: 'camera', color: '#e7e2c5', position: eye, aim, fov, scale: 1 });
}

export function stageFromPreset(preset: string, now = Date.now()): Stage {
 const orbit: Orbit = { yaw: 0.62, pitch: 0.58, distance: 6.4, target: v(0, 0.8, 0) };
 const base = (name: string, actors: Actor[], path: Vec3[] = [], pathHeight = 1.45): Stage => ({
  id: 'preset',
  name,
  actors,
  groups: [],
  path,
  pathHeight,
  ratio: '16:9',
  activeCameraId: actors.find(item => item.kind === 'camera')?.id ?? null,
  orbit,
  updatedAt: now,
 });
 if (preset === 'duel') {
  const left = v(-0.85, 0, 0.7);
  const right = v(0.95, 0, -1.15);
  const forward = normalize(v(right.x - left.x, 0, right.z - left.z));
  const back = scale(forward, -1);
  const rightSide = v(forward.z, 0, -forward.x);
  const eye = add(add(add(left, scale(back, 1.7)), scale(rightSide, 0.55)), v(0, 1.55, 0));
  return base('双人肩后', [
   actor({ id: 'duel-a', name: '人物甲', kind: 'figure', color: '#d7b59a', position: left, rotationY: yawToward(left, right), pose: 'stand' }),
   actor({ id: 'duel-b', name: '人物乙', kind: 'figure', color: '#8fb8c9', position: right, rotationY: yawToward(right, left), pose: 'face' }),
   actor({ id: 'duel-table', name: '矮台', kind: 'box', color: '#6e7c74', position: v(0.05, 0.28, -0.15), size: v(0.9, 0.56, 0.7), scale: 1 }),
   cameraAt('duel-cam', '机位 A', eye, add(right, v(0, 1.25, 0)), 32),
  ]);
 }
 if (preset === 'line') {
  const spots = [-1.65, -0.55, 0.55, 1.65];
  const poses: Pose[] = ['crouch', 'stand', 'walk', 'watch'];
  const people = spots.map((x, index) => actor({
   id: `line-${index + 1}`,
   name: `人物 ${index + 1}`,
   kind: 'figure',
   color: figureColors[index],
   position: v(x, 0, 0.15),
   rotationY: 180,
   pose: poses[index],
  }));
  return base('四人队列', [
   ...people,
   actor({ id: 'line-wall', name: '矮墙', kind: 'box', color: '#5e6a72', position: v(0, 0.7, -1.7), size: v(4.4, 1.4, 0.18) }),
   cameraAt('line-cam', '低机位', v(0.2, 0.72, 3.4), v(0, 1, 0), 38),
  ]);
 }
 if (preset === 'multi') {
  const person = v(0, 0, 0);
  return base('同一场多机位', [
   actor({ id: 'multi-a', name: '人物', kind: 'figure', color: '#d7b59a', position: person, rotationY: 180, pose: 'watch' }),
   cameraAt('multi-front', '正面', v(0.2, 1.45, 3.3), v(0, 1.2, 0), 34),
   cameraAt('multi-side', '侧面', v(2.8, 1.35, 0.4), v(0, 1.15, 0), 40),
  ]);
 }
 if (preset === 'push') {
  return base('推近轨迹', [
   actor({ id: 'push-a', name: '人物', kind: 'figure', color: '#d7b59a', position: v(0, 0, 0), rotationY: 180, pose: 'stand' }),
   cameraAt('push-cam', '轨迹机位', v(0, 1.5, 4.2), v(0, 1.2, 0), 36),
  ], [v(0, 0, 4.2), v(0, 0, 2.8), v(0.25, 0, 1.8)], 1.5);
 }
 return base('空白片场', [cameraAt('blank-cam', '机位 A', v(0, 1.6, 5.2), v(0, 1, 0), 35)]);
}

export function createBox(preset: string, now = Date.now()): Stage {
 const stage = stageFromPreset(preset, now);
 const known = directorPresets.find(item => item.id === preset);
 return { ...stage, id: idOf('box'), name: known?.name ?? stage.name, updatedAt: now };
}

export function defaultOrbit(): Orbit {
 return { yaw: 0.62, pitch: 0.58, distance: 6.4, target: v(0, 0.8, 0) };
}

function pruneGroups(stage: Stage): Stage {
 const used = new Set(stage.actors.map(item => item.groupId).filter((id): id is string => !!id));
 return { ...stage, groups: stage.groups.filter(group => used.has(group.id)) };
}

export function addActor(stage: Stage, kind: ActorKind, now = Date.now()): Stage {
 const count = stage.actors.filter(item => item.kind === kind).length + 1;
 const names: Record<ActorKind, string> = { figure: '人物', box: '方块', cylinder: '圆柱', camera: '机位', crowd: '群众' };
 const position = v((count - 1) * 0.8 - 0.4, kind === 'box' ? 0.4 : kind === 'cylinder' ? 0.5 : kind === 'camera' ? 1.5 : 0, kind === 'camera' ? 3 : 0);
 const color = kind === 'figure' || kind === 'crowd' ? figureColors[(count - 1) % figureColors.length] : kind === 'camera' ? '#e7e2c5' : '#7d8b84';
 const next = actor({
  id: idOf(kind),
  name: `${names[kind]} ${count}`,
  kind,
  color,
  position,
  pose: 'stand',
  size: kind === 'box' ? v(0.8, 0.8, 0.8) : kind === 'cylinder' ? v(0.7, 1, 0.7) : v(1, 1, 1),
  fov: 35,
  aim: kind === 'camera' ? v(0, 1, 0) : add(position, v(0, 1.1, -2)),
  crowd: kind === 'crowd' ? 4 : 1,
  rotationY: kind === 'camera' ? 0 : 180,
 });
 return { ...stage, actors: [...stage.actors, next], activeCameraId: kind === 'camera' && !stage.activeCameraId ? next.id : stage.activeCameraId, updatedAt: now };
}

export function patchActor(stage: Stage, id: string, patch: Partial<Actor>, now = Date.now()): Stage {
 return {
  ...stage,
  updatedAt: now,
  actors: stage.actors.map(item => item.id === id ? { ...item, ...patch, id: item.id, kind: item.kind } : item),
 };
}

export function removeActors(stage: Stage, ids: string[], now = Date.now()): Stage {
 const set = new Set(ids);
 const actors = stage.actors.filter(item => !set.has(item.id));
 const active = stage.activeCameraId && set.has(stage.activeCameraId) ? actors.find(item => item.kind === 'camera')?.id ?? null : stage.activeCameraId;
 return pruneGroups({ ...stage, actors, activeCameraId: active, updatedAt: now });
}

export function translateActors(stage: Stage, ids: string[], delta: Vec3, now = Date.now()): Stage {
 const set = new Set(ids);
 return {
  ...stage,
  updatedAt: now,
  actors: stage.actors.map(item => set.has(item.id) ? { ...item, position: add(item.position, delta), aim: add(item.aim, delta) } : item),
 };
}

export function rotateActors(stage: Stage, ids: string[], deltaDeg: number, now = Date.now()): Stage {
 const set = new Set(ids);
 const rad = deltaDeg * Math.PI / 180;
 return {
  ...stage,
  updatedAt: now,
  actors: stage.actors.map(item => {
   if (!set.has(item.id)) return item;
   if (item.kind === 'camera') {
    const offset = sub(item.aim, item.position);
    const aim = {
     x: item.position.x + offset.x * Math.cos(rad) - offset.z * Math.sin(rad),
     y: item.aim.y,
     z: item.position.z + offset.x * Math.sin(rad) + offset.z * Math.cos(rad),
    };
    return { ...item, aim };
   }
   return { ...item, rotationY: item.rotationY + deltaDeg };
  }),
 };
}

export function scaleActors(stage: Stage, ids: string[], factor: number, now = Date.now()): Stage {
 const set = new Set(ids);
 const next = Math.min(4, Math.max(0.25, factor));
 return {
  ...stage,
  updatedAt: now,
  actors: stage.actors.map(item => {
   if (!set.has(item.id)) return item;
   if (item.kind === 'camera') return { ...item, fov: Math.min(80, Math.max(15, item.fov * next)) };
   return { ...item, scale: Math.min(4, Math.max(0.25, item.scale * next)) };
  }),
 };
}

export function groupActors(stage: Stage, ids: string[], now = Date.now()): Stage {
 if (ids.length < 2) return stage;
 const id = idOf('group');
 const group: StageGroup = { id, name: `编组 ${stage.groups.length + 1}`, hidden: false };
 const set = new Set(ids);
 return pruneGroups({
  ...stage,
  updatedAt: now,
  groups: [...stage.groups, group],
  actors: stage.actors.map(item => set.has(item.id) ? { ...item, groupId: id } : item),
 });
}

export function renameGroup(stage: Stage, id: string, name: string, now = Date.now()): Stage {
 const next = name.trim().slice(0, 24);
 if (!next) return stage;
 return { ...stage, updatedAt: now, groups: stage.groups.map(group => group.id === id ? { ...group, name: next } : group) };
}

export function setGroupHidden(stage: Stage, id: string, hidden: boolean, now = Date.now()): Stage {
 return { ...stage, updatedAt: now, groups: stage.groups.map(group => group.id === id ? { ...group, hidden } : group) };
}

export function visibleActors(stage: Stage): Actor[] {
 const hidden = new Set(stage.groups.filter(group => group.hidden).map(group => group.id));
 return stage.actors.filter(item => !item.hidden && !(item.groupId && hidden.has(item.groupId)));
}

export function appendPath(stage: Stage, point: Vec3, now = Date.now()): Stage {
 if (stage.path.length >= 16) return stage;
 const last = stage.path[stage.path.length - 1];
 if (last && Math.hypot(last.x - point.x, last.z - point.z) < 0.2) return stage;
 return { ...stage, updatedAt: now, path: [...stage.path, { x: point.x, y: 0, z: point.z }] };
}

export function clearPath(stage: Stage, now = Date.now()): Stage {
 return { ...stage, path: [], updatedAt: now };
}

export function samplePath(path: Vec3[], t: number, height: number): { at: Vec3; look: Vec3 } | null {
 if (path.length < 2) return null;
 const span = path.length - 1;
 const f = Math.min(1, Math.max(0, t)) * span;
 const index = Math.min(span - 1, Math.floor(f));
 const u = f - index;
 const a = path[index];
 const b = path[index + 1];
 const at = { x: lerp(a.x, b.x, u), y: height, z: lerp(a.z, b.z, u) };
 const ahead = path[Math.min(path.length - 1, index + 1)];
 let look = v(ahead.x, 1.05, ahead.z);
 if (Math.hypot(look.x - at.x, look.z - at.z) < 0.08) {
  const prev = path[Math.max(0, index - 1)];
  look = v(at.x + (at.x - prev.x), 1.05, at.z + (at.z - prev.z));
 }
 return { at, look };
}

export function activeCamera(stage: Stage): Actor | null {
 return stage.actors.find(item => item.id === stage.activeCameraId && item.kind === 'camera')
  ?? stage.actors.find(item => item.kind === 'camera')
  ?? null;
}

export function viewCamera(stage: Stage, mode: 'director' | 'camera', pathT: number | null, aspect = frameAspect(stage.ratio)): DrawCamera | null {
 if (mode === 'camera' && pathT !== null) {
  const sample = samplePath(stage.path, pathT, stage.pathHeight);
  if (sample) return { eye: sample.at, target: sample.look, fov: activeCamera(stage)?.fov ?? 35, aspect };
 }
 if (mode === 'camera') {
  const cam = activeCamera(stage);
  if (!cam) return null;
  return { eye: cam.position, target: cam.aim, fov: cam.fov, aspect };
 }
 return orbitCamera(stage.orbit, 42, aspect);
}

export type Part = { c: Vec3; s: Vec3; rx?: number; ry?: number; tone?: number };

export function figureParts(pose: Pose): Part[] {
 const head: Part = { c: v(0, 1.62, 0), s: v(0.22, 0.24, 0.2), tone: 0.92 };
 const nose: Part = { c: v(0, 1.6, 0.12), s: v(0.05, 0.05, 0.06), tone: 0.7 };
 const torso: Part = { c: v(0, 1.18, 0), s: v(0.36, 0.46, 0.18) };
 const pelvis: Part = { c: v(0, 0.9, 0), s: v(0.28, 0.16, 0.16), tone: 0.86 };
 const arm = (x: number): Part => ({ c: v(x, 1.02, 0.02), s: v(0.1, 0.46, 0.1), tone: 0.9 });
 const leg = (x: number): Part => ({ c: v(x, 0.38, 0), s: v(0.12, 0.76, 0.12), tone: 0.82 });
 if (pose === 'crouch') {
  return [
   { c: v(0, 1.22, 0.08), s: v(0.22, 0.22, 0.2), tone: 0.92 },
   { c: v(0, 1.2, 0.18), s: v(0.05, 0.05, 0.05), tone: 0.7 },
   { c: v(0, 0.9, 0.06), s: v(0.34, 0.36, 0.18) },
   { c: v(0, 0.62, 0.08), s: v(0.28, 0.14, 0.16), tone: 0.86 },
   { c: v(-0.24, 0.78, 0.1), s: v(0.1, 0.32, 0.1), tone: 0.9 },
   { c: v(0.24, 0.78, 0.1), s: v(0.1, 0.32, 0.1), tone: 0.9 },
   { c: v(-0.1, 0.42, 0.2), s: v(0.12, 0.16, 0.36), tone: 0.82 },
   { c: v(0.1, 0.42, 0.2), s: v(0.12, 0.16, 0.36), tone: 0.82 },
   { c: v(-0.1, 0.16, 0.34), s: v(0.1, 0.32, 0.1), tone: 0.78 },
   { c: v(0.1, 0.16, 0.34), s: v(0.1, 0.32, 0.1), tone: 0.78 },
  ];
 }
 if (pose === 'face') return [head, nose, torso, pelvis, arm(-0.28), { c: v(0.16, 1.22, 0.28), s: v(0.1, 0.1, 0.42), tone: 0.9 }, leg(-0.1), leg(0.1)];
 if (pose === 'lookback') return [{ ...head, ry: 150 }, { ...nose, c: v(0.1, 1.6, -0.02), ry: 150 }, torso, pelvis, arm(-0.28), arm(0.28), leg(-0.1), leg(0.1)];
 if (pose === 'walk') {
  return [
   head, nose, torso, pelvis, arm(-0.28), { c: v(0.26, 1.08, -0.12), s: v(0.1, 0.4, 0.1), tone: 0.9 },
   { c: v(-0.1, 0.46, 0.16), s: v(0.12, 0.18, 0.4), tone: 0.82 },
   { c: v(-0.1, 0.16, 0.28), s: v(0.1, 0.32, 0.1), tone: 0.78 },
   { c: v(0.1, 0.42, -0.12), s: v(0.12, 0.5, 0.12), tone: 0.82 },
  ];
 }
 if (pose === 'watch') return [{ ...head, c: v(0, 1.6, 0.06) }, { ...nose, c: v(0, 1.58, 0.16) }, { ...torso, rx: 12 }, pelvis, arm(-0.28), arm(0.28), leg(-0.1), leg(0.1)];
 if (pose === 'sit') {
  return [
   { ...head, c: v(0, 1.18, 0) },
   { ...nose, c: v(0, 1.16, 0.12) },
   { ...torso, c: v(0, 0.82, 0) },
   { ...pelvis, c: v(0, 0.52, 0) },
   { c: v(-0.22, 0.7, 0.04), s: v(0.1, 0.34, 0.1), tone: 0.9 },
   { c: v(0.22, 0.7, 0.04), s: v(0.1, 0.34, 0.1), tone: 0.9 },
   { c: v(-0.1, 0.48, 0.22), s: v(0.12, 0.14, 0.4), tone: 0.82 },
   { c: v(0.1, 0.48, 0.22), s: v(0.12, 0.14, 0.4), tone: 0.82 },
   { c: v(-0.1, 0.2, 0.4), s: v(0.1, 0.36, 0.1), tone: 0.78 },
   { c: v(0.1, 0.2, 0.4), s: v(0.1, 0.36, 0.1), tone: 0.78 },
  ];
 }
 if (pose === 'kneel') {
  return [
   head, nose, torso, { ...pelvis, c: v(0, 0.7, 0.05) }, arm(-0.28), arm(0.28),
   { c: v(-0.12, 0.42, 0.16), s: v(0.12, 0.16, 0.36), tone: 0.82 },
   { c: v(-0.12, 0.16, 0.32), s: v(0.1, 0.3, 0.1), tone: 0.78 },
   { c: v(0.12, 0.28, -0.02), s: v(0.12, 0.5, 0.12), tone: 0.8 },
  ];
 }
 return [head, nose, torso, pelvis, arm(-0.28), arm(0.28), leg(-0.1), leg(0.1)];
}

function rotX(p: Vec3, deg: number): Vec3 {
 const a = deg * Math.PI / 180;
 return { x: p.x, y: p.y * Math.cos(a) - p.z * Math.sin(a), z: p.y * Math.sin(a) + p.z * Math.cos(a) };
}
function rotY(p: Vec3, deg: number): Vec3 {
 const a = deg * Math.PI / 180;
 return { x: p.x * Math.cos(a) + p.z * Math.sin(a), y: p.y, z: -p.x * Math.sin(a) + p.z * Math.cos(a) };
}

export function partCorners(part: Part): Vec3[] {
 const hx = part.s.x / 2;
 const hy = part.s.y / 2;
 const hz = part.s.z / 2;
 const signs = [[-1, -1, -1], [1, -1, -1], [1, 1, -1], [-1, 1, -1], [-1, -1, 1], [1, -1, 1], [1, 1, 1], [-1, 1, 1]];
 return signs.map(([ix, iy, iz]) => add(rotY(rotX(v(ix * hx, iy * hy, iz * hz), part.rx ?? 0), part.ry ?? 0), part.c));
}

export function placeLocal(actorItem: Actor, local: Vec3, shiftX = 0): Vec3 {
 const scaled = v((local.x + shiftX) * actorItem.scale, local.y * actorItem.scale, local.z * actorItem.scale);
 const yaw = actorItem.rotationY * Math.PI / 180;
 return {
  x: actorItem.position.x + scaled.x * Math.cos(yaw) - scaled.z * Math.sin(yaw),
  y: actorItem.position.y + scaled.y,
  z: actorItem.position.z + scaled.x * Math.sin(yaw) + scaled.z * Math.cos(yaw),
 };
}

export function anchorOf(item: Actor): Vec3 {
 if (item.kind === 'figure' || item.kind === 'crowd') return add(item.position, v(0, 1.05 * item.scale, 0));
 if (item.kind === 'camera') return item.position;
 return item.position;
}

export function projectPoint(point: Vec3, camera: DrawCamera, frame: { x: number; y: number; width: number; height: number }): { x: number; y: number; depth: number; visible: boolean } {
 const forward = normalize(sub(camera.target, camera.eye));
 const worldUp = Math.abs(forward.y) > 0.98 ? v(0, 0, 1) : v(0, 1, 0);
 const right = normalize(cross(forward, worldUp));
 const up = normalize(cross(right, forward));
 const rel = sub(point, camera.eye);
 const depth = dot(rel, forward);
 const tan = Math.tan((camera.fov * Math.PI / 180) / 2);
 const ndcX = depth > 0.05 ? (dot(rel, right) / depth) / (tan * camera.aspect) : 0;
 const ndcY = depth > 0.05 ? (dot(rel, up) / depth) / tan : 0;
 return {
  x: frame.x + (ndcX + 1) / 2 * frame.width,
  y: frame.y + (1 - ndcY) / 2 * frame.height,
  depth,
  visible: depth > 0.05 && ndcX > -1.4 && ndcX < 1.4 && ndcY > -1.4 && ndcY < 1.4,
 };
}

export function screenRay(camera: DrawCamera, frame: { x: number; y: number; width: number; height: number }, sx: number, sy: number): { origin: Vec3; dir: Vec3 } {
 const forward = normalize(sub(camera.target, camera.eye));
 const worldUp = Math.abs(forward.y) > 0.98 ? v(0, 0, 1) : v(0, 1, 0);
 const right = normalize(cross(forward, worldUp));
 const up = normalize(cross(right, forward));
 const ndcX = ((sx - frame.x) / frame.width) * 2 - 1;
 const ndcY = 1 - ((sy - frame.y) / frame.height) * 2;
 const tan = Math.tan((camera.fov * Math.PI / 180) / 2);
 return { origin: camera.eye, dir: normalize(add(forward, add(scale(right, ndcX * tan * camera.aspect), scale(up, ndcY * tan)))) };
}

export function groundHit(camera: DrawCamera, frame: { x: number; y: number; width: number; height: number }, sx: number, sy: number, planeY = 0): Vec3 | null {
 const { origin, dir } = screenRay(camera, frame, sx, sy);
 if (Math.abs(dir.y) < 1e-5) return null;
 const t = (planeY - origin.y) / dir.y;
 if (t < 0) return null;
 return { x: origin.x + dir.x * t, y: planeY, z: origin.z + dir.z * t };
}

export function pickActorId(stage: Stage, camera: DrawCamera, frame: { x: number; y: number; width: number; height: number }, sx: number, sy: number): string | null {
 let best: { id: string; score: number } | null = null;
 for (const item of visibleActors(stage)) {
  const projected = projectPoint(anchorOf(item), camera, frame);
  if (!projected.visible) continue;
  const distance = Math.hypot(projected.x - sx, projected.y - sy);
  const limit = Math.max(26, Math.min(72, 22 * item.scale * (frame.width / Math.max(projected.depth, 0.8)) / 8));
  if (distance > limit) continue;
  const score = distance + projected.depth * 0.02;
  if (!best || score < best.score) best = { id: item.id, score };
 }
 return best?.id ?? null;
}

export function gizmoAxis(origin: Vec3, camera: DrawCamera, frame: { x: number; y: number; width: number; height: number }, sx: number, sy: number): 'x' | 'y' | 'z' | null {
 const start = projectPoint(origin, camera, frame);
 if (!start.visible) return null;
 const axes: { id: 'x' | 'y' | 'z'; tip: Vec3 }[] = [
  { id: 'x', tip: add(origin, v(0.9, 0, 0)) },
  { id: 'y', tip: add(origin, v(0, 0.9, 0)) },
  { id: 'z', tip: add(origin, v(0, 0, 0.9)) },
 ];
 let best: { id: 'x' | 'y' | 'z'; distance: number } | null = null;
 for (const axis of axes) {
  const end = projectPoint(axis.tip, camera, frame);
  if (!end.visible) continue;
  const distance = pointSegment(sx, sy, start.x, start.y, end.x, end.y);
  if (distance > 12) continue;
  if (!best || distance < best.distance) best = { id: axis.id, distance };
 }
 return best?.id ?? null;
}

function pointSegment(px: number, py: number, ax: number, ay: number, bx: number, by: number): number {
 const abx = bx - ax;
 const aby = by - ay;
 const denom = abx * abx + aby * aby;
 const t = denom < 1e-6 ? 0 : Math.min(1, Math.max(0, ((px - ax) * abx + (py - ay) * aby) / denom));
 return Math.hypot(px - (ax + abx * t), py - (ay + aby * t));
}

export function movedOnAxis(start: Vec3, startHit: Vec3, nextHit: Vec3, axis: 'x' | 'z'): Vec3 {
 if (axis === 'x') return { x: start.x + (nextHit.x - startHit.x), y: start.y, z: start.z };
 return { x: start.x, y: start.y, z: start.z + (nextHit.z - startHit.z) };
}

export function yawFromDrag(center: { x: number; y: number }, start: { x: number; y: number }, next: { x: number; y: number }, startYaw: number): number {
 const a = Math.atan2(start.y - center.y, start.x - center.x);
 const b = Math.atan2(next.y - center.y, next.x - center.x);
 return startYaw + (b - a) * 180 / Math.PI;
}

export function scaleFactor(center: { x: number; y: number }, start: { x: number; y: number }, next: { x: number; y: number }): number {
 const base = Math.max(12, Math.hypot(start.x - center.x, start.y - center.y));
 const nextDistance = Math.max(12, Math.hypot(next.x - center.x, next.y - center.y));
 return nextDistance / base;
}

export function selectionPivot(items: Actor[]): Vec3 {
 if (!items.length) return v(0, 0, 0);
 return {
  x: items.reduce((sum, item) => sum + item.position.x, 0) / items.length,
  y: items.reduce((sum, item) => sum + anchorOf(item).y, 0) / items.length,
  z: items.reduce((sum, item) => sum + item.position.z, 0) / items.length,
 };
}

function parseActor(value: unknown): Actor | null {
 if (!value || typeof value !== 'object') return null;
 const item = value as Partial<Actor>;
 const mesh=item.mesh===undefined?undefined:parseDirectorMesh(item.mesh);if(item.mesh!==undefined&&!mesh)return null;
 if (typeof item.id !== 'string' || typeof item.name !== 'string' || !kinds.has(item.kind as ActorKind)) return null;
 return actor({
  id: item.id,
  ...(mesh?{mesh}:{}),
  name: item.name.slice(0, 24),
  kind: item.kind as ActorKind,
  color: typeof item.color === 'string' && /^#[0-9a-fA-F]{6}$/.test(item.color) ? item.color : '#d7b59a',
  position: vec(item.position, v(0, 0, 0)),
  rotationY: finite(item.rotationY, 0),
  scale: Math.min(4, Math.max(0.25, finite(item.scale, 1))),
  size: vec(item.size, v(1, 1, 1)),
  pose: poses.has(item.pose as Pose) ? item.pose as Pose : 'stand',
  hidden: item.hidden === true,
  groupId: typeof item.groupId === 'string' ? item.groupId : null,
  fov: Math.min(80, Math.max(15, finite(item.fov, 35))),
  aim: vec(item.aim, v(0, 1, -2)),
  crowd: Math.min(8, Math.max(1, Math.round(finite(item.crowd, item.kind === 'crowd' ? 4 : 1)))),
 });
}

export function parseStage(value: unknown): Stage | null {
 if (!value || typeof value !== 'object') return null;
 const item = value as Partial<Stage>;
 const environment=item.environment===undefined?undefined:parseDirectorEnvironment(item.environment);if(item.environment!==undefined&&!environment)return null;
 if (typeof item.id !== 'string' || typeof item.name !== 'string' || !Array.isArray(item.actors)) return null;
 const actors = item.actors.map(parseActor).filter((entry): entry is Actor => !!entry);
 if (actors.length !== item.actors.length||actors.reduce((sum,item)=>sum+(item.mesh?.faces.length??0),0)>4000) return null;
 if (!actors.length && (!Array.isArray(item.groups) || !Array.isArray(item.path) || !item.orbit || !ratios.has(item.ratio as StageRatio))) return null;
 const groups = Array.isArray(item.groups) ? item.groups.flatMap(group => {
  if (!group || typeof group !== 'object') return [];
  const entry = group as Partial<StageGroup>;
  return typeof entry.id === 'string' && typeof entry.name === 'string' ? [{ id: entry.id, name: entry.name.slice(0, 24), hidden: entry.hidden === true }] : [];
 }) : [];
 const path = Array.isArray(item.path) ? item.path.slice(0, 16).map(point => vec(point, v(0, 0, 0))) : [];
 const orbit = item.orbit && typeof item.orbit === 'object' ? item.orbit as Partial<Orbit> : {};
 return {
  id: item.id,
  name: item.name.slice(0, 32) || '未命名片场',
  actors,
  groups,
  path,
  pathHeight: Math.min(4, Math.max(0.4, finite(item.pathHeight, 1.45))),
  ratio: ratios.has(item.ratio as StageRatio) ? item.ratio as StageRatio : '16:9',
  activeCameraId: typeof item.activeCameraId === 'string' ? item.activeCameraId : actors.find(entry => entry.kind === 'camera')?.id ?? null,
  orbit: {
   yaw: finite(orbit.yaw, 0.55),
   pitch: Math.min(1.2, Math.max(0.08, finite(orbit.pitch, 0.42))),
   distance: Math.min(28, Math.max(1.6, finite(orbit.distance, 8.5))),
   target: vec(orbit.target, v(0, 0.9, 0)),
  },
  updatedAt: finite(item.updatedAt, 0),
  ...(environment?{environment}:{}),
 };
}

export function loadBoxes(raw: string | null): Stage[] {
 if (!raw) return [];
 try {
  const data = JSON.parse(raw) as { boxes?: unknown };
  if (!data || !Array.isArray(data.boxes)) return [];
  return data.boxes.map(parseStage).filter((stage): stage is Stage => !!stage).sort((a, b) => b.updatedAt - a.updatedAt);
 } catch {
  return [];
 }
}

export function dumpBoxes(boxes: Stage[]): string {
 return JSON.stringify({ version: 1, boxes });
}

export function queueDirectorPreset(preset: string) {
 try { sessionStorage.setItem(DIRECTOR_PRESET_KEY, preset); } catch { /* 本次打开仍由调用方传入 */ }
}

export function takeDirectorPreset(): string | null {
 try {
  const value = sessionStorage.getItem(DIRECTOR_PRESET_KEY);
  sessionStorage.removeItem(DIRECTOR_PRESET_KEY);
  return value;
 } catch {
  return null;
 }
}
