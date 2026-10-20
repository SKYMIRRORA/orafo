import type { CapacityUsage } from './billing';

export type FilmCapacityRun = { id: string; state: string; reason?: string };
export type FilmCapacity = Pick<CapacityUsage, 'generationConcurrent' | 'generationPer10Min' | 'generationInFlight' | 'generationInFlightSlots'>;
export type FilmCapacityStatus = {
  known: boolean; available: number; concurrent: number; per10Min: number;
  workspaceInFlight: number; unaccountedProjectRuns: number; projectHeld: number; message: string;
};
const holding = new Set(['queued', 'running', 'pausing', 'waiting_external', 'waiting_input', 'waiting_approval', 'paused', 'cancel_requested', 'interrupted', 'submitting', 'unknown']);
const UUID = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
const operation = /^([a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12})-step-[0-9]{4,}$/i;
export const holdsFilmCapacity = (run: FilmCapacityRun) => holding.has(run.state);
export function unknownFilmCapacity(): FilmCapacityStatus {
  return { known: false, available: 0, concurrent: 0, per10Min: 0, workspaceInFlight: 0, unaccountedProjectRuns: 0, projectHeld: 0, message: '制作容量暂时无法核实，已停止新制作；仍可读取原运行、审阅和采用。' };
}

// Union actual workspace operation identities with project Runs that have not
// entered that set. max(counts) loses other projects; adding all Runs double
// counts admitted operations. Unknown original outcomes keep their own slot.
export function filmCapacityStatus(value: unknown, runs: readonly FilmCapacityRun[]): FilmCapacityStatus {
  if (!value || typeof value !== 'object') return unknownFilmCapacity();
  const cap = value as FilmCapacity;
  if (![cap.generationConcurrent, cap.generationPer10Min, cap.generationInFlight].every(Number.isSafeInteger) || cap.generationConcurrent < 1 || cap.generationPer10Min < 1 || cap.generationInFlight < 0 || !Array.isArray(cap.generationInFlightSlots) || cap.generationInFlightSlots.some(slot => typeof slot !== 'string' || !slot || slot.length > 500) || new Set(cap.generationInFlightSlots).size !== cap.generationInFlightSlots.length || cap.generationInFlightSlots.length !== cap.generationInFlight) return unknownFilmCapacity();
  const held = new Set(runs.filter(holdsFilmCapacity).map(run => run.id));
  if ([...held].some(id => !UUID.test(id))) return unknownFilmCapacity();
  const admittedRuns = new Set(cap.generationInFlightSlots.map(slot => operation.exec(slot)?.[1].toLowerCase()).filter((id): id is string => !!id));
  const unaccounted = [...held].filter(id => !admittedRuns.has(id.toLowerCase())).length;
  const available = Math.max(0, Math.min(4 - held.size, cap.generationConcurrent - cap.generationInFlight - unaccounted));
  return { known: true, available, concurrent: cap.generationConcurrent, per10Min: cap.generationPer10Min, workspaceInFlight: cap.generationInFlight, unaccountedProjectRuns: unaccounted, projectHeld: held.size,
    message: `工作室可同时制作${cap.generationConcurrent}项，当前占用${cap.generationInFlight}项，本项目另有${unaccounted}项排队或待核对；本批最多${available}项。每10分钟最多新受理${cap.generationPer10Min}次。` };
}
export function requireFilmCapacity(status: FilmCapacityStatus, count: number): void {
  if (!status.known || !Number.isSafeInteger(count) || count < 1 || count > status.available) throw new Error(status.known ? `制作容量已变化，当前最多还能提交${status.available}项；本批未继续，请重新核对。` : status.message);
}

// Newly accepted original IDs remain reserved locally until the original GET
// actually reports a terminal state. A lagging list cannot erase that receipt.
export function withFilmCapacityReservations(runs: readonly FilmCapacityRun[], reserved: readonly FilmCapacityRun[]): FilmCapacityRun[] {
  const current = new Map(runs.map(run => [run.id, run]));
  for (const run of reserved) if (!current.has(run.id)) current.set(run.id, run);
  return [...current.values()];
}
export function requireFilmBatchStillAccepted(runs: readonly FilmCapacityRun[], submittedIds: readonly string[]): void {
  for (const id of submittedIds) {
    const run = runs.find(run => run.id === id);
    if (run && (['failed', 'cancelled'].includes(run.state) || /(?:rate_limited|not_dispatched)/i.test(run.reason ?? ''))) throw new Error('本批原任务已失败或未派发，已停止后续制作；请先核对原记录，没有自动重试。');
  }
}

export async function readFilmCapacity(input: { loadCapacity: () => Promise<unknown>; loadRuns: () => Promise<readonly FilmCapacityRun[]>; reservations?: () => readonly FilmCapacityRun[] }): Promise<{ runs: FilmCapacityRun[]; status: FilmCapacityStatus }> {
  try {
    const [capacity, observed] = await Promise.all([input.loadCapacity(), input.loadRuns()]);
    const runs = withFilmCapacityReservations(observed, input.reservations?.() ?? []);
    return { runs, status: filmCapacityStatus(capacity, runs) };
  } catch {
    return { runs: [], status: unknownFilmCapacity() };
  }
}
