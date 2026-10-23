import { api, OrafoApiError } from "./http";
import type { Session } from "./types";

function remember(session: Session) {
  api.setCsrf(session.csrfToken);
  return session;
}

export function authStatus() {
  return api.request<{ needsSetup: boolean }>("GET", "/auth/status");
}

export async function setupOwner(name: string, password: string) {
  return remember(await api.request<Session>("POST", "/auth/setup", { name, password }));
}

export async function registerAccount(name: string, password: string) {
  return remember(await api.request<Session>("POST", "/auth/register", { name, password }));
}

export async function login(name: string, password: string) {
  return remember(await api.request<Session>("POST", "/auth/login", { name, password }));
}

export type Invitation = { workspaceName?: string; role?: string; status?: string; expiresAt?: string };

export function inspectInvitation(token: string) {
  return api.request<Invitation>("GET", `/invitations/inspect?token=${encodeURIComponent(token)}`);
}

export async function acceptInvitation(input: { token: string; name: string; password: string }) {
  return remember(await api.request<Session>("POST", "/invitations/accept", input));
}

export async function logout() {
  await api.request("POST", "/auth/logout");
  api.setCsrf(null);
}

export async function currentSession(): Promise<Session | null> {
  try {
    return remember(await api.request<Session>("GET", "/auth/session"));
  } catch (error) {
    if (error instanceof OrafoApiError && error.status === 401) return null;
    throw error;
  }
}
