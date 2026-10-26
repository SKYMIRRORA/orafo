import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TimelineEditTools } from '@/components/timeline/timeline-edit-tools';
import { LocalEditorDraftStore } from './editor-draft';
import { parseTimelineToolsDraft, type TimelineToolsDraft } from './timeline-editor-draft';
import { planClipEdit, timelineEditBasis, type TimelineEditPreview } from './timeline-edit-plan';
import type { FilmTimelineView, TimelineClip } from './timeline';

type Host = { type: unknown; props: Record<string, unknown> };
const fixture = vi.hoisted(() => ({ client: null as LocalEditorDraftStore<TimelineToolsDraft> | null, proposal: null as TimelineEditPreview | null, hosts: [] as Host[], updates: [] as unknown[] }));
vi.mock('./use-editor-draft', () => ({ useEditorDraft: () => ({ client: fixture.client!, snapshot: fixture.client!.getSnapshot() }) }));
vi.mock('react', async importOriginal => {
  const react = await importOriginal<typeof import('react')>();
  return { ...react, useState: ((initial: unknown) => {
    const [value, setValue] = react.useState(initial === null && fixture.proposal ? fixture.proposal : initial);
    return [value, (next: unknown) => { fixture.updates.push(next); setValue(next); }];
  }) as typeof react.useState };
});
// Capture the real SSR event closures; invoking them bypasses disabled controls.
// Native React state dispatch is inert after SSR, so updates are also observed.
vi.mock('react/jsx-runtime', async importOriginal => {
  const runtime = await importOriginal<typeof import('react/jsx-runtime')>();
  const capture = (type: unknown, props: unknown) => { if (typeof type === 'string' && props && typeof props === 'object') fixture.hosts.push({ type, props: props as Record<string, unknown> }); };
  return { ...runtime, jsx: (...args: Parameters<typeof runtime.jsx>) => { capture(args[0], args[1]); return runtime.jsx(...args); }, jsxs: (...args: Parameters<typeof runtime.jsxs>) => { capture(args[0], args[1]); return runtime.jsxs(...args); } };
});
vi.mock('react/jsx-dev-runtime', async importOriginal => {
  const runtime = await importOriginal<typeof import('react/jsx-dev-runtime')>();
  return { ...runtime, jsxDEV: (...args: Parameters<typeof runtime.jsxDEV>) => { const [type, props] = args; if (typeof type === 'string' && props && typeof props === 'object') fixture.hosts.push({ type, props: props as Record<string, unknown> }); return runtime.jsxDEV(...args); } };
});

const scope = ['w', 'u', 'p', 'b', 'timeline'];
function view(): FilmTimelineView {
  const clip = (id: string, startTick: number): TimelineClip => ({ id, entityId: 'same-node', takeId: 'same-take', kind: 'media', trackId: 'track', revision: 3, trackRevision: 2, startTick, durationTick: 1000, sourceInTick: 0, volume: 1, timebase: 1000, sourceTimebase: 1000, playbackRate: { numerator: 1, denominator: 1 } });
  return { picture: [clip('A', 0), clip('B', 5000)], narration: [], captions: [], tracks: [{ id: 'track', kind: 'video', revision: 2 }], durationTick: 6000, shots: [], media: [], materials: [], titles: {}, sources: { 'same-take': { url: '/actual.mp4', mimeType: 'video/mp4', durationMs: 10000 } } };
}
function setup() {
  const current = view(), rows = new Map<string, string>(); let blocked = false;
  const storage = { get length() { return rows.size; }, key: (i: number) => [...rows.keys()][i] ?? null, getItem: (key: string) => rows.get(key) ?? null, setItem: (key: string, value: string) => { if (blocked) throw new Error('quota'); rows.set(key, value); } };
  const client = new LocalEditorDraftStore([...scope, 'timeline-tools'], parseTimelineToolsDraft, storage, 'writer');
  const form: TimelineToolsDraft = { selectedTake: '', trackId: 'track', sourceIn: 0, sourceOut: 2, start: 0, clipId: 'A', moveTo: 2, slipTo: 1.5, basis: timelineEditBasis(current), materialOpen: false };
  client.setValue(form); fixture.client = client;
  return { current, client, form, block: () => { blocked = true; }, unblock: () => { blocked = false; } };
}
function render(current: FilmTimelineView, clip: TimelineClip, onEdit = vi.fn().mockResolvedValue(undefined)) {
  fixture.hosts = []; fixture.updates = [];
  const html = renderToStaticMarkup(createElement(TimelineEditTools, { view: current, clip, busy: false, playheadTick: 0, draftScope: scope, onEdit }));
  return { html, onEdit };
}
function button(name: string) { const host = fixture.hosts.find(item => item.type === 'button' && item.props.children === name); if (!host) throw new Error(`Missing button: ${name}`); return host.props; }
const invoke = (name: string) => (button(name).onClick as () => unknown)();

