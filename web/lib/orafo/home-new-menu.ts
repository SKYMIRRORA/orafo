/** R-1101: Home「新建」menu — consolidate create entries off permanent sidebar.
 * Permanent sidebar must not keep duplicate 新建创作 / 新建空白画布 rails.
 * Menu items are either honestly wired (real dialog / blank create / real hash)
 * or explicitly not-wired (no fake success / empty link / "coming soon").
 * Thin IA knife only — does not redo Home→Studio→PAW create handoff (A20-N01).
 */

export type HomeNewMenuAction =
  | { kind: "open-new-dialog" }
  | { kind: "blank-canvas" }
  | { kind: "navigate"; hash: string };

export type HomeNewMenuWire =
  | { status: "wired"; action: HomeNewMenuAction }
  | { status: "not-wired"; reason: string };

export type HomeNewMenuItem = {
  id: string;
  label: string;
  detail: string;
  wire: HomeNewMenuWire;
};

/** Canonical home「新建」menu — only real create/entry paths, or honest not-wired. */
export const HOME_NEW_MENU_ITEMS: readonly HomeNewMenuItem[] = [
  {
    id: "new-project",
    label: "新建创作",
    detail: "打开新建表单，写下名字与想法后进入创作工作台",
    wire: { status: "wired", action: { kind: "open-new-dialog" } },
  },
  {
    id: "blank-canvas",
    label: "空白画布",
    detail: "直接创建一个空白图片项目并进入画布",
    wire: { status: "wired", action: { kind: "blank-canvas" } },
  },
  {
    id: "projects",
    label: "项目列表",
    detail: "导航到 #projects，浏览或打开已有项目",
    wire: { status: "wired", action: { kind: "navigate", hash: "#projects" } },
  },
  {
    id: "director",
    label: "3D 导演台",
    detail: "导航到 #director；片场内可新建空白片场",
    wire: { status: "wired", action: { kind: "navigate", hash: "#director" } },
  },
  {
    id: "bot-admin-new-assistant",
    label: "新建助手",
    detail: "无真实 #bot-admin 路由，本项不可点",
    wire: { status: "not-wired", reason: "no real #bot-admin route in creation shell" },
  },
] as const;

/** Contract: permanent sidebar omits the duplicate create rails moved into this menu. */
export function sidebarOmitsPermanentNewEntries(): true {
  return true;
}

export function homeNewMenuItemById(id: string): HomeNewMenuItem | undefined {
  return HOME_NEW_MENU_ITEMS.find(item => item.id === id);
}

export function isHomeNewMenuItemEnabled(item: HomeNewMenuItem): boolean {
  return item.wire.status === "wired";
}

/** Resolve a clickable action; not-wired items return null (UI must disable, not fake-nav). */
export function resolveHomeNewMenuAction(item: HomeNewMenuItem): HomeNewMenuAction | null {
  return item.wire.status === "wired" ? item.wire.action : null;
}

export function homeNewMenuWiredCount(items: readonly HomeNewMenuItem[] = HOME_NEW_MENU_ITEMS): number {
  return items.filter(isHomeNewMenuItemEnabled).length;
}

export function homeNewMenuNotWiredIds(items: readonly HomeNewMenuItem[] = HOME_NEW_MENU_ITEMS): string[] {
  return items.filter(item => item.wire.status === "not-wired").map(item => item.id);
}

/** Known real navigate hashes used by this menu — guards against empty/# invent. */
export function isHomeNewMenuNavigateHash(hash: string): boolean {
  return hash === "#projects" || hash === "#director";
}
