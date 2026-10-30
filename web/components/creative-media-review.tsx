"use client";

import { useEffect, useRef, useState } from 'react';
import { assetUrl } from '@/lib/orafo/mapping';
import { ResilientImage } from './resilient-image';
import { AiPreviewFrame } from './ai-preview-mark';
import './creative-media-review.css';

export type CreativeReviewAsset = { id: string; name?: string | null; mimeType?: string | null; width?: number | null; height?: number | null; durationMs?: number | null };

export function sameOriginReviewUrl(source: string, origin: string): string | null {
 try { const value = new URL(source, origin); return value.origin === origin && (value.protocol === 'http:' || value.protocol === 'https:') ? value.href : null; } catch { return null; }
}

export function CreativeMediaPreview({ asset, kind, label }: { asset: CreativeReviewAsset; kind: 'image' | 'video' | 'audio'; label: string }) {
 const [failedUrl, setFailedUrl] = useState('');
 const source = assetUrl(asset.id), safe = typeof location === 'undefined' ? source : sameOriginReviewUrl(source, location.origin);
 return <section className="ct-media-preview" aria-label={label}>
  <strong>{asset.name || label}</strong><code>原件 {asset.id}</code>
  {safe && failedUrl !== safe ? kind === 'image' ? <ResilientImage src={safe} alt={label} onError={() => setFailedUrl(safe)} /> : kind === 'video' ? <video key={safe} controls playsInline preload="metadata" src={safe} aria-label={label} onError={() => setFailedUrl(safe)} /> : <audio key={safe} controls preload="metadata" src={safe} aria-label={label} onError={() => setFailedUrl(safe)} /> : <p role="status">原件预览暂不可用，请核对原工程及当前读取权限。<button type="button" onClick={() => setFailedUrl('')}>重新加载预览</button></p>}
  <p className="ct-note">{kind !== 'audio' && <>{asset.width && asset.height ? `${asset.width} × ${asset.height} 像素` : '尺寸未记录'} · </>}{asset.durationMs ? `${(asset.durationMs / 1000).toFixed(2)} 秒` : kind === 'image' ? '静态图片' : '时长未记录'}{asset.mimeType ? ` · ${asset.mimeType}` : ''}</p>
 </section>;
}

