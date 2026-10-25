import { useLayoutEffect, useState, type RefObject } from 'react';
import { draftFingerprint, draftObject, LocalEditorDraftStore, type EditorDraftScope } from './editor-draft';

type FieldPosition = { key: string; fingerprint: string; start: number | null; end: number | null; direction: 'forward' | 'backward' | 'none' | null; top: number; left: number; focused: boolean };
type EditorPosition = { fields: FieldPosition[]; scroll: { key: string; top: number; left: number; basis?: string }[] };
function parsePosition(value: unknown): EditorPosition | null {
  if (!draftObject(value) || !Array.isArray(value.fields) || value.fields.length > 10_000 || !Array.isArray(value.scroll) || value.scroll.length > 10_000) return null;
  const finite = (n: unknown) => typeof n === 'number' && Number.isFinite(n) && n >= 0;
  if (!value.fields.every(row => draftObject(row) && typeof row.key === 'string' && typeof row.fingerprint === 'string' && (row.start === null || finite(row.start)) && (row.end === null || finite(row.end)) && [null, 'forward', 'backward', 'none'].includes(row.direction as string) && finite(row.top) && finite(row.left) && typeof row.focused === 'boolean')) return null;
  if (!value.scroll.every(row => draftObject(row) && typeof row.key === 'string' && finite(row.top) && finite(row.left) && (row.basis === undefined || typeof row.basis === 'string'))) return null;
  return value as unknown as EditorPosition;
}
/** Opt-in editor geometry only; never stores field values or dispatches input events. */
export function useDraftPosition(scope: EditorDraftScope, root: RefObject<HTMLElement | null>, enabled = true) {
  const key = JSON.stringify(scope);
  const [error, setError] = useState<string | null>(null);
  const [attachment, setAttachment] = useState<HTMLElement | null>(null);
  useLayoutEffect(() => {
    if (!enabled) { setAttachment(null); return; }
    const attach = () => { if (!root.current) return false; setAttachment(root.current); return true; };
    if (attach()) return;
    // Dialog portals can mount after the editor's first layout effect. Bind to
    // the real ref once it exists instead of consuming a null placeholder.
    const pending = new MutationObserver(() => { if (attach()) pending.disconnect(); });
    pending.observe(document.body, { childList: true, subtree: true });
    return () => pending.disconnect();
  }, [key, enabled, root]);
  useLayoutEffect(() => {
    const host = attachment; if (!enabled || !host || host !== root.current) { setError(null); return; }
    const client = new LocalEditorDraftStore(['position', ...scope], parsePosition);
    setError(client.getSnapshot().error);
    const unsubscribe = client.subscribe(() => setError(client.getSnapshot().error));
    const saved = client.getSnapshot().value;
    const interactionRoot = host.closest<HTMLElement>('[role="dialog"]') ?? host;
    let restoring = !!saved, stopped = false, frame = 0;
    const visible = () => host.isConnected && !host.closest('[inert], [hidden]') && (!!host.getClientRects().length || getComputedStyle(host).display === 'contents');
    const fields = () => [...host.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>('[data-draft-field]')].filter(node => !!node.getClientRects().length && (node instanceof HTMLTextAreaElement || node instanceof HTMLInputElement && !['password', 'file', 'hidden'].includes(node.type)));
    const scrollNodes = () => {
      const nodes = [...host.querySelectorAll<HTMLElement>('[data-draft-scroll]'), ...(host.dataset.draftScroll ? [host] : [])];
      for (let parent = host.parentElement; parent && !parent.hasAttribute('data-help-frame'); parent = parent.parentElement) if (parent.dataset.draftScroll) nodes.push(parent);
      return [...new Set(nodes)];
    };
    const capture = () => {
      if (restoring || !visible()) return;
      const previous = client.getSnapshot().value;
      const active = document.activeElement;
      const nextFields = fields().map(node => ({ key: node.dataset.draftField!, fingerprint: draftFingerprint(node.value), start: node.selectionStart, end: node.selectionEnd, direction: node.selectionDirection, top: node.scrollTop, left: node.scrollLeft, focused: active === node || !host.contains(active) && !!previous?.fields.find(row => row.key === node.dataset.draftField)?.focused }));
      if (!nextFields.length && previous?.fields.length) return;
      const scroll = scrollNodes().map(node => ({ key: node.dataset.draftScroll!, top: node.scrollTop, left: node.scrollLeft, ...(node.dataset.draftScrollBasis ? { basis: node.dataset.draftScrollBasis } : {}) }));
      if (nextFields.length || scroll.length) try { client.setValue({ fields: nextFields, scroll }); } catch { setError('编辑位置尚未保存到本机，请记下当前段落。'); }
    };
    const stopRestore = () => { stopped = true; restoring = false; observer.disconnect(); cancelAnimationFrame(frame); };
    const attempt = () => {
      if (stopped || !saved || !visible()) return;
      const nodes = fields();
      const matches = saved.fields.flatMap(row => { const node = nodes.find(node => node.dataset.draftField === row.key && draftFingerprint(node.value) === row.fingerprint); return node ? [{ row, node }] : []; });
      // Async editors opt in only after hydration. Wait for the relevant field,
      // then restore once; later renders/user edits never receive a stale caret.
      if (saved.fields.length && !matches.length) return;
      if (saved.fields.some(row => row.focused) && !matches.some(({ row }) => row.focused)) return;
      if (matches.some(({ row, node }) => row.focused && node.disabled)) return;
      const scrolling = scrollNodes();
      if (saved.scroll.some(row => (row.top > 0 || row.left > 0) && !scrolling.some(node => node.dataset.draftScroll === row.key && (row.basis === undefined || row.basis === node.dataset.draftScrollBasis)))) return;
      frame = requestAnimationFrame(() => {
        if (stopped || !visible()) return;
        const focus = matches.find(({ row }) => row.focused);
        if (focus?.node.disabled) return;
        if (focus && (!document.activeElement || document.activeElement === document.body || interactionRoot.contains(document.activeElement))) focus.node.focus({ preventScroll: true });
        for (const { row, node } of matches) { if (row.start !== null && row.end !== null) { try { node.setSelectionRange(Math.min(row.start, node.value.length), Math.min(row.end, node.value.length), row.direction ?? 'none'); } catch { /* Non-text inputs have no caret. */ } } node.scrollTop = row.top; node.scrollLeft = row.left; }
        for (const row of saved.scroll) { const node = scrollNodes().find(node => node.dataset.draftScroll === row.key); if (node && (row.basis === undefined || row.basis === node.dataset.draftScrollBasis)) { node.scrollTop = row.top; node.scrollLeft = row.left; } }
        stopRestore();
      });
    };
    const observer = new MutationObserver(() => { cancelAnimationFrame(frame); attempt(); });
    if (saved) { observer.observe(host, { childList: true, subtree: true, attributes: true, attributeFilter: ['data-draft-field', 'data-draft-scroll', 'data-draft-scroll-basis', 'disabled'] }); attempt(); }
    const interacting = () => { if (restoring) stopRestore(); };
    const selection = () => { if (host.contains(document.activeElement)) capture(); };
    interactionRoot.addEventListener('pointerdown', interacting, true); interactionRoot.addEventListener('keydown', interacting, true);
    host.addEventListener('input', capture, true); host.addEventListener('select', capture, true); host.addEventListener('focusout', capture, true); host.addEventListener('scroll', capture, true);
    document.addEventListener('selectionchange', selection); window.addEventListener('pagehide', capture);
    return () => { client.flush(); unsubscribe(); stopped = true; cancelAnimationFrame(frame); observer.disconnect(); interactionRoot.removeEventListener('pointerdown', interacting, true); interactionRoot.removeEventListener('keydown', interacting, true); host.removeEventListener('input', capture, true); host.removeEventListener('select', capture, true); host.removeEventListener('focusout', capture, true); host.removeEventListener('scroll', capture, true); document.removeEventListener('selectionchange', selection); window.removeEventListener('pagehide', capture); };
  }, [key, enabled, attachment]);
  return error;
}
