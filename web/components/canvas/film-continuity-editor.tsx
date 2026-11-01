"use client";
import { useEffect, useRef, useState } from "react";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import type { Project } from "@/lib/studio";
import { filmSceneControlIssues, filmShotContinuityIssues, parseFilmContinuity, type FilmContinuity, type FilmFrameState, type FilmSceneContinuity } from "@/lib/orafo/film-continuity";
import "./film-continuity-editor.css";
import { imagePromptReadiness } from "@/lib/orafo/runtime";
import { softPreviewSaveLabel } from "@/lib/orafo/soft-preview-save-honesty";
import { filmContinuityPageKey, filmDraftIsDirty, filmSoftNoteAfterCancel, filmSoftNoteAfterPageChange, filmSoftNoteAfterRejectedWrite, softPreviewFollowupLabel } from "@/lib/orafo/soft-preview-followup-honesty";
import { FilmFixtureStateSelect } from "./film-fixture-state-select";

const names = { character: "角色造型约束", scene: "场景布局约束", shot: "镜头连续性" };
export function FilmContinuityEditor({ value, nodeId, project, onSave }: { value: FilmContinuity; nodeId: string; project: Project; onSave: (value: FilmContinuity, metadata: { title: string; prompt: string }) => void }) {
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const [draft, setDraft] = useState(value);
  const card = [...project.characters, ...project.scenes, ...project.shots].find(item => item.id === nodeId);
  const [metadata, setMetadata] = useState({ title: card?.title ?? "", prompt: card?.prompt ?? "" });
  const [error, setError] = useState("");
  const [softNote, setSoftNote] = useState("");
  const writtenKey = useRef<string | null>(null);
  const baselineKey = useRef<string | null>(null);
  const closingBySave = useRef(false);
  const pageKeyNow = () => filmContinuityPageKey({ continuity: value, title: card?.title ?? "", prompt: card?.prompt ?? "" });
  useEffect(() => {
    const decision = filmSoftNoteAfterPageChange({ writtenKey: writtenKey.current, pageKey: pageKeyNow(), baselineKey: baselineKey.current });
    if (decision === "stale") { writtenKey.current = null; baselineKey.current = null; setSoftNote(softPreviewFollowupLabel("film", "stale")); }
  }, [value, card?.title, card?.prompt]);
  const dependencyIssues = value.kind === "shot" ? imagePromptReadiness(project, nodeId).diagnostics : [];
  const label = (id: string) => [...project.characters, ...project.scenes].find(card => card.id === id)?.title ?? id;
  const field = (title: string, text: string, write: (text: string) => void, maxLength = 180) => <label>{title}<textarea aria-label={title} value={text} maxLength={maxLength} onChange={event => write(event.target.value)} /></label>;
  const scene: FilmSceneContinuity | undefined = draft.kind === "shot" ? project.scenes.find(card => card.id === draft.sceneId)?.filmContinuity as FilmSceneContinuity | undefined : undefined;
  function applyFilmFollowup(kind: "cancelKept" | "cancel" | "stale" | "errorKept") { setSoftNote(softPreviewFollowupLabel("film", kind)); }
  function noteFilmCancel() {
    const draftKey = filmContinuityPageKey({ continuity: draft, title: metadata.title, prompt: metadata.prompt });
    const pageKey = pageKeyNow();
    const decision = filmSoftNoteAfterCancel({ draftDirty: filmDraftIsDirty({ draftKey, pageKey }), writtenKey: writtenKey.current, pageKey });
    if (decision === "cancelKept" || decision === "cancel" || decision === "stale") applyFilmFollowup(decision);
  }
  function openEditor() {
    closingBySave.current = false;
    const next: FilmContinuity = JSON.parse(JSON.stringify(value));
    if (next.kind === "shot") {
      const savedScene = project.scenes.find(card => card.id === next.sceneId)?.filmContinuity;
      if (savedScene?.kind === "scene") for (const state of [next.startState, next.endState]) {
        for (const fixture of savedScene.fixtures) if (!state.fixtures.some(item => item.fixtureId === fixture.id)) state.fixtures.push({ fixtureId: fixture.id, state: fixture.initialState });
      }
    }
    setDraft(next); setMetadata({ title: card?.title ?? "", prompt: card?.prompt ?? "" }); setError(""); setOpen(true);
  }
  function addFixture() {
    if (draft.kind !== "scene" || draft.fixtures.length >= 6) return;
    let next = Math.max(0, ...draft.fixtures.map(fixture => Number(/^fixture_(\d+)$/.exec(fixture.id)?.[1] ?? 0))) + 1;
    while (draft.fixtures.some(fixture => fixture.id === `fixture_${next}`)) next++;
    setDraft({ ...draft, fixtures: [...draft.fixtures, { id: `fixture_${next}`, description: "", placement: "", movable: false, initialState: "默认", allowedStates: ["默认"] }] });
  }
  const fixtureUsed = (id: string) => draft.kind === "scene" && (draft.fixtures.some(fixture => fixture.controlsFixtureId === id) || project.shots.some(shot => {
    const continuity = shot.filmContinuity;
    return continuity?.kind === "shot" && continuity.sceneId === nodeId && ([...continuity.startState.fixtures, ...continuity.endState.fixtures].some(fixture => fixture.fixtureId === id) || continuity.action.target?.kind === "fixture" && continuity.action.target.id === id || [...continuity.startState.actors, ...continuity.endState.actors].some(actor => actor.heldFixtureIds?.includes(id)));
  }));
  function stateEditor(title: string, state: FilmFrameState, write: (state: FilmFrameState) => void) {
    return <fieldset><legend>{title}</legend>{state.actors.map((actor, index) => <div className="film-state-actor" key={actor.actorId}><strong>{label(actor.actorId)}</strong>{field("站位", actor.position, text => write({ ...state, actors: state.actors.map((item, i) => i === index ? { ...item, position: text } : item) }), 80)}{field("姿态与手部", actor.pose, text => write({ ...state, actors: state.actors.map((item, i) => i === index ? { ...item, pose: text } : item) }), 100)}{field("朝向", actor.facing, text => write({ ...state, actors: state.actors.map((item, i) => i === index ? { ...item, facing: text } : item) }), 60)}{scene?.fixtures.filter(fixture => fixture.movable).map(fixture => <label key={fixture.id}>持有{fixture.description}<input type="checkbox" checked={actor.heldFixtureIds?.includes(fixture.id) ?? false} onChange={event => write({ ...state, actors: state.actors.map((item, i) => i === index ? { ...item, heldFixtureIds: event.target.checked ? [...(item.heldFixtureIds ?? []), fixture.id] : (item.heldFixtureIds ?? []).filter(id => id !== fixture.id) } : item) })} /></label>)}</div>)}{state.fixtures.map((fixture, index) => <label key={fixture.fixtureId}>{scene?.fixtures.find(item => item.id === fixture.fixtureId)?.description ?? fixture.fixtureId}<FilmFixtureStateSelect value={fixture.state} label={scene?.fixtures.find(item => item.id === fixture.fixtureId)?.description ?? fixture.fixtureId} allowedStates={scene?.fixtures.find(item => item.id === fixture.fixtureId)?.allowedStates ?? []} onChange={value => write({ ...state, fixtures: state.fixtures.map((item, i) => i === index ? { ...item, state: value } : item) })} /></label>)}</fieldset>;
  }
  return <><span className="film-continuity-soft"><button type="button" ref={trigger} className="film-continuity-trigger" onClick={openEditor}>{names[value.kind]} · 已结构化</button>{softNote && <p className="film-continuity-soft-note" role="status">{softNote}</p>}</span><Dialog open={open} onOpenChange={next => { if (next) { setOpen(true); return; } if (closingBySave.current) { closingBySave.current = false; setOpen(false); return; } noteFilmCancel(); setOpen(false); }}><DialogContent className="film-continuity-dialog canvas-surface" onCloseAutoFocus={event => { event.preventDefault(); trigger.current?.focus(); }}><DialogHeader><DialogTitle>{names[value.kind]}</DialogTitle><DialogDescription>生成使用本页上的约束。这里写入不会代替工程保存。修改后保留旧候选，并重新检查依赖；画面是否符合设计仍需审阅。</DialogDescription></DialogHeader><form onSubmit={event => { event.preventDefault(); try { const next = draft;
    if (next.kind === "shot") {
      const current = project.shots.find(shot => shot.id === nodeId);
      const scene = project.scenes.find(card => card.id === next.sceneId)?.filmContinuity;
      if (!current || scene?.kind !== "scene") throw new Error(softPreviewSaveLabel("film", "notReady"));
      const index = project.shots.findIndex(shot => shot.id === nodeId);
      const previousShot = project.shots.slice(0, index).reverse().find(shot => shot.filmContinuity?.kind === "shot" && shot.filmContinuity.sceneId === next.sceneId);
      const prior = previousShot?.filmContinuity;
      const issues = filmShotContinuityIssues(next, scene, current.characters ?? [], prior?.kind === "shot" ? { sceneId: prior.sceneId, state: prior.endState, afterShot: project.shots.findIndex(shot => shot.id === previousShot?.id) + 1 } : undefined);
      if (issues.length) throw new Error(issues.join("；"));
    }
    if (next.kind === "scene" && next.fixtures.some(fixture => !fixture.description.trim() || !fixture.placement.trim() || !fixture.allowedStates.length)) throw new Error("请补全每个物件的形状、空间位置和允许状态");
    if (next.kind === "scene") { const issues = filmSceneControlIssues(next); if (issues.length) throw new Error(issues.join("；")); }
    if (!metadata.title.trim()) throw new Error(softPreviewSaveLabel("film", "empty"));
    const checked = parseFilmContinuity(draft, value.kind);
    onSave(checked, { title: metadata.title.trim(), prompt: metadata.prompt });
    baselineKey.current = pageKeyNow();
    writtenKey.current = filmContinuityPageKey({ continuity: checked, title: metadata.title.trim(), prompt: metadata.prompt });
    closingBySave.current = true; setError(""); setSoftNote(softPreviewSaveLabel("film", "success")); setOpen(false); } catch (error) { const message = error instanceof Error ? error.message.trim() : ""; setError(message && message.length <= 400 && !/https?:|stack/i.test(message) ? message : softPreviewSaveLabel("film", "failure")); const rejected = filmSoftNoteAfterRejectedWrite({ writtenKey: writtenKey.current, pageKey: pageKeyNow() }); if (rejected === "errorKept") applyFilmFollowup("errorKept"); else setSoftNote(""); } }}>
    <div className="film-continuity-fields">{dependencyIssues.length > 0 && <p role="status">连续性依赖待修复：{dependencyIssues.join("；")}。仍可编辑本镜；修复前不能生成新画面。</p>}{field("节点名称", metadata.title, text => setMetadata({ ...metadata, title: text }), 60)}{field("节点摘要", metadata.prompt, text => setMetadata({ ...metadata, prompt: text }), 500)}<p>摘要用于阅读和整理，生成画面与动作使用下方本页上的具体约束，不会代替工程保存。</p>{field("统一画风", draft.visualStyle, text => setDraft({ ...draft, visualStyle: text }), 120)}
    {draft.kind === "character" && <>{field("身份与材质", draft.identity, text => setDraft({ ...draft, identity: text }))}{field("轮廓与比例", draft.silhouette, text => setDraft({ ...draft, silhouette: text }), 100)}{field("脸与眼睛", draft.face, text => setDraft({ ...draft, face: text }), 100)}{field("固定配色", draft.palette, text => setDraft({ ...draft, palette: text }), 80)}{field("服装与外壳", draft.clothing, text => setDraft({ ...draft, clothing: text }), 100)}{field("辨识特征，每行一项", draft.distinctiveFeatures.join("\n"), text => setDraft({ ...draft, distinctiveFeatures: text.split("\n").filter(Boolean) }), 240)}</>}
    {draft.kind === "scene" && <>{field("空间与建筑布局", draft.layout, text => setDraft({ ...draft, layout: text }))}{field("基础环境光", draft.lighting, text => setDraft({ ...draft, lighting: text }), 100)}{field("固定地标，每行一项", draft.landmarks.join("\n"), text => setDraft({ ...draft, landmarks: text.split("\n").filter(Boolean) }), 320)}{draft.fixtures.map((fixture, index) => <fieldset key={fixture.id} data-film-fixture={fixture.id}><legend>固定标识 {fixture.id}</legend>{field("物件形状", fixture.description, text => setDraft({ ...draft, fixtures: draft.fixtures.map((item, i) => i === index ? { ...item, description: text } : item) }), 100)}{field("空间位置", fixture.placement, text => setDraft({ ...draft, fixtures: draft.fixtures.map((item, i) => i === index ? { ...item, placement: text } : item) }), 80)}<label>可移动<input type="checkbox" checked={fixture.movable} onChange={event => setDraft({ ...draft, fixtures: draft.fixtures.map((item, i) => i === index ? { ...item, movable: event.target.checked } : item) })} /></label>{field("允许状态，每行一项", fixture.allowedStates.join("\n"), text => { const allowedStates = text.split("\n").map(state => state.trim()).filter(Boolean); setDraft({ ...draft, fixtures: draft.fixtures.map((item, i) => i === index ? { ...item, allowedStates, initialState: allowedStates.includes(item.initialState) ? item.initialState : allowedStates[0] ?? "" } : item) }); }, 328)}<label>控制哪个物件<select aria-label={`控制哪个物件 ${fixture.id}`} value={fixture.controlsFixtureId ?? ""} onChange={event => setDraft({ ...draft, fixtures: draft.fixtures.map((item, i) => i === index ? { ...item, controlsFixtureId: event.target.value || undefined } : item) })}><option value="">不控制其他物件</option>{draft.fixtures.filter(item => item.id !== fixture.id).map(item => <option value={item.id} key={item.id}>{item.description || item.id}</option>)}</select></label><label>空场参考的初始状态<select value={fixture.initialState} onChange={event => setDraft({ ...draft, fixtures: draft.fixtures.map((item, i) => i === index ? { ...item, initialState: event.target.value } : item) })}>{fixture.allowedStates.map(state => <option key={state}>{state}</option>)}</select></label><button type="button" disabled={fixtureUsed(fixture.id)} onClick={() => setDraft({ ...draft, fixtures: draft.fixtures.filter(item => item.id !== fixture.id) })}>移除此物件</button>{fixtureUsed(fixture.id) && <small>镜头或控制关系仍在使用此物件，请先修改引用。</small>}</fieldset>)}<button type="button" disabled={draft.fixtures.length >= 6} onClick={addFixture}>新增物件</button><p>开关和灯分别建立物件，在开关上选择它控制的灯。动作指向开关，结束状态记录灯的变化。</p></>}
    {draft.kind === "shot" && <><p>实际场景：{label(draft.sceneId)}</p><p>新场景物件先填入初始状态，请在保存前核对首帧和结束状态。</p>{stateEditor("首帧，只包含动作前状态", draft.startState, state => setDraft({ ...draft, startState: state }))}<fieldset><legend>连续动作</legend><label>动作主体<select aria-label="动作主体" value={draft.action.actorId ?? ""} onChange={event => setDraft({ ...draft, action: { ...draft.action, actorId: event.target.value || undefined } })}><option value="">环境或无主体</option>{draft.startState.actors.map(actor => <option value={actor.actorId} key={actor.actorId}>{label(actor.actorId)}</option>)}</select></label>{field("具体动作", draft.action.verb, text => setDraft({ ...draft, action: { ...draft.action, verb: text } }), 160)}<label>动作阶段<select aria-label="动作阶段" value={draft.action.phase} onChange={event => setDraft({ ...draft, action: { ...draft.action, phase: event.target.value as typeof draft.action.phase } })}>{[["prepare", "准备"], ["perform", "执行"], ["complete", "完成"], ["hold", "保持不变"]].map(([id, title]) => <option value={id} key={id}>{title}</option>)}</select></label><label>使用哪只手<select aria-label="使用哪只手" value={draft.action.hand} onChange={event => setDraft({ ...draft, action: { ...draft.action, hand: event.target.value as typeof draft.action.hand } })}>{[["none", "无"], ["left", "左手"], ["right", "右手"], ["both", "双手"]].map(([id, title]) => <option value={id} key={id}>{title}</option>)}</select></label><label>动作目标<select aria-label="动作目标" value={draft.action.target ? `${draft.action.target.kind}:${draft.action.target.id}` : ""} onChange={event => { const [kind, id] = event.target.value.split(":"); setDraft({ ...draft, action: { ...draft.action, target: id ? { kind: kind as "actor" | "fixture", id } : undefined } }); }}><option value="">无特定目标</option>{draft.startState.actors.map(actor => <option value={`actor:${actor.actorId}`} key={actor.actorId}>{label(actor.actorId)}</option>)}{scene?.fixtures.map(fixture => <option value={`fixture:${fixture.id}`} key={fixture.id}>{fixture.description}</option>)}</select></label></fieldset>{stateEditor("结束状态", draft.endState, state => setDraft({ ...draft, endState: state }))}{field("景别与构图", draft.camera.framing, text => setDraft({ ...draft, camera: { ...draft.camera, framing: text } }), 80)}{field("运镜", draft.camera.movement, text => setDraft({ ...draft, camera: { ...draft.camera, movement: text } }), 160)}{field("轴线与画面方向", draft.screenDirection, text => setDraft({ ...draft, screenDirection: text }), 100)}<label>有明确的时间跳跃<input type="checkbox" checked={draft.timeJump} onChange={event => setDraft({ ...draft, timeJump: event.target.checked, timeJumpReason: event.target.checked ? "请填写跳跃原因" : undefined })} /></label>{draft.timeJump && field("时间跳跃原因", draft.timeJumpReason ?? "", text => setDraft({ ...draft, timeJumpReason: text }), 120)}</>}
    </div><footer>{error && <p role="alert">{error}</p>}<button type="button" onClick={() => { noteFilmCancel(); setOpen(false); }}>取消</button><button type="submit">写入本页约束</button></footer>
  </form></DialogContent></Dialog></>;
}
