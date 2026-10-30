import type { ProfessionalArtifactRead } from '@/lib/orafo/drama-professional'
import { dramaSurfaceScopeNote } from '@/lib/orafo/drama-surface-honesty';
import {
  professionalWritingAdoptEvidenceWarning,
  professionalWritingEvidenceLists,
  professionalWritingResultCitesSources,
  professionalWritingResultEvidenceNote,
} from '@/lib/orafo/drama-professional';

const outcomes: Record<string, string> = { supported: '有证据支持', needs_revision: '仍需修订', unverified: '尚未验证' };

export function DramaProfessionalAdoptEvidenceNote({ cites }: { cites: boolean }) {
  const warn = professionalWritingAdoptEvidenceWarning(cites);
  if (!warn) return null;
  return <p className="drama-note" role="status" data-testid="professional-adopt-evidence-warning">{warn}</p>;
}

export function DramaProfessionalWritingPreview({ read }: { read: ProfessionalArtifactRead }) {
  const report = read.report;
  const payload = report.payload;
  const citesSources = professionalWritingResultCitesSources(read);
  const evidenceLists = professionalWritingEvidenceLists(read);
  return <section className="drama-candidate drama-professional" aria-label="专业文字方案与报告">
    <header><h3>{report.taskType === 'professional.episode_writer' ? '专业写作方案' : '专业方案独审'} · 第 {read.artifact.generation} 代</h3><span>方案记录</span></header>
    <p className="drama-note" role="note">{dramaSurfaceScopeNote()}</p><p className="drama-note">专业方案提供创作建议。要改动原稿，须另行准备正文修订、独立复验，再由作者明确采用。</p>
    <section aria-label="professional-read-evidence" data-testid="professional-read-evidence"><h4>来源读取软校验</h4><p className="drama-note" role="status">{professionalWritingResultEvidenceNote(read, citesSources)}</p>{(evidenceLists.sourceRefIds.length > 0 || evidenceLists.readReceiptIds.length > 0) && <details className="drama-fulltext"><summary>来源与实际读取回执</summary><ul>{evidenceLists.sourceRefIds.map(id => <li key={`src-${id}`}>来源 {id}</li>)}</ul><ul>{evidenceLists.readReceiptIds.map(id => <li key={`read-${id}`}>读取回执 {id}</li>)}</ul><p className="drama-note">面板软校验不代替服务端 drama.professional.input.read 门禁；不扩媒体或 DAG。</p></details>}</section>
    <p style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{payload.summary}</p>
    {payload.kind === 'professional_episode_writing_plan' ? <>
      <h4>本集目标</h4><p style={{ whiteSpace: 'pre-wrap' }}>{payload.episodeObjective}</p>
      <h4>场景节拍建议</h4><ol className="drama-findings">{payload.sceneBeats.map((beat, index) => <li key={index}><strong>{beat.scene}</strong><p>目标：{beat.goal}</p><p>转折：{beat.turn}</p></li>)}</ol>
      <h4>对白建议</h4><ol className="drama-findings">{payload.dialogueNotes.map((line, index) => <li key={index}><strong>{line.speaker}</strong><p>意图：{line.intent}</p><p>{line.suggestedLine}</p></li>)}</ol>
    </> : <>
      <h4>审阅标准</h4><ul>{payload.reviewCriteria.map((criterion, index) => <li key={index}>{criterion}</li>)}</ul>
      <h4>本轮问题</h4>{payload.findings.length ? <ol className="drama-findings">{payload.findings.map((finding, index) => <li key={finding.findingId ?? index}><strong>{finding.severity === 'blocker' ? '阻断' : finding.severity === 'warning' ? '需修改' : '意见'} · {finding.location}</strong><p>{finding.issue}</p><p>修订建议：{finding.suggestedRevision}</p>{finding.path !== undefined && <p>方案字段：<code>{finding.path || '完整方案'}</code></p>}{finding.recheckRule && <p>复验要求：{finding.recheckRule}</p>}</li>)}</ol> : <p>本轮未新增问题，仍须由服务端核对完整原问题的闭合证明。</p>}
      <h4>复验计划</h4><ul>{payload.recheckPlan.map((value, index) => <li key={index}>{value}</li>)}</ul>
      {payload.candidateReview && <section aria-label="专业原问题逐项复验"><h4>原问题复验记录</h4>{payload.candidateReview.resolutions.length ? <ol className="drama-findings">{payload.candidateReview.resolutions.map((resolution, index) => <li key={resolution.findingId || index}><strong>{outcomes[resolution.outcome]} · <code>{resolution.path || '完整方案'}</code></strong><p>{resolution.evidence}</p><small>原问题 {resolution.findingId}</small></li>)}</ol> : <p>本次未附原问题复验项。</p>}</section>}
    </>}
    {payload.limitations.length > 0 && <section aria-label="专业方案局限"><h4>局限与待补材料</h4><ul>{payload.limitations.map((value, index) => <li key={index}>{value}</li>)}</ul></section>}
    {report.unresolved.length > 0 && <section aria-label="专业方案未决问题"><h4>未决问题</h4><ul>{report.unresolved.map((value, index) => <li key={index}>{value}</li>)}</ul></section>}
    <details className="drama-fulltext"><summary>产物身份与输入摘要</summary><p>原候选 {read.artifact.id} · 原 Run {read.artifact.runId}</p><p>固定输入 {report.inputDigest}</p><p className="drama-note">字段路径只定位专业方案，不作为正文块或场景身份。</p></details>
  </section>;
}
