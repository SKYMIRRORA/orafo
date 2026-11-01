"use client";

import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { ArrowLeft, Check, LoaderCircle, RefreshCw } from "lucide-react";
import type { Project } from "@/lib/studio";
import { FunctionHelp, useHelpPreservedOperation } from "@/components/function-help";
import { dramaSurfaceScopeNote } from "@/lib/orafo/drama-surface-honesty";
import { snapshotToProject } from "@/lib/orafo/mapping";
import type { Session, Snapshot } from "@/lib/orafo/types";
import { DramaProductionClient, DramaProductionError, DramaPayloadDeletedError, type DramaPurgedCandidate, dramaAccessDenied, dramaAdoptionProblem, dramaAdoptionReadbackMatches, dramaArtifactCurrent, dramaArtifactType, dramaPurgedCandidateRoute, dramaScope, dramaShotAdoptionProblem, dramaTaskBudget, dramaTaskLabel, type DramaArtifact, type DramaCandidateRead, type DramaFinding, type DramaOperation, type DramaPlan, type DramaPrepared, type DramaReview, type DramaShotCandidate, type DramaWorkflowTaskType } from "@/lib/orafo/drama-production";
import "./drama-rework-panel.css";
import { DramaProjectMemoryPanel, DramaProjectMemoryUsage, type ConfirmedProjectMemory } from "./drama-project-memory";
import { projectMemoryGoalKey } from "@/lib/orafo/drama-project-memory";
import { EditorDraftStatus } from "@/components/editor-draft-status";
import { useEditorDraft } from "@/lib/orafo/use-editor-draft";
import { useDraftPosition } from "@/lib/orafo/use-draft-position";
import { parseDramaEditorDraft } from "@/lib/orafo/drama-editor-draft";
import { DramaProjectKnowledgePanel, DramaProjectKnowledgeUsage, type ConfirmedProjectKnowledge } from "./drama-project-knowledge";
import { projectKnowledgeGoalKey } from "@/lib/orafo/drama-project-knowledge";
import { useCacheScope } from "@/lib/orafo/cache";
import { readProjectTeam, type TeamExecutionRef } from "@/lib/orafo/project-collaboration";
import { parseTeamCreativeDraft, teamCreativeIdentityMatches, teamCreativeKey, teamCreativeNavigationProblem, teamCreativeTaskGoal, type TeamCreativeNavigation, type TeamCreativeReturn } from "@/lib/orafo/project-team-creative";
import { ProjectTeamCreativeContext } from "@/components/project-team-creative-context";
import { StorySeriesPicker } from './story-series';
import type { StorySeriesSelection } from '@/lib/orafo/story-series';
import {DramaTaskPlanPanel} from "./drama-task-plan";
import {parseDramaTaskPlanProposal,validateDramaTaskPlan,type DramaTaskPlanChoice,type DramaTaskPlanDraft} from "@/lib/orafo/drama-task-plan";
import { isLegacyContextTask, type ProjectContextTaskType } from '@/lib/orafo/drama-context-task';
import { parseProfessionalWritingArtifact, professionalArtifactCurrent, professionalReviewChoices, professionalWritingInputReadGuidance, professionalWritingPrepareNote, professionalWritingRequiresInputRead, professionalWritingResultCitesSources, type ProfessionalArtifactRead, type WritingPlanContext } from '@/lib/orafo/drama-professional';
import { dramaProfessionalReworkReady, dramaReworkFindingsForTask, dramaReworkFindingsNote } from '@/lib/orafo/drama-rework-findings';
import { dramaShotReviseBindingMatches, dramaShotReviseCandidateSummary, dramaShotReviseFrozenCandidate, dramaShotReviseInputReadGuidance, dramaShotRevisePrepareNote, dramaShotReviseRequiresDirectorInputRead, dramaShotReviseAdoptEvidenceWarning, dramaShotReviseResultCitesCandidateRead, dramaShotReviseResultEvidenceLists, dramaShotReviseResultEvidenceNote } from '@/lib/orafo/drama-shot-revise';
import { dramaEpisodeReviseAdoptEvidenceWarning, dramaEpisodeReviseResultCitesWritingPlanRead, dramaEpisodeReviseResultEvidenceLists, dramaEpisodeReviseResultEvidenceNote, dramaEpisodeReviseWritingPlanBound, dramaEpisodeReviseWritingPlanReadGuidance } from '@/lib/orafo/drama-episode-revise';
import { dramaScriptRecheckAdoptEvidenceWarning, dramaScriptRecheckResultCitesCandidateRead, dramaScriptRecheckResultEvidenceLists, dramaScriptRecheckResultEvidenceNote, dramaScriptReviewInputReadGuidance, dramaScriptReviewPrepareNote, dramaScriptReviewRequiresCandidateRead, dramaScriptReviewSoftApplies, dramaScriptReviewSoftAppliesToReview } from '@/lib/orafo/drama-script-recheck';
import { dramaScriptSourceInputReadGuidance, dramaScriptSourcePrepareApplies, dramaScriptSourcePrepareNote, dramaScriptSourceRequiresRead } from '@/lib/orafo/drama-script-source-prepare';
import { dramaScriptSourceAdoptEvidenceWarning, dramaScriptSourceResultCitesRead, dramaScriptSourceResultEvidenceLists, dramaScriptSourceResultEvidenceNote, dramaScriptSourceResultSoftApplies } from '@/lib/orafo/drama-script-source-result';
import { DramaProfessionalAdoptEvidenceNote, DramaProfessionalWritingPreview } from './drama-professional-writing';
import { DramaCompletionPanel } from './drama-completion';

export type DramaReworkPanelProps = {
  project: Project; branchId: string; session: Session;
  onBeforeMutation: () => Promise<Snapshot>;
  onRefresh: () => Promise<void>;
  onClose: () => void;
  navigation?: TeamCreativeNavigation;
  onReturnToTeam?: (request: Omit<TeamCreativeReturn, "id">) => void;
};
const source = (project: Project) => JSON.stringify([project.id, project.script.id, project.script.title, project.script.prompt]);
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);
const rows = (value: unknown): Record<string, unknown>[] => Array.isArray(value) ? value.filter(object) : [];
const text = (value: unknown) => typeof value === "string" ? value : "";
const names: Record<string, string> = { queued: "排队中", running: "执行中", succeeded: "已完成", delivered: "候选已交付", blocked: "等待处理", failed: "未完成", cancelled: "已取消", waiting_input: "等待补充", waiting_approval: "等待确认", waiting_external: "结果待核对", interrupted: "结果待核对", accepted: "任务已接收" };
const outcomes: Record<string, string> = { supported: "受正文支持", missing: "缺失", conflicting: "存在冲突", not_assessable: "暂不能判断" };
const criterionNames: Record<string, string> = { filmability: "可拍性" };
export const dramaDefaultInstructions: Record<DramaWorkflowTaskType, string> = {
  "episode.revise": "保留原有情节与人物，只修改明确需要返工的正文块，提交可逐块核对的差异候选。",
  "episode.draft": "依据当前固定原稿及作者要求，形成完整待审剧本候选，保留明确的人物、情节与场景事实。",
  "script.audit": "独立审校当前固定正文，逐项核对因果、行动结果与可拍性，记录有原文证据的问题与复验要求；只给出审校结论。",
  "script.recheck": "独立复验这份固定完整候选，逐项核对原问题与全文覆盖，说明仍未满足的项；不得改写正文或自行采用。",
  "shot.plan": "依据固定原稿设计可核对的导演分镜，先说明场面设计、人物空间关系与视线，再逐镜规划动作、时长、景别及运镜；只交付待审文字规划，不执行图片、视频或首帧。",
  "shot.revise": "保留固定原稿与已确认的叙事事实，按本次要求修订导演分镜，说明镜头变化、连续性依据与制作阻塞；只交付待审文字规划，不执行媒体或自行采用。",
  'professional.episode_writer': '完整读取本次固定来源，设计分集目标、场景转折与对白建议，标明证据和局限；只交付写作方案。',
  'professional.script_reviewer': '完整读取原来源与当前专业写作方案，独立核对目标、场景因果和对白动机；问题定位到方案字段。返工后的完整复验须覆盖全部原问题，保留证据与局限。',
};
export function dramaInstructionForTask(instruction: string, type: DramaWorkflowTaskType): string {
  return Object.values(dramaDefaultInstructions).includes(instruction) ? dramaDefaultInstructions[type] : instruction;
}
export type DramaConfirmedAdoption = { planId: string; artifactId: string };
export function dramaAdoptionConfirmed(confirmed: DramaConfirmedAdoption | null, planId: string | undefined, artifactId: string | undefined): boolean {
  return !!confirmed && confirmed.planId === planId && confirmed.artifactId === artifactId;
}

