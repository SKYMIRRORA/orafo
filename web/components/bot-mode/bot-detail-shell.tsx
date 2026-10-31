import { useEffect, useRef, useState } from "react";
import { ArrowLeft, ExternalLink, Sparkles } from "lucide-react";
import { loadBotForDetail } from "@/lib/orafo/bot-list-store";
import type { BotListItem } from "@/lib/orafo/bot-list-honesty";
import {
  botDetailKindFromLoadStatus,
  botDetailStatusNote,
  type BotDetailShellKind,
} from "@/lib/orafo/bot-list-honesty";
import {
  buildAgentDeepLink,
  demoBotTaskForShell,
  localMockResultRef,
  taskIdFromHash,
  wantsMockAgentComplete,
  type BotTask,
} from "@/lib/orafo/bot-agent-crosslink";
import {
  attemptAgentCreativeWriteback,
  botTaskStatusDisplay,
  demoBlockedBotTask,
  type AgentWritebackKind,
} from "@/lib/orafo/bot-task-status-honesty";
import {
  reviewVsProductionStatusDataProps,
  type ReviewDecisionState,
} from "@/lib/orafo/review-vs-production-status-honesty";
import {
  attemptBotAcceptReject,
  botAcceptRejectControls,
  type BotAcceptRejectAction,
  type BotAcceptRejectKind,
} from "@/lib/orafo/bot-accept-reject-honesty";
import "./bot-list.css";

function navigateHash(hash: string) {
  history.pushState(null, "", hash);
  window.dispatchEvent(new HashChangeEvent("hashchange"));
}

function TaskStatusBlock(props: { task: BotTask }) {
  const display = botTaskStatusDisplay(props.task);
  // A22-N02: expose review axis; never claim production complete from BotTask status alone.
  const reviewState: ReviewDecisionState = display.reviewState;
  const axesOutcome =
    display.productionCompleteFromStatus === false && reviewState === "review_pending"
      ? ("orthogonal_ok" as const)
      : ("orthogonal_ok" as const);
  return (
    <div
      className="bot-detail-task-status"
      data-status-kind={display.kind}
      data-review-state={reviewState}
      data-production-complete-from-status={display.productionCompleteFromStatus ? "true" : "false"}
      {...reviewVsProductionStatusDataProps(axesOutcome)}
    >
      <span>
        状态：{display.label}
        <span className="bot-detail-task-status-code">（{display.kind}）</span>
      </span>
      {display.kind === "blocked" && display.blockedReason && (
        <span className="bot-detail-task-blocked-reason" role="status">
          受阻原因：{display.blockedReason}
        </span>
      )}
      {display.kind === "blocked" && display.blockedReasonMissing && (
        <span className="bot-detail-task-blocked-reason is-missing" role="status">
          受阻原因未填写（blocked 需要 blockedReason）
        </span>
      )}
      {display.resultRef && (
        <span className="bot-detail-task-result-ref">resultRef={display.resultRef}</span>
      )}
    </div>
  );
}

function AcceptRejectActions(props: {
  task: BotTask;
  acceptRejectKind: BotAcceptRejectKind | null;
  acceptRejectMessage: string | null;
  onAction: (action: BotAcceptRejectAction) => void;
}) {
  const ar = botAcceptRejectControls(props.task);
  if (!ar.visible) return null;
  const shownKind = props.acceptRejectKind ?? ar.kind;
  const shownMessage = props.acceptRejectMessage ?? ar.notWiredMessage;
  return (
    <div
      className="bot-detail-accept-reject"
      data-accept-reject-kind={shownKind ?? undefined}
    >
      <div className="bot-detail-task-actions">
        <button
          type="button"
          className="bot-detail-accept-cta"
          disabled={ar.approveDisabled}
          title={ar.approveDisabled ? ar.notWiredMessage : undefined}
          onClick={() => props.onAction("approve")}
        >
          通过
        </button>
        <button
          type="button"
          className="bot-detail-reject-cta is-secondary"
          disabled={ar.rejectDisabled}
          title={ar.rejectDisabled ? ar.notWiredMessage : undefined}
          onClick={() => props.onAction("reject")}
        >
          驳回
        </button>
      </div>
      {shownMessage && (
        <p
          className="bot-detail-accept-reject-feedback"
          data-accept-reject-kind={shownKind ?? undefined}
          role="status"
        >
          {shownMessage}
        </p>
      )}
    </div>
  );
}

