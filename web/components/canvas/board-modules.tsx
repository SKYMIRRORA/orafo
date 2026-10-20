"use client";

import { useState } from "react";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { STUDIO_FONTS, STUDIO_STICKERS, type StudioFontId, type StudioStickerId } from "@/lib/orafo/studio-packs";
import "./board-modules.css";

export function BoardModuleDialog({ kind, onOpenChange, onSticker, onTypeface }: {
  kind: "sticker" | "font" | null;
  onOpenChange: (open: boolean) => void;
  onSticker: (id: StudioStickerId) => void;
  onTypeface: (id: StudioFontId, text: string) => void;
}) {
  const [face, setFace] = useState<StudioFontId>("sans-serif");
  const [text, setText] = useState<string>(STUDIO_FONTS[0].sample);
  const chosen = STUDIO_FONTS.find((item) => item.id === face) ?? STUDIO_FONTS[0];
  return <Dialog open={kind !== null} onOpenChange={onOpenChange}>
    <DialogContent className="canvas-settings-dialog canvas-surface canvas-modal">
      <DialogHeader className="settings-head">
        <DialogTitle className="settings-title">{kind === "font" ? "字体" : "表情包"}</DialogTitle>
        <DialogDescription>{kind === "font" ? "新文字默认用这一套。导出固定为已授权的 Noto。" : "这些符号在已授权的 Noto Sans SC 里。点一下就放到画布。"}</DialogDescription>
      </DialogHeader>
      <div className="canvas-modal-body">
        {kind === "font" ? <div className="board-module">
          <div className="board-module-fonts" role="radiogroup" aria-label="字体">
            {STUDIO_FONTS.map((item) => <button type="button" key={item.id} role="radio" aria-pressed={face === item.id} onClick={() => { setFace(item.id); setText(item.sample); }}>
              <small>{item.label}</small>
              <strong style={{ fontFamily: item.preview }}>{item.sample}</strong>
              <small>导出 {item.exportName}</small>
            </button>)}
          </div>
          <label>要写的字
            <input aria-label="字体示例" maxLength={40} value={text} onChange={(event) => setText(event.target.value)} style={{ fontFamily: chosen.preview }} />
          </label>
          <p>只提供无衬线和衬线。本机没有对应 Noto 时，画布用系统黑体或宋体近似，导出仍按 Noto Sans SC 或 Noto Serif SC 固定。</p>
          <button type="button" className="primary-button" onClick={() => onTypeface(face, text)}>放到画布</button>
        </div> : <div className="board-module">
          <div className="board-module-grid">
            {STUDIO_STICKERS.map((item) => <button type="button" key={item.id} aria-label={item.label} onClick={() => onSticker(item.id)}><span aria-hidden="true">{item.glyph}</span><small>{item.label}</small></button>)}
          </div>
          <p>和「制作」里的表情包是同一套。选中已有图文时放在那张图上，否则新建一张。</p>
        </div>}
      </div>
    </DialogContent>
  </Dialog>;
}
