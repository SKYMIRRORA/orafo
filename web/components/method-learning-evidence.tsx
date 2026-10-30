'use client';

import { useEffect, useRef, useState } from 'react';
import { methodLearningEvidenceFromCase, type MethodLearningEvidence } from '@/lib/orafo/method-learning-evidence';
import { getSessionScope } from '@/lib/orafo/session-scope';
import { shownError } from '@/lib/orafo/shown-error';

type Props = { projectId: string; actorId: string; value?: MethodLearningEvidence; onChange: (value: MethodLearningEvidence | undefined) => void; disabled?: boolean };

export function MethodLearningEvidenceEditor({ projectId, actorId, value, onChange, disabled }: Props) {
  const [text, setText] = useState(''), [error, setError] = useState(''), [reading, setReading] = useState(false);
  const latest = useRef({ projectId, actorId, value, disabled }), epoch = useRef(0), alive = useRef(true);
  if (latest.current.projectId !== projectId || latest.current.actorId !== actorId || latest.current.value !== value || latest.current.disabled !== disabled) epoch.current++;
  latest.current = { projectId, actorId, value, disabled };
  useEffect(() => { alive.current = true; return () => { alive.current = false; epoch.current++; }; }, []);
  async function select() {
    if (disabled || reading) return;
    const generation = epoch.current, session = getSessionScope(); setReading(true); setError('');
    const current = () => alive.current && epoch.current === generation && getSessionScope().generation === session.generation;
    try {
      const selected = await methodLearningEvidenceFromCase(text, actorId, projectId, value);
      if (!current()) return;
      onChange(selected); setText('');
    } catch (reason) { if (current()) setError(shownError(reason, '候选元数据无法核对，尚未选入。')); }
    finally { if (alive.current) setReading(false); }
  }
  return <fieldset disabled={disabled || reading} className="skill-author-learning" aria-label="方法学习来源与复用确认"><legend>选入原评价作为学习来源</legend>
    <p>可从原人评导出固定评测候选，再明确选入其元数据。这里只建立来源引用；原评论、原稿与知识原文不会复制进方法。服务端仍会核对原评价、权限和撤回状态。</p>
    <label>固定评测候选元数据<textarea aria-label="方法学习候选元数据" value={text} maxLength={1024 * 1024} rows={4} onChange={event => { setText(event.target.value); setError(''); }} placeholder="粘贴原人评导出的固定评测候选 JSON" /></label>
    <button type="button" disabled={disabled || reading || !text.trim() || (value?.sources.length ?? 0) >= 4} onClick={() => void select()}>{reading ? '正在核对元数据' : '明确选入此原评价引用'}</button>
    {error && <p role="alert">{error}</p>}
    {value && <><p>已明确选择 {value.sources.length} 份原评价，来自本工程分支 {value.branchId.slice(0, 8)}。本机候选不代表完整输入已重放，也不代表品质提升。</p>
      <ul>{value.sources.map(source => <li key={source.evaluationId}><code>{source.evaluationId}</code> · 第 {source.generation} 代 · {source.definitionRef.id} v{source.definitionRef.revision}<button type="button" onClick={() => { const sources = value.sources.filter(item => item.evaluationId !== source.evaluationId); onChange(sources.length ? { ...value, sources, deidentifiedConfirmed: false, reuseRightsConfirmed: false } : undefined); }}>移除此来源</button></li>)}</ul>
      <label><input type="checkbox" checked={value.deidentifiedConfirmed} onChange={event => onChange({ ...value, deidentifiedConfirmed: event.target.checked })} />我已去除方法说明和样例中的私密信息，不将原客户素材或原评论带入方法。</label>
      <label><input type="checkbox" checked={value.reuseRightsConfirmed} onChange={event => onChange({ ...value, reuseRightsConfirmed: event.target.checked })} />我有权将这份新写的方法说明和样例在本项目内复用，确认原来源仍可用于本次目的。</label>
      <p>发布后，本项目成员按原方法权限读取方法说明；原评价引用保留在本人作者操作中，其他成员只能看到作者操作编号与摘要。正反例编译通过只证明确定性合同，不是作品品质或因果评测。</p>
    </>}
  </fieldset>;
}
