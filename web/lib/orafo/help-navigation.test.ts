import { describe, expect, it } from 'vitest';
import { helpSearchExcerpt, resolveHelpUrl, searchHelp, suggestedHelpId } from './help-navigation';

describe('help navigation', () => {
  it('shows entry labels in search excerpts without implementation fragments', () => {
    const article = { summary: '素材', body: '去 [打开素材](#orafo-open/nav.assets)，先选当前工程。' };
    expect(helpSearchExcerpt(article, '素材')).toContain('打开素材');
    expect(helpSearchExcerpt(article, '素材')).not.toContain('orafo-open');
  });
  it('shows the actual matching body context without duplicating a full article', () => {
    const article = { summary: '导入工程', body: '# 工程\n\n' + '前面的说明。'.repeat(50) + '\n当前入口支持 1 GB 的完整工程 ZIP。\n' + '后面的说明。'.repeat(50) };
    expect(helpSearchExcerpt(article, '1 GB')).toContain('1 GB');
    expect(helpSearchExcerpt(article, '1 GB').length).toBeLessThan(150);
    expect(helpSearchExcerpt(article, '')).toBe(article.summary);
    expect(helpSearchExcerpt(article, '不存在')).toBe(article.summary);
  });
  it('only opens configured HTTPS links without credentials or secret query parameters', () => {
    for (const input of ['', null, '/guessed-link', 'javascript:alert(1)', 'http://docs.example.test', 'https://user:password@docs.example.test', 'https://docs.example.test?access_token=private', 'https://docs.example.test?apiKey=private', ' https://docs.example.test', 'https://docs.example.test?auth=private', 'https://docs.example.test?session=private', 'https://docs.example.test?access-key=private']) expect(resolveHelpUrl(input)).toBeNull();
    expect(resolveHelpUrl('https://docs.example.test/read/42#save')).toBe('https://docs.example.test/read/42#save');
  });
  it('searches full text and synonyms together with the selected category', () => {
    const items = [{ title: '保存工程', summary: '完整回开', keywords: ['ZIP'], body: '导入之后保留素材', category: '工程' }, { title: '导入', summary: '上传', keywords: [], body: '图片', category: '素材' }];
    expect(searchHelp(items, 'zip 素材')).toEqual([items[0]]);
    expect(searchHelp(items, '导入', '素材')).toEqual([items[1]]);
    expect(searchHelp(items, '不存在')).toEqual([]);
    expect(searchHelp(items, '  ')).toEqual(items);
  });
  it('suggests help for the current workflow without navigating away', () => {
    expect(suggestedHelpId('editor')).toBe('canvas');
    expect(suggestedHelpId('projects')).toBe('projects-and-reopen');
    expect(suggestedHelpId('assets')).toBe('assets-and-references');
    expect(suggestedHelpId('skills')).toBe('scripts-and-skills');
    expect(suggestedHelpId('director')).toBe('director-3d');
    expect(suggestedHelpId('tools')).toBe('tools-and-plugins');
    expect(suggestedHelpId('knowledge')).toBe('knowledge-and-inspiration');
    expect(suggestedHelpId('messages')).toBe('messages-and-notifications');
    expect(suggestedHelpId('home')).toBe('getting-started');
  });
});
