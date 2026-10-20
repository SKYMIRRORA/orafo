import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { beforeEach, describe, expect, it } from "vitest";
import { HooksSettings } from "@/components/hooks-settings";
import {
  ACTIVE_HOOKS,
  DORMANT_HOOKS,
  hookEnablementLabel,
  isHookEnabled,
  noteHook,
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
});
