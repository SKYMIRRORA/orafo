import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEVELOPER_ACCESS_DENIED_COPY, canSeeDeveloperAction, developerHash, isDeveloper, resolveDeveloperRoute, resolveFeaturesRoute } from './developer-navigation';
import { StudioShell, StudioSidebar } from '@/components/studio-sidebar';
import DeveloperCenter, { DeveloperTools } from '@/components/developer-center';

const { identity, tools } = vi.hoisted(() => ({
  identity: { session: { developer: false as unknown, role: 'owner', workspace: { id: 'workspace' }, user: { id: 'user' } } },
  tools: { transfers: vi.fn(() => 'transfer-content'), council: vi.fn(() => 'council-content'), agents: vi.fn(() => 'agent-directory-content'), 'creative-team': vi.fn(() => 'creative-team-content'), models: vi.fn(() => 'model-management-content'), console: vi.fn(() => 'console-content') },
}));
vi.mock('@/components/auth-gate', () => ({ useSession: () => identity }));
vi.mock('@/components/transfer-center', () => ({ default: tools.transfers }));
vi.mock('@/components/council', () => ({ default: tools.council }));
vi.mock('@/components/platform-console', () => ({ default: tools.console }));
vi.mock('@/components/creative-team-center', () => ({ default: tools['creative-team'] }));
vi.mock('@/components/developer-agent-directory', () => ({ default: tools.agents }));
vi.mock('@/components/model-management', () => ({ default: tools.models }));

afterEach(() => { identity.session.developer = false; vi.clearAllMocks(); });

