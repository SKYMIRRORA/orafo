"use client";
import { useState, type FormEvent, type ReactNode } from 'react';
import { StudioShellModeSwitch } from '@/components/studio-shell-mode-switch';
import {
  BOT_ADMIN_CREATE_WIRING,
  resolveBotAdminCreateState,
} from '@/lib/orafo/bot-admin-create';
import {
  BOT_ADMIN_LIST_WIRING,
  resolveBotAdminListState,
} from '@/lib/orafo/bot-admin-list';
import {
  BOT_LOCAL_ASSISTANT_WIRING,
  resolveBotLocalAssistantState,
} from '@/lib/orafo/bot-local-assistant';
import type { BotRoute, StudioShellMode, StudioShellModePersistKind } from '@/lib/orafo/studio-shell-mode';

function goHash(hash: string) {
  history.pushState(null, '', hash);
  window.dispatchEvent(new HashChangeEvent('hashchange'));
}

function ShellChrome(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
  children: ReactNode;
}) {
  return (
    <>
      <StudioShellModeSwitch mode={props.shellMode} onChange={props.onShellMode} persistKind={props.persistKind} />
      {props.children}
    </>
  );
}

/** P1-D3: #bot-admin list/supervise — honest not-wired when list API absent. No permanent tip. */
function BotAdminShell(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
}) {
  const listUi = resolveBotAdminListState({ wiring: BOT_ADMIN_LIST_WIRING });

  return (
    <section data-bot-route="admin" aria-label="助手管理" data-list-wiring={BOT_ADMIN_LIST_WIRING}>
      <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind}>
        <header>
          <h1>助手管理</h1>
        </header>
        {listUi && (
          <div
            className="empty-state"
            role={listUi.role}
            data-empty-state={listUi.state}
            data-list-state={listUi.state}
          >
            <h2>{listUi.title}</h2>
            <p>{listUi.copy}</p>
            <div className="empty-state-actions">
              <button type="button" className="primary-button" onClick={() => goHash('#bot-admin/bots/new')}>
                新建助手
              </button>
              <button type="button" className="secondary-button" onClick={() => goHash('#bot')}>
                返回列表
              </button>
            </div>
          </div>
        )}
      </ShellChrome>
    </section>
  );
}

/** P1-D2: create form — honest stub when create API absent; disabled submit; no fake success. */
function BotAdminCreateForm(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
}) {
  const [name, setName] = useState('');
  const [summary, setSummary] = useState('');
  const createUi = resolveBotAdminCreateState({ wiring: BOT_ADMIN_CREATE_WIRING, name });

  const onSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    // Honest: create API not wired. Never pretend success / invent bot id.
  };

  return (
    <section data-bot-route="admin-new" aria-label="新建助手">
      <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind}>
        <header>
          <h1>新建助手</h1>
        </header>
        <form onSubmit={onSubmit} data-bot-admin-create="" data-create-wiring={BOT_ADMIN_CREATE_WIRING}>
          <label>
            <span>名称</span>
            <input
              type="text"
              name="name"
              value={name}
              onChange={event => setName(event.target.value)}
              autoComplete="off"
            />
          </label>
          <label>
            <span>简介</span>
            <textarea
              name="summary"
              value={summary}
              onChange={event => setSummary(event.target.value)}
              rows={3}
            />
          </label>
          <div className="empty-state-actions">
            <button
              type="submit"
              className="primary-button"
              disabled={!createUi.canSubmit}
              aria-disabled={!createUi.canSubmit}
            >
              提交
            </button>
            <button type="button" className="secondary-button" onClick={() => goHash('#bot-admin')}>
              返回管理
            </button>
          </div>
          {createUi.copy && (
            <p role="status" data-create-state={createUi.state}>
              {createUi.copy}
            </p>
          )}
        </form>
      </ShellChrome>
    </section>
  );
}


/** P1-D4: #bot/local-assistant — honest not-wired when PA hash entry absent. No permanent tip. */
function BotLocalAssistantShell(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
}) {
  const ui = resolveBotLocalAssistantState({ wiring: BOT_LOCAL_ASSISTANT_WIRING });

  return (
    <section
      data-bot-route="local-assistant"
      aria-label="本机助手"
      data-local-assistant-wiring={BOT_LOCAL_ASSISTANT_WIRING}
    >
      <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind}>
        <header>
          <h1>本机助手</h1>
        </header>
        {ui && (
          <div
            className="empty-state"
            role={ui.role}
            data-empty-state={ui.state}
            data-local-assistant-state={ui.state}
          >
            <h2>{ui.title}</h2>
            <p>{ui.copy}</p>
            <div className="empty-state-actions">
              <button type="button" className="secondary-button" onClick={() => goHash('#bot')}>
                返回列表
              </button>
            </div>
          </div>
        )}
      </ShellChrome>
    </section>
  );
}

export function BotShell(props: {
  route: BotRoute;
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
  onOpenBotHome?: () => void;
}) {
  if (props.route.kind === 'admin') {
    return <BotAdminShell shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind} />;
  }

  if (props.route.kind === 'admin-new') {
    return <BotAdminCreateForm shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind} />;
  }

  if (props.route.kind === 'local-assistant') {
    return <BotLocalAssistantShell shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind} />;
  }

  if (props.route.kind === 'not-open') {
    return (
      <section data-bot-route="not-open" aria-label="尚未开放">
        <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind}>
          <div role="status">
            <h1>尚未开放</h1>
            <p>{props.route.hash}</p>
            {props.onOpenBotHome && (
              <button type="button" className="primary-button" onClick={props.onOpenBotHome}>返回助手</button>
            )}
          </div>
        </ShellChrome>
      </section>
    );
  }

  return (
    <section data-bot-route="list" aria-label="助手">
      <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode} persistKind={props.persistKind}>
        <div role="status" data-empty-state="pending-list">
          <h1>助手</h1>
          <p>列表即将接入</p>
          <div className="empty-state-actions">
            <button type="button" className="primary-button" onClick={() => goHash('#bot/local-assistant')}>
              本机助手
            </button>
            <button type="button" className="secondary-button" onClick={() => goHash('#bot-admin')}>
              助手管理
            </button>
          </div>
        </div>
      </ShellChrome>
    </section>
  );
}

/** Bot-mode #home entry: switch + enter #bot. No tip/banner. */
export function BotHomeEntry(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  persistKind?: StudioShellModePersistKind | null;
  onEnterBot: () => void;
}) {
  return (
    <div data-bot-home-entry="">
      <StudioShellModeSwitch mode={props.shellMode} onChange={props.onShellMode} persistKind={props.persistKind} />
      <section aria-label="助手入口">
        <h1>助手</h1>
        <button type="button" className="primary-button" onClick={props.onEnterBot}>进入助手</button>
      </section>
    </div>
  );
}