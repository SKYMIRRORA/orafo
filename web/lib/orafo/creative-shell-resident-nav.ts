/** Reconciled feat-c + WEB1/WEB3: the single four-destination registry.
 * Existing product routes own permissions, data and execution state.
 */

export type CreativeShellResidentKey = 'home' | 'projects' | 'discover' | 'bot';

export type CreativeShellRelocatedKey =
  | 'new'
  | 'assets'
  | 'creation-resources'
  | 'director-3d'
  | 'creative-admin';

export type CreativeShellDestination =
  | 'home-menu'
  | 'discover'
  | 'discover-knowledge-secondary'
  | 'projects-workbench'
  | 'discover-secondary';

export type CreativeShellWireStatus = 'wired' | 'honest-empty' | 'honest-redirect';

export type CreativeShellResidentItem = {
  key: CreativeShellResidentKey;
  label: string;
  /** Hash view / route key used by the studio shell. */
  routeKey: 'home' | 'projects' | 'knowledge' | 'bot';
};

export type CreativeShellRelocatedEntry = {
  key: CreativeShellRelocatedKey;
  label: string;
  destination: CreativeShellDestination;
  /** Former permanent sidebar labels that must not remain resident. */
  formerSidebarLabels: readonly string[];
  wire: CreativeShellWireStatus;
  /** Hash or action target when wired / redirect; null when honest-empty. */
  targetHash: string | null;
  note: string;
};

export const CREATIVE_SHELL_RESIDENT_NAV: readonly CreativeShellResidentItem[] = [
  { key: 'home', label: '首页', routeKey: 'home' },
  { key: 'projects', label: '项目', routeKey: 'projects' },
  { key: 'discover', label: '发现', routeKey: 'knowledge' },
  { key: 'bot', label: 'Bot/助手', routeKey: 'bot' },
] as const;

export const CREATIVE_SHELL_RELOCATED: readonly CreativeShellRelocatedEntry[] = [
  {
    key: 'new',
    label: '新建',
    destination: 'home-menu',
    formerSidebarLabels: ['新建创作', '新建'],
    wire: 'wired',
    targetHash: null,
    note: '首页菜单触发新建创作；不再作为常驻侧栏项。',
  },
  {
    key: 'assets',
    label: '素材',
    destination: 'discover',
    formerSidebarLabels: ['素材库', '素材', '项目素材'],
    wire: 'wired',
    targetHash: '#assets',
    note: '发现页二级入口打开工作室素材库；深链 #assets 仍解析。',
  },
  {
    key: 'creation-resources',
    label: '创作资源',
    destination: 'discover-knowledge-secondary',
    formerSidebarLabels: ['创作资源'],
    wire: 'wired',
    targetHash: '#skills',
    note: '发现 · 知识库二级入口；深链 #skills / #tools 仍解析。',
  },
  {
    key: 'director-3d',
    label: '3D导演台',
    destination: 'projects-workbench',
    formerSidebarLabels: ['3D导演台'],
    wire: 'wired',
    targetHash: '#director',
    note: '项目画布添加菜单打开原导演台；#director 保留为工作室范围的独立兼容页。',
  },
  {
    key: 'creative-admin',
    label: '创作管理员',
    destination: 'discover-secondary',
    formerSidebarLabels: ['创作管理员', '创作管理'],
    wire: 'wired',
    targetHash: '#creative-admin',
    note: 'Agent 与 Bot 模式均可从发现二级进入既有创作管理员；执行条件仍由原页面核验。',
  },
] as const;

/** Labels that must not appear as permanent primary-nav resident items. */
export const CREATIVE_SHELL_FORBIDDEN_RESIDENT_LABELS: readonly string[] = [
  ...new Set(CREATIVE_SHELL_RELOCATED.flatMap(entry => [...entry.formerSidebarLabels])),
];

export function creativeShellResidentLabels(): readonly string[] {
  return CREATIVE_SHELL_RESIDENT_NAV.map(item => item.label);
}

export function creativeShellResidentRouteKeys(): readonly string[] {
  return CREATIVE_SHELL_RESIDENT_NAV.map(item => item.routeKey);
}

export function isCreativeShellResidentRoute(routeKey: string): boolean {
  return CREATIVE_SHELL_RESIDENT_NAV.some(item => item.routeKey === routeKey);
}

export function relocatedEntriesFor(
  destination: CreativeShellDestination,
): readonly CreativeShellRelocatedEntry[] {
  return CREATIVE_SHELL_RELOCATED.filter(entry => entry.destination === destination);
}

export type CreativeShellDestinationPresentation =
  | { kind: 'wired'; label: string; targetHash: string | null; actionHint: string }
  | { kind: 'honest-empty'; label: string; copy: string }
  | { kind: 'honest-redirect'; label: string; targetHash: string; copy: string };

/** Honest presentation for a relocated entry at its destination (never fake ready). */
export function presentRelocatedEntry(entry: CreativeShellRelocatedEntry): CreativeShellDestinationPresentation {
  if (entry.wire === 'honest-empty') {
    return {
      kind: 'honest-empty',
      label: entry.label,
      copy: `${entry.label}尚未在本创作壳接线。这不是权限不足，也不是加载失败；入口已从常驻侧栏收纳到此处。`,
    };
  }
  if (entry.wire === 'honest-redirect') {
    return {
      kind: 'honest-redirect',
      label: entry.label,
      targetHash: entry.targetHash ?? '#home',
      copy: `${entry.label}已迁出常驻侧栏；请从当前位置继续。`,
    };
  }
  return {
    kind: 'wired',
    label: entry.label,
    targetHash: entry.targetHash,
    actionHint: entry.note,
  };
}

export function discoverKnowledgeSecondaryCopy(): string {
  return '创作资源挂在发现 · 知识库二级。知识库原文仍从 #knowledge 打开；技能/工具合集从 #skills 打开。';
}
