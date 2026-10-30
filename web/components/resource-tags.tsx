"use client";

import { useRef } from 'react';
import type { ResourceTagOption } from '@/lib/orafo/resource-tags';
import './resource-tags.css';

const tagTones = ['mint', 'lilac', 'sky', 'sand', 'rose', 'leaf'] as const;
function tagTone(tag: string) {
  let n = 0;
  for (const ch of tag) n = (n + ch.charCodeAt(0)) % tagTones.length;
  return tagTones[n];
}

export function ResourceTags({ tags }: { tags: readonly string[] }) {
  const unique = [...new Set(tags.map(tag => tag.trim()).filter(Boolean))];
  if (!unique.length) return null;
  return <span className="resource-tags" aria-label="用途标签">{unique.map(tag => <span className="resource-tag" data-tone={tagTone(tag)} key={tag}>{tag}</span>)}</span>;
}

export function ResourceTagFilter({ options, selected, onSelect, label = '按用途筛选', disabled = false }: {
  options: readonly ResourceTagOption[];
  selected: string;
  onSelect: (tag: string) => void;
  label?: string;
  /** Honest disabled: parent says filtering unavailable (e.g. catalog still loading). */
  disabled?: boolean;
}) {
  const select = useRef<HTMLSelectElement>(null);
  const noOptions = options.length === 0 && !selected;
  const selectDisabled = disabled || noOptions;
  return <div className="resource-tag-filter"><label><span>{label}</span><select ref={select} value={selected} disabled={selectDisabled} onChange={event => onSelect(event.target.value)}>
    <option value="">{noOptions ? '暂无可用标签' : '全部标签'}</option>
    {selected && !options.some(option => option.tag === selected) && <option value={selected}>{selected}（0）</option>}
    {options.map(({ tag, count }) => <option key={tag} value={tag}>{tag}（{count}）</option>)}
  </select></label>{selected && <button type="button" disabled={disabled} onClick={() => { select.current?.focus(); onSelect(''); }}>清除标签</button>}</div>;
}