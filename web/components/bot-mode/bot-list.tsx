import { useEffect, useState } from "react";
import { Bot, CircleAlert, Plus, RefreshCw } from "lucide-react";
import {
  botGoalsEmptyNote,
  botListEmptyNote,
  botListFailureMessage,
  botListKindFromResult,
  type BotGoalItem,
  type BotListItem,
  type BotListKind,
} from "@/lib/orafo/bot-list-honesty";
import { loadBotList } from "@/lib/orafo/bot-list-store";
import "./bot-list.css";

export type BotListProps = {
  onOpenBot: (id: string) => void;
  onCreateGoal?: () => void;
  onOpenAdmin?: () => void;
  /** Optional current/selected bot id for list row visual state. */
  selectedBotId?: string;
};

export function BotList(props: BotListProps) {
  const [bots, setBots] = useState<BotListItem[]>([]);
  const [goals, setGoals] = useState<BotGoalItem[]>([]);
  const [kind, setKind] = useState<BotListKind | "loading">("loading");
  const [version, setVersion] = useState(0);

  useEffect(() => {
    let cancel = false;
    setKind("loading");
    void loadBotList().then((result) => {
      if (cancel) return;
      if (result.status === "ok") {
        setBots(result.bots);
        setGoals(result.goals);
      } else {
        setBots([]);
        setGoals([]);
      }
      setKind(botListKindFromResult(result));
    }).catch(() => {
      if (!cancel) {
        setBots([]);
        setGoals([]);
        setKind("load-error");
      }
    });
    return () => { cancel = true; };
  }, [version]);

  const refresh = () => setVersion((value) => value + 1);
  const createGoal = () => {
    if (props.onCreateGoal) props.onCreateGoal();
  };
  const failKind = kind === "unauthorized" || kind === "forbidden" || kind === "load-error" ? kind : null;
  const listReady = kind !== "loading";

  return (
    <div className="bot-list" data-bot-list-kind={kind} data-list-kind={kind} data-bots-kind={kind} aria-busy={kind === "loading"}>
      <header className="bot-list-header">
        <div>
          <h1>我的 Bot</h1>
          <p>派发、监督与验收个人助手目标</p>
        </div>
        <div className="bot-list-actions">
          <button type="button" className="bot-list-cta" onClick={createGoal}>
            <Plus size={16} aria-hidden="true" />新建目标
          </button>
          <button type="button" disabled={kind === "loading"} onClick={refresh}>
            <RefreshCw size={14} aria-hidden="true" />{kind === "loading" ? "读取中" : "刷新"}
          </button>
        </div>
      </header>

      {failKind && (
        <div className="bot-list-feedback" role="alert" data-bots-kind={failKind} data-list-kind={failKind}>
          <CircleAlert size={18} aria-hidden="true" />
          <div>
            <strong>Bot 列表未能读取</strong>
            <p>{botListFailureMessage(failKind)}</p>
          </div>
          <button type="button" disabled={kind === "loading"} onClick={refresh}>重新读取</button>
        </div>
      )}

      <div className="bot-list-layout">
        <section className="bot-list-main" aria-labelledby="bot-list-main-title">
          <h2 id="bot-list-main-title">Bot</h2>
          {kind === "loading" && (
            <div className="bot-list-loading" role="status">正在读取 Bot 列表</div>
          )}
          {listReady && !failKind && bots.length === 0 && (
            <div className="bot-list-empty" role="status" data-bots-kind="empty" data-list-kind="empty">
              <span className="bot-list-empty-icon"><Bot size={24} aria-hidden="true" /></span>
              <h3>还没有 Bot</h3>
              <p>{botListEmptyNote()}</p>
              <button type="button" className="bot-list-cta" onClick={createGoal}><Plus size={16} aria-hidden="true" />新建目标</button>
            </div>
          )}
          {listReady && !failKind && bots.length > 0 && (
            <ul className="bot-list-cards">
              {bots.map((bot) => (
                <li key={bot.id}>
                  <button
                    type="button"
                    className={bot.id === props.selectedBotId ? "bot-list-card is-selected" : "bot-list-card"}
                    aria-current={bot.id === props.selectedBotId ? "true" : undefined}
                    onClick={() => props.onOpenBot(bot.id)}
                  >
                    <strong>{bot.name}</strong>
                    <span>{bot.roleBrief}</span>
                    <em>{bot.inProgressCount > 0 ? `${bot.inProgressCount} 项进行中` : "暂无进行中目标"}</em>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </section>

        <aside className="bot-list-side" aria-labelledby="bot-list-side-title">
          <h2 id="bot-list-side-title">近期目标</h2>
          {listReady && !failKind && goals.length === 0 && (
            <p className="bot-list-side-empty" role="status" data-goals-kind="empty">{botGoalsEmptyNote()}</p>
          )}
          {listReady && !failKind && goals.length > 0 && (
            <ul className="bot-list-goals">
              {goals.map((goal) => (
                <li key={goal.id}>
                  <strong>{goal.title}</strong>
                  <span>{goal.status === "pending-review" ? "待审" : "进行中"}</span>
                </li>
              ))}
            </ul>
          )}
          {failKind && <p className="bot-list-side-empty" role="status">列表未读到时不展示目标。</p>}
          <button type="button" className="bot-list-admin-link" onClick={() => props.onOpenAdmin?.()}>Bot 管理（尚未开放）</button>
        </aside>
      </div>
    </div>
  );
}
