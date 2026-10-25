import { describe,expect,it } from 'vitest';
import { canvasEdgePartition,canvasRenderIndex,removableCanvasCount } from './canvas-render-index';
import { canvasNodeIds,collectGraph,graphEdges,normalizeProject } from '../studio';
import { snapshotToProject } from './mapping';
import { snapshotFixture } from './fixtures';
import { canvasStructureStressSnapshot } from '../../../e2e/canvas-structure-stress.fixture';
describe('canvas render lookup semantics',()=>{
 it('maps every stress fixture entity to its actual graph identity without a fallback script',()=>{
  const snapshot=canvasStructureStressSnapshot(),mapped=snapshotToProject(snapshot),graph=collectGraph(mapped.project);expect(graph).toHaveLength(200);expect(graph.map(n=>n.id).sort()).toEqual(snapshot.entities.map(e=>e.id).sort());expect(mapped.index.virtual.script).toBeUndefined();expect(mapped.project.script.id).toBe(snapshot.entities[0].id);expect(graphEdges(mapped.project)).toHaveLength(500);
 });
 it('retains linked reference order, current Takes and non-removable script semantics',()=>{
  const project=snapshotToProject(snapshotFixture()).project,graph=collectGraph(project),before=JSON.stringify(project),index=canvasRenderIndex(project,graph);
  for(const node of graph){const shot=project.shots.find(s=>s.id===node.id);expect(index.linked.get(node.id)??[]).toEqual(shot?[...project.characters.filter(c=>shot.characters?.includes(c.id)),...project.scenes.filter(c=>shot.scenes?.includes(c.id))]:[]);expect(index.cards.get(node.id)?.takeId).toBe([project.script,...project.characters,...project.scenes,...project.shots].find(c=>c.id===node.id)?.takeId);}
  const ids=[project.script.id,...graph.map(n=>n.id),'missing',project.characters[0].id];expect(removableCanvasCount(index.removable,ids)).toBe(canvasNodeIds(project,ids).length);expect(index.removable.has(project.script.id)).toBe(false);expect(JSON.stringify(project)).toBe(before);
 });
 it('keeps active/resting edge ordering and duplicates while hiding missing endpoints',()=>{
  const project=snapshotToProject(snapshotFixture()).project,graph=collectGraph(project),all=[...graphEdges(project),...graphEdges(project).slice(0,1),{from:'missing',to:project.script.id}],shown=graph.slice(0,-1),selected=[project.characters[0].id];
  const visible=all.filter(e=>shown.some(n=>n.id===e.from)&&shown.some(n=>n.id===e.to)),active=visible.filter(e=>selected.includes(e.from)||selected.includes(e.to)),rest=visible.filter(e=>!active.some(a=>a.from===e.from&&a.to===e.to));expect(canvasEdgePartition(all,shown,selected)).toEqual({edges:active,restingEdges:rest});expect(canvasEdgePartition(all,shown,[])).toEqual({edges:[],restingEdges:visible});
 });
 it('rebuilds after live text, Take, references and position edits rather than caching mutation state',()=>{
  const project=snapshotToProject(snapshotFixture()).project,first=canvasRenderIndex(project,collectGraph(project));const next=normalizeProject({...project,characters:project.characters.map((c,i)=>i?c:{...c,title:'new title',takeId:'new take'}),shots:project.shots.map((s,i)=>i?s:{...s,characters:[]})});const graph=collectGraph(next).map(n=>({...n,position:{x:n.position.x+50,y:n.position.y+20}})),second=canvasRenderIndex(next,graph);expect(second.cards.get(next.characters[0].id)?.takeId).toBe('new take');expect(first.cards.get(next.characters[0].id)?.title).not.toBe('new title');expect(second.graph.get(next.characters[0].id)?.position).toEqual(graph.find(n=>n.id===next.characters[0].id)?.position);expect(second.linked.get(next.shots[0].id)).toEqual(next.scenes.filter(c=>next.shots[0].scenes?.includes(c.id)));
 });
});
