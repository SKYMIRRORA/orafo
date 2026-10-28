import type {DirectorEnvironment} from './director-imports';
import type {DrawCamera} from './director-stage';
export const DIRECTOR_ENVIRONMENT_READY='orafo:director-environment-ready';
type Entry={image:HTMLImageElement;pixels:ImageData|null;failed:boolean;ready:Promise<void>};
const cache=new Map<string,Entry>();
function entryFor(environment:DirectorEnvironment){
 let entry=cache.get(environment.dataUrl);if(entry)return entry;
 const image=new Image();let done!:()=>void;const ready=new Promise<void>(resolve=>{done=resolve});entry={image,pixels:null,failed:false,ready};const value=entry;cache.set(environment.dataUrl,entry);while(cache.size>8)cache.delete(cache.keys().next().value!);
 image.onload=()=>{try{if(image.naturalWidth>1024||image.naturalHeight>512||Math.abs(image.naturalWidth/image.naturalHeight-2)>0.02)throw new Error('invalid environment');const canvas=document.createElement('canvas');canvas.width=image.naturalWidth;canvas.height=image.naturalHeight;const context=canvas.getContext('2d',{willReadFrequently:true});if(!context)throw new Error('no canvas');context.drawImage(image,0,0);value.pixels=context.getImageData(0,0,canvas.width,canvas.height)}catch{value.failed=true}done();window.dispatchEvent(new Event(DIRECTOR_ENVIRONMENT_READY))};image.onerror=()=>{value.failed=true;done();window.dispatchEvent(new Event(DIRECTOR_ENVIRONMENT_READY))};image.src=environment.dataUrl;return value;
}
/** Export must wait for the actual embedded pixels, including immediately after reload. */
export async function prepareDirectorEnvironment(environment:DirectorEnvironment){const value=entryFor(environment);await value.ready;if(value.failed||!value.pixels)throw new Error('全景背景没有完整读出，请重新导入原图后再导出');cache.set(environment.dataUrl,value);while(cache.size>8)cache.delete(cache.keys().next().value!);}
/** Sample equirectangular pixels using the actual camera ray, including pitch and yaw. */
export function drawDirectorEnvironment(ctx:CanvasRenderingContext2D,environment:DirectorEnvironment,camera:DrawCamera,frame:{x:number;y:number;width:number;height:number}){
 const entry=entryFor(environment);if(!entry.pixels)return false;const source=entry.pixels;
 const width=Math.min(512,Math.max(1,Math.ceil(frame.width/2))),height=Math.min(384,Math.max(1,Math.ceil(frame.height/2)));const canvas=document.createElement('canvas');canvas.width=width;canvas.height=height;const out=canvas.getContext('2d');if(!out)return false;const result=out.createImageData(width,height);
 let fx=camera.target.x-camera.eye.x,fy=camera.target.y-camera.eye.y,fz=camera.target.z-camera.eye.z;const distance=Math.hypot(fx,fy,fz)||1;fx/=distance;fy/=distance;fz/=distance;
 let rx=-fz,rz=fx;const rightLength=Math.hypot(rx,rz)||1;rx/=rightLength;rz/=rightLength;const ux=-fy*rz,uy=fx*rz-fz*rx,uz=fy*rx;const tangent=Math.tan(camera.fov*Math.PI/360),aspect=frame.width/Math.max(1,frame.height),yaw=environment.yaw*Math.PI/180;
 for(let y=0;y<height;y++){const dy=(1-2*(y+0.5)/height)*tangent;for(let x=0;x<width;x++){const dx=(2*(x+0.5)/width-1)*tangent*aspect;const a=fx+rx*dx+ux*dy,b=fy+uy*dy,c=fz+rz*dx+uz*dy;const length=Math.hypot(a,b,c)||1;let u=(Math.atan2(a,c)+yaw)/(2*Math.PI)+0.5;u-=Math.floor(u);const v=Math.max(0,Math.min(0.999999,0.5-Math.asin(Math.max(-1,Math.min(1,b/length)))/Math.PI));const i=(Math.floor(v*source.height)*source.width+Math.floor(u*source.width))*4,j=(y*width+x)*4;result.data[j]=source.data[i];result.data[j+1]=source.data[i+1];result.data[j+2]=source.data[i+2];result.data[j+3]=255;}}
 out.putImageData(result,0,0);ctx.drawImage(canvas,frame.x,frame.y,frame.width,frame.height);return true;
}
