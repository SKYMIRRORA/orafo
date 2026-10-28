import { api, setUnauthorizedRecovery } from './http';
import type { Session } from './types';
import { authOperationCurrent, captureAuthOperation } from './auth';
import { notifySessionChange } from './session-scope';

export function createDevSessionAccess(options: { enabled: boolean; fetchImpl?: typeof fetch; onSession?: (session: Session) => void }) {
  let pending: Promise<Session | null> | null = null;
  return {
    enabled: options.enabled,
    restore(checkCurrent = false): Promise<Session | null> {
      if (!options.enabled) return Promise.resolve(null);
      if (pending) return pending;
      const original = captureAuthOperation();
      pending = Promise.resolve().then(async () => {
        try {
          if (!authOperationCurrent(original)) return null;
          if (checkCurrent) {
            const current = await (options.fetchImpl ?? fetch)('/api/v1/auth/session', { method: 'GET', credentials: 'same-origin' });
            if (!authOperationCurrent(original)) return null;
            if (current.ok) {
              const data: unknown = await current.json();
              if (!isSession(data) || !authOperationCurrent(original)) return null;
              options.onSession?.(data);
              return data;
            }
            if (current.status !== 401) return null;
          }
          const response = await (options.fetchImpl ?? fetch)('/__orafo/dev-session', { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: '{}' });
          if (!authOperationCurrent(original)) return null;
          if (!response.ok) return null;
          const data: unknown = await response.json();
          if (!isSession(data) || !authOperationCurrent(original)) return null;
          options.onSession?.(data);
          notifySessionChange();
          return data;
        } catch { return null; }
      }).finally(() => { pending = null; });
      return pending;
    },
  };
}

function isSession(value: unknown): value is Session {
  if (!value || typeof value !== 'object') return false;
  const data = value as Partial<Session>;
  return typeof data.csrfToken === 'string' && !!data.csrfToken && typeof data.role === 'string'
    && typeof data.user?.id === 'string' && !!data.user.id && typeof data.user.name === 'string' && typeof data.user.role === 'string'
    && typeof data.workspace?.id === 'string' && !!data.workspace.id && typeof data.workspace.name === 'string' && typeof data.workspace.role === 'string';
}

const listeners = new Set<(session: Session) => void>();
export const devSessionAccess = createDevSessionAccess({
  enabled: import.meta.env.DEV && import.meta.env.VITE_ORAFO_DEV_AUTO_LOGIN === 'true',
  onSession: session => { api.setCsrf(session.csrfToken); listeners.forEach(listener => listener(session)); },
});
export function onDevSession(listener: (session: Session) => void) { listeners.add(listener); return () => { listeners.delete(listener); }; }
if (devSessionAccess.enabled) setUnauthorizedRecovery(async () => !!await devSessionAccess.restore(true));
