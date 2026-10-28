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

export function isDeveloper(session: { developer?: unknown }): boolean {
  return session.developer === true;
}

export function canSeeDeveloperAction(action: string, developer: boolean): boolean {
  return action !== 'console' || developer === true;
}

export function developerHash(tool: DeveloperTool): string {
  return `#developer/${tool}`;
}

// Feature progress is a developer tool. Owners, plans and browser depth do not open it.
export function resolveFeaturesRoute(hash: string, developer: boolean): string | null {
  if (hash.replace(/^#/, '') !== 'features') return null;
  return developer ? '#features' : '#home';
}

// Old bookmarks use the same gate as the center, including browser back/forward.
export function resolveDeveloperRoute(hash: string, developer: boolean): { tool: DeveloperTool | null; hash: string } | null {
  const path = hash.replace(/^#/, '');
  const legacy = DEVELOPER_TOOLS.find(tool => tool.id === path);
  if (!legacy && path !== 'developer' && !path.startsWith('developer/')) return null;
  if (!developer) return { tool: null, hash: '#home' };
  const agentPage = path.match(/^developer\/agents\/([^/]+)$/);
  if (agentPage) {
    const id = decodeURIComponent(agentPage[1]);
    const known = SYSTEM_AGENT_CATALOG.some(agent => agent.personaId === id);
    return { tool: 'agents', hash: known ? `#developer/agents/${id}` : developerHash('agents') };
  }
  const tool = legacy ?? DEVELOPER_TOOLS.find(tool => `developer/${tool.id}` === path) ?? DEVELOPER_TOOLS[0];
  return { tool: tool.id, hash: developerHash(tool.id) };
}
