import { OrafoApiError } from "./http";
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

export function setBotListLoadOverride(loader: (() => Promise<BotListLoadResult>) | null) {
  loadOverride = loader;
}

export function getMockBot(id: string): BotListItem | undefined {
  return MOCK_BOTS.find((bot) => bot.id === id);
}

export async function loadBotList(): Promise<BotListLoadResult> {
  if (loadOverride) return loadOverride();
  return { status: "ok", bots: MOCK_BOTS.map((b) => ({ ...b })), goals: MOCK_GOALS.map((g) => ({ ...g })) };
}

export function botListErrorResult(error: unknown): BotListLoadResult {
  if (error instanceof OrafoApiError && error.status === 401) return { status: "unauthorized" };
  if (error instanceof OrafoApiError && error.status === 403) return { status: "forbidden" };
  return { status: "load-error", error };
}
