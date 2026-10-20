"use client";

import { useSyncExternalStore } from "react";
import { DORMANT_HOOKS, HOOK_GROUPS, getHookSnapshot, latestHookNote, setHookEnabled, setHooksDisabled, subscribeHooks, type ActiveHookEvent } from "@/lib/orafo/agent-hooks";

function clock(at: number) {
 const delta = Date.now() - at;
 if (delta < 60_000) return "刚刚";
 return new Date(at).toLocaleTimeString("zh-CN", { hour: "2-digit", minute: "2-digit" });
}

function HookSwitch({ on, label, pressed }: { on: boolean; label: string; pressed: () => void }) {
 return <button type="button" role="switch" aria-checked={on} aria-label={label} className={on ? "hook-switch is-on" : "hook-switch"} onClick={pressed}><span><i /></span></button>;
}

export function HooksSettings() {
 const view = useSyncExternalStore(subscribeHooks, getHookSnapshot, getHookSnapshot);
 return <section className="hook-settings" aria-label="Hooks">
  <div className="hook-master">
   <div>
    <strong>启用 Hooks</strong>
    <p>关闭后，列表里的时机都不再通知。配置还在。删除确认和出图照常进行。</p>
   </div>
   <HookSwitch on={!view.disableAllHooks} label="启用 Hooks" pressed={() => setHooksDisabled(!view.disableAllHooks)} />
  </div>
  <p className="hook-lead">时机与 Claude Code 相同。对话、工作流、工具各自走到自己的场合，跟 Claude Desktop 一样，到不了的时机不会假装在跑。command、http、mcp_tool、prompt、agent 这几种外部处理，创作助手目前不会执行。</p>
  {view.disableAllHooks ? <p className="hook-paused">Hooks 已关闭。下面的开关仍记住各自的选择。</p> : null}
  {HOOK_GROUPS.map(group => <section key={group.id} aria-label={group.label}>
   <h3>{group.label}</h3>
   <ul>
    {group.events.map(event => {
     const on = view.enabled[event.id];
     const last = latestHookNote(event.id);
     return <li key={event.id} className={view.disableAllHooks ? "hook-row is-paused" : "hook-row"} data-hook={event.id}>
      <div>
       <strong>{event.id}</strong>
       <span>{event.name}</span>
       <p>{event.when}</p>
       <small>{event.surfaces.join(" · ")}</small>
       {last ? <small className="hook-last">最近 · {last.surface} · {clock(last.at)} · {last.detail}</small> : null}
      </div>
      <HookSwitch on={on} label={`启用 ${event.id}`} pressed={() => setHookEnabled(event.id as ActiveHookEvent, !on)} />
     </li>;
    })}
   </ul>
  </section>)}
  <details className="hook-dormant">
   <summary>还有 {DORMANT_HOOKS.length} 个时机，本工作室还不会触发</summary>
   <p>这些名称与 Claude Code、Claude Desktop 对齐。这里没有命令行准备、上下文压缩、工作树或 MCP 询问，所以不能打开。</p>
   <ul>{DORMANT_HOOKS.map(event => <li key={event.id}><strong>{event.id}</strong><span>{event.when}</span></li>)}</ul>
  </details>
 </section>;
}
