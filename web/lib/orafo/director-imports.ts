import type {Vec3} from './director-stage';
export type DirectorMesh={schemaVersion:1;sourceName:string;sourceSha256?:string;vertices:Vec3[];faces:[number,number,number][]};
export type DirectorEnvironment={dataUrl:string;name:string;width:number;height:number;yaw:number};
export const DIRECTOR_MODEL_LIMITS={bytes:1024*1024,vertices:1500,faces:2000};
const finite=(n:unknown)=>typeof n==='number'&&Number.isFinite(n);
export function parseDirectorMesh(value:unknown):DirectorMesh|null{
 if(!value||typeof value!=='object')return null;const v=value as DirectorMesh;
 if(v.schemaVersion!==1||typeof v.sourceName!=='string'||v.sourceName.length>160||v.sourceSha256!==undefined&&!/^[a-f0-9]{64}$/.test(v.sourceSha256)||!Array.isArray(v.vertices)||v.vertices.length<3||v.vertices.length>DIRECTOR_MODEL_LIMITS.vertices||!Array.isArray(v.faces)||!v.faces.length||v.faces.length>DIRECTOR_MODEL_LIMITS.faces)return null;
 if(v.vertices.some(p=>!p||![p.x,p.y,p.z].every(n=>finite(n)&&Math.abs(n)<=2))||v.faces.some(face=>!Array.isArray(face)||face.length!==3||face.some(n=>!Number.isSafeInteger(n)||n<0||n>=v.vertices.length)))return null;
 return {schemaVersion:1,sourceName:v.sourceName,sourceSha256:v.sourceSha256,vertices:v.vertices.map(p=>({x:p.x,y:p.y,z:p.z})),faces:v.faces.map(f=>[f[0],f[1],f[2]])};
}
/** A bounded, geometry-only OBJ reader. No material, URL or executable content is loaded. */
export function importDirectorOBJ(raw:string,name:string):DirectorMesh{
 if(new TextEncoder().encode(raw).length>DIRECTOR_MODEL_LIMITS.bytes)throw new Error('OBJ文件上限为1 MiB');
 const vertices:Vec3[]=[],faces:[number,number,number][]=[];const lines=raw.split(/\r?\n/);if(lines.length>40000)throw new Error('OBJ行数过多');
 for(const line of lines){const bits=line.replace(/#.*$/,'').trim().split(/\s+/);if(bits[0]==='v'){
  if(bits.length<4||bits.length>5)throw new Error('OBJ顶点格式无效');const [x,y,z,w=1]=bits.slice(1).map(Number);if(![x,y,z,w].every(Number.isFinite)||w===0||Math.max(Math.abs(x/w),Math.abs(y/w),Math.abs(z/w))>1e6)throw new Error('OBJ坐标无效或过大');vertices.push({x:x/w,y:y/w,z:z/w});if(vertices.length>DIRECTOR_MODEL_LIMITS.vertices)throw new Error('最多导入1500个顶点，请先简化模型');
 }else if(bits[0]==='f'){
  if(bits.length<4||bits.length>9)throw new Error('只支持3至8边的OBJ面');const indexes=bits.slice(1).map(value=>{const index=value.split('/')[0];if(!/^-?[1-9]\d*$/.test(index))throw new Error('OBJ面索引无效');const n=Number(index);const resolved=n<0?vertices.length+n:n-1;if(!Number.isSafeInteger(resolved)||resolved<0||resolved>=vertices.length)throw new Error('OBJ面引用了未定义顶点');return resolved});
  for(let i=1;i<indexes.length-1;i++)faces.push([indexes[0],indexes[i],indexes[i+1]]);if(faces.length>DIRECTOR_MODEL_LIMITS.faces)throw new Error('最多导入2000个三角面，请先简化模型');
 }}
 if(vertices.length<3||!faces.length)throw new Error('没有读到有效的OBJ几何体');const min={x:Infinity,y:Infinity,z:Infinity},max={x:-Infinity,y:-Infinity,z:-Infinity};for(const p of vertices)for(const axis of ['x','y','z'] as const){min[axis]=Math.min(min[axis],p[axis]);max[axis]=Math.max(max[axis],p[axis])}const extent=Math.max(max.x-min.x,max.y-min.y,max.z-min.z);if(extent<1e-8)throw new Error('模型尺寸为零');const k=2/extent;const normalized=vertices.map(p=>({x:(p.x-(min.x+max.x)/2)*k,y:(p.y-(min.y+max.y)/2)*k,z:(p.z-(min.z+max.z)/2)*k}));
 return {schemaVersion:1,sourceName:name.slice(0,160),vertices:normalized,faces};
}
export function parseDirectorEnvironment(value:unknown):DirectorEnvironment|null{
 if(!value||typeof value!=='object')return null;const v=value as DirectorEnvironment;
 if(typeof v.dataUrl!=='string'||v.dataUrl.length>300000||!/^data:image\/jpeg;base64,[A-Za-z0-9+/]+=*$/.test(v.dataUrl)||typeof v.name!=='string'||v.name.length>160||!Number.isSafeInteger(v.width)||!Number.isSafeInteger(v.height)||v.width<2||v.width>1024||v.height<1||v.height>512||Math.abs(v.width/v.height-2)>0.02||!finite(v.yaw)||Math.abs(v.yaw)>360)return null;
 return {dataUrl:v.dataUrl,name:v.name,width:v.width,height:v.height,yaw:v.yaw};
}
export async function importDirectorPanorama(file:File):Promise<DirectorEnvironment>{
 if(!['image/jpeg','image/png','image/webp'].includes(file.type)||file.size>16*1024*1024)throw new Error('全景图支持16 MiB内的JPEG、PNG或WebP');
 const image=await createImageBitmap(file);try{if(image.width*image.height>32_000_000||Math.abs(image.width/image.height-2)>0.02)throw new Error('请选择2:1等距柱状全景图，最大3200万像素');const canvas=document.createElement('canvas');canvas.width=1024;canvas.height=512;const ctx=canvas.getContext('2d');if(!ctx)throw new Error('当前浏览器无法处理全景图');ctx.drawImage(image,0,0,1024,512);let dataUrl=canvas.toDataURL('image/jpeg',0.7);if(dataUrl.length>300000)dataUrl=canvas.toDataURL('image/jpeg',0.4);const out=parseDirectorEnvironment({dataUrl,name:file.name.slice(0,160),width:1024,height:512,yaw:0});if(!out)throw new Error('全景背景压缩后仍超过本机保存上限，请简化图片');return out}finally{image.close()}
}
