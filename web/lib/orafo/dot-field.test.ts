import { describe, expect, it } from "vitest";
import { IMPACT_LIMIT, IMPACT_RADIUS, createImpactParticle, dotIndexRange, impactKey, impactKick, stepImpactField, stepImpactParticle, type ImpactParticle } from "./dot-field";

function angleDelta(a: number, b: number) {
  const turn = Math.abs(a - b) % (Math.PI * 2);
  return Math.min(turn, Math.PI * 2 - turn);
}

function peakSpeed(particles: Map<string, ImpactParticle>) {
  let max = 0;
  for (const particle of particles.values()) max = Math.max(max, Math.hypot(particle.vx, particle.vy));
  return max;
}

describe("dot field impact", () => {
  it("covers the visible cells, including dots just outside the viewport", () => {
    const range = dotIndexRange(80, 200, 20);
    const centers = [];
    for (let index = range.start; index <= range.end; index += 1) centers.push(80 + (index + 0.5) * 20);
    expect(centers.some(center => center < 0)).toBe(true);
    expect(centers.some(center => center > 200)).toBe(true);
    expect(dotIndexRange(0, 100, 0)).toEqual({ start: 0, end: -1 });
  });

  it("strikes nearby cells in different directions and leaves the slow or distant pointer alone", () => {
    const pointer = { x: 200, y: 200, vx: 1400, vy: 180, inside: true };
    expect(impactKick(10, 10, 0, 0, pointer)).toEqual({ x: 0, y: 0 });
    expect(impactKick(200, 200, 10, 10, { ...pointer, vx: 0, vy: 12 })).toEqual({ x: 0, y: 0 });
    expect(impactKick(200, 200, 10, 10, { ...pointer, inside: false })).toEqual({ x: 0, y: 0 });

    const particles = new Map<string, ImpactParticle>();
    stepImpactField(particles, pointer, { x: 0, y: 0 }, 20, 1 / 60);
    expect(particles.has(impactKey(0, 0))).toBe(false);
    expect(particles.size).toBeGreaterThan(20);

    let near = 0;
    let hit = 0;
    for (let column = 6; column <= 14; column += 1) {
      for (let row = 6; row <= 14; row += 1) {
        const x = (column + 0.5) * 20;
        const y = (row + 0.5) * 20;
        if (Math.hypot(x - 200, y - 200) > 70) continue;
        near += 1;
        if (particles.has(impactKey(column, row))) hit += 1;
      }
    }
    expect(near).toBeGreaterThan(20);
    expect(hit).toBeGreaterThan(10);
    expect(near - hit).toBeGreaterThan(3);

    const motion = Math.atan2(pointer.vy, pointer.vx);
    let counted = 0;
    let offAxis = 0;
    let aligned = 0;
    for (const particle of particles.values()) {
      const speed = Math.hypot(particle.vx, particle.vy);
      if (speed < 40) continue;
      counted += 1;
      const delta = angleDelta(Math.atan2(particle.vy, particle.vx), motion);
      if (delta > 0.6) offAxis += 1;
      if (delta < 0.9) aligned += 1;
    }
    expect(counted).toBeGreaterThan(12);
    expect(offAxis / counted).toBeGreaterThan(0.45);
    expect(aligned).toBeGreaterThan(3);
    expect([...particles.values()].every(particle => particle.cool > 0)).toBe(true);
  });

  it("hits each cell once per pass, then lets every particle fall back onto its cell", () => {
    const pointer = { x: 200, y: 200, vx: 1500, vy: -240, inside: true };
    const particles = new Map<string, ImpactParticle>();
    stepImpactField(particles, pointer, { x: 0, y: 0 }, 20, 1 / 60);
    const first = peakSpeed(particles);
    expect(first).toBeGreaterThan(80);
    stepImpactField(particles, pointer, { x: 0, y: 0 }, 20, 1 / 60);
    expect(peakSpeed(particles)).toBeLessThan(first * 0.92);

    const idle = { x: 200, y: 200, vx: 0, vy: 0, inside: false };
    let peak = 0;
    let capped = 0;
    let tracked = 0;
    const seen = new Map<string, number>();
    for (let frame = 0; frame < 50; frame += 1) {
      stepImpactField(particles, idle, { x: 0, y: 0 }, 20, 1 / 60);
      for (const [key, particle] of particles) {
        const shift = Math.hypot(particle.x, particle.y);
        peak = Math.max(peak, shift);
        seen.set(key, Math.max(seen.get(key) ?? 0, shift));
        expect(shift).toBeLessThanOrEqual(IMPACT_LIMIT + 0.001);
      }
    }
    for (const shift of seen.values()) {
      tracked += 1;
      if (shift >= IMPACT_LIMIT - 1) capped += 1;
    }
    expect(peak).toBeGreaterThan(14);
    expect(tracked).toBeGreaterThan(20);
    expect(capped / tracked).toBeLessThan(0.35);

    for (let frame = 0; frame < 240; frame += 1) stepImpactField(particles, idle, { x: 0, y: 0 }, 20, 1 / 60);
    expect(particles.size).toBe(0);
    expect(impactKick(0, 0, 3, 4, { x: IMPACT_RADIUS + 80, y: 0, vx: 1200, vy: 0, inside: true })).toEqual({ x: 0, y: 0 });
    const kicked = stepImpactParticle(createImpactParticle(), { x: 420, y: -180 }, 3, 4, 1 / 60);
    expect(Math.hypot(kicked.x, kicked.y)).toBeLessThanOrEqual(IMPACT_LIMIT + 0.001);
  });
});