/** Creator-facing whitelist: never render the private professional definition snapshot. */
export function DramaExecutionSummary({ prepared }: { prepared: DramaPrepared }) {
  const policy = prepared.preparationPolicy;
  const limits = prepared.request.limits;
  return <section className="drama-execution-summary" aria-label="本次团队与实际限额" style={{ overflowWrap: "anywhere" }}>
    <h4>本次冻结团队</h4>
    <p>成员：{policy?.memberName || (prepared.roleId === "director" ? "导演" : prepared.roleId === "script_reviewer" ? "剧本审校" : "编剧")} · 岗位 {policy?.roleId || prepared.roleId}{policy && ` / 合同修订 ${policy.roleRevision}`}</p>
    <p>专业定义：{policy?.definitionRef ? `${policy.definitionRef.id} v${policy.definitionRef.revision}` : policy ? "内置原岗位定义" : "原回执未附岗位定义版本"}{policy?.recipeRef && `；团队配方 ${policy.recipeRef.id} v${policy.recipeRef.revision}`}</p>
    <p>最多 {prepared.request.budget.maxSteps} 次文字模型调用，每次最多 {prepared.request.budget.maxOutputTokens.toLocaleString()} 输出 token，任务最长 {prepared.request.budget.maxDurationSeconds} 秒。</p>
    {limits ? <p>上下文最多 {Number(limits.maxContextBytes).toLocaleString()} 字节、{limits.maxContextItems} 项；输入上限 {Number(limits.inputTokenLimit).toLocaleString()} token；工具调用最多 {limits.maxToolCalls} 次。</p> : <p>原回执缺少可核对的上下文与工具限额，请查原任务；不能按当前设置补写。</p>}
    <p className="drama-note">{policy ? "以上取本页原请求与当前生效专业配置的较小上限。核对原稿、岗位版本与实际额度后再明确执行；准备不派发模型。" : "这是原准备回执的固定范围，继续沿原身份核对；没有用新配置替换旧批准。"}费用仍按原文字通道结算。</p>
    {prepared.roleId === "director" && <p className="drama-note">导演只规划文字分镜。人工采用仅保存普通镜头编排；图片、视频、首帧与制作执行仍须各自满足原前置和确认。</p>}
    {prepared.storySeries && <section aria-label="本次固定跨稿来源"><h4>跨稿联合核对</h4><p>固定 {prepared.storySeries.count} 份完整原稿 · 联合记录修订 {prepared.storySeries.selection.revision}</p><p className="drama-note">只有实际原稿读取工具回执才表示材料已读取。换版、撤权或超限会停下；不自动关联同名人物或关闭伏笔。</p></section>}
    {prepared.request.writingPlanContext && <section aria-label="本次已审方案上下文"><h4>专业写作方案与独审来源</h4><p>写作方案 {prepared.request.writingPlanContext.artifactId}<br />完整独审 {prepared.request.writingPlanContext.reviewArtifactId}</p><p className="drama-note">本次另行生成原生正文差异候选。方案与独审均须完成原交接签收和实际读取，后续仍需正文独立复验及人工采用。</p><p className="drama-note">{dramaEpisodeReviseWritingPlanReadGuidance()}</p></section>}
    {dramaShotReviseRequiresDirectorInputRead(prepared) && (() => {
      const frozen = dramaShotReviseFrozenCandidate(prepared)!;
      return <section aria-label="本次冻结先验分镜" data-testid="shot-revise-candidate-source"><h4>先验 candidate-source</h4><p>冻结候选 {frozen.artifactId}{frozen.digest ? ` · digest ${frozen.digest.slice(0, 12)}` : ""}{frozen.kind ? ` · ${frozen.kind}` : ""}{frozen.resourcePresent ? "" : " · 回执未附资源明细"}</p><p className="drama-note">{dramaShotReviseInputReadGuidance()}</p></section>;
    })()}
    {dramaScriptSourceRequiresRead(prepared) && <p className="drama-note" role="status" data-testid="script-source-input-read-guidance">{dramaScriptSourceInputReadGuidance()}</p>}{professionalWritingRequiresInputRead(prepared) && <p className="drama-note" role="status" data-testid="professional-input-read-guidance">{professionalWritingInputReadGuidance(prepared.request.taskType)}</p>}
    <section aria-label="本次固定制作记忆"><h4>项目制作记忆</h4>{prepared.memoryPayloadDeleted ? <p>原记忆正文已遗忘，不能执行；历史身份保留。</p> : prepared.memoryInvalidated ? <p>原记忆已失效，不能继续执行，请按当前来源重新准备。</p> : prepared.memorySelections?.length ? <><p>本次固定 {prepared.memorySelections.length} 组、{prepared.memorySelections.reduce((count, value) => count + (value.entries?.length ?? 0), 0)} 条引用；选入不等于实际读取。</p><ul>{prepared.memorySelections.map(value => <li key={value.pin.id}>{value.pin.id} · {value.pin.digest.slice(0, 12)}{value.inherited ? " · 候选来源沿袭，不再次注入正文" : " · 作者整组确认"}</li>)}</ul></> : <p className="drama-note">原准备未选入项目制作记忆；没有根据当前设置补选。</p>}</section>
    <section aria-label="本次固定知识参考"><h4>知识参考</h4>{prepared.knowledgePayloadDeleted ? <p>原知识派生正文已清除，不能执行；原引用身份保留。</p> : prepared.knowledgeInvalidated ? <p>原知识或模型输入许可已失效，不能继续执行，请重新核对来源。</p> : prepared.knowledgeSelections?.length ? <><p>本次固定 {prepared.knowledgeSelections.length} 组、{prepared.knowledgeSelections.reduce((count, value) => count + (value.entries?.length ?? 0), 0)} 条引用；选择不等于实际发送。</p><ul>{prepared.knowledgeSelections.map(value => <li key={value.pin.id}>{value.pin.id} · {value.pin.digest.slice(0, 12)}{value.inherited ? ' · 候选来源沿袭，不再次注入知识正文' : ' · 作者完整确认'}<ul>{value.entries.map(entry => <li key={entry.knowledgeId}>{entry.knowledgeId} v{entry.revision} · 许可 v{entry.permissionRevision}</li>)}</ul></li>)}</ul></> : <p className="drama-note">原准备未选入知识参考；没有根据当前配置补选。</p>}</section>
    <details className="drama-fulltext"><summary>原准备身份</summary><p>准备 {prepared.commandId}</p>{policy && <p>岗位策略 {policy.policyDigest}</p>}<p>Gateway 配置 {prepared.configurationId}</p><p>完整输入 {prepared.inputDigest}</p></details>
  </section>;
}

/** Both sides come from the original immutable server candidate; current editor text is never substituted. */
export function DramaEpisodeReviseAdoptEvidenceNote({ cites }: { cites: boolean }) {
  const warn = dramaEpisodeReviseAdoptEvidenceWarning(cites);
  if (!warn) return null;
  return <p className="drama-note" role="status" data-testid="episode-revise-adopt-evidence-warning">{warn}</p>;
}

export function DramaScriptRecheckAdoptEvidenceNote({ cites }: { cites: boolean }) {
  const warn = dramaScriptRecheckAdoptEvidenceWarning(cites);
  if (!warn) return null;
  return <p className="drama-note" role="status" data-testid="script-recheck-adopt-evidence-warning">{warn}</p>;
}

export function DramaScriptSourceAdoptEvidenceNote({ cites }: { cites: boolean }) {
  const warn = dramaScriptSourceAdoptEvidenceWarning(cites);
  if (!warn) return null;
  return <p className="drama-note" role="status" data-testid="script-source-adopt-evidence-warning">{warn}</p>;
}

export function DramaCandidatePreview({ read, confirmed = false, writingPlanBound = false, reviseReport = null, artifactReport = null, taskType = "" }: { read: DramaCandidateRead; confirmed?: boolean; writingPlanBound?: boolean; reviseReport?: Record<string, unknown> | null; artifactReport?: Record<string, unknown> | null; taskType?: string }) {
  const candidate = read.candidate;
  const reviseEvidence = writingPlanBound && reviseReport !== null && reviseReport !== undefined;
  const citesWritingPlanRead = reviseEvidence ? dramaEpisodeReviseResultCitesWritingPlanRead(reviseReport) : false;
  const evidenceLists = reviseEvidence ? dramaEpisodeReviseResultEvidenceLists(reviseReport) : { sourceRefIds: [] as string[], readReceiptIds: [] as string[] };
  const scriptSourceEvidence = dramaScriptSourceResultSoftApplies(taskType) && artifactReport !== null && artifactReport !== undefined;
  const citesScriptSourceRead = scriptSourceEvidence ? dramaScriptSourceResultCitesRead(artifactReport) : false;
  const scriptSourceLists = scriptSourceEvidence ? dramaScriptSourceResultEvidenceLists(artifactReport) : { sourceRefIds: [] as string[], readReceiptIds: [] as string[] };
  return <section className="drama-candidate" aria-label="原候选差异">
    <header><h3>原候选 · 第 {candidate.generation} 代</h3><span>{read.adoption || confirmed ? "已人工采用" : "尚未采用"}</span></header>
    {candidate.knowledgeSourceUnavailable && <p role="status">原知识或模型输入许可当前已过期或不可用。历史正文只供回看，不能据此继续派发、独立复验或采用；没有重新读取最新来源。</p>}
    {read.adoption && <p className="drama-note" aria-label="原采用回执">原回执 {read.adoption.commandId} · {new Date(read.adoption.appliedAt).toLocaleString("zh-CN")}<br />此记录证明本候选曾成功保存；当前原稿可能已继续修改。</p>}
    {scriptSourceEvidence && <section aria-label="script-source-read-evidence" data-testid="script-source-read-evidence"><h4>script-source 读取软校验</h4><p className="drama-note" role="status">{dramaScriptSourceResultEvidenceNote(citesScriptSourceRead)}</p>{(scriptSourceLists.sourceRefIds.length > 0 || scriptSourceLists.readReceiptIds.length > 0) && <details className="drama-fulltext"><summary>来源与实际读取回执</summary><ul>{scriptSourceLists.sourceRefIds.map(id => <li key={`src-${id}`}>来源 {id}</li>)}</ul><ul>{scriptSourceLists.readReceiptIds.map(id => <li key={`read-${id}`}>读取回执 {id}</li>)}</ul><p className="drama-note">面板软校验不代替服务端 drama.script.revision.read 门禁；不扩媒体或 DAG。</p></details>}</section>}
    {reviseEvidence && <section aria-label="episode-revise-writing-plan-evidence" data-testid="episode-revise-writing-plan-evidence"><h4>writing-plan 读取软校验</h4><p className="drama-note" role="status">{dramaEpisodeReviseResultEvidenceNote(citesWritingPlanRead)}</p>{(evidenceLists.sourceRefIds.length > 0 || evidenceLists.readReceiptIds.length > 0) && <details className="drama-fulltext"><summary>来源与实际读取回执</summary><ul>{evidenceLists.sourceRefIds.map(id => <li key={`src-${id}`}>来源 {id}</li>)}</ul><ul>{evidenceLists.readReceiptIds.map(id => <li key={`read-${id}`}>读取回执 {id}</li>)}</ul><p className="drama-note">面板软校验不代替服务端 drama.writing_plan.read 门禁；不扩媒体或 DAG。</p></details>}</section>}
    <p className="drama-source-pin">固定基稿修订 {candidate.baseSource.revision} · 候选 {candidate.contentDigest.slice(0, 12)}</p>
    {candidate.changes.length > 0 ? <ol className="drama-changes">{candidate.changes.map(change => {
      const before = candidate.baseView.blocks.find(block => block.blockId === change.blockId);
      const after = change.resultBlockIds.map(id => candidate.view.blocks.find(block => block.blockId === id)?.text ?? "").join("\n\n");
      return <li key={`${change.op}:${change.blockId}`}><h4>{change.op === "retire_block" ? "移除原块" : change.op === "insert_after" ? "在原块后新增" : "替换原块"}</h4><div className="drama-compare"><section><span>原文</span><p>{before?.text ?? "原块无法读取"}</p></section><section><span>改后</span><p>{after || "此块移除"}</p></section></div></li>;
    })}</ol> : <details className="drama-tip"><summary>全文候选说明</summary><p className="drama-note">这份产物为全文候选；请核对下面的完整正文。</p></details>}
    <details className="drama-fulltext"><summary>完整候选正文 · {candidate.view.blocks.length} 块</summary><div>{candidate.view.blocks.map(block => <p key={block.blockId}>{block.text}</p>)}</div></details>
  </section>;
}

const audioRouteNames: Record<string, string> = { voiceover: "旁白", dubbed_lipsync: "后期配音与口型同步", performance_driven: "声音表演驱动画面", native_av: "原生音画", layered_composite: "分层声音合成", controlled_source: "固定来源声音" };
const lines = (value: unknown): string => Array.isArray(value) ? value.filter((item): item is string => typeof item === "string").join("\n") : "";
function ReadableDirectorShot({ candidate, shot, index }: { candidate: DramaShotCandidate; shot: DramaShotCandidate["shots"][number]; index: number }) {
  const matching = candidate.payload.shots.filter(value => value.shotId === shot.shotId);
  const plan = matching.length === 1 ? matching[0] : null;
  const route = plan ? text(plan.audioRoute) : "";
  const fields: [string, string][] = plan ? [
    ["景别", text(plan.framing)], ["规划机位", text(plan.cameraRegion)], ["运镜", text(plan.cameraPath)],
    ["角色动作", lines(plan.actorRequirements)], ["必须可见", lines(plan.mustBeVisible)],
    ["声音规划", `${audioRouteNames[route] ?? (route || "未说明声音路线")}；${lines(plan.audioInputRefIds) ? `固定输入：${lines(plan.audioInputRefIds)}` : "尚无固定音频输入"}`],
    ["必须遵守", lines(plan.hardConstraints)], ["创作意图", lines(plan.softTargets)], ["禁止结果", lines(plan.forbiddenResults)],
    ["媒体阻塞", lines(plan.executionBlockers)],
  ] : [];
  return <li aria-label={`镜头规划 ${shot.shotId}`}>
    <h4>{index + 1}. {shot.title} · {shot.durationSeconds} 秒</h4>
    {plan ? <dl aria-label="镜头内容" style={{ margin: "14px 0" }}>{fields.filter(([, value]) => value).map(([label, value]) => <div key={label} style={{ display: "grid", gridTemplateColumns: "72px minmax(0, 1fr)", gap: "12px", margin: "9px 0" }}><dt className="drama-note">{label}</dt><dd style={{ margin: 0, lineHeight: 1.85, whiteSpace: "pre-wrap" }}>{value}</dd></div>)}</dl> : <p className="drama-note">原规划中没有唯一对应的镜头信息，不能按顺序借用其他镜头；请展开原始记录核对。</p>}
    <small>规划镜头 {shot.shotId} · 候选 {shot.proposalId}</small>
    <details className="drama-fulltext"><summary>原始镜头记录 · {shot.shotId}</summary><p>{shot.description}</p></details>
  </li>;
}

