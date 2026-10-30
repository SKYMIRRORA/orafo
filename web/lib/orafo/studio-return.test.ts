import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { consumeEditorReturn, peekEditorReturn, rememberEditorReturn } from './studio-return';

const SCOPE = 'test-workspace:test-user';
const store = new Map<string, string>();

beforeEach(() => {
  store.clear();
  vi.stubGlobal('sessionStorage', {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => { store.set(key, value); },
    removeItem: (key: string) => { store.delete(key); },
    clear: () => store.clear(),
    key: () => null,
    get length() { return store.size; },
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('studio-return (H3/SS3 cheap smoke)', () => {
  it('remembers and consumes an allowed return view once', () => {
    rememberEditorReturn(SCOPE, 'skills');
    expect(peekEditorReturn(SCOPE)).toBe('skills');
    expect(consumeEditorReturn(SCOPE, 'projects')).toBe('skills');
    expect(peekEditorReturn(SCOPE)).toBeNull();
    expect(consumeEditorReturn(SCOPE, 'projects')).toBe('projects');
  });

  it('ignores unknown return views', () => {
    rememberEditorReturn(SCOPE, 'not-a-view');
    expect(peekEditorReturn(SCOPE)).toBeNull();
    expect(consumeEditorReturn(SCOPE, 'home')).toBe('home');
  });
});
