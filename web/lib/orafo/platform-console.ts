import { api, OrafoApiError } from "./http";
import { readExecutionSummary, readTargetSnapshot, recordedString } from "./generation-source";
import type { Capability, Usage } from "./runtime";
import { readConsoleObservations, type ConsoleObservationPacket } from './console-observations';
import { getSessionScope } from './session-scope';
import {
  buildConsoleSampleCoverage,
  consoleSampleCoverageLines,
  mergeConsoleSampleRuns,
  type ConsoleSampleCoverage,
  type ConsoleSampleProjectRead,
} from './platform-console-sample-coverage';
import { formatPresentCount } from './missing-not-zero';

export const CONSOLE_PROJECT_LIMIT = 24;
export const CONSOLE_RUN_LIMIT = 200;

export type ConsoleDepth = "admin" | "developer";
export type ConsoleOutcome = "open" | "succeeded" | "failed" | "unknown" | "cancelled";
export type Probe = "ready" | "down" | "unread";

const UNKNOWN_CODES = new Set(["PROVIDER_OUTCOME_UNKNOWN", "PROVIDER_RECONCILE_REQUIRED"]);
const ROLES = new Set(["owner", "editor", "reviewer", "viewer"]);

const STATE_LABEL: Record<string, string> = {
  queued: "排队",
  running: "执行中",
  waiting_input: "等待输入",
  waiting_approval: "等待确认",
  waiting_external: "结果未知",
  pausing: "正在暂停",
  paused: "已暂停",
  cancel_requested: "正在取消",
  cancelled: "已取消",
  succeeded: "已完成",
  failed: "已确认失败",
  interrupted: "已中断",
};

const MODALITY_LABEL: Record<string, string> = {
  image: "图片",
  text: "文本",
  speech: "配音",
  video: "视频",
};

const AUDIT_LABEL: Record<string, string> = {
  "member.update": "成员变更",
  "invitation.create": "发出邀请",
  "invitation.revoke": "收回邀请",
  "invitation.accept": "接受邀请",
  "message.publish": "发出消息",
  "message.archive": "归档消息",
};

export type ParameterBudget = {
  maxSteps: number;
  maxImages: number;
  maxVideos: number;
  maxAudio: number;
  maxDurationSeconds: number;
};

export type ParameterExecution = {
  id: string;
  projectId: string;
  workspaceId?: string;
  actorId?: string;
  branchId?: string;
  projectName: string;
  objectId?: string;
  modality: string;
  modalityLabel: string;
  state: string;
  stateLabel: string;
  outcome: ConsoleOutcome;
  grade: string;
  createdAt: string;
  updatedAt: string;
  reasonCode?: string;
  reasonLabel: string;
  nextAction: string;
  artifactCount: number;
  hasTextResult: boolean;
  referenceCount: number;
  localEdit: boolean;
  goalLength: number;
  targetRevision?: number;
  planRevision?: number;
  budget?: ParameterBudget;
  providerModel?: string;
  providerAdapter?: string;
  operationId?: string;
  providerRequestId?: string;
  speechVoice?: string;
  speechLanguage?: string;
  speechLength?: number;
  videoSeconds?: number;
  videoResolution?: string;
  videoRatio?: string;
};

export type PreviewLine = { label: string; value: string };

export type AuditEntry = {
  id: string;
  at: string;
  label: string;
  change: string;
};

export type ConsoleMetrics = {
  total: number;
  open: number;
  succeeded: number;
  failed: number;
  unknown: number;
  cancelled: number;
  byModality: { label: string; count: number }[];
  byGrade: { label: string; count: number }[];
  oldestUnknown: string | null;
};

export type ReleaseRecord = {
  release: string;
  commit: string;
  dirty: boolean | null;
  migrationHead: string;
  migration: "available" | "unavailable";
  commandSchema: number;
  apiPrefix: string;
  priceCatalog: string;
  display: string;
};

