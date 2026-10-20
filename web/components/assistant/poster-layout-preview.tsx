import { useEffect, useRef, useState, type CSSProperties } from 'react';
import type { PosterElement, PosterLayout } from '@/lib/studio';
import type { XiaopaiPosterLayoutProposal, XiaopaiPosterLayoutSource } from '@/lib/orafo/xiaopai-protocol';

export type PosterLayoutPreviewData = { before: PosterLayout; after: PosterLayout; image: string };

const labels: Record<string, string> = {
 x: '横向位置', y: '纵向位置', width: '宽度', height: '高度', opacity: '不透明度', rotation: '旋转角度',
 fontSize: '字号', fontFamily: '字体', fontWeight: '字重', letterSpacing: '字距', lineHeight: '行高', color: '颜色', textAlign: '对齐',
};
const fontNames: Record<string, string> = { 'sans-serif': '无衬线', serif: '衬线', monospace: '等宽', left: '左对齐', center: '居中', right: '右对齐' };
function valueText(value: unknown, key?: string): string {
 if (value === undefined) return '默认';
 if (typeof value === 'number') {
  const rounded = Math.round(value * 1000) / 1000;
  if (key === 'opacity') return `${Math.round(value * 1000) / 10}%`;
  if (key === 'rotation') return `${rounded}°`;
  if (key === 'lineHeight') return `${rounded} 倍`;
  return `${rounded}${['x', 'y', 'width', 'height', 'fontSize', 'letterSpacing'].includes(key ?? '') ? ' px' : ''}`;
 }
 return fontNames[String(value)] ?? String(value);
}
function elementStyle(element: PosterElement): CSSProperties {
 return {
  left: element.x, top: element.y, width: element.width, height: element.height,
  color: element.type === 'text' ? element.color : undefined,
  background: element.type === 'rect' ? element.color : undefined,
  fontSize: element.fontSize, fontFamily: element.fontFamily, fontWeight: element.fontWeight,
  letterSpacing: element.letterSpacing, lineHeight: element.lineHeight ?? 1.2,
  textAlign: element.type === 'text' ? element.textAlign ?? 'left' : undefined,
  opacity: element.opacity, transform: element.rotation ? `rotate(${element.rotation}deg)` : undefined,
 };
}
function BoardPreview({ layout, image, label }: { layout: PosterLayout; image: string; label: string }) {
 const frame = useRef<HTMLDivElement>(null);
 const [width, setWidth] = useState(0);
 useEffect(() => {
  const node = frame.current;
  if (!node) return;
  const measure = () => setWidth(node.clientWidth);
  measure(); const observer = new ResizeObserver(measure); observer.observe(node);
  return () => observer.disconnect();
 }, []);
 return <figure className="xiaopai-layout-preview">
  <figcaption>{label === '排版改前预览' ? '改前' : '改后'}</figcaption>
  <div ref={frame} className="xiaopai-layout-preview-frame" role="img" aria-label={label} style={{ aspectRatio: `${layout.width} / ${layout.height}` }}>
   <div className="xiaopai-layout-preview-board" aria-hidden="true" style={{ width: layout.width, height: layout.height, background: layout.background || '#141414', transform: `scale(${width / layout.width})` }}>
    {image && <img className="xiaopai-layout-preview-base" src={image} alt="" />}
    {layout.elements.filter(element => !element.hidden).map(element => element.type === 'image' && element.url ? <img key={element.id} className="xiaopai-layout-preview-layer is-image" src={element.url} alt="" style={elementStyle(element)} /> : ['text', 'rect'].includes(element.type) ? <div key={element.id} className={`xiaopai-layout-preview-layer is-${element.type}`} style={elementStyle(element)}>{element.type === 'text' ? element.text : null}</div> : null)}
   </div>
  </div>
 </figure>;
}
export function PosterLayoutReview({ source, proposal, preview }: { source: XiaopaiPosterLayoutSource; proposal: XiaopaiPosterLayoutProposal; preview: PosterLayoutPreviewData }) {
 return <div className="xiaopai-layout-review">
  <div className="xiaopai-layout-previews"><BoardPreview layout={preview.before} image={preview.image} label="排版改前预览" /><BoardPreview layout={preview.after} image={preview.image} label="排版改后预览" /></div>
  <div className="xiaopai-layout-changes" aria-label="排版与样式差异">
   {proposal.background !== undefined && proposal.background !== source.background && <div><strong>页面背景</strong><p><span>{valueText(source.background)}</span><span aria-hidden="true">→</span><b>{proposal.background}</b></p></div>}
   {proposal.changes.map(change => {
    const layer = source.layers.find(item => item.id === change.layerId);
    if (!layer) return null;
    return <div key={change.layerId}><strong>{layer.type === 'text' ? `文字层 · ${(layer.text || '空文字').slice(0, 28)}` : '色块'}</strong><dl>{Object.entries(change.patch).filter(([key, value]) => value !== layer[key as keyof typeof layer]).map(([key, value]) => <div key={key}><dt>{labels[key]}</dt><dd><span>{valueText(layer[key as keyof typeof layer], key)}</span><span aria-hidden="true">→</span><b>{valueText(value, key)}</b></dd></div>)}</dl></div>;
   })}
  </div>
 </div>;
}
