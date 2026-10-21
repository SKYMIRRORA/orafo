import type { Root, RootContent } from 'mdast';
import remarkGfm from 'remark-gfm';
import remarkParse from 'remark-parse';
import { unified } from 'unified';

export interface MarkdownHeading {
  id: string;
  text: string;
  depth: number;
  line: number;
}

// Both the reader and its outline use CommonMark with the same GFM extensions.
const parser = unified().use(remarkParse).use(remarkGfm);

export function normalizeMarkdownIdPrefix(value: string): string {
  return value.replace(/[^\p{L}\p{N}_-]/gu, '-') || 'markdown';
}

function inlineText(node: RootContent | { type: string; value?: string; alt?: string | null; children?: unknown[] }): string {
  if (node.type === 'image' || node.type === 'imageReference') return 'alt' in node ? node.alt || '' : '';
  if ('value' in node && typeof node.value === 'string') return node.value;
  if (node.type === 'break') return ' ';
  if ('children' in node && Array.isArray(node.children)) {
    return node.children.map(child => inlineText(child as RootContent)).join('');
  }
  return '';
}

function sourceSlug(text: string): string {
  return text.trim().toLowerCase().replace(/[^\p{L}\p{N}_\s-]/gu, '').replace(/\s+/g, '-') || 'section';
}

/** Root headings form the document outline; quoted/listed examples do not. */
export function extractMarkdownHeadings(text: string, idPrefix = 'markdown'): MarkdownHeading[] {
  const tree = parser.parse(text) as Root;
  const prefix = normalizeMarkdownIdPrefix(idPrefix);
  const used = new Set<string>();
  return tree.children.flatMap(node => {
    if (node.type !== 'heading') return [];
    const label = inlineText(node).trim();
    if (!label) return [];
    const base = sourceSlug(label);
    let slug = base;
    let duplicate = 0;
    while (used.has(slug)) slug = `${base}-${++duplicate}`;
    used.add(slug);
    return [{ id: `${prefix}-heading-${slug}`, text: label, depth: node.depth, line: node.position?.start.line || 1 }];
  });
}

/** Deliberately excludes relative application routes and non-web protocols. */
export function safeMarkdownUrl(value: string | undefined): string | undefined {
  if (!value) return undefined;
  const url = value.trim();
  if (!url || /[\u0000-\u0020\u007f-\u009f]/u.test(url)) return undefined;
  if (url.startsWith('#')) return url;
  if (/^mailto:.+/i.test(url)) return url;
  if (!/^https?:\/\//i.test(url)) return undefined;
  try {
    const parsed = new URL(url);
    return parsed.hostname && (parsed.protocol === 'http:' || parsed.protocol === 'https:') ? url : undefined;
  } catch {
    return undefined;
  }
}

/** Resolves source #slugs and generated footnotes without changing app routing. */
export function resolveMarkdownAnchor(href: string, headings: readonly MarkdownHeading[], idPrefix: string): string | undefined {
  if (!href.startsWith('#') || href.length === 1) return undefined;
  const prefix = normalizeMarkdownIdPrefix(idPrefix);
  const raw = href.slice(1);
  if (raw.startsWith(`${prefix}-footnote-fn-`) || raw.startsWith(`${prefix}-footnote-fnref-`)) return raw;
  let fragment: string;
  try { fragment = decodeURIComponent(raw); } catch { return undefined; }
  const heading = headings.find(value => value.id === fragment || value.id.slice(`${prefix}-heading-`.length) === fragment);
  if (heading) return heading.id;
  return /^fn(?:ref)?-.+/.test(raw) ? `${prefix}-footnote-${raw}` : undefined;
}
