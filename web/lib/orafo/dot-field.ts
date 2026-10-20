export const DOT_SPACING = 20;
export const IMPACT_RADIUS = 148;
export const IMPACT_LIMIT = 34;

const IMPACT_MIN_SPEED = 90;
const FRAME = 1 / 60;
const NO_KICK = { x: 0, y: 0 };

export type DotFieldPoint = { x: number; y: number };

export type ImpactParticle = {
  x: number;
  y: number;
  vx: number;
  vy: number;
  cool: number;
};

export type ImpactPointer = {
  x: number;
  y: number;
  vx: number;
  vy: number;
  inside: boolean;
};

export function impactKey(column: number, row: number) {
  return `${column}:${row}`;
}

export function createImpactParticle(): ImpactParticle {
  return { x: 0, y: 0, vx: 0, vy: 0, cool: 0 };
}

export function cellSeed(column: number, row: number) {
  let n = Math.imul(column | 0, 0x45d9f3b) ^ Math.imul(row | 0, 0x119de1f3);
  n = Math.imul(n ^ (n >>> 16), 0x7feb352d);
  n = Math.imul(n ^ (n >>> 15), 0x846ca68b);
  return (n ^ (n >>> 16)) >>> 0;
}

function limitOffset(x: number, y: number, max: number): DotFieldPoint {
  const length = Math.hypot(x, y);
  if (length <= max || length === 0) return { x, y };
  const scale = max / length;
  return { x: x * scale, y: y * scale };
}

export function dotIndexRange(pan: number, size: number, spacing: number) {
  if (!(spacing > 0) || !(size >= 0)) return { start: 0, end: -1 };
  const start = Math.floor((-spacing - pan) / spacing - 0.5) - 1;
  const end = Math.ceil((size + spacing - pan) / spacing - 0.5) + 1;
  return { start, end };
}

function cellRest(column: number, row: number, pan: DotFieldPoint, spacing: number): DotFieldPoint {
  return { x: pan.x + (column + 0.5) * spacing, y: pan.y + (row + 0.5) * spacing };
}

export function impactKick(restX: number, restY: number, column: number, row: number, pointer: ImpactPointer): DotFieldPoint {
  if (!pointer.inside) return NO_KICK;
  const speed = Math.hypot(pointer.vx, pointer.vy);
  if (speed < IMPACT_MIN_SPEED) return NO_KICK;
  const dx = restX - pointer.x;
  const dy = restY - pointer.y;
  const dist = Math.hypot(dx, dy);
  const seed = cellSeed(column, row);
  if (seed % 5 < 2) return NO_KICK;
  const reach = IMPACT_RADIUS * (0.74 + (seed % 260) / 1000);
  if (dist >= reach) return NO_KICK;
  const falloff = (1 - dist / reach) ** 1.65;
  const gain = 0.4 + (seed % 700) / 1000;
  const power = Math.min(speed / 900, 1.65);
  const impulse = 640 * gain * falloff * power;
  if (impulse < 110) return NO_KICK;
  const motionX = pointer.vx / speed;
  const motionY = pointer.vy / speed;
  const outwardX = dist > 0.001 ? dx / dist : 0;
  const outwardY = dist > 0.001 ? dy / dist : 0;
  const base = Math.atan2(motionY * 0.8 + outwardY * 0.7, motionX * 0.8 + outwardX * 0.7);
  const jitter = ((seed % 2000) / 999 - 1) * 2.15;
  const angle = base + jitter;
  return { x: Math.cos(angle) * impulse, y: Math.sin(angle) * impulse };
}

