"use client";

import { useEffect, useRef, useState } from "react";
import { Check, LoaderCircle, RefreshCw, Sparkles } from "lucide-react";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import type { Project } from "@/lib/studio";
import { applyCreationSkillProposal, creationSkillFingerprint, creationSkillName, type CreationSkillId, type CreationSkillProposal } from "@/lib/orafo/creation-skills";
import { CreationSkillRunError, markCreationSkillJob, readCreationSkillJob, requestCreationSkill, type CreationSkillJob } from "@/lib/orafo/creation-skill-run";
import "./creation-skill-panel.css";

export type CreationSkillPanelProps = {
  project: Project;
  branchId: string;
  skillId: CreationSkillId | null;
  scope: string;
  initialInstruction?: string;
  onClose: () => void;
  onPrepare: () => Promise<Project>;
  onApply: (next: Project, sourceFingerprint: string, proposal: CreationSkillProposal) => Promise<void>;
};

/** Only caller-authored, fixed messages belong in this user-facing error. */
export class CreationSkillApplyError extends Error {
  constructor(message: string) { super(message); this.name = "CreationSkillApplyError"; }
}

const DEFAULT_INSTRUCTIONS: Record<CreationSkillId, string> = {
  "script-rewrite": "保留情节和人物事实，打磨当前剧本里的对白，保持其他原文。",
  "cast-sheet": "依据当前剧本整理角色与场景视觉设定，保留已有身份与明确画风。",
  "shot-prompt": "依据当前剧本及已有角色、场景设计导演分镜，保留故事与空间连续性。",
};
// Unsent requirements survive closing this panel in the current page only.
// Account, workspace, project, branch and skill all participate in the key.
const instructionDrafts = new Map<string, string>();

function needsOriginal(job: CreationSkillJob | null) {
  return job !== null && (job.state === "prepared" || job.state === "pending" || job.state === "succeeded" || job.state === "applied");
}

function initialJob(scope: string, projectId: string, skillId: CreationSkillId) {
  try { return readCreationSkillJob(scope, projectId, skillId); }
  catch { return null; }
}

/** Preview stays text-only. It never renders model-authored HTML or media. */
export function CreationSkillPreview({ proposal, project, adopted = false }: { proposal: CreationSkillProposal; project: Project; adopted?: boolean }) {
  const name = (id: string, kind: "character" | "scene") => (kind === "character" ? project.characters : project.scenes).find(card => card.id === id)?.title ?? id;
  return <section className="creation-skill-preview" aria-label="待审方案">
    <div className="creation-skill-preview-heading"><h3>{adopted ? "已采用方案" : "待审方案"}</h3><span>{adopted ? "已采用" : "尚未采用"}</span></div>
    <p className="creation-skill-reply">{proposal.reply}</p>
    {proposal.issues.length > 0 && <div className="creation-skill-issues" role="status"><strong>需要先处理</strong><ul>{proposal.issues.map((issue, index) => <li key={index}>{issue}</li>)}</ul></div>}
    {proposal.skillId === "script-rewrite" && <ol className="creation-skill-changes">{proposal.replacements.map((change, index) => <li key={index}>
      <h4>对白 {index + 1}</h4>
      <div className="creation-skill-compare"><section><span>原句</span><p>{change.before}</p></section><section><span>改后</span><p>{change.after}</p></section></div>
    </li>)}</ol>}
    {proposal.skillId === "cast-sheet" && <div className="creation-skill-cards">
      {(["characters", "scenes"] as const).map(kind => proposal[kind].map((card, index) => <article key={`${kind}:${card.id ?? index}`}>
        <header><h4>{card.title}</h4><span>{card.id ? "更新" : "新增"}{kind === "characters" ? "角色" : "场景"}</span></header>
        <p>{card.prompt}</p>
      </article>))}
    </div>}
    {proposal.skillId === "shot-prompt" && <ol className="creation-skill-changes">{proposal.shots.map((shot, index) => <li key={shot.id ?? index}>
      <header><h4>{index + 1}. {shot.title}</h4><span>{shot.id ? "更新分镜" : "新增分镜"} · {shot.duration} 秒</span></header>
      <p>{shot.prompt}</p>
      <dl className="creation-skill-shot-facts"><div><dt>运镜</dt><dd>{shot.movement || "固定镜头"}</dd></div><div><dt>角色</dt><dd>{shot.characters.map(id => name(id, "character")).join("、") || "无角色"}</dd></div><div><dt>场景</dt><dd>{shot.scenes.map(id => name(id, "scene")).join("、") || "无场景"}</dd></div></dl>
    </li>)}</ol>}
  </section>;
}