export function DramaShotReviseAdoptEvidenceNote({ cites }: { cites: boolean }) {
  const warn = dramaShotReviseAdoptEvidenceWarning(cites);
  if (!warn) return null;
  return <p className="drama-note" role="status" data-testid="shot-revise-adopt-evidence-warning">{warn}</p>;
}

export function DramaShotCandidatePreview({ candidate, confirmed = false, reviseReport = null, artifactReport = null, taskType = "" }: { candidate: DramaShotCandidate; confirmed?: boolean; reviseReport?: Record<string, unknown> | null; artifactReport?: Record<string, unknown> | null; taskType?: string }) {
  const reviseEvidence = reviseReport !== null && reviseReport !== undefined;
  const citesCandidateRead = reviseEvidence ? dramaShotReviseResultCitesCandidateRead(reviseReport, candidate.payload) : false;
  const evidenceLists = reviseEvidence ? dramaShotReviseResultEvidenceLists(reviseReport, candidate.payload) : { sourceRefIds: [] as string[], readReceiptIds: [] as string[] };
  const scriptReport = artifactReport ?? reviseReport;
  const scriptSourceEvidence = dramaScriptSourceResultSoftApplies(taskType) && scriptReport !== null && scriptReport !== undefined;
  const citesScriptSourceRead = scriptSourceEvidence ? dramaScriptSourceResultCitesRead(scriptReport, candidate.payload) : false;
  const scriptSourceLists = scriptSourceEvidence ? dramaScriptSourceResultEvidenceLists(scriptReport, candidate.payload) : { sourceRefIds: [] as string[], readReceiptIds: [] as string[] };
  return <section className="drama-candidate" aria-label="导演分镜候选" style={{ overflowWrap: "anywhere" }}>
    <header><h3>导演分镜 · 第 {candidate.generation} 代</h3><span>{candidate.adoption || confirmed ? "已人工采用" : "尚未采用"}</span></header>
    <p className="drama-note">这是一份文字镜头编排提案。采用仅保存普通镜头，不派发图片、视频或首帧；各镜头的媒体执行阻塞仍保留。</p>
    {scriptSourceEvidence && <section aria-label="script-source-read-evidence" data-testid="script-source-read-evidence"><h4>script-source 读取软校验</h4><p className="drama-note" role="status">{dramaScriptSourceResultEvidenceNote(citesScriptSourceRead)}</p>{(scriptSourceLists.sourceRefIds.length > 0 || scriptSourceLists.readReceiptIds.length > 0) && <details className="drama-fulltext"><summary>来源与实际读取回执</summary><ul>{scriptSourceLists.sourceRefIds.map(id => <li key={`src-${id}`}>来源 {id}</li>)}</ul><ul>{scriptSourceLists.readReceiptIds.map(id => <li key={`read-${id}`}>读取回执 {id}</li>)}</ul><p className="drama-note">面板软校验不代替服务端 drama.script.revision.read 门禁；不扩媒体或 DAG。</p></details>}</section>}
    {reviseEvidence && <section aria-label="shot-revise-read-evidence" data-testid="shot-revise-read-evidence"><h4>candidate-source 读取软校验</h4><p className="drama-note" role="status">{dramaShotReviseResultEvidenceNote(citesCandidateRead)}</p>{(evidenceLists.sourceRefIds.length > 0 || evidenceLists.readReceiptIds.length > 0) && <details className="drama-fulltext"><summary>来源与实际读取回执</summary><ul>{evidenceLists.sourceRefIds.map(id => <li key={`src-${id}`}>来源 {id}</li>)}</ul><ul>{evidenceLists.readReceiptIds.map(id => <li key={`read-${id}`}>读取回执 {id}</li>)}</ul><p className="drama-note">面板软校验不代替服务端 drama.director.input.read 门禁；不扩媒体或 DAG。</p></details>}</section>}
    <p className="drama-source-pin">固定原稿修订 {candidate.expectedDocumentRevision} · {candidate.shots.length} 镜</p>
    {candidate.adoption && <p className="drama-note">原采用回执 {candidate.adoption.commandId}。本候选曾成功保存；当前镜头可能已继续修改。</p>}
    {candidate.blockers.length > 0 && <ul className="drama-findings" aria-label="分镜采用前置">{candidate.blockers.map((value, index) => <li key={index}>{value}</li>)}</ul>}
    <ol className="drama-changes">{candidate.shots.map((shot, index) => <ReadableDirectorShot key={shot.proposalId} candidate={candidate} shot={shot} index={index} />)}</ol>
    {lines(candidate.payload.openDecisions) && <section aria-label="导演未决意见"><h4>尚待决定</h4><p style={{ whiteSpace: "pre-wrap", lineHeight: 1.85 }}>{lines(candidate.payload.openDecisions)}</p></section>}
    <details className="drama-fulltext"><summary>完整导演规划 · 含执行阻塞与未决意见</summary><p>{JSON.stringify(candidate.payload, null, 2)}</p></details>
  </section>;
}

export function DramaReviewResult({ review }: { review: DramaReview }) {
  const payload = object(review.report.payload) ? review.report.payload : {};
  const findings = rows(payload.findings);
  const criteria = rows(payload.criteria);
  const recheckEvidence = dramaScriptReviewSoftAppliesToReview(review);
  const citesCandidateRead = recheckEvidence ? dramaScriptRecheckResultCitesCandidateRead(review.report) : false;
  const evidenceLists = recheckEvidence ? dramaScriptRecheckResultEvidenceLists(review.report) : { reviewedRefId: null as string | null, readReceiptIds: [] as string[] };
  return <article className={`drama-review${review.eligible ? " is-eligible" : ""}`} aria-label="原审校结论">
    <header><h4>{dramaTaskLabel(text(review.report.taskType))} · 第 {review.generation} 代</h4><span>{review.eligible ? "可提交人工采用" : "尚不可采用"}</span></header>
    {recheckEvidence && <section aria-label="script-recheck-read-evidence" data-testid="script-recheck-read-evidence"><h4>candidate-script 读取软校验</h4><p className="drama-note" role="status">{dramaScriptRecheckResultEvidenceNote(citesCandidateRead)}</p>{(evidenceLists.reviewedRefId || evidenceLists.readReceiptIds.length > 0) && <details className="drama-fulltext"><summary>审校对象与实际读取回执</summary><ul>{evidenceLists.reviewedRefId && <li>审校对象 {evidenceLists.reviewedRefId}</li>}</ul><ul>{evidenceLists.readReceiptIds.map(id => <li key={`read-${id}`}>读取回执 {id}</li>)}</ul><p className="drama-note">面板软校验不代替服务端 drama.script.revision.read 门禁；不扩媒体或 DAG。</p></details>}</section>}
    {text(payload.summary) && <p>{text(payload.summary)}</p>}
    {text(payload.verdict) && <p>审校判断：{text(payload.verdict)}</p>}
    {review.reason && <p className="drama-note">{review.reason}</p>}
    {criteria.length > 0 && <ul className="drama-review-criteria">{criteria.map((criterion, index) => { const name = text(criterion.criterion) || text(criterion.criterionId) || text(criterion.name); return <li key={index}><strong>{criterionNames[name] ?? (name || `检查 ${index + 1}`)}</strong><span>{outcomes[text(criterion.outcome)] ?? "结论待核对"}</span>{text(criterion.explanation) && <p>{text(criterion.explanation)}</p>}</li>; })}</ul>}
    {findings.length > 0 ? <ol className="drama-findings">{findings.map((finding, index) => <li key={text(finding.findingId) || index}><strong>{text(finding.code)} · {text(finding.severity)}</strong><p>{text(finding.description) || text(finding.expectedChange)}</p>{text(finding.recheckRule) && <small>复验要求：{text(finding.recheckRule)}</small>}</li>)}</ol> : <p className="drama-note">本次报告没有列出新的问题；是否可采用以原候选的独立复验绑定为准。</p>}
  </article>;
}

