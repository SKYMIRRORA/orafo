import { Activity, StrictMode, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { FilmTimeline } from '../../web/components/timeline/film-timeline';
import type { FilmTimelineView,TimelineClip } from '../../web/lib/orafo/timeline';
import type { TimelineLocationRequest } from '../../web/lib/orafo/timeline-location';

function wave(frequency:number) {
  const count=48000*30,buffer=new ArrayBuffer(44+count*2),view=new DataView(buffer),word=(offset:number,value:string)=>{for(let i=0;i<value.length;i++)view.setUint8(offset+i,value.charCodeAt(i));};
  word(0,'RIFF');view.setUint32(4,36+count*2,true);word(8,'WAVE');word(12,'fmt ');view.setUint32(16,16,true);view.setUint16(20,1,true);view.setUint16(22,1,true);view.setUint32(24,48000,true);view.setUint32(28,96000,true);view.setUint16(32,2,true);view.setUint16(34,16,true);word(36,'data');view.setUint32(40,count*2,true);
  for(let i=0;i<count;i++)view.setInt16(44+i*2,Math.round(Math.sin(2*Math.PI*frequency*i/48000)*32767*.005),true);
  return URL.createObjectURL(new Blob([buffer],{type:'audio/wav'}));
}
const tones=[wave(480),wave(960)];
const mode=new URLSearchParams(location.search).get('source');
const fixtureURL=mode==='external'?'http://127.0.0.1:5325/tone.wav':mode==='asset'?'/api/v1/assets/77777777-7777-4777-8777-777777777777/file':mode==='video'?'/api/v1/assets/88888888-8888-4888-8888-888888888888/file':null;
window.addEventListener('pagehide',()=>tones.forEach(url=>URL.revokeObjectURL(url)),{once:true});
function Fixture(){
  useLayoutEffect(()=>{const target=window as unknown as {fixtureLifetimes?:{mounts:number;cleanups:number}};const counts=target.fixtureLifetimes??={mounts:0,cleanups:0};counts.mounts++;return()=>{counts.cleanups++;};},[]);
  const [gain,setGain]=useState(1),[muted,setMuted]=useState(false),[fade,setFade]=useState(false),[multi,setMulti]=useState(false),[shown,setShown]=useState(true),[mounted,setMounted]=useState(true),[scope,setScope]=useState('A'),[source,setSource]=useState(0);
  const api=useRef<{toggle:()=>void;seek:(delta:number)=>void}|null>(null);
  const [locationRequest,setLocationRequest]=useState<TimelineLocationRequest|null>(null);
  const owner=useMemo(()=>new AbortController(),[scope]);
  const data=useMemo<FilmTimelineView>(()=>{
    const clip:TimelineClip={id:'11111111-1111-4111-8111-111111111111',entityId:'22222222-2222-4222-8222-222222222222',takeId:'33333333-3333-4333-8333-333333333333',trackId:'audio-one',kind:'media',revision:1,trackRevision:1,timebase:1000,startTick:0,durationTick:20000,sourceInTick:0,volume:gain,...(fade?{audioFades:{fadeInTick:5000,fadeOutTick:5000}}:{})};
    return {picture:mode==='video'?[clip]:[],narration:[...(mode==='video'?[]:[clip]),...(multi?[{...clip,id:'44444444-4444-4444-8444-444444444444',takeId:'55555555-5555-4555-8555-555555555555',trackId:'audio-two',volume:1}]:[])],captions:[],durationTick:20000,titles:{[clip.entityId]:'合成低幅音'},shots:[],tracks:[{id:'audio-one',kind:'audio',name:'低幅音一',muted},{id:'audio-two',kind:'audio',name:'低幅音二',muted:false}],materials:[],media:[],sources:{[clip.takeId!]:{url:fixtureURL??tones[source],mimeType:mode==='video'?'video/mp4':'audio/wav'},'55555555-5555-4555-8555-555555555555':{url:tones[1],mimeType:'audio/wav'}}};
  },[gain,muted,fade,multi,source]);
  return <main><h1>Fixed synthetic timeline media test</h1><div className="fixture-controls">{[1,2,4].map(value=><button key={value} onClick={()=>setGain(value)}>Gain {value}</button>)}<button onClick={()=>setMuted(value=>!value)}>Toggle mute</button><button onClick={()=>setFade(value=>!value)}>Toggle fades</button><button onClick={()=>setMulti(value=>!value)}>Toggle second track</button><button onClick={()=>setShown(value=>!value)}>Toggle Activity</button><button onClick={()=>setMounted(value=>!value)}>Toggle mount</button><button onClick={()=>setScope(value=>value==='A'?'B':'A')}>Switch scope</button><button onClick={()=>setSource(value=>1-value)}>Switch source URL</button><button onClick={()=>owner.abort()}>Abort owner</button><button onClick={()=>setLocationRequest({requestId:crypto.randomUUID(),usageId:'11111111-1111-4111-8111-111111111111',takeId:'33333333-3333-4333-8333-333333333333',revision:1})}>Locate source usage</button><output data-testid="fixture-gain">{gain}</output><output data-testid="fixture-scope">{scope}</output></div><Activity mode={shown?'visible':'hidden'}><div data-fixture-owner={scope}>{mounted&&<FilmTimeline key={scope} lifetimeSignal={owner.signal} locationRequest={locationRequest} view={data} apiRef={api} busy={false} readOnly onClose={()=>setMounted(false)} onEdit={async()=>{throw Error('No commands allowed in this fixture');}} onShot={()=>{}}/>}</div></Activity></main>;
}
createRoot(document.getElementById('root')!).render(<StrictMode><Fixture/></StrictMode>);
const style=document.createElement('style');style.textContent='body{margin:0;background:#111;color:#eee;font:14px system-ui}main{padding:16px}.fixture-controls{display:flex;flex-wrap:wrap;gap:8px;margin-bottom:24px}[data-fixture-owner]{padding-top:300px}button{min-height:40px}.film-timeline{position:relative;min-height:420px;height:auto}';document.head.append(style);
