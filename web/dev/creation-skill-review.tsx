/** Isolated component fixture. The fake API below never forwards API requests. */
import { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import SkillDetail from "../components/skill-detail";
import { CreationSkillApplyError, CreationSkillPanel } from "../components/canvas/creation-skill-panel";
import { creationSkillFingerprint, creationSkillIds, creationSkillName, type CreationSkillId, type CreationSkillProposal } from "../lib/orafo/creation-skills";
import { snapshotFixture, ids } from "../lib/orafo/fixtures";
import { snapshotToProject } from "../lib/orafo/mapping";
import { skills, type Project } from "../lib/studio";
import "../app/globals.css";
import "../components/canvas/canvas-tokens.css";
import "../components/canvas/canvas-surfaces.css";

const workspaceId = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1";
const userId = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2";
const scope = `${workspaceId}:${userId}`;
const projectKey = "orafo:creation-skill-fixture:project";
const runsKey = "orafo:creation-skill-fixture:runs";
type RequestBody = { id: string; sessionId: string; projectId: string; branchId: string; targetObjectId: string; goal: string; modality: string; mode: string; budget: Record<string, number> };
type FakeRun = ReturnType<typeof fakeRun>;
let simulateUnknown = false;
let calls = { posts: 0, gets: 0, capabilities: 0, blocked: 0 };

function initialProject(): Project {
  const project = snapshotToProject(snapshotFixture()).project;
  project.title = "隔离样稿 · 候车室";
  project.prompt = "候车室里，林岚担心让阿唐失望，把未拆的信留给他。站务员在门口等候。";
  project.style = "手绘动画";
  project.ratio = "16:9";
  project.cover = "";
  project.references = [];
  project.script.prompt = "# 候车室\n\n## SC01 夜 内 候车室\n林岚把未拆的信放在长椅上。\n林岚：我不想让你失望。\n阿唐：那就等你回来再拆。\n门口的站务员点头。";
  project.script.image = "";
  delete project.script.filmContinuity;
  project.characters = [
    { id: ids.char1, title: "林岚", prompt: "短发，深蓝旧外套，袖口磨白，担心让朋友失望。", image: "" },
    { id: ids.char2, title: "阿唐", prompt: "灰围巾，褐色棉衣，语速慢，替朋友保管未拆信封。", image: "" },
  ];
  project.scenes = [{ id: ids.scene, title: "候车室", prompt: "夜，旧车站。木长椅靠东墙，顶灯偏暖，门在长椅左侧。", image: "" }];
  project.shots = [{ id: ids.shot1, title: "长椅边", prompt: "林岚把未拆的信放到阿唐身旁。", image: "", duration: 5, movement: "固定机位", characters: [ids.char1, ids.char2], scenes: [ids.scene] }];
  return project;
}
function readProject(): Project {
  try { const saved = localStorage.getItem(projectKey); if (saved) return JSON.parse(saved) as Project; } catch { /* This fixture can be explicitly reset. */ }
  return initialProject();
}
function readRuns(): Record<string, FakeRun> {
  try { return JSON.parse(localStorage.getItem(runsKey) ?? "{}") as Record<string, FakeRun>; } catch { return {}; }
}
function changed() { window.dispatchEvent(new Event("creation-skill-fixture-change")); }

function fixtureProposal(body: RequestBody): CreationSkillProposal {
  const skillId = /"skillId":"(script-rewrite|cast-sheet|shot-prompt)"/.exec(body.goal)?.[1] as CreationSkillId | undefined;
  const material = JSON.parse(body.goal.split("\n").at(-1)!) as { project: Project };
  const project = material.project;
  if (skillId === "script-rewrite") {
    const before = /^林岚[：:]\s*(.+)$/m.exec(project.script.prompt)?.[1] ?? "";
    return { schemaVersion: 1, skillId, reply: "隔离假结果：只替换林岚这一句台词，动作与其他对白保留。", issues: [], replacements: [{ before, after: before === "我怕你失望。" ? "我是不想让你失望。" : "我怕你失望。" }] };
  }
  if (skillId === "cast-sheet") {
    const attendant = project.characters.find(card => card.title === "站务员");
    return { schemaVersion: 1, skillId, reply: "隔离假结果：补清原人物识别点和门口站务员，场景记录信封与站位。", issues: [],
      characters: [
        { id: project.characters[0].id, title: project.characters[0].title, prompt: "手绘动画。短发，深蓝旧外套，左袖口磨白。身份与脸部识别点保持；本场没有换装，信封交出后手中无物。" },
        { id: attendant?.id ?? null, title: "站务员", prompt: "手绘动画。中年，深绿制服，银色胸牌。位于门口，空手等候，不替代林岚或阿唐。" },
      ],
      scenes: [{ id: project.scenes[0].id, title: project.scenes[0].title, prompt: "夜，旧车站候车室。木长椅靠东墙，顶灯偏暖，门在长椅左侧。未拆信封位于两人之间，纸张保持干燥。" }],
    };
  }
  const existing = project.shots.find(shot => shot.title === "信封特写");
  return { schemaVersion: 1, skillId: "shot-prompt", reply: "隔离假结果：保留原镜，并新增信封特写，用动作承接空间。", issues: [], shots: [
    { id: project.shots[0].id, title: project.shots[0].title, prompt: "中景固定机位。林岚位于画左、阿唐在画右。林岚把未拆的信放到两人之间，阿唐看向信封；保留衣着与灯位。", duration: 6, movement: "固定机位", characters: project.shots[0].characters ?? [], scenes: project.shots[0].scenes ?? [] },
    { id: existing?.id ?? null, title: "信封特写", prompt: "俯角特写。信封静置在长椅中央，林岚的手从画左退出；不拆封，光从上方暖灯落下。承接上一镜，结尾留一秒静止。", duration: 4, movement: "缓慢推进", characters: existing?.characters ?? [project.characters[0].id, project.characters[1].id], scenes: existing?.scenes ?? [project.scenes[0].id] },
  ] };
}
function fakeRun(body: RequestBody) {
  return {
    id: body.id, sessionId: body.sessionId, state: "succeeded", planRevision: 1,
    modality: body.modality, mode: body.mode, goal: body.goal, budget: body.budget, skillRef: "",
    scope: { workspaceId, actorId: userId, projectId: body.projectId, branchId: body.branchId, objectIds: [body.targetObjectId] },
    result: { text: JSON.stringify(fixtureProposal(body)) }, createdAt: new Date().toISOString(), updatedAt: new Date().toISOString(),
  };
}

// This override belongs only to this standalone development page. Static assets
// may load normally; every API or off-origin fetch is either simulated or denied.
const staticFetch = window.fetch.bind(window);
window.fetch = async (input, init = {}) => {
  const url = new URL(typeof input === "string" ? input : input instanceof URL ? input.href : input.url, location.href);
  const method = (init.method ?? (input instanceof Request ? input.method : "GET")).toUpperCase();
  if (url.origin === location.origin && !url.pathname.startsWith("/api/")) return staticFetch(input, init);
  if (url.origin === location.origin && url.pathname === "/api/v1/runtime/capabilities" && method === "GET") {
    calls.capabilities++; changed();
    return Response.json({ capabilities: [{ id: "text.generate", available: true }] });
  }
  if (url.origin === location.origin && url.pathname === "/api/v1/runtime/runs" && method === "POST") {
    calls.posts++;
    const body = JSON.parse(String(init.body)) as RequestBody;
    const run = fakeRun(body);
    const runs = readRuns(); runs[run.id] = run; localStorage.setItem(runsKey, JSON.stringify(runs)); changed();
    if (simulateUnknown) throw new TypeError("Fixture lost response after simulated acceptance");
    return Response.json(run);
  }
  if (url.origin === location.origin && /^\/api\/v1\/runtime\/runs\/[a-f0-9-]+$/.test(url.pathname) && method === "GET") {
    calls.gets++; changed();
    const run = readRuns()[url.pathname.split("/").at(-1)!];
    return run ? Response.json(run) : Response.json({ code: "NOT_FOUND", message: "fixture run not found" }, { status: 404 });
  }
  calls.blocked++; changed();
  return Response.json({ code: "FIXTURE_BLOCKED", message: "This page never forwards real API requests." }, { status: 403 });
};

function Review() {
  const [project, setProject] = useState(readProject);
  const current = useRef(project); current.current = project;
  const [detailId, setDetailId] = useState<CreationSkillId>("script-rewrite");
  const [openId, setOpenId] = useState<CreationSkillId | null>(null);
  const [initialInstruction, setInitialInstruction] = useState("");
  const [unknown, setUnknown] = useState(false);
  const [metrics, setMetrics] = useState(calls);
  const [receipt, setReceipt] = useState("尚未采用方案");
  const [savedCount, setSavedCount] = useState(0);
  useEffect(() => { const update = () => setMetrics({ ...calls }); window.addEventListener("creation-skill-fixture-change", update); return () => window.removeEventListener("creation-skill-fixture-change", update); }, []);

  function reset() {
    setOpenId(null);
    for (const id of creationSkillIds) localStorage.removeItem(`orafo:creation-skill:v1:${scope}:${ids.project}:${id}`);
    localStorage.removeItem(projectKey); localStorage.removeItem(runsKey);
    calls = { posts: 0, gets: 0, capabilities: 0, blocked: 0 }; setMetrics({ ...calls });
    simulateUnknown = false; setUnknown(false); setReceipt("隔离样稿已重置"); setSavedCount(0);
    const next = initialProject(); current.current = next; setProject(next);
  }
  function saveSource() {
    localStorage.setItem(projectKey, JSON.stringify(current.current));
    return Promise.resolve(JSON.parse(localStorage.getItem(projectKey)!) as Project);
  }
  async function apply(next: Project, sourceFingerprint: string) {
    const actual = creationSkillFingerprint(current.current);
    if (actual !== sourceFingerprint && actual !== creationSkillFingerprint(next)) throw new CreationSkillApplyError("当前稿已经改变，请核对后另做方案。");
    localStorage.setItem(projectKey, JSON.stringify(next));
    const saved = JSON.parse(localStorage.getItem(projectKey)!) as Project;
    if (creationSkillFingerprint(saved) !== creationSkillFingerprint(next)) throw new CreationSkillApplyError("隔离保存回读不一致，尚未确认保存成功。");
    current.current = saved; setProject(saved); setSavedCount(count => count + 1);
    setReceipt(`已采用并模拟回读：${creationSkillName(openId!)}`);
  }
  const skill = skills.find(item => item.id === detailId)!;
  return <main className="creation-skill-fixture">
    <style>{`
      body { margin:0; overflow:auto!important; background:#171717; color:#e5e5e5; }
      .creation-skill-fixture { max-width:1100px; margin:0 auto; padding:24px; }
      .creation-skill-fixture-banner { padding:20px 0; border-bottom:1px solid #ffffff18; }
      .creation-skill-fixture-banner h1 { margin:0 0 8px; font-size:22px; }
      .creation-skill-fixture-banner p,.creation-skill-fixture-banner label { color:#aaa; font-size:13px; line-height:1.8; }
      .creation-skill-fixture-controls { display:flex; gap:10px; flex-wrap:wrap; margin:16px 0; }
      .creation-skill-fixture-controls button { border:1px solid #ffffff24; border-radius:7px; background:#292929; padding:10px 14px; color:#ddd; cursor:pointer; }
      .creation-skill-fixture-controls button[aria-pressed="true"] { color:#baf2d0; border-color:#88b89d; }
      .creation-skill-fixture-output { margin:24px 0; padding:20px; border:1px solid #ffffff16; border-radius:12px; background:#202020; }
      .creation-skill-fixture-output h2 { font-size:17px; font-weight:500; }
      .creation-skill-fixture-output h3 { font-size:14px; font-weight:500; }
      .creation-skill-fixture-output p,.creation-skill-fixture-output pre,.creation-skill-fixture-output output { white-space:pre-wrap; overflow-wrap:anywhere; font-size:13px; line-height:1.8; }
      .creation-skill-fixture-output pre { font-family:inherit; color:#bbb; }
      @media(max-width:600px) { .creation-skill-fixture { padding:16px; } }
    `}</style>
    <header className="creation-skill-fixture-banner">
      <h1>创作技能交互隔离核验</h1>
      <p>本页使用固定原创样稿和隔离假后端，不调用真实模型、不连接真实项目或收费服务。保存回读仅模拟组件交互，不能当作真实服务验收。</p>
      <div className="creation-skill-fixture-controls">{creationSkillIds.map(id => <button key={id} type="button" aria-pressed={detailId === id} onClick={() => setDetailId(id)}>{creationSkillName(id)}</button>)}<button type="button" onClick={() => { setInitialInstruction(""); setOpenId(detailId); }}>直接打开当前工程技能</button><button type="button" onClick={reset}>重置隔离样稿</button></div>
      <label><input type="checkbox" checked={unknown} onChange={event => { simulateUnknown = event.target.checked; setUnknown(event.target.checked); }} /> 模拟提交已接纳但响应丢失；下一次查询读取原任务</label>
      <p role="status" aria-label="隔离请求计数">POST 文字请求 {metrics.posts} · GET 原任务 {metrics.gets} · 能力读取 {metrics.capabilities} · 阻断其他请求 {metrics.blocked} · 模拟保存回读 {savedCount}</p>
    </header>
    <SkillDetail key={detailId} skill={skill} related={[]} starred={false} onBack={() => setDetailId("script-rewrite")} onOpen={next => { if (creationSkillIds.includes(next.id as CreationSkillId)) setDetailId(next.id as CreationSkillId); }} onStar={() => undefined} onUse={(_, idea) => { setInitialInstruction(idea ?? ""); setOpenId(detailId); }} />
    <section className="creation-skill-fixture-output" aria-label="当前工程模拟回读">
      <h2>当前工程模拟回读</h2><output>{receipt}</output>
      <h3>剧本正文</h3><pre>{project.script.prompt}</pre>
      <h3>角色（{project.characters.length}）</h3>{project.characters.map(card => <p key={card.id}><strong>{card.title}</strong>{"\n"}{card.prompt}</p>)}
      <h3>场景（{project.scenes.length}）</h3>{project.scenes.map(card => <p key={card.id}><strong>{card.title}</strong>{"\n"}{card.prompt}</p>)}
      <h3>分镜（{project.shots.length}）</h3>{project.shots.map(shot => <p key={shot.id}><strong>{shot.title}</strong> · {shot.duration}秒 · {shot.movement}{"\n"}{shot.prompt}{"\n"}角色 {shot.characters?.join("、")}{"\n"}场景 {shot.scenes?.join("、")}</p>)}
    </section>
    <CreationSkillPanel project={project} branchId={ids.branch} skillId={openId} scope={scope} initialInstruction={initialInstruction} onClose={() => setOpenId(null)} onPrepare={saveSource} onApply={apply} />
  </main>;
}
createRoot(document.getElementById("root")!).render(<Review />);
