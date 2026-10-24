import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import catalog from '../../../docs/help/catalog.json';
import { helpTopicForView, helpTopics } from './help-context';
import { extractMarkdownHeadings } from './markdown';

describe('actual function help targets', () => {
  it.each(Object.entries(helpTopics))('%s names one real article section', (_id, topic) => {
    expect(topic.label.trim()).not.toBe('');
    const article = catalog.find(item => item.id === topic.article);
    expect(article, `Missing article ${topic.article}`).toBeDefined();
    const body = readFileSync(new URL(`../../../docs/help/${article!.file}`, import.meta.url), 'utf8').replace(/^#\s+[^\n]+\r?\n/, '');
    const matches = extractMarkdownHeadings(body, `help-${topic.article}`).filter(heading => heading.text === topic.heading);
    expect(matches, `Missing or ambiguous section ${topic.article}: ${topic.heading}`).toHaveLength(1);
    expect(matches[0].depth).toBeGreaterThanOrEqual(2);
    expect(matches[0].depth).toBeLessThanOrEqual(3);
  });

  it.each([
    ['home', '', 'home'], ['editor', '', 'canvas'], ['projects', '', 'projects'],
    ['explore', 'mine', 'assets'], ['explore', 'all', 'examples'],
    ['knowledge', '', 'knowledge'], ['skills', '', 'skills'], ['skill', '', 'skill-detail'],
    ['tools', '', 'tools'], ['director', '', 'director'], ['messages', '', 'messages'], ['developer', '', 'developer'],
  ])('maps the actual %s view and %s filter to %s', (view, filter, expected) => {
    const topic = helpTopicForView(view, filter);
    expect(topic).toBe(expected);
    expect(Object.hasOwn(helpTopics, topic)).toBe(true);
  });

  it('uses the public home topic for unknown or route-like values', () => {
    for (const view of ['', '__proto__', 'constructor', 'settings', 'editor/private-id', '#tools', 'https://example.test', 'tools?project=private']) {
      expect(helpTopicForView(view, 'mine')).toBe('home');
    }
    for (const filter of ['', 'Mine', 'mine/private', '__proto__']) expect(helpTopicForView('explore', filter)).toBe('examples');
  });

  it('uses the system-agent chapter only for the actual developer agent tool', () => {
    expect(helpTopicForView('developer', '', 'agents')).toBe('developer-agents');
    for (const tool of ['transfers', 'council', 'creative-team', 'console', '#agents', 'agents/private']) {
      expect(helpTopicForView('developer', '', tool)).toBe('developer');
    }
    expect(helpTopicForView('home', '', 'agents')).toBe('home');
  });
});
