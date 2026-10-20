import { describe, expect, it } from 'vitest';
import { filmCapacityStatus, readFilmCapacity, requireFilmBatchStillAccepted, requireFilmCapacity, withFilmCapacityReservations } from './film-capacity';

const id = (n: number) => `d0000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const run = (n: number, state = 'queued') => ({ id: id(n), state });
const slot = (n: number, step = 1) => `${id(n)}-step-${String(step).padStart(4, '0')}`;
const capacity = (concurrent = 1, slots: string[] = []) => ({ generationConcurrent: concurrent, generationPer10Min: 10, generationInFlight: slots.length, generationInFlightSlots: slots });

describe('film workspace capacity', () => {
  it('limits an unsubscribed workspace to one and caps larger tiers at four', () => {
    expect(filmCapacityStatus(capacity(), []).available).toBe(1);
    expect(filmCapacityStatus(capacity(6), []).available).toBe(4);
    expect(() => requireFilmCapacity(filmCapacityStatus(capacity(), []), 4)).toThrow('最多还能提交1项');
  });
  it('counts another project and unadmitted queued/unknown originals separately', () => {
    const state = filmCapacityStatus(capacity(4, [slot(99)]), [run(1), run(2, 'waiting_external')]);
    expect(state).toMatchObject({ workspaceInFlight: 1, unaccountedProjectRuns: 2, available: 1 });
  });
  it('deduplicates by actual operation identity rather than max or sum of counts', () => {
    const state = filmCapacityStatus(capacity(4, [slot(1), slot(99)]), [run(1, 'running'), run(2)]);
    expect(state).toMatchObject({ workspaceInFlight: 2, unaccountedProjectRuns: 1, available: 1 });
    expect(filmCapacityStatus(capacity(2, [slot(1)]), [run(1, 'waiting_external')]).unaccountedProjectRuns).toBe(0);
    expect(filmCapacityStatus(capacity(4, [slot(1), slot(1, 2)]), [run(1, 'running')]).available).toBe(2);
  });
  it('retains an accepted original when a lagging list omits it; releases only on terminal observation', () => {
    const original = run(1);
    expect(filmCapacityStatus(capacity(), withFilmCapacityReservations([], [original])).available).toBe(0);
    expect(filmCapacityStatus(capacity(), withFilmCapacityReservations([run(1, 'succeeded')], [original])).available).toBe(1);
  });
  it('rechecks after confirmation or each dispatch instead of treating capacity as a reservation', () => {
    const proposed = filmCapacityStatus(capacity(2), []); requireFilmCapacity(proposed, 2);
    expect(() => requireFilmCapacity(filmCapacityStatus(capacity(2, [slot(99)]), []), 2)).toThrow('已变化');
    const first = run(1), updated = filmCapacityStatus(capacity(2, [slot(99)]), withFilmCapacityReservations([], [first]));
    expect(() => requireFilmCapacity(updated, 1)).toThrow('已变化');
  });
  it.each([undefined, {}, capacity(0), { ...capacity(), generationInFlight: 1 }, capacity(2, [slot(1), slot(1)])])('fails closed for unavailable or inconsistent capacity %j', value => {
    const state = filmCapacityStatus(value, []); expect(state.known).toBe(false); expect(state.available).toBe(0);
    expect(() => requireFilmCapacity(state, 1)).toThrow('无法核实');
  });
  it('stops the rest of a batch after a known refused original without making any replacement identity', () => {
    expect(() => requireFilmBatchStillAccepted([{ ...run(1, 'failed'), reason: 'rate_limited / not_dispatched' }], [id(1)])).toThrow('没有自动重试');
    expect(() => requireFilmBatchStillAccepted([run(1, 'queued')], [id(1)])).not.toThrow();
    expect(filmCapacityStatus(capacity(), [run(1, 'unknown'), run(1, 'unknown')]).projectHeld).toBe(1);
  });
  it('reads fresh occupancy for each checkpoint and closes dispatch when either GET fails', async () => {
    let slots: string[] = [];
    const load = () => readFilmCapacity({ loadCapacity: async () => capacity(1, slots), loadRuns: async () => [] });
    expect((await load()).status.available).toBe(1);
    slots = [slot(99)]; expect((await load()).status.available).toBe(0);
    for (const failed of ['capacity', 'runs']) {
      const observed = await readFilmCapacity({ loadCapacity: async () => { if (failed === 'capacity') throw new Error('offline'); return capacity(); }, loadRuns: async () => { if (failed === 'runs') throw new Error('offline'); return [run(1, 'waiting_external')]; } });
      expect(observed.status.known).toBe(false); expect(() => requireFilmCapacity(observed.status, 1)).toThrow('无法核实');
    }
  });
});
