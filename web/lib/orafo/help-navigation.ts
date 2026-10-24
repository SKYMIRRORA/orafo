export { resolveHelpUrl } from './help-url.mjs';

export function helpSearchExcerpt(article: { summary: string; body: string }, query: string): string {
  const firstWord = query.trim().toLowerCase().split(/\s+/)[0];
  if (!firstWord) return article.summary;
  const plain = article.body.replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1').replace(/^#+\s+/gm, '').replace(/[*`>]/g, '').replace(/\s+/g, ' ').trim();
  const index = plain.toLowerCase().indexOf(firstWord);
  if (index < 0) return article.summary;
  const start = Math.max(0, index - 36);
  const end = Math.min(plain.length, index + 100);
  return `${start ? '…' : ''}${plain.slice(start, end)}${end < plain.length ? '…' : ''}`;
}

export function searchHelp<T extends { title: string; summary: string; keywords: string[]; body: string; category: string }>(articles: T[], query: string, category = ''): T[] {
  const words = query.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean);
  return articles.filter(article => (!category || article.category === category) && words.every(word =>
    `${article.title} ${article.summary} ${article.keywords.join(' ')} ${article.body}`.toLocaleLowerCase().includes(word)));
}

export function suggestedHelpId(context: string): string {
  if (context === 'editor') return 'canvas';
  if (context === 'director') return 'director-3d';
  if (context === 'projects') return 'projects-and-reopen';
  if (context === 'assets') return 'assets-and-references';
  if (context === 'skills' || context === 'skill') return 'scripts-and-skills';
  if (context === 'explore' || context === 'knowledge') return 'knowledge-and-inspiration';
  if (context === 'tools') return 'tools-and-plugins';
  if (context === 'messages') return 'messages-and-notifications';
  if (context === 'developer') return 'account-and-billing';
  return 'getting-started';
}
