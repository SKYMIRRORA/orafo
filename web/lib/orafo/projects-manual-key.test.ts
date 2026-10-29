import { expect, it, vi } from 'vitest';
import { api } from './http';
import { createProjectRow } from './projects';
vi.mock('./http', () => ({ api: { request: vi.fn() }, OrafoApiError: class extends Error {} }));
it('ordinary manual preparation sends the persisted original operation and principal', async () => {
  const request = { name: 'Original', kind: 'narrative', description: 'Full manual instruction' };
  const operation = { operationId: 'a14ec540-d7a6-42e7-a848-7649eb730cb9', actorId: 'actor-a', workspaceId: 'workspace-a' };
  await createProjectRow(request, operation);
  expect(api.request).toHaveBeenCalledWith('POST', '/projects', { ...request, actorId: operation.actorId, workspaceId: operation.workspaceId }, { 'Idempotency-Key': operation.operationId });
});
