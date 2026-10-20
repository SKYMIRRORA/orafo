"use client";

import { useEffect, useRef, useState } from 'react';
import { Clock3, Search } from 'lucide-react';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import type { ConversationEntry } from '@/lib/studio';
import './conversation-history.css';

type Props = {
 entries: ConversationEntry[];
 activeId: string;
 scriptId: string;
 blockedCardIds: string[];
 onSelect: (id: string) => boolean;
};

export function ConversationHistory({ entries, activeId, scriptId, blockedCardIds, onSelect }: Props) {
 const [open, setOpen] = useState(false);
 const [query, setQuery] = useState('');
 const searchInput = useRef<HTMLInputElement>(null);
 useEffect(() => {
  if (!open) return;
  const frame = requestAnimationFrame(() => searchInput.current?.focus());
  return () => cancelAnimationFrame(frame);
 }, [open]);
 const search = query.trim().toLocaleLowerCase();
 const matches = entries.filter(entry => !search || entry.title.toLocaleLowerCase().includes(search) || entry.messages.some(turn => turn.text.toLocaleLowerCase().includes(search)));
 return <Popover open={open} onOpenChange={value => { setOpen(value); setQuery(''); }}>
  <PopoverTrigger asChild><button type="button" className="workspace-history-trigger" aria-label="历史对话" title="历史对话"><Clock3 size={16} /></button></PopoverTrigger>
  <PopoverContent className="canvas-surface workspace-history" align="end" sideOffset={10} collisionPadding={12} aria-label="历史对话" onOpenAutoFocus={event => { event.preventDefault(); searchInput.current?.focus(); }} onPointerDown={event => event.stopPropagation()} onKeyDown={event => event.stopPropagation()}>
   <h2>历史对话</h2>
   <label className="workspace-history-search"><Search size={21} aria-hidden="true" /><input ref={searchInput} data-voice-ignore type="search" aria-label="搜索历史对话" placeholder="搜索历史对话" value={query} onChange={event => setQuery(event.target.value)} /></label>
   <div className="workspace-history-list" role="list" aria-label="对话列表">
    {matches.map(entry => <div role="listitem" key={entry.id}><button type="button" className="workspace-history-item" aria-current={entry.id === activeId ? 'true' : undefined} disabled={blockedCardIds.includes(entry.cardId)} title={blockedCardIds.includes(entry.cardId) ? '这个节点正在回复，完成后可切换对话' : entry.title} onClick={() => { if (onSelect(entry.id)) setOpen(false); }}>
     <span className="workspace-history-name"><span>{entry.title}</span>{entry.cardId === scriptId && <small>剧本</small>}</span>
     {entry.updatedAt && <time dateTime={new Date(entry.updatedAt).toISOString()} title={new Date(entry.updatedAt).toLocaleString('zh-CN')}>{new Date(entry.updatedAt).getMonth() + 1}/{new Date(entry.updatedAt).getDate()}</time>}
    </button></div>)}
    {matches.length === 0 && <p className="workspace-history-empty" role="status">{search ? '没有找到相关对话' : '还没有历史对话，聊几句就会留在这里'}</p>}
   </div>
  </PopoverContent>
 </Popover>;
}
