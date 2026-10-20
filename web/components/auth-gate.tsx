import { createContext, useCallback, useContext, useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { authStatus, currentSession, login, logout, setupOwner } from "@/lib/orafo/auth";
import { onUnauthorized } from "@/lib/orafo/http";
import { devSessionAccess, onDevSession } from '@/lib/orafo/dev-auth';
import type { Session } from "@/lib/orafo/types";
import { captureSessionFocus, restoreSessionFocus } from "@/lib/orafo/auth-focus";

type SessionContextValue = { session: Session; signOut: () => Promise<void> };
type Phase =
  | { kind: "loading" }
  | { kind: "setup" }
  | { kind: "login" }
  | { kind: "offline"; message: string }
  | { kind: "ready"; session: Session }
  | { kind: "expired"; session: Session };

const SessionContext = createContext<SessionContextValue | null>(null);

export function useSession() {
  const value = useContext(SessionContext);
  if (!value) throw new Error("useSession 需要在 AuthGate 内使用");
  return value;
}

function BrandMark() {
  return (
    <div className="auth-brand">
      <span className="brand-mark">
        <svg width="27" height="27" viewBox="0 0 28 28" fill="none" aria-hidden="true">
          <path d="M12 3 2 14l10 11 10-11L12 3Z" stroke="currentColor" strokeWidth="1.7" />
          <path d="M16 3 6 14l10 11 10-11L16 3Z" stroke="currentColor" strokeWidth="1.7" />
        </svg>
      </span>
      <span className="brand-name">ORAFO</span>
    </div>
  );
}

function AuthForm({ mode, onDone }: { mode: "setup" | "login"; onDone: (session: Session) => void }) {
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const setup = mode === "setup";
  const invalid = !name.trim() || password.length < (setup ? 10 : 1) || (setup && password !== confirm);

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (invalid || busy) return;
    setBusy(true);
    setError("");
    try {
      onDone(setup ? await setupOwner(name.trim(), password) : await login(name.trim(), password));
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "登录失败，请重试");
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="auth-card" onSubmit={submit}>
      <BrandMark />
      <h1>{setup ? "创建本机账号" : "登录"}</h1>
      <p>{setup ? "第一次使用，先设置这台电脑上的工作室账号。" : "登录后继续你的项目，还没保存的修改会接着保存。"}</p>
      <label className="auth-field">
        <span>名称</span>
        <input autoFocus autoComplete="username" value={name} onChange={(event) => setName(event.target.value)} maxLength={80} />
      </label>
      <label className="auth-field">
        <span>密码</span>
        <input type="password" autoComplete={setup ? "new-password" : "current-password"} value={password} onChange={(event) => setPassword(event.target.value)} />
      </label>
      {setup && (
        <label className="auth-field">
          <span>再输一次密码</span>
          <input type="password" autoComplete="new-password" value={confirm} onChange={(event) => setConfirm(event.target.value)} />
        </label>
      )}
      {setup && <p className="auth-hint">密码至少 10 位{confirm && password !== confirm ? "，两次输入不一致" : ""}</p>}
      {error && <p className="auth-error" role="alert">{error}</p>}
      <button type="submit" className="primary-button auth-submit" disabled={invalid || busy}>
        {busy ? "请稍候…" : setup ? "创建并进入" : "登录"}
      </button>
    </form>
  );
}

export function SessionReauthentication({ onDone }: { onDone: (session: Session) => void }) {
  const content = useRef<HTMLDivElement>(null);
  // Capture during render, before the login input's commit-time autoFocus.
  const previousFocus = useRef(captureSessionFocus());
  return (
    <Dialog open modal>
      <DialogContent
        ref={content}
        showCloseButton={false}
        overlayClassName="z-[200] bg-[#0b0d0ecc] backdrop-blur-sm"
        style={{ zIndex: 201, padding: 0, border: 0, background: "transparent", boxShadow: "none", width: "min(400px, calc(100vw - 32px))", maxHeight: "calc(100dvh - 32px)", overflowY: "auto" }}
        onOpenAutoFocus={(event) => { event.preventDefault(); content.current?.querySelector<HTMLInputElement>('input[autocomplete="username"]')?.focus(); }}
        onCloseAutoFocus={(event) => { event.preventDefault(); restoreSessionFocus(previousFocus.current); }}
        onEscapeKeyDown={(event) => event.preventDefault()}
        onInteractOutside={(event) => event.preventDefault()}
      >
        <DialogTitle className="sr-only">重新登录</DialogTitle>
        <DialogDescription className="sr-only">会话已失效。登录后继续，当前工程和未保存的修改会保留。</DialogDescription>
        <AuthForm mode="login" onDone={onDone} />
      </DialogContent>
    </Dialog>
  );
}

export function AuthGate({ children }: { children: ReactNode }) {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });

  const resolve = useCallback(async () => {
    setPhase({ kind: "loading" });
    try {
      const session = await currentSession();
      if (session) {
        setPhase({ kind: "ready", session });
        return;
      }
      if (devSessionAccess.enabled) {
        const restored = await devSessionAccess.restore();
        setPhase(restored ? { kind: 'ready', session: restored } : { kind: 'offline', message: '开发账户暂时无法连接，请重试。' });
        return;
      }
      const status = await authStatus();
      setPhase({ kind: status.needsSetup ? "setup" : "login" });
    } catch (failure) {
      setPhase({ kind: "offline", message: failure instanceof Error ? failure.message : "无法连接本机服务" });
    }
  }, []);

  useEffect(() => {
    void resolve();
  }, [resolve]);

  useEffect(() => onUnauthorized(() => setPhase((current) => (current.kind === "ready" ? { kind: "expired", session: current.session } : current))), []);
  useEffect(() => onDevSession(session => setPhase({ kind: 'ready', session })), []);

  const signOut = useCallback(async () => {
    await logout().catch(() => undefined);
    setPhase({ kind: "login" });
  }, []);

  if (phase.kind === "ready" || phase.kind === "expired") {
    return (
      <SessionContext.Provider value={{ session: phase.session, signOut }}>
        {children}
        {phase.kind === 'expired' && devSessionAccess.enabled && <div role="status" className="auth-dev-recovery" style={{ position: 'fixed', bottom: 16, left: '50%', transform: 'translateX(-50%)', zIndex: 100, background: '#20352b', color: '#dcf5e8', border: '1px solid #a9f3d533', borderRadius: 8, padding: '12px 16px', fontSize: 12 }}><span>开发账户暂时未连接，当前修改会保留。</span><button type="button" style={{ marginLeft: 12, color: '#a9f3d5' }} onClick={() => { void devSessionAccess.restore(); }}>恢复连接</button></div>}
        {phase.kind === "expired" && !devSessionAccess.enabled && (
          <SessionReauthentication onDone={(session) => setPhase({ kind: "ready", session })} />
        )}
      </SessionContext.Provider>
    );
  }
  return (
    <main className="auth-screen">
      {phase.kind === "loading" && <p className="auth-status">正在连接本机服务…</p>}
      {phase.kind === "offline" && (
        <div className="auth-card">
          <BrandMark />
          <h1>连不上本机服务</h1>
          <p>{phase.message}</p>
          <button type="button" className="primary-button auth-submit" onClick={() => void resolve()}>
            重试
          </button>
        </div>
      )}
      {(phase.kind === "setup" || phase.kind === "login") && <AuthForm mode={phase.kind} onDone={(session) => setPhase({ kind: "ready", session })} />}
    </main>
  );
}
