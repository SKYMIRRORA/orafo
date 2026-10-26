import { describe, expect, it, vi } from 'vitest';
import { canAmplifyTimelineSource, timelinePreviewFrame, TimelineAudioPreview } from './timeline-audio-preview';
import type { TimelineClip } from './timeline';

const url='blob:https://orafo.test/tone';
const frame={gain:4,sourceVolume:4,seconds:3,speed:1,playing:true};
const flush=async()=>{await Promise.resolve();await Promise.resolve();};
function setup(){
  const root={isConnected:true};let current=true;
  const node=()=>({connect:vi.fn(),disconnect:vi.fn(),gain:{value:0,setValueAtTime:vi.fn()}});
  const context={state:'suspended',currentTime:0,destination:{},createGain:vi.fn(node),createMediaElementSource:vi.fn(node),resume:vi.fn(async()=>{context.state='running';}),suspend:vi.fn(async()=>{context.state='suspended';}),close:vi.fn(async()=>{context.state='closed';})};
  const factory=vi.fn(()=>context as unknown as AudioContext);
  const mixer=new TimelineAudioPreview({origin:'https://orafo.test',createContext:factory,isCurrent:()=>current});
  const bind=()=>mixer.bind(root as HTMLElement);
  const media=()=>{const m={isConnected:true,readyState:4,currentTime:0,volume:1,playbackRate:1,paused:true,pause:vi.fn(()=>{m.paused=true;}),play:vi.fn(async()=>{m.paused=false;})};return m;};
  const callbacks=()=>({onBlocked:vi.fn(),onLimit:vi.fn()});
  return{root,mixer,context,factory,media,callbacks,bind,setCurrent:(value:boolean)=>{current=value;}};
}
describe('timeline preview source and effective gain',()=>{
  it('preserves 0–4, fade factors, mute and source/rate seek without changing the clip',()=>{
    const clip={startTick:1000,durationTick:8000,sourceInTick:2000,volume:4,playbackRate:{numerator:2,denominator:1},audioFades:{fadeInTick:2000,fadeOutTick:2000}} as TimelineClip;
    expect(timelinePreviewFrame(clip,2000,true)).toEqual({...frame,gain:2,seconds:4,speed:2});
    expect(timelinePreviewFrame(clip,8000,true).gain).toBe(2);
    expect(timelinePreviewFrame(clip,4000,true,true).gain).toBe(0);
    expect(clip.volume).toBe(4);
    for(const patch of [{volume:5},{volume:NaN},{timebase:24},{playbackRate:{numerator:1,denominator:0}}])expect(()=>timelinePreviewFrame({...clip,...patch},2000,true)).toThrow();
  });
  it('reroutes only same-origin project asset streams and blobs, never arbitrary/CORS URLs',()=>{
    const asset='/api/v1/assets/11111111-1111-4111-8111-111111111111/file';
    for(const value of [url,asset,`https://orafo.test${asset}`])expect(canAmplifyTimelineSource(value,'https://orafo.test')).toBe(true);
    for(const value of ['https://other.test'+asset,'blob:https://other.test/tone','data:audio/wav;base64,AA','/uploaded.wav',asset+'?redirect=1',asset+'#x','https://u:p@orafo.test'+asset])expect(canAmplifyTimelineSource(value,'https://orafo.test')).toBe(false);
  });
});
describe('timeline audio lifetime and async ownership',()=>{
  it('closes a hidden context on later DOM removal and retires the observer on show',async()=>{
    const s=setup();let removed!:()=>void;
    const disconnect=vi.fn(),observe=vi.fn();
    const Observer=class{constructor(callback:()=>void){removed=callback;}disconnect=disconnect;observe=observe;};
    Object.assign(s.root,{ownerDocument:{defaultView:{MutationObserver:Observer},documentElement:{}}});
    let cleanup=s.bind();const media=s.media();s.mixer.register(media as unknown as HTMLMediaElement,url,s.callbacks());await s.mixer.start();
    cleanup();await flush();expect(observe).toHaveBeenCalledTimes(1);expect(s.context.close).not.toHaveBeenCalled();
    cleanup=s.bind();expect(disconnect).toHaveBeenCalledTimes(1);removed();expect(s.context.close).not.toHaveBeenCalled();
    cleanup();await flush();expect(observe).toHaveBeenCalledTimes(2);s.root.isConnected=false;removed();
    expect(s.context.close).toHaveBeenCalledTimes(1);expect(disconnect).toHaveBeenCalledTimes(2);
  });
  it('shares one context, keeps one source per retained element through replay/hide, closes only removal',async()=>{
    const s=setup(),a=s.media(),b=s.media();let cleanup=s.bind();let lease=s.mixer.register(a as unknown as HTMLMediaElement,url,s.callbacks());const second=s.mixer.register(b as unknown as HTMLMediaElement,url,s.callbacks());
    await s.mixer.start();lease.sync(frame);second.sync(frame);expect(s.factory).toHaveBeenCalledTimes(1);expect(s.context.createMediaElementSource).toHaveBeenCalledTimes(2);expect(a.volume).toBe(1);
    cleanup();lease.release();second.release();await flush();expect(s.context.close).not.toHaveBeenCalled();expect(a.paused).toBe(true);
    cleanup=s.bind();lease=s.mixer.register(a as unknown as HTMLMediaElement,url,s.callbacks());await s.mixer.start();lease.sync(frame);expect(s.context.createMediaElementSource).toHaveBeenCalledTimes(2);
    s.root.isConnected=false;cleanup();lease.release();await flush();expect(s.context.close).toHaveBeenCalledTimes(1);expect(await s.mixer.start()).toBe(false);
  });
  it('new bind wins stale cleanup and cancelled resume cannot start a new scope',async()=>{
    const s=setup(),old=s.bind();s.bind();old();expect(s.mixer.isCurrent()).toBe(true);
    let resume!:()=>void;s.context.resume.mockImplementationOnce(()=>new Promise<void>(resolve=>{resume=()=>{s.context.state='running';resolve();};}));
    const started=s.mixer.start([url]);s.mixer.pause();s.setCurrent(false);resume();expect(await started).toBe(false);expect(s.context.createMediaElementSource).not.toHaveBeenCalled();
  });
  it('late play resolution/rejection from a released lease cannot pause or notify its replacement',async()=>{
    for(const reject of [false,true]){
      const s=setup();s.bind();const media=s.media(),oldCallbacks=s.callbacks();let finish!:(value?:unknown)=>void;
      media.play.mockImplementationOnce(()=>new Promise<void>((resolve,rejected)=>{finish=reject?rejected:()=>resolve();}));
      const old=s.mixer.register(media as unknown as HTMLMediaElement,url,oldCallbacks);await s.mixer.start();old.sync(frame);old.release();
      const nextCallbacks=s.callbacks(),next=s.mixer.register(media as unknown as HTMLMediaElement,url,nextCallbacks);next.sync(frame);await flush();expect(media.paused).toBe(false);
      const pauses=media.pause.mock.calls.length;finish(new Error('old play'));await flush();expect(media.pause).toHaveBeenCalledTimes(pauses);expect(nextCallbacks.onBlocked).not.toHaveBeenCalled();expect(oldCallbacks.onBlocked).not.toHaveBeenCalled();
    }
  });
  it('pause, revoked owner and abort stop playback and a late play cannot revive it',async()=>{
    const s=setup(),controller=new AbortController();s.mixer.bind(s.root as HTMLElement,controller.signal);const media=s.media();let finish!:()=>void;media.play.mockImplementationOnce(()=>new Promise<void>(resolve=>{finish=resolve;}));
    const lease=s.mixer.register(media as unknown as HTMLMediaElement,url,s.callbacks());await s.mixer.start();lease.sync(frame);controller.abort();finish();await flush();expect(media.paused).toBe(true);expect(await s.mixer.start()).toBe(false);
    s.setCurrent(false);lease.sync(frame);expect(media.paused).toBe(true);expect(await s.mixer.start()).toBe(false);
  });
  it('native opaque source stays audible through native playback with an explicit limit, no context',async()=>{
    const s=setup();s.bind();const media=s.media(),callbacks=s.callbacks(),lease=s.mixer.register(media as unknown as HTMLMediaElement,'https://other.test/sound.wav',callbacks);
    await s.mixer.start();lease.sync(frame);await flush();expect(s.factory).not.toHaveBeenCalled();expect(media.volume).toBe(1);expect(media.paused).toBe(false);expect(callbacks.onLimit).toHaveBeenCalledWith(expect.stringContaining('0–1'));
  });
  it('a supported paused source awaits its own play gesture and does not claim it is unsupported',()=>{
    const s=setup();s.bind();const callbacks=s.callbacks(),lease=s.mixer.register(s.media() as unknown as HTMLMediaElement,url,callbacks);lease.sync({...frame,playing:false});expect(s.factory).not.toHaveBeenCalled();expect(callbacks.onLimit).toHaveBeenCalledWith(expect.stringContaining('点击播放后启用0–4'));
  });
  it('never calls createMediaElementSource twice after that element failed',async()=>{
    const s=setup();s.bind();s.context.createMediaElementSource.mockImplementation(()=>{throw Error('already used');});s.mixer.register(s.media() as unknown as HTMLMediaElement,url,s.callbacks());
    await expect(s.mixer.start()).rejects.toThrow();await expect(s.mixer.start()).rejects.toThrow();expect(s.context.createMediaElementSource).toHaveBeenCalledTimes(1);
  });
});
