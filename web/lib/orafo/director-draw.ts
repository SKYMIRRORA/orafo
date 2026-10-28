import {drawDirectorEnvironment} from './director-environment';
import {
 add, cross, dot, figureParts, fitFrame, normalize, partCorners, placeLocal, projectPoint, scale, sub, visibleActors,
 type Actor, type DrawCamera, type Part, type Stage, type StageTool, type Vec3,
} from './director-stage';

const quads = [
 [0, 1, 2, 3],
 [4, 5, 6, 7],
 [0, 4, 7, 3],
 [1, 2, 6, 5],
 [3, 2, 6, 7],
 [0, 1, 5, 4],
];

type Face = { depth: number; color: string; points: { x: number; y: number }[] };

function shade(hex: string, light: number): string {
 const n = hex.replace('#', '');
 const r = Number.parseInt(n.slice(0, 2), 16);
 const g = Number.parseInt(n.slice(2, 4), 16);
 const b = Number.parseInt(n.slice(4, 6), 16);
 const k = 0.32 + 0.68 * Math.max(0, Math.min(1, light));
 const channel = (value: number) => Math.round(Math.max(0, Math.min(255, value * k)));
 return `rgb(${channel(r)}, ${channel(g)}, ${channel(b)})`;
}

function tone(hex: string, amount: number): string {
 const n = hex.replace('#', '');
 const mix = (value: number) => Math.round(value * amount);
 return `#${[n.slice(0, 2), n.slice(2, 4), n.slice(4, 6)].map(part => mix(Number.parseInt(part, 16)).toString(16).padStart(2, '0')).join('')}`;
}

const lightDir = normalize({ x: 0.35, y: 0.85, z: 0.28 });

function faceFrom(world: Vec3[], color: string, camera: DrawCamera, frame: { x: number; y: number; width: number; height: number }): Face | null {
 const normal = normalize(cross(sub(world[1], world[0]), sub(world[2], world[0])));
 const projected = world.map(point => projectPoint(point, camera, frame));
 if (projected.every(point => point.depth < 0.05)) return null;
 const depth = projected.reduce((sum, point) => sum + point.depth, 0) / projected.length;
 return { depth, color: shade(color, dot(normal, lightDir)), points: projected };
}

function facesFor(corners: Vec3[], color: string, camera: DrawCamera, frame: { x: number; y: number; width: number; height: number }): Face[] {
 return quads.flatMap(quad => {
  const face = faceFrom(quad.map(index => corners[index]), color, camera, frame);
  return face ? [face] : [];
 });
}

function localCorners(part: Part, item: Actor, shiftX: number): Vec3[] {
 return partCorners(part).map(point => placeLocal(item, point, shiftX));
}

function boxCorners(item: Actor): Vec3[] {
 const size = { x: item.size.x * item.scale, y: item.size.y * item.scale, z: item.size.z * item.scale };
 return partCorners({ c: { x: 0, y: 0, z: 0 }, s: size }).map(point => placeLocal({ ...item, scale: 1, position: item.position }, point));
}

function cylinderCorners(item: Actor, step: number): Vec3[] {
 const radius = item.size.x * item.scale * 0.5;
 const height = item.size.y * item.scale;
 const angle = step * Math.PI / 3;
 const next = (step + 1) * Math.PI / 3;
 const y = height / 2;
 const ring = (theta: number, yy: number) => placeLocal({ ...item, scale: 1 }, { x: Math.cos(theta) * radius, y: yy, z: Math.sin(theta) * radius });
 return [ring(angle, -y), ring(next, -y), ring(next, y), ring(angle, y)];
}

function cameraCorners(item: Actor): Vec3[] {
 const forward = normalize(sub(item.aim, item.position));
 const worldUp = Math.abs(forward.y) > 0.96 ? { x: 0, y: 0, z: 1 } : { x: 0, y: 1, z: 0 };
 const right = normalize(cross(forward, worldUp));
 const up = normalize(cross(right, forward));
 const center = item.position;
 const hx = 0.16;
 const hy = 0.1;
 const hz = 0.22;
 const corner = (x: number, y: number, z: number) => add(center, add(add(scale(right, x), scale(up, y)), scale(forward, z)));
 return [corner(-hx, -hy, -hz), corner(hx, -hy, -hz), corner(hx, hy, -hz), corner(-hx, hy, -hz), corner(-hx, -hy, hz), corner(hx, -hy, hz), corner(hx, hy, hz), corner(-hx, hy, hz)];
}

