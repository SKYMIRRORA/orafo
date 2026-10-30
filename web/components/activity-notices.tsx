import { useEffect, useState } from "react";
import { Activity, ArrowUpRight, CircleAlert, Plus, RefreshCw } from "lucide-react";
import { activityNotices, formatConsoleTime, loadPlatformConsole, type ActivityNotice } from "@/lib/orafo/platform-console";
import { toast } from "sonner";
import "./activity-notices.css";

export function ActivityNotices(props: { onOpen: (projectId: string) => void; onCreate: () => void }) {
  const [items, setItems] = useState<ActivityNotice[] | null>(null);
  const [note, setNote] = useState("");
  const [error, setError] = useState(false);
  const [loading, setLoading] = useState(true);
  const [version, setVersion] = useState(0);

  useEffect(() => {
    let cancel = false;
    setLoading(true);
    setError(false);
    loadPlatformConsole().then((snapshot) => {
      if (cancel) return;
      setItems(activityNotices(snapshot.runs));
      setNote([snapshot.projectNote, snapshot.runNote].filter(Boolean).join("。"));
    }).catch(() => { if (!cancel) setError(true); }).finally(() => { if (!cancel) setLoading(false); });
    return () => { cancel = true; };
  }, [version]);

  const refresh = () => setVersion(value => value + 1);
  return <div className="activity-notices" aria-busy={loading}>
    <div className="activity-toolbar"><span>{items?.length ? `最近 ${items.length} 条制作动态` : "当前工作室的近期制作"}</span><button type="button" disabled={loading} onClick={refresh}><RefreshCw size={14}/>{loading ? "读取中" : "刷新动态"}</button></div>
    {error && <div className="activity-feedback" role="alert"><CircleAlert size={18}/><div><strong>创作动态暂时无法读取</strong><p>请检查连接后重试。</p></div><button type="button" disabled={loading} onClick={refresh}>重新读取</button></div>}
    {!error && note && <div className="activity-feedback is-note" role="status"><CircleAlert size={16}/><p>{note}</p><button type="button" disabled={loading} onClick={refresh}>重新读取</button></div>}
    {loading && items === null && <div className="activity-loading" role="status"><span className="sr-only">正在读取创作动态</span>{[0, 1, 2].map(index => <div className="activity-skeleton" key={index} aria-hidden="true"><i/><div><span/><span/></div></div>)}</div>}
    {!loading && !error && items?.length === 0 && <div className="activity-empty"><span className="activity-empty-icon"><Activity size={24}/></span><h3>{note ? "暂未读到制作记录" : "还没有制作动态"}</h3><p>{note ? "可以重新读取，或回到项目查看已有记录。" : "开始一次创作后，在这里回看近期进展，并继续处理对应项目。"}</p><button type="button" onClick={props.onCreate}><Plus size={16}/>新建创作</button></div>}
    {!!items?.length && <div className="activity-list">{items.map(item => {
      const unknown = item.outcome === "unknown";
      const open = () => {
        props.onOpen(item.projectId);
        if (unknown) {
          const guide = item.detail.trim() || "请打开原项目核对任务与运行记录；这里不会重发或重试制作。";
          toast.message("核对原任务", { description: guide });
        }
      };
      return <button type="button" key={item.id} onClick={open} aria-label={unknown ? `核对原任务：${item.projectName}` : `打开项目：${item.projectName}`}><span className="activity-run-icon" data-outcome={item.outcome}><Activity size={18}/></span><span className="activity-run-copy"><strong>{item.projectName}</strong><span className="activity-run-state" data-outcome={item.outcome}>{item.headline}</span><small>{item.detail}</small>{unknown && <span className="activity-run-action">核对原任务</span>}</span><span className="activity-run-meta"><time dateTime={item.at}>{formatConsoleTime(item.at)}</time><ArrowUpRight size={16}/></span></button>;
    })}</div>}
  </div>;
}
