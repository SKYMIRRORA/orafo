"use client";

import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { AiPreviewFrame } from '@/components/ai-preview-mark';
import type { Candidate } from '@/lib/orafo/mapping';

export function candidateMarks(input: { old: boolean; cancelled: boolean; upload: boolean; targetUpdated?: boolean }) {
 const marks: string[] = [];
 if (input.old) marks.push('基于旧版本');
 if (input.targetUpdated) marks.push('目标已更新');
 if (input.cancelled) marks.push('取消前完成');
 if (input.upload) marks.push('上传');
 return marks;
}

export function formatCandidateTime(createdAt: number) {
 const date = new Date(createdAt);
 const hours = String(date.getHours()).padStart(2, '0');
 const minutes = String(date.getMinutes()).padStart(2, '0');
 return `${date.getMonth() + 1}月${date.getDate()}日 ${hours}:${minutes}`;
}

export function CandidatePreview({ candidate, adopted, old, cancelled, onAdopt, onOpenChange, onOpenRun }: { candidate: Candidate; adopted: boolean; old: boolean; cancelled: boolean; onAdopt: () => void; onOpenChange: (open: boolean) => void; onOpenRun?: (runId: string, takeId?: string) => void }) {
 const marks = candidateMarks({ old, cancelled, upload: candidate.origin === 'upload', targetUpdated: candidate.targetUpdated });
 const references = candidate.referenceAssetIds?.length ?? 0;
 return (
  <Dialog open onOpenChange={onOpenChange}>
   <DialogContent className="candidate-preview canvas-surface">
    <DialogHeader className="candidate-preview-head">
     <div><DialogTitle>候选</DialogTitle><DialogDescription>{formatCandidateTime(candidate.createdAt)}</DialogDescription></div>
     {marks.length > 0 && <div className="candidate-tags">{marks.map(mark => <span key={mark}>{mark}</span>)}</div>}
    </DialogHeader>
    <div className="candidate-preview-media"><AiPreviewFrame media={candidate.mimeType?.startsWith('video/') ? 'video' : 'image'}>{candidate.mimeType?.startsWith('video/') ? <video src={candidate.url} controls playsInline preload="metadata" aria-label="视频候选" /> : <img src={candidate.url} alt="候选" />}</AiPreviewFrame></div>
    <footer className="candidate-preview-foot">
     {references > 0 && <p className="candidate-refs">用了 {references} 张参考图</p>}
     {candidate.runId && candidate.takeId && onOpenRun && <button type="button" data-trace-run={candidate.runId} data-trace-take={candidate.takeId} onClick={() => onOpenRun(candidate.runId!, candidate.takeId)}>查看原任务去向</button>}
     <button type="button" className="primary-button" disabled={adopted} onClick={onAdopt}>{adopted ? '已采用' : '采用'}</button>
    </footer>
   </DialogContent>
  </Dialog>
 );
}
