// 事件名与 Claude Code Hooks 参考一致（2026-10-18 文档）。
// 设置里可以单独启用本工作室真会走到的时机。其余时机与 Claude Desktop 一样留在列表里，但不能打开。

export const ACTIVE_HOOKS = [
  "SessionStart",
  "UserPromptSubmit",
  "PreToolUse",
  "PermissionRequest",
  "PostToolUse",
  "PostToolUseFailure",
  "Notification",
  "Stop",
  "StopFailure",
  "SessionEnd",
] as const;

export type ActiveHookEvent = (typeof ACTIVE_HOOKS)[number];
export type HookSurface = "对话" | "工作流" | "工具";

export const DORMANT_HOOKS = [
  { id: "Setup", when: "命令行初始化或维护" },
  { id: "UserPromptExpansion", when: "斜杠命令展开成提示之前" },
  { id: "PermissionDenied", when: "自动模式拒绝一次工具调用" },
  { id: "PostToolBatch", when: "一批并行工具都结束之后" },
  { id: "MessageDisplay", when: "助手文字正在显示" },
  { id: "SubagentStart", when: "子助手开始" },
  { id: "SubagentStop", when: "子助手结束" },
  { id: "TaskCreated", when: "创建任务" },
  { id: "TaskCompleted", when: "任务完成" },
  { id: "TeammateIdle", when: "协作队友即将空闲" },
  { id: "InstructionsLoaded", when: "规则文件载入" },
  { id: "ConfigChange", when: "配置文件变化" },
  { id: "CwdChanged", when: "工作目录变化" },
  { id: "DirectoryAdded", when: "中途加入目录" },
  { id: "FileChanged", when: "监视的文件变化" },
  { id: "WorktreeCreate", when: "创建工作树" },
  { id: "WorktreeRemove", when: "移除工作树" },
  { id: "PreCompact", when: "上下文压缩之前" },
  { id: "PostCompact", when: "上下文压缩之后" },
  { id: "PreModelSwitch", when: "切换模型之前" },
  { id: "PostModelSwitch", when: "模型已经切换" },
  { id: "Elicitation", when: "MCP 向用户询问" },
  { id: "ElicitationResult", when: "用户回答 MCP 询问之后" },
] as const;

export type HookGroup = {
  id: string;
  label: string;
  events: { id: ActiveHookEvent; name: string; when: string; surfaces: HookSurface[] }[];
};

export const HOOK_GROUPS: HookGroup[] = [
  {
    id: "session",
    label: "会话",
    events: [
      { id: "SessionStart", name: "会话开始", when: "小拍进入一个项目。", surfaces: ["对话"] },
      { id: "SessionEnd", name: "会话结束", when: "小拍离开当前项目。", surfaces: ["对话"] },
    ],
  },
  {
    id: "prompt",
    label: "提示",
    events: [
      { id: "UserPromptSubmit", name: "提交提示", when: "指令交给小拍、剧本或画布助手之前。", surfaces: ["对话", "工作流"] },
    ],
  },
  {
    id: "tool",
    label: "工具",
    events: [
      { id: "PreToolUse", name: "工具之前", when: "小拍执行已登记动作之前。", surfaces: ["工具"] },
      { id: "PermissionRequest", name: "请求确认", when: "删除确认打开时通知。最后一下仍由你来按。", surfaces: ["工具"] },
      { id: "PostToolUse", name: "工具之后", when: "已登记动作完成之后。", surfaces: ["工具"] },
      { id: "PostToolUseFailure", name: "工具失败", when: "已登记动作没有完成。", surfaces: ["工具"] },
    ],
  },
  {
    id: "turn",
    label: "回合",
    events: [
      { id: "Stop", name: "回合结束", when: "小拍这一轮回复结束。", surfaces: ["对话"] },
      { id: "StopFailure", name: "回合失败", when: "这一轮因错误结束，内容没有改动。", surfaces: ["对话"] },
    ],
  },
  {
    id: "notice",
    label: "通知",
    events: [
      { id: "Notification", name: "需要你看一眼", when: "提案等你审阅。对应 Claude Code 的 agent_needs_input。", surfaces: ["对话"] },
    ],
  },
];

const KEY = "orafo:hooks";
const NOTES_KEY = "orafo:hooks:notes";

type Store = { getItem(key: string): string | null; setItem(key: string, value: string): void };
type Stored = { version: 1; disableAllHooks: boolean; enabled: Partial<Record<ActiveHookEvent, boolean>> };
export type HookNote = { event: ActiveHookEvent; detail: string; surface: HookSurface; at: number };
export type HookSnapshot = { disableAllHooks: boolean; enabled: Record<ActiveHookEvent, boolean>; notes: HookNote[] };

const memory = new Map<string, string>();
let backing: Store | null = null;
let notes: HookNote[] = [];
let cachedKey = "\0";
let cached: HookSnapshot = {
  disableAllHooks: false,
  enabled: Object.fromEntries(ACTIVE_HOOKS.map(event => [event, true])) as Record<ActiveHookEvent, boolean>,
  notes: [],
};
const listeners = new Set<() => void>();

function store(): Store {
  if (backing) return backing;
  const local = globalThis.localStorage;
  if (local) return local;
  return { getItem: key => memory.get(key) ?? null, setItem: (key, value) => { memory.set(key, value); } };
}

