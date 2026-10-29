import { api, OrafoApiError, type Http } from "./http";

export type AssetReuseInput = { requestId: string; targetProjectId: string; targetBranchId: string };
export type AssetReusePending = AssetReuseInput & { sourceAssetId: string };
export type AssetReuseReceipt = AssetReusePending & { sourceProjectId: string; assetId: string; takeId: string; entityId: string; registeredBytes: number; state: "applied"; createdAt: string };
type Transport = Pick<Http, "request">;
const reuseUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
export function assetReuseStorageKey(workspaceId: string, userId: string, sourceAssetId: string) {
  return `orafo:asset-reuse:${workspaceId}:${userId}:${sourceAssetId}`;
}
export function parseAssetReusePending(raw: string | null, sourceAssetId: string): AssetReusePending | null {
  if (!raw) return null;
  const value = JSON.parse(raw) as Partial<AssetReusePending>;
  if (value.sourceAssetId !== sourceAssetId || ![value.requestId, value.targetProjectId, value.targetBranchId, value.sourceAssetId].every(id => typeof id === "string" && reuseUUID.test(id))) throw new Error("本机保存的原复用请求身份无法核对，请保留现场。");
  return { requestId: value.requestId!, sourceAssetId: value.sourceAssetId!, targetProjectId: value.targetProjectId!, targetBranchId: value.targetBranchId! };
}
export function matchAssetReuseReceipt(value: AssetReuseReceipt, pending: AssetReusePending) {
  if (value.requestId !== pending.requestId || value.sourceAssetId !== pending.sourceAssetId || value.targetProjectId !== pending.targetProjectId || value.targetBranchId !== pending.targetBranchId || value.state !== "applied" || ![value.assetId, value.takeId, value.entityId, value.sourceProjectId].every(id => typeof id === "string" && reuseUUID.test(id)) || !Number.isSafeInteger(value.registeredBytes) || value.registeredBytes < 1) throw new Error("原复用回执身份无法核对，请保留原请求并重新读取。");
  return value;
}
export async function readAssetReuse(pending: AssetReusePending, transport: Transport = api) {
  return matchAssetReuseReceipt(await transport.request<AssetReuseReceipt>("GET", `/asset-reuses/${encodeURIComponent(pending.requestId)}`), pending);
}
/** A lost POST response only causes GET recovery, never another POST or ID. */
export async function submitAssetReuse(pending: AssetReusePending, transport: Transport = api) {
  const { sourceAssetId, ...body } = pending;
  try { return matchAssetReuseReceipt(await transport.request<AssetReuseReceipt>("POST", `/assets/${encodeURIComponent(sourceAssetId)}/reuse`, body), pending); }
  catch (error) {
    try { return await readAssetReuse(pending, transport); }
    catch (readError) {
      if (error instanceof OrafoApiError && error.status >= 400 && error.status < 500 && error.status !== 408 && error.status !== 429 && readError instanceof OrafoApiError && readError.status === 404) throw error;
      throw new Error("复用结果暂未确认，请保留原请求并读取回执；不会自动新建或重复复用。");
    }
  }
}
