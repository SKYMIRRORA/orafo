import { useEffect, useMemo, useState, type FormEvent } from "react";
import { acceptInvitation, accountFormError, inspectInvitation, readInviteToken, ROLE_LABEL, type InvitationPreview } from "@/lib/orafo/account-access";
import { shownError } from "@/lib/orafo/shown-error";
import "./account-access.css";

export default function InviteAccept() {
  const token = useMemo(() => readInviteToken(location.hash), []);
  const [preview, setPreview] = useState<InvitationPreview | null>(null);
  const [error, setError] = useState(token ? "" : "邀请链接不完整");
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!token) return;
    let cancel = false;
    inspectInvitation(token).then((next) => { if (!cancel) setPreview(next); }).catch((reason) => { if (!cancel) setError(shownError(reason, "邀请链接无效")); });
    return () => { cancel = true; };
  }, [token]);

  async function submit(event: FormEvent) {
    event.preventDefault();
    const invalid = accountFormError(name, password, confirm);
    if (invalid || busy || !token) {
      setError(invalid);
      return;
    }
    setBusy(true);
    setError("");
    try {
      await acceptInvitation({ token, name, password });
      location.assign("/");
    } catch (reason) {
      setError(shownError(reason, "没有加入工作室，可以再试一次"));
      setBusy(false);
    }
  }

  const closed = preview && preview.status !== "active";
  return <main className="auth-screen"><form className="auth-card" onSubmit={submit}>
    <h1>加入工作室</h1>
    {!preview && !error && <p>正在确认邀请</p>}
    {preview && <p>{preview.workspaceName} 邀请你以{ROLE_LABEL[preview.role] ?? "成员"}加入。已有账户请填写原来的密码。</p>}
    {closed && <p className="invite-status">这份邀请已经不能使用，请让所有者再发一次。</p>}
    <label className="auth-field"><span>名称</span><input autoFocus autoComplete="username" value={name} onChange={(event) => setName(event.target.value)} disabled={!preview || !!closed || busy} /></label>
    <label className="auth-field"><span>密码</span><input type="password" autoComplete="new-password" value={password} onChange={(event) => setPassword(event.target.value)} disabled={!preview || !!closed || busy} /></label>
    <label className="auth-field"><span>再输一次密码</span><input type="password" autoComplete="new-password" value={confirm} onChange={(event) => setConfirm(event.target.value)} disabled={!preview || !!closed || busy} /></label>
    {error && <p className="auth-error" role="alert">{error}</p>}
    <button type="submit" className="primary-button auth-submit" disabled={!preview || !!closed || busy}>{busy ? "正在加入…" : "加入并进入"}</button>
  </form></main>;
}
