import type { Rational } from '../../editor-core/src/domain.ts';
export type { Rational } from '../../editor-core/src/domain.ts';
export type Rounding = 'nearest' | 'floor' | 'ceil';
export function integer(value: number, label = 'tick'): number { if (!Number.isSafeInteger(value)) throw new Error(`${label} must be a safe integer`); return value; }
const gcd = (a: bigint, b: bigint): bigint => { a = a < 0n ? -a : a; while (b !== 0n) { const next = a % b; a = b; b = next; } return a; };
export function rational(numerator: number, denominator: number): Rational {
  integer(numerator, 'numerator'); integer(denominator, 'denominator'); if (denominator <= 0) throw new Error('Denominator must be positive');
  const divisor = Number(gcd(BigInt(numerator), BigInt(denominator)));
  return { numerator: numerator / divisor, denominator: denominator / divisor };
}
export function mulDiv(value: number, numerator: number, denominator: number, rounding: Rounding = 'nearest'): number {
  integer(value); integer(numerator, 'numerator'); integer(denominator, 'denominator'); if (denominator <= 0) throw new Error('Denominator must be positive');
  const n = BigInt(value) * BigInt(numerator); const d = BigInt(denominator); const q = n / d; const r = n % d;
  const floor = r < 0n ? q - 1n : q;
  const rounded = rounding === 'floor' ? floor : rounding === 'ceil' ? (r > 0n ? q + 1n : q) : ((r < 0n ? -r : r) * 2n >= d ? q + (n < 0n ? -1n : 1n) : q);
  return integer(Number(rounded), 'converted tick');
}
export function ticksToSeconds(tick: number, timebase: number): number { integer(tick); integer(timebase, 'timebase'); if (timebase <= 0) throw new Error('Timebase must be positive'); return tick / timebase; }
export function convertTicks(tick: number, from: number, to: number, rounding: Rounding = 'nearest'): number {
  if (from <= 0 || to <= 0) throw new Error('Timebases must be positive'); return mulDiv(tick, to, from, rounding);
}
export function frameToTick(frame: number, frameRate: Rational, timebase: number): number {
  if (frameRate.numerator <= 0) throw new Error('Frame rate must be positive');
  return mulDiv(frame, integer(timebase * frameRate.denominator), frameRate.numerator);
}
export function tickToFrame(tick: number, frameRate: Rational, timebase: number, rounding: Rounding = 'nearest'): number {
  return mulDiv(tick, frameRate.numerator, integer(timebase * frameRate.denominator), rounding);
}
export function formatTimecode(tick: number, timebase: number, frameRate: Rational): string {
  const frame = Math.max(0, tickToFrame(tick, frameRate, timebase)); const fps = Math.round(frameRate.numerator / frameRate.denominator);
  const seconds = Math.floor(frame / fps); const frames = frame % fps;
  return [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60, frames].map(value => String(value).padStart(2, '0')).join(':');
}
