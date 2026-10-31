import { describe, expect, it } from 'vitest';
import {
  selectAllControlState,
  selectAllIsChecked,
  selectAllIsIndeterminate,
} from './select-all-honesty';

describe('selectAllControlState', () => {
  it('returns none when there are zero selectable keys (never checked)', () => {
    expect(selectAllControlState([], ['a'])).toBe('none');
    expect(selectAllIsChecked('none')).toBe(false);
    expect(selectAllIsIndeterminate('none')).toBe(false);
  });

  it('returns unchecked when domain has items but none are selected', () => {
    expect(selectAllControlState(['a', 'b'], [])).toBe('unchecked');
    expect(selectAllControlState(['a', 'b'], new Set())).toBe('unchecked');
  });

  it('returns indeterminate for a partial selection within the domain', () => {
    expect(selectAllControlState(['a', 'b', 'c'], ['b'])).toBe('indeterminate');
    expect(selectAllIsIndeterminate(selectAllControlState(['a', 'b'], ['a']))).toBe(true);
  });

  it('returns checked only when every selectable key is selected', () => {
    expect(selectAllControlState(['a', 'b'], ['a', 'b', 'z'])).toBe('checked');
    expect(selectAllIsChecked(selectAllControlState(['x'], new Set(['x'])))).toBe(true);
  });

  it('ignores selected keys outside the visible selectable domain', () => {
    // hidden/off-page selection must not make the control look fully checked
    expect(selectAllControlState(['a', 'b'], ['z', 'y'])).toBe('unchecked');
    expect(selectAllControlState(['a', 'b'], ['a', 'z'])).toBe('indeterminate');
  });
});
