"use client";

import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { FunctionHelp } from "@/components/function-help";
import { SMART_EDIT_MODES, type SmartEditMode } from "@/lib/orafo/smart-edit";
import "./smart-edit.css";

export function SmartEditDialog({ open, shotCount, videoCount, selectedTitle, canBatch, batchReason, onOpenChange, onMode, onBatch }: {
  open: boolean;
  shotCount: number;
  videoCount: number;
  selectedTitle: string;
  canBatch: boolean;
  batchReason: string;
  onOpenChange: (open: boolean) => void;
  onMode: (mode: SmartEditMode) => void;
  onBatch: () => void;
}) {
  return <Dialog open={open} onOpenChange={onOpenChange}>
    <DialogContent className="canvas-settings-dialog canvas-surface canvas-modal">
      <DialogHeader className="settings-head">
        <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 12, paddingRight: 32 }}><DialogTitle className="settings-title">智能剪辑</DialogTitle><FunctionHelp topic="timeline" compact /></div>
        <DialogDescription>用现有镜头、台词和时间线来剪。这里不会新生成一段成片。</DialogDescription>
      </DialogHeader>
      <div className="canvas-modal-body">
        <div className="smart-edit">
          <p>当前 {shotCount} 个镜头，其中 {videoCount} 个已有画面。{selectedTitle ? `正在看「${selectedTitle}」。` : "还没有选中镜头。"}</p>
          <div className="smart-edit-modes">
            {SMART_EDIT_MODES.map((mode) => <button type="button" key={mode.id} onClick={() => onMode(mode.id)}>
              <strong>{mode.label}</strong>
              <small>{mode.detail}</small>
            </button>)}
          </div>
          <div className="smart-edit-batch">
            <p>{batchReason || "批量广告会改其余空镜的描述，已经写过的镜头不动。"}</p>
            <button type="button" className="primary-button" disabled={!canBatch} onClick={onBatch}>写入空镜</button>
          </div>
        </div>
      </div>
    </DialogContent>
  </Dialog>;
}
