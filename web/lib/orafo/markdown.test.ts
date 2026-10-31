import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { MarkdownContent } from '../../components/markdown-content';
import { bindOutlineAnchorId, extractMarkdownHeadings, queryUniqueOutlineTarget, resolveMarkdownAnchor, safeMarkdownUrl } from './markdown';

const render = (text: string, options: { idPrefix?: string; linkMode?: 'safe' | 'inert' } = {}) => renderToStaticMarkup(createElement(MarkdownContent, { text, idPrefix: 'test-doc', ...options }));

describe('Markdown document structure', () => {
  it('keeps application actions inert unless the reader explicitly supplies that exact action', () => {
    const text = '[打开素材](#orafo-open/nav.assets) [未知](#orafo-open/open.generate)';
    expect(render(text)).not.toContain('data-help-action');
    const options = { text, actionLinks: { '#orafo-open/nav.assets': { id: 'nav.assets', onClick: () => {} } } };
    const html = renderToStaticMarkup(createElement(MarkdownContent, options));
    expect(html).toContain('role="link" class="markdown-anchor markdown-action" data-help-action="nav.assets"');
    expect(html).not.toContain('data-help-action="open.generate"');
    expect(html).not.toContain('href="#orafo-open/');
    expect(renderToStaticMarkup(createElement(MarkdownContent, { ...options, linkMode: 'inert' }))).not.toContain('data-help-action');
    expect(safeMarkdownUrl('#editor/private-project')).toBe('#editor/private-project');
    expect(render('[旧路由](#editor/private-project)')).not.toContain('href=');
  });
  it('uses actual CommonMark headings for the outline, including Setext and nested inline labels', () => {
    const text = '# 中文 **粗体**与 [链接](https://example.com) `代码`\n\n二级标题\n---\n\n> # 引用里的示例\n\n- # 列表里的示例\n\n```md\n# 代码里的示例\n```\n\n###### 六级';
    const headings = extractMarkdownHeadings(text, 'reader');
    expect(headings).toEqual([
      { id: 'reader-heading-中文-粗体与-链接-代码', text: '中文 粗体与 链接 代码', depth: 1, line: 1 },
      { id: 'reader-heading-二级标题', text: '二级标题', depth: 2, line: 3 },
      { id: 'reader-heading-六级', text: '六级', depth: 6, line: 14 },
    ]);
    const html = render(text, { idPrefix: 'reader' });
    for (const heading of headings) expect(html).toContain(`id="${heading.id}"`);
    expect(html).toContain('<h2 id="reader-heading-二级标题" tabindex="-1">二级标题</h2>');
    expect(html).toContain('<blockquote>');
    expect(html).toContain('<h1>引用里的示例</h1>');
    expect(html).toContain('<h6 id="reader-heading-六级" tabindex="-1">六级</h6>');
  });

  it('keeps repeated and punctuation-only headings unique, including suffix collisions', () => {
    const text = '# A\n# A\n# A-1\n# A\n# !!!\n# ???';
    expect(extractMarkdownHeadings(text, 'one').map(value => value.id)).toEqual([
      'one-heading-a', 'one-heading-a-1', 'one-heading-a-1-1', 'one-heading-a-2', 'one-heading-section', 'one-heading-section-1',
    ]);
    expect(extractMarkdownHeadings(text, 'one')).toEqual(extractMarkdownHeadings(text, 'one'));
    expect(extractMarkdownHeadings(text, 'two')[0].id).toBe('two-heading-a');
  });

  it('omits empty outline labels while preserving visible punctuation and image alternative text', () => {
    const text = '#\n\n## ` `\n\n### [ ](https://example.com)\n\n# [^note]\n\n# !!!\n\n# ![流程图](https://example.com/image.png)\n\n## 正文\n\n[^note]: 脚注说明';
    const headings = extractMarkdownHeadings(text, 'empty');
    expect(headings.map(value => value.text)).toEqual(['!!!', '流程图', '正文']);
    expect(headings.every(value => value.text.trim().length > 0)).toBe(true);
    const html = render(text, { idPrefix: 'empty' });
    for (const heading of headings) expect(html).toContain(`id="${heading.id}"`);
    expect(html).not.toContain('image.png');
  });

  it('supports GFM lists, deletion, tables, rules, inline code and disabled task checkboxes', () => {
    const html = render('正文 **强调**，*重点* 与 ~~旧字~~、`inline`。\n\n---\n\n1. 第一条\n2. 第二条\n\n- [x] 已完成\n- [ ] 未完成\n\n| 名称 | 值 |\n| :--- | ---: |\n| 表格项 | 2 |');
    expect(html).toContain('<strong>强调</strong>');
    expect(html).toContain('<em>重点</em>');
    expect(html).toContain('<del>旧字</del>');
    expect(html).toContain('<code>inline</code>');
    expect(html).toContain('<hr/>');
    expect(html).toContain('<ol>');
    expect(html).toMatch(/<input[^>]*type="checkbox"[^>]*disabled=""/);
    expect(html).toContain('checked=""');
    expect(html).toContain('class="markdown-table-scroll" role="region" aria-label="Markdown 表格，可横向滚动" tabindex="0"');
    expect(html).toContain('<thead>');
    expect(html).toContain('<tbody>');
    expect(html).toContain('<td style="text-align:right">2</td>');
  });

  it('shows the declared code language and an accessible copy action for each block', () => {
    const html = render('```typescript\nconst 中文 = "<safe>";\n```\n\n    plain text');
    expect(html).toContain('class="markdown-code-language">typescript</span>');
    expect(html).toContain('class="markdown-code-language">纯文本</span>');
    expect(html.match(/>复制代码<\/button>/g)).toHaveLength(2);
    expect(html).toContain('aria-label="复制 typescript代码"');
    expect(html).toContain('aria-label="typescript代码，可横向滚动"');
    expect(html).toContain('&lt;safe&gt;');
    expect(html.match(/<pre tabindex="0" role="region"/g)).toHaveLength(2);
    expect(html.match(/role="status" aria-live="polite"/g)).toHaveLength(2);
  });
});

