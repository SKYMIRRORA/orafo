"use client";

import { useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { BookOpen, Check, ChevronDown, ChevronRight, Clapperboard, Sparkles } from "lucide-react";
import { creationLabel } from "@/lib/orafo/creation-brief";
import type { CreativeMode, ScriptTask } from "@/lib/orafo/script-assistant";
import { ResourceTags } from '../resource-tags';
import "./creation-mode-menu.css";

type Props = {
  menuClassName?: string;
  mode: CreativeMode;
  task?: ScriptTask;
  disabled?: boolean;
  onChange: (mode: CreativeMode, task?: ScriptTask) => void;
};

export function CreationModeMenu({ mode, task, disabled, onChange, menuClassName }: Props) {
  const [open, setOpen] = useState(false);
  const [scripts, setScripts] = useState(false);
  const [box, setBox] = useState<{ left: number; top: number; width: number; flip: boolean } | null>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const titleId = useId();

  useEffect(() => {
    if (!open) return;
    const coarse = window.matchMedia("(pointer: coarse)").matches;
    setScripts(coarse || mode === "screenwriter");
    const close = (event: PointerEvent) => {
      const target = event.target;
      if (target instanceof Node && (trigger.current?.contains(target) || panel.current?.contains(target))) return;
      setOpen(false);
    };
    const onKey = (event: KeyboardEvent) => { if (event.key === "Escape") setOpen(false); };
    document.addEventListener("pointerdown", close, true);
    window.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("pointerdown", close, true);
      window.removeEventListener("keydown", onKey);
    };
  }, [open, mode]);

  useLayoutEffect(() => {
    if (!open) return;
    const place = () => {
      const rect = trigger.current?.getBoundingClientRect();
      const menu = panel.current;
      if (!rect || !menu) return;
      const width = Math.min(248, window.innerWidth - 16);
      let left = rect.left;
      if (left + width > window.innerWidth - 8) left = window.innerWidth - width - 8;
      left = Math.max(8, left);
      const height = menu.offsetHeight;
      const gap = 8;
      const above = rect.top - gap;
      const below = window.innerHeight - rect.bottom - gap;
      let top = below >= height || below > above ? rect.bottom + gap : rect.top - gap - height;
      const limit = Math.max(gap, window.innerHeight - height - gap);
      top = Math.min(Math.max(gap, top), limit);
      const next = { left, top, width, flip: left + width + 168 > window.innerWidth - 8 };
      setBox(previous => previous && previous.left === next.left && previous.top === next.top && previous.width === next.width && previous.flip === next.flip ? previous : next);
    };
    place();
    window.addEventListener("resize", place);
    return () => window.removeEventListener("resize", place);
  }, [open, scripts]);

  const choose = (nextMode: CreativeMode, nextTask?: ScriptTask) => {
    onChange(nextMode, nextTask);
    setOpen(false);
  };

  const menu = open ? <div ref={panel} className={`creation-mode-menu${box?.flip ? " is-flip" : ""}${menuClassName ? ` ${menuClassName}` : ""}`} role="menu" aria-labelledby={titleId} style={box ? { left: box.left, top: box.top, width: box.width } : { left: 8, top: 8, visibility: "hidden" }}>
    <button type="button" role="menuitemradio" aria-checked={mode === "general"} className="creation-mode-option" onClick={() => choose("general")}>
      <Sparkles size={15} /><span className="creation-mode-copy"><span>全能创作</span><ResourceTags tags={['创作规划', '文字讨论']} /></span>{mode === "general" && <Check size={14} />}
    </button>
    <div className={`creation-mode-group${scripts ? " is-open" : ""}`}>
      <button type="button" className="creation-mode-option" aria-expanded={scripts} onClick={() => setScripts(value => !value)}>
        <BookOpen size={15} /><span className="creation-mode-copy"><span>剧本创编</span><ResourceTags tags={['文字创作', '剧本']} /></span><ChevronRight size={14} style={scripts ? { transform: "rotate(90deg)" } : undefined} />
      </button>
      {scripts && <div className="creation-mode-sub" role="group" aria-label="剧本创编">
        <button type="button" role="menuitemradio" aria-checked={mode === "screenwriter" && task === "original"} className="creation-mode-option" onClick={() => choose("screenwriter", "original")}>
          <span>原创剧本</span>{mode === "screenwriter" && task === "original" && <Check size={14} />}
        </button>
        <button type="button" role="menuitemradio" aria-checked={mode === "screenwriter" && task === "adaptation"} className="creation-mode-option" onClick={() => choose("screenwriter", "adaptation")}>
          <span>故事改编</span>{mode === "screenwriter" && task === "adaptation" && <Check size={14} />}
        </button>
      </div>}
    </div>
    <button type="button" role="menuitemradio" aria-checked={mode === "director"} className="creation-mode-option" onClick={() => choose("director")}>
      <Clapperboard size={15} /><span className="creation-mode-copy"><span>导演执导</span><ResourceTags tags={['分镜', '视听方案']} /></span>{mode === "director" && <Check size={14} />}
    </button>
  </div> : null;

  return <>
    <button ref={trigger} id={titleId} type="button" className="creation-mode-trigger" aria-haspopup="menu" aria-expanded={open} aria-label={creationLabel(mode, task)} disabled={disabled} onClick={() => setOpen(value => !value)}>
      {mode === "director" ? <Clapperboard size={14} /> : mode === "screenwriter" ? <BookOpen size={14} /> : <Sparkles size={14} />}
      <span className="creation-mode-label">{creationLabel(mode, task)}</span>
      <ChevronDown size={13} />
    </button>
    {typeof document !== "undefined" && menu ? createPortal(menu, document.body) : null}
  </>;
}
