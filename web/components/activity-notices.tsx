import { useEffect, useState } from "react";
import { activityNotices, formatConsoleTime, loadPlatformConsole, type ActivityNotice } from "@/lib/orafo/platform-console";
import "./account-access.css";

export function ActivityNotices(props: { onOpen: (projectId: string) => void; onCreate: () => void }) {
  const [items, setItems] = useState<ActivityNotice[] | null>(null);
  const [note, setNote] = useState("");
  const [error, setError] = useState(false);

  useEffect(() => {
    let cancel = false;
    loadPlatformConsole().then((snapshot) => {
      if (cancel) return;
      setItems(activityNotices(snapshot.runs));
      setNote([snapshot.projectNote, snapshot.runNote].filter(Boolean).join("。"));
    }).catch(() => { if (!cancel) setError(true); });
    return () => { cancel = true; };
  }, []);

  if (error) return <div className="activity-notices"><h3>创作动态没有读出来</h3><p>可以关掉再打开一次。</p></div>;
  if (!items) return <div className="activity-notices"><h3>正在读取创作动态</h3></div>;
  if (!items.length) return <div className="activity-notices"><h3>最近没有制作记录</h3><p>开始一次创作后，进行中和刚完成的记录会出现在这里。</p>{note && <p>{note}</p>}<button type="button" className="secondary-button" onClick={props.onCreate}>新建创作</button></div>;
  return <div className="activity-notices">{note && <p>{note}</p>}<div className="activity-list">{items.map((item) => <button type="button" key={item.id} onClick={() => props.onOpen(item.projectId)}><strong>{item.projectName}</strong><small>{item.headline} · {formatConsoleTime(item.at)}</small><small>{item.detail}</small></button>)}</div></div>;
}