function safeGet(): string {
  try { return store().getItem(KEY) ?? ""; } catch { return ""; }
}

function safeGetNotes(): string {
  try { return store().getItem(NOTES_KEY) ?? ""; } catch { return ""; }
}

function isHookNote(value: unknown): value is HookNote {
  if (!value || typeof value !== "object") return false;
  const record = value as { event?: unknown; detail?: unknown; surface?: unknown; at?: unknown };
  return ACTIVE_HOOKS.includes(record.event as ActiveHookEvent) && typeof record.detail === "string" && (record.surface === "对话" || record.surface === "工作流" || record.surface === "工具") && typeof record.at === "number";
}

function loadNotes(): HookNote[] {
  const raw = safeGetNotes();
  if (!raw) return [];
  try {
    const value: unknown = JSON.parse(raw);
    if (!Array.isArray(value)) return [];
    return value.filter(isHookNote).slice(0, 12);
  } catch {
    return [];
  }
}

function persistNotes() {
  try { store().setItem(NOTES_KEY, JSON.stringify(notes)); } catch { return; }
}

function emptyStored(): Stored {
  return { version: 1, disableAllHooks: false, enabled: {} };
}

function readStored(): Stored {
  const raw = safeGet();
  if (!raw) return emptyStored();
  try {
    const value: unknown = JSON.parse(raw);
    if (!value || typeof value !== "object") return emptyStored();
    const record = value as { version?: unknown; disableAllHooks?: unknown; enabled?: unknown };
    if (record.version !== 1 || typeof record.disableAllHooks !== "boolean") return emptyStored();
    const enabled: Partial<Record<ActiveHookEvent, boolean>> = {};
    if (record.enabled && typeof record.enabled === "object") {
      for (const event of ACTIVE_HOOKS) {
        const flag = (record.enabled as Record<string, unknown>)[event];
        if (flag === true || flag === false) enabled[event] = flag;
      }
    }
    return { version: 1, disableAllHooks: record.disableAllHooks, enabled };
  } catch {
    return emptyStored();
  }
}

function resolved(stored: Stored): Record<ActiveHookEvent, boolean> {
  return Object.fromEntries(ACTIVE_HOOKS.map(event => [event, stored.enabled[event] !== false])) as Record<ActiveHookEvent, boolean>;
}

function fingerprint(): string {
  return `${safeGet()}\n${notes.map(note => `${note.at}\t${note.event}\t${note.surface}\t${note.detail}`).join("\n")}`;
}

function refresh() {
  const key = fingerprint();
  if (key === cachedKey) return;
  const stored = readStored();
  cachedKey = key;
  cached = { disableAllHooks: stored.disableAllHooks, enabled: resolved(stored), notes: notes.slice() };
  for (const listener of [...listeners]) listener();
}

function write(stored: Stored) {
  try { store().setItem(KEY, JSON.stringify(stored)); } catch { return; }
  refresh();
}

export function getHookSnapshot(): HookSnapshot {
  return cached;
}

export function subscribeHooks(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

export function isHookEnabled(event: ActiveHookEvent): boolean {
  const stored = readStored();
  return !stored.disableAllHooks && stored.enabled[event] !== false;
}

export function setHookEnabled(event: ActiveHookEvent, enabled: boolean) {
  if (!ACTIVE_HOOKS.includes(event)) return;
  const stored = readStored();
  write({ ...stored, enabled: { ...stored.enabled, [event]: enabled } });
}

export function setHooksDisabled(disabled: boolean) {
  write({ ...readStored(), disableAllHooks: disabled });
}

export function hookEnablementLabel(): string {
  const stored = readStored();
  if (stored.disableAllHooks) return "已全部关闭";
  const on = ACTIVE_HOOKS.filter(event => stored.enabled[event] !== false).length;
  return on === ACTIVE_HOOKS.length ? `${on} 项启用` : `${on} / ${ACTIVE_HOOKS.length} 项启用`;
}

export function noteHook(event: ActiveHookEvent, detail: string, surface: HookSurface): boolean {
  try {
    if (!isHookEnabled(event)) return false;
    const text = detail.trim().slice(0, 80);
    if (!text) return false;
    notes = [{ event, detail: text, surface, at: Date.now() }, ...notes].slice(0, 12);
    persistNotes();
    refresh();
    return true;
  } catch {
    return false;
  }
}

export function latestHookNote(event: ActiveHookEvent): HookNote | undefined {
  return getHookSnapshot().notes.find(note => note.event === event);
}

/** Tests inject storage. Production leaves this unset and uses localStorage. */
export function useHookStore(next: Store | null) {
  backing = next;
  notes = loadNotes();
  cachedKey = "\0";
  refresh();
}

// A change from another tab refreshes enablement and recent notes. The write
// side of this module never dispatches a synthetic storage event, so a tab
// only receives its peers' updates.
export function resyncHooksFromStorage() {
  notes = loadNotes();
  cachedKey = "\0";
  refresh();
}
let storageSyncInstalled = false;
function installStorageSync() {
  if (storageSyncInstalled) return;
  storageSyncInstalled = true;
  try {
    globalThis.addEventListener?.("storage", event => {
      if (event.key !== KEY && event.key !== NOTES_KEY) return;
      resyncHooksFromStorage();
    });
  } catch {
    storageSyncInstalled = false;
  }
}

installStorageSync();
notes = loadNotes();
refresh();
