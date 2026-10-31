"use client";

import { useMemo, useState } from "react";
import {
  FACT_PACK_DATE,
  FACTS,
  SCENES,
  buildReleasePack,
  countCopy,
  judgeSlot,
  priceTiers,
  publicFacts,
  readCampaignRequest,
  releaseDocument,
  rememberCampaignEntry,
  type CampaignView,
  type SceneId,
} from "@/lib/orafo/campaign";
import "./campaign-landing.css";
import { BRAND_NAME } from '@/lib/brand';

export default function CampaignLanding() {
  const request = useMemo(() => readCampaignRequest(location.pathname, location.search), []);
  const [scene, setScene] = useState<SceneId>(request.scene);
  const [view, setView] = useState<CampaignView>(request.view);
  const copy = SCENES[scene];
  const trial = publicFacts().find((fact) => fact.id === "trial");

  function begin() {
    rememberCampaignEntry(scene);
    location.assign("/#home");
  }

  return <div className="campaign-landing">
    <header className="campaign-top">
      <div className="campaign-brand"><span className="campaign-mark" aria-hidden="true" />{BRAND_NAME}</div>
      <button type="button" className="campaign-cta campaign-cta-quiet" onClick={begin}>{copy.cta}</button>
    </header>
    {view === "visit" && <Visit copy={copy} trial={trial?.text ?? ""} onBegin={begin} onScene={setScene} onPrice={() => setView("price")} />}
    {view === "price" && <Price onBack={() => setView("visit")} />}
    {view === "desk" && <Desk scene={scene} />}
  </div>;
}

function Visit({ copy, trial, onBegin, onScene, onPrice }: {
  copy: (typeof SCENES)[SceneId];
  trial: string;
  onBegin: () => void;
  onScene: (scene: SceneId) => void;
  onPrice: () => void;
}) {
  const others = (Object.keys(SCENES) as SceneId[]).filter((id) => id !== copy.id);
  return <>
    <section className="campaign-hero">
      <div>
        <p className="campaign-kicker">{copy.kicker}</p>
        <h1>{copy.title}</h1>
        <p className="campaign-lede">{copy.lede}</p>
        <div className="campaign-actions">
          <button type="button" className="campaign-cta" id="cta" onClick={onBegin}>{copy.cta}</button>
          <p className="campaign-meta">{trial}</p>
        </div>
      </div>
      <Stage frames={copy.frames} note={copy.frameNote} />
    </section>
    <section className="campaign-band">
      <h2>打开之后</h2>
      <ol>
        <li><span>01</span><div><strong>这句话留在剧本里</strong><p>你写的那一句还在，不会被方案换成另一段故事。</p></div></li>
        <li><span>02</span><div><strong>{copy.mid}</strong><p>{copy.midBody}</p></div></li>
        <li><span>03</span><div><strong>改一镜，留住其余</strong><p>改其中一个镜头的描述，不把其他镜头重写掉。</p></div></li>
      </ol>
      <h2>另外的开头</h2>
      <div className="campaign-alts">
        {others.map(id => <button type="button" key={id} onClick={() => onScene(id)}><div><strong>{SCENES[id].cta}</strong><p>{SCENES[id].kicker}</p></div></button>)}
      </div>
      <div className="campaign-close">
        <p>{copy.close}</p>
        <button type="button" className="campaign-cta" onClick={onBegin}>{copy.cta}</button>
      </div>
    </section>
    <footer className="campaign-foot">
      <span>会员价格写在价目页。两列上限不能相加。</span>
      <button type="button" onClick={onPrice}>查看价目</button>
    </footer>
  </>;
}

function Stage({ frames, note }: { frames: number; note: string }) {
  if (frames === 1) return <div className="campaign-stage"><div className="campaign-poster"><strong>一张主图</strong></div><p>{note}</p></div>;
  return <div className="campaign-stage">
    <div className={`campaign-strip is-${frames}`} aria-hidden="true">
      {Array.from({ length: frames }, (_, index) => <i key={index}>{String(index + 1).padStart(2, "0")}</i>)}
    </div>
    <p>{note}</p>
  </div>;
}

