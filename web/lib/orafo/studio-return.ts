/** Session return path for editor ? home/projects (H3/H4). */
export type StudioReturnView = 'home' | 'projects' | 'developer' | 'explore' | 'skills' | 'tools';

const ALLOWED = new Set<StudioReturnView>(['home', 'projects', 'developer', 'explore', 'skills', 'tools']);

function key(scopeKey: string) {
  return `orafo:editor-return:v1:${scopeKey}`;
}

export function rememberEditorReturn(scopeKey: string, from: string) {
  if (!ALLOWED.has(from as StudioReturnView)) return;
  try { sessionStorage.setItem(key(scopeKey), from); } catch { /* private mode */ }
}

export function consumeEditorReturn(scopeKey: string, fallback: StudioReturnView = 'projects'): StudioReturnView {
  try {
    const raw = sessionStorage.getItem(key(scopeKey));
    sessionStorage.removeItem(key(scopeKey));
    if (ALLOWED.has(raw as StudioReturnView)) return raw as StudioReturnView;
  } catch { /* private mode */ }
  return fallback;
}

export function peekEditorReturn(scopeKey: string): StudioReturnView | null {
  try {
    const raw = sessionStorage.getItem(key(scopeKey));
    if (ALLOWED.has(raw as StudioReturnView)) return raw as StudioReturnView;
  } catch { /* private mode */ }
  return null;
}
