import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import SkillDetail, { SkillMarkdown } from '../../components/skill-detail';
import PlatformMessages from '../../components/platform-messages';
import { skills } from '../studio';
import { compileSkillDocument, getSkillGuide, skillAuthoringRules, skillAuthoringTemplate } from './skill-content';

const reading = vi.hoisted(() => ({
  panel: 'guide' as 'guide' | 'document' | 'standard',
  state: null as unknown[] | null,
  hook: 0,
  viewers: [] as Array<{ text: string; title?: string; linkMode?: string; copyLabel?: string }>,
}));

// Seed the existing page state for server rendering; no effects, requests, or
// public test-only page props are needed to inspect the real reading branches.
vi.mock('react', async importOriginal => {
  const react = await importOriginal<typeof import('react')>();
  return {
    ...react,
    useState: (initial: unknown) => {
      const index = reading.hook++;
      const seeded = reading.state && index < reading.state.length ? reading.state[index] : initial;
      return react.useState(initial === 'guide' ? reading.panel : seeded);
    },
  };
});

vi.mock('../../components/markdown-viewer', async importOriginal => {
  const actual = await importOriginal<typeof import('../../components/markdown-viewer')>();
  return {
    ...actual,
    MarkdownViewer: (props: Parameters<typeof actual.MarkdownViewer>[0]) => {
      reading.viewers.push(props);
      return createElement(actual.MarkdownViewer, props);
    },
  };
});

const skill = skills.find(item => item.id === 'hit-writer')!;
function renderSkill() {
  const onUse = vi.fn();
  const html = renderToStaticMarkup(createElement(SkillDetail, {
    skill, related: [], starred: false, onBack: vi.fn(), onStar: vi.fn(), onOpen: vi.fn(), onUse,
  }));
  return { html, onUse };
}

function expectClosedSkillUseEntry(html: string) {
  expect(html).toContain('>使用此 Skill</button>');
  expect(html).toContain('aria-haspopup="dialog"');
  expect(html).toContain('aria-expanded="false"');
  expect(html).not.toContain('role="dialog"');
  // The 600-character field and creation notice now live in a closed Radix
  // portal. Their absence from default SSR does not remove the requirement:
  // the real use dialog, its limit and manual creation need browser checks.
  expect(html).not.toContain('id="skill-idea"');
}

beforeEach(() => {
  reading.panel = 'guide';
  reading.state = null;
  reading.hook = 0;
  reading.viewers.length = 0;
});

describe('Markdown reading in existing pages', () => {
  it('keeps the Skill guide and closed explicit-use entry without starting creation', () => {
    const { html, onUse } = renderSkill();
    expectClosedSkillUseEntry(html);
    for (const boundary of getSkillGuide(skill).boundaries) expect(html).toContain(boundary);
    expect(html).toContain('文字示意 · 未运行生成');
    expect(reading.viewers).toHaveLength(0);
    expect(onUse).not.toHaveBeenCalled();
  });

  it('passes the complete canonical Skill document to one inert viewer', () => {
    reading.panel = 'document';
    const { html, onUse } = renderSkill();
    expect(reading.viewers).toEqual([{
      text: compileSkillDocument(skill), title: '创作指令', linkMode: 'inert', copyLabel: '复制指令',
    }]);
    expect(html).toContain('需要什么输入');
    expect(html).toContain('怎样检查');
    expect(html).toContain('创建项目时带入这一份文字，再加上你的要求。');
    expectClosedSkillUseEntry(html);
    expect(html).not.toContain('skill-document-toolbar');
    expect(html).not.toContain('skill-raw');
    expect(onUse).not.toHaveBeenCalled();
  });

  it('passes the unchanged authoring template to one inert viewer and keeps the rules', () => {
    reading.panel = 'standard';
    const { html } = renderSkill();
    expect(reading.viewers).toEqual([{
      text: skillAuthoringTemplate, title: '创作模板', linkMode: 'inert', copyLabel: '复制模板',
    }]);
    for (const rule of skillAuthoringRules) expect(html).toContain(rule.title);
    expect(html).toContain('自定义技能保存、文件导入和发布入口尚未接入此页。');
    expect(html).toContain('缺料处理');
  });

  it('keeps the legacy SkillMarkdown export inert through the shared renderer', () => {
    const html = renderToStaticMarkup(createElement(SkillMarkdown, {
      text: '## 阅读\n\n[官方资料](https://example.com/docs)\n\n<img src="https://example.com/pixel" onerror="alert(1)">',
    }));
    expect(html).toContain('官方资料');
    expect(html).toContain('&lt;img');
    expect(html).not.toContain('<a ');
    expect(html).not.toContain('<img');
  });

  it('renders the selected platform message as safe Markdown without viewer chrome', () => {
    const item = {
      id: '3f66f608-4638-4c20-884e-470713a734d2', kind: 'notice', title: '平台公告', summary: '正文阅读验证',
      body: '## 公告正文\n\n**新功能** [使用说明](https://example.com/docs) [危险链接](javascript:alert%281%29)\n\n| 功能 | 状态 |\n| --- | --- |\n| Markdown | 可阅读 |',
      modelId: '', action: 'none', pinned: false, publishedAt: '2026-10-20T09:00:00Z', read: false, revision: 1,
    };
    reading.state = ['inbox', 'unread', [item], [], false, 'ready', item.id, null, '', false];
    const html = renderToStaticMarkup(createElement(PlatformMessages, { owner: false, onOpen: vi.fn() }));
    expect(html).toContain('platform-message-body');
    expect(html).toContain('公告正文');
    expect(html).toContain('<strong>新功能</strong>');
    expect(html).toContain('<table>');
    expect(html).toContain('href="https://example.com/docs"');
    expect(html).not.toContain('href="javascript:');
    expect(reading.viewers).toHaveLength(0);
  });

  it('explains Markdown at the original message editor while keeping the body limit', () => {
    reading.state = ['inbox', 'unread', [], [], false, 'ready', null, {
      revision: 1, status: 'draft', draft: {
        kind: 'notice', title: '', summary: '', body: '## 公告', modelId: '', action: 'none', pinned: false,
        startsAt: '', endsAt: '', publish: false,
      },
    }, '', false];
    const html = renderToStaticMarkup(createElement(PlatformMessages, { owner: true, onOpen: vi.fn() }));
    expect(html).toContain('支持 Markdown 标题、列表、表格和链接。');
    expect(html).toContain('aria-describedby="platform-message-markdown-hint"');
    expect(html).toMatch(/maxlength="4000"/i);
    expect(html).toContain('## 公告');
  });
});