describe('Markdown links and untrusted content', () => {
  it.each(['javascript:alert(1)', 'data:text/html,a', 'vbscript:hello', 'file:///secret', '/projects', '../account', '//example.com', 'https:example.com', 'java\nscript:alert(1)', 'mailto:a\nb@example.com'])('rejects unsafe or app-relative URL %s', value => {
    expect(safeMarkdownUrl(value)).toBeUndefined();
  });

  it.each(['https://example.com/a?q=1#part', 'http://localhost:8089', 'mailto:hello@example.com', '#文档标题'])('preserves allowed URL %s', value => {
    expect(safeMarkdownUrl(value)).toBe(value);
  });

  it('renders dangerous links as text while protecting external links', () => {
    const html = render('[点击](javascript:alert%281%29) [路由](/settings) [协议相对](//example.com) [官网](https://example.com) [邮件](mailto:hello@example.com)');
    expect(html).not.toContain('javascript:');
    expect(html).not.toContain('href="/settings"');
    expect(html).not.toContain('href="//example.com"');
    expect(html).toContain('class="markdown-inert-link">点击</span>');
    expect(html).toContain('href="https://example.com" target="_blank" rel="noopener noreferrer"');
    expect(html).toContain('href="mailto:hello@example.com" target="_blank" rel="noopener noreferrer"');
  });

  it('escapes raw HTML instead of executing it, and never emits image requests', () => {
    const html = render('<script>alert(1)</script>\n\n<img src="https://secret.example/pixel" onerror="alert(1)">\n\n![场景替代文本](https://secret.example/image.png)');
    expect(html).toContain('&lt;script&gt;alert(1)&lt;/script&gt;');
    expect(html).toContain('&lt;img src=');
    expect(html).not.toContain('<script');
    expect(html).not.toContain('<img');
    expect(html).not.toContain('<link');
    expect(html).not.toContain('image.png');
    expect(html).toContain('role="img" aria-label="场景替代文本"');
    expect(html).toContain('<span>场景替代文本</span>');
  });

  it('maps encoded source fragments and repeated titles to the exact rendered heading IDs', () => {
    const text = '# 中文标题\n\n[前往](#%E4%B8%AD%E6%96%87%E6%A0%87%E9%A2%98)\n\n# 重复\n\n# 重复\n\n[第二处](#重复-1) [未知](#不存在)';
    const headings = extractMarkdownHeadings(text, 'example');
    const html = render(text, { idPrefix: 'example' });
    expect(resolveMarkdownAnchor('#%E4%B8%AD%E6%96%87%E6%A0%87%E9%A2%98', headings, 'example')).toBe(headings[0].id);
    expect(resolveMarkdownAnchor('#重复-1', headings, 'example')).toBe(headings[2].id);
    expect(html).toContain(`data-markdown-target="${headings[0].id}"`);
    expect(html).toContain(`data-markdown-target="${headings[2].id}"`);
    expect(html).toContain('type="button" role="link" class="markdown-anchor"');
    expect(html).not.toMatch(/\bhref="#/);
    expect(html).not.toContain('data-markdown-target="不存在"');
    expect(resolveMarkdownAnchor('#%invalid', headings, 'example')).toBeUndefined();
  });

  it('keeps footnote references, labels and backlinks independent across document instances', () => {
    const text = '# fn-1\n\n带脚注的原文[^1]。再次引用[^1]。\n\n[^1]: 脚注原文。';
    const html = renderToStaticMarkup(createElement('div', null, createElement(MarkdownContent, { text }), createElement(MarkdownContent, { text })));
    const ids = Array.from(html.matchAll(/\bid="([^"]+)"/g), value => value[1]);
    const refs = Array.from(html.matchAll(/data-markdown-target="([^"]+)"/g), value => value[1]);
    const descriptions = Array.from(html.matchAll(/aria-describedby="([^"]+)"/g), value => value[1]);
    expect(new Set(ids).size).toBe(ids.length);
    expect(refs.length).toBe(8);
    for (const ref of [...refs, ...descriptions]) expect(ids).toContain(ref);
    expect(html).not.toMatch(/\bhref="#/);
    expect(html.match(/data-footnote-ref=""/g)).toHaveLength(4);
    expect(html.match(/data-footnote-backref=""/g)).toHaveLength(4);
    expect(html).toContain('返回正文引用');
    expect(html).toContain('脚注原文。');
  });

  it('preserves text but makes all links inert in restricted readers, including footnotes', () => {
    const html = render('# 标题\n\n[内部](#标题) [外部](https://example.com) 与引用[^a]。\n\n[^a]: 说明', { linkMode: 'inert' });
    expect(html).not.toContain('<a ');
    expect(html).not.toContain('href=');
    expect(html).toContain('内部');
    expect(html).toContain('外部');
    expect(html).toContain('说明');
  });
});

describe('Outline / TOC unique target bind', () => {
  it('treats missing and duplicate rendered ids as not accurately locatable', () => {
    const rendered = ['doc-heading-a', 'doc-heading-b', 'doc-heading-a'];
    expect(bindOutlineAnchorId('doc-heading-b', rendered)).toEqual({ ok: true, id: 'doc-heading-b' });
    expect(bindOutlineAnchorId('doc-heading-a', rendered)).toEqual({ ok: false, reason: 'ambiguous' });
    expect(bindOutlineAnchorId('doc-heading-missing', rendered)).toEqual({ ok: false, reason: 'missing' });
    expect(bindOutlineAnchorId('', rendered)).toEqual({ ok: false, reason: 'missing' });
  });

  it('binds each extracted outline id to exactly one rendered heading id after uniquify', () => {
    const source = '# Same\n# Same\n# Other';
    const headings = extractMarkdownHeadings(source, 'toc');
    const rendered = headings.map(heading => heading.id);
    expect(new Set(rendered).size).toBe(rendered.length);
    for (const heading of headings) {
      expect(bindOutlineAnchorId(heading.id, rendered)).toEqual({ ok: true, id: heading.id });
    }
    // Cross-bind / invented id is not locatable even when titles collide.
    expect(bindOutlineAnchorId('toc-heading-same-99', rendered)).toEqual({ ok: false, reason: 'missing' });
  });

  it('DOM query refuses missing or duplicate ids under the reader root', () => {
    const elements = [
      { id: 'only-once' },
      { id: 'dup' },
      { id: 'dup' },
    ];
    const root = {
      querySelectorAll(selector: string) {
        const matched = /^\[id="(.*)"\]$/.exec(selector);
        const id = matched?.[1] ?? '';
        return elements.filter(element => element.id === id) as unknown as NodeListOf<Element>;
      },
    } as ParentNode;
    expect(queryUniqueOutlineTarget(root, 'only-once')).toEqual({ id: 'only-once' });
    expect(queryUniqueOutlineTarget(root, 'dup')).toBeUndefined();
    expect(queryUniqueOutlineTarget(root, 'absent')).toBeUndefined();
    expect(queryUniqueOutlineTarget(root, '')).toBeUndefined();
  });
});
