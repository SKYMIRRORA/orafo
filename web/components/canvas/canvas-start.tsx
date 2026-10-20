"use client";

import { AudioLines, Image, MousePointer2, ScrollText, Sparkles, Video } from 'lucide-react';
import './canvas-start.css';

type CanvasStartProps = {
 onImage: () => void;
 onVideo: () => void;
 onAudio: () => void;
 onScript: () => void;
 onEdit: () => void;
};

export function CanvasStart({ onImage, onVideo, onAudio, onScript, onEdit }: CanvasStartProps) {
 const entries = [
  { label: '图片生成', Icon: Image, onClick: onImage },
  { label: '视频生成', Icon: Video, onClick: onVideo },
  { label: '音频生成', Icon: AudioLines, onClick: onAudio },
  { label: '剧本生成', Icon: ScrollText, onClick: onScript },
  { label: '智能剪辑', Icon: Sparkles, onClick: onEdit },
 ];

 return <section className="canvas-start" aria-label="开始画布创作" onPointerDown={event => event.stopPropagation()}>
  <p className="canvas-start-hint"><span className="canvas-start-pointer" aria-hidden="true"><MousePointer2 size={18} /></span><span>双击画布 自由生成节点</span></p>
  <div className="canvas-start-entries">
   {entries.map(({ label, Icon, onClick }) => <button key={label} type="button" onClick={onClick}>
    <span className="canvas-start-icon" aria-hidden="true"><Icon size={20} strokeWidth={1.5} /></span>
    <span>{label}</span>
   </button>)}
  </div>
 </section>;
}
