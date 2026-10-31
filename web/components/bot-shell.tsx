"use client";
import { useState, type FormEvent, type ReactNode } from 'react';
import { StudioShellModeSwitch } from '@/components/studio-shell-mode-switch';
import type { BotRoute, StudioShellMode } from '@/lib/orafo/studio-shell-mode';

function goHash(hash: string) {
  history.pushState(null, '', hash);
  window.dispatchEvent(new HashChangeEvent('hashchange'));
}

function ShellChrome(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  children: ReactNode;
}) {
  return (
    <>
      <StudioShellModeSwitch mode={props.shellMode} onChange={props.onShellMode} />
      {props.children}
    </>
  );
}

/** P1-D: #bot-admin empty shell — empty ≠ fail ≠ 401/403. No permanent tip. */
function BotAdminShell(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
}) {
  return (
    <section data-bot-route="admin" aria-label="助手管理">
      <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode}>
        <header>
          <h1>助手管理</h1>
        </header>
        <div className="empty-state" role="status" data-empty-state="empty">
          <h2>暂无助手</h2>
          <p>管理队列为空。这不是读取失败，也不是权限不足。</p>
          <div className="empty-state-actions">
            <button type="button" className="primary-button" onClick={() => goHash('#bot-admin/bots/new')}>
              新建助手
            </button>
            <button type="button" className="secondary-button" onClick={() => goHash('#bot')}>
              返回列表
            </button>
          </div>
        </div>
      </ShellChrome>
    </section>
  );
}

type CreateSubmitState = 'idle' | 'not-wired';

/** P1-D: create-bot form placeholder — local fields only; no fake backend success. */
function BotAdminCreateForm(props: {
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
}) {
  const [name, setName] = useState('');
  const [summary, setSummary] = useState('');
  const [submitState, setSubmitState] = useState<CreateSubmitState>('idle');

  const onSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    // Honest: create API not wired. Never pretend success.
    setSubmitState('not-wired');
  };

  return (
    <section data-bot-route="admin-new" aria-label="新建助手">
      <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode}>
        <header>
          <h1>新建助手</h1>
        </header>
        <form onSubmit={onSubmit} data-bot-admin-create="">
          <label>
            <span>名称</span>
            <input
              type="text"
              name="name"
              value={name}
              onChange={event => {
                setName(event.target.value);
                if (submitState !== 'idle') setSubmitState('idle');
              }}
              autoComplete="off"
              required
            />
          </label>
          <label>
            <span>简介</span>
            <textarea
              name="summary"
              value={summary}
              onChange={event => {
                setSummary(event.target.value);
                if (submitState !== 'idle') setSubmitState('idle');
              }}
              rows={3}
            />
          </label>
          <div className="empty-state-actions">
            <button type="submit" className="primary-button">提交</button>
            <button type="button" className="secondary-button" onClick={() => goHash('#bot-admin')}>
              返回管理
            </button>
          </div>
          {submitState === 'not-wired' && (
            <p role="status" data-create-state="not-wired">
              尚未接线。已记录本地填写内容，创建接口仍在核对中，不会假装创建成功。
            </p>
          )}
        </form>
      </ShellChrome>
    </section>
  );
}

export function BotShell(props: {
  route: BotRoute;
  shellMode: StudioShellMode;
  onShellMode: (mode: StudioShellMode) => void;
  onOpenBotHome?: () => void;
}) {
  if (props.route.kind === 'admin') {
    return <BotAdminShell shellMode={props.shellMode} onShellMode={props.onShellMode} />;
  }

  if (props.route.kind === 'admin-new') {
    return <BotAdminCreateForm shellMode={props.shellMode} onShellMode={props.onShellMode} />;
  }

  if (props.route.kind === 'not-open') {
    return (
      <section data-bot-route="not-open" aria-label="尚未开放">
        <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode}>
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
      <ShellChrome shellMode={props.shellMode} onShellMode={props.onShellMode}>
        <div role="status" data-empty-state="pending-list">
          <h1>助手</h1>
          <p>列表即将接入</p>
          <div className="empty-state-actions">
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
