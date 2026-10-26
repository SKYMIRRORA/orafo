import { useEffect, useRef, useState } from 'react';
import { teamError, type CreativeTeamClient, type TeamEvaluations, type TeamTraceDetail } from '@/lib/orafo/creative-team-center';
import { buildTeamFixedCase, exportTeamFixedCase, readTeamFixedCase, saveTeamFixedCase, TEAM_CASE_CRITERIA, TEAM_CASE_FAILURES, teamFixedCaseKey, teamFixedCaseOriginMatches, type TeamCaseCriterion, type TeamCaseFailure, type TeamFixedCase } from '@/lib/orafo/creative-team-fixed-case';

type Evaluation = TeamEvaluations['evaluations'][number];
type Props = { client: CreativeTeamClient; projectId: string; branchId: string; detail: TeamTraceDetail; evaluation: Evaluation; busy: boolean;
  perform: (label: string, work: () => Promise<void>, mutation?: boolean) => Promise<void>; onComparison: (candidate: TeamFixedCase) => void };
const gapLabels: Record<TeamFixedCase['gaps'][number], string> = {
  input_reference_only: '输入只保留摘要引用，尚无可重放的固定输入集', full_agent_adapter_missing: '完整团队尚未适配原文字 Experiment，不能偷换 PromptDefinition',
  history_snapshot_unverified: '分页未固定为同一个历史快照；本修订只固定实际已读的引用',
  trace_incomplete: '追踪或实际读取的覆盖有限', source_unavailable: '有来源已撤回、失效或清除', unknown_attempts: '原任务仍有结果不确定的尝试', configuration_unrecorded: '原配置 ID 未能纳入可核引用',
};

export function TeamFixedCaseSummary({ candidate }: { candidate: TeamFixedCase }) {
  return <section aria-label="固定评测候选元数据"><p className="ct-note">候选 {candidate.caseId} · 修订 {candidate.revisionId}。本机元数据已固定，未运行评测。</p>
    <p className="ct-mono">{candidate.origin.definitionRef.id} v{candidate.origin.definitionRef.revision} · {candidate.digest}</p>
    <p className="ct-muted">{candidate.observed.observedAt} 时读到 {candidate.observed.loadedEntries} 条追踪记录；末页 {candidate.observed.coverage.returned} 条，{candidate.observed.coverage.hasMore ? '仍有后续记录' : candidate.observed.coverage.completeForQuery ? '该查询已读完' : '覆盖有限'}。来源许可仍须在后续使用时重新核对。</p>
    <ul>{candidate.gaps.map(gap => <li key={gap}>{gapLabels[gap]}</li>)}</ul>
    <p className="ct-muted">人评只绑定原代次或指定产物；评分和版本差异不能证明配置造成提升。此候选不携带原文、隐藏提示词或任何费用与采用批准。</p>
  </section>;
}

