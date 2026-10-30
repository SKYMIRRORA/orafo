"use client";

import { useEffect, useRef, useState, type MouseEvent as ReactMouseEvent, type PointerEvent as ReactPointerEvent } from 'react';
import { AlignLeft, AudioLines, Clock, Copy, ExtractFrame, FileText, FirstLastFrame, Image as ImageIcon, ImageOff, ImagePlus, ImageTransform, ImageUpscale, InsertSubject, LoaderCircle, MapPin, MessageSquare, Mountain, Music, Play, Reference, RefreshCw, Repaint, ScrollText, SlidersHorizontal, SmartEdit, Sparkles, Square, Timeline, Trash2, Type, Upload, UserRound, Video, VideoGenerate } from './canvas-icons';
import { CandidatePreview, candidateMarks } from '@/components/canvas/candidate-preview';
import { ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuSeparator, ContextMenuShortcut, ContextMenuSub, ContextMenuSubContent, ContextMenuSubTrigger, ContextMenuTrigger } from '@/components/ui/context-menu';
import type { AiJob } from '@/lib/ai-contract';
import type { Candidate } from '@/lib/orafo/mapping';
import type { CardView } from '@/lib/orafo/production';
import { isAudioNode, isEditNode, isTextNode } from '@/lib/orafo/node-studio';
import { nodeCandidateMoreCount, nodeCandidateSlice } from '@/lib/orafo/canvas-node-chrome';
import { scriptNodeSummary } from '@/lib/orafo/script-document';
import type { BoardFace } from '@/lib/orafo/board-modules';
import { NODE_LABEL, nodeLabels, type GraphNode, type StoryCard } from '@/lib/studio';
import './board-modules.css';

type CanvasNodeProps = {
 node: GraphNode;
 active: boolean;
 picked?: boolean;
 located?: boolean;
 dropTarget?: boolean;
 reject?: boolean;
 dragging?: boolean;
 ratio: string;
 tab?: 'agent' | 'prompt';
 job?: AiJob;
 onCancel: () => void;
 linked: StoryCard[];
 duration?: number;
 canDelete: boolean;
 onPointerDown: (event: ReactPointerEvent<HTMLElement>) => void;
 onPointerMove: (event: ReactPointerEvent<HTMLElement>) => void;
 onPointerUp: (event: ReactPointerEvent<HTMLElement>) => void;
 onSelect: () => void;
 onDoubleClick?: (event: ReactMouseEvent<HTMLElement>) => void;
 /** Keyboard Enter equivalent of the card's own double-click target. */
 onOpenEditor?: () => void;
 onGenerate: () => void;
 onAgent: () => void;
 onPrompt: () => void;
 onRelations?: () => void;
 relationRelated?: boolean;
 onReference: () => void;
 onDuplicate: () => void;
 onCopyNodes: () => void;
 onPasteNodes: () => void;
 canCopy: boolean;
 canPaste: boolean;
 deleteLabel: string;
 onDelete: () => void;
 onCopyPrompt: () => void;
 onClearImage: () => void;
 onLinkStart?: (event: ReactPointerEvent<HTMLButtonElement>, node: GraphNode, side: 'left' | 'right') => void;
 wires?: { id: string; title: string }[];
 onUnwire?: (otherId: string) => void;
 onTry?: (intent: NodeTry) => void;
 view?: CardView;
 onOpenRun?: (runId: string, takeId?: string) => void;
 takeId?: string;
 isOld?: (candidate: Candidate) => boolean;
 onAdopt?: (candidate: Candidate) => void;
 onOpenCandidate?: (candidate: Candidate) => void;
 onRetryFailed?: () => void;
 onCancelRuns?: () => void;
 /** Removes one character/scene role without redrawing the whole relation. */
 onUnlink?: (cardId: string) => void;
 generateBlocked?: string | null;
 poster?: boolean;
 face?: BoardFace | null;
 audioClip?: { url: string; durationMs?: number } | null;
 editBlocked?: string | null;
 onRepaint?: () => void;
 stillFrame?: boolean;
 onStillFrame?: () => void;
 uploading?: boolean;
 timelineActive?: boolean;
};

