import { useRef, type ReactNode } from 'react';
import { useDraftPosition } from '@/lib/orafo/use-draft-position';
import type { EditorDraftScope } from '@/lib/orafo/editor-draft';

export function DraftPositionBoundary({ scope, enabled = true, children }: { scope: EditorDraftScope; enabled?: boolean; children: ReactNode }) {
  const root = useRef<HTMLDivElement>(null);
  const error = useDraftPosition(scope, root, enabled);
  return <div ref={root} style={{ display: 'contents' }} data-draft-position-scope="">{children}{error && <p role="alert">{error}</p>}</div>;
}
