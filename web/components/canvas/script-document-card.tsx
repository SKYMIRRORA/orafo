"use client";

import { useMemo, useState } from "react";
import { Pencil } from "lucide-react";
import { readScriptDocument, scriptDateLabel } from "@/lib/orafo/script-document";
import "./script-document-card.css";

export function ScriptDocumentCard(props: { title: string; updatedAt?: number; document: string; onEdit: () => void }) {
  const view = useMemo(() => readScriptDocument(props.document), [props.document]);
  const [selected, setSelected] = useState("");
  const active = view.sections.some((section) => section.id === selected || section.children.some((child) => child.id === selected))
    ? selected
    : view.sections[0]?.id ?? "";
  const section = view.sections.find((item) => item.id === active || item.children.some((child) => child.id === active));
  const child = section?.children.find((item) => item.id === active);
  const body = child?.body ?? section?.body ?? view.prose;
  const heading = child?.label ?? section?.label ?? "";
  const date = scriptDateLabel(props.updatedAt);
  return <div className="script-doc" data-script-document={view.empty ? "empty" : "ready"}>
    <div className="script-doc-head">
      <button type="button" onClick={props.onEdit}><Pencil size={14} />编辑</button>
      <h2>{props.title || "未命名剧本"}</h2>
      {date && <p>{date}</p>}
    </div>
    {view.empty ? <div className="script-doc-empty"><p>还没有内容。</p><p>把需求告诉剧本编导，会在这里逐步写下故事大纲、人物设定、背景设计、场景设计、道具设计和分集剧本。</p></div> : <div className={`script-doc-layout${view.sections.length ? "" : " is-prose"}`}>
      {view.sections.length > 0 && <nav aria-label="文稿目录">{view.sections.map((item) => <div key={item.id}>
        <button type="button" aria-current={active === item.id ? "true" : undefined} className={active === item.id ? "is-active" : ""} onClick={() => setSelected(item.id)}>{item.label}</button>
        {item.children.length > 0 && <div className="script-doc-children">{item.children.map((episode) => <button type="button" key={episode.id} aria-current={active === episode.id ? "true" : undefined} className={active === episode.id ? "is-active" : ""} onClick={() => setSelected(episode.id)}>{episode.label}</button>)}</div>}
      </div>)}</nav>}
      <article aria-label="文稿正文">
        {heading && <h3>{heading}</h3>}
        <ScriptProse text={body} />
      </article>
    </div>}
  </div>;
}

function ScriptProse(props: { text: string }) {
  const blocks = props.text.replace(/\r\n?/g, "\n").split(/\n{2,}/).map((block) => block.trim()).filter(Boolean);
  return <div className="script-doc-prose">{blocks.map((block, index) => {
    const lines = block.split("\n").map((line) => line.trim()).filter(Boolean);
    const heading = /^(#{1,6})\s+(.+)$/.exec(lines[0] ?? "");
    if (heading && lines.length === 1) return <h4 key={index}>{heading[2]}</h4>;
    if (lines.every((line) => /^\s*[-*]\s+/.test(line) || /^\s*\d+[、.．]\s+/.test(line))) return <ul key={index}>{lines.map((line) => <li key={line}>{line.replace(/^\s*(?:[-*]|\d+[、.．])\s+/, "")}</li>)}</ul>;
    return <p key={index}>{lines.join("\n")}</p>;
  })}</div>;
}