export function DramaReworkPanel(props: DramaReworkPanelProps) {
  const scope = useMemo(() => dramaScope(props.session, props.project.id, props.branchId, props.project.script.id), [props.session.workspace.id, props.session.user.id, props.project.id, props.project.script.id, props.branchId]);
  const client = useMemo(() => new DramaProductionClient(scope), [scope]);
  const durableScope = [scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId, 'drama-form'];
  const localDraft = useEditorDraft(durableScope, parseDramaEditorDraft);
  const navigationDraft = useEditorDraft([...durableScope, 'team-context'], parseTeamCreativeDraft);
  const navigation = navigationDraft.snapshot.value?.navigation ?? null;
  const navigationIncluded = navigationDraft.snapshot.value?.included === true;
  const navigationKey = navigation ? teamCreativeKey(navigation) : '';
  const verified = useCacheScope(), verifiedRef = useRef(verified); verifiedRef.current = verified;
  const currentNavigationKey = useRef(navigationKey); currentNavigationKey.current = navigationKey;
  const incomingNavigation = useRef('');
  const [navigationProblem, setNavigationProblem] = useState('');
  const [navigationPreparedCommand, setNavigationPreparedCommand] = useState<string | null>(null);
  const [navigationExecution, setNavigationExecution] = useState<TeamExecutionRef | null>(null);
  useLayoutEffect(() => {
    if (!props.navigation) return;
    if (props.navigation.actorId !== scope.userId || props.navigation.workspaceId !== scope.workspaceId || !teamCreativeIdentityMatches(props.navigation, verified, scope)) {
      setNavigationProblem('事项带入的账号或数据范围尚未核对，未写入当前账号的草稿。'); return;
    }
    const key = teamCreativeKey(props.navigation);
    if (incomingNavigation.current === key) return;
    incomingNavigation.current = key;
    const existing = navigationDraft.client.getSnapshot().value;
    if (existing && teamCreativeKey(existing.navigation) === key) { setNavigationProblem(''); return; }
    if (existing && !navigationDraft.client.checkpoint()) { setNavigationProblem('原事项带入信息未能另存，请保留页面后重试。'); return; }
    navigationDraft.client.setValue({ navigation: props.navigation, included: false });
    setNavigationPreparedCommand(null); setNavigationExecution(null); setNavigationProblem('');
    setPrepared(null); setConfirmed(false); setHumanConfirmed(false);
  }, [props.navigation, navigationDraft.client, verified, scope]);
  const localKey = JSON.stringify(durableScope);
  const [hydratedScope, setHydratedScope] = useState(localKey);
  const localAtOpen = useRef(!!localDraft.snapshot.value);
  const edited = useRef(0);
  const root = useRef<HTMLDivElement>(null);
  const [plans, setPlans] = useState<DramaPlan[]>([]);
  const [restrictedPlans, setRestrictedPlans] = useState(0);
  const [plan, setPlan] = useState<DramaPlan | null>(null);
  const [read, setRead] = useState<DramaCandidateRead | null>(null);
  const [shotRead, setShotRead] = useState<DramaShotCandidate | null>(null);
  const [professionalRead, setProfessionalRead] = useState<ProfessionalArtifactRead | null>(null);
  const [bridgeReviewId, setBridgeReviewId] = useState('');
  const [writingPlanContext, setWritingPlanContext] = useState<WritingPlanContext | null>(null);
  const [shotRequirement, setShotRequirement] = useState("");
  const [basis, setBasis] = useState<Snapshot | null>(null);
  const [findings, setFindings] = useState<DramaFinding[]>([]);
  const [selectedFindings, setSelectedFindings] = useState<string[]>([]);
  const [prepared, setPrepared] = useState<DramaPrepared | null>(null);
  const [operation, setOperation] = useState<DramaOperation | null>(null);
  const [taskType, setTaskType] = useState<DramaWorkflowTaskType>(localDraft.snapshot.value?.taskType ?? "episode.revise");
  const [instruction, setInstruction] = useState(localDraft.snapshot.value?.instruction ?? dramaDefaultInstructions["episode.revise"]);
  const [storySeriesSelection, setStorySeriesSelection] = useState<StorySeriesSelection | null>(localDraft.snapshot.value?.storySeriesSelection ?? null);
  const [planChoice,setPlanChoice] = useState<DramaTaskPlanChoice|null>(null);
  const effectiveTaskType=planChoice?.taskType??taskType;
  const [memory, setMemory] = useState<ConfirmedProjectMemory | null>(null);
  const [knowledge, setKnowledge] = useState<ConfirmedProjectKnowledge | null>(null);
  const [privateAccessEpoch, setPrivateAccessEpoch] = useState(0);
  const [purgedCandidate, setPurgedCandidate] = useState<DramaPurgedCandidate | null>(null);
  const [confirmed, setConfirmed] = useState(false);
  const [humanConfirmed, setHumanConfirmed] = useState(false);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [confirmedAdoption, setConfirmedAdoption] = useState<DramaConfirmedAdoption | null>(null);
  const [initialReadClient, setInitialReadClient] = useState<DramaProductionClient | null>(null);
  const positionError = useDraftPosition(durableScope, root, hydratedScope === localKey && initialReadClient === client && !busy);
  useLayoutEffect(() => {
    if (hydratedScope === localKey) return;
    const saved = localDraft.client.getSnapshot().value;
    localAtOpen.current = !!saved; edited.current++;
    setTaskType(saved?.taskType ?? 'episode.revise'); setInstruction(saved?.instruction ?? dramaDefaultInstructions['episode.revise']); setStorySeriesSelection(saved?.storySeriesSelection ?? null);
    setPrepared(null); setOperation(null); setMemory(null); setProfessionalRead(null); setWritingPlanContext(null); setBridgeReviewId(''); setRestrictedPlans(0); setConfirmed(false); setHumanConfirmed(false); setHydratedScope(localKey);
  }, [localKey, hydratedScope, localDraft.client]);
  useLayoutEffect(() => {
    if (hydratedScope !== localKey) return;
    const next = { taskType, instruction, ...(storySeriesSelection ? { storySeriesSelection } : {}) };
    if (JSON.stringify(localDraft.client.getSnapshot().value) !== JSON.stringify(next)) localDraft.client.setValue(next);
  }, [taskType, instruction, storySeriesSelection, localKey, hydratedScope, localDraft.client]);
  const alive = useRef(true), lock = useRef(false), selection = useRef(0);
  const activeClient = useRef(client);
  const latest = useRef(props); latest.current = props;
  useHelpPreservedOperation(() => { alive.current = false; selection.current++; });
  useEffect(() => { if (activeClient.current !== client) { activeClient.current = client; selection.current++; } alive.current = true; }, [client]);
  const clearTaskRead = () => { setPlanChoice(null); setPurgedCandidate(null); setPlans([]); setRestrictedPlans(0); setPlan(null); setRead(null); setShotRead(null); setProfessionalRead(null); setWritingPlanContext(null); setBridgeReviewId(''); setShotRequirement(""); setPrepared(null); setBasis(null); setFindings([]); setSelectedFindings([]); };
  const clearPrivate = () => { clearTaskRead(); setMemory(null); setKnowledge(null); setPrivateAccessEpoch(value => value + 1); };

  const reportError = (value: unknown) => {
    if (!alive.current) return;
    if (value instanceof DramaPayloadDeletedError) { setRead(null); setShotRead(null); setProfessionalRead(null); setWritingPlanContext(null); setPrepared(null); setPurgedCandidate(value.metadata); setNotice(value.message); return; }
    if (dramaAccessDenied(value) || value instanceof DramaProductionError && value.code === "scope") clearPrivate();
    setError(value instanceof DramaProductionError ? value.message : "原任务暂时无法核对，请稍后刷新；当前稿件没有改动。");
  };
  async function perform(label: string, action: () => Promise<void>) {
    if (lock.current) return;
    lock.current = true; setBusy(label); setError(""); setNotice("");
    try { await action(); } catch (value) { reportError(value); }
    finally {
      if (alive.current) { try { setOperation(client.operations().at(-1) ?? null); } catch (value) { reportError(value); } setBusy(""); }
      lock.current = false;
    }
  }
  async function refreshPlans(selectedId?: string, includeSelected = true) {
    const epoch = selection.current;
    const [nextPlans, snapshot] = await Promise.all([client.list(), client.readBasis()]);
    if (!alive.current || epoch !== selection.current) return;
    setPlans(nextPlans); setRestrictedPlans(client.restrictedProfessionalPlansCount); setBasis(snapshot);
    const next = selectedId ? nextPlans.find(value => value.id === selectedId) : null;
    setPlan(next ?? null);
    const nextFindings = next ? await client.findings(next) : [];
    if (!alive.current || epoch !== selection.current) return;
    setFindings(nextFindings); setSelectedFindings(ids => ids.filter(id => nextFindings.some(finding => finding.id === id && !finding.resolved)));
    if (next && read && includeSelected) {
      const artifact = next.artifacts?.find(value => value.id === read.candidate.artifactId);
      if (artifact) { const candidate = await client.readCandidate(next, artifact); if (alive.current && epoch === selection.current) setRead(candidate); }
      else setRead(null);
    }
    if (next && shotRead && includeSelected) {
      const artifact = next.artifacts?.find(value => value.id === shotRead.artifactId);
      if (artifact) { const candidate = await client.readShotCandidate(next, artifact); if (alive.current && epoch === selection.current) setShotRead(candidate); }
      else setShotRead(null);
    }
    if (next && professionalRead && includeSelected) {
      try { setProfessionalRead(parseProfessionalWritingArtifact(next, professionalRead.artifact.id)); }
      catch { setProfessionalRead(null); setWritingPlanContext(null); setBridgeReviewId(''); }
    }
  }
  const initializedClient = useRef<DramaProductionClient | null>(null);
  useEffect(() => {
    if (initializedClient.current === client) { if (!lock.current) setBusy(""); setInitialReadClient(client); return; }
    // A discarded StrictMode setup must not acquire the shared action lock and
    // leave the live setup with a cancelled read and no initial plan list.
    let active = true;
    const initialEdit = edited.current;
    queueMicrotask(() => {
      if (!active) return;
      void perform("读取", async () => {
        try {
        await refreshPlans();
        if (!active) return;
        initializedClient.current = client;
        const original = client.operations().at(-1);
        if (!original || original.state === "rejected") return;
        setOperation(original);
        if (original.kind === "prepare" && !navigationDraft.client.getSnapshot().value && !navigationDraft.client.getSnapshot().error && !localAtOpen.current && initialEdit === edited.current) {
          const recovered = await client.recover(original);
          if (!active || !alive.current || initialEdit !== edited.current || localAtOpen.current) return;
          if (recovered.prepared) { setPrepared(recovered.prepared); setInstruction(recovered.prepared.request.goal); setTaskType(recovered.prepared.request.taskType); }
        }
        } finally { if (active && alive.current && activeClient.current === client) setInitialReadClient(client); }
      });
    });
    return () => { active = false; };
  }, [client]);
  const sourceFingerprint = source(props.project);
  let taskGoal = planChoice?.goal??instruction, navigationGoalProblem = '';
  if (navigation && navigationIncluded && !planChoice) {
    if (!basis) navigationGoalProblem = '先读取原稿，再核对本次事项。';
    else try { taskGoal = teamCreativeTaskGoal(navigation, basis, instruction); } catch (cause) { navigationGoalProblem = cause instanceof Error ? cause.message : '事项要求无法核对，原草稿保留。'; }
  }
  const confirmationBasis = useRef<string | null>(null);
  useEffect(() => { setWritingPlanContext(null); setBridgeReviewId(''); }, [sourceFingerprint, plan?.id, plan?.revision]);
  useEffect(() => { const key = JSON.stringify([sourceFingerprint, plan?.revision, read?.candidate.contentDigest, shotRead?.expectedDocumentDigest, shotRequirement, professionalRead?.artifact.id, writingPlanContext]); if (confirmationBasis.current === key) return; confirmationBasis.current = key; setConfirmed(false); setHumanConfirmed(false); }, [sourceFingerprint, plan?.revision, read?.candidate.contentDigest, shotRead?.expectedDocumentDigest, shotRequirement, professionalRead?.artifact.id, writingPlanContext]);
  const memoryBasis = useRef<string | null>(null);
  useEffect(() => { const key = JSON.stringify([scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId, sourceFingerprint, effectiveTaskType, taskGoal]); if (memoryBasis.current === key) return; memoryBasis.current = key; setMemory(null); setKnowledge(null); }, [scope, sourceFingerprint, effectiveTaskType, taskGoal]);
  useEffect(()=>{setPlanChoice(null);setPrepared(null);setConfirmed(false);},[navigationKey,navigationIncluded]);

  function selectPlanStep(choice:DramaTaskPlanChoice|null){
    setPlanChoice(choice);setPrepared(null);setConfirmed(false);setMemory(null);setKnowledge(null);setSelectedFindings([]);setWritingPlanContext(null);
    if(choice)setNotice(`已选择${choice.selection.selectedLocalId}，下方明确准备时使用这一步的要求；本页原要求草稿保留。`);
  }
  async function validateTaskPlan(draft:DramaTaskPlanDraft){
    if(navigationDraft.snapshot.error||navigation&&(!navigationIncluded||!navigationDraft.snapshot.saved))throw new DramaProductionError("stale","先核对并加入本次事项范围；原要求保留，没有核对或准备新任务。");
    const before=source(latest.current.project),snapshot=await client.readBasis();current(before);
    if(source(snapshotToProject(snapshot).project)!==before)throw new DramaProductionError("stale","当前编辑稿与服务端原稿不同，请先自行保存或刷新核对；计划校验没有保存原稿。");
    await verifyNavigation(snapshot);current(before);
    const original=plan?await client.readPlan(plan.id):undefined;current(before);
    if(original&&original.revision!==plan?.revision)throw new DramaProductionError("stale","原计划已有新修订，请先刷新原任务，再核对工序。");
    const goal=(text:string)=>navigation?teamCreativeTaskGoal(navigation,snapshot,text.trim()):text.trim();
    const proposal=parseDramaTaskPlanProposal({schemaVersion:1,projectId:scope.projectId,branchId:scope.branchId,targetObjectId:scope.targetId,expectedObjectRevision:snapshot.entities.find(row=>row.id===scope.targetId)!.revision,goal:goal(draft.goal),...(original?{planId:original.id,expectedPlanRevision:original.revision}:{}),steps:draft.steps.map(step=>({...step,goal:goal(step.goal)}))});
    const report=await validateDramaTaskPlan(proposal,scope);current(before);
    await verifyNavigation(snapshot);current(before);
    return{proposal,report};
  }

  async function verifyNavigation(saved?: Snapshot) {
    if (!navigation) return;
    if (navigation.actorId !== scope.userId || navigation.workspaceId !== scope.workspaceId || verifiedRef.current?.actorId !== scope.userId || verifiedRef.current?.workspaceId !== scope.workspaceId) throw new DramaProductionError("scope", "账号或工作室尚未核对，没有读取或准备新的事项任务。");
    const expected = navigationKey;
    const [team, snapshot] = await Promise.all([readProjectTeam(scope), saved ? Promise.resolve(saved) : client.readBasis()]);
    if (!alive.current || currentNavigationKey.current !== expected) throw new DramaProductionError("scope", "事项或工程已切换，原操作没有重发。");
    const problem = teamCreativeNavigationProblem(navigation, verifiedRef.current, scope, team, snapshot, scope.targetId);
    setNavigationProblem(problem ?? '');
    if (problem) throw new DramaProductionError("stale", problem);
    return snapshot;
  }

  function current(before: string) {
    if (!alive.current || source(latest.current.project) !== before) throw new DramaProductionError("stale", "文稿已在等待期间变化，请按新稿重新准备；原任务身份已保留。");
  }
  async function saveBasis(before: string) {
    const snapshot = await latest.current.onBeforeMutation(); current(before);
    const saved = snapshotToProject(snapshot).project;
    if (saved.id !== scope.projectId || saved.script.id !== scope.targetId || saved.script.prompt !== latest.current.project.script.prompt) throw new DramaProductionError("stale", "服务端原稿与当前编辑稿不同，请先刷新核对，没有提交新的任务。");
    setBasis(snapshot); return snapshot;
  }
  async function prepare() {
    const choice=planChoice,type=choice?.taskType??taskType;
    if (navigationDraft.snapshot.error) throw new DramaProductionError("journal", "本机事项带入记录无法安全核对，请保留原输入并查询原任务，没有准备新请求。");
    if (navigation && !navigationIncluded) throw new DramaProductionError("stale", "先核对并加入本次事项范围；原要求草稿保留，没有准备新任务。");
    if (navigation && !navigationDraft.snapshot.saved) throw new DramaProductionError("journal", "事项带入信息尚未可靠保存，没有发送；请保留原要求。");
    if (navigationGoalProblem) throw new DramaProductionError("invalid", navigationGoalProblem);
    const before = source(latest.current.project);
    await verifyNavigation(); current(before);
    const snapshot = await saveBasis(before);
    await verifyNavigation(snapshot); current(before);
    const goal = choice?.goal??(navigation ? teamCreativeTaskGoal(navigation, snapshot, instruction) : instruction);
    const originalPlan = plan ? await client.readPlan(plan.id) : undefined; current(before);
    if (!choice && type === 'professional.episode_writer' && professionalRead?.report.taskType === 'professional.episode_writer' && !selectedFindings.length) throw new DramaProductionError('invalid', '先选择这份专业方案的原问题，再沿同一写作任务返工；没有另建任务。');
    let rework;
    if (!choice && originalPlan && (type === "episode.revise" || type === 'professional.episode_writer') && selectedFindings.length) {
      const freshFindings = await client.findings(originalPlan); current(before);
      const chosen = freshFindings.filter(finding => selectedFindings.includes(finding.id));
      const task = originalPlan.tasks?.find(task => task.id === chosen[0]?.targetTaskId);
      if (!task || chosen.length !== selectedFindings.length) throw new DramaProductionError("stale", "原问题或返工目标已变化，请重新选择。");
      const saved = [...client.operations()].reverse().find(value => value.kind === "rework" && value.state === "accepted" && value.planId === originalPlan.id && value.request.targetTaskId === task.id && value.request.generation === task.generation && JSON.stringify(value.request.findingIds) === JSON.stringify(chosen.map(finding => finding.id)));
      const receipt = saved ? (await client.recover(saved)).rework! : await client.prepareRework(originalPlan, task, chosen, goal);
      current(before); rework = { task, receipt };
    }
    let candidate=choice?undefined:read?.candidate;
    if(choice?.step.candidateArtifactId){
      const artifact=originalPlan?.artifacts?.find(row=>row.id===choice.step.candidateArtifactId);
      if(!originalPlan||!artifact||!dramaArtifactCurrent(originalPlan,artifact))throw new DramaProductionError("stale","计划引用的原候选已变化，请重新核对；没有换用其他产物。");
      candidate=(await client.readCandidate(originalPlan,artifact)).candidate;current(before);
    }
    const selectedMemory = memory?.key === projectMemoryGoalKey(type, goal) ? memory : undefined;
    const selectedKnowledge = knowledge?.key === projectKnowledgeGoalKey(type, goal) ? knowledge : undefined;
    const professional = !choice && originalPlan && professionalRead && type.startsWith('professional.') ? parseProfessionalWritingArtifact(originalPlan, professionalRead.artifact.id) : undefined;
    const professionalFindingIds = professional && originalPlan ? (await client.findings(originalPlan)).filter(finding => !finding.resolved && finding.targetTaskId === professional.artifact.taskId && finding.targetGeneration === professional.artifact.generation).map(finding => finding.id) : [];
    current(before);
    let shotCandidate = undefined;
    if (type === "shot.revise") {
      const artifactId = choice?.step.candidateArtifactId || shotRead?.artifactId;
      if (!originalPlan || !artifactId) throw new DramaProductionError("invalid", "先明确打开当前导演分镜候选，再准备修订；没有执行。");
      const artifact = originalPlan.artifacts?.find(row => row.id === artifactId);
      if (!artifact || !dramaArtifactCurrent(originalPlan, artifact) || !["shot.plan", "shot.revise"].includes(dramaArtifactType(artifact))) throw new DramaProductionError("stale", "原分镜候选已变化或不是当前导演规划，请重新读取；没有准备任务。");
      shotCandidate = choice?.step.candidateArtifactId ? await client.readShotCandidate(originalPlan, artifact) : shotRead!;
      current(before);
      if (shotCandidate.artifactId !== artifact.id || shotCandidate.planId !== originalPlan.id) throw new DramaProductionError("stale", "原分镜候选身份与计划不符，请重新读取；没有准备任务。");
    }
    const result = await client.prepare({ taskType:type, goal, basis: snapshot, ...(storySeriesSelection ? { storySeriesSelection } : {}), ...(originalPlan ? { plan: originalPlan } : {}), ...(candidate && (type === "script.audit" || type === "script.recheck") ? { candidate } : {}), ...(candidate && type === "script.recheck" ? { recheckFindingIds: candidate.findingIds } : {}), ...(professional && (type === 'professional.script_reviewer' || rework) ? { professionalCandidate: professional } : {}), ...(professional && type === 'professional.script_reviewer' && professionalFindingIds.length ? { recheckFindingIds: professionalFindingIds } : {}), ...(!choice && type === 'episode.revise' && writingPlanContext ? { writingPlanContext } : {}), ...(shotCandidate ? { shotCandidate } : {}), ...(rework ? { rework } : {}), ...(selectedMemory ? { memory: selectedMemory } : {}), ...(selectedKnowledge ? { knowledge: selectedKnowledge } : {}),...(choice?{planSelection:choice.selection}:{}) });
    current(before);
    setPrepared(result); setNavigationPreparedCommand(navigation ? result.commandId : null); setConfirmed(false); setNotice("已固定本次原稿、目标与预算，请核对后明确执行。");
  }
  async function execute() {
    if (!prepared || !confirmed) return;
    if (navigationDraft.snapshot.error) throw new DramaProductionError("journal", "本机事项带入记录无法安全核对，原任务仍可查询，没有重复执行。");
    if (navigation && (!navigationIncluded || navigationPreparedCommand !== prepared.commandId)) throw new DramaProductionError("stale", "原准备没有绑定本次事项范围，请重新准备；仍可查询原操作，没有重发。");
    if (navigation && !navigationDraft.snapshot.saved) throw new DramaProductionError("journal", "事项带入信息尚未可靠保存，没有执行；原要求保留。");
    const before = source(latest.current.project);
    const saved = await saveBasis(before); current(before);
    await verifyNavigation(saved); current(before);
    const receipt = await client.admit(prepared);
    if (!alive.current) return;
    if (navigation) setNavigationExecution({ planId: receipt.planId, taskId: receipt.taskId, generation: receipt.generation });
    setPrepared(null); setConfirmed(false); setSelectedFindings([]); setWritingPlanContext(null);
    await refreshPlans(receipt.planId);
    setNotice("已受理原文字任务。结果留在本计划的候选中，请刷新核对。");
  }
  async function choosePlan(id: string) {
    const epoch = ++selection.current; setRead(null); setShotRead(null); setProfessionalRead(null); setWritingPlanContext(null); setBridgeReviewId(''); setShotRequirement(""); setPrepared(null); setHumanConfirmed(false); setConfirmedAdoption(null); setPurgedCandidate(null); setSelectedFindings([]);
    if (!id) { setPlan(null); setFindings([]); return; }
    const next = await client.readPlan(id);
    const found = await client.findings(next);
    if (alive.current && epoch === selection.current) { setPlan(next); setFindings(found); }
  }
  async function chooseCandidate(artifact: DramaArtifact) {
    if (!plan) return;
    const epoch = ++selection.current; setRead(null); setShotRead(null); setProfessionalRead(null); setWritingPlanContext(null); setBridgeReviewId(''); setShotRequirement(""); setHumanConfirmed(false); setConfirmedAdoption(null);
    const next = await client.readCandidate(plan, artifact);
    if (!alive.current || epoch !== selection.current) return;
    setRead(next); setPrepared(null); changeTaskType("script.recheck");
  }
  async function choosePurgedCandidate(artifact: DramaArtifact) {
    if (!plan) return;
    const epoch = ++selection.current; setRead(null); setShotRead(null); setProfessionalRead(null); setWritingPlanContext(null); setBridgeReviewId(''); setPrepared(null); setPurgedCandidate(null); setHumanConfirmed(false); setConfirmedAdoption(null);
    const metadata = await client.readPurgedCandidate(plan, artifact);
    if (alive.current && epoch === selection.current) setPurgedCandidate(metadata);
  }
  async function chooseShotCandidate(artifact: DramaArtifact) {
    if (!plan) return;
    const epoch = ++selection.current; setRead(null); setShotRead(null); setProfessionalRead(null); setWritingPlanContext(null); setBridgeReviewId(''); setShotRequirement(""); setHumanConfirmed(false); setConfirmedAdoption(null);
    const next = await client.readShotCandidate(plan, artifact);
    if (!alive.current || epoch !== selection.current) return;
    setShotRead(next); setPrepared(null); changeTaskType("shot.revise");
  }
  async function chooseProfessional(artifact: DramaArtifact) {
    if (!plan) return;
    const epoch = ++selection.current; setRead(null); setShotRead(null); setProfessionalRead(null); setPrepared(null); setWritingPlanContext(null); setBridgeReviewId(''); setSelectedFindings([]); setConfirmed(false); setHumanConfirmed(false);
    const value = await client.readProfessionalArtifact(plan, artifact);
    if (!alive.current || epoch !== selection.current) return;
    const nextFindings = await client.findings(value.plan);
    if (!alive.current || epoch !== selection.current) return;
    setPlan(value.plan); setProfessionalRead(value.read); setFindings(nextFindings);
  }
  async function professionalPolicy(type: ProjectContextTaskType) {
    if (!isLegacyContextTask(type) && type !== 'professional.episode_writer' && type !== 'professional.script_reviewer') throw new DramaProductionError('invalid', '本入口仅支持专业写作与独审，未开放其他岗位。');
    return client.preparePolicy(type);
  }
  function changeTaskType(type: DramaWorkflowTaskType) {
    edited.current++;
    setPlanChoice(null); setWritingPlanContext(null); setTaskType(type); setInstruction(value => dramaInstructionForTask(value, type)); setConfirmed(false); setSelectedFindings([]);
  }
  async function recover() {
    const original = operation;
    if (!original) return;
    const result = await client.recover(original);
    if (!alive.current) return;
    if (result.prepared) { setPrepared(result.prepared); setConfirmed(false); }
    if (result.admission) {
      if (navigation && original.kind === "admit" && original.request.prepareCommandId === navigationPreparedCommand) setNavigationExecution({ planId: result.admission.planId, taskId: result.admission.taskId, generation: result.admission.generation });
      setPrepared(null); setRead(null); setShotRead(null); await refreshPlans(result.admission.planId);
    }
    if (result.adopted) {
      if (!original.planId || !original.artifactId) throw new DramaProductionError("scope", "原采用回执缺少候选身份，请重新读取原记录。");
      if (original.kind === "shot_adopt" && !original.sourceDocumentId) throw new DramaProductionError("scope", "原分镜采用身份缺少固定文档，请查看原采用记录，不能借当前文档补齐。");
      await confirmSaved(result.adopted.revisions, { planId: original.planId, artifactId: original.artifactId }, original.kind === "shot_adopt" ? original.sourceDocumentId : undefined);
    }
    if (result.handoff && original.planId) await refreshPlans(original.planId);
    setNotice("已核对原操作回执，没有重新派发模型。");
  }
  async function confirmSaved(revisions: Record<string, number>, identity: DramaConfirmedAdoption, sourceDocumentId?: string) {
    let saved: Snapshot;
    try { saved = await client.readBasis(); }
    catch { throw new DramaProductionError("pending", "采用已受理，但服务端回读尚未完成。请查询原采用操作，避免重复提交。"); }
    if (!dramaAdoptionReadbackMatches(scope, saved, revisions, sourceDocumentId)) throw new DramaProductionError("pending", "采用已受理，但服务端回读尚未完成。请查询原采用操作，避免重复提交。");
    if (!alive.current) return;
    setBasis(saved); setConfirmedAdoption(identity); setHumanConfirmed(false);
    try { await latest.current.onRefresh(); }
    catch { throw new DramaProductionError("pending", "原稿已采用并完成服务端回读，页面同步尚未完成；请核对原采用操作。"); }
  }
  async function adoptShotCandidate() {
    if (!plan || !shotRead || !shotRequirement || !humanConfirmed) return;
    const identity = { planId: plan.id, artifactId: shotRead.artifactId }, requirementId = shotRequirement;
    const before = source(latest.current.project), snapshot = await saveBasis(before);
    const freshPlan = await client.readPlan(identity.planId);
    const artifact = freshPlan.artifacts?.find(value => value.id === identity.artifactId);
    if (!artifact) throw new DramaProductionError("stale", "原分镜候选已移除，请刷新核对。");
    const candidate = await client.readShotCandidate(freshPlan, artifact); current(before);
    const result = await client.adoptShots(freshPlan, candidate, snapshot, requirementId);
    await confirmSaved(result.revisions, identity, candidate.sourceDocumentId);
    setNotice("已将本次文字分镜保存到普通镜头编排并回读；没有派发媒体或采用首帧。");
  }
  const eligibleReview = read?.reviews.find(value => value.eligible);
  const adopted = dramaAdoptionConfirmed(confirmedAdoption, plan?.id, read?.candidate.artifactId);
  const basisMatchesCurrent = basis && snapshotToProject(basis).project.script.prompt === props.project.script.prompt;
  const adoptionProblem = !basisMatchesCurrent ? "当前编辑稿与已读取原稿不同，请先保存并刷新核对，旧候选保留。" : read && basis ? dramaAdoptionProblem(scope, basis, read.candidate, eligibleReview) : "请先读取原候选与审校结论。";
  const pending = operation?.state === "pending";
  const currentCandidate = !!plan && !!read && !!plan.artifacts?.some(artifact => artifact.id === read.candidate.artifactId && dramaArtifactCurrent(plan, artifact));
  const currentShotCandidate = !!plan && !!shotRead && !!plan.artifacts?.some(artifact => artifact.id === shotRead.artifactId && dramaArtifactCurrent(plan, artifact));
  const shotAdopted = dramaAdoptionConfirmed(confirmedAdoption, plan?.id, shotRead?.artifactId);
  const shotAdoptionProblem = !basisMatchesCurrent ? "当前编辑稿与已读取原稿不同，请先保存并刷新核对。" : shotRead && basis ? dramaShotAdoptionProblem(scope, basis, shotRead, shotRequirement) : "请先读取原分镜候选。";
  const shotCandidateArtifact = plan && shotRead ? plan.artifacts?.find(row => row.id === shotRead.artifactId) : undefined;
  const shotCandidateTaskType = shotCandidateArtifact ? dramaArtifactType(shotCandidateArtifact) : "";
  const shotArtifactReport = shotCandidateArtifact ? (shotCandidateArtifact.report as Record<string, unknown> | undefined) ?? null : null;
  const shotReviseReport = shotCandidateTaskType === "shot.revise" ? shotArtifactReport : null;
  const shotReviseSoftCites = shotReviseReport !== null && shotReviseReport !== undefined
    ? dramaShotReviseResultCitesCandidateRead(shotReviseReport, shotRead?.payload)
    : true;
  const shotScriptSourceSoftCites = dramaScriptSourceResultSoftApplies(shotCandidateTaskType) && shotArtifactReport !== null
    ? dramaScriptSourceResultCitesRead(shotArtifactReport, shotRead?.payload)
    : true;
  const episodeCandidateArtifact = plan && read ? plan.artifacts?.find(row => row.id === read.candidate.artifactId) : undefined;
  const episodeCandidateTaskType = episodeCandidateArtifact ? dramaArtifactType(episodeCandidateArtifact) : "";
  const episodeArtifactReport = episodeCandidateArtifact ? (episodeCandidateArtifact.report as Record<string, unknown> | undefined) ?? null : null;
  const episodeReviseReport = episodeCandidateTaskType === "episode.revise" ? episodeArtifactReport : null;
  const episodeScriptSourceSoftCites = dramaScriptSourceResultSoftApplies(episodeCandidateTaskType) && episodeArtifactReport !== null
    ? dramaScriptSourceResultCitesRead(episodeArtifactReport)
    : true;
  const episodeWritingPlanBound = dramaEpisodeReviseWritingPlanBound(writingPlanContext, prepared)
    || (episodeReviseReport !== null && dramaEpisodeReviseResultEvidenceLists(episodeReviseReport).sourceRefIds.some(id => id === "writing-plan" || id === "writing-plan-review"));
  const episodeReviseSoftCites = episodeWritingPlanBound && episodeReviseReport !== null
    ? dramaEpisodeReviseResultCitesWritingPlanRead(episodeReviseReport)
    : true;
  const scriptReviewSoftCites = eligibleReview && dramaScriptReviewSoftAppliesToReview(eligibleReview)
    ? dramaScriptRecheckResultCitesCandidateRead(eligibleReview.report)
    : true;
  const budget = dramaTaskBudget(effectiveTaskType, !!writingPlanContext);
  const currentProfessional = !!plan && !!professionalRead && professionalArtifactCurrent(plan, professionalRead);
  const professionalReviews = plan && professionalRead?.report.taskType === 'professional.episode_writer' ? professionalReviewChoices(plan, professionalRead.artifact.taskId) : [];
  const professionalBridgeReview = bridgeReviewId ? professionalReviews.find(review => review.artifact.id === bridgeReviewId) : undefined;
  const professionalWriterSoftCites = professionalRead ? professionalWritingResultCitesSources(professionalRead) : true;
  const professionalReviewSoftCites = professionalBridgeReview ? professionalWritingResultCitesSources(professionalBridgeReview) : true;
  const professionalBridgeSoftCites = professionalWriterSoftCites && professionalReviewSoftCites;
  const reworkFindings = dramaReworkFindingsForTask(findings, plan, taskType, { professionalRead, writingPlanContext });
  const professionalReworkReady = dramaProfessionalReworkReady(findings, plan, professionalRead);
  const artifacts = plan?.artifacts ?? [];
  const memoryTargets = plan ? [...(plan.tasks ?? []).map(task => ({ taskId: task.id, generation: task.generation, runId: task.runId, label: task.spec.roleId })), ...artifacts.filter(artifact => !plan.tasks?.some(task => task.id === artifact.taskId && task.generation === artifact.generation && task.runId === artifact.runId)).map(artifact => ({ taskId: artifact.taskId, generation: artifact.generation, runId: artifact.runId, label: dramaTaskLabel(dramaArtifactType(artifact)) }))].filter((value, index, all) => all.findIndex(other => other.taskId === value.taskId && other.generation === value.generation && other.runId === value.runId) === index) : [];
  let handoff: ReturnType<DramaProductionClient["pendingHandoff"]> = null;
  try { if (plan) handoff = client.pendingHandoff(plan); } catch { /* The action path reports journal failures and refuses writes. */ }
  return <div ref={root} className="drama-rework-workspace" aria-label="文字返工与审校">
    <header className="drama-workspace-header" style={{ flexWrap: "wrap" }}><div><h2>文字返工与审校</h2><p>{props.project.script.title} · 原任务与候选保留在当前工程</p></div><FunctionHelp topic="script" compact /><button type="button" onClick={() => navigation && props.onReturnToTeam ? props.onReturnToTeam({ navigation, ...(navigationExecution ? { execution: navigationExecution } : {}) }) : props.onClose()}><ArrowLeft size={15} />{navigation && props.onReturnToTeam ? '返回项目协作' : '返回文稿'}</button></header>
    <p className="drama-note" role="note">{dramaSurfaceScopeNote()}</p>
    {navigation && <ProjectTeamCreativeContext navigation={navigation} included={navigationIncluded} problem={navigationProblem || navigationGoalProblem} busy={!!busy || !!pending} saved={navigationDraft.snapshot.saved}
      onInclude={() => void perform("核对事项范围", async () => { const snapshot = await verifyNavigation(); if (!snapshot) return; teamCreativeTaskGoal(navigation, snapshot, instruction); setBasis(snapshot); navigationDraft.client.setValue({ navigation, included: true }); setPrepared(null); setConfirmed(false); setHumanConfirmed(false); setNotice("事项范围已加入下一次准备，原要求草稿保留；没有执行模型或复制确认。"); })}
      onClear={() => { navigationDraft.client.setValue(null); setNavigationPreparedCommand(null); setNavigationExecution(null); setNavigationProblem(''); setPrepared(null); setConfirmed(false); setHumanConfirmed(false); }}
      onReturn={props.onReturnToTeam ? () => props.onReturnToTeam!({ navigation, ...(navigationExecution ? { execution: navigationExecution } : {}) }) : undefined} hasExecution={!!navigationExecution} />}
    <div className="drama-workspace-toolbar"><label>原制作计划<select aria-label="原制作计划" value={plan?.id ?? ""} disabled={!!busy || !!pending} onChange={event => void perform("读取计划", () => choosePlan(event.target.value))}><option value="">新建文字计划</option>{plans.map(value => <option key={value.id} value={value.id}>{value.spec.goal.slice(0, 48)} · {names[value.state] ?? value.state}</option>)}</select></label><button type="button" disabled={!!busy} onClick={() => void perform("刷新", () => refreshPlans(plan?.id))}><RefreshCw size={14} />刷新原任务</button></div>
    {error && <p className="drama-error" role="alert">{error}</p>}{notice && <p className="drama-notice" role="status">{notice}</p>}
    {restrictedPlans > 0 && <p className="drama-notice" role="status">另有 {restrictedPlans} 个原专业计划需要开发者权限，本次未加载；当前列表不代表完整历史。原计划、身份与权限保留。</p>}
    {navigationDraft.snapshot.error && <p className="drama-error" role="status">本机事项带入记录未能安全读取，原任务仍可查询；请保留当前输入。</p>}
    {navigation && prepared && navigationPreparedCommand !== prepared.commandId && <p className="drama-note" role="status">原准备没有绑定本次事项范围，请选择“重新准备”；查询原操作仍沿原编号，不重新派发。</p>}
    <EditorDraftStatus snapshot={localDraft.snapshot} onRestore={id => { localDraft.client.restore(id); const saved = localDraft.client.getSnapshot().value; if (saved) { edited.current++; localAtOpen.current = true; setTaskType(saved.taskType); setInstruction(saved.instruction); setStorySeriesSelection(saved.storySeriesSelection ?? null); setPrepared(null); setMemory(null); setConfirmed(false); setHumanConfirmed(false); } }} />
    {positionError && <p role="alert">{positionError}</p>}
    {operation && operation.state !== "rejected" && <div className="drama-operation"><span>{operation.state === "pending" ? "原操作待核对" : "原操作身份已保存"} · {operation.id.slice(0, 8)}</span><button type="button" disabled={!!busy} onClick={() => void perform("查询原操作", recover)}>查询原操作</button></div>}
    {handoff && <div className="drama-handoff"><p>{handoff.purpose === 'reviewed_writing_plan_v1' ? '原修稿任务已受理，写作方案与独审报告需逐份完成上下文签收。' : '原审校任务已受理，候选还需完成交接签收才能执行。'}</p><button type="button" disabled={!!busy || !!pending} onClick={() => void perform("交给审校", async () => { if (!plan || !handoff) return; const fresh = await client.readPlan(plan.id); const recipient = fresh.tasks?.find(task => task.id === handoff!.recipient.id); const artifact = fresh.artifacts?.find(artifact => artifact.id === handoff!.artifact.id); if (!recipient || !artifact) throw new DramaProductionError("stale", "原交接目标已变化，请刷新核对。"); await client.handoff(fresh, artifact, recipient, handoff.inputDigest, handoff.purpose); await refreshPlans(fresh.id); setNotice("原候选已完成交接核验与上下文签收，可继续核对原审校任务。"); })}>{handoff.purpose === 'reviewed_writing_plan_v1' ? '签收这份方案上下文' : '交给审校'}</button></div>}
    <div className="drama-workspace-body" data-draft-scroll="drama-body"><aside className="drama-task-sidebar"><h3>原任务</h3>{!plan && <details className="drama-tip"><summary>准备说明</summary><p className="drama-note">先准备当前稿件，再明确执行。后续候选和审校沿同一个计划继续。</p></details>}{plan?.tasks?.map(task => <article key={task.id} className="drama-task"><header><strong>{task.spec.roleId === "director" ? "导演" : task.spec.roleId === "script_reviewer" ? "剧本审校" : "编剧"}</strong><span>{names[task.state] ?? task.state}</span></header><p>{task.spec.goal}</p><small>第 {task.generation} 代 · {task.id.slice(0, 8)} · Run {task.runId.slice(0, 8)}</small>{task.reason && <p className="drama-note">{task.reason}</p>}{artifacts.filter(value => value.taskId === task.id).map(artifact => <div className="drama-task-artifact" data-artifact-id={artifact.id} key={artifact.id}><span>{(artifact.report?.memoryPayloadDeleted === true || artifact.report?.knowledgePayloadDeleted === true) ? "正文已清除" : dramaTaskLabel(dramaArtifactType(artifact))} · 第 {artifact.generation} 代{!dramaArtifactCurrent(plan, artifact) && " · 历史记录"}</span>{dramaPurgedCandidateRoute(scope, plan, artifact) ? <button type="button" disabled={!!busy} onClick={() => void perform("读取已遗忘候选身份", () => choosePurgedCandidate(artifact))}>查看已遗忘候选身份</button> : ["episode.draft", "episode.revise"].includes(dramaArtifactType(artifact)) && artifact.contractPassed ? <button type="button" disabled={!!busy} onClick={() => void perform("读取候选", () => chooseCandidate(artifact))}>查看差异候选</button> : ["shot.plan", "shot.revise"].includes(dramaArtifactType(artifact)) && artifact.contractPassed ? <button type="button" disabled={!!busy} onClick={() => void perform("读取导演分镜", () => chooseShotCandidate(artifact))}>查看导演分镜</button> : ['professional.episode_writer', 'professional.script_reviewer'].includes(dramaArtifactType(artifact)) && artifact.contractPassed ? <button type="button" disabled={!!busy} onClick={() => void perform('读取专业方案', () => chooseProfessional(artifact))}>查看专业方案与报告</button> : <details><summary>原产物报告</summary><pre>{JSON.stringify(artifact.report, null, 2)}</pre></details>}</div>)}</article>)}</aside>
      <main className="drama-review-main">
        {plan && <DramaCompletionPanel scope={scope} planId={plan.id} planRevision={plan.revision} />}
        {professionalRead && <>
          <DramaProfessionalWritingPreview read={professionalRead} />
          {!currentProfessional && <p className="drama-note" role="status">这份专业方案已不属于当前任务代次，仅供回看。请打开当前方案后继续。</p>}
          {professionalRead.report.taskType === 'professional.episode_writer' && <section className="drama-task-compose drama-professional-actions" aria-label="专业方案后续工序">
            <h3>沿这份方案继续</h3>
            <button type="button" disabled={!!busy || !!pending || !!prepared || !currentProfessional} onClick={() => changeTaskType('professional.script_reviewer')}>准备专业方案独审</button>
            <button type="button" disabled={!!busy || !!pending || !!prepared || !currentProfessional || !professionalReworkReady} onClick={() => changeTaskType('professional.episode_writer')}>沿原问题返工方案</button>
            <label>选择本计划的独审报告<select aria-label="专业方案独审报告" value={bridgeReviewId} disabled={!!busy || !!pending || !!prepared || !currentProfessional} onChange={event => { setBridgeReviewId(event.target.value); setWritingPlanContext(null); setConfirmed(false); }}>
              <option value="">请选择原独审报告</option>{professionalReviews.map(review => <option key={review.artifact.id} value={review.artifact.id}>第 {review.artifact.generation} 代独审 · {review.artifact.id.slice(0, 8)} · {review.report.payload.summary}</option>)}
            </select></label>
            {bridgeReviewId && professionalReviews.find(review => review.artifact.id === bridgeReviewId) && <DramaProfessionalWritingPreview read={professionalReviews.find(review => review.artifact.id === bridgeReviewId)!} />}
            <p className="drama-note">选择仅指定两份原产物。准备时由服务端核对同源、当前代次、完整独审和全部原问题闭合；未通过不会准备修稿。</p>
            {bridgeReviewId && <DramaProfessionalAdoptEvidenceNote cites={professionalBridgeSoftCites} />}
            <button type="button" disabled={!!busy || !!pending || !!prepared || !currentProfessional || !professionalReviews.some(review => review.artifact.id === bridgeReviewId)} onClick={() => { changeTaskType('episode.revise'); setRead(null); setShotRead(null); setWritingPlanContext({ schemaVersion: 1, artifactId: professionalRead.artifact.id, reviewArtifactId: bridgeReviewId }); setNotice('两份原产物已选为修稿上下文，尚未准备或执行；请核对下方要求和原稿。'); }}>将方案选入原稿修订</button>
          </section>}
        </>}
        {writingPlanContext && <section className="drama-execution-confirm" aria-label="选中的写作方案上下文"><h4>本次原稿修订的方案来源</h4><p className="drama-note">写作方案 {writingPlanContext.artifactId}<br />独审报告 {writingPlanContext.reviewArtifactId}</p><p>下方明确准备后，才核对并固定本次正文修订。原要求草稿保留。</p><p className="drama-note">已审方案上下文与沿原问题返工不能同时选用；移除方案上下文后才能勾选原问题。</p><button type="button" disabled={!!busy || !!pending || !!prepared} onClick={() => { setWritingPlanContext(null); setConfirmed(false); }}>移除方案上下文</button></section>}
{purgedCandidate && <section aria-label="已遗忘候选元数据"><h3>原候选正文已遗忘</h3><p>{purgedCandidate.knowledgePayloadDeleted ? "知识参考派生正文已清除。" : ""}{purgedCandidate.memoryPayloadDeleted ? "制作记忆及其派生私有正文已清除。" : ""}不能拿新条目重建这份候选、重新派发或采用。</p><p className="drama-note">候选 {purgedCandidate.artifactId} · 第 {purgedCandidate.generation} 代 · 原 Run {purgedCandidate.runId}</p>{purgedCandidate.adoptionCommandId && <p className="drama-note">原人工采用回执 {purgedCandidate.adoptionCommandId}。已保存到权威原稿的内容仍在原文稿中。</p>}</section>}{read && <><DramaCandidatePreview read={read} confirmed={adopted} writingPlanBound={episodeWritingPlanBound} reviseReport={episodeReviseReport} artifactReport={episodeArtifactReport} taskType={episodeCandidateTaskType} />{!currentCandidate && <p className="drama-note">这份产物已不属于当前任务代次，仅可查看；请读取当前候选。</p>}<section aria-label="候选独立复验"><h3>审校与独立复验</h3>{read.reviews.map(review => <DramaReviewResult key={review.artifactId} review={review} />)}{read.reviews.length === 0 && <p className="drama-note">这份候选还没有独立复验结果。使用下方“独立复验”准备原任务。</p>}</section>{adopted || read.adoption ? <p className="drama-adopted" role="status"><Check size={16} />{adopted ? "本次人工采用已完成服务端回读" : "这份候选曾人工采用，原回执已保留。"}</p> : <section className="drama-adoption" aria-label="人工采用"><h3>人工采用</h3>{adoptionProblem && <p className="drama-note">{adoptionProblem}</p>}{dramaScriptSourceResultSoftApplies(episodeCandidateTaskType) && episodeArtifactReport !== null && <DramaScriptSourceAdoptEvidenceNote cites={episodeScriptSourceSoftCites} />}{episodeWritingPlanBound && episodeReviseReport !== null && <DramaEpisodeReviseAdoptEvidenceNote cites={episodeReviseSoftCites} />}{eligibleReview && dramaScriptReviewSoftAppliesToReview(eligibleReview) && <DramaScriptRecheckAdoptEvidenceNote cites={scriptReviewSoftCites} />}<label><input type="checkbox" checked={humanConfirmed} disabled={!!busy || !!adoptionProblem || !currentCandidate || !!pending} onChange={event => setHumanConfirmed(event.target.checked)} />我已核对完整候选、差异和独立复验结论，采用到当前原稿。</label><button type="button" className="primary-button" disabled={!!busy || !!adoptionProblem || !humanConfirmed || !currentCandidate || !!pending} onClick={() => void perform("人工采用", async () => { if (!plan || !read || !eligibleReview) return; const before = source(latest.current.project); const snapshot = await saveBasis(before); const latestPlan = await client.readPlan(plan.id); const artifact = latestPlan.artifacts?.find(value => value.id === read.candidate.artifactId); if (!artifact) throw new DramaProductionError("stale", "原候选已移除，请刷新核对。"); const currentRead = await client.readCandidate(latestPlan, artifact); current(before); const review = currentRead.reviews.find(value => value.artifactId === eligibleReview.artifactId); if (!review) throw new DramaProductionError("review", "原复验已变化，请重新核对。"); const result = await client.adopt(latestPlan, currentRead, review, snapshot); await confirmSaved(result.revisions, { planId: latestPlan.id, artifactId: currentRead.candidate.artifactId }); setNotice("已采用到原稿并从服务端回读；原候选与审校记录保留。"); })}>采用到原稿并保存</button></section>}</>}
        {shotRead && <>
          <DramaShotCandidatePreview candidate={shotRead} confirmed={shotAdopted} reviseReport={shotReviseReport} artifactReport={shotArtifactReport} taskType={shotCandidateTaskType} />
          {!currentShotCandidate && <p className="drama-note">这份规划已不属于当前任务代次，仅可查看；请读取当前候选。</p>}
          {shotAdopted || shotRead.adoption ? <p className="drama-adopted" role="status"><Check size={16} />这份文字分镜已有人工采用记录；请在原画布查看普通镜头。</p> : <section className="drama-adoption" aria-label="人工采用导演分镜">
            <h3>采用到普通镜头编排</h3>
            <label style={{ flexDirection: "column", alignItems: "stretch", minWidth: 0 }}>分镜来源需求<select aria-label="分镜来源需求" style={{ width: "100%", minWidth: 0, maxWidth: "100%" }} value={shotRequirement} disabled={!!busy || !!pending || !currentShotCandidate} onChange={event => { setShotRequirement(event.target.value); setHumanConfirmed(false); }}><option value="">请选择原稿中的有效需求</option>{shotRead.requirementChoices.map(requirement => <option key={requirement.id} value={requirement.id}>{requirement.text} · {requirement.id.slice(0, 8)}</option>)}</select></label>
            {shotAdoptionProblem && <p className="drama-note">{shotAdoptionProblem}</p>}
            {dramaScriptSourceResultSoftApplies(shotCandidateTaskType) && shotArtifactReport !== null && <DramaScriptSourceAdoptEvidenceNote cites={shotScriptSourceSoftCites} />}{shotReviseReport !== null && <DramaShotReviseAdoptEvidenceNote cites={shotReviseSoftCites} />}
            <p className="drama-note">仅支持尚未应用镜头的同一场景需求，首次保存 1–6 镜；已有镜头不覆盖、不追加。缺少有效需求时，先回文稿标记分镜来源再重新准备。</p>
            <label><input type="checkbox" checked={humanConfirmed} disabled={!!busy || !!pending || !!shotAdoptionProblem || !currentShotCandidate} onChange={event => setHumanConfirmed(event.target.checked)} />我已核对完整导演规划、来源需求及执行阻塞，明确保存为普通镜头编排。</label>
            <button type="button" className="primary-button" disabled={!!busy || !!pending || !!shotAdoptionProblem || !humanConfirmed || !currentShotCandidate} onClick={() => void perform("采用导演分镜", adoptShotCandidate)}>采用导演分镜并保存</button>
          </section>}
        </>}
        {plan && <section aria-label="各代实际记忆记录"><h3>任务制作记忆追踪</h3>{memoryTargets.map(task => <div key={`${task.taskId}:${task.generation}`}><p className="drama-note">{task.label} · 第 {task.generation} 代</p><DramaProjectMemoryUsage scope={scope} planId={plan.id} taskId={task.taskId} generation={task.generation} runId={task.runId} /></div>)}</section>}
        <DramaProjectMemoryPanel key={`memory:${scope.workspaceId}:${scope.userId}:${scope.projectId}:${scope.branchId}:${scope.targetId}:${privateAccessEpoch}`} scope={scope} taskType={effectiveTaskType} goal={taskGoal} basisKey={sourceFingerprint} disabled={!!busy || !!pending || !!prepared} onSelection={setMemory} onAccessDenied={clearPrivate} readPolicy={professionalPolicy} onMemoryChanged={async () => { const originalId = plan?.id; clearTaskRead(); await refreshPlans(originalId, false); }} />
        {plan && <section aria-label="各代实际知识记录"><h3>任务知识输入追踪</h3>{memoryTargets.map(task => <div key={`${task.taskId}:${task.generation}`}><p className="drama-note">{task.label} · 第 {task.generation} 代</p><DramaProjectKnowledgeUsage scope={scope} planId={plan.id} taskId={task.taskId} generation={task.generation} runId={task.runId} /></div>)}</section>}
        <DramaProjectKnowledgePanel key={`knowledge:${scope.workspaceId}:${scope.userId}:${scope.projectId}:${scope.branchId}:${scope.targetId}:${privateAccessEpoch}`} scope={scope} taskType={effectiveTaskType} goal={taskGoal} basisKey={sourceFingerprint} disabled={!!busy || !!pending || !!prepared} onSelection={setKnowledge} onAccessDenied={clearPrivate} readPolicy={professionalPolicy} />
        <StorySeriesPicker scope={{projectId:scope.projectId,branchId:scope.branchId}} targetId={scope.targetId} selection={storySeriesSelection} onSelection={value=>{setStorySeriesSelection(value);setPrepared(null);setConfirmed(false);setHumanConfirmed(false);}} disabled={!!busy||!!pending||!!prepared}/>
        {isLegacyContextTask(taskType) && <DramaTaskPlanPanel key={`${localKey}:${navigationKey}`} scope={scope} contextKey={navigationKey} basisKey={JSON.stringify([sourceFingerprint,plan?.id,plan?.revision,navigationIncluded,read?.candidate.artifactId])} initialGoal={instruction} initialTaskType={taskType} disabled={!!busy||!!pending||!!prepared} outputs={(plan?.artifacts??[]).filter(artifact=>dramaArtifactCurrent(plan!,artifact)).map(artifact=>({taskId:artifact.taskId,generation:artifact.generation,artifactId:artifact.id,label:`${dramaTaskLabel(dramaArtifactType(artifact))} · ${artifact.id.slice(0,8)}`}))} onValidate={validateTaskPlan} onSelection={selectPlanStep}/>}
        {planChoice&&<section className="drama-execution-confirm" aria-label="本次选中工序"><h4>{planChoice.selection.selectedLocalId} · {dramaTaskLabel(planChoice.taskType)}</h4><details className="drama-tip"><summary>准备按钮说明</summary><p className="drama-note">下方准备按钮将使用这一步的完整要求。本页原要求草稿保留，退出工序选择后恢复。</p></details><p style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{planChoice.goal}</p></section>}
        <section className="drama-task-compose" aria-label="准备文字任务"><h3>{plan ? "沿原计划继续" : "准备当前原稿"}</h3><button type="button" disabled={!!busy || !!pending || !!prepared || !!planChoice} onClick={() => changeTaskType("shot.plan")}>导演分镜</button><label>工作类型<select aria-label="文字工作类型" value={taskType} disabled={!!busy || !!pending || !!prepared || !!planChoice} onChange={event => changeTaskType(event.target.value as DramaWorkflowTaskType)}><option value="episode.revise">局部返工 · 差异候选</option><option value="episode.draft">草拟全文候选</option><option value="script.audit">剧本审校</option><option value="script.recheck">独立复验</option><option value="shot.plan">导演分镜规划</option><option value="shot.revise">导演分镜修订候选</option><option value="professional.episode_writer">专业写作方案</option><option value="professional.script_reviewer">专业方案独审与复验</option></select></label>{(taskType === "episode.revise" || taskType === "professional.episode_writer") && reworkFindings.length > 0 && <fieldset className="drama-rework-findings"><legend>沿原问题返工</legend>{reworkFindings.map(finding => <label key={finding.id}><input type="checkbox" checked={selectedFindings.includes(finding.id)} disabled={!!busy || !!prepared || !!pending || finding.resolved || !finding.targetTaskId} onChange={event => setSelectedFindings(ids => event.target.checked ? [...ids, finding.id] : ids.filter(id => id !== finding.id))} /><span>{text(finding.finding.code)} · {text(finding.finding.expectedChange) || text(finding.finding.description)}{Array.isArray(finding.finding.anchorIds) && <small>方案字段：{finding.finding.anchorIds.filter((value): value is string => typeof value === 'string').join('、')}</small>}{finding.resolved ? "（已有复验决定）" : !finding.targetTaskId ? "（尚无可返工目标）" : ""}</span></label>)}<p className="drama-note">{dramaReworkFindingsNote(taskType)}</p></fieldset>}<label>本次要求<textarea data-draft-field="drama-instruction" aria-label="文字返工要求" rows={4} maxLength={4000} value={instruction} disabled={!!busy || !!pending || !!prepared || !!planChoice} onChange={event => { edited.current++; setInstruction(event.target.value); }} /></label>{(taskType === "script.audit" || taskType === "script.recheck") && <p className="drama-note" data-testid="script-review-prepare-note">{dramaScriptReviewPrepareNote(!!read)}{read && read.candidate.findingIds.length > 0 ? ` 当前候选含 ${read.candidate.findingIds.length} 项原问题的持久身份。` : ""}</p>}{taskType === "shot.revise" && <p className="drama-note">{dramaShotRevisePrepareNote(!!(shotRead || planChoice))}</p>}{dramaScriptSourcePrepareApplies(taskType) && <p className="drama-note" data-testid="script-source-prepare-note">{dramaScriptSourcePrepareNote(taskType)}</p>}{professionalWritingRequiresInputRead({ request: { taskType } }) && <p className="drama-note" data-testid="professional-prepare-note">{professionalWritingPrepareNote(taskType)}</p>}{shotRead && taskType === "shot.revise" && (() => { const summary = dramaShotReviseCandidateSummary(shotRead); return <p className="drama-note" aria-label="先验分镜摘要">先验分镜 {summary.artifactId} · 第 {summary.generation} 代 · {summary.shotCount} 镜 · 阻塞 {summary.blockerCount} · 待决 {summary.openDecisionCount}</p>; })()}{prepared && dramaShotReviseRequiresDirectorInputRead(prepared) && shotRead && !dramaShotReviseBindingMatches(prepared, shotRead) && <p className="drama-note" role="status">candidate-source 与当前打开分镜不一致或缺少冻结资源，请重新准备。</p>}<details className="drama-tip"><summary>工序流程说明</summary><p className="drama-note">{taskType.startsWith("professional.") ? "专业岗位先提交方案与独审记录。原问题沿原任务代次返工，完整复验后才能选入另一次正文修订。" : taskType.startsWith("shot.") ? "导演提出文字分镜，先审阅完整规划及来源需求，再明确采用；不执行任何媒体。" : "编剧提出候选，审校给出结论；通过后仍由你明确采用。"}</p></details>{prepared ? <div className="drama-execution-confirm" aria-label="文字执行确认"><h4>本次执行范围</h4><p>{dramaTaskLabel(prepared.request.taskType)} · 原稿修订 {prepared.frozen.objectRevision}</p><DramaExecutionSummary prepared={prepared} />{dramaScriptReviewRequiresCandidateRead(prepared) && <p className="drama-note" role="status" data-testid="script-review-input-read-guidance">{dramaScriptReviewInputReadGuidance()}</p>}<label><input type="checkbox" checked={confirmed} disabled={!!busy || !!pending} onChange={event => setConfirmed(event.target.checked)} />确认以上原稿、要求与调用额度</label><div><button type="button" className="primary-button" disabled={!!busy || !confirmed || !!pending || !!navigationDraft.snapshot.error || !!navigation && navigationPreparedCommand !== prepared.commandId} onClick={() => void perform("执行文字任务", execute)}>确认并执行文字任务</button><button type="button" disabled={!!busy || !!pending} onClick={() => { setPrepared(null); setConfirmed(false); }}>重新准备</button></div></div> : <><p className="drama-budget">准备将读取当前生效岗位限制。{taskType.startsWith("shot.") ? "导演规划最多" : "本页原请求上限为最多"} {budget.maxSteps} 次、每次 {budget.maxOutputTokens.toLocaleString()} 输出 token，上限受当前岗位策略收窄；实际范围以准备回执为准，确认后才执行。</p><button type="button" className="secondary-button" disabled={!!busy || !taskGoal.trim() || !!pending || !!read && !currentCandidate || !!shotRead && !currentShotCandidate || taskType === "shot.revise" && !planChoice && !currentShotCandidate} onClick={() => void perform("准备", prepare)}>准备并核对执行范围</button></>}</section>
      </main></div>{busy && <div className="drama-busy" role="status"><LoaderCircle size={14} className="is-spinning" />{busy}…</div>}
  </div>;
}
