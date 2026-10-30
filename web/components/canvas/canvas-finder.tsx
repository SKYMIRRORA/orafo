"use client";

import { useEffect, useId, useMemo, useRef, useState } from "react";
import { ScrollText, MapPin, Search, Video, UserRound } from "./canvas-icons";
import type { GraphNode } from "@/lib/studio";
import "./canvas-finder.css";

const KIND_ICON = { script: ScrollText, character: UserRound, scene: MapPin, shot: Video } as const;
const KIND_LABEL = { script: "剧本", character: "人物", scene: "场地", shot: "镜头" } as const;
const KIND_ORDER = ["shot", "character", "scene", "script"] as const;

/** First page size for the finder list; "查找更多" grows by this step. */
export const FINDER_PAGE_SIZE = 8;

/** Rank: exact title first, then prefix, then a word inside the prompt. */
function rank(node: GraphNode, needle: string) {
  const title = node.title.trim().toLocaleLowerCase();
  if (!title) return node.prompt.toLocaleLowerCase().includes(needle) ? 3 : 99;
  if (title === needle) return 0;
  if (title.startsWith(needle)) return 1;
  if (title.includes(needle)) return 2;
  return node.prompt.toLocaleLowerCase().includes(needle) ? 3 : 99;
}

/** All ranked matches (no page cap). */
export function rankNodes(nodes: GraphNode[], query: string): GraphNode[] {
  const needle = query.trim().toLocaleLowerCase();
  const rows = needle ? nodes.filter(node => rank(node, needle) < 99) : nodes;
  return [...rows]
    .map(node => ({ node, score: needle ? rank(node, needle) : 9, order: KIND_ORDER.indexOf(node.kind) }))
    .sort((a, b) => a.score - b.score || a.order - b.order || a.node.title.localeCompare(b.node.title, "zh"))
    .map(row => row.node);
}

export function searchNodes(nodes: GraphNode[], query: string, limit = FINDER_PAGE_SIZE): GraphNode[] {
  return rankNodes(nodes, query).slice(0, limit);
}

export function CanvasFinder({ open, nodes, onOpenChange, onFocus }: {
  open: boolean;
  nodes: GraphNode[];
  onOpenChange: (open: boolean) => void;
  onFocus: (id: string) => void;
}) {
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const [limit, setLimit] = useState(FINDER_PAGE_SIZE);
  const input = useRef<HTMLInputElement>(null);
  const listId = useId();
  const ranked = useMemo(() => rankNodes(nodes, query), [nodes, query]);
  const matches = useMemo(() => ranked.slice(0, limit), [ranked, limit]);
  const remaining = Math.max(0, ranked.length - matches.length);
  useEffect(() => { if (open) { setQuery(""); setActive(0); setLimit(FINDER_PAGE_SIZE); } }, [open]);
  useEffect(() => { setLimit(FINDER_PAGE_SIZE); setActive(0); }, [query]);
  useEffect(() => { setActive(value => Math.min(value, Math.max(0, matches.length - 1))); }, [matches.length]);
  if (!open) return null;
  const pick = (node?: GraphNode) => {
    if (!node) return;
    onOpenChange(false);
    onFocus(node.id);
  };
  return <div className="canvas-finder" role="dialog" aria-modal="true" aria-label="查找画布节点">
    <div className="canvas-finder-field">
      <Search size={15} aria-hidden="true" />
      <input
        ref={input}
        aria-label="节点名称或描述"
        aria-controls={listId}
        aria-activedescendant={matches[active] ? `${listId}-${matches[active].id}` : undefined}
        placeholder="按名称或描述找节点"
        value={query}
        autoFocus
        onChange={event => { setQuery(event.target.value); setActive(0); }}
        onKeyDown={event => {
          event.stopPropagation();
          if (event.key === "Escape") { event.preventDefault(); onOpenChange(false); return; }
          if (event.key === "ArrowDown") { event.preventDefault(); setActive(value => matches.length ? (value + 1) % matches.length : 0); return; }
          if (event.key === "ArrowUp") { event.preventDefault(); setActive(value => matches.length ? (value - 1 + matches.length) % matches.length : 0); return; }
          if (event.key === "Enter") { event.preventDefault(); pick(matches[active]); }
        }}
      />
    </div>
    <ul id={listId} role="listbox" aria-label="匹配的节点">
      {matches.map((node, index) => {
        const Icon = KIND_ICON[node.kind];
        return <li
          key={node.id}
          id={`${listId}-${node.id}`}
          role="option"
          aria-selected={index === active}
          className={index === active ? "is-active" : undefined}
          onPointerEnter={() => setActive(index)}
          onClick={() => pick(node)}
        >
          <span className="canvas-finder-kind"><Icon size={13} />{KIND_LABEL[node.kind]}</span>
          <span className="canvas-finder-title">{node.title.trim() || KIND_LABEL[node.kind]}</span>
          <span className="canvas-finder-detail">{node.prompt.trim().replace(/\s+/g, " ").slice(0, 48)}</span>
        </li>;
      })}
      {!matches.length && <li className="canvas-finder-empty" aria-live="polite">没有这个节点。换个词，或者先新建一张卡。</li>}
    </ul>
    {remaining > 0 && (
      <button
        type="button"
        className="canvas-finder-more"
        onClick={() => setLimit(value => value + FINDER_PAGE_SIZE)}
      >
        查找更多（还有 {remaining} 条）
      </button>
    )}
    <p className="canvas-finder-hint">↑↓ 选择，Enter 定位，Esc 关闭{ranked.length > FINDER_PAGE_SIZE ? ` · 共 ${ranked.length} 条` : ""}</p>
    <button type="button" className="canvas-finder-backdrop" aria-label="关闭查找" onClick={() => onOpenChange(false)} />
  </div>;
}
