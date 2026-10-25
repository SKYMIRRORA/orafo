import type { GraphEdge,GraphNode,Project,Shot,StoryCard } from '../studio';
function firstById<T extends {id:string}>(items:readonly T[]){const map=new Map<string,T>();for(const item of items)if(!map.has(item.id))map.set(item.id,item);return map;}
/** Immutable render lookups; no commands, Run state or callback closures are cached. */
export function canvasRenderIndex(project:Project,graph:readonly GraphNode[]){
 const shots=firstById<Shot>(project.shots),cards=firstById<StoryCard>([project.script,...project.characters,...project.scenes,...project.shots]);
 const linked=new Map<string,StoryCard[]>();
 for(const [id,shot]of shots)linked.set(id,[...project.characters.filter(card=>shot.characters?.includes(card.id)),...project.scenes.filter(card=>shot.scenes?.includes(card.id))]);
 return {shots,cards,linked,graph:firstById(graph),removable:new Set(graph.filter(node=>node.kind!=='script').map(node=>node.id))};
}
/** Preserve graph order and duplicates while partitioning visible active edges. */
export function canvasEdgePartition(all:readonly GraphEdge[],shown:readonly GraphNode[],selected:readonly string[]){
 const visible=new Set(shown.map(node=>node.id)),active=new Set(selected),edges:GraphEdge[]=[],restingEdges:GraphEdge[]=[];
 for(const edge of all)if(visible.has(edge.from)&&visible.has(edge.to))(active.has(edge.from)||active.has(edge.to)?edges:restingEdges).push(edge);
 return {edges,restingEdges};
}
export function removableCanvasCount(known:ReadonlySet<string>,ids:readonly string[]){return new Set(ids.filter(id=>known.has(id))).size;}
