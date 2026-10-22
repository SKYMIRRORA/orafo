"use client";

import { useRef, useState } from "react";
import { ChevronDown, FileText, LoaderCircle, LocateFixed, RefreshCw, Square } from "lucide-react";
import { isTextTaskActive, type TextTaskHistoryEntry } from "@/lib/orafo/text-task-history";
import "./workspace-text-tasks.css";

export type WorkspaceTextTasksProps = {
  records: TextTaskHistoryEntry[];
  cardTitle: (id: string) => string;
  onFocus: (id: string) => void;
  onReview: (record: TextTaskHistoryEntry) => void | Promise<void>;
  onCancel: (record: TextTaskHistoryEntry) => void | Promise<void>;
  onRefresh: () => void | Promise<void>;
};

const LABELS: Record<string, string> = {
  submitting: '提交待核对',
  queued: "排队中", running: "创作中", paused: "已暂停", waiting_input: "等待补充", waiting_approval: "等待确认",
  waiting_external: "结果待核对", succeeded: "已完成", failed: "未完成", cancelled: "已取消", interrupted: "已中断",
};
const MODES = { general: "全能创作", screenwriter: "剧本编导", director: "导演执导" };

export function WorkspaceTextTasks(props: WorkspaceTextTasksProps) {
  const active = props.records.filter(isTextTaskActive).length;
  const [busy, setBusy] = useState<string[]>([]);
  const busyRef = useRef(new Set<string>());
  const perform = (key: string, action: () => void | Promise<void>) => {
    if (busyRef.current.has(key)) return;
    busyRef.current.add(key); setBusy([...busyRef.current]);
    void Promise.resolve().then(action).catch(() => { /* The caller reports actionable failures. */ }).finally(() => {
      busyRef.current.delete(key); setBusy([...busyRef.current]);
    });
  };
  return <details className="workspace-text-tasks" aria-label="文字创作记录">
    <summary><FileText size={13} /><strong>文字创作记录</strong><span>{active > 0 ? `${active} 项未结束` : `${props.records.length} 项`}</span><ChevronDown size={13} /></summary>
    <div className="workspace-text-tasks-body">
      <div className="workspace-text-tasks-toolbar"><span>保留最近的文字任务</span><button type="button" disabled={busy.includes("refresh")} onClick={() => perform("refresh", props.onRefresh)}><RefreshCw size={11} className={busy.includes("refresh") ? "is-spinning" : ""} />刷新</button></div>
      {props.records.length === 0 && <p className="workspace-text-tasks-empty">开始对话后，任务会记录在这里。刷新页面也能继续查看。</p>}
      <div className="workspace-text-task-list">
        {props.records.map(task => {
          const unknown = task.state === 'submitting' || task.state === "waiting_external" || !LABELS[task.state];
          const working = task.state === "queued" || task.state === "running";
          const key = task.runId;
          return <article key={key} className={`workspace-text-task is-${task.state === "succeeded" ? "complete" : task.state === "failed" || task.state === "interrupted" ? "failed" : "pending"}`}>
            <header><button type="button" className="workspace-text-task-target" onClick={() => props.onFocus(task.cardId)} title="定位到这个节点"><LocateFixed size={11} /><span>{props.cardTitle(task.cardId) || "节点已移除"}</span></button><span className="workspace-text-task-state">{working && <LoaderCircle size={10} className="is-spinning" />}{LABELS[task.state] ?? "状态待核对"}</span></header>
            <p className="workspace-text-task-instruction" title={task.instruction}>{task.instruction}</p>
            {task.reply && <p className="workspace-text-task-reply">{task.reply}</p>}
            {unknown && <p className="workspace-text-task-note">只核对原任务，不会重新调用模型。</p>}
            <footer><span>{MODES[task.mode]} · {new Date(task.createdAt).toLocaleTimeString("zh-CN", { hour: "2-digit", minute: "2-digit" })}</span><div>
              {task.state === "succeeded" && <button type="button" disabled={busy.includes(key)} onClick={() => perform(key, () => props.onReview(task))}>查看回复</button>}
              {unknown && <button type="button" disabled={busy.includes("refresh")} onClick={() => perform("refresh", props.onRefresh)}>核对状态</button>}
              {isTextTaskActive(task) && !task.recoveredFromServer && <button type="button" disabled={busy.includes(key)} onClick={() => perform(key, () => props.onCancel(task))}><Square size={9} />取消</button>}
            </div></footer>
          </article>;
        })}
      </div>
    </div>
  </details>;
}
