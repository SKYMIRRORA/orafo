import type { TimelineClip } from './timeline';

export type PreviewFrame = { gain: number; sourceVolume: number; seconds: number; speed: number; playing: boolean };
export function timelinePreviewFrame(clip: TimelineClip, tick: number, playing: boolean, muted = false): PreviewFrame {
  const speed = (clip.playbackRate?.numerator ?? 1) / (clip.playbackRate?.denominator ?? 1);
  if (!Number.isFinite(speed) || speed <= 0 || (clip.timebase ?? 1000) !== 1000 || (clip.sourceTimebase ?? 1000) !== 1000 || !Number.isFinite(clip.volume) || clip.volume < 0 || clip.volume > 4) throw new Error('该片段的预览速度、时基或增益暂不受支持；原片段未改变。');
  const local = Math.max(0,tick - clip.startTick);
  let gain = muted ? 0 : clip.volume;
  const fade = clip.audioFades;
  if (fade?.fadeInTick) gain *= Math.min(1,Math.max(0,local / fade.fadeInTick));
  if (fade?.fadeOutTick) gain *= Math.min(1,Math.max(0,(clip.durationTick - local) / fade.fadeOutTick));
  const seconds = (clip.sourceInTick + local * speed) / 1000;
  if (!Number.isFinite(seconds) || seconds < 0 || !Number.isFinite(gain)) throw new Error('片段预览位置无效，原片段未改变。');
  return {gain,sourceVolume:clip.volume,seconds,speed,playing};
}

/** Ordinary project sources are served directly (no redirects) by assetFile.
 * Opaque/external URLs retain native playback; never reroute them into the
 * mandatory CORS silence of MediaElementAudioSourceNode. */
export function canAmplifyTimelineSource(value: string, origin: string): boolean {
  try {
    const url = new URL(value,origin);
    if (url.protocol === 'blob:') return url.origin === origin;
    return url.origin === origin && !url.username && !url.password && !url.search && !url.hash && /^\/api\/v1\/assets\/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\/file$/i.test(url.pathname);
  } catch { return false; }
}

type Nodes = {source:MediaElementAudioSourceNode;gain:GainNode;connected:boolean};
type Callbacks = {onBlocked:(message:string)=>void;onLimit:(message:string|null)=>void};
type Entry = {media:HTMLMediaElement;url:string;callbacks:Callbacks;alive:boolean;frame?:PreviewFrame;playGeneration:number;pending:boolean;lastLimit?:string|null};
export type TimelineAudioLease = {sync:(frame:PreviewFrame)=>void;release:()=>void;fail:(message:string)=>void};

/** One timeline instance, no host-global context or audio permission. Nodes are
 * cached for retained DOM through Activity/StrictMode; effects do not close a
 * context while that same DOM is connected. */
export class TimelineAudioPreview {
  private context?:AudioContext;
  private master?:GainNode;
  private masterConnected=false;
  private root?:HTMLElement;
  private active=false;
  private closed=false;
  private generation=0;
  private playbackGeneration=0;
  private intent=false;
  private nativeReason='';
  private entries=new Map<HTMLMediaElement,Entry>();
  private nodes=new WeakMap<HTMLMediaElement,Nodes>();
  private rejected=new WeakSet<HTMLMediaElement>();
  private removalObserver?:MutationObserver;
  constructor(private options:{origin:string;isCurrent?:()=>boolean;createContext?:()=>AudioContext}){}

  isCurrent(){return this.active&&!this.closed&&!!this.root?.isConnected&&(this.options.isCurrent?.()??true);}

