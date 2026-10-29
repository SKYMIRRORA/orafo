import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { beforeEach, describe, expect, it } from "vitest";
import { HooksSettings } from "@/components/hooks-settings";
import {
  ACTIVE_HOOKS,
  DORMANT_HOOKS,
  getHookSnapshot,
  hookEnablementLabel,
  isHookEnabled,
  noteHook,
  resyncHooksFromStorage,
  setHookEnabled,
  setHooksDisabled,
  useHookStore,
} from "./agent-hooks";

const documented = [
  "SessionStart", "Setup", "UserPromptSubmit", "UserPromptExpansion", "PreToolUse", "PermissionRequest", "PermissionDenied",
  "PostToolUse", "PostToolUseFailure", "PostToolBatch", "Notification", "MessageDisplay", "SubagentStart", "SubagentStop",
  "TaskCreated", "TaskCompleted", "Stop", "StopFailure", "TeammateIdle", "InstructionsLoaded", "ConfigChange", "CwdChanged",
  "DirectoryAdded", "FileChanged", "WorktreeCreate", "WorktreeRemove", "PreCompact", "PostCompact", "PreModelSwitch",
  "PostModelSwitch", "Elicitation", "ElicitationResult", "SessionEnd",
];

beforeEach(() => {
  const values = new Map<string, string>();
  useHookStore({ getItem: key => values.get(key) ?? null, setItem: (key, value) => { values.set(key, value); } });
});

describe("hook enablement", () => {
  it("lists the current Claude Code events and enables the ones this studio can reach", () => {
    const ids = [...ACTIVE_HOOKS, ...DORMANT_HOOKS.map(event => event.id)];
    expect([...ids].sort()).toEqual([...documented].sort());
    expect(new Set(ids).size).toBe(documented.length);
    expect(hookEnablementLabel()).toBe("10 项启用");
    expect(ACTIVE_HOOKS.every(event => isHookEnabled(event))).toBe(true);
  });

  it("keeps a single event off without forgetting it when all hooks are paused", () => {
    setHookEnabled("PreToolUse", false);
    expect(isHookEnabled("PreToolUse")).toBe(false);
    expect(isHookEnabled("PostToolUse")).toBe(true);
    expect(hookEnablementLabel()).toBe("9 / 10 项启用");
    setHooksDisabled(true);
    expect(isHookEnabled("PostToolUse")).toBe(false);
    expect(hookEnablementLabel()).toBe("已全部关闭");
    setHooksDisabled(false);
    expect(isHookEnabled("PreToolUse")).toBe(false);
    expect(isHookEnabled("Stop")).toBe(true);
  });

  it("records a firing only while that event and the master switch are on", () => {
    expect(noteHook("UserPromptSubmit", "  打开剧本  ", "对话")).toBe(true);
    setHookEnabled("UserPromptSubmit", false);
    expect(noteHook("UserPromptSubmit", "再来一次", "工作流")).toBe(false);
    setHookEnabled("UserPromptSubmit", true);
    setHooksDisabled(true);
    expect(noteHook("Stop", "结束", "对话")).toBe(false);
    const html = renderToStaticMarkup(createElement(HooksSettings));
    expect(html).toContain("启用 Hooks");
    expect(html).toContain("aria-checked=\"false\"");
    expect(html).toContain("启用 SessionStart");
    expect(html).toContain("Setup");
    expect(html).toContain("ElicitationResult");
    expect(html).not.toContain("启用 Setup");
    expect(html).toContain("command、http、mcp_tool、prompt、agent");
    expect(html).toContain("打开剧本");
  });

  it("ignores corrupt storage and a store that cannot be read", () => {
    useHookStore({ getItem: () => "{", setItem: () => undefined });
    expect(isHookEnabled("SessionEnd")).toBe(true);
    expect(hookEnablementLabel()).toBe("10 项启用");
    useHookStore({ getItem: () => { throw new Error("blocked"); }, setItem: () => { throw new Error("blocked"); } });
    expect(noteHook("Notification", "agent_needs_input", "对话")).toBe(true);
    expect(() => setHookEnabled("Stop", false)).not.toThrow();
    expect(isHookEnabled("Stop")).toBe(true);
  });

  it("keeps hook notes after a refresh re-injects the same storage", () => {
    const values = new Map<string, string>();
    const store = { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); } };
    useHookStore(store);
    expect(noteHook("UserPromptSubmit", "刷新前的一条", "对话")).toBe(true);
    useHookStore(store);
    expect(getHookSnapshot().notes.some(note => note.detail === "刷新前的一条")).toBe(true);
  });

  it("rejects corrupt persisted notes without losing enablement", () => {
    const values = new Map<string, string>();
    values.set("orafo:hooks:notes", "[{\"broken\":true}]");
    useHookStore({ getItem: key => values.get(key) ?? null, setItem: (key, value) => { values.set(key, value); } });
    expect(hookEnablementLabel()).toBe("10 项启用");
    expect(getHookSnapshot().notes).toEqual([]);
    expect(noteHook("Stop", "正常的一条", "对话")).toBe(true);
    expect(getHookSnapshot().notes[0].detail).toBe("正常的一条");
  });

  it("syncs notes and enablement from another tab through the storage event handler", () => {
    const values = new Map<string, string>();
    useHookStore({ getItem: key => values.get(key) ?? null, setItem: (key, value) => { values.set(key, value); } });
    setHookEnabled("Stop", false);
    values.set("orafo:hooks", JSON.stringify({ version: 1, disableAllHooks: false, enabled: { Stop: true } }));
    values.set("orafo:hooks:notes", JSON.stringify([{ event: "Stop", detail: "另一标签的记录", surface: "对话", at: 1 }]));
    resyncHooksFromStorage();
    expect(isHookEnabled("Stop")).toBe(true);
    expect(getHookSnapshot().notes.some(note => note.detail === "另一标签的记录")).toBe(true);
  });
});
