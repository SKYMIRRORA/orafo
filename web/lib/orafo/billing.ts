import { api } from './http';
export type BillingPlan = { id: string; name: string; credits: number; monthFen: number; yearFen: number };
export type BillingOrder = { id: string; kind: 'subscription'|'topup'; tier: string; cycle: string; credits: number; amountFen: number; status: 'pending'|'paid'|'cancelled'; createdAt: string };
export type MembershipCapacity = {
 tier: string; name: string;
 generationConcurrent: number; generationPer10Min: number;
 dictationConcurrent: number; dictationPer10Min: number;
 transcriptionConcurrent: number; transcriptionPer10Min: number;
 storageBytes: number; storageBytesEffective: number;
 members: number; editors: number; tokens: number; tokenWrite: boolean; inspectConcurrent: number;
};
export type CapacityUsage = MembershipCapacity & {
 memberCount: number; editorCount: number; pendingInvites: number; tokenCount: number;
 storageUsedBytes: number; storageReservedBytes: number; inspectInFlight: number; generationInFlight: number; generationInFlightSlots: string[];
};
export type BillingAccount = { plans: BillingPlan[]; paymentReady: boolean; checkoutBase?: string; balance: number; subscriptionCredits: number; topupCredits: number; allowanceCredits?: number; subscription: null|{source?: 'purchase'|'developer';tier: string;cycle: 'month'|'year';monthlyCredits: number;startsAt: string;endsAt: string}; orders: BillingOrder[]; capacity?: CapacityUsage; capacities?: MembershipCapacity[]; unsubscribedCapacity?: MembershipCapacity };
export function formatStorage(bytes: number) {
 if (!Number.isFinite(bytes) || bytes < 0) return '—';
 const gib = bytes / (1024 * 1024 * 1024);
 if (gib >= 1) {
  const rounded = Math.round(gib * 10) / 10;
  return `${Number.isInteger(rounded) ? rounded.toFixed(0) : rounded.toFixed(1)} GiB`;
 }
 return `${Math.round(bytes / (1024 * 1024))} MiB`;
}
export const getBilling = () => api.request<BillingAccount>('GET','/billing');
export const buyBilling = (input: {requestKey:string;kind:'subscription'|'topup';tier?:string;cycle?:string;credits?:number}) => api.request<{id:string;checkoutUrl:string}>('POST','/billing/orders',input);
export const cancelBilling = (id:string) => api.request('POST',`/billing/orders/${id}/cancel`);
export const formatCredits = (n:number) => n.toLocaleString('zh-CN');
export const formatMoney = (fen:number) => (fen/100).toLocaleString('zh-CN',{maximumFractionDigits:2});
export function topupPrice(credits:number, cycle?:string) { return credits*(cycle==='year'?105:cycle==='month'?110:120)/1000; }
export function checkoutFor(base:string|undefined,id:string) { if(!base)return undefined;try{const url=new URL(base);if(url.protocol!=='https:')return undefined;url.searchParams.set('order_id',id);return url.toString()}catch{return undefined} }

export async function listBillingOrders(options:{before?:string;q?:string;status?:string;from?:string;to?:string}={}){const params=new URLSearchParams();for(const[key,value]of Object.entries(options))if(value)params.set(key,value);const result=await api.request<{items:BillingOrder[];nextCursor:string}>('GET','/billing/orders'+(params.size?'?'+params.toString():''));const id=/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;if(!Array.isArray(result.items)||result.items.length>50||typeof result.nextCursor!=='string'||result.nextCursor!==''&&!id.test(result.nextCursor)||result.items.some(row=>!id.test(row.id)||!['subscription','topup'].includes(row.kind)||!['pending','paid','cancelled'].includes(row.status)||!Number.isSafeInteger(row.credits)||row.credits<1||!Number.isSafeInteger(row.amountFen)||row.amountFen<1||!Number.isFinite(Date.parse(row.createdAt)))||new Set(result.items.map(row=>row.id)).size!==result.items.length)throw Error('订单历史范围无法核对');return result}
