import { createContext, useContext, useEffect, useRef, type ReactNode } from 'react';
import { CircleHelp } from 'lucide-react';
import { helpTopics, type HelpTopicId } from '../lib/orafo/help-context';
import './function-help.css';

const HelpContext = createContext<((topic: HelpTopicId) => void) | null>(null);
const HelpOwner = createContext<{ signal: AbortSignal; isSuspended: () => boolean } | null>(null);
export function FunctionHelpOwner({ signal, isSuspended, children }: { signal: AbortSignal; isSuspended: () => boolean; children: ReactNode }) {
  return <HelpOwner.Provider value={{ signal, isSuspended }}>{children}</HelpOwner.Provider>;
}
/** Local operations survive help hiding; destroying their original frame still ends them. */
export function useHelpPreservedOperation(onDestroy: () => void) {
  const owner = useContext(HelpOwner);
  const latest = useRef(onDestroy); latest.current = onDestroy;
  const destroy = useRef(() => latest.current());
  useEffect(() => {
    const signal = owner?.signal, end = destroy.current;
    if (signal?.aborted) { end(); return; }
    signal?.removeEventListener('abort', end); signal?.addEventListener('abort', end, { once: true });
    return () => {
      if (owner?.isSuspended() && !signal?.aborted) return;
      signal?.removeEventListener('abort', end); end();
    };
  }, [owner?.signal]);
}
export function FunctionHelpProvider({ onOpen, children }: { onOpen: (topic: HelpTopicId) => void; children: ReactNode }) {
  return <HelpContext.Provider value={onOpen}>{children}</HelpContext.Provider>;
}
export function useFunctionHelp(topic: HelpTopicId, onOpen?: () => void) {
  const open = useContext(HelpContext);
  return open ? () => open(topic) : onOpen;
}
export function FunctionHelp({ topic, compact = false, className = '', onOpen }: { topic: HelpTopicId; compact?: boolean; className?: string; onOpen?: () => void }) {
  const open = useFunctionHelp(topic, onOpen);
  if (!open) return null;
  const label = `查看${helpTopics[topic].label}帮助`;
  return <button type="button" className={`function-help${compact ? ' is-compact' : ''} ${className}`} aria-label={label} title={label} data-help-topic={topic} onClick={open}><CircleHelp size={16} aria-hidden="true"/>{!compact && <span>帮助</span>}</button>;
}