export type NodeTry = 'long-video' | 'bridge-video' | 'basic-video' | 'edit-image' | 'hd-image' | 'open-script' | 'smart-edit' | 'write-text' | 'text-video' | 'reverse-prompt' | 'text-music' | 'script-from-play' | 'script-from-cast' | 'script-write' | 'audio-video' | 'edit-timeline' | 'edit-talk' | 'edit-ads';

function formatDuration(seconds: number) {
 const total = Math.max(0, Math.round(seconds));
 return `${Math.floor(total / 60)}:${String(total % 60).padStart(2, '0')}`;
}

function statusLabel(view?: CardView) {
 if (!view?.status) return null;
 if (view.status === 'queued') return '排队中';
 if (view.status === 'running') return '生成中';
 if (view.status === 'unknown') return '结果未知';
 if (view.status === 'failed') return '失败';
 return `${view.unseen} 张新候选`;
}

function nodeHeading(node: GraphNode, poster?: boolean) {
 if (isAudioNode({ title: node.title, poster })) {
  const title = node.title.trim();
  if (!title || title === '音频') return '音频节点';
  return title;
 }
 if (isEditNode({ title: node.title, poster })) {
  const title = node.title.trim();
  if (!title || title === '智能剪辑') return '智能剪辑节点';
  return title;
 }
 if (node.kind === 'script') {
  const title = node.title.trim();
  if (!title || title === '故事' || title === '剧本' || title === '脚本') return '脚本生成器';
  return title;
 }
 if (node.kind === 'character' || node.kind === 'scene') return node.title || nodeLabels[node.kind];
 if (poster) {
  const title = node.title.trim();
  if (isTextNode({ title, poster })) return title === '文本' ? '文本节点' : title;
  if (!title || title === '主图') return '图片节点';
  if (title.startsWith('表情') || title.startsWith('字体') || title.startsWith('图片')) return title;
  return `图片节点 ${title}`;
 }
 const title = node.title.trim();
 const numeric = title.match(/^0*(\d+)$/);
 if (numeric) return `视频节点 ${Number(numeric[1])}`;
 if (!title) return '视频节点';
 return title.startsWith('视频') ? title : `视频节点 ${title}`;
}

function TitleIcon({ node, poster }: { node: GraphNode; poster?: boolean }) {
 if (node.kind === 'script') return <ScrollText size={14} />;
 if (node.kind === 'character') return <UserRound size={14} />;
 if (node.kind === 'scene') return <MapPin size={14} />;
 if (isAudioNode({ title: node.title, poster })) return <AudioLines size={14} />;
 if (isEditNode({ title: node.title, poster })) return <SmartEdit size={14} />;
 if (isTextNode({ title: node.title, poster })) return <Type size={14} />;
 if (poster) return <ImageIcon size={14} />;
 return <Video size={14} />;
}


function NodeVideoPreview({ src, label, duration }: { src: string; label: string; duration?: number }) {
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const [playing, setPlaying] = useState(false);
  const toggle = (event: ReactMouseEvent<HTMLButtonElement>) => {
    event.stopPropagation();
    event.preventDefault();
    const video = videoRef.current;
    if (!video) return;
    if (video.paused) {
      void video.play().then(() => setPlaying(true)).catch(() => setPlaying(false));
    } else {
      video.pause();
      setPlaying(false);
    }
  };
  return <>
    <video
      ref={videoRef}
      src={src}
      muted
      playsInline
      preload="metadata"
      aria-label={label}
      onPlay={() => setPlaying(true)}
      onPause={() => setPlaying(false)}
      onEnded={() => setPlaying(false)}
    />
    <button
      type="button"
      className={`node-media-play${playing ? " is-playing" : ""}`}
      aria-label={playing ? "暂停视频" : "播放视频"}
      onClick={toggle}
      onDoubleClick={event => event.stopPropagation()}
    >
      {playing ? <span className="node-media-pause" aria-hidden="true" /> : <Play size={16} fill="currentColor" />}
    </button>
    {duration ? <span className="node-duration">{formatDuration(duration)}</span> : null}
  </>;
}