function CreationSkillPanelBody(props: Omit<CreationSkillPanelProps, "skillId"> & { skillId: CreationSkillId }) {
  const draftKey = `${props.scope}:${props.project.id}:${props.branchId}:${props.skillId}`;
  const [job, setJob] = useState<CreationSkillJob | null>(() => initialJob(props.scope, props.project.id, props.skillId));
  const [instruction, setInstruction] = useState(() => needsOriginal(job) ? job!.instruction : props.initialInstruction?.trim() || (instructionDrafts.get(draftKey) ?? DEFAULT_INSTRUCTIONS[props.skillId]));
  const [proposal, setProposal] = useState<CreationSkillProposal | null>(null);
  const [sourceFingerprint, setSourceFingerprint] = useState<string | null>(null);
  const [busy, setBusy] = useState<"generate" | "recover" | "save" | null>(null);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(job?.state === "applied");
  const [retryProject, setRetryProject] = useState<Project | null>(null);
  const active = useRef(true);
  const lock = useRef(false);
  const controller = useRef<AbortController | null>(null);
  const projectRef = useRef(props.project);
  const textarea = useRef<HTMLTextAreaElement>(null);
  projectRef.current = props.project;
  useEffect(() => {
    active.current = true;
    return () => {
      active.current = false;
      controller.current?.abort();
    };
  }, []);

  const currentFingerprint = creationSkillFingerprint(props.project);
  const retryFingerprint = retryProject ? creationSkillFingerprint(retryProject) : null;
  const stale = sourceFingerprint !== null && currentFingerprint !== sourceFingerprint && currentFingerprint !== retryFingerprint;
  const original = needsOriginal(job);
  const missingScript = !props.project.script.prompt.trim();
  const applyAllowed = proposal !== null && proposal.issues.length === 0 && sourceFingerprint !== null && !stale && !saved;

  async function run(recover: boolean) {
    if (lock.current) return;
    const resume = recover ? job : null;
    if (recover && !resume || !recover && original) return;
    lock.current = true;
    const requestController = new AbortController();
    controller.current = requestController;
    setBusy(recover ? "recover" : "generate");
    setError("");
    setSaved(false);
    try {
      const project = recover ? projectRef.current : await props.onPrepare();
      if (!active.current || requestController.signal.aborted) return;
      if (project.id !== props.project.id) throw new Error("project-changed");
      const fingerprint = creationSkillFingerprint(project);
      setSourceFingerprint(fingerprint);
      setProposal(null);
      setRetryProject(null);
      const result = await requestCreationSkill({
        project, branchId: props.branchId, skillId: props.skillId,
        instruction: resume?.instruction ?? instruction.trim(),
        scope: props.scope, signal: requestController.signal, ...(resume ? { resume } : {}),
        onJob: next => { if (active.current && !requestController.signal.aborted) setJob(next); },
      });
      if (!active.current || requestController.signal.aborted) return;
      setJob(result.job);
      setProposal(result.proposal);
      setSaved(false);
    } catch (cause) {
      if (!active.current || requestController.signal.aborted) return;
      setError(cause instanceof CreationSkillRunError || cause instanceof CreationSkillApplyError ? cause.message : recover ? "暂时无法核对原任务，任务记录已保留。" : "本次没有完成，请先核对项目保存状态与原任务记录。");
      try {
        const stored = readCreationSkillJob(props.scope, props.project.id, props.skillId);
        if (stored) setJob(stored);
      } catch { /* A damaged journal never authorizes another submission. */ }
    } finally {
      if (controller.current === requestController) controller.current = null;
      lock.current = false;
      if (active.current) setBusy(null);
    }
  }

  async function adopt() {
    if (lock.current || !applyAllowed || !proposal || sourceFingerprint === null) return;
    lock.current = true;
    setBusy("save");
    setError("");
    try {
      // Cache this exact draft before saving. A failed save may leave the local
      // draft in place; retrying must never allocate a second set of node IDs.
      const next = retryProject ?? applyCreationSkillProposal(projectRef.current, proposal, sourceFingerprint);
      setRetryProject(next);
      await props.onApply(next, sourceFingerprint, proposal);
      if (job) {
        try {
          const updated = markCreationSkillJob(props.scope, job, "applied");
          if (active.current) setJob(updated);
        } catch {
          if (active.current) setError("工程已保存，但任务记录暂未更新。请先核对工程，不要重复采用。");
        }
      }
      if (active.current) setSaved(true);
    } catch (cause) {
      if (active.current) setError(cause instanceof CreationSkillApplyError ? cause.message : "尚未确认保存成功，候选和当前草稿已保留。核对后可重试保存，不会重新生成。");
    } finally {
      lock.current = false;
      if (active.current) setBusy(null);
    }
  }

  function makeAnother() {
    if (lock.current || !job || job.state !== "succeeded" && job.state !== "applied") return;
    try {
      const updated = markCreationSkillJob(props.scope, job, "dismissed");
      setJob(updated);
      setProposal(null);
      setSourceFingerprint(null);
      setRetryProject(null);
      setSaved(false);
      setError("");
      if (props.initialInstruction?.trim()) setInstruction(props.initialInstruction.trim());
    } catch {
      setError("原任务记录暂时无法更新，没有开始新的生成。");
    }
  }

  return <DialogContent className="canvas-surface canvas-modal creation-skill-panel" onOpenAutoFocus={event => { event.preventDefault(); textarea.current?.focus(); }}>
    <DialogHeader><DialogTitle>{creationSkillName(props.skillId)}</DialogTitle><DialogDescription>当前工程 · {props.project.title}</DialogDescription></DialogHeader>
    <div className="creation-skill-panel-body">
      <p className="creation-skill-intro">根据当前剧本和已有设定生成文字候选，审阅后再采用到正文或卡片。运行记录和文字候选会随原任务保存。</p>
      <label className="creation-skill-input-label" htmlFor="creation-skill-instruction"><span>这次的要求</span><span>{instruction.length} / 4000</span></label>
      <textarea ref={textarea} id="creation-skill-instruction" value={instruction} maxLength={4000} rows={4} disabled={busy !== null || original} onChange={event => {
        setInstruction(event.target.value);
        instructionDrafts.set(draftKey, event.target.value);
        if (instructionDrafts.size > 64) instructionDrafts.delete(instructionDrafts.keys().next().value!);
      }} />
      {missingScript && <p className="creation-skill-note">先在当前工程写下需要处理的剧本，再使用这项技能。</p>}
      {!props.branchId && <p className="creation-skill-note">项目分支尚未准备好，请先完成保存。</p>}
      {job && <div className="creation-skill-job"><span>{job.state === "applied" ? "已采用" : job.state === "dismissed" ? "原方案已保留" : job.state === "failed" ? "原方案未完成" : job.state === "succeeded" ? "原任务已返回" : "原任务待核对"}</span><code>{job.runId}</code>{original && <p>保留原任务编号；查询只读取原结果，不会重新生成。</p>}{job.state === "failed" && <p>再次生成会创建新任务并单独计费；原任务编号保留。</p>}</div>}
      {error && <p className="creation-skill-error" role="alert">{error}</p>}
      {proposal && <CreationSkillPreview proposal={proposal} project={props.project} adopted={saved} />}
      {stale && <p className="creation-skill-note" role="status">剧本或相关设定已经改变，这份旧方案不能直接采用。候选仍保留供核对。</p>}
      {saved && <p className="creation-skill-saved" role="status"><Check size={15} />已采用并保存到当前工程</p>}
    </div>
    <footer className="creation-skill-panel-footer">
      <p>图片、声音与视频继续通过原制作入口生成。</p>
      <div>
        <button type="button" className="secondary-button" onClick={props.onClose}>{busy === "generate" || busy === "recover" ? "停止等待并关闭" : "关闭"}</button>
        {job && (job.state === "succeeded" || job.state === "applied") && <button type="button" className="secondary-button" disabled={busy !== null} onClick={makeAnother}>保留原记录，另做方案</button>}
        {proposal && !saved && <button type="button" className="primary-button" disabled={busy !== null || !applyAllowed} onClick={() => { void adopt(); }}>{busy === "save" ? <LoaderCircle size={14} className="creation-skill-spinner" /> : <Check size={14} />}{retryProject ? "重试保存" : "采用并保存"}</button>}
        {!proposal && original && job?.state !== "applied" && <button type="button" className="primary-button" disabled={busy !== null} onClick={() => { void run(true); }}>{busy === "recover" ? <LoaderCircle size={14} className="creation-skill-spinner" /> : <RefreshCw size={14} />}查询原任务</button>}
        {!original && !proposal && <button type="button" className="primary-button" disabled={busy !== null || missingScript || !props.branchId || !instruction.trim() || instruction.length > 4000} onClick={() => { void run(false); }}>{busy === "generate" ? <LoaderCircle size={14} className="creation-skill-spinner" /> : <Sparkles size={14} />}{job?.state === "failed" ? "明确生成新候选" : "生成待审方案"}</button>}
      </div>
    </footer>
  </DialogContent>;
}

export function CreationSkillPanel(props: CreationSkillPanelProps) {
  return <Dialog open={props.skillId !== null} onOpenChange={open => { if (!open) props.onClose(); }}>
    {props.skillId && <CreationSkillPanelBody key={`${props.scope}:${props.project.id}:${props.branchId}:${props.skillId}`} {...props} skillId={props.skillId} />}
  </Dialog>;
}
