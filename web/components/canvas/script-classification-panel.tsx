"use client";

import { useState } from "react";
import { arrangeScriptForGeneral, chooseKeywords, screenwriterBrief, scriptCategories, scriptIsBlank } from "@/lib/orafo/script-classification";

type Props = {
  document: string;
  draft: string;
  busy: boolean;
  onGenerate: (instruction: string) => boolean | void;
  onArrange: (document: string, ready: boolean) => void;
};

export function ScriptClassificationPanel({ document, draft, busy, onGenerate, onArrange }: Props) {
  const [categoryId, setCategoryId] = useState(scriptCategories[0].id);
  const [picked, setPicked] = useState<string[]>([]);
  const [custom, setCustom] = useState("");
  const [note, setNote] = useState("");
  const category = scriptCategories.find(item => item.id === categoryId) ?? scriptCategories[0];
  const choice = chooseKeywords(category.id, picked, "");
  const canGenerate = choice.keywords.length > 0 || custom.trim().length >= 2;

  const blank = scriptIsBlank(document);

  const toggle = (word: string) => {
    setPicked(current => {
      if (current.includes(word)) return current.filter(item => item !== word);
      if (current.length >= 3) return current;
      return [...current, word];
    });
    setNote("");
  };

  const generate = () => {
    const next = chooseKeywords(category.id, picked, custom);
    if (next.error || !next.keywords.length) { setNote(next.error ?? "再选至少一个关键词"); return; }
    const instruction = screenwriterBrief(category.id, next.keywords);
    if (!instruction) { setNote("这个分类还不能生成"); return; }
    if (!blank) { setNote("文稿里已经有内容。一键生成只用于空稿，已有稿用整理。"); return; }
    // R-1029-05 D4-07：只有父层真正受理后才写「已交给」；被拦时如实说明。
    const accepted = onGenerate(instruction);
    setNote(accepted === false ? "没有发出：当前不能生成，原因见右侧对话区。" : "已交给剧本编导。这一步会调用文字模型，不出图。");
  };

  const arrange = () => {
    const source = document.trim() ? document : draft.trim();
    if (scriptIsBlank(source)) { setNote("先把已有剧本写进文稿或输入框，再整理。"); return; }
    const result = arrangeScriptForGeneral(source);
    if (!result.document) { setNote(result.notes.join("")); return; }
    onArrange(result.document, result.ready);
    setNote(result.notes.join(""));
  };

  return <section className="script-class" aria-label="剧本分类">
    <h3>选一个分类，再选最多三个关键词</h3>
    <div className="script-class-categories" role="listbox" aria-label="剧本分类">
      {scriptCategories.map(item => <button type="button" key={item.id} aria-pressed={item.id === category.id} disabled={busy} onClick={() => { setCategoryId(item.id); setPicked([]); setNote(""); }}>{item.name}</button>)}
    </div>
    <p>{category.opening}</p>
    <div className="script-class-keywords" aria-label={`${category.name}的关键词`}>
      {category.keywords.map(word => <button type="button" key={word} aria-pressed={picked.includes(word)} disabled={busy || (!picked.includes(word) && picked.length >= 3)} onClick={() => toggle(word)}>{word}</button>)}
    </div>
    <label className="script-class-custom">自己写一个
      <input value={custom} maxLength={8} disabled={busy} placeholder="2 到 8 个字" onChange={event => { setCustom(event.target.value); setNote(""); }} />
    </label>
    <div className="script-class-actions">
      <button type="button" disabled={busy || !canGenerate} onClick={generate}>剧本编导生成</button>
      <button type="button" disabled={busy || (blank && scriptIsBlank(draft))} onClick={arrange}>整理给全能创作</button>
    </div>
    {note && <p className="script-class-note" role="status">{note}</p>}
  </section>;
}
