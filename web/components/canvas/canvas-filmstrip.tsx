"use client";

import { useEffect, useRef, useState } from 'react';
import { Plus } from 'lucide-react';
import { formatDuration, type Shot } from '@/lib/studio';

type CanvasFilmstripProps = {
 shots: Shot[];
 selectedId: string;
 selectedIds?: string[];
 onSelect: (id: string) => void;
 onAdd: () => void;
 onReorder: (source: string, target: string) => void;
};

export function CanvasFilmstrip({ shots, selectedId, selectedIds = [], onSelect, onAdd, onReorder }: CanvasFilmstripProps) {
 const track = useRef<HTMLDivElement>(null);
 const total = shots.reduce((sum, item) => sum + item.duration, 0);
 const [overId, setOverId] = useState<string | null>(null);
 useEffect(() => {
  const current = track.current?.querySelector<HTMLButtonElement>('.is-current');
  current?.scrollIntoView({ behavior: 'smooth', inline: 'center', block: 'nearest' });
 }, [selectedId]);
 return (
  <nav className="canvas-filmstrip" aria-label="分镜顺序" onPointerDown={event => event.stopPropagation()}>
   <small>{shots.length} 镜 · {formatDuration(total)}</small>
   <div className="filmstrip-track" ref={track}>
    {shots.map((item, index) => (
     <button
      key={item.id}
      className={`film-clip${item.id === selectedId ? ' is-current' : selectedIds.includes(item.id) ? ' is-picked' : ''}${overId === item.id ? ' is-over' : ''}`}
      title={`${item.title} · ${item.duration}s`}
      draggable
      onDragStart={event => event.dataTransfer.setData('text/plain', item.id)}
      onDragOver={event => { event.preventDefault(); setOverId(item.id); }}
      onDragLeave={() => setOverId(current => current === item.id ? null : current)}
      onDrop={event => { event.preventDefault(); setOverId(null); onReorder(event.dataTransfer.getData('text/plain'), item.id); }}
      onDragEnd={() => setOverId(null)}
      onClick={() => onSelect(item.id)}
     >
      <span className="film-thumb">{item.image ? <img draggable={false} src={item.image} alt="" /> : <i />}</span>
      <span className="film-meta"><b>{String(index + 1).padStart(2, '0')}</b><em>{item.duration}s</em></span>
     </button>
    ))}
   </div>
   <button className="filmstrip-add" aria-label="添加分镜" onClick={onAdd}><Plus size={14} /></button>
  </nav>
 );
}
