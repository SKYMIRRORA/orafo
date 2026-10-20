import {validateClipVisual, type ClipVisual} from './clipVisual';

/** Per-usage linear motion. The only start endpoint is visual.position/scaleBP. */
export interface PictureMotion {
  version: 1;
  timebase: 1000;
  interpolation: 'linear-bp-v1';
  basisDurationTick: number;
  offsetTick: number;
  end: {position: {xBP: number; yBP: number}; scaleBP: number};
}
export interface MotionWindow {startTick: number; durationTick: number}
export interface PictureGeometry {
  crop: {x: number; y: number; width: number; height: number};
  scaled: {width: number; height: number};
  overlay: {x: number; y: number};
}
const MAX_TICK=3_600_000;
function exact(value: unknown, keys: string[]): Record<string, unknown> {
  if (!value || typeof value!=='object' || Array.isArray(value) || Object.keys(value).length!==keys.length || keys.some(k=>!Object.hasOwn(value,k))) throw new Error('图片运动缺少字段或包含未支持的字段。');
  return value as Record<string,unknown>;
}
function integer(value: unknown, min: number, max: number, label: string): asserts value is number {
  if(typeof value!=='number'||!Number.isSafeInteger(value)||value<min||value>max) throw new Error(label);
}
function explicitVisual(value: unknown): ClipVisual {
  const v=validateClipVisual(value);
  if(!v) throw new Error('图片运动需要明确的画面图层设置。');
  return v;
}
export function validatePictureMotion(value: unknown, visual: ClipVisual|null, durationTick: number): PictureMotion|null {
  integer(durationTick,1,MAX_TICK,'片段长度须为有效的整数毫秒。');
  validateClipVisual(visual);
  if(value===null) return null;
  explicitVisual(visual);
  const m=exact(value,['version','timebase','interpolation','basisDurationTick','offsetTick','end']);
  if(m.version!==1||m.timebase!==1000||m.interpolation!=='linear-bp-v1') throw new Error('图片运动版本或插值方式不受支持。');
  integer(m.basisDurationTick,1,MAX_TICK,'原运动长度须为1毫秒至1小时。');
  integer(m.offsetTick,0,MAX_TICK,'运动窗口偏移须为非负整数毫秒。');
  if(m.offsetTick+durationTick>m.basisDurationTick) throw new Error('片段超出原运动窗口，请先重新定义两端。');
  const end=exact(m.end,['position','scaleBP']);
  const position=exact(end.position,['xBP','yBP']);
  integer(position.xBP,-10000,10000,'终点水平偏移须在−100–100%。');
  integer(position.yBP,-10000,10000,'终点垂直偏移须在−100–100%。');
  integer(end.scaleBP,2500,40000,'终点缩放须在25–400%。');
  return structuredClone(value) as PictureMotion;
}
/** Floor division, including negative numerators. JS BigInt division alone truncates. */
function floorDiv(n: bigint,d: bigint): bigint {const q=n/d;return n%d<0n?q-1n:q;}
function halfUp(n: bigint,d: bigint): number {return Number(floorDiv(2n*n+d,2n*d));}
function interpolate(a: number,b: number,q: number,d: number): number {
  return halfUp(BigInt(a)*BigInt(d-q)+BigInt(b)*BigInt(q),BigInt(d));
}
/** Includes the design endpoint for editing; rendered samples use the half-open window below. */
export function pictureMotionAt(visual: ClipVisual,motion: PictureMotion,localTick: number,durationTick: number): ClipVisual {
  const v=explicitVisual(visual),m=validatePictureMotion(motion,v,durationTick)!;
  integer(localTick,0,durationTick,'运动位置超出当前片段。');
  const q=m.offsetTick+localTick,d=m.basisDurationTick;
  return {...v,position:{xBP:interpolate(v.position.xBP,m.end.position.xBP,q,d),yBP:interpolate(v.position.yBP,m.end.position.yBP,q,d)},scaleBP:interpolate(v.scaleBP,m.end.scaleBP,q,d)};
}
export function motionFrameRange(window: MotionWindow): {first: number; endExclusive: number; count: number} {
  integer(window.startTick,0,MAX_TICK,'片段开始须为有效整数毫秒。');
  integer(window.durationTick,1,MAX_TICK,'片段长度须为有效整数毫秒。');
  if(window.startTick+window.durationTick>MAX_TICK) throw new Error('节目超过1小时。');
  const first=Math.ceil(window.startTick/40),endExclusive=Math.ceil((window.startTick+window.durationTick)/40);
  return {first,endExclusive,count:endExclusive-first};
}
export function samplePictureMotion(visual: ClipVisual,motion: PictureMotion,window: MotionWindow,frame: number): ClipVisual|null {
  const range=motionFrameRange(window);
  validatePictureMotion(motion,visual,window.durationTick);
  integer(frame,0,MAX_TICK/40,'节目帧须为非负整数。');
  if(frame<range.first||frame>=range.endExclusive) return null;
  return pictureMotionAt(visual,motion,frame*40-window.startTick,window.durationTick);
}
export function trimPictureMotion(motion: PictureMotion,visual: ClipVisual,oldDurationTick: number,fromTick: number,toTick: number): PictureMotion {
  const m=validatePictureMotion(motion,visual,oldDurationTick)!;
  integer(fromTick,0,oldDurationTick-1,'修剪开始超出当前片段。');
  integer(toTick,fromTick+1,oldDurationTick,'修剪结束超出当前片段。');
  return {...m,offsetTick:m.offsetTick+fromTick};
}
/** Explicitly creates a new trajectory; quantized endpoints need not preserve every old sample. */
export function resetPictureMotionWindow(visual: ClipVisual,motion: PictureMotion,durationTick: number): {visual: ClipVisual; motion: PictureMotion} {
  const start=pictureMotionAt(visual,motion,0,durationTick),end=pictureMotionAt(visual,motion,durationTick,durationTick);
  return {visual:start,motion:{version:1,timebase:1000,interpolation:'linear-bp-v1',basisDurationTick:durationTick,offsetTick:0,end:{position:end.position,scaleBP:end.scaleBP}}};
}
/** Matches visual V1 integer geometry. This geometry is only a draft illustration, never saved-program proof. */
export function pictureGeometry(visual: ClipVisual,sourceWidth: number,sourceHeight: number,outputWidth: number,outputHeight: number): PictureGeometry {
  const v=explicitVisual(visual);
  for(const n of [sourceWidth,sourceHeight,outputWidth,outputHeight]) integer(n,1,16384,'画面尺寸须在1–16384像素。');
  const w=BigInt(sourceWidth),h=BigInt(sourceHeight),ow=BigInt(outputWidth),oh=BigInt(outputHeight);
  const x0=w*BigInt(v.crop.leftBP)/10000n,y0=h*BigInt(v.crop.topBP)/10000n;
  const x1=(w*BigInt(10000-v.crop.rightBP)+9999n)/10000n,y1=(h*BigInt(10000-v.crop.bottomBP)+9999n)/10000n;
  const cw=x1-x0,ch=y1-y0;
  const [fitN,fitD]=oh*cw<ow*ch?[oh,ch]:[ow,cw];
  const size=(n: bigint)=>Math.max(1,halfUp(n*fitN*BigInt(v.scaleBP),fitD*10000n));
  const sw=size(cw),sh=size(ch);
  const x=Number(floorDiv((ow-BigInt(sw))*10000n+2n*BigInt(v.position.xBP)*ow+10000n,20000n));
  const y=Number(floorDiv((oh-BigInt(sh))*10000n+2n*BigInt(v.position.yBP)*oh+10000n,20000n));
  return {crop:{x:Number(x0),y:Number(y0),width:Number(cw),height:Number(ch)},scaled:{width:sw,height:sh},overlay:{x,y}};
}
