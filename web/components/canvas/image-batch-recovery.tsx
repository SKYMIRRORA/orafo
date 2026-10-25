import { useEffect, useRef, useState } from 'react';
import type { ProjectProduction } from '@/lib/orafo/production';
import { toast } from 'sonner';
import { getSessionScope } from '@/lib/orafo/session-scope';
import type { ImageBatchExport } from '@/lib/orafo/image-batch-journal';
import './image-batch-recovery.css';

export function ImageBatchRecovery({ production }: { production?: ProjectProduction }) {
  const [busy, setBusy] = useState<string | null>(null);
  const [exports, setExports] = useState<Record<string, ImageBatchExport>>({});
  const [saved, setSaved] = useState<Record<string, boolean>>({});
  const alive = useRef(true), current = useRef(production); current.current = production;
  useEffect(() => { alive.current = true; return () => { alive.current = false; }; }, []);
  const rows = production?.imageBatchRecoveries() ?? [];
  if (!rows.length) return null;
  return <aside className="image-batch-recovery" aria-label="原图片批次">
    {rows.map(row => <div key={row.cardId}><p>{row.message || '原图片批次结果待核对。只查询原编号，不再提交。'}</p>{row.batchId && <code>{row.batchId}</code>}{row.dismissible ? <button type="button" onClick={() => production?.dismissImageBatchNotice(row.cardId)}>知道了</button> : row.batchId && <button type="button" disabled={busy !== null} onClick={() => {
      const producer = production, generation = getSessionScope().generation;
      const valid = () => alive.current && current.current === producer && generation === getSessionScope().generation;
      setBusy(row.cardId);
      void producer?.recoverImageBatch(row.cardId).then(() => { if (valid()) toast.info('原批次已核对，继续跟踪原子任务；没有重新提交。'); }, cause => { if (valid()) toast.info(cause instanceof Error ? cause.message : '原批次尚未核对，原编号保留。'); }).finally(() => { if (valid()) setBusy(null); });
    }}>{busy === row.cardId ? '查询中…' : '查询原批次'}</button>}
    {row.archiveCount && <div className="image-batch-archive"><button type="button" disabled={busy !== null} onClick={() => {
      const producer = production, generation = getSessionScope().generation;
      const valid = () => alive.current && current.current === producer && generation === getSessionScope().generation;
      setBusy(row.cardId);
      void producer?.exportImageBatchTracking(row.cardId).then(exported => {
        if (!valid()) return;
        const url = URL.createObjectURL(new Blob([JSON.stringify(exported, null, 2)], { type: 'application/json;charset=utf-8' }));
        const anchor = document.createElement('a'); anchor.href = url; anchor.download = `orafo-image-batches-${row.cardId}.json`; anchor.click(); setTimeout(() => URL.revokeObjectURL(url), 1000);
        setExports(previous => ({ ...previous, [row.cardId]: exported })); setSaved(previous => ({ ...previous, [row.cardId]: false }));
      }, cause => { if (valid()) toast.info(cause instanceof Error ? cause.message : '批次记录暂不能安全导出。'); }).finally(() => { if (valid()) setBusy(null); });
    }}>下载批次记录（{row.archiveCount}）</button>
    {exports[row.cardId] && <><label><input type="checkbox" checked={saved[row.cardId] === true} onChange={event => setSaved(previous => ({ ...previous, [row.cardId]: event.target.checked }))} />已保存下载的批次记录</label><button type="button" disabled={busy !== null || !saved[row.cardId]} onClick={() => {
      const producer = production, generation = getSessionScope().generation;
      const valid = () => alive.current && current.current === producer && generation === getSessionScope().generation;
      setBusy(row.cardId);
      void producer?.retireImageBatchTracking(row.cardId, exports[row.cardId]).then(result => {
        if (!valid()) return;
        setExports(previous => { const next = { ...previous }; delete next[row.cardId]; return next; });
        toast.info(`已清理${result.retired}批本机跟踪，仍保留${result.remaining}批；原任务继续由服务器保存。`);
      }, cause => { if (valid()) toast.info(cause instanceof Error ? cause.message : '当前没有可安全清理的批次，原记录保留。'); }).finally(() => { if (valid()) setBusy(null); });
    }}>核对并清理已完成的本机跟踪</button></>}
    </div>}
    </div>)}
  </aside>;
}