export function CanvasNode(props: CanvasNodeProps) {
 const { node, active } = props;
 const root = useRef<HTMLElement>(null);
 useEffect(() => () => {
  root.current?.querySelectorAll('video').forEach(video => {
   video.pause();
   video.removeAttribute('src');
   video.load();
  });
 }, []);
 const imageCard = node.kind !== 'script';
 const hasMedia = !!(node.image || node.video);
 const empty = imageCard && !hasMedia;
 const candidates = props.view?.candidates ?? [];
 const [previewId, setPreviewId] = useState<string | null>(null);
 const [candidatesExpanded, setCandidatesExpanded] = useState(false);
 const shownCandidates = nodeCandidateSlice(candidates, candidatesExpanded);
 const candidateMoreCount = nodeCandidateMoreCount(candidates.length, candidatesExpanded);
 const preview = candidates.find(candidate => candidate.takeId === previewId) ?? null;
 const runsActive = imageCard && (props.view?.active ?? 0) > 0;
 const jobActive = props.job?.status === 'running';
 const badge = props.uploading ? '上传中' : statusLabel(props.view);
 const frameHeight = Math.max(96, node.height - NODE_LABEL);
 const compact = frameHeight < 160;
 const plainText = isTextNode({ title: node.title, poster: props.poster });
 const audioCard = isAudioNode({ title: node.title, poster: props.poster });
 const editCard = isEditNode({ title: node.title, poster: props.poster });
 const scriptEmpty = node.kind === 'script' && scriptNodeSummary(node.prompt) === '还没有内容';
 const picture = !plainText && !audioCard && !editCard && (node.kind === 'character' || node.kind === 'scene' || !!props.poster);
 const adopted = (candidate: Candidate) => props.takeId !== undefined ? props.takeId !== '' && props.takeId === candidate.takeId : candidate.selected;
 const videoLabel = node.video && candidates.some(candidate => candidate.selected && candidate.url === node.video) ? `已采用视频 ${node.title}` : `已上传视频 ${node.title}，尚未采用`;
 const marks = (candidate: Candidate) => candidateMarks({
  old: props.isOld?.(candidate) ?? false,
  targetUpdated: candidate.targetUpdated,
  cancelled: !!candidate.runId && (props.view?.cancelledRunIds.includes(candidate.runId) ?? false),
  upload: candidate.origin === 'upload',
 });
 const openCandidate = (candidate: Candidate) => {
  setPreviewId(candidate.takeId);
  props.onOpenCandidate?.(candidate);
 };
 const runTry = (intent: NodeTry) => {
  if (props.onTry) { props.onTry(intent); return; }
  if (intent === 'edit-image') props.onReference();
  else if (intent === 'open-script' || intent === 'basic-video' || intent === 'script-write') props.onGenerate();
  else props.onPrompt();
 };
 const tries: { intent: NodeTry; label: string; icon: typeof Play }[] = node.kind === 'script'
  ? [{ intent: 'script-from-play', label: '剧本生成分镜脚本', icon: AlignLeft }, { intent: 'script-from-cast', label: '角色生成分镜脚本', icon: UserRound }, { intent: 'script-write', label: '自己编写分镜脚本', icon: FileText }]
   : editCard
   ? [{ intent: 'edit-timeline', label: '打开时间线', icon: Timeline }, { intent: 'edit-talk', label: '写台词', icon: MessageSquare }, { intent: 'edit-ads', label: '写入空镜', icon: InsertSubject }]
   : plainText
   ? [{ intent: 'write-text', label: '自己编写内容', icon: Type }, { intent: 'text-video', label: '文生视频', icon: VideoGenerate }, { intent: 'reverse-prompt', label: '图片反推提示词', icon: ImageIcon }, { intent: 'text-music', label: '文字生音乐', icon: AudioLines }]
   : audioCard
   ? [{ intent: 'audio-video', label: '音频生视频', icon: VideoGenerate }]
   : picture
   ? [{ intent: 'edit-image', label: '图生图', icon: ImageTransform }, { intent: 'hd-image', label: '图片高清', icon: ImageUpscale }]
   : [{ intent: 'long-video', label: '超长', icon: Clock }, { intent: 'bridge-video', label: '首尾帧', icon: FirstLastFrame }, { intent: 'basic-video', label: '基础生成', icon: VideoGenerate }, { intent: 'smart-edit', label: '剪辑', icon: SmartEdit }];
 return (
  <>
  <ContextMenu>
   <ContextMenuTrigger asChild>
    <article
     ref={root}
     className={`free-node graph-node graph-${node.kind}${active ? ' free-node-selected' : ''}${props.located ? ' is-located' : ''}${props.picked ? ' is-picked' : ''}${props.dropTarget ? ' is-drop' : ''}${props.reject ? ' is-reject' : ''}${props.dragging ? ' is-dragging' : ''}${props.timelineActive ? ' is-timeline' : ''}`}
     data-node={node.id}
     data-relation-related={props.relationRelated || undefined}
     tabIndex={0}
     role="button"
     aria-selected={active}
     aria-label={`${nodeLabels[node.kind]} ${nodeHeading(node, props.poster)}${active ? '，已选中' : ''}`}
     style={{ left: node.position.x, top: node.position.y, width: node.width }}
     onPointerDown={props.onPointerDown}
     onPointerMove={props.onPointerMove}
     onPointerUp={props.onPointerUp}
     onPointerCancel={props.onPointerUp}
     onDoubleClick={props.onDoubleClick}
     onKeyDown={event => {
      // Enter opens the card's own editor, the same target as a double-click.
      // Space keeps its canvas meaning (drag to pan), so it is not handled here.
      if (event.target !== event.currentTarget) return;
      if (event.key === 'Enter') {
       event.preventDefault();
       event.stopPropagation();
       props.onSelect();
       props.onOpenEditor?.();
      }
     }}
    >
     <div className="node-name"><TitleIcon node={node} poster={props.poster} /><strong>{nodeHeading(node, props.poster)}</strong>{badge && <em className={`node-name-status${props.view?.status ? ` is-${props.view.status}` : ''}`}>{badge}</em>}{active && !plainText && !audioCard && <button type="button" className="node-talk" onClick={() => props.onAgent()}>Agent</button>}</div>
     <div className="node-body">
      <div
       className={`free-frame graph-frame ${node.kind === 'script' ? 'script-frame' : ''} ${scriptEmpty ? 'is-generator' : ''} ${empty ? 'is-empty' : ''} ${props.job?.status === 'running' ? 'is-busy' : ''}`}
       style={{ height: frameHeight, aspectRatio: 'auto' }}
       onClick={event => { if (event.target instanceof Element && event.target.closest("button, a, input, textarea, select, audio, video")) return; props.onSelect(); }}
       aria-label={`选择${nodeLabels[node.kind]} ${node.title}`}
      >
       {node.kind === 'script' && !scriptEmpty ? <p>{scriptNodeSummary(node.prompt)}</p> : node.video ? <NodeVideoPreview src={node.video} label={videoLabel} duration={props.duration} /> : node.image && !plainText ? <img draggable={false} src={node.image} alt={node.title} /> : plainText && node.prompt.trim() ? <p className="node-plain">{node.prompt.trim()}</p> : props.face && !plainText ? <div className="node-face" style={{ fontFamily: props.face.fontFamily }}><strong>{props.face.text}</strong></div> : <div className={`node-empty${compact ? ' is-compact' : ''}`}>
        {audioCard && props.audioClip?.url ? <div className="node-audio-play"><audio src={props.audioClip.url} controls preload="metadata" aria-label={`播放${nodeHeading(node, props.poster)}`} />{props.audioClip.durationMs ? <span>{formatDuration(props.audioClip.durationMs / 1000)}</span> : null}</div> : (!compact || plainText) && <span className="node-empty-mark" aria-hidden="true">{editCard ? <SmartEdit size={36} /> : audioCard ? <Music size={42} /> : scriptEmpty || plainText ? <AlignLeft size={36} /> : node.kind === 'character' ? <UserRound size={36} /> : node.kind === 'scene' ? <MapPin size={36} /> : picture ? <Mountain size={42} /> : <Video size={36} />}</span>}
        <div className="node-tries">
         <p>尝试：</p>
         {tries.map(item => <button type="button" key={item.intent} className="node-try" onDoubleClick={event => event.stopPropagation()} onClick={() => runTry(item.intent)}><item.icon size={14} />{item.label}</button>)}
        </div>
       </div>}
       {props.job?.status === 'running' && <span className="node-job" role="status"><LoaderCircle size={16} className="animate-spin" /></span>}
       {props.linked.length > 0 && (
        <span className="node-links">
         {props.linked.slice(0, 3).map(card => card.image
          ? <img key={card.id} src={card.image} alt={card.title} />
          : <i key={card.id}>{card.title.slice(0, 1)}</i>)}
        </span>
       )}
      </div>
      {props.onLinkStart && (['left', 'right'] as const).map(side => (
       <button
        key={side}
        type="button"
        className={`node-port is-${side}`}
        aria-label={side === 'left' ? '在左侧添加节点，或拖到另一张卡上连接' : '在右侧添加节点，或拖到另一张卡上连接'}
        onPointerDown={event => { event.stopPropagation(); props.onLinkStart?.(event, node, side); }}
        onPointerMove={event => { event.stopPropagation(); props.onPointerMove?.(event); }}
        onPointerUp={event => { event.stopPropagation(); props.onPointerUp?.(event); }}
        onPointerCancel={event => { event.stopPropagation(); props.onPointerUp?.(event); }}
       />
      ))}
     </div>
     {active && candidates.length > 0 && (
      <div className="node-candidates">
       {shownCandidates.map(candidate => {
        const tags = marks(candidate);
        const chosen = adopted(candidate);
        return <div key={candidate.takeId} className={`node-candidate${chosen ? ' is-adopted' : ''}`}>
         <button type="button" className="node-candidate-open" onClick={() => openCandidate(candidate)} aria-label="查看候选">{candidate.mimeType?.startsWith('video/') ? <video muted playsInline preload="metadata" src={candidate.url} /> : <img draggable={false} src={candidate.url} alt="" />}</button>
         {tags.length > 0 && <span className="node-candidate-tags">{tags.map(tag => <span key={tag} className="node-candidate-tag">{tag}</span>)}</span>}
         {chosen ? <span className="node-candidate-state">已采用</span> : <button type="button" className="node-candidate-use" onClick={() => props.onAdopt?.(candidate)}>采用</button>}
        </div>;
       })}
       {candidateMoreCount > 0 && (
        <button
         type="button"
         className="node-candidate-more"
         aria-label={`展开其余 ${candidateMoreCount} 个候选`}
         onClick={event => { event.stopPropagation(); setCandidatesExpanded(true); }}
        >+{candidateMoreCount}</button>
       )}
       {candidatesExpanded && candidates.length > 6 && (
        <button
         type="button"
         className="node-candidate-more is-collapse"
         aria-label="收起候选列表"
         onClick={event => { event.stopPropagation(); setCandidatesExpanded(false); }}
        >收起</button>
       )}
      </div>
     )}
    </article>
   </ContextMenuTrigger>
   <ContextMenuContent className="canvas-menu canvas-node-menu" aria-label="节点操作">
    {node.kind === 'script' && jobActive && <ContextMenuItem onSelect={props.onGenerate}><ScrollText />打开剧本</ContextMenuItem>}
    {runsActive || jobActive ? <ContextMenuItem onSelect={() => { if (jobActive) props.onCancel(); if (runsActive) props.onCancelRuns?.(); }}><Square />取消生成</ContextMenuItem> : !plainText && !audioCard && <ContextMenuItem onSelect={props.onGenerate}>{node.kind === 'script' ? <ScrollText /> : <Sparkles />}{node.kind === 'script' ? '打开剧本' : '生成'}</ContextMenuItem>}
    {props.stillFrame && <ContextMenuItem onSelect={() => props.onStillFrame?.()}><ExtractFrame />静帧</ContextMenuItem>}
    {props.poster && !plainText && !audioCard && <ContextMenuItem className={props.editBlocked ? 'node-edit-item' : undefined} disabled={!!props.editBlocked} onSelect={() => props.onRepaint?.()}><Repaint />局部重绘{props.editBlocked ? <span className="node-edit-hint">{props.editBlocked}</span> : null}</ContextMenuItem>}
    {imageCard && (props.view?.failures.length ?? 0) > 0 && <ContextMenuItem onSelect={() => props.onRetryFailed?.()}><RefreshCw />重试失败的</ContextMenuItem>}
    {!!props.wires?.length && <ContextMenuSub>
     <ContextMenuSubTrigger><Reference />连线</ContextMenuSubTrigger>
     <ContextMenuSubContent className="canvas-menu">
      {props.wires.map(wire => <ContextMenuItem key={wire.id} onSelect={() => props.onUnwire?.(wire.id)}><span className="node-unlink-title">{wire.title}</span><span className="node-unlink-hint">断开</span></ContextMenuItem>)}
     </ContextMenuSubContent>
    </ContextMenuSub>}
    {props.onUnlink && node.kind === 'shot' && props.linked.length > 0 && <ContextMenuSub>
     <ContextMenuSubTrigger><Reference />关联的人物与场地</ContextMenuSubTrigger>
     <ContextMenuSubContent className="canvas-menu">
      {props.linked.map(card => <ContextMenuItem key={card.id} onSelect={() => props.onUnlink?.(card.id)}><span className="node-unlink-title">{card.title}</span><span className="node-unlink-hint">解除</span></ContextMenuItem>)}
     </ContextMenuSubContent>
    </ContextMenuSub>}
    {!plainText && <ContextMenuItem onSelect={props.onAgent}><MessageSquare />Agent</ContextMenuItem>}
    {!plainText && <ContextMenuItem onSelect={props.onPrompt}><SlidersHorizontal />Prompt</ContextMenuItem>}
    {props.onRelations && <ContextMenuItem onSelect={props.onRelations}><Reference />查看关系</ContextMenuItem>}
    {node.kind !== 'script' && !plainText && !audioCard && <ContextMenuItem onSelect={props.onReference}><Upload />上传画面</ContextMenuItem>}
    <ContextMenuSeparator />
    <ContextMenuItem onSelect={props.onCopyPrompt}><Copy />{plainText ? '复制文字' : '复制提示词'}</ContextMenuItem>
    <ContextMenuItem disabled={!props.canCopy} onSelect={props.onCopyNodes}><Copy />复制<ContextMenuShortcut>⌘C</ContextMenuShortcut></ContextMenuItem>
    <ContextMenuItem disabled={!props.canPaste} onSelect={props.onPasteNodes}><Copy />粘贴<ContextMenuShortcut>⌘V</ContextMenuShortcut></ContextMenuItem>
    <ContextMenuItem onSelect={props.onDuplicate}><Copy />复制节点<ContextMenuShortcut>⌘D</ContextMenuShortcut></ContextMenuItem>
    {(node.image || props.takeId) && imageCard && <ContextMenuItem onSelect={props.onClearImage}><ImageOff />去掉画面</ContextMenuItem>}
    <ContextMenuSeparator />
    <ContextMenuItem variant="destructive" disabled={!props.canDelete} onSelect={props.onDelete}><Trash2 />{props.deleteLabel}<ContextMenuShortcut>⌫</ContextMenuShortcut></ContextMenuItem>
   </ContextMenuContent>
  </ContextMenu>
  {preview && <CandidatePreview candidate={preview} adopted={adopted(preview)} old={props.isOld?.(preview) ?? false} cancelled={!!preview.runId && (props.view?.cancelledRunIds.includes(preview.runId) ?? false)} onAdopt={() => props.onAdopt?.(preview)} onOpenRun={props.onOpenRun ? (id, takeId) => { setPreviewId(null); props.onOpenRun?.(id, takeId); } : undefined} onOpenChange={open => { if (!open) setPreviewId(null); }} />}
  </>
 );
}
