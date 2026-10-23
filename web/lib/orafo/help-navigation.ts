export { resolveHelpUrl } from './help-url.mjs';

export function searchHelp<T extends { title: string; summary: string; keywords: string[]; body: string; category: string }>(articles: T[], query: string, category = ''): T[] {
  const words = query.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean);
  return articles.filter(article => (!category || article.category === category) && words.every(word =>
    `${article.title} ${article.summary} ${article.keywords.join(' ')} ${article.body}`.toLocaleLowerCase().includes(word)));
}

export function suggestedHelpId(context: string): string {
  if (context === 'editor' || context === 'director') return 'canvas';
  if (context === 'projects') return 'projects-and-reopen';
  if (context === 'skills' || context === 'skill') return 'scripts-and-skills';
  if (context === 'explore' || context === 'knowledge') return 'assets-and-references';
  if (context === 'messages') return 'history-and-sharing';
  return 'getting-started';
}
