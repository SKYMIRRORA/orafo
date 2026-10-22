import { api, OrafoApiError, type Http } from './http';

export const SUPPORT_CATEGORIES = ['bug', 'idea', 'billing', 'other', 'business'] as const;
export type SupportCategory = (typeof SUPPORT_CATEGORIES)[number];
export const supportCategoryLabel: Record<SupportCategory, string> = { bug: '使用问题', idea: '功能建议', billing: '积分与订单', other: '其他问题', business: '合作咨询' };
export type SupportFeedbackInput = { requestId: string; category: SupportCategory; title: string; body: string; contact?: string; projectId?: string };
export type SupportFeedback = SupportFeedbackInput & { id: string; userId: string; status: 'received'; createdAt: string };
export type SupportFeedbackList = { items: SupportFeedback[]; truncated: boolean };
export type SupportContact = { email: string; businessEmail: string };
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export function validateSupportFeedback(input: SupportFeedbackInput): string {
 if (!uuid.test(input.requestId) || (input.projectId && !uuid.test(input.projectId))) return '反馈请求或工程编号无效';
 if (!SUPPORT_CATEGORIES.includes(input.category)) return '请选择反馈类型';
 if (!input.title.trim() || [...input.title.trim()].length > 120) return '请填写不超过120字的标题';
 if (!input.body.trim() || [...input.body.trim()].length > 6000) return '请填写不超过6000字的具体情况';
 if ([...(input.contact?.trim() ?? '')].length > 200) return '联系方式不能超过200字';
 if ([input.title, input.body, input.contact ?? ''].some(value => value.includes('\u0000'))) return '反馈中含无效字符';
 return '';
}

export function readSupportFeedback(value: unknown): SupportFeedback | null {
 if (!value || typeof value !== 'object') return null;
 const row = value as Record<string, unknown>;
 if (typeof row.id !== 'string' || !uuid.test(row.id) || typeof row.userId !== 'string' || !uuid.test(row.userId) || row.status !== 'received' || typeof row.createdAt !== 'string' || Number.isNaN(Date.parse(row.createdAt))) return null;
 if (typeof row.requestId !== 'string' || typeof row.category !== 'string' || typeof row.title !== 'string' || typeof row.body !== 'string' || (row.contact !== undefined && typeof row.contact !== 'string') || (row.projectId !== undefined && typeof row.projectId !== 'string')) return null;
 const item = row as SupportFeedback;
 return validateSupportFeedback(item) ? null : item;
}

function invalidResponse(): never { throw new OrafoApiError(200, { code: 'bad_response', message: '反馈回执无法识别，请用原请求编号查询' }); }
function receipt(value: unknown): SupportFeedback {
 const item = readSupportFeedback((value as { item?: unknown } | null)?.item);
 return item ?? invalidResponse();
}

export function createSupportFeedbackClient(http: Pick<Http, 'request'> = api) {
 return {
  async submit(input: SupportFeedbackInput) {
   const error = validateSupportFeedback(input);
   if (error) throw new OrafoApiError(400, { code: 'invalid_argument', message: error });
   const item = receipt(await http.request('POST', '/support/feedback', input));
   if (item.requestId.toLowerCase() !== input.requestId.toLowerCase() || item.category !== input.category || item.title !== input.title.trim() || item.body !== input.body.trim() || (item.contact ?? '') !== (input.contact?.trim() ?? '') || (item.projectId?.toLowerCase() ?? '') !== (input.projectId?.toLowerCase() ?? '')) return invalidResponse();
   return item;
  },
  async recover(requestId: string) {
   if (!uuid.test(requestId)) throw new OrafoApiError(400, { code: 'invalid_argument', message: '反馈请求编号无效' });
   const item = receipt(await http.request('GET', `/support/feedback/requests/${encodeURIComponent(requestId)}`));
   return item.requestId.toLowerCase() === requestId.toLowerCase() ? item : invalidResponse();
  },
  async list(manage = false): Promise<SupportFeedbackList> {
   const value = await http.request<SupportFeedbackList>('GET', manage ? '/support/feedback/manage' : '/support/feedback');
   if (!value || !Array.isArray(value.items) || typeof value.truncated !== 'boolean') return invalidResponse();
   const items = value.items.map(readSupportFeedback);
   if (items.some(item => !item)) return invalidResponse();
   return { items: items as SupportFeedback[], truncated: value.truncated };
  },
  async contact(): Promise<SupportContact> {
   const value = await http.request<SupportContact>('GET', '/support/contact');
   if (!value || typeof value.email !== 'string' || typeof value.businessEmail !== 'string') return invalidResponse();
   return value;
  },
 };
}

const supportClient = createSupportFeedbackClient();
export const submitFeedback = supportClient.submit;
export const recoverFeedback = supportClient.recover;
export const listMyFeedback = () => supportClient.list();
export const listWorkspaceFeedback = () => supportClient.list(true);
export const getSupportContact = supportClient.contact;
