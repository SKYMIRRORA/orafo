import catalog from '../../../docs/help/catalog.json';

export interface HelpArticle {
  id: string;
  title: string;
  category: string;
  summary: string;
  keywords: string[];
  body: string;
  related: string[];
}

// The same Markdown files are rendered in the app and exported to Apifox.
const bodies = import.meta.glob<string>('../../../docs/help/articles/*.md', {
  query: '?raw',
  import: 'default',
  eager: true,
});

export const helpArticles: HelpArticle[] = catalog.map(({ file, ...article }) => {
  const body = bodies[`../../../docs/help/${file}`];
  if (!body) throw new Error(`Missing help content: ${article.id}`);
  return { ...article, body };
});

export const helpCategories: string[] = [...new Set(helpArticles.map(article => article.category))];
