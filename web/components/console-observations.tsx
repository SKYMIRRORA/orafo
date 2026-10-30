import { useEffect, useState } from 'react';
import { assetVerificationText, feeObservationText, queueObservationText, workerObservationText, type ConsoleObservationPacket } from '@/lib/orafo/console-observations';

export function ConsoleObservations({ packet }: { packet: ConsoleObservationPacket | null }) {
  const [now, setNow] = useState(() => performance.now());
  useEffect(() => { const timer = setInterval(() => setNow(performance.now()), 10_000); return () => clearInterval(timer); }, []);
  if (!packet) return <article className="platform-observations"><h2>观测尚不可读</h2><p>队列等待、原费用分录与工作进程采样本次未知。请刷新后重新核对；不会用上一次成功采样顶替。</p></article>;
  const data = packet.data;
  const elapsed = Math.max(0, now - packet.requestedMonotonic);
  return <section className="platform-observations" aria-label="持久运行观测">
    <h2>持久运行观测</h2><p>服务器采样：<time>{data.serverObservedAt}</time>。有界样本：当前工作室本人最近最多 {data.runLimit} 个运行、{data.attemptLimit} 个尝试，不代表全量记录或费用总额。</p>
    <h3>工作进程</h3><p>最近最多100笔通用worker采样；独立专用worker未接入时状态未知。进程每15秒尝试采样，以服务器时点加本页经过时间计算{data.heartbeatStaleSeconds}秒有效窗。过期只表示缺少新采样，不能断言已停止。</p>
    {data.workers.length === 0 ? <p>没有持久心跳，当前工作进程状态未知。</p> : <ul>{data.workers.map(worker => <li key={worker.instanceId}><strong>{workerObservationText(data, worker, elapsed)}</strong><p>原进程 <code>{worker.instanceId}</code> · 最后采样 {worker.lastObservedAt}</p><p>{worker.queues.join(' · ')}</p></li>)}</ul>}
    <h3>首次队列等待与原费用</h3><p>等待仅计算接受运行到首次 running 状态事件，属于工作流等待，不是供应商响应耗时。费用是原账本分录，不能据此认定供应商最终账单。未知结果继续查询原ID。</p>
    {data.runs.length === 0 ? <p>本次范围未读到运行；不代表全部工作室或全部历史。</p> : data.runs.map(run => <details key={run.runId}><summary><code>{run.runId}</code> · {run.state} · {queueObservationText(run)}</summary>{run.attempts.length === 0 ? <p>未读到原尝试或费用分录，费用未知。</p> : <ul>{run.attempts.map(attempt => <li key={attempt.operationId}><code>{attempt.operationId}</code><p>第{attempt.step}步 · {attempt.status} · 尝试记录 {attempt.recordedAt}</p><p>{feeObservationText(attempt)}</p><p>原价目 {attempt.priceVersion ?? '未记录'} · 原SKU {attempt.sku ?? '未记录'}</p></li>)}</ul>}</details>)}
    <h3>备份</h3><p>未接入已完成且核验过的备份回执，备份时点未知。此页不以目录修改时间认定有效备份，也不发起恢复。</p>
    <h4>素材清单核验</h4><p>最近最多10份当前数据身份及工作室的核验回执，仅证明所提供清单的本地字节，不证明全库、全资产覆盖或可恢复。此页只读，不启动备份或核验。</p>
    {!data.assetVerifications?.length ? <p>尚无素材清单核验回执。</p> : <ul>{data.assetVerifications.map(receipt => <li key={receipt.receiptId}><strong>{assetVerificationText(receipt)}</strong><p>原核验 <code>{receipt.receiptId}</code> · {receipt.recordCount} 条记录 / {receipt.objectCount} 个对象 / {receipt.totalBytes} 字节</p><p>记录时刻 <time>{receipt.startedAt}</time> · 核验终态时刻 <time>{receipt.finishedAt ?? '尚未记录'}</time></p></li>)}</ul>}
  </section>;
}
