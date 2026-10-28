import { useRef, useState } from 'react';

export function MediaReviewCompare({ sourceAssetId, resultURL, audioAssetId }: { sourceAssetId: string; resultURL: string; audioAssetId?: string }) {
 const source = useRef<HTMLVideoElement>(null), result = useRef<HTMLVideoElement>(null), synchronizing = useRef(false);
 const [linked, setLinked] = useState(false), [notice, setNotice] = useState('');
 const syncTime = (from: HTMLVideoElement, to: HTMLVideoElement | null) => {
  if (!linked || !to || synchronizing.current || !Number.isFinite(from.currentTime)) return;
  const time = Number.isFinite(to.duration) ? Math.min(from.currentTime, Math.max(0, to.duration - .01)) : from.currentTime;
  if (Math.abs(to.currentTime - time) < .12) return;
  synchronizing.current = true; to.currentTime = time; requestAnimationFrame(() => { synchronizing.current = false; });
 };
 const play = (from: HTMLVideoElement, to: HTMLVideoElement | null) => { if (!linked || !to) return; syncTime(from,to); void to.play().catch(() => setNotice('浏览器暂未允许联动播放，可以分别点播放核对。')); };
 const file=(id:string)=>`/api/v1/assets/${encodeURIComponent(id)}/file`;
 return <section className="media-review-compare" aria-label="原片与候选对照审阅"><header><h3>原片与新候选</h3><label><input type="checkbox" checked={linked} onChange={event=>setLinked(event.target.checked)} />按播放时点联动对比</label></header><p>左侧原片默认静音，右侧播放候选声音。联动是浏览器近似对时，逐帧和口型质量仍需人工核对。</p><div className="media-review-pair"><figure><figcaption>原视频 · {sourceAssetId.slice(0,8)}</figcaption><video key={sourceAssetId} ref={source} controls playsInline muted preload="metadata" src={file(sourceAssetId)} aria-label="对照原视频" onSeeking={event=>syncTime(event.currentTarget,result.current)} onTimeUpdate={event=>syncTime(event.currentTarget,result.current)} onPlay={event=>play(event.currentTarget,result.current)} onPause={()=>{if(linked)result.current?.pause();}} /></figure><figure><figcaption>新候选 · 尚未采用</figcaption><video key={resultURL} ref={result} controls playsInline preload="metadata" src={resultURL} aria-label="对照候选视频" onSeeking={event=>syncTime(event.currentTarget,source.current)} onTimeUpdate={event=>syncTime(event.currentTarget,source.current)} onPlay={event=>play(event.currentTarget,source.current)} onPause={()=>{if(linked)source.current?.pause();}} /></figure></div>{audioAssetId&&<label>原口播音频试听<audio key={audioAssetId} controls preload="metadata" src={file(audioAssetId)} aria-label="原口播音频" /></label>}{notice&&<p role="status">{notice}</p>}</section>;
}
