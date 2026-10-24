import { describe, expect, it } from 'vitest';
import { helpActionFromHref, helpActionHref, helpActions, isHelpActionId } from './help-actions';

describe('help action boundary', () => {
  it('accepts exactly registered actions, without route or identity arguments', () => {
    for (const id of Object.keys(helpActions)) {
      expect(isHelpActionId(id)).toBe(true);
      if (isHelpActionId(id)) expect(helpActionFromHref(helpActionHref(id))).toBe(id);
    }
    for (const href of [undefined, '', '#editor/private-project', '#orafo-open/__proto__', '#orafo-open/constructor', '#orafo-open/project.timeline?project=other', '#orafo-open/nav.messages/extra', '#orafo-open/nav%2ehome', 'javascript:alert(1)', 'https://example.test/#orafo-open/nav.home', '#orafo-open/nav.home\n', '#orafo-open/open.generate']) {
      expect(helpActionFromHref(href)).toBeNull();
    }
  });
  it('requires context for every project action and exposes no execution action', () => {
    for (const [id, action] of Object.entries(helpActions)) {
      expect(action.label.length).toBeGreaterThan(2);
      expect(action.project).toBe(id.startsWith('project.'));
      expect(id).not.toMatch(/generate|create-project|publish|pay|adopt|delete|archive-project/);
    }
  });
});
