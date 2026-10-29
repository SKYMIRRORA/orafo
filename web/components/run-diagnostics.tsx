import { useEffect, useMemo, useSyncExternalStore } from 'react';
import { RunDiagnosticsReader, EMPTY_RUN_DIAGNOSTICS } from '@/lib/orafo/run-diagnostics';
import { getSessionScope, onSessionScope } from '@/lib/orafo/session-scope';
import { formatConsoleTime, type ParameterExecution } from '@/lib/orafo/platform-console';

const names: Record<string, string> = { size: '尺寸', count: '请求数量', maxOutputTokens: '请求输出 token 上限', 'budget.maxSteps': '最多步骤', 'budget.maxImages': '图片预算', 'budget.maxAudio': '音频预算', 'budget.maxVideos': '视频预算', 'budget.maxOutputTokens': '输出 token 上限', 'budget.maxDurationSeconds': '任务期限（秒）', 'video.durationSeconds': '视频时长（秒）', 'video.resolution': '视频分辨率', 'video.ratio': '视频比例', 'video.model': '视频模型选项', 'speech.voice': '声音', 'speech.language': '语种', 'speech.model': '语音模型选项', 'speech.sampleRate': '采样率', 'speech.format': '音频格式', 'text.thinking': '思考选项' };
const states: Record<string, string> = { prepared: '意图已保存', intent_saved: '意图已保存', succeeded: '已完成', failed: '已确认失败', unknown_outcome: '结果未知', accepted_pending: '已受理，等待原结果', submitted: '已提交', cancelled: '已取消' };
const eventNames: Record<string, string> = { 'run.accepted': '运行受理', 'run.state_changed': '运行状态变化', 'attempt.intent_saved': '尝试意图保存', 'attempt.succeeded': '尝试完成', 'attempt.failed': '尝试确认失败', 'attempt.unknown_outcome': '尝试结果未知', 'attempt.accepted_pending': '尝试等待原结果' };
const subscribeSession = (listener: () => void) => onSessionScope(listener);
const noSubscribe = () => () => undefined;

export function RunDiagnosticsPanel({ run }: { run: ParameterExecution }) {
  const session = useSyncExternalStore(subscribeSession, getSessionScope, getSessionScope);
  const reader = useMemo(() => run.workspaceId && run.actorId && run.branchId ? new RunDiagnosticsReader({ workspaceId: run.workspaceId, actorId: run.actorId, projectId: run.projectId, branchId: run.branchId, runId: run.id }) : null, [run.id, run.workspaceId, run.actorId, run.projectId, run.branchId, session.generation]);
  const snapshot = useSyncExternalStore(reader?.subscribe ?? noSubscribe, reader?.getSnapshot ?? (() => EMPTY_RUN_DIAGNOSTICS), () => EMPTY_RUN_DIAGNOSTICS);
  useEffect(() => () => { reader?.cancel(); }, [reader]);
  const value = reader?.isCurrent() ? snapshot.value : null;
  return <section className="platform-run-diagnostics" aria-label="原运行参数与费用明细">
    <h3>参数、尝试与原账本</h3>
    <button type="button" className="secondary-button" disabled={!reader || snapshot.loading || !reader.isCurrent()} onClick={() => void reader?.load()}>{snapshot.loading ? '正在读取原记录' : '读取原运行明细'}</button>
    {!reader && <p className="platform-quiet">旧记录缺少原作者或分支范围，暂不能核对明细。</p>}
    {snapshot.error && <p role="status">{snapshot.error}</p>}
    {value && <>
      <p className="platform-quiet">原运行修订 {value.run.revision} · 更新 {formatConsoleTime(value.updatedAt)}。这是读取快照，查询不会派发任务或改账。</p>
      <dl>{value.parameters.map(p => <div key={p.key}><dt>{names[p.key] ?? p.key}</dt><dd>{p.value} · 原 Run 快照</dd></div>)}</dl>
      {value.attempts.length === 0 ? <p>没有读到原尝试记录，不能据此认定费用为零。</p> : <ol>{value.attempts.map(attempt => <li key={attempt.operationId}>
        <strong>尝试 {attempt.step} · {states[attempt.status] ?? '原状态：' + attempt.status}</strong>
        <dl>
          <div><dt>原操作号</dt><dd>{attempt.operationId}</dd></div>
          <div><dt>模型与通道</dt><dd>{attempt.providerModel ?? '模型未记录'} · {attempt.providerAdapter ?? '通道未记录'}</dd></div>
          <div><dt>记录生命周期</dt><dd>{formatConsoleTime(attempt.createdAt)} 至 {formatConsoleTime(attempt.updatedAt)}，不代表网络耗时</dd></div>
          {attempt.failureCode && <div><dt>失败或未知代码</dt><dd>{attempt.failureCode}</dd></div>}
          {attempt.parameters.map(p => <div key={p.key}><dt>{names[p.key] ?? p.key}</dt><dd>{p.value} · 原尝试冻结请求</dd></div>)}
          {attempt.fee ? <>
            <div><dt>原账本报价</dt><dd>{attempt.fee.reservedCredits} 点 · {attempt.fee.priceVersion || '版本未记录'} · {attempt.fee.sku || '计价项未记录'}</dd></div>
            <div><dt>冻结与结算</dt><dd>{attempt.fee.status === 'held' ? '冻结保留，结算未确定' : attempt.fee.status === 'released' ? '已释放' : '已结算'}；结算 {attempt.fee.settledCredits === undefined ? '未记录' : attempt.fee.settledCredits + ' 点'}；释放 {attempt.fee.releasedCredits === undefined ? '未记录' : attempt.fee.releasedCredits + ' 点'}</dd></div>
            <div><dt>账本更新</dt><dd>{formatConsoleTime(attempt.fee.updatedAt)}</dd></div>
          </> : <div><dt>费用</dt><dd>原账本未记录，不按当前价格估算。</dd></div>}
        </dl>
      </li>)}</ol>}
      {value.events.length > 0 && <><h4>原记录顺序</h4><ol>{value.events.map(event => <li key={event.seq}>{formatConsoleTime(event.occurredAt)} · {eventNames[event.type] ?? '原状态事件'}{event.operationId ? ` · ${event.operationId}` : ''}</li>)}</ol></>}
      <ul className="platform-quiet">{value.omissions.map(text => <li key={text}>{text}</li>)}</ul>
    </>}
  </section>;
}