function collect(stage: Stage, camera: DrawCamera, frame: { x: number; y: number; width: number; height: number }): Face[] {
 const faces: Face[] = [];
 for (const item of visibleActors(stage)) {
  if(item.mesh){for(const indices of item.mesh.faces){const face=faceFrom(indices.map(index=>placeLocal(item,item.mesh!.vertices[index])),item.color,camera,frame);if(face)faces.push(face)}}else if (item.kind === 'figure' || item.kind === 'crowd') {
   const count = item.kind === 'crowd' ? Math.min(8, Math.max(2, item.crowd)) : 1;
   for (let index = 0; index < count; index += 1) {
    const shift = (index - (count - 1) / 2) * 0.72;
    for (const part of figureParts(item.pose)) {
     faces.push(...facesFor(localCorners(part, item, shift), tone(item.color, part.tone ?? 1), camera, frame));
    }
   }
  } else if (item.kind === 'box') faces.push(...facesFor(boxCorners(item), item.color, camera, frame));
  else if (item.kind === 'cylinder') {
   for (let step = 0; step < 6; step += 1) {
    const face = faceFrom(cylinderCorners(item, step), item.color, camera, frame);
    if (face) faces.push(face);
   }
  } else faces.push(...facesFor(cameraCorners(item), item.color, camera, frame));
 }
 return faces.sort((a, b) => b.depth - a.depth);
}

function strokeLine(ctx: CanvasRenderingContext2D, a: { x: number; y: number; visible: boolean }, b: { x: number; y: number; visible: boolean }, color: string, width: number) {
 if (!a.visible && !b.visible) return;
 ctx.strokeStyle = color;
 ctx.lineWidth = width;
 ctx.beginPath();
 ctx.moveTo(a.x, a.y);
 ctx.lineTo(b.x, b.y);
 ctx.stroke();
}

