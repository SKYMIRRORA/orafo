'use client';
import {useEffect,useRef,useState,type SyntheticEvent} from 'react';
import {MediaPlaybackCoverage,type MediaReviewPin,type MediaReview} from '@/lib/orafo/media-candidate-review';
import type {MediaRecheckObservation} from '@/lib/orafo/media-candidate-recheck-model';

const labels={not_reviewed:'未核对',observed:'本次我亲自看过 / 听过',inferred:'依据内容推断',uncertain:'仍不确定'};
const seconds=(n:number)=>(n/1000).toFixed(3);
type Props={label:string;source:MediaReviewPin;window:MediaReview['window'];value:MediaRecheckObservation;epoch:number;disabled:boolean;onChange:(v:MediaRecheckObservation)=>void};

/** Both comparison sides use the same recorder. Seeking, ended, reload and
 * previous declarations never fill this mount's missing playback events. */
export function MediaRecheckPlayer(props:Props){
 const ref=useRef(props);ref.current=props;
 const recorder=useRef(new MediaPlaybackCoverage(props.source.durationMs)),[live,setLive]=useState(()=>recorder.current.snapshot()),[error,setError]=useState('');
 const identity=`${props.source.assetId}:${props.source.sha256}:${props.epoch}`;
 useEffect(()=>{recorder.current=new MediaPlaybackCoverage(ref.current.source.durationMs);const playback=recorder.current.snapshot();setLive(playback);setError('');if(!ref.current.disabled)ref.current.onChange({...ref.current.value,playback});},[identity]);
 function publish(){const playback=recorder.current.snapshot();setLive(playback);if(!ref.current.disabled)ref.current.onChange({...ref.current.value,playback});}
 function event(media:HTMLMediaElement,kind:'load'|'start'|'sample'|'seek'|'pause'|'end'){
  const r=recorder.current;if(kind==='load')r.load();else if(kind==='start')r.start(media.currentTime,performance.now());else if(kind==='seek')r.seek();else{r.sample(media.currentTime,performance.now(),kind==='sample'?!media.paused:true,media.playbackRate);if(kind==='pause'||kind==='end')r.seek();if(kind==='end')r.ended=true;}publish();
 }
 const common={controls:true,preload:'metadata' as const,onLoadedData:(e:SyntheticEvent<HTMLMediaElement>)=>event(e.currentTarget,'load'),onPlaying:(e:SyntheticEvent<HTMLMediaElement>)=>event(e.currentTarget,'start'),onTimeUpdate:(e:SyntheticEvent<HTMLMediaElement>)=>event(e.currentTarget,'sample'),onSeeking:(e:SyntheticEvent<HTMLMediaElement>)=>event(e.currentTarget,'seek'),onSeeked:(e:SyntheticEvent<HTMLMediaElement>)=>{if(!e.currentTarget.paused)event(e.currentTarget,'start');},onPause:(e:SyntheticEvent<HTMLMediaElement>)=>event(e.currentTarget,'pause'),onEnded:(e:SyntheticEvent<HTMLMediaElement>)=>event(e.currentTarget,'end'),onError:()=>{recorder.current=new MediaPlaybackCoverage(ref.current.source.durationMs);publish();setError('原媒体未成功播放，未播放范围保持未核对。');}};
 const image=props.source.mimeType.startsWith('image/'),audio=props.source.mimeType.startsWith('audio/'),url=`/api/v1/assets/${props.source.assetId}/file`;
 return <section className="media-review-form" aria-label={props.label}><h4>{props.label}</h4><p>{props.window.kind==='still'?'固定图片':`固定核对范围 ${seconds(props.window.startTick)}–${seconds(props.window.endTick)} 秒`} · SHA {props.source.sha256.slice(0,12)}</p><div className="media-review-preview media-review-player" key={identity}>{image?<img src={url} alt={`${props.label}原图片`} onLoad={()=>{recorder.current.load();publish();}} onError={()=>{recorder.current=new MediaPlaybackCoverage(0);publish();setError('原图片没有成功载入，不能登记已查看。');}}/>:audio?<audio src={url} aria-label={`${props.label}播放器`} {...common}/>:<video src={url} aria-label={`${props.label}播放器`} playsInline {...common}/>}</div>
 <p className="media-review-events">{image?(live.loaded?'本次图片已载入。':'本次图片尚未载入。'):`本次连续播放事件 ${live.coverage.length?live.coverage.map(c=>`${seconds(c.startTick)}–${seconds(c.endTick)}秒`).join('，'):'尚无'}`}。事件和你的声明分别保存，程序不替你作画面、听感或品质判断。</p>
 {(['picture','sound']as const).map(kind=><label key={kind}>{kind==='picture'?'画面':'声音'}<select aria-label={`${props.label}${kind==='picture'?'画面':'声音'}状态`} disabled={props.disabled||image&&kind==='sound'||audio&&kind==='picture'} value={props.value[kind].state} onChange={e=>props.onChange({...props.value,[kind]:{state:e.target.value as MediaRecheckObservation['picture']['state'],text:e.target.value==='not_reviewed'?'':props.value[kind].text}})}>{Object.entries(labels).map(([key,label])=><option key={key} value={key}>{label}</option>)}</select><textarea aria-label={`${props.label}${kind==='picture'?'画面':'声音'}依据`} maxLength={2000} disabled={props.disabled||props.value[kind].state==='not_reviewed'} value={props.value[kind].text} onChange={e=>props.onChange({...props.value,[kind]:{...props.value[kind],text:e.target.value}})}/></label>)}{error&&<p role="alert">{error}</p>}</section>;
}
