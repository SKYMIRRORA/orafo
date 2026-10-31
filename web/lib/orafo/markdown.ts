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

/** TOC / outline bind result: only a unique real rendered id is accurately locatable. */
export type OutlineAnchorBind =
  | { ok: true; id: string }
  | { ok: false; reason: 'missing' | 'ambiguous' };

/**
 * Bind a directory/outline item to its associated rendered heading id.
 * Missing, cross-listed, or duplicate target ids are not accurately locatable
 * (duplicate heading *text* alone is not a defect when ids stay unique).
 */
export function bindOutlineAnchorId(itemId: string, renderedHeadingIds: readonly string[]): OutlineAnchorBind {
  if (!itemId) return { ok: false, reason: 'missing' };
  let count = 0;
  for (const id of renderedHeadingIds) {
    if (id === itemId) count += 1;
    if (count > 1) return { ok: false, reason: 'ambiguous' };
  }
  if (count === 0) return { ok: false, reason: 'missing' };
  return { ok: true, id: itemId };
}

function escapeOutlineIdSelector(itemId: string): string {
  if (typeof CSS !== 'undefined' && typeof CSS.escape === 'function') return CSS.escape(itemId);
  return itemId.replace(/\\/g, '\\\\').replace(/"/g, '\\"');
}

/** DOM-side unique target under a reader root; missing or duplicate id → not locatable. */
export function queryUniqueOutlineTarget(root: ParentNode, itemId: string): HTMLElement | undefined {
  if (!itemId || typeof root.querySelectorAll !== 'function') return undefined;
  const matches = root.querySelectorAll(`[id="${escapeOutlineIdSelector(itemId)}"]`);
  if (matches.length !== 1) return undefined;
  return matches[0] as HTMLElement;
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
