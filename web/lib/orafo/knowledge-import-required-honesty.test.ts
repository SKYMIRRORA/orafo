import { describe, expect, it } from 'vitest';
import {
  knowledgeImportEmptyGate,
  knowledgeImportRequiredMark,
} from './knowledge-import-required-honesty';

describe('knowledgeImportEmptyGate', () => {
  it('marks title/source/dates as always empty-rejected (matches validateKnowledgeInput)', () => {
    expect(knowledgeImportEmptyGate('title')).toBe('always');
    expect(knowledgeImportEmptyGate('source')).toBe('always');
    expect(knowledgeImportEmptyGate('observedAt')).toBe('always');
    expect(knowledgeImportEmptyGate('expiresAt')).toBe('always');
  });

  it('marks summary/characters/tags as never empty-rejected by local validator', () => {
    expect(knowledgeImportEmptyGate('summary')).toBe('never');
    expect(knowledgeImportEmptyGate('characters')).toBe('never');
    expect(knowledgeImportEmptyGate('tags')).toBe('never');
  });

  it('marks mechanism/uses/pitfalls as verified-only (existing verified empty gate)', () => {
    expect(knowledgeImportEmptyGate('mechanism')).toBe('verified-only');
    expect(knowledgeImportEmptyGate('uses')).toBe('verified-only');
    expect(knowledgeImportEmptyGate('pitfalls')).toBe('verified-only');
  });
});

describe('knowledgeImportRequiredMark', () => {
  it('shows required for title/source on both candidate and verified intents', () => {
    expect(knowledgeImportRequiredMark('title', 'candidate')).toBe(true);
    expect(knowledgeImportRequiredMark('title', 'verified')).toBe(true);
    expect(knowledgeImportRequiredMark('source', 'candidate')).toBe(true);
  });

  it('hides required for summary even though the old HTML required attribute claimed otherwise', () => {
    expect(knowledgeImportRequiredMark('summary', 'candidate')).toBe(false);
    expect(knowledgeImportRequiredMark('summary', 'verified')).toBe(false);
  });

  it('shows mechanism/uses/pitfalls required only on verified intent', () => {
    expect(knowledgeImportRequiredMark('mechanism', 'candidate')).toBe(false);
    expect(knowledgeImportRequiredMark('mechanism', 'verified')).toBe(true);
    expect(knowledgeImportRequiredMark('uses', 'candidate')).toBe(false);
    expect(knowledgeImportRequiredMark('uses', 'verified')).toBe(true);
    expect(knowledgeImportRequiredMark('pitfalls', 'candidate')).toBe(false);
    expect(knowledgeImportRequiredMark('pitfalls', 'verified')).toBe(true);
  });

  it('keeps characters/tags unmarked (already optional in the form)', () => {
    expect(knowledgeImportRequiredMark('characters', 'verified')).toBe(false);
    expect(knowledgeImportRequiredMark('tags', 'candidate')).toBe(false);
  });
});
