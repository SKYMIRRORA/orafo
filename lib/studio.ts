export type Mode = 'agent' | 'video' | 'image' | 'audio';
export type Shot = { id: string; title: string; prompt: string; duration: number; movement: string; image: string; position?: { x: number; y: number } };
export type Project = { id: string; title: string; kind: Mode; style: string; ratio: string; prompt: string; cover: string; updatedAt: number; favorite: boolean; shots: Shot[] };
export type Asset = { id: string; name: string; image: string; category: string; uploaded?: boolean };
export const modeNames: Record<Mode,string> = {agent:'故事短片',video:'视频创作',image:'图像创作',audio:'声音设计'};
export const assetList: Asset[] = [
 {id:'ocean',name:'潮汐 · 海浪',image:'/images/ocean.jpg',category:'自然'},
 {id:'desert',name:'落日 · 沙海',image:'/images/desert.jpg',category:'自然'},
 {id:'forest',name:'秘境 · 森林',image:'/images/forest.jpg',category:'自然'},
 {id:'city',name:'未来 · 城市',image:'/images/city.jpg',category:'城市'},
 {id:'dreamscape',name:'梦境 · 雪原',image:'/images/dreamscape.jpg',category:'自然'},
 {id:'perfume',name:'浮光 · 香氛',image:'/images/perfume.jpg',category:'产品'},
];
export const ideas = [
 {id:'blue-hour',title:'驶向蓝色时刻',category:'film',label:'电影感',image:'/images/city.jpg',author:'NEON Studio',duration:'00:42',prompt:'雨后的未来城市，蓝色霓虹倒映在湿润街道上。一位独行者穿过光影，镜头缓慢推进，从城市全景切换到人物背影。冷蓝色电影质感。'},
 {id:'parallel',title:'在平行世界醒来',category:'fantasy',label:'奇思妙想',image:'/images/dreamscape.jpg',author:'空想放映室',duration:'00:36',prompt:'一个人醒来，发现世界变成了粉色与淡蓝色的雪原。云朵低低漂浮，远山像柔软的棉花。以超现实的视觉语言，讲述一场温柔的梦。'},
 {id:'undefined',title:'不被定义的颜色',category:'ad',label:'创意广告',image:'/images/perfume.jpg',author:'FORM / 形',duration:'00:15',prompt:'一支香水在暗色影棚中缓缓显现，琥珀色液体折射柔和光线。镜头围绕瓶身轻移，捕捉材质细节，以干净的特写结束。高级香氛品牌短片。'},
 {id:'nature',title:'自然的另一种表达',category:'anime',label:'动画世界',image:'/images/forest.jpg',author:'森屿动画',duration:'00:58',prompt:'把真实森林演绎为手绘动画。一封带着露水的信，随风穿过发光的苔藓与古树，最终来到住在树洞里的小精灵手中。温暖、细腻、充满想象。'},
 {id:'tides',title:'听见海的回声',category:'film',label:'电影感',image:'/images/ocean.jpg',author:'黑白叙事',duration:'00:32',prompt:'以黑白影像记录海浪，巨浪落下后细碎的泡沫铺满画面。从极远景过渡到水面特写，表现时间、孤独与平静。'},
 {id:'mars',title:'落日之后，还有宇宙',category:'fantasy',label:'奇思妙想',image:'/images/desert.jpg',author:'远方计划',duration:'00:48',prompt:'遥远星球上的橙红沙海，落日映照起伏的沙丘。一个微小的探险者走向天际，在无声世界里寻找新的信号。史诗科幻风格，宽银幕。'},
];
export type Idea = typeof ideas[number];
export const filters = [{id:'all',name:'为你推荐'},{id:'film',name:'电影感'},{id:'anime',name:'动画世界'},{id:'ad',name:'创意广告'},{id:'fantasy',name:'奇思妙想'}];
const shotTitles=['建立世界','故事发生','情绪推进','余韵与回响'];
export function createProject(input:{title:string;prompt:string;kind:Mode;style:string;ratio:string;cover?:string}):Project {
 const title=input.title.trim().slice(0,60); if(!title) throw new Error('请为项目取一个名字');
 if(!Object.keys(modeNames).includes(input.kind)) throw new Error('不支持的创作类型');
 if(!['16:9','9:16','1:1','2.35:1'].includes(input.ratio)) throw new Error('不支持的画面比例');
 const id=globalThis.crypto.randomUUID(); const count=input.kind==='image'?1:input.kind==='audio'?1:3;
 return {id,title,prompt:input.prompt.trim().slice(0,4000),kind:input.kind,style:input.style,ratio:input.ratio,cover:input.cover||'',updatedAt:Date.now(),favorite:false,shots:Array.from({length:count},(_,i)=>({id:`${id}-${i}`,title:shotTitles[i],prompt:i===0?input.prompt.trim():`在这里描述${shotTitles[i]}的画面、人物动作与光线。`,duration:5,movement:['缓慢推进','固定镜头','横向移动'][i%3],image:''}))};
}
export function seedProjects():Project[]{
 return ['潮汐之间','最后一颗星球','森林来信'].map((title,i)=>{
 const image=assetList[i].image;
 const idea=ideas[[4,5,3][i]];
 const base=createProject({title,prompt:idea.prompt,kind:'agent',style:['电影写实','电影写实','手绘动画'][i],ratio:'16:9',cover:image});
 return {...base,id:`sample-${i}`,updatedAt:Date.now()-[7200000,86400000,259200000][i],shots:Array.from({length:[6,8,12][i]},(_,n)=>({id:`sample-${i}-${n}`,title:shotTitles[n%4],prompt:[idea.prompt,'切换到中景，表现光影与空间的关系。','微距特写，捕捉画面中的细节与质感。','镜头缓缓拉远，让情绪停留在画面之中。'][n%4],duration:[5,6,4,7][n%4],movement:['缓慢推进','固定镜头','横向移动','缓慢拉远'][n%4],image}))};
 });
}
export function formatDuration(seconds:number){const n=Math.max(0,Math.floor(seconds));return `${Math.floor(n/60).toString().padStart(2,'0')}:${(n%60).toString().padStart(2,'0')}`;}
export function relativeTime(time:number){const h=Math.max(0,(Date.now()-time)/3600000);return h<1?'刚刚编辑':h<24?`${Math.floor(h)} 小时前编辑`:h<48?'昨天编辑':`${Math.floor(h/24)} 天前编辑`;}
export function isProject(value:unknown):value is Project {
 if(!value||typeof value!=='object')return false;
 const p=value as Project;
 return typeof p.id==='string'&&typeof p.title==='string'&&typeof p.prompt==='string'&&typeof p.style==='string'&&typeof p.ratio==='string'&&typeof p.cover==='string'&&typeof p.favorite==='boolean'&&typeof p.updatedAt==='number'&&Number.isFinite(p.updatedAt)&&Object.keys(modeNames).includes(p.kind)&&Array.isArray(p.shots)&&p.shots.length>0&&p.shots.every(s=>typeof s.id==='string'&&typeof s.title==='string'&&typeof s.prompt==='string'&&typeof s.image==='string'&&typeof s.movement==='string'&&Number.isFinite(s.duration)&&s.duration>0&&(!s.position||(Number.isFinite(s.position.x)&&Number.isFinite(s.position.y))));
}
export function reorderShots(shots:Shot[],source:string,target:string){const from=shots.findIndex(s=>s.id===source),to=shots.findIndex(s=>s.id===target);if(from<0||to<0||from===to)return shots;const copy=[...shots];const [moved]=copy.splice(from,1);copy.splice(to,0,moved);return copy;}

