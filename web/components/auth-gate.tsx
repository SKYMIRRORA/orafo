import { createContext, useCallback, useContext, useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from "react";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { acceptInvitation, authStatus, currentSession, inspectInvitation, login, loginContactCode, logout, registerAccount, setupOwner, type Invitation } from "@/lib/orafo/auth";
import { onUnauthorized, OrafoApiError } from "@/lib/orafo/http";
import { devSessionAccess, onDevSession } from '@/lib/orafo/dev-auth';
import { accountFormError, readInviteToken } from "@/lib/orafo/account-access";
import { invitationInputProblem, invitationTokenFromInput as tokenFrom } from "@/lib/orafo/auth-form";
import { shownError } from "@/lib/orafo/shown-error";
import {
  connectivityFailureMessage,
  connectivityFailureTitle,
  readBrowserNetworkSignal,
} from "@/lib/orafo/online-not-api-health";
import type { Session } from "@/lib/orafo/types";
import "./auth-gate.css";
import { captureSessionFocus, restoreSessionFocus } from "@/lib/orafo/auth-focus";
import { createDeveloperSessionRefresh, expiredDeveloperSession, readDeveloperSession } from "@/lib/orafo/developer-session";
import { activateSessionScope, clearSessionScope, getSessionScope, onExternalSessionChange, sessionIdentity } from '@/lib/orafo/session-scope';
import { runSessionSignOut, type SessionSignOutFrame } from '@/lib/orafo/session-operation';
import { contactAddressProblem, contactCodeProblem, getPublicLoginMethods, remainingCodeSeconds, requestLoginCode, type ContactCodeReceipt, type ContactMethod, type PublicLoginMethods } from '@/lib/orafo/contact-auth';
import { BRAND_NAME, BRAND_SLOGAN } from '@/lib/brand';

type SessionContextValue = { session: Session; signOut: () => Promise<void>; refreshDeveloperAccess: () => Promise<boolean> };
type Phase =
  | { kind: "loading" }
  | { kind: "setup" }
  | { kind: "login" }
  | { kind: "offline"; message: string; title: string }
  | { kind: "ready"; session: Session }
  | { kind: "expired"; session: Session };

const SessionContext = createContext<SessionContextValue | null>(null);

export function useSession() {
  const value = useContext(SessionContext);
  if (!value) throw new Error("useSession 需要在 AuthGate 内使用");
  return value;
}

function BrandMark({ compact = false }: { compact?: boolean }) {
  return (
    <div className={`auth-brand${compact ? " auth-brand-compact" : ""}`}>
      <span className="brand-mark">
        <svg width="27" height="27" viewBox="0 0 28 28" fill="none" aria-hidden="true">
          <path d="M12 3 2 14l10 11 10-11L12 3Z" stroke="currentColor" strokeWidth="1.7" />
          <path d="M16 3 6 14l10 11 10-11L16 3Z" stroke="currentColor" strokeWidth="1.7" />
        </svg>
      </span>
      <span className="brand-name">{BRAND_NAME}</span>
    </div>
  );
}

const icons = {
  user: <svg viewBox="0 0 20 20" fill="none" aria-hidden="true"><circle cx="10" cy="6.7" r="3.1" stroke="currentColor" strokeWidth="1.5" /><path d="M4.3 16.2c.9-2.7 3-4.1 5.7-4.1s4.8 1.4 5.7 4.1" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" /></svg>,
  lock: <svg viewBox="0 0 20 20" fill="none" aria-hidden="true"><rect x="4.2" y="8.6" width="11.6" height="8" rx="2.2" stroke="currentColor" strokeWidth="1.5" /><path d="M6.9 8.6V6.8a3.1 3.1 0 0 1 6.2 0v1.8" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" /></svg>,
  ticket: <svg viewBox="0 0 20 20" fill="none" aria-hidden="true"><path d="M3.4 7.6V6a1.4 1.4 0 0 1 1.4-1.4h10.4A1.4 1.4 0 0 1 16.6 6v1.6a2.4 2.4 0 0 0 0 4.8V14a1.4 1.4 0 0 1-1.4 1.4H4.8A1.4 1.4 0 0 1 3.4 14v-1.6a2.4 2.4 0 0 0 0-4.8Z" stroke="currentColor" strokeWidth="1.4" strokeLinejoin="round" /><path d="M10 6.9v6.2" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" strokeDasharray="1.6 2.2" /></svg>,
  eye: <svg viewBox="0 0 20 20" fill="none" aria-hidden="true"><path d="M2.6 10S5.2 5.4 10 5.4 17.4 10 17.4 10 14.8 14.6 10 14.6 2.6 10 2.6 10Z" stroke="currentColor" strokeWidth="1.4" strokeLinejoin="round" /><circle cx="10" cy="10" r="2.2" stroke="currentColor" strokeWidth="1.4" /></svg>,
  eyeOff: <svg viewBox="0 0 20 20" fill="none" aria-hidden="true"><path d="M3.2 3.2l13.6 13.6" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" /><path d="M7.4 6.1A8.7 8.7 0 0 1 10 5.4c4.8 0 7.4 4.6 7.4 4.6a13 13 0 0 1-2.4 2.9M12.7 13.9a7.7 7.7 0 0 1-2.7.5C5.2 14.4 2.6 10 2.6 10a13.4 13.4 0 0 1 2.9-3.3" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" strokeLinejoin="round" /></svg>,
};

function BrandPanel() {
  return (
    <aside className="auth-visual" aria-hidden="true">
      <div className="auth-visual-main">
        <BrandMark />
        <h2 className="auth-visual-title">把想法<br />做成作品</h2>
        <p className="auth-visual-copy">从一个想法开始，逐步写出剧本、整理分镜，把画面与声音放进同一部作品。</p>
        <ul className="auth-visual-list">
          <li><span />剧本、分镜与剪辑接着做</li>
          <li><span />角色与素材统一整理</li>
          <li><span />生成前确认模型与费用</li>
        </ul>
      </div>
      <p className="auth-visual-foot">{BRAND_NAME} · {BRAND_SLOGAN}</p>
    </aside>
  );
}

const roleLabels: Record<string, string> = { owner: "所有者", admin: "管理员", editor: "编辑", member: "成员", viewer: "只读" };
const invitationProblems: Record<string, string> = {
  used: "这个邀请码已经被使用过了。",
  revoked: "邀请码已被撤销，请联系工作室重新邀请。",
  expired: "邀请码已过期，请联系工作室重新邀请。",
};

function AuthForm({ mode, onDone, variant = "page" }: { mode: "setup" | "login"; onDone: (session: Session) => void; variant?: "page" | "dialog" }) {
  const page = variant === "page";
  const ids = useId();
  const [tab, setTab] = useState<"login" | "register">("login");
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [token, setToken] = useState("");
  const [preview, setPreview] = useState<{ token: string; invitation: Invitation } | null>(null);
  const [inspectingToken, setInspectingToken] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [loginMethod, setLoginMethod] = useState<'password' | ContactMethod>('password');
  const [methods, setMethods] = useState<PublicLoginMethods | null>(null);
  const [methodsError, setMethodsError] = useState(false), [methodsVersion, setMethodsVersion] = useState(0);
  const [contactAddress, setContactAddress] = useState(''), [contactCode, setContactCode] = useState('');
  const [contactReceipt, setContactReceipt] = useState<ContactCodeReceipt | null>(null);
  const [contactDeadline, setContactDeadline] = useState(0), [contactClock, setContactClock] = useState(Date.now());
  const [contactMessage, setContactMessage] = useState('');
  const contactTurn = useRef(0);
  const contactAddressInput = useRef<HTMLInputElement>(null), contactCodeInput = useRef<HTMLInputElement>(null);
  const contactSeconds = remainingCodeSeconds(contactDeadline, contactClock);
  const contactExpired = !!contactReceipt && Date.parse(contactReceipt.expiresAt) <= contactClock;
  const mounted = useRef(true);
  const signature = JSON.stringify([mode, variant, tab, name, password, confirm, token, loginMethod, contactAddress, contactCode, contactReceipt?.challengeId]);
  const target = useRef({ signature });
  if (target.current.signature !== signature) target.current = { signature };
  const pending = useRef<{ target: typeof target.current } | null>(null);

  function changeForm(update: () => void) {
    // Invalidate synchronously, before an older response can commit between renders.
    target.current = { signature };
    pending.current = null;
    contactTurn.current++;
    setBusy(false);
    update();
  }

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; pending.current = null; contactTurn.current++; };
  }, []);

  useEffect(() => {
    pending.current = null;
    contactTurn.current++;
    setBusy(false);
  }, [mode, variant]);

  const setup = mode === "setup";
  const register = !setup && tab === "register";
  const contactLogin = page && !setup && !register && loginMethod !== 'password';
  const code = tokenFrom(token);
  const invitation = preview?.token === code ? preview.invitation : null;
  const inspecting = !!code && inspectingToken === code;
  const needsConfirm = setup || register;
  const inviteBlocked = register && !!code && invitation !== null && invitation.status !== "active";
  const codeProblem = register ? invitationInputProblem(code) : "";
  useEffect(() => {
    if (!page || setup) return;
    let current = true;
    setMethodsError(false);
    getPublicLoginMethods().then(value => { if (current) setMethods(value); }, () => { if (current) setMethodsError(true); });
    return () => { current = false; };
  }, [page, setup, methodsVersion]);
  useEffect(() => { if (!contactDeadline) return; const timer = window.setInterval(() => setContactClock(Date.now()), 1000); return () => window.clearInterval(timer); }, [contactDeadline]);
  useEffect(() => {
    if (!contactLogin || busy) return;
    (contactReceipt ? contactCodeInput.current : contactAddressInput.current)?.focus();
  }, [contactLogin, contactReceipt?.challengeId, busy]);
  function resetContact(next: 'password' | ContactMethod = loginMethod) {
    changeForm(() => { setLoginMethod(next); setContactReceipt(null); setContactCode(''); setContactAddress(''); setError(''); setContactMessage(''); });
  }
  async function sendContactCode() {
    if (busy || loginMethod === 'password' || contactSeconds > 0) return;
    const problem = contactAddressProblem(loginMethod, contactAddress);
    if (problem) { setError(problem); return; }
    const turn = ++contactTurn.current;
    setBusy(true); setError(''); setContactMessage(''); setContactReceipt(null); setContactCode('');
    setContactDeadline(Date.now() + 60_000); setContactClock(Date.now());
    try {
      const receipt = await requestLoginCode(loginMethod, contactAddress);
      if (contactTurn.current !== turn) return;
      setContactReceipt(receipt); setContactDeadline(Date.now() + receipt.retryAfter * 1000); setContactClock(Date.now()); setContactMessage('验证码已发送。请使用已绑定此账号的地址，在五分钟内登录。');
    } catch (failure) {
      if (contactTurn.current === turn) {
        if (failure instanceof OrafoApiError && failure.status === 400 && failure.code === 'invalid_argument') setContactDeadline(0);
        setError(shownError(failure, '验证码发送结果无法确认，请稍后再获取。'));
      }
    }
    finally { if (contactTurn.current === turn) setBusy(false); }
  }
  function formProblem() {
    if (contactLogin) return contactAddressProblem(loginMethod as ContactMethod, contactAddress) || (!contactReceipt ? '请先获取验证码' : Date.parse(contactReceipt.expiresAt) <= Date.now() ? '验证码已过期，请重新获取' : contactCodeProblem(contactCode));
    if (needsConfirm) {
      const problem = accountFormError(name, password, confirm);
      if (problem) return problem;
    } else {
      if (!name.trim()) return "请填写账户名";
      if (!password) return "请填写密码";
    }
    if (codeProblem) return codeProblem;
    if (inviteBlocked) return invitationProblems[invitation?.status ?? ""] ?? "邀请码不可用，请检查后重试。";
    return "";
  }

  useEffect(() => {
    setPreview(null);
    if (!register || !code || invitationInputProblem(code)) {
      setInspectingToken("");
      return;
    }
    let cancelled = false;
    setInspectingToken(code);
    const timer = window.setTimeout(() => {
      void inspectInvitation(code).then((next) => {
        if (!cancelled) setPreview({ token: code, invitation: next });
      }).catch(() => {
        if (!cancelled) setPreview(null);
      }).finally(() => {
        if (!cancelled) setInspectingToken("");
      });
    }, 150);
    return () => { cancelled = true; window.clearTimeout(timer); };
  }, [register, code]);

  useEffect(() => {
    if (!page || mode !== "login") return;
    const query = new URLSearchParams(window.location.search);
    const linked = query.get("invite") ?? query.get("token") ?? readInviteToken(window.location.hash);
    if (!linked) return;
    setTab("register");
    setToken(linked);
  }, [page, mode]);

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (busy || pending.current) return;
    if (contactLogin && !contactReceipt) { await sendContactCode(); return; }
    const problem = formProblem();
    if (problem) {
      setError(problem);
      return;
    }
    setBusy(true);
    setError("");
    const turn = ++contactTurn.current;
    const attempt = { target: target.current };
    pending.current = attempt;
    const isCurrent = () => mounted.current && pending.current === attempt && target.current === attempt.target && contactTurn.current === turn;
    try {
      const session = contactLogin
        ? await loginContactCode(contactReceipt!.challengeId, contactCode, isCurrent)
        : register && code
        ? await acceptInvitation({ token: code, name: name.trim(), password, accountMode: 'new' }, isCurrent)
        : register ? await registerAccount(name.trim(), password, isCurrent)
        : setup ? await setupOwner(name.trim(), password, isCurrent) : await login(name.trim(), password, isCurrent);
      if (isCurrent()) onDone(session);
    } catch (failure) {
      if (isCurrent()) setError(shownError(failure, setup ? "创建失败，请重试" : register ? "注册失败，请重试" : "登录或密码不正确，请重试"));
    } finally {
      if (isCurrent()) { pending.current = null; setBusy(false); }
    }
  }

  return (
    <form className={`auth-card${page ? " auth-card-page" : ""}`} data-auth-form={page ? "page" : "dialog"} onSubmit={submit} noValidate>
      {!page && <BrandMark compact />}
      {page && <div className="auth-mobile-brand"><BrandMark compact /></div>}
      {page && mode === "login" && (
        <div className="auth-tabs" role="tablist" aria-label="账户入口">
          <button type="button" role="tab" aria-selected={!register} className="auth-tab" disabled={busy} onClick={() => { setTab("login"); resetContact('password'); }}>登录</button>
          <button type="button" role="tab" aria-selected={register} className="auth-tab" disabled={busy} onClick={() => { setTab("register"); resetContact('password'); }}>注册</button>
        </div>
      )}
      <header className="auth-head">
        <h1>{setup ? "创建工作室账号" : register ? "注册新账号" : "欢迎回来"}</h1>
        <p>{setup
          ? "第一个账号会成为工作室所有者。请设置账号和密码。"
          : register
            ? "邀请码可以不填。留空会创建你自己的工作室；填写完整邀请码后加入对应工作室。"
            : "登录后继续你的项目，未保存的修改会接着保留。"}</p>
      </header>

      {page && !setup && !register && <>
        {methods && (methods.email || methods.phone) && <div className="auth-login-methods" role="group" aria-label="登录方式">
          <button type="button" aria-pressed={loginMethod === 'password'} disabled={busy} onClick={() => resetContact('password')}>账户密码</button>
          {methods.email && <button type="button" aria-pressed={loginMethod === 'email'} disabled={busy} onClick={() => resetContact('email')}>邮箱验证码</button>}
          {methods.phone && <button type="button" aria-pressed={loginMethod === 'phone'} disabled={busy} onClick={() => resetContact('phone')}>手机验证码</button>}
        </div>}
        {methodsError && <p className="auth-hint">其他登录方式暂时无法读取，可继续使用账户密码。<button type="button" className="auth-method-reload" onClick={() => setMethodsVersion(value => value + 1)}>重新读取</button></p>}
      </>}

      {register && (
        <div className="auth-field">
          <label htmlFor={`${ids}-token`}>邀请码（选填）</label>
          <div className="auth-control">
            {icons.ticket}
            <input id={`${ids}-token`} value={token} disabled={busy} onChange={(event) => changeForm(() => setToken(event.target.value))}
              placeholder="可不填。有邀请码或链接再粘贴" autoComplete="off" spellCheck={false} autoFocus />
          </div>
          {inspecting && <span className="auth-hint">正在校验邀请码…</span>}
          {!inspecting && invitation?.status === "active" && (
            <span className="auth-invite"><span className="auth-invite-dot" />加入 <b>{invitation.workspaceName}</b> · {roleLabels[invitation.role ?? ""] ?? invitation.role ?? "成员"}</span>
          )}
          {!inspecting && codeProblem && (
            <span className="auth-hint auth-hint-warn">{codeProblem}</span>
          )}
          {!inspecting && inviteBlocked && (
            <span className="auth-hint auth-hint-warn">{invitationProblems[invitation?.status ?? ""] ?? "邀请码不可用，请检查后重试。"}</span>
          )}
        </div>
      )}

      {contactLogin ? <>
        {!contactReceipt ? <div className="auth-field"><label htmlFor={`${ids}-contact`}>{loginMethod === 'email' ? '已绑定邮箱' : '已绑定手机号'}</label><div className="auth-control"><input ref={contactAddressInput} id={`${ids}-contact`} type={loginMethod === 'email' ? 'email' : 'tel'} autoComplete={loginMethod === 'email' ? 'email' : 'tel'} spellCheck={false} data-voice-ignore maxLength={254} value={contactAddress} disabled={busy} placeholder={loginMethod === 'email' ? 'name@example.com' : '13800138000 或含国家区号的号码'} onChange={event => changeForm(() => { setContactAddress(event.target.value); setContactCode(''); setError(''); setContactMessage(''); })}/></div></div> : <>
          <div className="auth-code-destination"><div><span>验证码接收地址</span><strong>{contactAddress.trim()}</strong></div><button type="button" disabled={busy} onClick={() => changeForm(() => { setContactReceipt(null); setContactCode(''); setContactMessage(''); setError(''); })}>修改地址</button></div>
          <div className="auth-field"><label htmlFor={`${ids}-contact-code`}>验证码</label><div className="auth-code-row"><div className="auth-control"><input ref={contactCodeInput} id={`${ids}-contact-code`} inputMode="numeric" autoComplete="one-time-code" data-voice-ignore pattern="[0-9]{6}" maxLength={6} value={contactCode} disabled={busy || contactExpired} onChange={event => changeForm(() => setContactCode(event.target.value.replace(/\D/g, '')))}/></div><button type="button" className="auth-code-send" disabled={busy || contactSeconds > 0} onClick={() => void sendContactCode()}>{contactSeconds > 0 ? `${contactSeconds} 秒后重发` : '重新获取'}</button></div></div>
          {contactExpired && <p className="auth-hint auth-hint-warn" role="status">验证码已过期，请重新获取。</p>}
        </>}
        <p className="auth-hint">仅支持已绑定的账号。首次使用请先注册，再到个人中心绑定邮箱或手机。</p>
        {contactMessage && <p className="auth-hint" role="status">{contactMessage}</p>}
      </> : <><div className="auth-field">
        <label htmlFor={`${ids}-name`}>账户名</label>
        <div className="auth-control">
          {icons.user}
          <input id={`${ids}-name`} autoFocus={!register} autoComplete="username" value={name} disabled={busy} onChange={(event) => changeForm(() => setName(event.target.value))} maxLength={80} placeholder="例如：李工" />
        </div>
      </div>

      <div className="auth-field">
        <label htmlFor={`${ids}-password`}>密码</label>
        <div className="auth-control has-toggle">
          {icons.lock}
          <input id={`${ids}-password`} data-voice-ignore type={showPassword ? "text" : "password"} autoComplete={needsConfirm ? "new-password" : "current-password"}
            value={password} disabled={busy} onChange={(event) => changeForm(() => setPassword(event.target.value))} placeholder={needsConfirm ? "输入新密码" : "输入密码"} />
          <button type="button" className="auth-eye" disabled={busy} aria-label={showPassword ? "隐藏密码" : "显示密码"} onClick={() => setShowPassword((value) => !value)}>
            {showPassword ? icons.eyeOff : icons.eye}
          </button>
        </div>
      </div>

      {needsConfirm && (
        <div className="auth-field">
          <label htmlFor={`${ids}-confirm`}>再输一次密码</label>
          <div className="auth-control">
            {icons.lock}
            <input id={`${ids}-confirm`} type={showPassword ? "text" : "password"} autoComplete="new-password" value={confirm} disabled={busy} onChange={(event) => changeForm(() => setConfirm(event.target.value))} />
          </div>
          {confirm.length > 0 && confirm !== password && <span className="auth-hint auth-hint-warn">两次输入的密码不一致</span>}
        </div>
      )}
      </>}

      {error && <p className="auth-error" role="alert">{error}</p>}
      <button type="submit" className="auth-submit" disabled={busy || contactLogin && (contactExpired || !contactReceipt && contactSeconds > 0)}>
        {busy ? contactLogin ? contactReceipt ? '正在登录…' : '正在发送…' : "请稍候…" : setup ? "创建并进入" : register ? (code ? "创建账号并加入" : "创建账号") : contactLogin && !contactReceipt ? contactSeconds > 0 ? `${contactSeconds} 秒后重发` : '获取验证码' : "登录"}
      </button>
      {page && !setup && (
        <p className="auth-switch">
          {register ? "已经有账号了？" : "收到邀请码？"}
          <button type="button" disabled={busy} onClick={() => { setTab(register ? "login" : "register"); resetContact('password'); }}>{register ? "返回登录" : "注册新账号"}</button>
        </p>
      )}
      {setup && <p className="auth-note">账号和作品保存在当前工作室。</p>}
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
        <AuthForm mode="login" variant="dialog" onDone={onDone} />
      </DialogContent>
    </Dialog>
  );
}

