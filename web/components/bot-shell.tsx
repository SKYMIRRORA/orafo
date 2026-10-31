"use client";
import { StudioShellModeSwitch } from '@/components/studio-shell-mode-switch';
import type { BotRoute, StudioShellMode } from '@/lib/orafo/studio-shell-mode';

export function BotShell(props: {
  route: BotRoute;
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  onOpenBotHome?: () => void;
}) {
  if (props.route.kind === 'not-open') {
    return (
      <section data-bot-route="not-open" aria-label="尚未开放">
        <StudioShellModeSwitch mode={props.shellMode} onChange={props.onShellMode} />
        <div role="status">
          <h1>尚未开放</h1>
          <p>{props.route.hash}</p>
          {props.onOpenBotHome && (
            <button type="button" className="primary-button" onClick={props.onOpenBotHome}>返回助手</button>
          )}
        </div>
      </section>
    );
  }

  return (
    <section data-bot-route="list" aria-label="助手">
      <StudioShellModeSwitch mode={props.shellMode} onChange={props.onShellMode} />
      <div role="status">
        <h1>助手</h1>
        <p>列表即将接入</p>
      </div>
    </section>
  );
}

/** Bot-mode #home entry: switch + enter #bot. No tip/banner. */
export function BotHomeEntry(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  onEnterBot: () => void;
}) {
  return (
    <div data-bot-home-entry="">
      <StudioShellModeSwitch mode={props.shellMode} onChange={props.onShellMode} />
      <section aria-label="助手入口">
        <h1>助手</h1>
        <button type="button" className="primary-button" onClick={props.onEnterBot}>进入助手</button>
      </section>
    </div>
  );
}
