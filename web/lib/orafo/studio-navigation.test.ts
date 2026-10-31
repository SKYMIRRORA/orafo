import { createElement, type ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { StudioShell, StudioSidebar } from '@/components/studio-sidebar';
import { StudioSecondaryNav } from '@/components/studio-secondary-nav';
import { STUDIO_PRIMARY_NAV, isKnowledgeDestination, studioPrimaryDestination } from './studio-navigation';

// Render the normally closed menu content so the server-side grant matrix can
// check actual conditional items, independently of dropdown open state.
vi.mock('@/components/ui/dropdown-menu', () => {
  const content = ({ children }: { children?: ReactNode }) => createElement('div', null, children);
  return {
    DropdownMenu: content,
    DropdownMenuContent: content,
    DropdownMenuItem: content,
    DropdownMenuSeparator: () => null,
    DropdownMenuTrigger: content,
  };
});

function sidebar(view: string, developer?: unknown) {
  return renderToStaticMarkup(createElement(StudioShell, {
    children: createElement(StudioSidebar, {
      view: view as 'home', developer: developer as boolean,
      onNavigate: vi.fn(), onNew: vi.fn(), onHelp: vi.fn(), onAccount: vi.fn(), onAssets: vi.fn(), onCanvas: vi.fn(),
    }),
  }));
}

function secondary(view: string) {
  return renderToStaticMarkup(createElement(StudioSecondaryNav, {
    view, onNavigate: vi.fn(), onCommunity: vi.fn(), onNew: vi.fn(), onBlank: vi.fn(),
  }));
}

describe('Kane four-destination studio navigation', () => {
  it('keeps the approved order, labels and existing destinations', () => {
    expect(STUDIO_PRIMARY_NAV.map(({ name }) => name)).toEqual(['首页', '项目', '发现', 'Bot/助手']);
    expect(STUDIO_PRIMARY_NAV.map(({ target }) => target)).toEqual(['home', 'projects', 'knowledge', 'bot']);
    const html = sidebar('home');
    const primary = html.match(/<nav[^>]*aria-label="主导航"[^>]*>([\s\S]*?)<\/nav>/)?.[1] ?? '';
    expect([...primary.matchAll(/<button\b/g)]).toHaveLength(4);
    expect([...primary.matchAll(/aria-label="([^"]+)"/g)].map(match => match[1])).toEqual(['首页', '项目', '发现', 'Bot/助手']);
  });

  it('highlights the parent destination for real secondary and legacy routes', () => {
    const families = {
      home: ['home'],
      projects: ['projects', 'editor', 'director'],
      discover: ['discover', 'knowledge', 'explore', 'assets', 'asset-management', 'tools', 'skills', 'skill', 'creative-admin', 'community'],
      bot: ['bot', 'bot-detail', 'bot-admin'],
    } as const;
    for (const [destination, views] of Object.entries(families)) {
      for (const view of views) expect(studioPrimaryDestination(view), view).toBe(destination);
    }
    for (const view of ['developer', 'features', 'messages', 'account', 'storage', 'unknown']) expect(studioPrimaryDestination(view)).toBeNull();
    expect(sidebar('creative-admin')).toMatch(/aria-label="发现"[^>]*aria-current="page"/);
    expect(sidebar('editor')).toMatch(/aria-label="项目"[^>]*aria-current="page"/);
  });

  it('keeps developer actions in the utility menu behind an exact true grant', () => {
    for (const developer of [undefined, false, 'true', 1, true]) {
      const html = sidebar('home', developer);
      expect(html.includes('开发者中心'), String(developer)).toBe(developer === true);
      expect(html.includes('功能与进度'), String(developer)).toBe(developer === true);
      const primary = html.match(/<nav[^>]*aria-label="主导航"[^>]*>([\s\S]*?)<\/nav>/)?.[1] ?? '';
      expect(primary).not.toContain('开发者');
      expect(primary).not.toContain('功能与进度');
    }
  });

  it('keeps creative resources nested inside knowledge while materials and admin stay in discovery', () => {
    for (const view of ['knowledge', 'skills', 'tools', 'skill']) {
      expect(isKnowledgeDestination(view)).toBe(true);
      const html = secondary(view);
      expect(html).toContain('aria-label="发现二级导航"');
      expect(html).toContain('aria-label="知识库二级导航"');
      expect(html).toMatch(/<a[^>]*aria-current="page"[^>]*>知识库<\/a>/);
      const inner = html.match(/<nav aria-label="知识库二级导航">([\s\S]*?)<\/nav>/)?.[1] ?? '';
      expect(inner).toContain('创作资源');
      if (view !== 'knowledge') expect(inner).toMatch(/<a[^>]*aria-current="page"[^>]*>创作资源<\/a>/);
    }
    for (const view of ['assets', 'asset-management', 'creative-admin', 'explore']) {
      expect(isKnowledgeDestination(view)).toBe(false);
      const html = secondary(view);
      expect(html).toContain('>社区</a>');
      expect(html).toContain('>素材</a>');
      expect(html).toContain('>创作管理员</a>');
      expect(html).not.toContain('知识库二级导航');
    }
  });

  it('offers the same discovery admin entry independently of home shell mode', () => {
    // Discovery has no mode gate. The actual route owns its existing access
    // checks; navigation must not hide that route in Agent or Bot mode.
    expect(secondary('creative-admin')).toMatch(/<a[^>]*aria-current="page"[^>]*>创作管理员<\/a>/);
    expect(secondary('bot')).toBe('');
    expect(secondary('projects')).toContain('aria-label="项目二级导航"');
    expect(secondary('director')).toContain('返回项目');
  });
});
