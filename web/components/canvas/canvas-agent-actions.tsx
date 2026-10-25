"use client";

import { Check, ChevronDown, FileText, ImageIcon } from "./canvas-icons";
import { generationQuoteLabel } from "@/lib/orafo/generation-quote";
import type { CanvasAgentAction, CanvasImageGenerationAction, CanvasMediaObservation, CanvasObjectTextAction } from "@/lib/orafo/canvas-agent-actions";
import "./canvas-agent-actions.css";

export type CanvasAgentActionReceipt = { state: "submitting" | "submitted" | "unknown" | "rejected"; runId?: string };
export type CanvasAgentActionsProps = {
  actions: CanvasAgentAction[];
  targetTitle?: string;
  currentPrompt?: string;
  busy?: boolean;
  blockedReason?: string | null;
  receipts?: Record<string, CanvasAgentActionReceipt>;
  onApplyText?: (action: CanvasObjectTextAction) => void;
  onConfirmGeneration?: (action: CanvasImageGenerationAction) => void;
  onDiscard?: (action: CanvasAgentAction) => void;
  onViewRun?: (runId: string) => void;
};

export function CanvasAgentActions(props: CanvasAgentActionsProps) {
  if (!props.actions.length) return null;
  return <div className="canvas-agent-actions" aria-label="待确认的工具建议">{props.actions.map(action => {
    const receipt = props.receipts?.[action.id];
    const image = action.kind === "image_generation";
    const originalRunId = receipt?.runId ?? (image && receipt?.state === "unknown" ? action.childRunId : undefined);
    const state = receipt?.state === "submitting" ? "正在核对" : receipt?.state === "submitted" ? "已提交" : receipt?.state === "unknown" ? "结果待核对" : receipt?.state === "rejected" ? "需要重新核对" : image ? "等待确认" : "等待审阅";
    const canConfirm = !props.busy && !props.blockedReason && !receipt && (image ? !!props.onConfirmGeneration : !!props.onApplyText);
    return <article key={action.id} className="canvas-agent-action">
      <header><span>{image ? <ImageIcon size={16} /> : <FileText size={16} />}{image ? "生成建议" : "修改建议"}</span><small>{state}</small></header>
      <div className="canvas-agent-action-body">
        <h3>{props.targetTitle || "当前节点"}</h3>
        {image ? <>
          <dl className="canvas-agent-action-facts"><div><dt>模型</dt><dd>{action.model}</dd></div><div><dt>本次生成</dt><dd>1 张图片，{action.size}</dd></div><div><dt>参考图</dt><dd>未消费参考图</dd></div><div><dt>本次积分</dt><dd>{generationQuoteLabel(action.quote)}</dd></div></dl>
          <details className="canvas-agent-action-quote"><summary>报价明细<ChevronDown size={13} /></summary><p>{action.quote.lines[0].model}，1 张 × {action.quote.lines[0].perCall} 积分</p><p>价目 {action.quote.version}</p></details>
        </> : <p className="canvas-agent-action-title">新标题：{action.title}</p>}
        {props.currentPrompt !== undefined && !image && <details className="canvas-agent-action-before"><summary>当前描述<ChevronDown size={13} /></summary><p>{props.currentPrompt || "尚未填写描述"}</p></details>}
        <div className="canvas-agent-action-prompt"><span>{image ? "本次完整描述" : "建议的新描述"}</span><p>{action.prompt}</p></div>
        {image && !receipt && <p className="canvas-agent-action-note">确认时重新核对节点、模型与积分。生成结果进入候选，采用需要另行确认。</p>}
        {props.blockedReason && <p className="canvas-agent-action-note" role="status">{props.blockedReason}</p>}
        {receipt?.state === "unknown" && <p className="canvas-agent-action-note" role="status">这次请求的结果还未核实，请查看原任务。</p>}
        {receipt?.state === "rejected" && <p className="canvas-agent-action-note" role="status">节点、模型或报价需要重新核对，请重新提出建议。</p>}
        {originalRunId && <div className="canvas-agent-action-run"><span>原任务</span><code>{originalRunId}</code>{props.onViewRun && <button type="button" onClick={() => props.onViewRun?.(originalRunId)}>查看原任务</button>}</div>}
      </div>
      {!receipt && <footer>{props.onDiscard && <button type="button" className="canvas-agent-action-discard" disabled={props.busy} onClick={() => props.onDiscard?.(action)}>{image ? "暂不生成" : "保留原稿"}</button>}<button type="button" className="canvas-agent-action-confirm" disabled={!canConfirm} onClick={() => { if (action.kind === "image_generation") props.onConfirmGeneration?.(action); else props.onApplyText?.(action); }}><Check size={15} />{image ? `确认生成 1 张 · ${generationQuoteLabel(action.quote)}` : "采用修改"}</button></footer>}
    </article>;
  })}</div>;
}

export function CanvasMediaObservations({ observations }: { observations: CanvasMediaObservation[] }) {
  if (!observations.length) return null;
  return <details className="canvas-agent-observations">
    <summary><span>媒体观察范围</span><ChevronDown size={14} /></summary>
    <ul>{observations.map((observation, index) => <li key={`${observation.kind}:${observation.assetId}:${index}`}>
      <header><span>{observation.kind === "image_pixels" ? "图片像素" : "文件信息"}</span><small>{observation.inputStatus === "sent_to_model" ? "已送入本轮模型" : observation.inputStatus === "prepared" ? "已准备，尚未送入模型" : "只读元信息"}</small></header>
      <p>{observation.coverage}</p>
      <p className="canvas-agent-observation-format">{observation.mimeType}{observation.width > 0 && observation.height > 0 ? `，${observation.width} × ${observation.height}` : ""}{observation.durationMs > 0 ? `，时长 ${observation.durationMs / 1000} 秒` : ""}{observation.detail === "low" ? "，低细节输入" : ""}</p>
      {observation.limitations.length > 0 && <ul>{observation.limitations.map((limitation, item) => <li key={`${item}:${limitation}`}>{limitation}</li>)}</ul>}
    </li>)}</ul>
  </details>;
}
