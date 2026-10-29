import { api } from "./http";
import type { Session } from "./types";

export const ROLE_LABEL: Record<string, string> = {
  owner: "所有者",
  editor: "编辑",
  reviewer: "审核",
  viewer: "查看",
};

export const INVITE_ROLES = ["editor", "reviewer", "viewer"] as const;
export type InviteRole = (typeof INVITE_ROLES)[number];
export type MemberRole = InviteRole | "owner";

export type AccessKey = {
  id: string;
  name: string;
  scope: "read" | "write";
  expiresAt: string;
  revokedAt: string | null;
  createdAt?: string;
};

export type IssuedAccessKey = AccessKey & { token: string };
export type AccessKeyCreation = AccessKey & { token: string | null; replayed: boolean };

export type WorkspaceMember = {
  id: string;
  name: string;
  role: MemberRole;
  revision: number;
  disabled: boolean;
  userId?: string;
  createdAt?: string;
};

export type InvitationStatus = "active" | "used" | "revoked" | "expired";

export type InvitationRow = {
  id: string;
  role: InviteRole;
  status: InvitationStatus;
  expiresAt: string;
  createdAt?: string;
  workspaceId?: string;
  createdBy?: string;
};

export type CreatedInvitation = {
  invitation: InvitationRow;
  acceptPath: string | null;
  replayed: boolean;
};

export type InvitationPreview = {
  workspaceName: string;
  role: MemberRole;
  status: InvitationStatus;
  expiresAt: string;
};

const MEMBER_ROLES = new Set<string>(["owner", "editor", "reviewer", "viewer"]);
const INVITE_STATUS = new Set<string>(["active", "used", "revoked", "expired"]);

function row(value: unknown): Record<string, unknown> | null {
  return value && typeof value === "object" ? value as Record<string, unknown> : null;
}

function text(value: unknown): string {
  return typeof value === "string" ? value : "";
}

function items(body: unknown): unknown[] | null {
  const list = row(body)?.items;
  return Array.isArray(list) ? list : null;
}

function scopeOf(value: unknown): "read" | "write" | null {
  return value === "read" || value === "write" ? value : null;
}

function memberRole(value: unknown): MemberRole | null {
  return typeof value === "string" && MEMBER_ROLES.has(value) ? value as MemberRole : null;
}

function inviteRole(value: unknown): InviteRole | null {
  return value === "editor" || value === "reviewer" || value === "viewer" ? value : null;
}

function statusOf(value: unknown): InvitationStatus | null {
  return typeof value === "string" && INVITE_STATUS.has(value) ? value as InvitationStatus : null;
}

function revisionOf(value: unknown): number | null {
  return typeof value === "number" && Number.isSafeInteger(value) && value >= 1 ? value : null;
}

function accessKey(value: unknown, token?: string): AccessKey | IssuedAccessKey | null {
  const record = row(value);
  if (!record) return null;
  const id = text(record.id);
  const scope = scopeOf(record.scope);
  const expiresAt = text(record.expiresAt);
  if (!id || !scope || !expiresAt) return null;
  const key: AccessKey = {
    id,
    name: text(record.name) || "未命名密钥",
    scope,
    expiresAt,
    revokedAt: record.revokedAt == null ? null : text(record.revokedAt) || null,
    ...(typeof record.createdAt === 'string' ? { createdAt: record.createdAt } : {}),
  };
  if (token === undefined) return key;
  return token ? { ...key, token } : null;
}

export function readAccessKeys(body: unknown): AccessKey[] | null {
  const list = items(body);
  if (!list) return null;
  const keys: AccessKey[] = [];
  for (const item of list) {
    const key = accessKey(item);
    if (!key) return null;
    keys.push(key);
  }
  return keys;
}

export function readIssuedAccessKey(body: unknown): IssuedAccessKey | null {
  const record = row(body);
  const token = text(record?.token);
  const key = accessKey(body, token);
  return key && "token" in key ? key : null;
}
export function readAccessKeyCreation(body: unknown): AccessKeyCreation | null {
  const record = row(body), key = accessKey(body);
  if (!record || !key) return null;
  if (record.replayed === true) return { ...key, token: null, replayed: true };
  const token = text(record.token);
  return token ? { ...key, token, replayed: false } : null;
}

