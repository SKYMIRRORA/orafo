import { ids,snapshotFixture } from '../web/lib/orafo/fixtures';
import type { Snapshot } from '../web/lib/orafo/types';
import { TAG } from '../web/lib/orafo/mapping';
const id=(group:number,n:number)=>`${group.toString(16).padStart(8,'0')}-0000-4000-8000-${String(n).padStart(12,'0')}`;
/** Actual project entities and relations, without media, Takes or a parallel graph. */
export function canvasStructureStressSnapshot(): Snapshot {
 const snapshot=snapshotFixture();
 snapshot.project.name='200 节点 / 500 连线结构压力夹具';
 // Use the ordinary legal text + story-tag path from snapshotFixture, rather
 // than a legacy/unknown entity type that could create a virtual script.
 snapshot.entities=[{id:ids.story,type:'text',title:'原剧本',content:'结构压力探索的原剧本正文；不是实际生成作品。',properties:{tags:[TAG.story]},revision:1},...Array.from({length:40},(_,n)=>({id:id(0xe0000001,n),type:'character',title:`角色 ${String(n+1).padStart(2,'0')}`,content:`角色 ${n+1} 的明确文字说明。`,properties:{},revision:1})),...Array.from({length:159},(_,n)=>({id:id(0xe0000002,n),type:'shot',title:`镜头 ${String(n+1).padStart(3,'0')}`,content:`镜头 ${n+1} 的明确文字说明；未生成、未采用。`,properties:{shotNumber:n+1,durationSeconds:5,movement:'固定'},revision:1}))];
 snapshot.boardItems=snapshot.entities.map((entity,n)=>({id:id(0xe0000003,n),entityId:entity.id,x:n===0?80:n<=40?480+((n-1)%8)*340:80+((n-41)%8)*340,y:n===0?80:n<=40?80+Math.floor((n-1)/8)*300:1700+Math.floor((n-41)/8)*300,revision:1}));
 snapshot.relations=Array.from({length:159},(_,shot)=>Array.from({length:shot<142?3:2},(_,role)=>({id:id(0xe0000004,shot*3+role),sourceId:id(0xe0000001,(shot*3+role)%40),targetId:id(0xe0000002,shot),type:'character_in_shot',revision:1}))).flat();
 snapshot.assets=[];snapshot.takes=[];snapshot.clips=[];snapshot.scripts=[];
 snapshot.tracks=[{id:'7f571910-2a44-4c20-a474-d3457fded8cb',kind:'video',name:'画面',order:0,revision:1}];
 return snapshot;
}
