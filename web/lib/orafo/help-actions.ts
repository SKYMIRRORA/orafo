import actions from '../../../docs/help/actions.json';

export const helpActions = actions;
export type HelpActionId = keyof typeof actions;
export type HelpNavigationResult = { ok: boolean; message?: string };
export const HELP_ACTION_PREFIX = '#orafo-open/';

export function isHelpActionId(value: string): value is HelpActionId {
  return Object.prototype.hasOwnProperty.call(actions, value);
}

/** Only local, fixed help actions. Never decode a route, project ID or URL. */
export function helpActionFromHref(href: string | undefined): HelpActionId | null {
  if (!href?.startsWith(HELP_ACTION_PREFIX)) return null;
  const id = href.slice(HELP_ACTION_PREFIX.length);
  return isHelpActionId(id) ? id : null;
}

export function helpActionHref(id: HelpActionId): string {
  return HELP_ACTION_PREFIX + id;
}