  bind(root:HTMLElement,signal?:AbortSignal,onAbort?:()=>void):()=>void {
    this.removalObserver?.disconnect();this.removalObserver=undefined;
    this.root=root;this.active=true;const generation=++this.generation;
    const abort=()=>{if(this.generation!==generation)return;this.active=false;this.pause();onAbort?.();};
    signal?.addEventListener('abort',abort,{once:true});if(signal?.aborted)abort();
    return()=>{
      signal?.removeEventListener('abort',abort);
      if(this.generation!==generation)return;
      this.active=false;const retired=++this.generation;this.pause();
      for(const entry of this.entries.values())this.disconnect(entry.media);
      if(this.masterConnected){this.master?.disconnect();this.masterConnected=false;}
      // Actual DOM removal is the close boundary. A replay/show that acquires a
      // newer generation wins before this microtask and retains its context.
      queueMicrotask(()=>{
        if(this.active||this.generation!==retired)return;
        if(!root.isConnected){this.close();return;}
        // Hidden Activity effects are already cleaned up. Its later removal
        // will not run this cleanup again, so observe only the retired DOM.
        const Observer=root.ownerDocument?.defaultView?.MutationObserver;
        if(this.context&&Observer){
          this.removalObserver?.disconnect();
          this.removalObserver=new Observer(()=>{if(!this.active&&this.generation===retired&&!root.isConnected)this.close();});
          this.removalObserver.observe(root.ownerDocument.documentElement,{childList:true,subtree:true});
        }
      });
    };
  }

  register(media:HTMLMediaElement,url:string,callbacks:Callbacks):TimelineAudioLease {
    const entry:Entry={media,url,callbacks,alive:true,playGeneration:0,pending:false};
    const old=this.entries.get(media);if(old)this.release(old);
    this.entries.set(media,entry);
    return{sync:frame=>this.sync(entry,frame),release:()=>this.release(entry),fail:message=>{if(this.owns(entry)){this.pause();callbacks.onBlocked(message);}}};
  }

  async start(anticipatedSources:readonly string[]=[]):Promise<boolean> {
    if(!this.isCurrent())return false;
    this.intent=true;const generation=++this.playbackGeneration;
    const eligible=anticipatedSources.some(url=>canAmplifyTimelineSource(url,this.options.origin))||[...this.entries.values()].some(entry=>canAmplifyTimelineSource(entry.url,this.options.origin));
    if(!eligible||this.nativeReason)return true;
    if(!this.context){
      try {
        this.context=this.options.createContext?.()??new AudioContext();
        this.master=this.context.createGain();this.master.gain.value=0;
      } catch {
        this.nativeReason='此浏览器的放大预览不可用，当前仅原生预览0–1音量；导出仍保留片段原增益。';
        return true;
      }
    }
    const context=this.context;
    if(context.state==='closed')throw new Error('预览音频已关闭，请关闭并重新打开时间线；没有更改片段增益。');
    try {
      // Called synchronously from the timeline's own click/shortcut, before
      // the first await; no global autoplay override is required.
      await context.resume();
      if(!this.isCurrent()||!this.intent||generation!==this.playbackGeneration)return false;
      if(context.state!=='running')throw new Error('浏览器尚未允许预览声音，请再点播放。');
      if(!this.masterConnected){this.master!.connect(context.destination);this.masterConnected=true;}
      for(const entry of this.entries.values())if(canAmplifyTimelineSource(entry.url,this.options.origin))this.connect(entry);
      this.master!.gain.setValueAtTime(1,context.currentTime);
      return true;
    } catch(error){
      if(!this.isCurrent()||generation!==this.playbackGeneration)return false;
      this.pause();throw error;
    }
  }

  pause(){
    this.intent=false;++this.playbackGeneration;
    if(this.context&&this.master)this.master.gain.setValueAtTime(0,this.context.currentTime);
    for(const entry of this.entries.values()){entry.frame=entry.frame?{...entry.frame,playing:false}:undefined;++entry.playGeneration;entry.pending=false;entry.media.pause();}
    if(this.context&&this.context.state!=='closed')void this.context.suspend().catch(()=>{});
  }

