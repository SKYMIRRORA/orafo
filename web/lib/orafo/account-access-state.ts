import { OrafoApiError } from './http';
import { INVITE_ROLES, type AccessKey, type InvitationRow, type InviteRole, type WorkspaceMember } from './account-access';

export type AccountIdentity = { workspaceId: string; actorId: string };
export type AccountCreateIntent = AccountIdentity & ({ version: 1; kind: 'key'; clientRequestId: string; name: string; scope: 'read' | 'write' } | { version: 1; kind: 'invitation'; clientRequestId: string; role: InviteRole; expiresInHours: 72 });
type IntentStorage = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;
const uuid = (value: unknown): value is string => typeof value === 'string' && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value);
const storage = (): IntentStorage => sessionStorage;
export const accountIntentKey = (identity: AccountIdentity, kind: AccountCreateIntent['kind']) => `orafo:account-create:v1:${identity.workspaceId}:${identity.actorId}:${kind}`;

export function parseAccountCreateIntent(value: unknown, identity: AccountIdentity, kind: AccountCreateIntent['kind']): AccountCreateIntent | null {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return null;
  const row = value as Record<string, unknown>;
  if (row.version !== 1 || row.kind !== kind || row.workspaceId !== identity.workspaceId || row.actorId !== identity.actorId || !uuid(row.workspaceId) || !uuid(row.actorId) || !uuid(row.clientRequestId)) return null;
  const common = { version: 1 as const, workspaceId: identity.workspaceId, actorId: identity.actorId, clientRequestId: row.clientRequestId };
  if (kind === 'key' && typeof row.name === 'string' && row.name.trim() && row.name.length <= 40 && (row.scope === 'read' || row.scope === 'write')) return { ...common, kind, name: row.name, scope: row.scope };
  if (kind === 'invitation' && INVITE_ROLES.includes(row.role as InviteRole) && row.expiresInHours === 72) return { ...common, kind, role: row.role as InviteRole, expiresInHours: 72 };
  return null;
}
export function loadAccountCreateIntent(identity: AccountIdentity, kind: AccountCreateIntent['kind'], target: IntentStorage = storage()) {
  const raw = target.getItem(accountIntentKey(identity, kind));
  if (raw === null) return null;
  if (raw.length > 4096) throw new Error('原创建记录过大，已暂停新建，请保留原记录。');
  let value: unknown;
  try { value = JSON.parse(raw); } catch { throw new Error('原创建记录无法读取，请保留浏览器记录并核对原请求。'); }
  const parsed = parseAccountCreateIntent(value, identity, kind);
  if (!parsed) throw new Error('原创建记录的身份或内容无法核对，已暂停新建。');
  return parsed;
}
/** Persist only the frozen non-secret request, with exact readback before POST. */
export function storeAccountCreateIntent(intent: AccountCreateIntent, target: IntentStorage = storage()) {
  const parsed = parseAccountCreateIntent(intent, intent, intent.kind);
  if (!parsed) throw new Error('创建请求无法核对，尚未提交。');
  const key = accountIntentKey(intent, intent.kind), raw = JSON.stringify(parsed);
  const prior = loadAccountCreateIntent(intent, intent.kind, target);
  if (prior && JSON.stringify(prior) !== raw) throw new Error('请先核对上一次原请求，不会覆盖它或再次创建。');
  target.setItem(key, raw);
  if (target.getItem(key) !== raw) throw new Error('浏览器未能确认原请求记录，尚未提交。');
  return parsed;
}
export function clearAccountCreateIntent(intent: AccountCreateIntent, target: IntentStorage = storage()) {
  const current = loadAccountCreateIntent(intent, intent.kind, target);
  if (current?.clientRequestId === intent.clientRequestId) {
    const key = accountIntentKey(intent, intent.kind);
    target.removeItem(key);
    if (target.getItem(key) !== null) throw new Error('原请求记录未能清理，请先核对该原请求。');
  }
}

type FrameToken = { epoch: number };
export type AccountReadToken = FrameToken & { channel: string; revision: number };
/** One dialog lifetime, independent read channels, and no cached read after a write. */
export class AccountAccessFence {
  private key: string | null = null;
  private epoch = 0;
  private reads = new Map<string, number>();
  private writing = false;
  enter(key: string | null) { if (key !== this.key) { this.key = key; this.epoch++; this.reads.clear(); this.writing = false; } }
  retire() { this.key = null; this.epoch++; this.reads.clear(); this.writing = false; }
  capture(): FrameToken { return { epoch: this.epoch }; }
  current(token: FrameToken) { return this.key !== null && token.epoch === this.epoch; }
  read(channel: string): AccountReadToken { const revision = (this.reads.get(channel) ?? 0) + 1; this.reads.set(channel, revision); return { epoch: this.epoch, channel, revision }; }
  accepts(token: AccountReadToken) { return this.current(token) && this.reads.get(token.channel) === token.revision; }
  mutate(channels?: readonly string[]) { if (this.key === null || this.writing) return null; this.writing = true; for (const name of channels ?? this.reads.keys()) this.reads.set(name, (this.reads.get(name) ?? 0) + 1); return this.capture(); }
  finish(token: FrameToken) { if (this.current(token)) this.writing = false; }
}

export function ordinaryMemberRoles(person: WorkspaceMember) { return person.role === 'owner' ? [] : [...INVITE_ROLES]; }
export function isLastActiveOwner(person: WorkspaceMember, members: WorkspaceMember[]) { return person.role === 'owner' && !person.disabled && members.filter(member => member.role === 'owner' && !member.disabled).length === 1; }
export function filterMembers(members: WorkspaceMember[], query: string, state: string, role: string) {
  const search = query.trim().toLocaleLowerCase();
  return members.filter(member => (!search || [member.name, member.id, member.userId].some(value => value?.toLocaleLowerCase().includes(search))) && (state === 'all' || (state === 'disabled') === member.disabled) && (role === 'all' || member.role === role));
}
export function accountKeyEnded(key: AccessKey, now = Date.now()) { return !!key.revokedAt || Number.isFinite(Date.parse(key.expiresAt)) && Date.parse(key.expiresAt) <= now; }
export function accountInvitationEnded(invitation: InvitationRow) { return invitation.status !== 'active'; }
export function definiteAccountCreateRejection(error: unknown) { return error instanceof OrafoApiError && error.status === 400 && ['invalid_argument', 'membership_capacity'].includes(error.code); }
export function invitationJoinUncertain(error: unknown) { return !(error instanceof OrafoApiError) || error.status === 0 || error.status >= 500 || error.code === 'bad_response' || error.code === 'auth_scope_changed'; }
export function assertAccountCreateMetadata(intent: AccountCreateIntent, value: AccessKey | InvitationRow) {
  if (value.id !== intent.clientRequestId) throw new Error('返回的记录与原请求编号不一致，请保留原请求。');
  if (intent.kind === 'key') {
    if (!('name' in value) || value.name !== intent.name || value.scope !== intent.scope) throw new Error('原密钥参数与本次签发不一致，请保留原请求。');
  } else {
    if (!('role' in value) || value.role !== intent.role || value.workspaceId !== intent.workspaceId || value.createdBy !== intent.actorId || !value.createdAt || Date.parse(value.expiresAt) - Date.parse(value.createdAt) !== intent.expiresInHours * 3600000) throw new Error('原邀请身份、角色或有效期与本次创建不一致，请保留原请求。');
  }
}