function member(value: unknown): WorkspaceMember | null {
  const record = row(value);
  if (!record) return null;
  const id = text(record.id);
  const role = memberRole(record.role);
  const revision = revisionOf(record.revision);
  if (!id || !role || revision === null) return null;
  return { id, name: text(record.name) || "未命名成员", role, revision, disabled: record.disabledAt != null, ...(typeof record.userId === 'string' ? { userId: record.userId } : {}), ...(typeof record.createdAt === 'string' ? { createdAt: record.createdAt } : {}) };
}

export function readMembers(body: unknown): WorkspaceMember[] | null {
  const list = items(body);
  if (!list) return null;
  const people: WorkspaceMember[] = [];
  for (const item of list) {
    const person = member(item);
    if (!person) return null;
    people.push(person);
  }
  return people;
}

function invitation(value: unknown): InvitationRow | null {
  const record = row(value);
  if (!record) return null;
  const id = text(record.id);
  const role = inviteRole(record.role);
  const status = statusOf(record.status);
  const expiresAt = text(record.expiresAt);
  if (!id || !role || !status || !expiresAt) return null;
  return { id, role, status, expiresAt, ...(typeof record.createdAt === 'string' ? { createdAt: record.createdAt } : {}), ...(typeof record.workspaceId === 'string' ? { workspaceId: record.workspaceId } : {}), ...(typeof record.createdBy === 'string' ? { createdBy: record.createdBy } : {}) };
}

export function readInvitations(body: unknown): InvitationRow[] | null {
  const list = items(body);
  if (!list) return null;
  const rows: InvitationRow[] = [];
  for (const item of list) {
    const entry = invitation(item);
    if (!entry) return null;
    rows.push(entry);
  }
  return rows;
}

export function readCreatedInvitation(body: unknown): CreatedInvitation | null {
  const record = row(body);
  const entry = invitation(record?.invitation);
  const acceptPath = text(record?.acceptUrl);
  if (entry && record?.replayed === true) return { invitation: entry, acceptPath: null, replayed: true };
  if (!entry || !acceptPath.startsWith("/invite#token=") || acceptPath.includes(" ")) return null;
  return { invitation: entry, acceptPath, replayed: false };
}

export function readInvitationPreview(body: unknown): InvitationPreview | null {
  const record = row(body);
  if (!record) return null;
  const role = memberRole(record.role);
  const status = statusOf(record.status);
  const expiresAt = text(record.expiresAt);
  const workspaceName = text(record.workspaceName);
  if (!role || !status || !expiresAt || !workspaceName) return null;
  return { workspaceName, role, status, expiresAt };
}

