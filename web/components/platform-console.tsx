"use client";

import { useEffect, useId, useMemo, useState } from "react";
import { tabListKeyDown } from '@/lib/orafo/tab-keyboard';
import { toast } from "sonner";
import { ModelStatus } from "@/components/model-status";
import { ConsoleObservations } from './console-observations';
import { RunDiagnosticsPanel } from './run-diagnostics';
import { type RunObservation } from '@/lib/orafo/console-observations';
import { selectedRunQueueWaitValue, type ObservationsReadStatus } from '@/lib/orafo/platform-console-value-kind';
import { getSessionScope } from '@/lib/orafo/session-scope';
import { getRun } from "@/lib/orafo/runtime";
import {
  admissionCopy,
  executionMetrics,
  formatConsoleTime,
  loadPlatformConsole,
  matchesExecution,
  previewLines,
  projectParameterRun,
  releaseLines,
  type AuditEntry,
  type ConsoleDepth,
  type ConsoleOutcome,
  type ConsoleSnapshot,
  type ParameterExecution,
  type Probe,
} from "@/lib/orafo/platform-console";
import { consoleSampleCoverageLines, consoleSampleEmptyMessage, consoleSampleOpsCaveat } from "@/lib/orafo/platform-console-sample-coverage";
import { webRelease } from "@/lib/orafo/release";
import "./platform-console.css";
import { externalCapabilityUnavailableNote } from '@/lib/orafo/external-capability-gates';
const DEPTH_KEY = "orafo.console.depth";
const OUTCOMES: { id: ConsoleOutcome | "all"; label: string }[] = [
  { id: "all", label: "全部" },
  { id: "open", label: "进行中" },
  { id: "unknown", label: "结果未知" },
  { id: "failed", label: "已确认失败" },
  { id: "succeeded", label: "已完成" },
  { id: "cancelled", label: "已取消" },
];
const MODALITIES = [
  { id: "all", label: "全部能力" },
  { id: "image", label: "图片" },
  { id: "text", label: "文本" },
  { id: "speech", label: "配音" },
  { id: "video", label: "视频" },
];

function readDepth(): ConsoleDepth {
  try {
    return sessionStorage.getItem(DEPTH_KEY) === "developer" ? "developer" : "admin";
  } catch {
    return "admin";
  }
}

function probeLabel(probe: Probe) {
  if (probe === "ready") return "已应答";
  if (probe === "down") return "没有就绪";
  return "未接入";
}

