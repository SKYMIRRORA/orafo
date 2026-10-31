import { useEffect, useRef, useState } from "react";
import { ArrowLeft, ExternalLink, Sparkles } from "lucide-react";
import { getMockBot } from "@/lib/orafo/bot-list-store";
import {
  applyAgentCreativeWriteback,
  buildAgentDeepLink,
  demoBotTaskForShell,
  taskIdFromHash,
  wantsMockAgentComplete,
  type BotTask,
} from "@/lib/orafo/bot-agent-crosslink";
import "./bot-list.css";

function navigateHash(hash: string) {
  history.pushState(null, "", hash);
  window.dispatchEvent(new HashChangeEvent("hashchange"));
}

export function BotDetailShell(props: { botId: string; onBack: () => void }) {
  const bot = getMockBot(props.botId);
  const title = bot?.name ?? "Bot 详情";
  const [task, setTask] = useState<BotTask | null>(() =>
    bot ? demoBotTaskForShell(props.botId) : null,
  );
  const mockApplied = useRef(false);

  useEffect(() => {
    mockApplied.current = false;
    setTask(bot ? demoBotTaskForShell(props.botId) : null);
  }, [bot, props.botId]);

  // Query-param mock path: #bot/:id?taskId=…&mockAgentComplete=1
  useEffect(() => {
    if (!task || mockApplied.current) return;
    const hash = typeof location !== "undefined" ? location.hash : "";
    if (!wantsMockAgentComplete(hash)) return;
    const fromHash = taskIdFromHash(hash);
    if (fromHash && fromHash !== task.id) return;
    mockApplied.current = true;
    setTask(
      applyAgentCreativeWriteback(task, {
        resultRef: task.resultRef ?? `local:mock-result:${task.id}`,
      }),
    );
  }, [task]);

  const openInAgent = () => {
    if (!task) return;
    navigateHash(buildAgentDeepLink(task));
  };

  const mockWriteback = () => {
    setTask((current) =>
      current
        ? applyAgentCreativeWriteback(current, {
            resultRef: `local:mock-result:${current.id}`,
          })
        : current,
    );
  };

  return (
    <div className="bot-detail" data-bot-detail-kind={bot ? "shell" : "missing"}>
      <button type="button" className="bot-detail-back" onClick={props.onBack}>
        <ArrowLeft size={14} aria-hidden="true" />返回 Bot 列表
      </button>
      <h1>{title}</h1>
      {bot?.roleBrief && <p>{bot.roleBrief}</p>}
      {!bot && <p role="status">未找到该 Bot；可返回列表查看现有项。</p>}
      <details className="bot-detail-scope">
        <summary>本页范围</summary>
        <p>会话与任务板由后续切片提供。本页为可点入的占位壳；Agent 交叉深链与本地回写可在下方任务区核对。</p>
      </details>

      {bot && task && (
        <section className="bot-detail-task" aria-labelledby="bot-detail-task-title" data-task-status={task.status}>
          <h2 id="bot-detail-task-title">任务</h2>
          <div className="bot-detail-task-row">
            <div>
              <strong>{task.title}</strong>
              <span>状态：{task.status}{task.resultRef ? ` · resultRef=${task.resultRef}` : ""}</span>
            </div>
            <div className="bot-detail-task-actions">
              {task.openInAgent && (
                <button type="button" className="bot-detail-agent-cta" onClick={openInAgent}>
                  <ExternalLink size={14} aria-hidden="true" />在 Agent 中打开
                </button>
              )}
              <button type="button" className="bot-detail-mock-writeback" onClick={mockWriteback}>
                <Sparkles size={14} aria-hidden="true" />模拟创作完成回写
              </button>
            </div>
          </div>
        </section>
      )}
    </div>
  );
}
