/** Read-only view helpers: offsets always refer to the original input bytes' JS string. */
export function findDocumentMatches(text: string, query: string): { start: number; end: number; line: number }[] {
 if (!query) return [];
 const pattern = new RegExp(query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'giu');
 const matches: { start: number; end: number; line: number }[] = [];
 let line = 0, cursor = 0;
 for (const match of text.matchAll(pattern)) {
  while (cursor < match.index) { if (text[cursor] === '\r' || text[cursor] === '\n' && text[cursor - 1] !== '\r') line++; cursor++; }
  matches.push({ start: match.index, end: match.index + match[0].length, line });
 }
 return matches;
}

export type EpisodeListState = 'all' | 'unwritten' | 'written' | 'handoff' | 'unavailable';
export function matchesEpisodeState(episode: { body: string; projectId?: string; documentStatus?: string } | undefined, state: EpisodeListState): boolean {
 if (state === 'all') return true;
 if (state === 'unavailable') return episode?.documentStatus === 'unavailable';
 if (state === 'handoff') return !!episode?.projectId;
 if (state === 'written') return !!episode && episode.documentStatus !== 'unavailable' && !!episode.body.trim();
 return !episode;
}

export function indexedTitleMatches(title: string, index: number, query: string): boolean {
 const needle = query.trim().toLocaleLowerCase();
 return !needle || title.toLocaleLowerCase().includes(needle) || String(index + 1) === needle;
}

export function recentProjectsWithoutResume<T extends { id: string; updatedAt: number }>(projects: readonly T[], resumeIds: readonly string[], limit = 4): T[] {
 const omitted = new Set(resumeIds);
 return projects.filter(project => !omitted.has(project.id)).sort((a, b) => b.updatedAt - a.updatedAt).slice(0, limit);
}

export function exportDimensions(ratio: string) {
 const [width, height] = ratio.split(':').map(Number);
 if (!Number.isFinite(width) || !Number.isFinite(height) || width <= 0 || height <= 0) return { width: 1920, height: 1080 };
 return width >= height ? { width: Math.round(1080 * width / height / 2) * 2, height: 1080 } : { width: 1080, height: Math.round(1080 * height / width / 2) * 2 };
}

export function filmProductionNextStep(items: readonly { activeRunId?: string; unknownRunId?: string; adoptedTakeId?: string; candidates: readonly { takeId: string; stale?: boolean; imageReview?: string }[] }[], planBlocked: boolean) {
 if (planBlocked) return { stage: 'plan', title: '先核对原文字方案', detail: '原方案尚未通过核对与保存。请处理下方原任务或约束，媒体制作暂不继续。' };
 if (items.some(item => item.unknownRunId || item.activeRunId)) return { stage: 'recover', title: '先核对原制作任务', detail: '本段仍有执行中或结果待核对的任务。使用“刷新原运行”读取原编号，不重复生成。' };
 const pending = items.filter(item => item.candidates.some(candidate => candidate.takeId !== item.adoptedTakeId && !candidate.stale && candidate.imageReview !== 'rejected' && candidate.imageReview !== 'stale')).length;
 if (pending) return { stage: 'review', title: `${pending} 项候选待审阅`, detail: '先查看真实候选，图片需明确审阅，再选择并采用。候选不等于已采用。' };
 if (items.length && items.every(item => item.adoptedTakeId)) return { stage: 'timeline', title: '本段已采用，可继续核对剪辑', detail: '可进入时间线检查实际片段、字幕与导出条件。采用完成不等于成片已交付。' };
 return { stage: 'generate', title: items.length ? '准备制作缺少的素材' : '当前阶段没有制作对象', detail: items.length ? '核对来源和制作容量后，明确准备本批。报价、生成与人工采用仍分别确认。' : '请先在画布补齐本阶段的对象和分镜，再回到这里。' };
}
