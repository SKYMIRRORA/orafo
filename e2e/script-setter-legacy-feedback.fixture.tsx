import { StrictMode, useEffect, useRef, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { NodePrompt } from '@legacy-setter/node-prompt';

declare global { interface Window { legacySetterFixture: { calls: string[]; reject: () => void; reopen: () => void } } }
function Fixture() {
  const [busy, setBusy] = useState(false), [error, setError] = useState(''), [intent, setIntent] = useState(0);
  const calls = useRef<string[]>([]);
  useEffect(() => { window.legacySetterFixture = { calls: calls.current, reject: () => { setBusy(false); setError('当前文字通道暂未就绪，设定仍保留。'); }, reopen: () => setIntent(value => value + 1) }; }, []);
  const props = { nodeId: 'synthetic-script', title: '剧本', kind: 'script' as const, value: '', onChange: () => {}, onGenerate: () => {}, onOpenScript: () => {}, layoutToken: 'fixture', scriptSetterKey: intent,
    scriptBusy: busy, scriptError: error, onScriptAsk: (text: string) => { calls.current.push(text); setError(''); setBusy(true); } };
  return <main className="workspace-v2"><NodePrompt {...props} /></main>;
}
createRoot(document.getElementById('root')!).render(<StrictMode><Fixture /></StrictMode>);
