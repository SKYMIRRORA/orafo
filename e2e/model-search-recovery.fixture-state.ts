import type { Session } from '../web/lib/orafo/types';
import type { ModelMetadataSave } from '../web/lib/orafo/model-management';

export const session: Session = {
  user: { id: '20000000-0000-4000-8000-000000000002', name: '隔离核验', role: 'owner' },
  workspace: { id: '20000000-0000-4000-8000-000000000001', name: '隔离工作室', role: 'owner' },
  role: 'owner', developer: true, csrfToken: 'fixture-only',
};
export const useSession = () => ({ session, refreshDeveloperAccess: async () => true });
export const pending: ModelMetadataSave = {
  commandId: 'd694399e-a0e2-49a9-978f-f73c6ad040fa', expectedRevision: 3, statusOnly: false,
  metadata: { id: 'fixture-model', revision: 3, modality: 'image', name: '隔离模型', summary: '已有说明', tags: '人物', status: 1, vendor: 'fixture', endpoint: '', upstream: '' },
};
export const calls: { method: string; path: string }[] = [];
let row = { ...pending.metadata, ready: true, syncOfficial: true, missing: false, endpoints: ['image.generate'], patterns: ['fixture-model'], boundChannels: [], nameRule: 0, recordedOn: '2026-10-28', wait: '' };

/** Only the actual component's explicit reads and one reviewed save are simulated. */
export const api = { request: async (method: string, path: string, body?: ModelMetadataSave) => {
  calls.push({ method, path });
  if (method === 'GET' && path === '/developer/models/channel-keys') return { slots:[{ id:'text-primary',channel:'text',label:'文字主钥匙',envVar:'ORAFO_TEXT_API_KEY',side:'primary',vendor:'minimax',prefixHint:'sk-api-',configured:true,mask:'sk-api-••••0001' }] };
  if (method === 'GET' && path === '/developer/models/channels/text/transport-check') return {channel:'text',status:'reachable',message:'网络连接正常。未发送钥匙或模型请求；鉴权、报价和实际生成仍需分别核对。',verification:'transport_only_no_provider_request',checkedAt:'2026-10-29T07:00:00Z'};
  if (method === 'GET' && path === '/developer/models') return { desk: { vendors: [{ id: 'fixture', name: '隔离供应商', count: 1 }], models: [row], missing: [] }, missingMetadata: [] };
  if (method === 'POST' && path === '/developer/models' && body?.metadata.id === row.id && body.expectedRevision === row.revision) {
    row = { ...row, ...body.metadata, revision: row.revision + 1 };
    return { ...body.metadata, revision: row.revision };
  }
  throw new Error('Unexpected isolated model management operation.');
} };
