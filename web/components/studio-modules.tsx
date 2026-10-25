"use client";

import { useState } from "react";
import type { PosterLayout, Project } from "@/lib/studio";
import { addSticker, applyTypeface, STUDIO_FONTS, STUDIO_STICKERS, typefaceId, type StudioFontId } from "@/lib/orafo/studio-packs";

const tabs = ["图文", "表情包", "字体", "素材", "镜头计划", "短片", "漫画", "方法"] as const;
type Tab = (typeof tabs)[number];

export function ShotPlanPanel({ project, onChange, onOpenTimeline }: { project: Project; onChange: (project: Project) => void; onOpenTimeline?: () => void }) {
  return <><p>这里修改镜头预计时长；已保存的片段入点、时长和位置在实际剪辑中单独编辑。</p>{onOpenTimeline && <button type="button" className="pack-apply" onClick={onOpenTimeline}>打开实际剪辑</button>}<ul className="module-list">{project.shots.map(shot => <li key={shot.id}><span>{shot.title}</span><input aria-label={`${shot.title}时长`} type="number" min={1} value={shot.duration} onChange={event => { const duration = Math.max(1, Number(event.target.value) || 1); onChange({ ...project, shots: project.shots.map(item => item.id === shot.id ? { ...item, duration } : item) }); }} /></li>)}</ul></>;
}