export function readInviteToken(hash: string): string {
  const token = new URLSearchParams(hash.replace(/^#/, "")).get("token") ?? "";
  return token.length >= 32 && token.length <= 100 && !/[\s#]/.test(token) ? token : "";
}

export function accountBytes(value: string): number {
  return new TextEncoder().encode(value).length;
}

export function accountFormError(name: string, password: string, confirm: string): string {
  const trimmed = name.trim();
  if (!trimmed) return "先写下名称";
  if (accountBytes(trimmed) > 100) return "名称太长了";
  const size = accountBytes(password);
  if (size < 10 || size > 72) return "密码需要 10 到 72 字节";
  if (password !== confirm) return "两次密码不一致";
  return "";
}

export function invitationAccountFormError(name: string, password: string, confirm: string, accountMode?: 'existing' | 'new'): string {
  if (accountMode !== 'existing') return accountFormError(name, password, confirm);
  const trimmed = name.trim();
  if (!trimmed) return "先写下名称";
  if (accountBytes(trimmed) > 100) return "名称太长了";
  const size = accountBytes(password);
  if (size === 0 || size > 72) return "密码需要 1 到 72 字节";
  return "";
}

export function accessKeyNameError(name: string): string {
  const trimmed = name.trim();
  if (!trimmed) return "先给密钥起个名字";
  if (trimmed.length > 40) return "名字请控制在 40 字以内";
  return "";
}

export async function listAccessKeys(): Promise<AccessKey[]> {
  const keys = readAccessKeys(await api.request("GET", "/auth/tokens"));
  if (!keys) throw new Error("密钥列表没有读出来");
  return keys;
}

export async function issueAccessKey(name: string, scope: "read" | "write", clientRequestId?: string): Promise<AccessKeyCreation> {
  const error = accessKeyNameError(name);
  if (error) throw new Error(error);
  const issued = readAccessKeyCreation(await api.request("POST", "/auth/tokens", { name: name.trim(), scope, ...(clientRequestId ? { clientRequestId } : {}) }));
  if (!issued) throw new Error("密钥没有签发出来");
  return issued;
}
export async function readOriginalAccessKey(id: string): Promise<AccessKey> {
  const value = accessKey(await api.request('GET', `/auth/tokens/${encodeURIComponent(id)}`));
  if (!value || value.id !== id) throw new Error('原密钥身份无法核对，请保留原请求。');
  return value;
}

export async function revokeAccessKey(id: string): Promise<boolean> {
  const body = await api.request<{ revoked?: unknown }>("DELETE", `/auth/tokens/${encodeURIComponent(id)}`);
  return body.revoked === true;
}

export async function listMembers(): Promise<WorkspaceMember[]> {
  const people = readMembers(await api.request("GET", "/members"));
  if (!people) throw new Error("成员列表没有读出来");
  return people;
}

export async function updateMember(id: string, patch: { role?: MemberRole; disabled?: boolean; expectedRevision: number }): Promise<WorkspaceMember> {
  const person = member(await api.request("PATCH", `/members/${encodeURIComponent(id)}`, patch));
  if (!person) throw new Error("成员资料没有读出来");
  return person;
}

export async function listInvitations(): Promise<InvitationRow[]> {
  const rows = readInvitations(await api.request("GET", "/invitations"));
  if (!rows) throw new Error("邀请列表没有读出来");
  return rows;
}

export async function createInvitation(role: InviteRole, clientRequestId?: string): Promise<CreatedInvitation> {
  const created = readCreatedInvitation(await api.request("POST", "/invitations", { role, expiresInHours: 72, ...(clientRequestId ? { clientRequestId } : {}) }));
  if (!created) throw new Error("邀请没有发出来");
  return created;
}
export async function readOriginalInvitation(id: string): Promise<InvitationRow> {
  const value = invitation(await api.request('GET', `/invitations/${encodeURIComponent(id)}`));
  if (!value || value.id !== id) throw new Error('原邀请身份无法核对，请保留原请求。');
  return value;
}
export async function readOriginalMember(id: string): Promise<WorkspaceMember> {
  const value = member(await api.request('GET', `/members/${encodeURIComponent(id)}`));
  if (!value || value.id !== id) throw new Error('原成员身份无法核对，请重新读取。');
  return value;
}

export async function revokeInvitation(id: string): Promise<void> {
  await api.request("DELETE", `/invitations/${encodeURIComponent(id)}`);
}

export async function inspectInvitation(token: string): Promise<InvitationPreview> {
  const preview = readInvitationPreview(await api.request("GET", `/invitations/inspect?${new URLSearchParams({ token })}`));
  if (!preview) throw new Error("邀请资料没有读出来");
  return preview;
}

export async function acceptInvitation(input: { token: string; name: string; password: string; accountMode?: 'existing' | 'new' }, isCurrent: () => boolean = () => true): Promise<Session> {
  const error = invitationAccountFormError(input.name, input.password, input.password, input.accountMode);
  if (error) throw new Error(error);
  const session = await api.request<Session>("POST", "/invitations/accept", { token: input.token, name: input.name.trim(), password: input.password, ...(input.accountMode ? { accountMode: input.accountMode } : {}) });
  if (!session?.csrfToken || !session.user?.id) throw new Error("登录没有完成");
  if (isCurrent()) api.setCsrf(session.csrfToken);
  return session;
}