export default function PlatformConsole({ onOpenProject }: { onOpenProject: (projectId: string) => void }) {
  const tabId = useId();
  const [depth, setDepth] = useState<ConsoleDepth>("admin");
  const [section, setSection] = useState<"ops" | "monitor" | "logs">("ops");
  const [book, setBook] = useState<"audit" | "runs" | "diagnostic">("audit");
  const [snapshot, setSnapshot] = useState<ConsoleSnapshot | "error" | null>(null);
  const [ticket, setTicket] = useState(0);
  const [loading, setLoading] = useState(true);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [outcome, setOutcome] = useState<ConsoleOutcome | "all">("all");
  const [modality, setModality] = useState("all");
  const [query, setQuery] = useState("");
  const [checking, setChecking] = useState<string | null>(null);
  const [originalRunId, setOriginalRunId] = useState(''), [lookupBusy, setLookupBusy] = useState(false), [lookupError, setLookupError] = useState('');
  const [lookedUp, setLookedUp] = useState<ParameterExecution | null>(null);

  useEffect(() => { setDepth(readDepth()); }, []);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    loadPlatformConsole().then((next) => { if (!cancelled) { setSnapshot(next); setLoading(false); } }, () => { if (!cancelled) { setSnapshot("error"); setLoading(false); } });
    return () => { cancelled = true; };
  }, [ticket]);

  const reload = () => setTicket((value) => value + 1);
  const data = snapshot && snapshot !== "error" ? snapshot : null;
  const runs = data?.runs ?? [];
  const visible = useMemo(() => runs.filter((run) => matchesExecution(run, { outcome, modality, query })), [runs, outcome, modality, query]);
  const selected = runs.find((run) => run.id === selectedId) ?? (lookedUp?.id === selectedId ? lookedUp : null);
  const metrics = executionMetrics(runs, Date.now());
  const admission = admissionCopy({ healthReady: data?.healthReady ?? "unread", apiReached: !!data?.capabilities, durableExecution: data?.durableExecution ?? null });
  const release = releaseLines(data?.release ?? null, webRelease);

  async function requery(run: ParameterExecution) {
    setChecking(run.id);
    try {
      const next = projectParameterRun(await getRun(run.id), run.projectName);
      if (!next) throw new Error("unreadable");
      setSnapshot((current) => current && current !== "error" ? { ...current, runs: current.runs.map((item) => item.id === run.id ? next : item) } : current);
    } catch {
      toast.error("这次运行暂时查不到，可以再试一次");
    } finally {
      setChecking(null);
    }
  }

  function chooseDepth(next: ConsoleDepth) {
    setDepth(next);
    try { sessionStorage.setItem(DEPTH_KEY, next); } catch { /* the lens still changes for this view */ }
  }
  async function lookupOriginal() {
    if (lookupBusy) return;
    const id=originalRunId.trim();if (!/^[a-f0-9-]{36}$/i.test(id)) {setLookupError('请输入完整的原运行UUID。');return;}
    const identity=getSessionScope();setLookupBusy(true);setLookupError('');
    const current=()=>{const next=getSessionScope();return next.phase==='active'&&next.generation===identity.generation&&next.identity===identity.identity;};
    try {const value=projectParameterRun(await getRun(id),'原任务所属工程');if(!current())return;if(!value||value.id!==id)throw new Error('unreadable');setLookedUp(value);setSelectedId(id);}
    catch {if(current())setLookupError('此原任务暂时无法读取，请核对原编号与当前账号权限。没有重发或创建任务。');}
    finally {if(current())setLookupBusy(false);}
  }

  return <section className="platform-console">
    <header className="platform-head">
      <div>
        <p className="platform-kicker">工作区</p>
        <h1>参数台</h1>
        <p>一次参数执行一行。作品正文、对话和密钥留在项目里。开发记录不进画布。</p>
      </div>
      <div className="platform-actions">
        <div className="platform-depth" role="radiogroup" aria-label="查看深度">
          <button type="button" aria-pressed={depth === "admin"} onClick={() => chooseDepth("admin")}>管理员</button>
          <button type="button" aria-pressed={depth === "developer"} onClick={() => chooseDepth("developer")}>开发人员</button>
        </div>
        <button type="button" className="secondary-button" onClick={reload}>刷新</button>
      </div>
    </header>
    {data?.mockEnvironment ? <p className="platform-banner">模型名里有 mock。这些记录按模拟环境看。</p> : null}
    {snapshot === "error" ? <p className="platform-banner">参数台暂时没有读出来，可以再刷新一次。</p> : null}
    <form className="platform-original-lookup" onSubmit={event=>{event.preventDefault();void lookupOriginal();}}><label>按原运行号读取<input aria-label="原运行号" value={originalRunId} maxLength={36} onChange={event=>setOriginalRunId(event.target.value)} placeholder="不受近期采样范围限制，仍须原任务权限" /></label><button type="submit" className="secondary-button" disabled={lookupBusy}>{lookupBusy?'正在读取原任务':'只读取原运行'}</button>{lookupError&&<p role="alert">{lookupError}</p>}</form>
    <div className="platform-tabs" role="tablist" aria-label="参数台分区" onKeyDown={tabListKeyDown}>
      {([["ops", "运维"], ["monitor", "监控"], ["logs", "日志"]] as const).map(([id, label]) => <button key={id} type="button" role="tab" id={`${tabId}-${id}`} aria-controls={`${tabId}-panel`} tabIndex={section === id ? 0 : -1} aria-selected={section === id} onClick={() => setSection(id)}>{label}</button>)}
    </div>
    <div className={selected ? "platform-body is-split" : "platform-body"}>
      <div className="platform-main" id={`${tabId}-panel`} role="tabpanel" aria-labelledby={`${tabId}-${section}`}>
        {section === "ops" && snapshot !== "error" && <Ops data={data} admission={admission} release={release} metrics={metrics} onUnknown={() => { setOutcome("unknown"); setSection("monitor"); }} />}
        {section === "monitor" && <Ledger runs={visible} selectedId={selected?.id ?? null} onSelect={setSelectedId} outcome={outcome} modality={modality} query={query} onOutcome={setOutcome} onModality={setModality} onQuery={setQuery} note={(data?.sampleCoverage ? consoleSampleCoverageLines(data.sampleCoverage) : [data?.projectNote, data?.runNote].filter(Boolean)).join("。")} loading={loading} empty={consoleSampleEmptyMessage(data?.sampleCoverage ?? null, snapshot === "error")} />}
        {section === "logs" && (loading ? <p className="platform-empty">正在读取日志</p> : <Logs book={book} onBook={setBook} audits={data?.audits ?? "unread"} runs={visible} depth={depth} selectedId={selected?.id ?? null} onSelect={setSelectedId} />)}
      </div>
      {selected ? <Preview observationsStatus={!data ? "pending" : data.observations == null ? "read_fail" : "ok"} observation={data?.observations?.data.runs.find(item=>item.runId===selected.id)} run={selected} depth={depth} checking={checking === selected.id} onQuery={requery} onOpenProject={onOpenProject} /> : null}
    </div>
  </section>;
}