describe('developer center access and navigation', () => {

  it('keeps denial copy explicit that ownership is not developer', () => {
    expect(DEVELOPER_ACCESS_DENIED_COPY).toContain('开发者会话权限');
    expect(DEVELOPER_ACCESS_DENIED_COPY).toContain('不等于开发者权限');
    expect(DEVELOPER_ACCESS_DENIED_COPY).toContain('参数台');
    expect(DEVELOPER_ACCESS_DENIED_COPY).toContain('当前不可用');
  });

  it('rejects missing, string and numeric grants, including an ordinary owner', () => {
    for (const developer of [undefined, false, 'true', 1]) expect(isDeveloper({ developer })).toBe(false);
    expect(isDeveloper({ developer: true })).toBe(true);
    expect(canSeeDeveloperAction('console', false)).toBe(false);
    expect(canSeeDeveloperAction('console', true)).toBe(true);
    for (const action of ['home', 'projects', 'director', 'membership']) expect(canSeeDeveloperAction(action, false)).toBe(true);
  });

  it('guards every legacy bookmark and center tab with the same server grant', () => {
    for (const tool of ['transfers', 'council', 'agents', 'creative-team', 'models', 'console'] as const) {
      for (const path of [`#${tool}`, developerHash(tool)]) {
        expect(resolveDeveloperRoute(path, false)).toEqual({ tool: null, hash: '#developer', denied: true });
        expect(resolveDeveloperRoute(path, true)).toEqual({ tool, hash: developerHash(tool) });
      }
    }
    expect(resolveDeveloperRoute('#developer', false)).toEqual({ tool: null, hash: '#developer', denied: true });
    expect(resolveDeveloperRoute('#developer/unknown', false)).toEqual({ tool: null, hash: '#developer', denied: true });
    expect(resolveDeveloperRoute('#developer', true)).toEqual({ tool: null, hash: '#developer' });
    expect(resolveDeveloperRoute('#developer/', true)).toEqual({ tool: null, hash: '#developer' });
    expect(resolveDeveloperRoute('#developer/unknown', true)).toEqual({ tool: null, hash: '#developer', unknown: true });
    expect(resolveDeveloperRoute('#developer/agents/extra/segment', true)).toEqual({ tool: null, hash: '#developer', unknown: true });
    expect(resolveDeveloperRoute('#developer/agents/producer', true)).toEqual({ tool: 'agents', hash: '#developer/agents/producer' });
    expect(resolveDeveloperRoute('#developer/agents/missing-role', true)).toEqual({ tool: 'agents', hash: '#developer/agents' });
    expect(resolveDeveloperRoute('#developer/agents/producer', false)).toEqual({ tool: null, hash: '#developer', denied: true });
    expect(resolveDeveloperRoute('#developer/creative-team/episode_writer', true)).toEqual({ tool: 'creative-team', hash: '#developer/creative-team/episode_writer' });
    expect(resolveDeveloperRoute('#developer/creative-team/episode_writer', false)).toEqual({ tool: null, hash: '#developer', denied: true });
    expect(resolveDeveloperRoute('#developer/creative-team/missing-role', true)).toEqual({ tool: 'creative-team', hash: '#developer/creative-team' });
    expect(resolveDeveloperRoute('#developer/creative-team/manage', true)).toEqual({ tool: 'creative-team', hash: '#developer/creative-team/manage' });
    expect(resolveDeveloperRoute('#developer/creative-team/manage', false)).toEqual({ tool: null, hash: '#developer', denied: true });
    expect(resolveDeveloperRoute('#developer/models/image-01', true)).toEqual({ tool: 'models', hash: '#developer/models/image-01' });
    expect(resolveDeveloperRoute('#developer/models/image-01', false)).toEqual({ tool: null, hash: '#developer', denied: true });
    expect(resolveDeveloperRoute('#developer/models/%20', true)).toEqual({ tool: 'models', hash: '#developer/models' });
    expect(resolveDeveloperRoute('#developer/models/%E0%A4%A', true)).toEqual({ tool: 'models', hash: '#developer/models' });
    expect(resolveDeveloperRoute('#developer/models/%70review', true)).toEqual({ tool: 'models', hash: '#developer/models/preview' });
    for (const tool of ['agents', 'creative-team']) {
      expect(resolveDeveloperRoute(`#developer/${tool}/%E0%A4%A`, true)).toEqual({ tool, hash: `#developer/${tool}` });
      expect(resolveDeveloperRoute(`#developer/${tool}/%70roducer`, true)).toEqual({ tool, hash: `#developer/${tool}/producer` });
    }
    for (const path of ['#home', '#director', '#projects', '#messages', '#editor/id']) expect(resolveDeveloperRoute(path, false)).toBeNull();
    expect(resolveFeaturesRoute('#features', false)).toEqual({ hash: '#home', denied: true });
    expect(resolveFeaturesRoute('features', true)).toEqual({ hash: '#features' });
    expect(resolveFeaturesRoute('#home', true)).toBeNull();
  });

  it('renders only one developer entry and keeps the director in creator navigation', () => {
    const render = (developer: boolean) => renderToStaticMarkup(createElement(StudioShell, {
      children: createElement(StudioSidebar, { developer, view: 'home', onNavigate: vi.fn(), onNew: vi.fn(), onHelp: vi.fn(), onAccount: vi.fn(), onAssets: vi.fn(), onCanvas: vi.fn() }),
    }));
    for (const developer of [false, true]) {
      const html = render(developer);
      expect(html.includes('aria-label="开发者中心') || html.includes('aria-label="开发者中心"')).toBe(developer);
      expect(html.includes('aria-label="功能与进度') || html.includes('aria-label="功能与进度"')).toBe(developer);
      for (const label of ['传输台', '智囊团', '参数台']) expect(html).not.toContain(`aria-label="${label}"`);
      expect(html.includes('aria-label="3D导演台')).toBe(true);
    }
    const ownerOnly = renderToStaticMarkup(createElement(StudioShell, {
      children: createElement(StudioSidebar, { owner: true, developer: false, view: 'home', onNavigate: vi.fn(), onNew: vi.fn(), onHelp: vi.fn(), onAccount: vi.fn(), onAssets: vi.fn(), onCanvas: vi.fn() }),
    }));
    expect(ownerOnly.includes('aria-label="功能与进度')).toBe(false);
  });

  it('never mounts a tool without a true grant and drops it immediately on revocation', () => {
    const props = { tool: 'console' as const, onSelect: vi.fn(), onOpenProject: vi.fn(), onOpenAssets: vi.fn() };
    const render = () => renderToStaticMarkup(createElement(DeveloperTools, props));
    for (const developer of [false, undefined, 'true']) {
      identity.session.developer = developer;
      expect(render()).toBe('');
      expect(tools.console).not.toHaveBeenCalled();
    }
    identity.session.developer = true;
    const pending = renderToStaticMarkup(createElement(DeveloperCenter, props));
    expect(pending).toContain('正在核对开发者权限');
    expect(tools.console).not.toHaveBeenCalled();
    const html = render();
    expect(html).toContain('console-content');
    for (const name of ['传输台', '智囊团', '参数台']) expect(pending).toContain(name);
    expect(tools.console).toHaveBeenCalledTimes(1);
    expect(tools.council).not.toHaveBeenCalled();
    expect(tools.transfers).not.toHaveBeenCalled();
    identity.session.developer = false;
    expect(render()).toBe('');
    expect(tools.console).toHaveBeenCalledTimes(1);
  });

  it('keeps the system agent directory behind the server developer grant', () => {
    const props = { tool: 'agents' as const, onSelect: vi.fn(), onOpenProject: vi.fn(), onOpenAssets: vi.fn() };
    for (const developer of [false, undefined, 'true', 1]) {
      identity.session.developer = developer;
      expect(renderToStaticMarkup(createElement(DeveloperTools, props))).toBe('');
      expect(tools.agents).not.toHaveBeenCalled();
    }
    identity.session.developer = true;
    expect(renderToStaticMarkup(createElement(DeveloperCenter, props))).toContain('正在核对开发者权限');
    expect(tools.agents).not.toHaveBeenCalled();
    expect(renderToStaticMarkup(createElement(DeveloperTools, props))).toContain('agent-directory-content');
    identity.session.developer = false;
    expect(renderToStaticMarkup(createElement(DeveloperTools, props))).toBe('');
    expect(tools.agents).toHaveBeenCalledTimes(1);
  });

  it('shows the six-tool overview for the center landing and mounts no tool', () => {
    identity.session.developer = true;
    const props = { tool: null, onSelect: vi.fn(), onOpenProject: vi.fn(), onOpenAssets: vi.fn() };
    const html = renderToStaticMarkup(createElement(DeveloperCenter, props));
    expect(html).toContain('选择一项工具继续');
    for (const name of ['传输台', '智囊团', '智能体', '创作团队', '模型管理', '参数台']) expect(html).toContain(name);
    for (const name of ['上传与下载记录', '项目例会日报', '系统智能体岗位', '创作团队成员', '模型资料', '运行、用量']) expect(html).toContain(name);
    for (const mount of [tools.transfers, tools.council, tools.agents, tools['creative-team'], tools.models, tools.console]) expect(mount).not.toHaveBeenCalled();
    identity.session.developer = false;
    const denied = renderToStaticMarkup(createElement(DeveloperCenter, props));
    expect(denied).toContain('data-developer-access="denied"');
    expect(denied).toContain('参数台暂不可用');
    expect(denied).toContain('role="status"');
    for (const mount of [tools.transfers, tools.council, tools.agents, tools['creative-team'], tools.models, tools.console]) expect(mount).not.toHaveBeenCalled();
  });

  it('keeps tool-entry loading and failed access copy readable with retry', () => {
    identity.session.developer = true;
    const props = { tool: 'agents' as const, onSelect: vi.fn(), onOpenProject: vi.fn(), onOpenAssets: vi.fn() };
    const pending = renderToStaticMarkup(createElement(DeveloperCenter, props));
    expect(pending).toContain('正在核对开发者权限');
    expect(pending).toContain('role="status"');
    expect(tools.agents).not.toHaveBeenCalled();
  });
});