export type ConsoleSnapshot = {
  observations?: ConsoleObservationPacket | null;
  healthLive: Probe;
  healthReady: Probe;
  release: ReleaseRecord | null;
  durableExecution: boolean | null;
  capabilities: Capability[] | null;
  usage: Usage | null;
  runs: ParameterExecution[];
  audits: AuditEntry[] | "forbidden" | "unread";
  projectNote: string | null;
  runNote: string | null;
  sampleCoverage: ConsoleSampleCoverage | null;
  mockEnvironment: boolean;
};

function own(source: unknown, key: string): unknown {
  return source && typeof source === "object" && !Array.isArray(source) && Object.prototype.hasOwnProperty.call(source, key)
    ? (source as Record<string, unknown>)[key] : undefined;
}

function boundedInt(value: unknown, max: number): number | undefined {
  return typeof value === "number" && Number.isSafeInteger(value) && value >= 0 && value <= max ? value : undefined;
}

function reasonCode(value: unknown): string | undefined {
  const code = /^([A-Za-z0-9_]+)(?::|$)/.exec(typeof value === "string" ? value : "")?.[1];
  return code && code.length <= 80 ? code : undefined;
}

function clip(value: string | undefined, max = 64): string | undefined {
  return value && value.length <= max ? value : undefined;
}

function clock(value: unknown): string {
  return typeof value === "string" && Number.isFinite(Date.parse(value)) ? value : "";
}

function modalityOf(value: unknown): string {
  return value === "image" || value === "text" || value === "speech" || value === "video" ? value : "other";
}

function outcomeOf(state: string, code?: string): ConsoleOutcome {
  if ((code !== undefined && UNKNOWN_CODES.has(code)) || state === "waiting_external") return "unknown";
  if (state === "succeeded") return "succeeded";
  if (state === "failed" || state === "interrupted") return "failed";
  if (state === "cancelled") return "cancelled";
  return "open";
}

function reasonLabel(outcome: ConsoleOutcome, code?: string): string {
  if (outcome === "unknown") return "结果未知";
  if (code === "DEV_CAP_REACHED") return "已达到开发期图片上限";
  if (code === "PROVIDER_NOT_CONFIGURED") return "模型还没有配置";
  if (code === "CAPABILITY_UNAVAILABLE") return "这项能力还没有就绪";
  if (code === "CONTROL_UNSUPPORTED" || code === "IMAGE_REFERENCE_SIZE_UNSUPPORTED" || code === "REQUEST_INVALID") return "有参数未被接受";
  if (outcome === "failed") return code ? "已确认失败" : "失败原因未记录";
  if (outcome === "cancelled") return "已取消";
  if (outcome === "succeeded") return "已完成";
  return "仍在进行";
}

function nextAction(outcome: ConsoleOutcome, state: string): string {
  if (outcome === "unknown") return "先查询这次运行，确认供应商是否已经接单。这里不重新发送。";
  if (outcome === "failed") return "失败已经确认。若要重做，回到项目里对这一项发起，这里不重新发送。";
  if (outcome === "cancelled") return "这次已经取消。";
  if (outcome === "succeeded") return "结果已写回项目。是否采用在作品里决定。";
  if (state === "waiting_input" || state === "waiting_approval") return "这次还在等操作。回到项目里继续。";
  return "制作仍在进行。回到项目里看进度。";
}

function budgetOf(value: unknown): ParameterBudget | undefined {
  const maxSteps = boundedInt(own(value, "maxSteps"), 32);
  const maxImages = boundedInt(own(value, "maxImages"), 32);
  const maxVideos = boundedInt(own(value, "maxVideos"), 32);
  const maxAudio = boundedInt(own(value, "maxAudio"), 32);
  const maxDurationSeconds = boundedInt(own(value, "maxDurationSeconds"), 86400);
  if (maxSteps === undefined || maxImages === undefined || maxVideos === undefined || maxAudio === undefined || maxDurationSeconds === undefined) return undefined;
  return { maxSteps, maxImages, maxVideos, maxAudio, maxDurationSeconds };
}

