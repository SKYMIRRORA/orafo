"use client";

import { useRef } from 'react';
import type { ResourceTagOption } from '@/lib/orafo/resource-tags';
import './resource-tags.css';

export function ResourceTags({ tags }: { tags: readonly string[] }) {
  return <span className="resource-tags" aria-label="用途标签">{[...new Set(tags)].map(tag => <span className="resource-tag" key={tag}>{tag}</span>)}</span>;
}

export function ResourceTagFilter({ options, selected, onSelect, label = '按用途筛选' }: {
  options: readonly ResourceTagOption[];
  selected: string;
  onSelect: (tag: string) => void;
  label?: string;
}) {
  const select = useRef<HTMLSelectElement>(null);
  return <div className="resource-tag-filter"><label><span>{label}</span><select ref={select} value={selected} onChange={event => onSelect(event.target.value)}>
    <option value="">全部标签</option>
    {selected && !options.some(option => option.tag === selected) && <option value={selected}>{selected}（0）</option>}
    {options.map(({ tag, count }) => <option key={tag} value={tag}>{tag}（{count}）</option>)}
  </select></label>{selected && <button type="button" onClick={() => { select.current?.focus(); onSelect(''); }}>清除标签</button>}</div>;
}
