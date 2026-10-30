import './workspace-list-controls.css';
export function WorkspacePager({ current, pages, total, onPage, disabled = false }: {current:number;pages:number;total:number;onPage:(page:number)=>void;disabled?:boolean}) {
  if (pages < 2) return null;
  return <nav className="workspace-pager" aria-label="列表分页"><button type="button" disabled={disabled || current <= 1} onClick={()=>onPage(current-1)}>上一页</button><span role="status">第 {current} / {pages} 页 · {total} 项</span><button type="button" disabled={disabled || current >= pages} onClick={()=>onPage(current+1)}>下一页</button></nav>;
}
export function WorkspaceLoading({ label, cards = false }: {label:string;cards?:boolean}) {
  return <div className={`workspace-loading${cards?' is-cards':''}`} role="status"><span className="sr-only">{label}</span>{Array.from({length:cards?6:5},(_,i)=><div key={i} aria-hidden="true"><i/><span/><span/></div>)}</div>;
}