function gradeOf(input: {
  modality: string;
  modalityLabel: string;
  size?: string;
  budget?: ParameterBudget;
  referenceCount: number;
  localEdit: boolean;
  videoSeconds?: number;
  videoResolution?: string;
  videoRatio?: string;
}): string {
  const parts = [input.modalityLabel];
  if (input.size) parts.push(input.size);
  if (input.videoSeconds !== undefined) parts.push(`${input.videoSeconds} 秒`);
  if (input.videoResolution) parts.push(input.videoResolution);
  if (input.videoRatio) parts.push(input.videoRatio);
  if (input.modality === "image" && input.budget && input.budget.maxImages > 0) parts.push(`${input.budget.maxImages} 张`);
  if (input.modality === "text" && input.budget) parts.push(`${input.budget.maxSteps} 步`);
  if (input.budget && input.budget.maxVideos > 0) parts.push(`${input.budget.maxVideos} 段`);
  if (input.budget && input.budget.maxAudio > 0) parts.push(`${input.budget.maxAudio} 句`);
  if (input.referenceCount > 0) parts.push(`${input.referenceCount} 张参考`);
  if (input.localEdit) parts.push("局部重绘");
  return parts.join(" · ");
}

export function formatConsoleTime(iso: string): string {
  const time = Date.parse(iso);
  if (!Number.isFinite(time)) return "时间未记录";
  return new Intl.DateTimeFormat("zh-CN", { month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit", hourCycle: "h23", timeZone: "Asia/Shanghai" }).format(time);
}

export type ActivityNotice = {
  id: string;
  projectId: string;
  projectName: string;
  headline: string;
  detail: string;
  at: string;
};

export function activityNotices(runs: ParameterExecution[], limit = 8): ActivityNotice[] {
  const unfinished = (run: ParameterExecution) => run.outcome === "open" || run.outcome === "unknown";
  return [...runs]
    .filter((run) => run.id && run.projectId)
    .sort((a, b) => {
      const rank = Number(unfinished(b)) - Number(unfinished(a));
      if (rank) return rank;
      return Date.parse(b.updatedAt || "0") - Date.parse(a.updatedAt || "0");
    })
    .slice(0, limit)
    .map((run) => ({
      id: run.id,
      projectId: run.projectId,
      projectName: run.projectName || "未命名项目",
      headline: `${run.modalityLabel} · ${run.stateLabel}`,
      detail: run.nextAction,
      at: run.updatedAt,
    }));
}

export function unknownAge(iso: string, now: number): string | null {
  const time = Date.parse(iso);
  if (!Number.isFinite(time) || !Number.isFinite(now)) return null;
  const minutes = Math.max(0, Math.floor((now - time) / 60000));
  if (minutes < 1) return "刚刚";
  if (minutes < 60) return `${minutes} 分钟`;
  const hours = Math.floor(minutes / 60);
  if (hours < 48) return `${hours} 小时`;
  return `${Math.floor(hours / 24)} 天`;
}

export function projectParameterRun(raw: unknown, projectName: string): ParameterExecution | undefined {
  const id = recordedString(raw, "id");
  const projectId = recordedString(own(raw, "scope"), "projectId") ?? recordedString(raw, "projectId");
  if (!id || !projectId || id.length > 80 || projectId.length > 80) return undefined;
  const modality = modalityOf(own(raw, "modality"));
  const state = recordedString(raw, "state") ?? "";
  const code = reasonCode(own(raw, "reason"));
  const outcome = outcomeOf(state, code);
  const objectIds = own(own(raw, "scope"), "objectIds");
  const objectId = Array.isArray(objectIds) && objectIds.length === 1 ? recordedString({ id: objectIds[0] }, "id") : undefined;
  const references = own(raw, "referenceAssetIds");
  const referenceCount = Array.isArray(references) ? references.filter((item) => typeof item === "string").length : 0;
  const budget = budgetOf(own(raw, "budget"));
  const size = clip(recordedString(raw, "size"));
  const video = own(raw, "video");
  const videoSeconds = boundedInt(own(video, "durationSeconds"), 86400);
  const videoResolution = clip(recordedString(video, "resolution"));
  const videoRatio = clip(recordedString(video, "ratio"));
  const speech = own(raw, "speech");
  const speechText = own(speech, "text");
  const goal = own(raw, "goal");
  const result = own(raw, "result");
  const execution = readExecutionSummary(own(result, "execution"), modality);
  const artifacts = own(result, "artifactRefs");
  const text = own(result, "text");
  const target = objectId ? readTargetSnapshot(own(raw, "targetSnapshot"), objectId) : undefined;
  const planRevision = boundedInt(own(raw, "planRevision"), 1_000_000_000);
  const modalityLabel = MODALITY_LABEL[modality] ?? "其他";
  const localEdit = !!recordedString(own(raw, "imageEdit"), "sourceAssetId");
  const safeReferences = Math.min(referenceCount, 32);
  const providerModel = clip(execution?.providerModel);
  const providerAdapter = clip(execution?.providerAdapter);
  const operationId = clip(execution?.operationId, 128);
  const providerRequestId = clip(recordedString(result, "providerRequestId"), 128);
  const speechVoice = clip(recordedString(speech, "voice"));
  const speechLanguage = clip(recordedString(speech, "language"));
  return {
    id,
    projectId,
    ...Object.fromEntries(['workspaceId', 'actorId', 'branchId'].flatMap(key => {
      const value = recordedString(own(raw, 'scope'), key);
      return value && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value) ? [[key, value]] : [];
    })),
    projectName: Array.from(projectName.trim() || "未命名项目").slice(0, 40).join(""),
    ...(objectId ? { objectId } : {}),
    modality,
    modalityLabel,
    state,
    stateLabel: STATE_LABEL[state] ?? "状态未记录",
    outcome,
    grade: gradeOf({ modality, modalityLabel, ...(size ? { size } : {}), ...(budget ? { budget } : {}), referenceCount: safeReferences, localEdit, ...(videoSeconds !== undefined ? { videoSeconds } : {}), ...(videoResolution ? { videoResolution } : {}), ...(videoRatio ? { videoRatio } : {}) }),
    createdAt: clock(own(raw, "createdAt")),
    updatedAt: clock(own(raw, "updatedAt")),
    ...(code ? { reasonCode: code } : {}),
    reasonLabel: reasonLabel(outcome, code),
    nextAction: nextAction(outcome, state),
    artifactCount: Array.isArray(artifacts) ? artifacts.filter((item) => typeof item === "string").length : 0,
    hasTextResult: typeof text === "string" && text.trim().length > 0,
    referenceCount: safeReferences,
    localEdit,
    goalLength: typeof goal === "string" ? Array.from(goal).length : 0,
    ...(target ? { targetRevision: target.revision } : {}),
    ...(planRevision !== undefined ? { planRevision } : {}),
    ...(budget ? { budget } : {}),
    ...(providerModel ? { providerModel } : {}),
    ...(providerAdapter ? { providerAdapter } : {}),
    ...(operationId ? { operationId } : {}),
    ...(providerRequestId ? { providerRequestId } : {}),
    ...(speechVoice ? { speechVoice } : {}),
    ...(speechLanguage ? { speechLanguage } : {}),
    ...(typeof speechText === "string" ? { speechLength: Array.from(speechText).length } : {}),
    ...(videoSeconds !== undefined ? { videoSeconds } : {}),
    ...(videoResolution ? { videoResolution } : {}),
    ...(videoRatio ? { videoRatio } : {}),
  };
}

export function previewLines(run: ParameterExecution, depth: ConsoleDepth): PreviewLine[] {
  const result = run.artifactCount > 0 ? `${run.artifactCount} 个结果引用` : run.hasTextResult ? "有文本结果" : "还没有结果引用";
  const lines: PreviewLine[] = [
    { label: "项目", value: run.projectName },
    { label: "对象", value: run.objectId ?? "未绑定单个对象" },
    { label: "能力", value: run.modalityLabel },
    { label: "参数档", value: run.grade },
    { label: "参数来源", value: "此处为原 Run 快照；开发人员视图可读取原尝试的冻结请求。默认与覆盖层未分别记录。" },
    { label: "状态", value: `${run.stateLabel} · ${run.reasonLabel}` },
    { label: "结果", value: `${result}。是否采用要回项目里看。` },
    { label: "费用", value: "开发人员视图按原操作号读取账本，不按当前价格估算。" },
    { label: "运行号", value: run.id },
    { label: "更新", value: formatConsoleTime(run.updatedAt) },
    { label: "下一步", value: run.nextAction },
  ];
  if (depth === "admin") return lines;
  lines.push(
    { label: "生成模型", value: run.providerModel ?? "未记录" },
    { label: "生成通道", value: run.providerAdapter ?? "未记录" },
    { label: "操作号", value: run.operationId ?? "未记录" },
    { label: "供应商任务号", value: run.providerRequestId ?? "未记录" },
    { label: "目标修订", value: run.targetRevision !== undefined ? String(run.targetRevision) : "未记录" },
    { label: "计划修订", value: run.planRevision !== undefined ? String(run.planRevision) : "未记录" },
    { label: "预算", value: run.budget ? `${run.budget.maxImages} 张图 · ${run.budget.maxVideos} 段视频 · ${run.budget.maxAudio} 句声音 · ${run.budget.maxSteps} 步 · ${run.budget.maxDurationSeconds} 秒期限` : "未记录" },
    { label: "参数正文", value: run.goalLength > 0 ? `${run.goalLength} 字，不在这里展开` : "未记录" },
    { label: "失败代码", value: run.reasonCode ?? "无" },
  );
  if (run.speechVoice || run.speechLanguage || run.speechLength !== undefined) {
    lines.push({ label: "配音参数", value: `${run.speechVoice ?? "声线未记录"} · ${run.speechLanguage ?? "语种未记录"} · ${formatPresentCount(run.speechLength, { unit: " 字", absentLabel: "字数未记录" })}，台词不在这里展开` });
  }
  return lines;
}

function auditObject(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : undefined;
}

function auditChange(type: string, before: unknown, after: unknown): string {
  const next = auditObject(after);
  const prev = auditObject(before);
  const role = recordedString(next, "role");
  const previousRole = recordedString(prev, "role");
  if (type === "member.update" && role && ROLES.has(role) && previousRole && ROLES.has(previousRole) && role !== previousRole) return `角色 ${previousRole} → ${role}`;
  if (type === "member.update" && next?.disabled === true) return "成员已停用";
  if ((type === "invitation.create" || type === "invitation.accept") && role && ROLES.has(role)) return `角色 ${role}`;
  if (type === "invitation.revoke") return "邀请已收回";
  const title = recordedString(next, "title");
  if ((type === "message.publish" || type === "message.archive") && title) return title;
  return "已记录，细节未展开";
}

export function projectAudit(raw: unknown): AuditEntry | undefined {
  const id = recordedString(raw, "id");
  const type = recordedString(raw, "type");
  if (!id || !type || type.length > 40) return undefined;
  return {
    id,
    at: clock(own(raw, "createdAt")),
    label: AUDIT_LABEL[type] ?? (/^[a-z]+(?:\.[a-z]+)+$/.test(type) ? "其他审计" : "审计"),
    change: auditChange(type, own(raw, "before"), own(raw, "after")),
  };
}

export function executionMetrics(runs: ParameterExecution[], now: number): ConsoleMetrics {
  const byModality = new Map<string, number>();
  const byGrade = new Map<string, number>();
  let oldest = "";
  const counts = { open: 0, succeeded: 0, failed: 0, unknown: 0, cancelled: 0 };
  for (const run of runs) {
    counts[run.outcome] += 1;
    byModality.set(run.modalityLabel, (byModality.get(run.modalityLabel) ?? 0) + 1);
    byGrade.set(run.grade, (byGrade.get(run.grade) ?? 0) + 1);
    if (run.outcome === "unknown" && run.updatedAt && (!oldest || Date.parse(run.updatedAt) < Date.parse(oldest))) oldest = run.updatedAt;
  }
  return {
    total: runs.length,
    ...counts,
    byModality: [...byModality].map(([label, count]) => ({ label, count })).sort((a, b) => b.count - a.count),
    byGrade: [...byGrade].map(([label, count]) => ({ label, count })).sort((a, b) => b.count - a.count).slice(0, 6),
    oldestUnknown: oldest ? unknownAge(oldest, now) : null,
  };
}

function text(value: unknown, max: number): string | null {
  return typeof value === "string" && value.length <= max ? value : null;
}

export function parseRelease(body: unknown): ReleaseRecord | null {
  if (!body || typeof body !== "object" || Array.isArray(body)) return null;
  const row = body as Record<string, unknown>;
  for (const key of ["release", "commit", "dirty", "migrationHead", "migration", "commandSchema", "apiPrefix", "priceCatalog", "display"]) {
    if (!Object.prototype.hasOwnProperty.call(row, key)) return null;
  }
  const release = text(row.release, 32);
  const commit = text(row.commit, 12);
  const display = text(row.display, 80);
  const migrationHead = text(row.migrationHead, 80);
  const priceCatalog = text(row.priceCatalog, 80);
  const apiPrefix = text(row.apiPrefix, 32);
  if (!release || !display || commit === null || migrationHead === null) return null;
  if (!/^[0-9]+\.[0-9]+\.[0-9]+$/.test(release) || !display.startsWith(release)) return null;
  if (commit !== "" && !/^[0-9a-f]{12}$/.test(commit)) return null;
  if (row.dirty !== null && typeof row.dirty !== "boolean") return null;
  if (row.migration !== "available" && row.migration !== "unavailable") return null;
  if (migrationHead !== "" && !/^[0-9]{3,}_[A-Za-z0-9_]+\.sql$/.test(migrationHead)) return null;
  if (row.migration === "unavailable" && migrationHead !== "") return null;
  if (typeof row.commandSchema !== "number" || !Number.isSafeInteger(row.commandSchema) || row.commandSchema < 1) return null;
  if (!apiPrefix || !priceCatalog || !/^[A-Za-z0-9._-]+$/.test(priceCatalog)) return null;
  return {
    release,
    commit,
    dirty: row.dirty,
    migrationHead,
    migration: row.migration,
    commandSchema: row.commandSchema,
    apiPrefix,
    priceCatalog,
    display,
  };
}

export function releaseLines(api: ReleaseRecord | null, web: { release: string; commit: string; display: string }): { title: string; detail: string } {
  const title = api?.display || web.display || "发行记录没有读到";
  const parts = [`网页 ${web.display || "没有写入发行号"}`];
  if (!api) {
    parts.push("API 的发行记录还没有读到");
    return { title, detail: `${parts.join("。")}。` };
  }
  parts.push(api.commit ? `API 提交 ${api.commit}` : "API 提交这次没有观察到");
  if (api.dirty === true) parts.push("API 进程启动时工作区有未提交差异，不能当作已交付");
  if (api.dirty === null) parts.push("API 启动时没有看出工作区是否有未提交差异");
  if (api.display === api.release) parts.push("这份 API 显示串对应已打标签的提交");
  parts.push(api.migration === "available" ? (api.migrationHead ? `迁移头 ${api.migrationHead}` : "库里还没有迁移记录") : "迁移头这次没有读到");
  parts.push(`价目 ${api.priceCatalog}`);
  if (api.release !== web.release) parts.push("网页与 API 的发行号不一致");
  if (api.commit && web.commit && api.commit !== web.commit) parts.push("网页与 API 的提交不一致");
  if (api.commandSchema !== 1 || api.apiPrefix !== "/api/v1") parts.push("命令信封或 API 前缀与现行基线不一致");
  return { title, detail: `${parts.join("。")}。` };
}

export function admissionCopy(input: { healthReady: Probe; apiReached: boolean; durableExecution: boolean | null }): { title: string; detail: string } {
  if (input.healthReady === "ready" && input.durableExecution === true) return { title: "可以接新的制作", detail: "数据库、对象存储和持久执行接口已应答。是否有工作进程新采样另看下方；受理不代表已经开始执行。" };
  if (input.healthReady === "ready" && input.durableExecution === false) return { title: "对象存储已应答，持久执行没有就绪", detail: "新的长任务可能接不上。先恢复执行服务，再提交制作。" };
  if (input.healthReady === "ready") return { title: "数据库和对象存储已应答", detail: "持久执行状态未提供。" };
  if (input.healthReady === "down") return { title: "数据库或对象存储没有就绪", detail: "先不要提交新的制作。确认本机依赖在运行后刷新。" };
  if (input.apiReached) return { title: "登录会话可用", detail: "健康检查没有接到这一页，不能据此判断对象存储。" };
  return { title: "本机服务没有应答", detail: "确认 npm run dev 在运行后刷新。" };
}

export function matchesExecution(run: ParameterExecution, filter: { outcome: ConsoleOutcome | "all"; modality: string; query: string }): boolean {
  if (filter.outcome !== "all" && run.outcome !== filter.outcome) return false;
  if (filter.modality !== "all" && run.modality !== filter.modality) return false;
  const needle = filter.query.trim().toLowerCase();
  if (!needle) return true;
  return run.projectName.toLowerCase().includes(needle) || run.id.toLowerCase().includes(needle);
}

type ProjectHead = { id?: unknown; branchId?: unknown; name?: unknown };

async function readProbe(path: string, accept: (body: unknown) => boolean): Promise<Probe> {
  try {
    const response = await fetch(path, { credentials: "same-origin", headers: { Accept: "application/json" } });
    const json = (response.headers.get("content-type") ?? "").includes("application/json");
    if (!response.ok || !json) return "unread";
    const body: unknown = await response.json().catch(() => undefined);
    return accept(body) ? "ready" : "down";
  } catch {
    return "unread";
  }
}

async function readRelease(): Promise<ReleaseRecord | null> {
  try {
    const response = await fetch("/health/version", { credentials: "same-origin", headers: { Accept: "application/json" } });
    if (!response.ok || !(response.headers.get("content-type") ?? "").includes("application/json")) return null;
    return parseRelease(await response.json());
  } catch {
    return null;
  }
}

export async function loadPlatformConsole(): Promise<ConsoleSnapshot> {
  const initial = getSessionScope();
  const assertOriginalScope = () => {
    const current = getSessionScope();
    if (initial.phase !== 'active' || current.phase !== 'active' || current.generation !== initial.generation || current.identity !== initial.identity) {
      throw new OrafoApiError(401, { code: 'auth_scope_changed', message: '账号或工作室已变化，请在当前身份重新读取观测。' });
    }
  };
  assertOriginalScope();
  const observations = readConsoleObservations();
  const healthLive = readProbe("/health/live", (body) => own(body, "status") === "alive");
  const healthReady = readProbe("/health/ready", (body) => own(body, "status") === "ready" && own(body, "database") === "postgresql");
  const platform = api.request<{ capabilities?: Capability[]; durableExecutionAvailable?: unknown }>("GET", "/runtime/capabilities").then(
    (body) => ({ capabilities: Array.isArray(body.capabilities) ? body.capabilities : [], durableExecution: typeof body.durableExecutionAvailable === "boolean" ? body.durableExecutionAvailable : null }),
    () => ({ capabilities: null as Capability[] | null, durableExecution: null as boolean | null }),
  );
  const usage = api.request<Usage>("GET", "/runtime/usage").then((body) => body, () => null);
  const projects = api.request<{ projects?: ProjectHead[]; hasMore?: boolean; nextCursor?: string | null }>("GET", `/projects/page?${new URLSearchParams({ status: "active", sort: "updated", limit: String(CONSOLE_PROJECT_LIMIT) })}`).then(
    (body) => ({ projects: body.projects ?? [], hasMore: Boolean(body.hasMore) || Boolean(body.nextCursor), nextCursor: typeof body.nextCursor === "string" ? body.nextCursor : null }),
    () => null,
  );
  const [live, ready, caps, used, heads, release] = await Promise.all([healthLive, healthReady, platform, usage, projects, readRelease()]);
  assertOriginalScope();
  let runs: ParameterExecution[] = [];
  let runNote: string | null = null;
  let projectNote: string | null = null;
  let sampleCoverage: ConsoleSampleCoverage | null = null;
  const checkedAt = new Date().toISOString();
  if (!heads) {
    runNote = "参数执行暂时没有读出来，可以再刷新一次";
    sampleCoverage = buildConsoleSampleCoverage({
      projectsListed: 0,
      projectReads: [],
      projectPageHasMore: false,
      projectNextCursor: null,
      runsKept: 0,
      checkedAt,
    });
  } else {
    const projectList = heads.projects;
    const settled: ConsoleSampleProjectRead[] = await Promise.all(projectList.map(async (head) => {
      const id = typeof head.id === "string" ? head.id : "";
      const branchId = typeof head.branchId === "string" ? head.branchId : "";
      const name = typeof head.name === "string" ? head.name : "";
      if (!id || !branchId) return { projectId: id || "unknown", ok: false, runs: [] as ParameterExecution[] };
      try {
        const body = await api.request<{ runs?: unknown[]; nextCursor?: string }>("GET", `/runtime/runs?${new URLSearchParams({ projectId: id, branchId })}`);
        const pageRuns = (body.runs ?? []).flatMap((item) => { const run = projectParameterRun(item, name); return run ? [run] : []; });
        return { projectId: id, ok: true, runs: pageRuns, hasMoreRuns: typeof body.nextCursor === "string" && Boolean(body.nextCursor) };
      } catch {
        return { projectId: id, ok: false, runs: [] as ParameterExecution[] };
      }
    }));
    assertOriginalScope();
    runs = mergeConsoleSampleRuns([], settled.flatMap((item) => item.runs))
      .sort((a, b) => Date.parse(b.updatedAt || "0") - Date.parse(a.updatedAt || "0"));
    let runsTruncatedByCap = false;
    if (runs.length > CONSOLE_RUN_LIMIT) {
      runs = runs.slice(0, CONSOLE_RUN_LIMIT);
      runsTruncatedByCap = true;
    }
    sampleCoverage = buildConsoleSampleCoverage({
      projectsListed: projectList.length,
      projectReads: settled,
      projectPageHasMore: heads.hasMore,
      projectNextCursor: heads.nextCursor,
      runsKept: runs.length,
      runsTruncatedByCap,
      checkedAt,
    });
    const lines = consoleSampleCoverageLines(sampleCoverage);
    projectNote = lines.slice(0, 2).join("。");
    runNote = lines.slice(2).join("。");
  }
  let audits: ConsoleSnapshot["audits"] = "unread";
  assertOriginalScope();
  try {
    const body = await api.request<{ items?: unknown[] }>("GET", "/workspace/audit");
    audits = (body.items ?? []).flatMap((item) => { const entry = projectAudit(item); return entry ? [entry] : []; });
  } catch (error) {
    audits = error instanceof OrafoApiError && (error.status === 403 || error.code === "forbidden") ? "forbidden" : "unread";
  }
  const observationPacket = await observations;
  assertOriginalScope();
  return {
    observations: observationPacket,
    healthLive: live,
    healthReady: ready,
    release,
    durableExecution: caps.durableExecution,
    capabilities: caps.capabilities,
    usage: used,
    runs,
    audits,
    projectNote,
    runNote,
    sampleCoverage,
    mockEnvironment: !!caps.capabilities?.some((item) => /mock/i.test(item.model ?? "")),
  };
}