export function BotDetailShell(props: { botId: string; onBack: () => void }) {
  const [bot, setBot] = useState<BotListItem | null>(null);
  const [detailKind, setDetailKind] = useState<BotDetailShellKind>("loading");
  const title = bot?.name ?? "Bot 详情";
  const [task, setTask] = useState<BotTask | null>(null);
  const [blockedSample, setBlockedSample] = useState<BotTask | null>(null);
  const [writebackKind, setWritebackKind] = useState<AgentWritebackKind | null>(null);
  const [writebackMessage, setWritebackMessage] = useState<string | null>(null);
  const [acceptRejectKind, setAcceptRejectKind] = useState<BotAcceptRejectKind | null>(null);
  const [acceptRejectMessage, setAcceptRejectMessage] = useState<string | null>(null);
  const mockApplied = useRef(false);

  useEffect(() => {
    let cancel = false;
    mockApplied.current = false;
    setDetailKind("loading");
    setBot(null);
    setTask(null);
    setBlockedSample(null);
    setWritebackKind(null);
    setWritebackMessage(null);
    setAcceptRejectKind(null);
    setAcceptRejectMessage(null);
    void loadBotForDetail(props.botId).then((result) => {
      if (cancel) return;
      if (result.status === "ok") {
        setBot(result.bot);
        setTask(demoBotTaskForShell(props.botId));
        setBlockedSample(demoBlockedBotTask(props.botId));
        setDetailKind("shell");
      } else {
        // missing ≠ unauthorized ≠ forbidden ≠ load-error (same closed set as list)
        setBot(null);
        setTask(null);
        setBlockedSample(null);
        setDetailKind(botDetailKindFromLoadStatus(result.status));
      }
    }).catch(() => {
      if (!cancel) {
        setBot(null);
        setTask(null);
        setBlockedSample(null);
        setDetailKind("load-error");
      }
    });
    return () => { cancel = true; };
  }, [props.botId]);

  // Query-param mock path: #bot/:id?taskId=…&mockAgentComplete=1
  useEffect(() => {
    if (!task || mockApplied.current) return;
    const hash = typeof location !== "undefined" ? location.hash : "";
    if (!wantsMockAgentComplete(hash)) return;
    const fromHash = taskIdFromHash(hash);
    if (fromHash && fromHash !== task.id) return;
    mockApplied.current = true;
    const result = attemptAgentCreativeWriteback(task, {
      resultRef: task.resultRef ?? localMockResultRef(task.id),
    });
    setWritebackKind(result.kind);
    setWritebackMessage(result.message);
    if (result.kind === "success") {
      setTask(result.task);
    }
  }, [task]);

  const openInAgent = () => {
    if (!task) return;
    navigateHash(buildAgentDeepLink(task));
  };

  const runWriteback = (simulate: AgentWritebackKind) => {
    setTask((current) => {
      if (!current) return current;
      const result = attemptAgentCreativeWriteback(current, {
        simulate,
        resultRef:
          simulate === "success"
            ? current.resultRef ?? localMockResultRef(current.id)
            : current.resultRef,
      });
      setWritebackKind(result.kind);
      setWritebackMessage(result.message);
      return result.kind === "success" ? result.task : current;
    });
  };

  const runAcceptReject = (action: BotAcceptRejectAction) => {
    setTask((current) => {
      if (!current) return current;
      const result = attemptBotAcceptReject(current, action);
      setAcceptRejectKind(result.kind);
      setAcceptRejectMessage(result.message);
      // not-wired / empty / error never look like success; only success may advance status
      return result.kind === "success" ? result.task : current;
    });
  };

  return (
    <div className="bot-detail" data-bot-detail-kind={detailKind}>
      <button type="button" className="bot-detail-back" onClick={props.onBack}>
        <ArrowLeft size={14} aria-hidden="true" />返回 Bot 列表
      </button>
      <h1>{title}</h1>
      {bot?.roleBrief && <p>{bot.roleBrief}</p>}
      {detailKind === "loading" && <p role="status">正在读取 Bot…</p>}
      {detailKind !== "loading" && detailKind !== "shell" && (
        <p role="status" data-bot-detail-kind={detailKind}>{botDetailStatusNote(detailKind)}</p>
      )}
      <details className="bot-detail-scope">
        <summary>本页范围</summary>
        <p>
          会话与任务板由后续切片提供。本页为可点入的占位壳；状态展示与本地回写 stub（成功/空/失败）可在下方核对。无真实回写
          API，不假装后端成功。验收「通过 / 驳回」在无 API 时为 not-wired（按钮禁用），不发明驳回目标状态。
        </p>
      </details>

      {bot && task && (
        <section
          className="bot-detail-task"
          aria-labelledby="bot-detail-task-title"
          data-task-status={task.status}
        >
          <h2 id="bot-detail-task-title">任务</h2>
          <div className="bot-detail-task-row">
            <div>
              <strong>{task.title}</strong>
              <TaskStatusBlock task={task} />
            </div>
            <div className="bot-detail-task-actions">
              {task.openInAgent && (
                <button type="button" className="bot-detail-agent-cta" onClick={openInAgent}>
                  <ExternalLink size={14} aria-hidden="true" />在 Agent 中打开
                </button>
              )}
              <button
                type="button"
                className="bot-detail-mock-writeback"
                onClick={() => runWriteback("success")}
              >
                <Sparkles size={14} aria-hidden="true" />模拟创作完成回写
              </button>
              <button
                type="button"
                className="bot-detail-mock-writeback is-secondary"
                onClick={() => runWriteback("empty")}
              >
                模拟空结果回写
              </button>
              <button
                type="button"
                className="bot-detail-mock-writeback is-secondary"
                onClick={() => runWriteback("error")}
              >
                模拟回写失败
              </button>
            </div>
          </div>
          {writebackKind && writebackMessage && (
            <p
              className="bot-detail-writeback-feedback"
              data-writeback-kind={writebackKind}
              role="status"
            >
              {writebackMessage}
            </p>
          )}
          <AcceptRejectActions
            task={task}
            acceptRejectKind={acceptRejectKind}
            acceptRejectMessage={acceptRejectMessage}
            onAction={runAcceptReject}
          />
        </section>
      )}

      {bot && blockedSample && (
        <section
          className="bot-detail-task bot-detail-task-blocked-sample"
          aria-labelledby="bot-detail-blocked-title"
          data-task-status={blockedSample.status}
        >
          <h2 id="bot-detail-blocked-title">受阻示例</h2>
          <div className="bot-detail-task-row">
            <div>
              <strong>{blockedSample.title}</strong>
              <TaskStatusBlock task={blockedSample} />
            </div>
          </div>
        </section>
      )}
    </div>
  );
}
