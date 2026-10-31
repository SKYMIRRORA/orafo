import { ArrowLeft } from "lucide-react";
import "./bot-list.css";

/** P0-B: #bot-admin is PA P1-D — honest unavailable only. No tip/banner. */
export function BotAdminUnavailable(props: { onBack: () => void }) {
  return (
    <div className="bot-detail" data-bot-admin-kind="unavailable">
      <button type="button" className="bot-detail-back" onClick={props.onBack}>
        <ArrowLeft size={14} aria-hidden="true" />返回 Bot 列表
      </button>
      <h1>Bot 管理</h1>
      <p role="status">尚未开放。</p>
    </div>
  );
}
