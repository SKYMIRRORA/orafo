import { useEffect, useRef, useState } from "react";
import { ArrowLeft, ExternalLink, Sparkles } from "lucide-react";
import { getMockBot } from "@/lib/orafo/bot-list-store";
import {
  buildAgentDeepLink,
  demoBotTaskForShell,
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
  return (
    <div className="bot-detail-task-status" data-status-kind={display.kind}>
      <span>
        ???{display.label}
        <span className="bot-detail-task-status-code">?{display.kind}?</span>
      </span>
      {display.kind === "blocked" && display.blockedReason && (
        <span className="bot-detail-task-blocked-reason" role="status">
          ?????{display.blockedReason}
        </span>
      )}
      {display.kind === "blocked" && display.blockedReasonMissing && (
        <span className="bot-detail-task-blocked-reason is-missing" role="status">
          ????????blocked ?? blockedReason?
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
          ??
        </button>
        <button
          type="button"
          className="bot-detail-reject-cta is-secondary"
          disabled={ar.rejectDisabled}
          title={ar.rejectDisabled ? ar.notWiredMessage : undefined}
          onClick={() => props.onAction("reject")}
        >
          ??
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
  const bot = getMockBot(props.botId);
  const title = bot?.name ?? "Bot ??";
  const [task, setTask] = useState<BotTask | null>(() =>
    bot ? demoBotTaskForShell(props.botId) : null,
  );
  const [blockedSample] = useState<BotTask | null>(() =>
    bot ? demoBlockedBotTask(props.botId) : null,
  );
  const [writebackKind, setWritebackKind] = useState<AgentWritebackKind | null>(null);
  const [writebackMessage, setWritebackMessage] = useState<string | null>(null);
  const [acceptRejectKind, setAcceptRejectKind] = useState<BotAcceptRejectKind | null>(null);
  const [acceptRejectMessage, setAcceptRejectMessage] = useState<string | null>(null);
  const mockApplied = useRef(false);

  useEffect(() => {
    mockApplied.current = false;
    setTask(bot ? demoBotTaskForShell(props.botId) : null);
    setWritebackKind(null);
    setWritebackMessage(null);
    setAcceptRejectKind(null);
    setAcceptRejectMessage(null);
  }, [bot, props.botId]);

  // Query-param mock path: #bot/:id?taskId=?&mockAgentComplete=1
  useEffect(() => {
    if (!task || mockApplied.current) return;
    const hash = typeof location !== "undefined" ? location.hash : "";
    if (!wantsMockAgentComplete(hash)) return;
    const fromHash = taskIdFromHash(hash);
    if (fromHash && fromHash !== task.id) return;
    mockApplied.current = true;
    const result = attemptAgentCreativeWriteback(task, {
      resultRef: task.resultRef ?? `local:mock-result:${task.id}`,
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
            ? current.resultRef ?? `local:mock-result:${current.id}`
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
    <div className="bot-detail" data-bot-detail-kind={bot ? "shell" : "missing"}>
      <button type="button" className="bot-detail-back" onClick={props.onBack}>
        <ArrowLeft size={14} aria-hidden="true" />?? Bot ??
      </button>
      <h1>{title}</h1>
      {bot?.roleBrief && <p>{bot.roleBrief}</p>}
      {!bot && <p role="status">???? Bot????????????</p>}
      <details className="bot-detail-scope">
        <summary>????</summary>
        <p>
          ?????????????????????????????????? stub???/?/???????????????
          API?????????????????? / ??????????????? not-wired???????
        </p>
      </details>

      {bot && task && (
        <section
          className="bot-detail-task"
          aria-labelledby="bot-detail-task-title"
          data-task-status={task.status}
        >
          <h2 id="bot-detail-task-title">??</h2>
          <div className="bot-detail-task-row">
            <div>
              <strong>{task.title}</strong>
              <TaskStatusBlock task={task} />
            </div>
            <div className="bot-detail-task-actions">
              {task.openInAgent && (
                <button type="button" className="bot-detail-agent-cta" onClick={openInAgent}>
                  <ExternalLink size={14} aria-hidden="true" />? Agent ???
                </button>
              )}
              <button
                type="button"
                className="bot-detail-mock-writeback"
                onClick={() => runWriteback("success")}
              >
                <Sparkles size={14} aria-hidden="true" />????????
              </button>
              <button
                type="button"
                className="bot-detail-mock-writeback is-secondary"
                onClick={() => runWriteback("empty")}
              >
                ???????
              </button>
              <button
                type="button"
                className="bot-detail-mock-writeback is-secondary"
                onClick={() => runWriteback("error")}
              >
                ??????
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
          <h2 id="bot-detail-blocked-title">????</h2>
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
