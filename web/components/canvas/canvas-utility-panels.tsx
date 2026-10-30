"use client";

import { useEffect, useId, useMemo, useRef, useState, type RefObject } from "react";
import { Hand, Mouse, Move, X } from "lucide-react";
import { Popover as PopoverPrimitive } from "radix-ui";
import { canvasShortcutBoundaryNote, canvasShortcutGroups } from "@/lib/orafo/canvas-shortcuts";
import { useWorkspacePortalContainer } from "@/components/ui/dialog";
export { GenerationHistoryDialog } from "./generation-history";
export { CharacterLookDialog } from "./character-look";
import "./canvas-utility-panels.css";

function ShortcutGesture({ gesture }: { gesture: string }) {
  const touch = gesture === "捏合" || gesture === "双指滑动";
  return <span className="canvas-shortcut-gesture">
    <span className={`canvas-shortcut-gesture-icon${touch ? " is-touch" : ""}`} aria-hidden>
      {touch ? <Hand size={22} strokeWidth={1.5} /> : <Mouse size={21} strokeWidth={1.5} />}
      {touch ? <Move size={11} className="canvas-shortcut-motion" /> : <i className={gesture === "右键空白" ? "is-right" : ""} />}
    </span>
    <span>{gesture}</span>
  </span>;
}

const shortcutGestures = new Set(["双击空白", "右键空白", "点空白", "捏合", "滚轮", "双指滑动", "拖动"]);

export function CanvasShortcutPanel({ open, onOpenChange, anchorRef, workspaceRef }: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  anchorRef: RefObject<HTMLButtonElement | null>;
  workspaceRef: RefObject<HTMLElement | null>;
}) {
  const titleId = useId();
  const hintId = useId();
  const workspaceContainer = useWorkspacePortalContainer();
  const interactedOutside = useRef(false);
  const [mac] = useState(() => /Mac|iPhone|iPad|iPod/.test(navigator.platform));
  // The keyboard/menu can open this panel too, without a PopoverTrigger.
  const anchor = useMemo(() => ({ current: { getBoundingClientRect: () => {
    const button = anchorRef.current?.getBoundingClientRect();
    if (button?.width) return button;
    const workspace = workspaceRef.current?.getBoundingClientRect();
    return DOMRect.fromRect({ x: workspace ? workspace.x + workspace.width / 2 : window.innerWidth / 2, y: (workspace?.bottom ?? window.innerHeight) - 64, width: 0, height: 0 });
  } } }), [anchorRef, workspaceRef]);

  return <PopoverPrimitive.Root open={open} onOpenChange={onOpenChange}>
    <PopoverPrimitive.Anchor virtualRef={anchor} />
    <PopoverPrimitive.Portal container={workspaceContainer}>
    <PopoverPrimitive.Content className="canvas-shortcut-panel" side="top" sideOffset={14} collisionPadding={16}
      aria-labelledby={titleId} aria-describedby={hintId}
      onOpenAutoFocus={() => { interactedOutside.current = false; }}
      onKeyDown={event => {
        event.stopPropagation();
        if (event.key === "?") onOpenChange(false);
      }}
      onCloseAutoFocus={event => {
        event.preventDefault();
        if (!interactedOutside.current) (anchorRef.current ?? workspaceRef.current?.querySelector<HTMLButtonElement>('.canvas-more'))?.focus({ preventScroll: true });
      }}
      onInteractOutside={event => {
        if (anchorRef.current?.contains(event.target as Node)) event.preventDefault();
        else interactedOutside.current = true;
      }}>
      <h2 id={titleId} className="sr-only">画布快捷键</h2>
      <PopoverPrimitive.Close className="canvas-shortcut-close" aria-label="关闭快捷键"><X size={22} strokeWidth={1.6} /></PopoverPrimitive.Close>
      <div className="canvas-shortcut-grid">
        {canvasShortcutGroups.map((group) => <section key={group.title} aria-label={group.title}>
          <h3>{group.title}</h3>
          <ul>
            {group.items.map((item) => <li key={item.id}>
              <span className="canvas-shortcut-label">{item.label}</span>
              <span className="canvas-shortcut-chords">
                {item.chords.map((chord, index) => <span className="canvas-shortcut-keys" key={`${item.id}-${index}`}>
                  {index > 0 && <span className="canvas-shortcut-or">或</span>}
                  {chord.map((key, keyIndex) => <span className="canvas-shortcut-key" key={key}>
                    {keyIndex > 0 && <span className="canvas-shortcut-plus" aria-hidden>+</span>}
                    {shortcutGestures.has(key) ? <ShortcutGesture gesture={key} /> : <kbd>{key === "Ctrl" && mac ? "⌘" : key === "空格" ? "Space" : key}</kbd>}
                  </span>)}
                </span>)}
              </span>
            </li>)}
          </ul>
        </section>)}
      </div>
      <p className="canvas-shortcut-boundary" role="note">{canvasShortcutBoundaryNote()}</p>
      <p className="sr-only" id={hintId}>{mac ? "⌘ Command" : "Ctrl"} 组合键适用于当前画布，输入时保留文字编辑快捷键。</p>
      <PopoverPrimitive.Arrow className="canvas-shortcut-arrow" width={16} height={8} />
    </PopoverPrimitive.Content>
    </PopoverPrimitive.Portal>
  </PopoverPrimitive.Root>;
}

