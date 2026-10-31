import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import SkillDetail, { SkillMarkdown } from '../../components/skill-detail';
import PlatformMessages from '../../components/platform-messages';
import { skills } from '../studio';
import { compileSkillDocument, getSkillGuide, skillAuthoringRules, skillAuthoringTemplate } from './skill-content';
import { activateSessionScope, clearSessionScope, getSessionScope, sessionIdentity } from './session-scope';
import { messagePageScope } from './messages';
import { api } from './http';
import type { Session } from './types';

const reading = vi.hoisted(() => ({
  panel: 'guide' as 'guide' | 'document' | 'standard',
  state: null as unknown[] | null,
  hook: 0,
  loadedPageKey: '',
  seedLoadedPage: false,
  viewers: [] as Array<{ text: string; title?: string; linkMode?: string; copyLabel?: string }>,
}));

// Seed the existing page state for server rendering; no effects, requests, or
// public test-only page props are needed to inspect the real reading branches.
vi.mock('react', async importOriginal => {
  const react = await importOriginal<typeof import('react')>();
  return {
    ...react,
    useRef: (initial: unknown) => {
      if (reading.seedLoadedPage && initial && typeof initial === 'object' && 'inbox' in initial && 'sent' in initial && initial.inbox === '' && initial.sent === '') {
        reading.seedLoadedPage = false;
        // The original SSR fixture represents an already-read page. Seed its
        // actual identity/query receipt, never disable the production guard.
        return react.useRef({ inbox: reading.loadedPageKey, sent: reading.loadedPageKey });
      }
      return react.useRef(initial);
    },
    useState: (initial: unknown) => {
      const index = reading.hook++;
      const seeded = reading.state && index < reading.state.length ? reading.state[index] : initial;
      if (reading.state && index < reading.state.length && typeof initial === 'function') {
        const original = initial();
        // Preserve the real compose identity frame while supplying only the
        // original page content inspected by these Markdown rendering checks.
        if (original && typeof original === 'object' && 'frame' in original && 'value' in original) return react.useState({ ...original, value: seeded });
      }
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
function renderSkill(item = skill) {
  const onUse = vi.fn();
  const html = renderToStaticMarkup(createElement(SkillDetail, {
    skill: item, related: [], starred: false, onBack: vi.fn(), onStar: vi.fn(), onOpen: vi.fn(), onUse,
  }));
  return { html, onUse };
}

function expectClosedSkillUseEntry(html: string) {
  expect(html).toContain('>使用此提示词模板</button>');
  expect(html).toContain('提示词模板 · 使用后注入创作提示，不是独立工具后端');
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
  reading.loadedPageKey = '';
  reading.seedLoadedPage = false;
  reading.viewers.length = 0;
});
afterEach(() => { clearSessionScope(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

function activeMessagePage() {
  const session: Session = { role: 'owner', developer: false, user: { id: 'fa417fb5-0d37-482d-851f-991adbf98511', name: 'Markdown fixture', role: 'owner' }, workspace: { id: 'be5a394e-780c-4c2a-b8c1-c96ddf2b9459', name: 'Isolated Markdown', role: 'owner' }, csrfToken: 'synthetic-markdown-only' };
  vi.stubGlobal('location', new URL('http://markdown-fixture.invalid'));
  activateSessionScope(session);
  const scope = getSessionScope(), namespace = sessionIdentity(session);
  reading.loadedPageKey = `${namespace}:${scope.generation}:${scope.phase}` + JSON.stringify(messagePageScope({ kind: 'all', read: 'unread' }));
  reading.seedLoadedPage = true;
  // Server rendering performs no effects or HTTP. Live scoped pagination is
  // verified separately; these assertions exercise the real Markdown branch.
  const request = vi.spyOn(api, 'request');
  return { namespace, request };
}

describe('Markdown reading in existing pages', () => {
  it('shows every story direction and its full static premise together before use', () => {
    const { html, onUse } = renderSkill();
    for (const text of ['应聘遇到昔日下属', '培训班同学争一个岗位', '家人以为他仍在上班', '重回学徒岗位', '与旧同事创业', '一张面试桌', '只有一个名额', '过去那套压人的管理方式']) expect(html).toContain(text);
    expect(html).toContain('选择前不写剧本。');
    expect(html).toContain('文字示意 · 未运行生成');
    expect(html).toContain('data-example="true"');
    expect(html).toContain('data-sample-kind="static"');
    expect(onUse).not.toHaveBeenCalled();
  });

  it('keeps sequential scenes in order and presents all nine storyboard frames', () => {
    const story = renderSkill(skills.find(item => item.id === 'story-short')!).html;
    expect(story.indexOf('SC01')).toBeLessThan(story.indexOf('SC02'));
    expect(story.indexOf('SC02')).toBeLessThan(story.indexOf('SC03'));
    expect(story).toContain('尚无画面文件');
    const grid = renderSkill(skills.find(item => item.id === 'grid')!).html;
    for (const text of ['找门牌', '信封受潮', '敲错门', '门内停顿', '旧照片', '认出笔迹', '递信', '收信人落泪', '快递员离开']) expect(grid).toContain(text);
    expect(grid).toContain('建议保留 01/03/05/07/09');
    expect(grid).toContain('照片的因果仍需交代');
  });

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
      className: 'markdown-embedded', text: compileSkillDocument(skill), title: '创作指令', linkMode: 'inert', copyLabel: '复制指令',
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
      className: 'markdown-embedded', text: skillAuthoringTemplate, title: '创作模板', linkMode: 'inert', copyLabel: '复制模板',
    }]);
    for (const rule of skillAuthoringRules) expect(html).toContain(rule.title);
    expect(html).toContain('保存到当前账号和工作室的私有技能');
    expect(html).toContain('打开私有技能');
    expect(html).toContain('导入或打开不会开始生成');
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
    const fixture = activeMessagePage();
    const item = {
      id: '3f66f608-4638-4c20-884e-470713a734d2', kind: 'notice', title: '平台公告', summary: '正文阅读验证',
      body: '## 公告正文\n\n**新功能** [使用说明](https://example.com/docs) [危险链接](javascript:alert%281%29)\n\n| 功能 | 状态 |\n| --- | --- |\n| Markdown | 可阅读 |',
      modelId: '', replacementModelId: '', subject: 'studio', action: 'none', pinned: false, publishedAt: '2026-10-20T09:00:00Z', read: false, revision: 1,
    };
    // PlatformMessages stores the reader count before its truncation flag.
    reading.state = ['inbox', 'unread', [item], [], 0, false, 'ready', item.id, null, '', false];
    const html = renderToStaticMarkup(createElement(PlatformMessages, { owner: false, namespace: fixture.namespace, onOpen: vi.fn() }));
    expect(html).toContain('platform-message-body');
    expect(html).toContain('公告正文');
    expect(html).toContain('<strong>新功能</strong>');
    expect(html).toContain('<table>');
    expect(html).toContain('href="https://example.com/docs"');
    expect(html).not.toContain('href="javascript:');
    expect(reading.viewers).toHaveLength(0);
    expect(fixture.request).not.toHaveBeenCalled();
  });

  it('explains Markdown at the original message editor while keeping the body limit', () => {
    const fixture = activeMessagePage();
    reading.state = ['inbox', 'unread', [], [], 0, false, 'ready', null, {
      revision: 1, status: 'draft', draft: {
        kind: 'notice', title: '', summary: '', body: '## 公告', modelId: '', replacementModelId: '', subject: 'studio', action: 'none', pinned: false,
        startsAt: '', endsAt: '', publish: false,
      },
    }, '', false];
    const html = renderToStaticMarkup(createElement(PlatformMessages, { owner: true, namespace: fixture.namespace, onOpen: vi.fn() }));
    expect(html).toContain('支持 Markdown 标题、列表、表格和链接。');
    expect(html).toContain('aria-describedby="platform-message-markdown-hint"');
    expect(html).toMatch(/maxlength="4000"/i);
    expect(html).toContain('## 公告');
    expect(fixture.request).not.toHaveBeenCalled();
  });
});
