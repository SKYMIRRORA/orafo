import type { TeamCreativeNavigation } from '@/lib/orafo/project-team-creative';

export function ProjectTeamCreativeContext({ navigation, included, problem, busy, saved, onInclude, onClear, onReturn, hasExecution = false }: {
  navigation: TeamCreativeNavigation; included: boolean; problem: string; busy: boolean; saved: boolean;
  onInclude: () => void; onClear: () => void; onReturn?: () => void; hasExecution?: boolean;
}) {
  return <section className="drama-execution-summary" aria-label="本次项目事项范围">
    <h3>来自项目事项 · {navigation.title}</h3>
    <p style={{ whiteSpace: 'pre-wrap' }}>{navigation.goal}</p>
    <p>事项 v{navigation.itemRevision}；目标 {navigation.targets.length} 项，保持不变 {navigation.protected.length} 项。</p>
    <details><summary>固定目标与保护版本</summary><ul>{navigation.targets.map(ref => <li key={`target:${ref.kind}:${ref.id}`}>目标 · {ref.kind} {ref.id} · v{ref.revision}</li>)}{navigation.protected.map(ref => <li key={`protected:${ref.kind}:${ref.id}`}>保持不变 · {ref.kind} {ref.id} · v{ref.revision}</li>)}</ul></details>
    <p className="drama-note">{included ? '本次准备会同时包含以上事项范围和本页原有要求；已有草稿没有覆盖。' : '请先核对并加入这次准备。本页原有要求仍作为补充保留；打开这里不会执行。'}保护对象按固定版本核对，本入口只产待审文字候选，采用前仍须逐项检查。</p>
    {problem && <p className="drama-error" role="status">{problem}</p>}
    {!saved && <p className="drama-error" role="status">事项带入信息尚未可靠保存，请保留页面；原要求仍在。</p>}
    <div className="drama-workspace-toolbar"><button type="button" disabled={busy} onClick={onInclude}>{included ? '重新核对本次事项范围' : '核对并加入这次准备'}</button>{onReturn && <button type="button" disabled={busy} onClick={onReturn}>{hasExecution ? '回到事项关联此次原任务' : '返回项目协作'}</button>}<button type="button" disabled={busy} onClick={onClear}>退出事项带入，保留原要求</button></div>
  </section>;
}