  private owns(entry:Entry){return entry.alive&&this.entries.get(entry.media)===entry&&this.isCurrent()&&entry.media.isConnected;}
  private connect(entry:Entry){
    if(!this.owns(entry)||!this.context||!this.master)return;
    let nodes=this.nodes.get(entry.media);
    if(!nodes){
      if(this.rejected.has(entry.media))throw new Error('此媒体的放大预览连接不可用，请关闭并重新打开时间线。');
      const gain=this.context.createGain();gain.gain.value=0;
      try{nodes={source:this.context.createMediaElementSource(entry.media),gain,connected:false};this.nodes.set(entry.media,nodes);}
      catch(error){this.rejected.add(entry.media);gain.disconnect();throw error;}
    }
    if(!nodes.connected){nodes.source.connect(nodes.gain);nodes.gain.connect(this.master);nodes.connected=true;}
    entry.media.volume=1;
    nodes.gain.gain.setValueAtTime(entry.frame?.gain??0,this.context.currentTime);
  }
  private disconnect(media:HTMLMediaElement){const nodes=this.nodes.get(media);if(nodes?.connected){nodes.source.disconnect();nodes.gain.disconnect();nodes.connected=false;}}
  private limit(entry:Entry,message:string|null){if(entry.lastLimit!==message){entry.lastLimit=message;entry.callbacks.onLimit(message);}}
  private sync(entry:Entry,frame:PreviewFrame){
    if(!entry.alive||this.entries.get(entry.media)!==entry)return;
    entry.frame=frame;
    if(!this.owns(entry)){entry.media.pause();return;}
    const media=entry.media;
    try {
      if(media.playbackRate!==frame.speed)media.playbackRate=frame.speed;
      if(media.readyState>0&&Math.abs(media.currentTime-frame.seconds)>.18)media.currentTime=frame.seconds;
      const eligible=canAmplifyTimelineSource(entry.url,this.options.origin);
      if(this.context?.state==='running'&&this.intent&&eligible)this.connect(entry);
      const nodes=this.nodes.get(media);
      if(nodes){media.volume=1;nodes.gain.gain.setValueAtTime(frame.gain,this.context!.currentTime);this.limit(entry,null);}
      else {
        media.volume=Math.max(0,Math.min(1,frame.gain));
        this.limit(entry,frame.sourceVolume>1?(this.nativeReason||(eligible?'点击播放后启用0–4增益预览；片段原增益没有改变。':'此来源仅支持原生0–1音量预览，超过1的增益暂不能预览；导出仍保留片段原增益。')):null);
      }
      if(!frame.playing||!this.intent){++entry.playGeneration;entry.pending=false;media.pause();return;}
      if(media.paused&&!entry.pending){
        const generation=++entry.playGeneration;entry.pending=true;
        void media.play().then(()=>{
          const current=this.entries.get(media);
          if(current!==entry){if(!current)media.pause();return;}
          if(generation!==entry.playGeneration){if(!entry.frame?.playing||!this.intent)media.pause();return;}
          entry.pending=false;if(!this.owns(entry)||!entry.frame?.playing||!this.intent)media.pause();
        }).catch(error=>{
          if(generation!==entry.playGeneration||!this.owns(entry))return;
          entry.pending=false;
          if(error instanceof DOMException&&error.name==='AbortError')return;
          this.pause();entry.callbacks.onBlocked('媒体暂时不能播放，请检查文件或浏览器声音权限后再点播放。');
        });
      }
    } catch {if(this.owns(entry)){this.pause();entry.callbacks.onBlocked('该媒体的预览音频暂不可用，请关闭后重新打开时间线；原增益没有改变。');}}
  }
  private release(entry:Entry){
    entry.alive=false;++entry.playGeneration;
    if(this.entries.get(entry.media)!==entry)return;
    entry.media.pause();this.disconnect(entry.media);this.entries.delete(entry.media);
    if(this.isCurrent())entry.callbacks.onLimit(null);
  }
  private close(){
    if(this.closed)return;this.closed=true;this.pause();
    this.removalObserver?.disconnect();this.removalObserver=undefined;
    for(const entry of this.entries.values()){entry.alive=false;this.disconnect(entry.media);}
    this.entries.clear();this.master?.disconnect();this.masterConnected=false;
    if(this.context&&this.context.state!=='closed')void this.context.close().catch(()=>{});
  }
}
