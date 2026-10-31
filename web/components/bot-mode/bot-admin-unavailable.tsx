import { ArrowLeft } from "lucide-react";
import "./bot-list.css";

/** P0-B: #bot-admin is PA P1-D — honest unavailable only. */
export function BotAdminUnavailable(props: { onBack: () => void }) {
  return (
    <div className="bot-detail" data-bot-admin-kind="unavailable">
      <button type="button" className="bot-detail-back" onClick={props.onBack}>
        <ArrowLeft size={14} aria-hidden="true" />返回 Bot 列表
      </button>
      <h1>Bot 管理</h1>
      <p>尚未开放。管理员建管入口由后续切片（PA P1-D）提供；本批不实现管理台。</p>
    </div>
  );
}