function integrateParticle(particle: ImpactParticle, kick: DotFieldPoint, column: number, row: number, step: number): ImpactParticle {
  const seed = cellSeed(column, row);
  const freq = 5 + (seed % 240) / 100;
  const zeta = 0.46 + ((seed >>> 9) % 240) / 1000;
  const damp = 2 * zeta * freq;
  let cool = particle.cool - step;
  let vx = particle.vx;
  let vy = particle.vy;
  if (cool <= 0 && (kick.x !== 0 || kick.y !== 0)) {
    vx += kick.x;
    vy += kick.y;
    cool = 0.13 + (seed % 150) / 1000;
  } else if (cool < 0) cool = 0;
  const ax = -freq * freq * particle.x - damp * vx;
  const ay = -freq * freq * particle.y - damp * vy;
  vx += ax * step;
  vy += ay * step;
  let x = particle.x + vx * step;
  let y = particle.y + vy * step;
  const limited = limitOffset(x, y, IMPACT_LIMIT);
  if (limited.x !== x || limited.y !== y) {
    const length = Math.hypot(limited.x, limited.y) || 1;
    const radial = (vx * limited.x + vy * limited.y) / length;
    if (radial > 0) {
      vx -= (limited.x / length) * radial;
      vy -= (limited.y / length) * radial;
    }
    x = limited.x;
    y = limited.y;
  }
  if (!Number.isFinite(x) || !Number.isFinite(y) || !Number.isFinite(vx) || !Number.isFinite(vy)) return createImpactParticle();
  return { x, y, vx, vy, cool };
}

export function stepImpactParticle(particle: ImpactParticle, kick: DotFieldPoint, column: number, row: number, dt = FRAME): ImpactParticle {
  const total = Math.min(Math.max(dt, 0), 0.05);
  const parts = Math.max(1, Math.min(3, Math.ceil(total / FRAME)));
  const step = total / parts;
  let next = particle;
  for (let index = 0; index < parts; index += 1) next = integrateParticle(next, index === 0 ? kick : NO_KICK, column, row, step);
  return next;
}

export function particleSettled(particle: ImpactParticle) {
  return Math.hypot(particle.x, particle.y) < 0.45 && Math.hypot(particle.vx, particle.vy) < 8;
}

function parseImpactKey(key: string) {
  const split = key.indexOf(':');
  if (split <= 0) return null;
  const column = Number(key.slice(0, split));
  const row = Number(key.slice(split + 1));
  if (!Number.isInteger(column) || !Number.isInteger(row)) return null;
  return { column, row };
}

export function stepImpactField(particles: Map<string, ImpactParticle>, pointer: ImpactPointer, pan: DotFieldPoint, spacing: number, dt = FRAME) {
  if (!(spacing > 1)) return;
  const keys = [...particles.keys()];
  for (const key of keys) {
    const particle = particles.get(key);
    const cell = parseImpactKey(key);
    if (!particle || !cell) {
      particles.delete(key);
      continue;
    }
    const rest = cellRest(cell.column, cell.row, pan, spacing);
    const kick = impactKick(rest.x, rest.y, cell.column, cell.row, pointer);
    const next = stepImpactParticle(particle, kick, cell.column, cell.row, dt);
    if (particleSettled(next)) particles.delete(key);
    else particles.set(key, next);
  }
  if (!pointer.inside || Math.hypot(pointer.vx, pointer.vy) < IMPACT_MIN_SPEED) return;
  const col0 = Math.floor((pointer.x - IMPACT_RADIUS - pan.x) / spacing - 0.5);
  const col1 = Math.ceil((pointer.x + IMPACT_RADIUS - pan.x) / spacing - 0.5);
  const row0 = Math.floor((pointer.y - IMPACT_RADIUS - pan.y) / spacing - 0.5);
  const row1 = Math.ceil((pointer.y + IMPACT_RADIUS - pan.y) / spacing - 0.5);
  const span = Math.max(col1 - col0, row1 - row0);
  if (span < 0 || span > 90) return;
  for (let column = col0; column <= col1; column += 1) {
    for (let row = row0; row <= row1; row += 1) {
      const key = impactKey(column, row);
      if (particles.has(key)) continue;
      const rest = cellRest(column, row, pan, spacing);
      const kick = impactKick(rest.x, rest.y, column, row, pointer);
      if (kick.x === 0 && kick.y === 0) continue;
      const next = stepImpactParticle(createImpactParticle(), kick, column, row, dt);
      if (!particleSettled(next)) particles.set(key, next);
    }
  }
}