describe('precision input belongs to its original usage', () => {
  beforeEach(() => { fixture.proposal = null; fixture.hosts = []; fixture.updates = []; });
  it('retains A after a real quota failure and blocks B previews even when handlers are called directly', () => {
    const { current, client, form, block } = setup(); block(); expect(client.checkpoint()).toBe(false);
    render(current, current.picture[1]);
    invoke('预览精确移动'); invoke('预览滑移'); invoke('波纹删除本轨');
    expect(fixture.updates.filter(value => value && typeof value === 'object' && 'command' in value)).toEqual([]);
    expect(client.getSnapshot().value).toEqual(form); expect(client.getSnapshot().saved).toBe(false);
    expect(button('预览精确移动').disabled).toBe(true);
  });
  it('does not send a current-basis B preview using A fields when confirm is invoked despite its disabled state', async () => {
    const { current, client, form, block } = setup(); block(); expect(client.checkpoint()).toBe(false);
    // Before the fix, the real preview planner accepts these A values for B:
    // its timeline CAS is valid, but CAS does not bind the input to a usage.
    fixture.proposal = planClipEdit(current, 'B', { operation: 'move', startTick: form.moveTo * 1000 }).preview!;
    expect(fixture.proposal.command.usageIds).toContain('B');
    const { onEdit } = render(current, current.picture[1]);
    await invoke('确认修改'); await Promise.resolve();
    expect(onEdit).not.toHaveBeenCalled(); expect(client.getSnapshot().value).toEqual(form);
  });
  it('still sends an explicit, current-basis preview for the matching A input', async () => {
    const { current } = setup(); fixture.proposal = planClipEdit(current, 'A', { operation: 'move', startTick: 2000 }).preview!;
    const { onEdit } = render(current, current.picture[0]); await invoke('确认修改'); await Promise.resolve();
    expect(onEdit).toHaveBeenCalledTimes(1); expect(onEdit.mock.calls[0][0][0].usageIds).toContain('A');
  });
  it('keeps A on a failed explicit reread, then checkpoints A before accepting fresh B fields', () => {
    const { current, client, form, block, unblock } = setup(); block(); expect(client.checkpoint()).toBe(false);
    render(current, current.picture[1]); invoke('保留副本并读取当前片段');
    expect(client.getSnapshot().value).toEqual(form); expect(fixture.updates.some(value => typeof value === 'function')).toBe(false);
    unblock(); fixture.updates = []; invoke('保留副本并读取当前片段');
    const update = fixture.updates.find(value => typeof value === 'function') as (old: TimelineToolsDraft) => TimelineToolsDraft;
    expect(update).toBeTypeOf('function');
    const fresh = update(form); expect(fresh).toMatchObject({ clipId: 'B', moveTo: 5, slipTo: 0 });
    client.setValue(fresh);
    expect(client.getSnapshot().alternatives.map(row => row.value)).toContainEqual(form);
    fixture.proposal = planClipEdit(current, 'B', { operation: 'move', startTick: 2000 }).preview!;
    const { html } = render(current, current.picture[1]); expect(html).not.toContain('选段输入仍属于先前片段'); expect(button('确认修改').disabled).toBe(false);
  });
});