export function AuthGate({ children }: { children: ReactNode }) {
  const [phase, setPhaseState] = useState<Phase>({ kind: "loading" });
  const phaseRef = useRef({ phase, epoch: 0 });
  const externalSessionRead=useRef(0);
  // Update the epoch immediately, before React renders another account or phase.
  // Late permission responses must not touch that newer account's state.
  const setPhase = useCallback((update: Phase | ((current: Phase) => Phase)) => {
    const current = phaseRef.current;
    const next = typeof update === 'function' ? update(current.phase) : update;
    if (next === current.phase) return;
    phaseRef.current = { phase: next, epoch: current.epoch + 1 };
    setPhaseState(next);
  }, []);
  const developerRefresh = useRef<ReturnType<typeof createDeveloperSessionRefresh> | null>(null);
  if (!developerRefresh.current) developerRefresh.current = createDeveloperSessionRefresh({
    current: () => {
      const { phase: current, epoch } = phaseRef.current;
      return current.kind === 'ready' || current.kind === 'expired' ? { session: current.session, epoch, ready: current.kind === 'ready' } : null;
    },
    load: readDeveloperSession,
    apply: grant => setPhase(current => {
      if (current.kind !== 'ready') return current;
      if (grant.expired) return { kind: 'expired', session: current.session };
      if (current.session.developer === grant.developer) return current;
      return { kind: 'ready', session: { ...current.session, developer: grant.developer } };
    }),
  });
  const refreshDeveloperAccess = useCallback(() => developerRefresh.current!(), []);

  const resolve = useCallback(async () => {
    setPhase({ kind: "loading" });
    const epoch=phaseRef.current.epoch;
    try {
      const session = await currentSession();
      if(phaseRef.current.epoch!==epoch)return;
      if (session) {
        setPhase({ kind: "ready", session });
        return;
      }
      if (devSessionAccess.enabled) {
        const restored = await devSessionAccess.restore();
        if(phaseRef.current.epoch!==epoch)return;
        if (restored) {
          setPhase({ kind: 'ready', session: restored });
          return;
        }
        // 自动登录只对本机回环可用；从其他机器访问时落到手动登录/初始化。
      }
      const status = await authStatus();
      if(phaseRef.current.epoch!==epoch)return;
      setPhase({ kind: status.needsSetup ? "setup" : "login" });
    } catch (failure) {
      if(phaseRef.current.epoch!==epoch)return;
      if(failure instanceof OrafoApiError && failure.code==='auth_scope_changed')return;
      const network = readBrowserNetworkSignal();
      setPhase({
        kind: "offline",
        title: connectivityFailureTitle(network),
        message: shownError(failure, connectivityFailureMessage(network)),
      });
    }
  }, []);

  useEffect(() => {
    void resolve();
  }, [resolve]);

  useEffect(() => onUnauthorized(() => setPhase((current) => (current.kind === "ready" ? { kind: "expired", session: current.session } : current))), []);
  useEffect(() => onDevSession(session => { activateSessionScope(session); setPhase({ kind: 'ready', session }); }), []);
  useEffect(()=>onExternalSessionChange(()=>{
    const read=++externalSessionRead.current;
    setPhase(current=>current.kind==='ready'?{kind:'expired',session:current.session}:current);
    const epoch=phaseRef.current.epoch;
    void currentSession().then(session=>{
      if(read!==externalSessionRead.current||phaseRef.current.epoch!==epoch)return;
      if(session)setPhase({kind:'ready',session});
      else {clearSessionScope();setPhase({kind:'login'});}
    }).catch(()=>{/* Keep the old view suspended until the account can be verified. */});
  }),[setPhase]);
  useEffect(() => {
    const refresh = () => { if (phaseRef.current.phase.kind === 'ready') void refreshDeveloperAccess().catch(() => undefined); };
    const visible = () => { if (document.visibilityState === 'visible') refresh(); };
    window.addEventListener('focus', refresh);
    document.addEventListener('visibilitychange', visible);
    return () => { window.removeEventListener('focus', refresh); document.removeEventListener('visibilitychange', visible); };
  }, [refreshDeveloperAccess]);

  const signOutFrame = (): SessionSignOutFrame => {
    const current=phaseRef.current, scope=getSessionScope();
    return { epoch:current.epoch, identity:current.phase.kind==='ready'||current.phase.kind==='expired'?sessionIdentity(current.phase.session):null, generation:scope.generation, anonymous:scope.phase==='anonymous' };
  };
  const signOut = useCallback(async (expected: SessionSignOutFrame) => {
    await runSessionSignOut(expected,signOutFrame,logout,()=>setPhase({kind:'login'}));
  }, []);

  if (phase.kind === "ready" || phase.kind === "expired") {
    const renderedSignOutFrame=signOutFrame();
    return (
      <SessionContext.Provider key={sessionIdentity(phase.session)} value={{ session: phase.kind === 'expired' ? expiredDeveloperSession(phase.session) : phase.session, signOut:()=>signOut(renderedSignOutFrame), refreshDeveloperAccess }}>
        <div style={{display:phase.kind==='expired'?'none':'contents'}} aria-hidden={phase.kind==='expired'?true:undefined}>{children}</div>
        {phase.kind === 'expired' && devSessionAccess.enabled && <div role="status" className="auth-dev-recovery" style={{ position: 'fixed', bottom: 16, left: '50%', transform: 'translateX(-50%)', zIndex: 100, background: '#20352b', color: '#dcf5e8', border: '1px solid #a9f3d533', borderRadius: 8, padding: '12px 16px', fontSize: 12 }}><span>开发账户暂时未连接，当前修改会保留。</span><button type="button" style={{ marginLeft: 12, color: '#a9f3d5' }} onClick={() => { void devSessionAccess.restore(); }}>恢复连接</button></div>}
        {phase.kind === "expired" && !devSessionAccess.enabled && (
          <SessionReauthentication onDone={(session) => setPhase({ kind: "ready", session })} />
        )}
      </SessionContext.Provider>
    );
  }
  return (
    <main className="auth-screen auth-entry">
      <div className="auth-shell">
        <BrandPanel />
        <section className="auth-panel">
          {phase.kind === "loading" && (
            <div className="auth-loading" role="status">
              <span className="auth-spinner" aria-hidden="true" />
              <p className="auth-status">正在连接本机服务…</p>
            </div>
          )}
          {phase.kind === "offline" && (
            <div className="auth-card">
              <BrandMark compact />
              <header className="auth-head">
                <h1>{phase.title}</h1>
                <p>{phase.message}</p>
              </header>
              <button type="button" className="auth-submit" onClick={() => void resolve()}>重试</button>
            </div>
          )}
          {(phase.kind === "setup" || phase.kind === "login") && <AuthForm mode={phase.kind} onDone={(session) => setPhase({ kind: "ready", session })} />}
        </section>
      </div>
    </main>
  );
}