/** This player only reads already authorized media; it never creates or adopts a result. */
export function CreativeVideoComparison({ originalUrl, candidateUrl, candidateLabel = '处理后视频', originalId, candidateId, originalDurationMs, candidateDurationMs }: { originalUrl: string; candidateUrl: string; candidateLabel?: string; originalId: string; candidateId: string; originalDurationMs?: number; candidateDurationMs?: number }) {
 const original = useRef<HTMLVideoElement>(null), candidate = useRef<HTMLVideoElement>(null);
 const [durations, setDurations] = useState<[number, number]>([0, 0]), [time, setTime] = useState(0), [message, setMessage] = useState(''), [playing, setPlaying] = useState(false);
 const [failed, setFailed] = useState(false);
 const seeking = useRef(false), alive = useRef(true);
 const playEpoch = useRef(0);
 const origin = typeof location === 'undefined' ? 'http://localhost' : location.origin;
 const urls = [sameOriginReviewUrl(originalUrl, origin), sameOriginReviewUrl(candidateUrl, origin)];
 const duration = durations.every(value => Number.isFinite(value) && value > 0) ? Math.min(...durations) : 0;
 const pause = () => { playEpoch.current++; original.current?.pause(); candidate.current?.pause(); setPlaying(false); };
 useEffect(() => {
  alive.current = true; playEpoch.current++; seeking.current = false; setDurations([0, 0]); setTime(0); setMessage(''); setFailed(false); setPlaying(false);
  const nodes = [original.current, candidate.current];
  return () => { alive.current = false; playEpoch.current++; nodes.forEach(node => node?.pause()); };
 }, [originalUrl, candidateUrl]);
 const syncTime = (node: HTMLVideoElement) => {
  if (seeking.current || !Number.isFinite(node.currentTime)) return;
  seeking.current = true;
  const next = Math.max(0, duration ? Math.min(node.currentTime, duration) : node.currentTime);
  for (const target of [original.current, candidate.current]) if (target && target !== node && Math.abs(target.currentTime - next) > 0.12) { try { target.currentTime = next; } catch { /* Media errors are surfaced below. */ } }
  setTime(next);
  requestAnimationFrame(() => { seeking.current = false; });
 };
 const play = async (source?: HTMLVideoElement) => {
  if (failed || urls.some(url => !url) || source?.paused) return;
  const token = ++playEpoch.current;
  if (source) syncTime(source);
  setMessage('');
  try {
   await Promise.all([original.current, candidate.current].map(node => node?.paused ? node.play() : undefined));
   if (alive.current && token === playEpoch.current) setPlaying(true);
  } catch { if (alive.current && token === playEpoch.current) { pause(); setMessage('浏览器未能同时播放两段视频，请核对加载状态后再点同步播放。'); } }
 };
 const seek = (value: number) => {
  const next = Math.max(0, Math.min(duration, value));
  seeking.current = true;
  for (const node of [original.current, candidate.current]) if (node) { try { node.currentTime = next; } catch { setMessage('部分视频尚未就绪，请稍后再定位。'); } }
  setTime(next); requestAnimationFrame(() => { seeking.current = false; });
 };
 const mediaError = () => { pause(); setFailed(true); setMessage('一段视频暂不可读取。请核对原件权限或重新加载预览；原任务与候选仍保留。'); };
 const reload = () => { pause(); setFailed(false); setMessage(''); setDurations([0, 0]); original.current?.load(); candidate.current?.load(); };
 return <section className="ct-media-comparison" aria-label="原片与候选对照">
  <div className="ct-comparison-grid">{[original, candidate].map((ref,index) => <div key={index}><strong>{index === 0 ? '原片' : '待审候选'}</strong><code>{index === 0 ? originalId : candidateId}</code>{urls[index] ? <AiPreviewFrame media={index === 1 ? 'video' : 'other'}><video key={urls[index]} ref={ref} controls playsInline muted={index === 0} preload="metadata" src={urls[index]!} aria-label={index === 0 ? '对照原片' : candidateLabel} onLoadedMetadata={event => { const measured = event.currentTarget.duration, recorded = index === 0 ? originalDurationMs : candidateDurationMs; const seconds = Number.isFinite(measured) && measured > 0 ? measured : recorded && Number.isFinite(recorded) && recorded > 0 ? recorded / 1000 : 0; setDurations(previous => index === 0 ? [seconds,previous[1]] : [previous[0],seconds]); }} onPlay={event => { void play(event.currentTarget); }} onPause={() => { if (original.current?.paused && candidate.current?.paused) { setPlaying(false); return; } pause(); }} onSeeking={event => syncTime(event.currentTarget)} onTimeUpdate={event => { if (!event.currentTarget.paused) { syncTime(event.currentTarget); if (duration && event.currentTarget.currentTime >= duration) pause(); } }} onEnded={pause} onError={mediaError} /></AiPreviewFrame> : <p role="status">该地址不在当前站点，请回原工程核对。</p>}</div>)}</div>
  <div className="ct-comparison-controls"><button type="button" disabled={!duration || failed || urls.some(url => !url)} onClick={() => { if (playing) pause(); else { void play(); } }}>{playing ? '暂停对照' : '同步播放两段视频'}</button><label>共同播放位置<input type="range" aria-label="对照播放位置" min={0} max={duration || 1} step={0.01} value={Math.min(time,duration || 0)} disabled={!duration || failed} onChange={event => seek(Number(event.target.value))} /></label><span>{time.toFixed(2)} 秒{duration ? ` / ${duration.toFixed(2)} 秒` : ' · 正在读取媒体时长'}</span></div>
  <p className="ct-note">原片默认静音，候选播放声音；可用各自播放器单独核听。两段按相同秒数对照，较短一段结束时一同暂停。预览不代表品质通过或已采用。</p>
  {message && <p role="status" className="ct-note">{message}</p>}{failed && <button type="button" className="secondary-button" onClick={reload}>重新加载对照预览</button>}
 </section>;
}