export function drawStage(
 ctx: CanvasRenderingContext2D,
 stage: Stage,
 camera: DrawCamera,
 width: number,
 height: number,
 options: { selectedIds: string[]; tool: StageTool; mode: 'director' | 'camera'; pathT: number | null },
) {
 const frame = options.mode === 'camera' ? fitFrame(width, height, stage.ratio) : { x: 0, y: 0, width, height };
 camera = options.mode === 'director' ? { ...camera, aspect: width / Math.max(1, height) } : camera;
 ctx.clearRect(0, 0, width, height);
 ctx.fillStyle = '#0c0e0d';
 ctx.fillRect(0, 0, width, height);
 ctx.fillStyle = '#171c1a';
 ctx.fillRect(frame.x, frame.y, frame.width, frame.height);
 if(stage.environment)drawDirectorEnvironment(ctx,stage.environment,camera,frame);
 ctx.save();
 ctx.beginPath();
 ctx.rect(frame.x, frame.y, frame.width, frame.height);
 ctx.clip();
 ctx.strokeStyle = 'rgba(169,243,213,.16)';
 ctx.lineWidth = 1;
 ctx.fillStyle = '#121816';
 for (let x = -10; x < 10; x += 2) {
  for (let z = -10; z < 10; z += 2) {
   const tile = [
    projectPoint({ x, y: 0, z }, camera, frame),
    projectPoint({ x: x + 2, y: 0, z }, camera, frame),
    projectPoint({ x: x + 2, y: 0, z: z + 2 }, camera, frame),
    projectPoint({ x, y: 0, z: z + 2 }, camera, frame),
   ];
   if (tile.some(point => point.depth < 0.2)) continue;
   ctx.beginPath();
   tile.forEach((point, index) => index === 0 ? ctx.moveTo(point.x, point.y) : ctx.lineTo(point.x, point.y));
   ctx.closePath();
   ctx.fill();
  }
 }
 for (let grid = -8; grid <= 8; grid += 1) {
  const a = projectPoint({ x: grid, y: 0, z: -8 }, camera, frame);
  const b = projectPoint({ x: grid, y: 0, z: 8 }, camera, frame);
  const c = projectPoint({ x: -8, y: 0, z: grid }, camera, frame);
  const d = projectPoint({ x: 8, y: 0, z: grid }, camera, frame);
  strokeLine(ctx, a, b, grid === 0 ? 'rgba(169,243,213,.4)' : 'rgba(169,243,213,.14)', grid === 0 ? 1.4 : 1);
  strokeLine(ctx, c, d, grid === 0 ? 'rgba(120,170,210,.45)' : 'rgba(169,243,213,.14)', grid === 0 ? 1.4 : 1);
 }
 const scene = options.mode === 'camera' ? { ...stage, actors: stage.actors.filter(item => item.kind !== 'camera') } : stage;
 for (const face of collect(scene, camera, frame)) {
  ctx.beginPath();
  face.points.forEach((point, index) => index === 0 ? ctx.moveTo(point.x, point.y) : ctx.lineTo(point.x, point.y));
  ctx.closePath();
  ctx.fillStyle = face.color;
  ctx.fill();
 }
 if (stage.path.length) {
  ctx.strokeStyle = '#a9f3d5';
  ctx.lineWidth = 2;
  ctx.setLineDash([7, 6]);
  ctx.beginPath();
  stage.path.forEach((point, index) => {
   const projected = projectPoint({ x: point.x, y: 0.04, z: point.z }, camera, frame);
   if (index === 0) ctx.moveTo(projected.x, projected.y);
   else ctx.lineTo(projected.x, projected.y);
  });
  ctx.stroke();
  ctx.setLineDash([]);
 }
 if (options.mode === 'director') for (const item of visibleActors(stage).filter(entry => entry.kind === 'camera')) {
  const forward = normalize(sub(item.aim, item.position));
  const worldUp = Math.abs(forward.y) > 0.96 ? { x: 0, y: 0, z: 1 } : { x: 0, y: 1, z: 0 };
  const right = normalize(cross(forward, worldUp));
  const up = normalize(cross(right, forward));
  const dist = 0.95;
  const halfH = Math.tan((item.fov * Math.PI / 180) / 2) * dist;
  const halfW = halfH * camera.aspect;
  const center = add(item.position, scale(forward, dist));
  const corners = [
   add(center, add(scale(right, -halfW), scale(up, -halfH))),
   add(center, add(scale(right, halfW), scale(up, -halfH))),
   add(center, add(scale(right, halfW), scale(up, halfH))),
   add(center, add(scale(right, -halfW), scale(up, halfH))),
  ].map(point => projectPoint(point, camera, frame));
  const eye = projectPoint(item.position, camera, frame);
  const rig = item.id === stage.activeCameraId ? '#a9f3d5' : 'rgba(169,243,213,.45)';
  ctx.strokeStyle = rig;
  ctx.lineWidth = item.id === stage.activeCameraId ? 1.6 : 1;
  corners.forEach(corner => strokeLine(ctx, eye, corner, rig, item.id === stage.activeCameraId ? 1.6 : 1));
  ctx.beginPath();
  corners.forEach((corner, index) => index === 0 ? ctx.moveTo(corner.x, corner.y) : ctx.lineTo(corner.x, corner.y));
  ctx.closePath();
  ctx.stroke();
 }
 const selected = visibleActors(stage).filter(item => options.selectedIds.includes(item.id));
 if (selected.length && options.mode === 'director' && options.tool !== 'path') {
  const pivot = selected.length === 1 ? selected[0].position : {
   x: selected.reduce((sum, item) => sum + item.position.x, 0) / selected.length,
   y: selected.reduce((sum, item) => sum + item.position.y, 0) / selected.length + 0.2,
   z: selected.reduce((sum, item) => sum + item.position.z, 0) / selected.length,
  };
  const origin = projectPoint(pivot, camera, frame);
  const axes = [
   { tip: { x: pivot.x + 0.9, y: pivot.y, z: pivot.z }, color: '#e07a68' },
   { tip: { x: pivot.x, y: pivot.y + 0.9, z: pivot.z }, color: '#8ee0b0' },
   { tip: { x: pivot.x, y: pivot.y, z: pivot.z + 0.9 }, color: '#79b7f0' },
  ];
  for (const axis of axes) strokeLine(ctx, origin, projectPoint(axis.tip, camera, frame), axis.color, 3);
 }
 ctx.restore();
 if (options.mode === 'camera') {
  const inset = Math.min(frame.width, frame.height) * 0.06;
  ctx.strokeStyle = 'rgba(169,243,213,.9)';
  ctx.lineWidth = 1;
  ctx.strokeRect(frame.x + inset, frame.y + inset, frame.width - inset * 2, frame.height - inset * 2);
  ctx.fillStyle = 'rgba(241,244,243,.82)';
  ctx.font = '12px sans-serif';
  ctx.fillText('安全框', frame.x + inset + 8, frame.y + inset + 16);
 }
 ctx.fillStyle = 'rgba(241,244,243,.72)';
 ctx.font = '12px sans-serif';
 const hint = options.mode === 'camera'
  ? '机位视角只看构图。要挪人和机位，回到导演视角。'
  : options.tool === 'path' ? '点地面增加轨迹点。轨迹只移动预览机位。' : 'V 移动   R 旋转   S 缩放   滚轮推拉';
 ctx.fillText(hint, 16, height - 16);
}
