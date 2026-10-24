import { useEffect, useState } from "react";
import { toast } from "sonner";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { FunctionHelp } from './function-help';
import { OrafoApiError } from "@/lib/orafo/http";
import { shownError } from "@/lib/orafo/shown-error";
import { formatConsoleTime } from "@/lib/orafo/platform-console";
import {
  ROLE_LABEL,
  accessKeyNameError,
  createInvitation,
  issueAccessKey,
  listAccessKeys,
  listInvitations,
  listMembers,
  revokeAccessKey,
  revokeInvitation,
  updateMember,
  type AccessKey,
  type CreatedInvitation,
  type InvitationRow,
  type InviteRole,
  type IssuedAccessKey,
  type MemberRole,
  type WorkspaceMember,
} from "@/lib/orafo/account-access";
import "./account-access.css";

function failure(error: unknown, fallback: string) {
  if (error instanceof OrafoApiError && (error.status === 403 || error.code === "forbidden")) return "只有所有者可以做这一步";
  return shownError(error, fallback);
}

function keyState(key: AccessKey, now: number) {
  if (key.revokedAt) return "已停用";
  const expires = Date.parse(key.expiresAt);
  if (Number.isFinite(expires) && expires <= now) return "已过期";
  return key.scope === "read" ? "只读" : "可写";
}

export function AccessKeyDialog(props: { open: boolean; owner: boolean; onOpenChange: (open: boolean) => void }) {
  const [keys, setKeys] = useState<AccessKey[] | null>(null);
  const [issued, setIssued] = useState<IssuedAccessKey | null>(null);
  const [name, setName] = useState("");
  const [scope, setScope] = useState<"read" | "write">("read");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!props.open) {
      setIssued(null);
      return;
    }
    let cancel = false;
    setError("");
    listAccessKeys().then((list) => { if (!cancel) setKeys(list); }).catch((reason) => { if (!cancel) setError(failure(reason, "密钥暂时没有读出来")); });
    return () => { cancel = true; };
  }, [props.open]);

  async function issue() {
    const invalid = accessKeyNameError(name);
    if (invalid || busy) {
      setError(invalid);
      return;
    }
    setBusy(true);
    setError("");
    try {
      const next = await issueAccessKey(name, scope);
      setIssued(next);
      setName("");
      setKeys((current) => [next, ...(current ?? []).filter((item) => item.id !== next.id)]);
    } catch (reason) {
      setError(failure(reason, "密钥没有签发，可以再试一次"));
    } finally {
      setBusy(false);
    }
  }

  async function revoke(id: string) {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      const revoked = await revokeAccessKey(id);
      if (!revoked) {
        setError("这把密钥已经不在当前账户里");
        return;
      }
      setKeys((current) => current?.map((item) => item.id === id ? { ...item, revokedAt: new Date().toISOString() } : item) ?? null);
      if (issued?.id === id) setIssued(null);
    } catch (reason) {
      setError(failure(reason, "停用没有完成，可以再试一次"));
    } finally {
      setBusy(false);
    }
  }

  async function copySecret() {
    if (!issued) return;
    try {
      await navigator.clipboard.writeText(issued.token);
      toast.success("密钥已复制，请马上收好");
    } catch {
      toast.error("复制失败，请在框里手动选中");
    }
  }

  return <Dialog open={props.open} onOpenChange={props.onOpenChange}>
    <DialogContent className="account-access-dialog">
      <DialogHeader>
        <div style={{display:'flex',alignItems:'center',justifyContent:'space-between',gap:8,paddingRight:32}}><DialogTitle>Access key</DialogTitle><FunctionHelp topic="access-keys" /></div>
        <DialogDescription>用来让脚本以你的身份访问这个工作室。密钥只在创建时出现一次，30 天后失效。</DialogDescription>
      </DialogHeader>
      {error && <p className="account-access-error" role="alert">{error}</p>}
      {issued && <div className="account-secret"><strong>新密钥</strong><input readOnly aria-label="新签发的密钥" value={issued.token} /><button type="button" className="secondary-button" onClick={() => void copySecret()}>复制密钥</button></div>}
      <div className="account-access-list" aria-label="已有密钥">{keys === null ? !error && <p className="account-access-note">正在读取密钥</p> : keys.length ? keys.map((key) => <div className="account-access-row" key={key.id}><div><strong>{key.name}</strong><small>{keyState(key, Date.now())} · {formatConsoleTime(key.expiresAt)} 到期</small></div>{!key.revokedAt && <button type="button" disabled={busy} onClick={() => void revoke(key.id)}>停用</button>}</div>) : <p className="account-access-note">还没有密钥。</p>}</div>
      <form className="account-access-form" onSubmit={(event) => { event.preventDefault(); void issue(); }}>
        <label>名称<input aria-label="密钥名称" data-voice-ignore maxLength={40} value={name} onChange={(event) => setName(event.target.value)} disabled={!props.owner || busy} /></label>
        <label>权限<select aria-label="密钥权限" value={scope} onChange={(event) => setScope(event.target.value === "write" ? "write" : "read")} disabled={!props.owner || busy}><option value="read">只读</option><option value="write">可写</option></select></label>
        <div className="account-access-actions"><button type="submit" className="primary-button" disabled={!props.owner || busy}>{busy ? "正在处理…" : "签发密钥"}</button></div>
        {!props.owner && <p className="account-access-note">只有所有者可以签发新密钥。你可以停用自己名下已有的密钥。</p>}
      </form>
    </DialogContent>
  </Dialog>;
}

