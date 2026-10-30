"use client";

import { useEffect, useRef, useState } from 'react';
import { getSnapshot } from '@/lib/orafo/projects';
import { shownError } from '@/lib/orafo/shown-error';
import { creativeAssetPreviewUrl, formatCreativeAssetFactStrip, formatCreativeAssetOptionLabel } from '@/lib/orafo/creative-source-ui';
import type { AssetRow, Snapshot } from '@/lib/orafo/types';
import type { Project } from '@/lib/studio';

export type CreativeMediaSource = { assetId: string; entityId: string; takeId: string };
export type CreativeMediaSelection = { projectId: string; branchId: string; sources: Record<string, CreativeMediaSource> };
type SourceField = { key: string; label: string; kind: 'image' | 'video' | 'audio'; acceptedMimes?: string[]; uniqueTake?: boolean };
const emptySource = (): CreativeMediaSource => ({ assetId: '', entityId: '', takeId: '' });

function matches(asset: AssetRow, kind: SourceField['kind'], acceptedMimes?: string[]) {
  if (acceptedMimes && !acceptedMimes.includes(asset.mimeType ?? '')) return false;
  if (kind === 'image') return ['image/png', 'image/jpeg'].includes(asset.mimeType ?? '') && (!(asset as AssetRow & { size?: number }).size || (asset as AssetRow & { size?: number }).size! <= 10_000_000);
  return asset.mimeType?.startsWith(`${kind}/`);
}

/** The visible choices come from the authorized project snapshot, with original Take identities. */
export function CreativeMediaSourcePicker({ projects, fields, value, disabled, onChange, onAssets }: {
  projects: Project[];
  fields: SourceField[];
  value: CreativeMediaSelection;
  disabled?: boolean;
  onChange: (value: CreativeMediaSelection) => void;
  onAssets: () => void;
}) {
  const [snapshot, setSnapshot] = useState<Snapshot>();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [revision, setRevision] = useState(0);
  const current = useRef({ fields, value, onChange });
  current.current = { fields, value, onChange };
  useEffect(() => {
    let live = true;
    setSnapshot(undefined); setError(''); setLoading(false);
    if (!value.projectId) return;
    setLoading(true);
    void getSnapshot(value.projectId).then(next => {
      if (!live) return;
      setSnapshot(next);
      const { fields: wanted, value: selected, onChange: change } = current.current;
      const sources = Object.fromEntries(wanted.map(field => {
        const source = selected.sources[field.key];
        const asset = next.assets.find(item => item.id === source?.assetId && matches(item, field.kind, field.acceptedMimes) && (!field.uniqueTake || next.takes.filter(take => take.assetId === item.id).length === 1));
        const take = asset && (next.takes.find(item => item.id === source?.takeId && item.assetId === asset.id) ?? next.takes.find(item => item.assetId === asset.id));
        return [field.key, take ? { assetId: take.assetId, takeId: take.id, entityId: take.entityId } : emptySource()];
      }));
      change({ projectId: next.project.id, branchId: next.project.branchId, sources });
    }).catch(cause => { if (live) setError(shownError(cause, '无法读取原工程素材，请重新读取。')); }).finally(() => { if (live) setLoading(false); });
    return () => { live = false; };
  }, [value.projectId, revision]);

  return <fieldset className="ct-source ct-media-source" disabled={disabled}>
    <label>素材所属工程<select required value={value.projectId} onChange={event => onChange({ projectId: event.target.value, branchId: '', sources: Object.fromEntries(fields.map(field => [field.key, emptySource()])) })}>
      <option value="">选择已有工程</option>{value.projectId && !projects.some(project => project.id === value.projectId) && <option value={value.projectId}>{snapshot?.project.name || '当前制作工程'}</option>}{projects.map(project => <option key={project.id} value={project.id}>{project.title}</option>)}
    </select></label>
    {fields.map(field => {
      const options = snapshot?.assets.filter(asset => matches(asset, field.kind, field.acceptedMimes) && (field.uniqueTake ? snapshot.takes.filter(take => take.assetId === asset.id).length === 1 : snapshot.takes.some(take => take.assetId === asset.id))) ?? [];
      const selected = options.find(asset => asset.id === (value.sources[field.key]?.assetId ?? ''));
      const facts = selected ? formatCreativeAssetFactStrip({ id: selected.id, name: selected.name, mimeType: selected.mimeType, durationMs: selected.durationMs, width: selected.width, height: selected.height, size: (selected as { size?: number }).size }) : null;
      return <div key={field.key} className="ct-media-field">
        <label>{field.label}<select required value={value.sources[field.key]?.assetId ?? ''} disabled={disabled || loading || !snapshot} onChange={event => {
          const assetId = event.target.value;
          const take = snapshot?.takes.find(item => item.assetId === assetId);
          onChange({ projectId: value.projectId, branchId: snapshot?.project.branchId ?? '', sources: { ...value.sources, [field.key]: take ? { assetId, entityId: take.entityId, takeId: take.id } : emptySource() } });
        }}><option value="">{loading ? '正在读取素材…' : `选择${field.label}`}</option>{options.map(asset => <option key={asset.id} value={asset.id}>{formatCreativeAssetOptionLabel({ id: asset.id, name: asset.name, mimeType: asset.mimeType, durationMs: asset.durationMs, width: asset.width, height: asset.height, size: (asset as { size?: number }).size })}</option>)}</select>
        {!loading && snapshot && options.length === 0 && <span className="ct-note">本工程还没有可用的{field.label}。</span>}</label>
        {selected && <div className="ct-source-preview"><p className="ct-source-facts">{facts}</p>{field.kind === 'image' ? <img src={creativeAssetPreviewUrl(selected.id)} alt={`已选${field.label}预览`} /> : field.kind === 'video' ? <video controls preload="metadata" src={creativeAssetPreviewUrl(selected.id)} aria-label={`已选${field.label}预览`} /> : <audio controls preload="metadata" src={creativeAssetPreviewUrl(selected.id)} aria-label={`已选${field.label}试听`} />}</div>}
      </div>;
    })}
    {error && <p className="ct-error" role="alert">{error} <button type="button" className="ct-text-button" onClick={() => setRevision(next => next + 1)}>重新读取素材</button></p>}
    {!loading && snapshot && fields.some(field => {
      const options = snapshot.assets.filter(asset => matches(asset, field.kind, field.acceptedMimes) && (field.uniqueTake ? snapshot.takes.filter(take => take.assetId === asset.id).length === 1 : snapshot.takes.some(take => take.assetId === asset.id)));
      return options.length === 0;
    }) && <p className="ct-note">缺少可用原件时，请先上传符合条件的素材，再回来核对。</p>}
    <button type="button" className="ct-text-button" onClick={onAssets}>去资产页上传原件</button>
  </fieldset>;
}