export function StudioModules({ project, assets, onChange, onOpenTimeline }: { project: Project; assets: { id: string; name: string; image: string }[]; onChange: (project: Project) => void; onOpenTimeline?: () => void }) {
  const [tab, setTab] = useState<Tab>("图文");
  const [picked, setPicked] = useState("");
  const [note, setNote] = useState("");
  const workbook = project.workbook ?? { design: "", film: "", comic: "", method: "", typeface: "" };
  const posters = project.shots.filter((shot): shot is typeof shot & { layout: PosterLayout } => shot.kind === "poster" && !!shot.layout);
  const posterId = posters.some((shot) => shot.id === picked) ? picked : posters[0]?.id ?? "";
  const typeface = typefaceId(workbook.typeface);
  const write = (next: Project) => onChange({ ...next, updatedAt: Date.now() });
  const chooseTab = (item: Tab) => { setTab(item); setNote(""); };
  const editPoster = (shotId: string, change: (layout: PosterLayout) => PosterLayout) => {
    const shot = posters.find((item) => item.id === shotId);
    if (!shot) return null;
    const layout = change(shot.layout);
    if (layout === shot.layout) return shot.layout;
    write({ ...project, shots: project.shots.map((item) => item.id === shot.id ? { ...item, layout } : item) });
    return layout;
  };
  const chooseTypeface = (id: StudioFontId) => {
    if (typeface === id) return;
    setNote("");
    write({ ...project, workbook: { ...workbook, typeface: id } });
  };
  const useTypeface = () => {
    if (!typeface || !posterId) return;
    const shot = posters.find((item) => item.id === posterId);
    if (!shot?.layout.elements.some((element) => element.type === "text")) {
      setNote("这张图文还没有文字。");
      return;
    }
    const layout = editPoster(posterId, (current) => applyTypeface(current, typeface));
    const font = STUDIO_FONTS.find((item) => item.id === typeface);
    setNote(layout === shot.layout ? "文字已经是这套字体。" : `已把「${shot.title}」的文字换成${font?.label ?? "这套字体"}。`);
  };
  const placeSticker = (stickerId: string) => {
    const shot = posters.find((item) => item.id === posterId);
    const sticker = STUDIO_STICKERS.find((item) => item.id === stickerId);
    if (!shot || !sticker) return;
    editPoster(shot.id, (current) => addSticker(current, sticker.id, crypto.randomUUID()));
    setNote(`已把${sticker.label}放到「${shot.title}」。`);
  };
  return (
    <div className="studio-modules">
      <div className="module-tabs" role="tablist" aria-label="制作模块">
        {tabs.map((item) => (
          <button type="button" key={item} role="tab" aria-selected={tab === item} className={tab === item ? "is-on" : ""} onClick={() => chooseTab(item)}>{item}</button>
        ))}
      </div>
      {tab === "图文" && (
        <label className="settings-block">
          <span>版面说明</span>
          <textarea aria-label="图文" value={workbook.design} onChange={(event) => write({ ...project, workbook: { ...workbook, design: event.target.value } })} />
        </label>
      )}
      {tab === "表情包" && (
        <div className="pack-panel">
          <p>点一下，放到所选图文上。这些符号包含在已授权的 Noto Sans SC 里，放上之后可以改颜色。</p>
          {posters.length > 0 ? (
            <label className="pack-target">图文
              <select aria-label="放到哪张图文" value={posterId} onChange={(event) => { setPicked(event.target.value); setNote(""); }}>
                {posters.map((shot) => <option key={shot.id} value={shot.id}>{shot.title || "图文"}</option>)}
              </select>
            </label>
          ) : <p>先建立一张图文，再把表情放上去。</p>}
          <div className="pack-stickers" role="group" aria-label="表情包">
            {STUDIO_STICKERS.map((sticker) => (
              <button type="button" key={sticker.id} disabled={!posterId} aria-label={`放入${sticker.label}`} onClick={() => placeSticker(sticker.id)}>
                <b aria-hidden="true">{sticker.glyph}</b>
                <span>{sticker.label}</span>
              </button>
            ))}
          </div>
          {note && <p role="status">{note}</p>}
        </div>
      )}
      {tab === "字体" && (
        <div className="pack-panel">
          <p>新文字默认用这一套。导出固定为已授权的 Noto Sans SC 或 Noto Serif SC。</p>
          <div className="pack-fonts" role="radiogroup" aria-label="项目字体">
            {STUDIO_FONTS.map((font) => (
              <button type="button" key={font.id} role="radio" aria-checked={typeface === font.id} className={typeface === font.id ? "is-on" : ""} style={{ fontFamily: font.preview }} onClick={() => chooseTypeface(font.id)}>
                <strong>{font.sample}</strong>
                <span>{font.label}</span>
                <small>导出 {font.exportName}</small>
              </button>
            ))}
          </div>
          {posters.length > 0 && (
            <label className="pack-target">图文
              <select aria-label="哪张图文换字体" value={posterId} onChange={(event) => { setPicked(event.target.value); setNote(""); }}>
                {posters.map((shot) => <option key={shot.id} value={shot.id}>{shot.title || "图文"}</option>)}
              </select>
            </label>
          )}
          <button type="button" className="pack-apply" disabled={!typeface || !posterId} onClick={useTypeface}>用到这张图文的文字</button>
          {note && <p role="status">{note}</p>}
        </div>
      )}
      {tab === "素材" && (
        <ul className="module-list">
          {assets.length ? assets.map((asset) => <li key={asset.id}><img src={asset.image} alt="" /><span>{asset.name}</span></li>) : <li>还没有素材</li>}
        </ul>
      )}
      {tab === "镜头计划" && (
        <ShotPlanPanel project={project} onChange={write} onOpenTimeline={onOpenTimeline} />
      )}
      {tab === "短片" && (
        <label className="settings-block">
          <span>镜头文稿</span>
          <textarea aria-label="短片" value={workbook.film || project.script.prompt} onChange={(event) => write({ ...project, workbook: { ...workbook, film: event.target.value }, script: { ...project.script, prompt: event.target.value }, prompt: event.target.value })} />
        </label>
      )}
      {tab === "漫画" && (
        <label className="settings-block">
          <span>分页</span>
          <textarea aria-label="漫画" value={workbook.comic || project.scenes.map((scene) => scene.title).join("\n")} onChange={(event) => write({ ...project, workbook: { ...workbook, comic: event.target.value } })} />
        </label>
      )}
      {tab === "方法" && (
        <label className="settings-block">
          <span>这次怎么做</span>
          <textarea aria-label="方法" value={workbook.method} onChange={(event) => write({ ...project, workbook: { ...workbook, method: event.target.value } })} />
        </label>
      )}
    </div>
  );
}
