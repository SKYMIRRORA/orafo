import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import KnowledgeLibrary from '@/components/knowledge-library';

describe('knowledge page initial render', () => {
 it('renders the empty story form safely and waits for an explicit creation click', () => {
  let created = false;
  const html = renderToStaticMarkup(createElement(KnowledgeLibrary, { namespace: 'test-workspace:test-user', onCreate: async () => { created = true; } }));
  expect(created).toBe(false);
  expect(html).toContain('热梗知识库');
  expect(html).toContain('常青创作机制');
  expect(html).toContain('不代表热度或完播率');
  expect(html).toContain('开局已在麻烦里');
  expect(html).toContain('写下故事想法后');
  expect(html).toContain('aria-label="知识库视觉风格"');
  expect(html).toContain('aria-label="知识库画面比例"');
  expect(html).toContain('<option value="电影写实" selected="">');
  expect(html).toContain('<option value="9:16" selected="">');
  expect(html).toContain('disabled="">用这些灵感编写短剧');
  expect(html).not.toContain('今日最新');
 });
});
