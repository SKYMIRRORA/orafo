import type { KeyboardEvent } from 'react';

/** Use the same click path for keyboard activation; never handle keys from an editor. */
export function tabListKeyDown(event: KeyboardEvent<HTMLElement>) {
  if (!(event.target instanceof HTMLElement) || event.target.getAttribute('role') !== 'tab') return;
  const tabs = [...event.currentTarget.querySelectorAll<HTMLButtonElement>('[role="tab"]')].filter(tab => !tab.disabled && tab.getClientRects().length > 0);
  const index = tabs.indexOf(event.target as HTMLButtonElement);
  if (index < 0) return;
  const next = event.key === 'Home' ? 0 : event.key === 'End' ? tabs.length - 1 : event.key === 'ArrowRight' ? (index + 1) % tabs.length : event.key === 'ArrowLeft' ? (index - 1 + tabs.length) % tabs.length : -1;
  if (next < 0) return;
  event.preventDefault(); tabs[next]?.focus(); tabs[next]?.click();
}