function Ops({ data, admission, release, metrics, onUnknown }: { data: ConsoleSnapshot | null; admission: { title: string; detail: string }; release: { title: string; detail: string }; metrics: ReturnType<typeof executionMetrics>; onUnknown: () => void }) {
  return <div className="platform-ops">
    <article>
      <p>能否接新活</p>
      <h2>{data ? admission.title : "正在读取"}</h2>
      <p>{data ? admission.detail : "健康、能力和用量还在读取。"}</p>
      {data ? <p className="platform-quiet">进程 {probeLabel(data.healthLive)} · 数据库与对象存储 {probeLabel(data.healthReady)}</p> : null}
      <p className="platform-quiet">发行 {release.title}</p>
      <p className="platform-quiet">{release.detail}</p>
      {data?.capabilities && data.usage ? <ModelStatus capabilities={data.capabilities} usage={data.usage} /> : data ? <p className="platform-quiet">用量暂时取不到，可以再刷新一次。</p> : null}
    </article>
    <article>
      <p>有没有卡住的活</p>
      <h2>{metrics.open} 次仍未结束</h2>
      <p>排队、执行和等待都算在里面。下方按原首次运行事件列出等待，不当供应商耗时或全量分布。</p>
    </article>
    <article>
      <p>有没有对不上的账</p>
      <h2>{metrics.unknown} 次结果未知{metrics.oldestUnknown ? `，最早一笔已搁置 ${metrics.oldestUnknown}` : ""}</h2>
      <p>下方按原尝试操作号核对积分预留与结算分录。图片额度预记和供应商最终账单分别核对。</p>
      {metrics.unknown > 0 ? <button type="button" className="secondary-button" onClick={onUnknown}>查看这些运行</button> : null}
    </article>
    <article>
      <p>坏了能不能找回来</p>
      <h2>备份还没有接到这一页</h2>
      <p>备份时点尚无已核完成回执。工作进程持久心跳见下方，未采样或过期均明确显示未知。不能从这里发起恢复。</p>
      <p className="platform-quiet" role="note">{externalCapabilityUnavailableNote("shared-deploy")}</p>
    </article>
    <ConsoleObservations packet={data?.observations ?? null}/>
  </div>;
}

function Ledger({ runs, selectedId, onSelect, outcome, modality, query, onOutcome, onModality, onQuery, note, loading, empty }: {
  runs: ParameterExecution[];
  selectedId: string | null;
  onSelect: (id: string) => void;
  outcome: ConsoleOutcome | "all";
  modality: string;
  query: string;
  onOutcome: (value: ConsoleOutcome | "all") => void;
  onModality: (value: string) => void;
  onQuery: (value: string) => void;
  note: string;
  loading: boolean;
  empty: string;
}) {
  return <div className="platform-ledger-wrap">
    <div className="platform-filters">
      <div role="radiogroup" aria-label="运行状态">{OUTCOMES.map((item) => <button key={item.id} type="button" aria-pressed={outcome === item.id} onClick={() => onOutcome(item.id)}>{item.label}</button>)}</div>
      <div role="radiogroup" aria-label="能力">{MODALITIES.map((item) => <button key={item.id} type="button" aria-pressed={modality === item.id} onClick={() => onModality(item.id)}>{item.label}</button>)}</div>
      <input data-voice-ignore aria-label="按项目名或运行号筛选" placeholder="项目名或运行号" value={query} onChange={(event) => onQuery(event.target.value)} />
    </div>
    {note ? <p className="platform-quiet">{note}</p> : null}
    {loading ? <p className="platform-empty">正在读取参数执行</p> : runs.length === 0 ? <p className="platform-empty">{empty}</p> : <ul className="platform-ledger">
      {runs.map((run) => <li key={run.id}><button type="button" aria-current={selectedId === run.id ? "true" : undefined} onClick={() => onSelect(run.id)}>
        <time>{formatConsoleTime(run.updatedAt)}</time>
        <strong>{run.projectName}</strong>
        <em>{run.grade}</em>
        <span className={`platform-outcome is-${run.outcome}`}>{run.stateLabel}</span>
      </button></li>)}
    </ul>}
  </div>;
}

