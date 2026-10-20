export type PersonalMemoryIntent = { kind: 'remember' | 'correct' | 'forget'; text: string; requestedScope?: 'personal' | 'project'; original: string };
export type ReviewedPersonalMemory = { id: string; text: string; projectId?: string; revision: number; status: 'active' | 'inactive' | 'deleted'; supersedesId?: string };
export type PersonalMemoryMutation = { method: 'POST' | 'DELETE'; path: string; body: Record<string, unknown> };

// This parser only opens a review card. It never authorizes or performs a write.
// Ordinary instructions, examples, quoted commands and temporary preferences
// continue through the normal conversation path.
export function parsePersonalMemoryIntent(input: string): PersonalMemoryIntent | null {
 const original = input.trim();
 if (!original || /^["'“「『`]/u.test(original) || /[?？]/u.test(original) || /(?:这次|本次|这一张|这张|这回|临时|仅此次)/u.test(original) || /(?:吗|么|呢)[。！!]?$/u.test(original) || /(?:为什么|怎么|如何|有(?:什么|何)(?:用|区别)|什么意思|是什么|是否|能否|会不会|可不可以)/u.test(original)) return null;
 const value = original.replace(/^(?:请帮我|请替我|麻烦你|麻烦|帮我|替我|请你|请)\s*/u, '');
 let kind: PersonalMemoryIntent['kind'], body: string;
 const forget = /^(?:忘掉|忘记|不再记住|删除(?:我的)?(?:个人)?记忆|移除(?:我的)?(?:个人)?记忆)\s*[：:]?\s*([\s\S]*)$/u.exec(value);
 const correct = /^(?:更正|更新|修改)(?:一下)?(?:我(?:的)?)?(?:个人)?(?:偏好|记忆|习惯)\s*[：:]?\s*([\s\S]*)$/u.exec(value);
 const remember = /^(?:记住|记一下|记下|帮我记着)\s*[：:]?\s*([\s\S]*)$/u.exec(value);
 const future = /^(?:以后都|今后都|往后都)\s*([\s\S]*)$/u.exec(value);
 if (forget) { kind = 'forget'; body = forget[1]; }
 else if (correct) { kind = 'correct'; body = correct[1]; }
 else if (remember) { kind = 'remember'; body = remember[1]; }
 else if (future && !/^(?:不再)?记住|^(?:忘掉|忘记)/u.test(future[1])) { kind = 'remember'; body = future[1]; }
 else return null;
 const requestedScope = /(?:这个项目|本项目|当前项目|仅该项目)/u.test(body) ? 'project' : /(?:所有项目|个人通用|跨项目)/u.test(body) ? 'personal' : undefined;
 body = body.replace(/^(?:仅(?:在|用于)?|只(?:在|用于)?)?(?:这个项目|本项目|当前项目|所有项目|个人通用|跨项目)\s*[，,：:]?\s*/u, '').trim();
 return { kind, text: body, ...(requestedScope ? { requestedScope } : {}), original };
}

function words(text: string): Set<string> {
 return new Set((text.toLowerCase().match(/[a-z0-9_]{2,}|[\u3400-\u9fff]+/gu) ?? []).flatMap(value => /^[\u3400-\u9fff]+$/u.test(value) ? Array.from({ length: Math.max(0, value.length - 1) }, (_, index) => value.slice(index, index + 2)) : [value]));
}

// Ranking is a viewing aid. No candidate is selected on the user's behalf.
export function rankPersonalMemoryMatches(text: string, records: ReviewedPersonalMemory[]): ReviewedPersonalMemory[] {
 const query = words(text);
 return records.map((memory, index) => ({ memory, index, score: [...words(memory.text)].filter(word => query.has(word)).length })).sort((a, b) => b.score - a.score || a.index - b.index).map(({ memory }) => memory);
}

export function reviewedPersonalMemoryMutation(input: { intent: PersonalMemoryIntent; text: string; scope: 'personal' | 'project'; projectId?: string; selected?: ReviewedPersonalMemory; messageId: string; id: string }): PersonalMemoryMutation {
 const { intent, selected, messageId, id } = input;
 const projectId = input.scope === 'project' ? input.projectId : undefined;
 if (input.scope === 'project' && !projectId) throw new Error('请打开对应项目，或明确选择个人通用范围。');
 if (selected && selected.projectId !== projectId) throw new Error('所选记忆与本次范围不同，请重新选择。');
 if (intent.kind === 'forget') {
  if (!selected || selected.status === 'deleted') throw new Error('请选择你要遗忘的记忆。');
  return { method: 'DELETE', path: `/personal-agent/memories/${selected.id}`, body: { messageId, expectedRevision: selected.revision } };
 }
 const text = input.text.trim();
 if (!text || Array.from(text).length > 500 || text.includes('\0')) throw new Error('请填写不超过500字的记忆正文。');
 if (intent.kind === 'correct' && !selected) throw new Error('请选择需要更正的原记忆。');
 if (selected && selected.status !== 'active') throw new Error('只能替代当前启用的记忆，请重新选择。');
 return { method: 'POST', path: '/personal-agent/memories', body: { id, messageId, text, ...(projectId ? { projectId } : {}), ...(selected ? { supersedesId: selected.id, supersedesRevision: selected.revision } : {}) } };
}