function Price({ onBack }: { onBack: () => void }) {
  const daily = FACTS.find((fact) => fact.id === "daily");
  return <article className="campaign-price">
    <p className="campaign-kicker">价目 · 只在这一页</p>
    <h1>澄怀，每月 110 元</h1>
    <p className="campaign-lede">100,000 积分。大约 43 段 Seedance 2.0 五秒 480P，或 4,000 张 image-01。</p>
    <p className="campaign-warn">两列都是把积分全部花在这一种上的上限，不能相加。余数不够再做下一段。</p>
    <div className="campaign-tiers">
      {priceTiers().map((tier) => <div key={tier.name}><b>{tier.name}</b><span>{tier.credits}</span><span>{tier.price}</span></div>)}
    </div>
    <button type="button" className="campaign-cta" onClick={onBack}>先用体验积分做一条</button>
    <p className="campaign-meta">{daily?.text}</p>
  </article>;
}

function downloadRelease(pack: ReturnType<typeof buildReleasePack>, scene: SceneId) {
  const file = releaseDocument(pack, scene);
  if (!file) return;
  const blob = new Blob([JSON.stringify(file, null, 2)], { type: "application/json" });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = "camp_qiaodong-release.json";
  link.click();
  URL.revokeObjectURL(url);
}

function Desk({ scene }: { scene: SceneId }) {
  const [claim, setClaim] = useState(SCENES[scene].title);
  const [wechatTitle, setWechatTitle] = useState("六个镜头，改一镜");
  const [safeZone, setSafeZone] = useState(false);
  const [passed, setPassed] = useState(false);
  const judged = judgeSlot(claim);
  const shown = buildReleasePack({ scene, claim, wechatTitle, douyinSafeZone: safeZone, samplePassed: passed && judged.ok });
  const count = countCopy(wechatTitle.trim());
  const blocked = !judged.ok || shown.rows.slice(0, 2).some((row) => row.status === "溢出");
  return <div className="campaign-desk">
    <aside>
      <h2>事实包 · {FACT_PACK_DATE}</h2>
      {FACTS.map((fact) => <p key={fact.id}><span>{fact.text}</span><i data-visibility={fact.visibility}>{fact.visibility === "public" ? "可宣传" : fact.visibility === "price" ? "只在价目页" : "不可宣传"}</i></p>)}
    </aside>
    <div>
      <section>
        <h1>活动台</h1>
        <p className="campaign-meta">模型起草的句子先过事实包。不可宣传的句子留在拒绝记录里，不进页面。</p>
        <label htmlFor="campaign-claim">主张</label>
        <input id="campaign-claim" data-voice-ignore value={claim} onChange={(event) => { setClaim(event.target.value); setPassed(false); }} />
        {!judged.ok && <p className="campaign-reject">{claim}<small>{judged.reason}</small></p>}
        <p className="campaign-meta">页面标题用：{shown.pageTitle}</p>
      </section>
      <section>
        <h2>物料行</h2>
        <label htmlFor="campaign-wechat">朋友圈标题 · 限 14 字</label>
        <input id="campaign-wechat" data-voice-ignore className={count === 0 || count > 14 ? "is-bad" : ""} value={wechatTitle} onChange={(event) => { setWechatTitle(event.target.value); setPassed(false); }} />
        <p className={count === 0 || count > 14 ? "campaign-bad" : "campaign-meta"}>{count} / 14 字{count > 14 ? " · 溢出" : ""}</p>
        <button type="button" aria-pressed={safeZone} onClick={() => { setSafeZone((value) => !value); setPassed(false); }}>抖音上下 12% {safeZone ? "放了字" : "没有放字"}</button>
        <ul>
          {shown.rows.map((row) => <li key={row.channel} data-status={row.status}><b>{row.channel}</b><span>{row.copy}</span><em>{row.status}</em></li>)}
        </ul>
        <div className="campaign-actions">
          <button type="button" className="campaign-cta" disabled={blocked} onClick={() => setPassed(true)}>{passed && shown.ready ? "试样已通过" : "试样通过，放开扩批"}</button>
          {shown.ready && <button type="button" className="campaign-cta" onClick={() => downloadRelease(shown, scene)}>下载发布包</button>}
        </div>
        <p className="campaign-meta">{shown.note}</p>
      </section>
    </div>
  </div>;
}
