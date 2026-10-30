import { SYSTEM_AGENT_CATALOG } from './developer-agent-catalog';

export const DEVELOPER_TOOLS = [
  { id: 'transfers', name: '传输台' },
  { id: 'council', name: '智囊团' },
  { id: 'agents', name: '智能体' },
  { id: 'creative-team', name: '创作团队' },
  { id: 'models', name: '模型管理' },
  { id: 'console', name: '参数台' },
] as const;

export type DeveloperTool = (typeof DEVELOPER_TOOLS)[number]['id'];

/** Shown when a non-developer bookmark hits #features or #developer/* (ownership ≠ developer). */
export const DEVELOPER_ACCESS_DENIED_COPY =
  "开发者功能需要开发者会话权限；工作室所有者身份不等于开发者权限。参数台等开发者工具当前不可用。";

export function isDeveloper(session: { developer?: unknown }): boolean {
  return session.developer === true;
}

export function canSeeDeveloperAction(action: string, developer: boolean): boolean {
  return action !== 'console' || developer === true;
}

export function developerHash(tool: DeveloperTool): string {
  return `#developer/${tool}`;
}

// Feature progress requires an explicit developer browser session; ownership does not grant it.
export function resolveFeaturesRoute(hash: string, developer: boolean): { hash: string; denied?: boolean } | null {
  if (hash.replace(/^#/, '') !== 'features') return null;
  return developer === true ? { hash: '#features' } : { hash: '#home', denied: true };
}

// Old bookmarks use the same gate as the center, including browser back/forward.
// When denied, stay on #developer with an honest empty/no-permission surface
// (not a silent missing tablist / blank main).
// `unknown` marks a developer sub-path that no longer matches any real tool or
// detail page: the caller shows the six real entries instead of silently
// landing on the first tool.
export function resolveDeveloperRoute(hash: string, developer: boolean): { tool: DeveloperTool | null; hash: string; unknown?: boolean; denied?: boolean } | null {
  const path = hash.replace(/^#/, '');
  const legacy = DEVELOPER_TOOLS.find(tool => tool.id === path);
  if (!legacy && path !== 'developer' && !path.startsWith('developer/')) return null;
  if (!developer) return { tool: null, hash: '#developer', denied: true };
  if (path === 'developer' || path === 'developer/') return { tool: null, hash: '#developer' };
  if (path === 'developer/creative-team/manage') return { tool: 'creative-team', hash: '#developer/creative-team/manage' };
  const modelPage = path.match(/^developer\/models\/([^/]+)$/);
  if (modelPage) {
    let id = '';
    try { id = decodeURIComponent(modelPage[1]).trim(); } catch { return { tool: 'models', hash: developerHash('models') }; }
    if (!id) return { tool: 'models', hash: developerHash('models') };
    return { tool: 'models', hash: `#developer/models/${encodeURIComponent(id)}` };
  }
  const agentPage = path.match(/^developer\/(agents|creative-team)\/([^/]+)$/);
  if (agentPage) {
    const tool = agentPage[1] as 'agents' | 'creative-team';
    let id = '';
    try { id = decodeURIComponent(agentPage[2]); } catch { return { tool, hash: developerHash(tool) }; }
    const known = SYSTEM_AGENT_CATALOG.some(agent => agent.personaId === id);
    return { tool, hash: known ? `#developer/${tool}/${id}` : developerHash(tool) };
  }
  const tool = legacy ?? DEVELOPER_TOOLS.find(tool => `developer/${tool.id}` === path);
  if (!tool) return { tool: null, hash: '#developer', unknown: true };
  return { tool: tool.id, hash: developerHash(tool.id) };
}