export function TeamFixedCaseBuilder({ client, projectId, branchId, detail, evaluation, busy, perform, onComparison }: Props) {
  const key = teamFixedCaseKey(detail.trace, evaluation), alive = useRef(true);
  const [criteria, setCriteria] = useState<TeamCaseCriterion[]>(['grounding']);
  const [failureClass, setFailureClass] = useState<TeamCaseFailure>(evaluation.verdict === 'pass' ? 'positive' : 'missing_evidence');
  const [target, setTarget] = useState<'generation' | 'artifact'>(evaluation.artifactId ? 'artifact' : 'generation');
  const [candidate, setCandidate] = useState<TeamFixedCase | null>(null), [edited, setEdited] = useState(false);
  const [ready, setReady] = useState(false), [error, setError] = useState(''), [notice, setNotice] = useState(''), [exportText, setExportText] = useState('');
  useEffect(() => {
    alive.current = true;
    void readTeamFixedCase(client, key).then(saved => {
      if (!alive.current) return;
      if (saved) {
        if (!teamFixedCaseOriginMatches(saved, projectId, branchId, detail, evaluation)) throw new Error('本机候选对应的工程、原任务、来源、定义或评价用途不一致，原记录保留，请先核对。');
        setCandidate(saved); setCriteria(saved.rubric.criteria); setFailureClass(saved.rubric.failureClass); setTarget(saved.scope.target);
      }
      setReady(true);
    }).catch(caught => { if (alive.current) { setError(teamError(caught)); setReady(false); } });
    return () => { alive.current = false; };
  }, [client, key]);
  const edit = () => { setEdited(true); setExportText(''); setNotice(''); };
  const save = () => void perform('正在本机固定评测候选', async () => {
    const next = await buildTeamFixedCase(client.identity, projectId, branchId, detail, evaluation, { criteria, failureClass, target }, candidate?.revisionId);
    client.assertCurrent(); const result = await saveTeamFixedCase(client, key, next);
    if (alive.current) { setCandidate(result.candidate); setEdited(false); setExportText(''); setError(''); setNotice(result.headSaved ? '新候选修订已在原账号的本机保存，可导出或带入原版本比较。' : '不可变修订已保存，最近版本指针未能更新；请立即导出本修订，原版本未覆盖。'); }
  }, true);
  const saved = candidate && !edited ? candidate : null;
  const exportCase = () => void perform('正在整理白名单导出', async () => { if (!saved) return; const text = await exportTeamFixedCase(saved); client.assertCurrent(); if (alive.current) setExportText(text); }, true);
  const compare = () => void perform('正在带入原版本比较', async () => { if (!saved) return; client.assertCurrent(); onComparison(saved); }, true);
  return <section className="ct-evaluation" aria-label="整理固定评测候选"><h3>固定评测候选</h3><p className="ct-muted">接收方为原配置版本比较。本次只整理已记录的人评引用，不创建收费实验；完整团队对照仍待适配与报价。</p>
    {error && <p className="ct-error" role="alert">{error}</p>}{notice && <p className="ct-note" role="status">{notice}</p>}
    <fieldset disabled={busy || !ready}><legend>本候选的评判范围</legend><div>{(Object.keys(TEAM_CASE_CRITERIA) as TeamCaseCriterion[]).map(value => <label key={value}><input type="checkbox" checked={criteria.includes(value)} onChange={event => { setCriteria(old => event.target.checked ? [...old, value] : old.filter(row => row !== value)); edit(); }} />{TEAM_CASE_CRITERIA[value]}</label>)}</div>
      <label className="ct-field">失败分类或保留理由<select value={failureClass} onChange={event => { setFailureClass(event.target.value as TeamCaseFailure); edit(); }}>{(Object.keys(TEAM_CASE_FAILURES) as TeamCaseFailure[]).map(value => <option key={value} value={value}>{TEAM_CASE_FAILURES[value]}</option>)}</select></label>
      <p className="ct-note">评价用途固定为{evaluation.artifactId ? `原人评绑定的产物 ${evaluation.artifactId}` : '整个原代次'}，不能把局部评价扩成整代次验收。</p>
      <button type="button" disabled={!criteria.length} onClick={save}>{candidate ? '另存新的候选修订' : '在本机保存候选修订'}</button>
    </fieldset>
    {candidate && <TeamFixedCaseSummary candidate={candidate} />}{edited && candidate && <p className="ct-note">评判范围有未保存的改动。请另存修订后再导出或比较。</p>}
    <div className="ct-save-actions"><button type="button" disabled={busy || !saved} onClick={exportCase}>生成白名单导出 JSON</button><button type="button" disabled={busy || !saved} onClick={compare}>带入原版本比较</button></div>
    {exportText && <label className="ct-field">可保存为 JSON 的候选元数据<textarea aria-label="固定评测候选导出 JSON" readOnly value={exportText} rows={12} onFocus={event => event.target.select()} /></label>}
  </section>;
}
