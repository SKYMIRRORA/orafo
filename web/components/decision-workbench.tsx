import { useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { useSession } from './auth-gate';
import type { ManagedModel } from '@/lib/orafo/model-catalog';
import type { ProjectRow } from '@/lib/orafo/types';
import { listProjectRows } from '@/lib/orafo/projects';
import { buildDecisionIntent, DecisionNotSubmittedError, decisionError, parseDecisionInput, parseDecisionIntent, quoteDecision, readDecision, submitDecision, type DecisionIntent, type DecisionQuote, type DecisionReceipt } from '@/lib/orafo/decision-runtime';
import './decision-workbench.css';
import { getSessionScope, onSessionScope } from '@/lib/orafo/session-scope';

const subscribeDecisionSession = (listener: () => void) => onSessionScope(() => listener());

const exampleState = '{\n  "candidate": "请填写需要判断的实际材料",\n  "goal": "请填写判断标准"\n}';
const exampleQuestions = '{\n  "meets_goal": {\n    "type": "noul",\n    "instructions": "材料是否满足给定标准？"\n  }\n}';

export default function DecisionWorkbench({ model }: { model: ManagedModel }) {
  const { session } = useSession();
  const sessionScope = useSyncExternalStore(subscribeDecisionSession, getSessionScope, getSessionScope);
  const writable = session.role === 'owner' || session.role === 'editor';
  const identity = `${session.workspace.id}:${session.user.id}`;
  const key = `orafo:decision:v1:${identity}:${model.id}`;
  const viewKey = `${key}:${sessionScope.generation}`;
  const [projects, setProjects] = useState<ProjectRow[]>([]);
  const [projectId, setProjectId] = useState('');
  const [goal, setGoal] = useState('判断给定材料是否满足明确标准');
  const [state, setState] = useState(exampleState);
  const [questions, setQuestions] = useState(exampleQuestions);
  const [quoted, setQuoted] = useState<{ quote: DecisionQuote; state: string; questions: string; goal: string; projectId: string }>();
  const [intent, setIntent] = useState<DecisionIntent>();
  const [receipt, setReceipt] = useState<DecisionReceipt>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [storageFailed, setStorageFailed] = useState(false);
  const lock = useRef<string | null>(null), epoch = useRef(0);
  const currentKey = useRef(viewKey); currentKey.current = viewKey;
  const project = projects.find(row => row.id === projectId);
  const journal = { read: () => localStorage.getItem(key), write: (value: string) => localStorage.setItem(key, value) };
  useEffect(() => {
    const current = ++epoch.current;
    setIntent(undefined); setReceipt(undefined); setQuoted(undefined); setProjects([]); setError(''); setStorageFailed(false); setBusy(false);
    setProjectId(''); setGoal('判断给定材料是否满足明确标准'); setState(exampleState); setQuestions(exampleQuestions);
    try {
      const pending = localStorage.getItem(key);
      if (pending) {
        const original = parseDecisionIntent(pending);
        if (original.identity !== identity || original.modelId !== model.id) throw new Error('原决策请求与当前账号或模型不一致。');
        setIntent(original); setProjectId(original.projectId); setGoal(original.goal); setState(JSON.stringify(original.decision.state, null, 2)); setQuestions(JSON.stringify(original.decision.questions, null, 2));
        void readDecision(original).then(value => { if (epoch.current === current) setReceipt(value); }).catch(cause => { if (epoch.current === current) setError(decisionError(cause)); });
      } else {
        const raw = localStorage.getItem(`${key}:draft`);
        if (raw) {
          const draft = JSON.parse(raw) as { projectId: string; goal: string; state: string; questions: string };
          if (typeof draft.projectId !== 'string' || typeof draft.goal !== 'string' || typeof draft.state !== 'string' || typeof draft.questions !== 'string') throw new Error('原决策草稿无法完整读取。');
          setProjectId(draft.projectId); setGoal(draft.goal); setState(draft.state); setQuestions(draft.questions);
        }
      }
    } catch (cause) { setStorageFailed(true); setError(decisionError(cause)); }
    void listProjectRows('active').then(rows => { if (epoch.current === current) setProjects(rows); }).catch(cause => { if (epoch.current === current) setError(decisionError(cause)); });
    return () => { epoch.current++; };
  }, [key, identity, model.id, sessionScope.generation]);
  function edit(field: 'projectId' | 'goal' | 'state' | 'questions', value: string) {
    if (intent || busy) return;
    const draft = { projectId, goal, state, questions, [field]: value };
    ({ projectId: setProjectId, goal: setGoal, state: setState, questions: setQuestions })[field](value);
    setQuoted(undefined);
    try { localStorage.setItem(`${key}:draft`, JSON.stringify(draft)); } catch { setStorageFailed(true); setError('无法保存决策草稿，请保留当前文字；本次不能派发。'); }
  }
  async function action(work: () => Promise<void>) {
    if (lock.current === viewKey) return;
    const originalKey = viewKey;
    lock.current = originalKey; setBusy(true); setError('');
    try { await work(); } catch (cause) { if (currentKey.current === originalKey) setError(decisionError(cause)); }
    finally { if (lock.current === originalKey) lock.current = null; if (currentKey.current === originalKey) setBusy(false); }
  }
  function prepareQuote() {
    void action(async () => {
      if (!project || storageFailed || intent) return;
      const input = parseDecisionInput(state, questions);
      const quote = await quoteDecision(identity, project.id, project.branchId, input);
      const upstream = model.upstream || model.configuredModel;
      const matches = upstream ? quote.model === upstream : model.patterns?.some(pattern => model.nameRule === 1 ? quote.model.startsWith(pattern) : quote.model === pattern);
      if (!matches || model.status !== 1) throw new Error('当前决策通道与所选模型不一致，未更换模型或派发。');
      if (currentKey.current === viewKey) setQuoted({ quote, state, questions, goal, projectId });
    });
  }
  function confirm() {
    void action(async () => {
      if (!writable || !quoted || !project || intent || storageFailed || quoted.state !== state || quoted.questions !== questions || quoted.goal !== goal || quoted.projectId !== projectId) return;
      const original = buildDecisionIntent({ identity, modelId: model.id, projectId, branchId: project.branchId, goal, decision: parseDecisionInput(state, questions), quote: quoted.quote });
      setIntent(original);
      try {
        const value = await submitDecision(original, journal);
        if (currentKey.current === viewKey) setReceipt(value);
      } catch (cause) {
        if (currentKey.current === viewKey) {
          const saved = journal.read();
          if (saved) setIntent(parseDecisionIntent(saved));
          else if (cause instanceof DecisionNotSubmittedError) setIntent(undefined);
        }
        throw cause;
      }
    });
  }
  const attempt = receipt?.attempts[0];
  const result = attempt?.result?.decision ?? receipt?.run.result?.decision;
  const ended = receipt && ['succeeded', 'failed', 'cancelled'].includes(receipt.run.state) && attempt?.status !== 'unknown_outcome';
  return <section className="decision-workbench" aria-label="独立决策工作台">
    <header><h3>判断材料，保留原始答案</h3><p>填写材料和具名问题，先核对本次报价，再确认一次独立运行。答案供你判断和使用。</p></header>
    <label>所属工程<select value={projectId} disabled={!!intent || busy} onChange={event => edit('projectId', event.target.value)}><option value="">请选择已有工程</option>{projects.map(row => <option key={row.id} value={row.id}>{row.name}</option>)}</select></label>
    {intent && !project && <p>原工程 {intent.projectId}。可在原权限下读取任务。</p>}
    <label>本次判断目标<input value={goal} disabled={!!intent || busy} onChange={event => edit('goal', event.target.value)} /></label>
    <div className="decision-workbench-inputs"><label>判断材料 state<textarea rows={9} value={state} disabled={!!intent || busy} spellCheck={false} onChange={event => edit('state', event.target.value)} /></label><label>具名问题 questions<textarea rows={9} value={questions} disabled={!!intent || busy} spellCheck={false} onChange={event => edit('questions', event.target.value)} /></label></div>
    <details><summary>问题怎么填</summary><p>noul 回答是否满足标准的概率；choice 的 criteria 填写选项及说明；score 的 criteria 填写从低到高的等级说明。一次最多16个问题。</p></details>
    {error && <p role="alert">{error}</p>}
    {!intent && <div className="decision-workbench-actions"><button type="button" disabled={busy || !project || !goal.trim() || model.status !== 1 || storageFailed} onClick={prepareQuote}>{busy ? '正在核对…' : '查看本次报价'}</button></div>}
    {quoted && !intent && <div className="decision-workbench-quote"><p>本次最多冻结 <strong>{quoted.quote.credits} 积分</strong>，一个请求。模型 {quoted.quote.model}，价格版本 {quoted.quote.version}。</p><p>成功且报告用量时按原费率结算；未报告用量时结算本次冻结上限。未确认的结果保留冻结与原编号。</p>{!writable && <p>当前身份只读，请由工程编辑者确认运行。</p>}<button type="button" disabled={busy || storageFailed || !writable} onClick={confirm}>确认本次 {quoted.quote.credits} 积分并运行</button></div>}
    {intent && <div className="decision-workbench-receipt"><p>原运行 <code>{intent.id}</code></p><p>状态 {receipt?.run.state ?? '尚未核对'}{attempt ? `，执行 ${attempt.status}` : ''}</p>{attempt && <p>原执行 <code>{attempt.operationId}</code></p>}{attempt?.error && <p>{attempt.error.certainty === 'unknown_outcome' ? '供应商结果尚未确认，请保留本次编号并核对原回执。' : '原请求已保留，未产生可用答案。'}</p>}<button type="button" disabled={busy} onClick={() => void action(async () => { const value = await readDecision(intent); if (currentKey.current === viewKey) setReceipt(value); })}>读取原任务</button>{ended && <button type="button" disabled={busy} onClick={() => { try { localStorage.setItem(`${key}:${intent.id}`, JSON.stringify(intent)); localStorage.removeItem(key); setIntent(undefined); setReceipt(undefined); setQuoted(undefined); } catch { setError('无法保留原任务记录，暂不开始下一次。'); } }}>保留本次记录，准备下一次判断</button>}</div>}
    {result && <div className="decision-workbench-result"><h4>原始结构化答案</h4><p>模型 {result.model}。{result.usage_reported ? `供应商报告输入 ${result.input_tokens} tokens。` : '供应商未报告输入用量。'}</p><pre>{JSON.stringify(result.answers, null, 2)}</pre></div>}
  </section>;
}
