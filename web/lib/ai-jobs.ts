import type { AiAction } from './ai-contract.ts';

export type PendingAiTask = { requestId: string; projectId: string; nodeId: string; action: AiAction; instruction: string; fingerprint: string; controller: AbortController };

// Ref-owned tokens are synchronous: a late response or finally cannot finish a newer retry.
export class AiTasks {
 readonly pending = new Map<string, PendingAiTask>();
 begin(task: PendingAiTask): boolean {
  if (this.pending.has(task.nodeId) || this.pending.size >= 2 || task.action === 'story' && this.pending.size > 0 || [...this.pending.values()].some(item => item.action === 'story')) return false;
  this.pending.set(task.nodeId, task);
  return true;
 }
 isCurrent(task: PendingAiTask) { return this.pending.get(task.nodeId)?.requestId === task.requestId; }
 finish(task: PendingAiTask) { if (this.isCurrent(task)) this.pending.delete(task.nodeId); }
 cancel(nodeId: string) {
  const task = this.pending.get(nodeId);
  if (!task) return;
  this.pending.delete(nodeId);
  task.controller.abort();
  return task;
 }
 clear() { for (const id of [...this.pending.keys()]) this.cancel(id); }
}