export function WorkspaceTeamDialog(props: { open: boolean; owner: boolean; onOpenChange: (open: boolean) => void }) {
  const [members, setMembers] = useState<WorkspaceMember[] | null>(null);
  const [invitations, setInvitations] = useState<InvitationRow[] | "forbidden" | null>(null);
  const [created, setCreated] = useState<CreatedInvitation | null>(null);
  const [role, setRole] = useState<InviteRole>("editor");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!props.open) {
      setCreated(null);
      return;
    }
    let cancel = false;
    setError("");
    listMembers().then((list) => { if (!cancel) setMembers(list); }).catch((reason) => { if (!cancel) setError(failure(reason, "成员暂时没有读出来")); });
    listInvitations().then((list) => { if (!cancel) setInvitations(list); }).catch((reason) => {
      if (cancel) return;
      if (reason instanceof OrafoApiError && (reason.status === 403 || reason.code === "forbidden")) setInvitations("forbidden");
      else setError(failure(reason, "邀请暂时没有读出来"));
    });
    return () => { cancel = true; };
  }, [props.open]);

  async function invite() {
    if (!props.owner || busy) return;
    setBusy(true);
    setError("");
    try {
      const next = await createInvitation(role);
      setCreated(next);
      setInvitations((current) => current === "forbidden" || current === null ? [next.invitation] : [next.invitation, ...current.filter((item) => item.id !== next.invitation.id)]);
    } catch (reason) {
      setError(failure(reason, "邀请没有发出，可以再试一次"));
    } finally {
      setBusy(false);
    }
  }

  async function copyLink() {
    if (!created) return;
    try {
      await navigator.clipboard.writeText(new URL(created.acceptPath, location.origin).toString());
      toast.success("邀请链接已复制");
    } catch {
      toast.error("复制失败，请在框里手动选中");
    }
  }

  async function changeMember(person: WorkspaceMember, patch: { role?: MemberRole; disabled?: boolean }) {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      const next = await updateMember(person.id, { ...patch, expectedRevision: person.revision });
      setMembers((current) => current?.map((item) => item.id === next.id ? next : item) ?? null);
    } catch (reason) {
      setError(failure(reason, "成员没有改成，请刷新后再试"));
      const fresh = await listMembers().catch(() => null);
      if (fresh) setMembers(fresh);
    } finally {
      setBusy(false);
    }
  }

  async function withdraw(id: string) {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await revokeInvitation(id);
      setInvitations((current) => Array.isArray(current) ? current.map((item) => item.id === id ? { ...item, status: "revoked" } : item) : current);
      if (created?.invitation.id === id) setCreated(null);
    } catch (reason) {
      setError(failure(reason, "邀请没有收回，可以再试一次"));
    } finally {
      setBusy(false);
    }
  }

  const inviteRows = Array.isArray(invitations) ? invitations : [];
  return <Dialog open={props.open} onOpenChange={props.onOpenChange}>
    <DialogContent className="account-access-dialog">
      <DialogHeader>
        <div style={{display:'flex',alignItems:'center',justifyContent:'space-between',gap:8,paddingRight:32}}><DialogTitle>工作室成员</DialogTitle><FunctionHelp topic="team" /></div>
        <DialogDescription>这里管理当前工作室的成员。新的工作室还不能从这里另开，可以邀请编辑、审核或查看加入。</DialogDescription>
      </DialogHeader>
      {error && <p className="account-access-error" role="alert">{error}</p>}
      {created && <div className="account-secret"><strong>邀请链接只出现这一次</strong><input readOnly aria-label="邀请链接" value={new URL(created.acceptPath, location.origin).toString()} /><button type="button" className="secondary-button" onClick={() => void copyLink()}>复制链接</button></div>}
      <div className="account-access-list" aria-label="成员">{members === null ? !error && <p className="account-access-note">正在读取成员</p> : members?.map((person) => <div className="account-access-row" key={person.id}><div><strong>{person.name}</strong><small>{person.disabled ? "已停用" : ROLE_LABEL[person.role]}</small></div>{props.owner && <div className="account-access-actions"><select aria-label={`${person.name}的角色`} value={person.role} disabled={busy || person.disabled} onChange={(event) => { const next = event.target.value; if (next === "owner" || next === "editor" || next === "reviewer" || next === "viewer") void changeMember(person, { role: next }); }}>{Object.entries(ROLE_LABEL).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select><button type="button" disabled={busy} onClick={() => void changeMember(person, { disabled: !person.disabled })}>{person.disabled ? "恢复" : "停用"}</button></div>}</div>)}</div>
      {props.owner ? <>
        <div className="account-access-list" aria-label="邀请">{inviteRows.length === 0 ? <p className="account-access-note">还没有邀请。链接 72 小时内有效。</p> : inviteRows.map((item) => <div className="account-access-row" key={item.id}><div><strong>{ROLE_LABEL[item.role]}邀请</strong><small>{{ active: "可使用", used: "已使用", revoked: "已收回", expired: "已过期" }[item.status]} · {formatConsoleTime(item.expiresAt)}</small></div>{item.status === "active" && <button type="button" disabled={busy} onClick={() => void withdraw(item.id)}>收回</button>}</div>)}</div>
        <form className="account-access-form" onSubmit={(event) => { event.preventDefault(); void invite(); }}>
          <label>邀请角色<select aria-label="邀请角色" value={role} onChange={(event) => setRole(event.target.value as InviteRole)} disabled={busy}><option value="editor">编辑</option><option value="reviewer">审核</option><option value="viewer">查看</option></select></label>
          <div className="account-access-actions"><button type="submit" className="primary-button" disabled={busy}>{busy ? "正在处理…" : "发出邀请"}</button></div>
        </form>
      </> : invitations === "forbidden" ? <p className="account-access-note">只有所有者可以邀请新成员。</p> : invitations === null && !error ? <p className="account-access-note">正在确认邀请权限。</p> : null}
    </DialogContent>
  </Dialog>;
}
