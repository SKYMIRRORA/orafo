"use client";

import { AudioLines, Image, MousePointer2, ScrollText, SmartEdit, Video } from './canvas-icons';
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
  { label: '图片生成', detail: '描述画面与参考', Icon: Image, onClick: onImage },
  { label: '视频生成', detail: '规划视频片段', Icon: Video, onClick: onVideo },
  { label: '音频生成', detail: '准备声音内容', Icon: AudioLines, onClick: onAudio },
  { label: '剧本生成', detail: '整理故事与分镜', Icon: ScrollText, onClick: onScript },
  { label: '智能剪辑', detail: '组接已有素材', Icon: SmartEdit, onClick: onEdit },
 ];

 return <section className="canvas-start canvas-start-polish" aria-label="开始画布创作">
  <p className="canvas-start-hint"><span className="canvas-start-pointer" aria-hidden="true"><MousePointer2 size={18} /></span><span>双击画布 自由生成节点</span></p>
  <div className="canvas-start-entries">
   {entries.map(({ label, detail, Icon, onClick }, index) => <button key={label} type="button" aria-label={label} aria-describedby={`canvas-start-detail-${index}`} onClick={onClick}>
    <span className="canvas-start-icon" aria-hidden="true"><Icon size={20} /></span>
    <span className="canvas-start-label">{label}<small id={`canvas-start-detail-${index}`}>{detail}</small></span>
   </button>)}
  </div>
 </section>;
}
