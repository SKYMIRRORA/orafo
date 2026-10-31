import { createElement, type MouseEvent, type ReactElement, type ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { StudioSecondaryNav } from '@/components/studio-secondary-nav';

vi.mock('@/components/ui/dropdown-menu', () => {
  const content = ({ children }: { children?: ReactNode }) => createElement('div', null, children);
  return { DropdownMenu: content, DropdownMenuContent: content, DropdownMenuItem: content, DropdownMenuTrigger: content };
});

const markup = (view: string) => renderToStaticMarkup(createElement(StudioSecondaryNav, { view }));
const navigation = (html: string, label: string) => html.match(new RegExp(`<nav aria-label="${label}">([\\s\\S]*?)<\\/nav>`))?.[1] ?? '';

describe('one reconciled shell secondary navigation', () => {
  it('keeps resources only inside the knowledge branch with the original links', () => {
    for (const view of ['discover', 'knowledge', 'skills', 'tools', 'skill']) {
      const html = markup(view);
      const discovery = navigation(html, '发现二级导航');
      const knowledge = navigation(html, '知识库二级导航');
      expect([...discovery.matchAll(/<a\b/g)]).toHaveLength(5);
      expect(discovery).not.toContain('创作资源');
      expect(discovery).toMatch(/href="#knowledge" aria-current="page"/);
      expect(knowledge).toContain('href="#skills"');
      expect(knowledge).toContain('创作资源');
      expect(html.split('>创作资源</a>')).toHaveLength(2);
    }
  });

  it('also serves the public community shell without private action callbacks', () => {
    const html = markup('community');
    expect(html).toMatch(/href="#community" aria-current="page"[^>]*>社区<\/a>/);
    for (const hash of ['knowledge', 'explore', 'assets', 'creative-admin']) expect(html).toContain(`href="#${hash}"`);
    expect(html).not.toContain('知识库二级导航');
    expect(html).not.toContain('首页新建菜单');
    expect(html).not.toContain('开发者');
  });

  it('keeps workspace director routes below projects and labels their scope', () => {
    for (const view of ['projects', 'director']) {
      const html = markup(view);
      expect(html).toContain('aria-label="项目二级导航"');
      expect(html).toContain('href="#projects"');
      expect(html).toContain('href="#director"');
      expect(html).toContain('工作室范围的独立导演台；项目内导演台从画布添加菜单打开');
      expect(html).toMatch(new RegExp(`href="#${view}" aria-current="page"`));
      expect(html).not.toContain('发现二级导航');
    }
  });

  it('retains the home creation menu actions and does not render it elsewhere', () => {
    const html = renderToStaticMarkup(createElement(StudioSecondaryNav, { view: 'home', onNew: vi.fn(), onBlank: vi.fn() }));
    expect(html).toContain('aria-label="首页新建菜单"');
    expect(html).toContain('新建创作');
    expect(html).toContain('空白画布');
    expect(html).not.toContain('发现二级导航');
    expect(markup('bot')).toBe('');
    expect(markup('developer')).toBe('');
    expect(markup('editor')).toBe('');
  });

  it('uses callbacks for ordinary clicks while preserving native modified link clicks', () => {
    const onNavigate = vi.fn();
    const shell = StudioSecondaryNav({ view: 'knowledge', onNavigate })!;
    const firstNav = (shell.props.children as ReactElement<{ children: ReactElement[] }>[])[0];
    const link = firstNav.props.children[0];
    const anchor = (link.type as (props: unknown) => ReactElement<{ onClick: (event: MouseEvent<HTMLAnchorElement>) => void }>)(link.props);
    for (const modifiers of [{ ctrlKey: true }, { metaKey: true }, { shiftKey: true }, { altKey: true }, { button: 1 }, { defaultPrevented: true }]) {
      const preventDefault = vi.fn();
      anchor.props.onClick({ button: 0, preventDefault, ...modifiers } as unknown as MouseEvent<HTMLAnchorElement>);
      expect(preventDefault).not.toHaveBeenCalled();
      expect(onNavigate).not.toHaveBeenCalled();
    }
    const preventDefault = vi.fn();
    anchor.props.onClick({ button: 0, preventDefault } as unknown as MouseEvent<HTMLAnchorElement>);
    expect(preventDefault).toHaveBeenCalledOnce();
    expect(onNavigate).toHaveBeenCalledExactlyOnceWith('knowledge');
  });
});
