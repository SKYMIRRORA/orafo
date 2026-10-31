import { ArrowLeft } from "lucide-react";
import { getMockBot } from "@/lib/orafo/bot-list-store";
import "./bot-list.css";

export function BotDetailShell(props: { botId: string; onBack: () => void }) {
  const bot = getMockBot(props.botId);
  const title = bot?.name ?? "Bot 详情";
  return (
    <div className="bot-detail" data-bot-detail-kind={bot ? "shell" : "missing"}>
      <button type="button" className="bot-detail-back" onClick={props.onBack}>
        <ArrowLeft size={14} aria-hidden="true" />返回 Bot 列表
      </button>
      <h1>{title}</h1>
      {bot?.roleBrief && <p>{bot.roleBrief}</p>}
      <p>会话与任务板由后续切片提供（mod-5）。本页仅为可点入的诚实占位壳。</p>
      {!bot && <p role="status">未找到该 Bot；可返回列表查看现有项。</p>}
    </div>
  );
}