function Logs({ book, onBook, audits, runs, depth, selectedId, onSelect }: {
  book: "audit" | "runs" | "diagnostic";
  onBook: (book: "audit" | "runs" | "diagnostic") => void;
  audits: AuditEntry[] | "forbidden" | "unread";
  runs: ParameterExecution[];
  depth: ConsoleDepth;
  selectedId: string | null;
  onSelect: (id: string) => void;
}) {
  const tabId = useId();
  const diagnostic = runs.filter((run) => run.operationId || run.providerRequestId || run.reasonCode);
  return <div className="platform-logs">
    <div className="platform-tabs" role="tablist" aria-label="日志账本" onKeyDown={tabListKeyDown}>
      {([["audit", "审计"], ["runs", "运行"], ["diagnostic", "诊断"]] as const).map(([id, label]) => <button key={id} type="button" role="tab" id={`${tabId}-${id}`} aria-controls={`${tabId}-panel`} tabIndex={book === id ? 0 : -1} aria-selected={book === id} onClick={() => onBook(id)}>{label}</button>)}
    </div>
    <div id={`${tabId}-panel`} role="tabpanel" aria-labelledby={`${tabId}-${book}`}>
    {book === "audit" && (audits === "forbidden" ? <p className="platform-empty">只有工作区所有者能看成员审计。</p> : audits === "unread" ? <p className="platform-empty">审计暂时没有读出来，可以再刷新一次。</p> : audits.length === 0 ? <p className="platform-empty">还没有成员或邀请记录。</p> : <ul className="platform-audit">{audits.map((item) => <li key={item.id}><time>{formatConsoleTime(item.at)}</time><strong>{item.label}</strong><span>{item.change}</span></li>)}</ul>)}
    {book === "runs" && (runs.length === 0 ? <p className="platform-empty">运行账里还没有记录。</p> : <ul className="platform-ledger">{runs.map((run) => <li key={run.id}><button type="button" aria-current={selectedId === run.id ? "true" : undefined} onClick={() => onSelect(run.id)}><time>{formatConsoleTime(run.updatedAt)}</time><strong>{run.projectName}</strong><em>{run.stateLabel}</em><span>{run.id}</span></button></li>)}</ul>)}
    {book === "diagnostic" && (depth === "admin" ? <p className="platform-empty">诊断字段在开发人员视图里展开。调用链跨度尚未采集。</p> : diagnostic.length === 0 ? <p className="platform-empty">还没有留下发送记录。调用链跨度尚未采集。</p> : <ul className="platform-ledger">{diagnostic.map((run) => <li key={run.id}><button type="button" aria-current={selectedId === run.id ? "true" : undefined} onClick={() => onSelect(run.id)}><time>{formatConsoleTime(run.updatedAt)}</time><strong>{run.providerModel ?? "模型未记录"}</strong><em>{run.providerAdapter ?? "通道未记录"}</em><span>{run.operationId ?? run.providerRequestId ?? "无操作号"}</span></button></li>)}</ul>)}
    </div>
  </div>;
}

function Preview({ observationsStatus, observation, run, depth, checking, onQuery, onOpenProject }: {
  observationsStatus: ObservationsReadStatus;
  observation?: RunObservation;
  run: ParameterExecution | null;
  depth: ConsoleDepth;
  checking: boolean;
  onQuery: (run: ParameterExecution) => void;
  onOpenProject: (projectId: string) => void;
}) {
  const queueWait = selectedRunQueueWaitValue({ observationsStatus, observation });
  return <aside className="platform-preview" aria-label="参数执行预览">
    <p className="platform-kicker">预览</p>
    {run ? <>
      <h2>{run.grade}</h2>
      <div className="platform-preview-actions">
        <button type="button" className="secondary-button" disabled={checking} onClick={() => onQuery(run)}>{checking ? "正在查询" : "查询原任务"}</button>
        <button type="button" className="primary-button" onClick={() => onOpenProject(run.projectId)}>打开项目</button>
      </div>
      <dl>
        {previewLines(run, depth).map((line) => <div key={line.label}><dt>{line.label}</dt><dd>{line.value}</dd></div>)}
        <div key="queue-wait"><dt>首次队列等待</dt><dd data-value-kind={queueWait.kind}>{queueWait.display}</dd></div>
      </dl>
      {depth === 'developer' && <RunDiagnosticsPanel key={run.id} run={run} />}
    </> : <p className="platform-empty">从监控或日志点开一次参数执行。</p>}
  </aside>;
}
