import { OrafoApiError } from "./http";
import { botsApi, type Bot } from "./bots-api";
import type { BotGoalItem, BotListItem, BotListLoadResult } from "./bot-list-honesty";

const MOCK_BOTS: BotListItem[] = [
  {
    id: "bot-demo-1",
    name: "日程助手",
    roleBrief: "拆解待办、催办与验收提醒",
    inProgressCount: 2,
  },
  {
    id: "bot-demo-2",
    name: "资料整理",
    roleBrief: "归类材料并标出待你确认的项",
    inProgressCount: 0,
  },
];

const MOCK_GOALS: BotGoalItem[] = [
  { id: "goal-1", title: "本周行程核对", status: "in-progress", botId: "bot-demo-1" },
  { id: "goal-2", title: "材料归档验收", status: "pending-review", botId: "bot-demo-2" },
];

/** Injectable load override for vitest / manual fail drills. */
let loadOverride: (() => Promise<BotListLoadResult>) | null = null;

/**
 * Explicit offline/demo fallback — mock only when product opts in.
 * Default prefers real GET /api/v1/bots when session is available.
 */
let demoFallback = false;

/** Last successful API (or demo) bot rows — detail shell sync lookup. */
let lastOkBots: BotListItem[] = [];

export function setBotListLoadOverride(loader: (() => Promise<BotListLoadResult>) | null) {
  loadOverride = loader;
}

export function setBotListDemoFallback(enabled: boolean) {
  demoFallback = enabled;
}

export function isBotListDemoFallback(): boolean {
  return demoFallback;
}

/** Map PA bots registry Bot → Track4 list card shape. Goals board not invented. */
export function botListItemFromApi(bot: Bot): BotListItem {
  return {
    id: bot.id,
    name: bot.name,
    roleBrief: bot.summary?.trim() ? bot.summary.trim() : "",
    inProgressCount: 0,
  };
}

export function getMockBot(id: string): BotListItem | undefined {
  return MOCK_BOTS.find((bot) => bot.id === id);
}

/** Prefer last ok list cache; demo fallback may still resolve mock ids. */
export function getCachedBot(id: string): BotListItem | undefined {
  const fromCache = lastOkBots.find((bot) => bot.id === id);
  if (fromCache) return fromCache;
  if (demoFallback) return getMockBot(id);
  return undefined;
}

function demoOkResult(): BotListLoadResult {
  const bots = MOCK_BOTS.map((b) => ({ ...b }));
  const goals = MOCK_GOALS.map((g) => ({ ...g }));
  lastOkBots = bots;
  return { status: "ok", bots, goals };
}

export async function loadBotList(): Promise<BotListLoadResult> {
  if (loadOverride) return loadOverride();
  if (demoFallback) return demoOkResult();
  try {
    const out = await botsApi.list();
    const bots = (out.items ?? []).map(botListItemFromApi);
    // Real registry has no goals board yet — honest empty, not mock goals.
    lastOkBots = bots;
    return { status: "ok", bots, goals: [] };
  } catch (error) {
    return botListErrorResult(error);
  }
}

/**
 * Detail bot fetch: live GET /bots/:id (PA read-only). Demo mock only when opted in.
 * Does not invent task board / accept-reject API. 401 !== 403 !== 404 !== load-error.
 */
export async function loadBotForDetail(id: string): Promise<
  | { status: "ok"; bot: BotListItem }
  | { status: "missing" }
  | { status: "unauthorized" }
  | { status: "forbidden" }
  | { status: "load-error"; error?: unknown }
> {
  if (demoFallback) {
    const mock = getMockBot(id);
    return mock ? { status: "ok", bot: mock } : { status: "missing" };
  }
  try {
    const bot = botListItemFromApi(await botsApi.get(id));
    const without = lastOkBots.filter((row) => row.id !== bot.id);
    lastOkBots = [...without, bot];
    return { status: "ok", bot };
  } catch (error) {
    if (error instanceof OrafoApiError && error.status === 401) return { status: "unauthorized" };
    if (error instanceof OrafoApiError && error.status === 403) return { status: "forbidden" };
    if (error instanceof OrafoApiError && (error.status === 404 || error.code === "not_found")) {
      return { status: "missing" };
    }
    return { status: "load-error", error };
  }
}


export function botListErrorResult(error: unknown): BotListLoadResult {
  if (error instanceof OrafoApiError && error.status === 401) return { status: "unauthorized" };
  if (error instanceof OrafoApiError && error.status === 403) return { status: "forbidden" };
  return { status: "load-error", error };
}