// Store shared reference images once so a storyboard never duplicates uploaded data.
export function serializeProjects(projects:Project[]):string {
 const images:string[]=[];const keys=new Map<string,string>();
 const encode=(image:string)=>{if(!image)return '';let key=keys.get(image);if(key)return key;key=`@${images.length}`;images.push(image);keys.set(image,key);return key};
 return JSON.stringify({version:1,images,projects:projects.map(p=>({...p,cover:encode(p.cover),shots:p.shots.map(s=>({...s,image:encode(s.image)}))}))});
}
export function parseProjects(raw:string):Project[]{
 const data=JSON.parse(raw);
 if(Array.isArray(data)){if(data.every(isProject))return data;throw Error('草稿格式无效')}
 if(!data||data.version!==1||!Array.isArray(data.images)||!data.images.every((i:unknown)=>typeof i==='string')||!Array.isArray(data.projects)||!data.projects.every(isProject))throw Error('草稿格式无效');
 const decode=(key:string)=>{if(key==='')return '';if(!/^@\d+$/.test(key))throw Error('无效的图片引用');const image=data.images[Number(key.slice(1))];if(typeof image!=='string')throw Error('图片引用不存在');return image};
 return data.projects.map((p:Project)=>({...p,cover:decode(p.cover),shots:p.shots.map(s=>({...s,image:decode(s.image)}))}));
}


export function shotFrameHeight(ratio:string):number {
 const [w,h]=ratio.split(':').map(Number);const aspect=w>0&&h>0?w/h:16/9;
 return Math.min(310,Math.max(148,310/aspect));
}
export function layoutShot(shot:Shot,index:number,ratio:string):{x:number;y:number} {
 return shot.position??{x:(index%3)*370,y:Math.floor(index/3)*(shotFrameHeight(ratio)+136)};
}
export function nextShotPosition(origin:{x:number;y:number},occupied:{x:number;y:number}[],ratio:string):{x:number;y:number} {
 const next={x:origin.x+370,y:origin.y};const separation=shotFrameHeight(ratio)+95;
 for(let attempts=0;attempts<=occupied.length;attempts++){
  if(!occupied.some(p=>Math.abs(p.x-next.x)<350&&Math.abs(p.y-next.y)<separation))return next;
  next.x+=370;
 }
 return next;
}
