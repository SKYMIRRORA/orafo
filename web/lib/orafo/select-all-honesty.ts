/** A24-N04: select-all control state must match the contract visible selectable domain.
 * zero selected → unchecked; partial → indeterminate; all selectable selected → checked.
 * Zero selectable items → none (never established/checked).
 * Does not change permission/selectable rules or cross-page scope.
 */

export type SelectAllControlState = 'none' | 'unchecked' | 'indeterminate' | 'checked';

/** Honest select-all state over a fixed list of selectable keys (current visible domain). */
export function selectAllControlState(
  selectableKeys: readonly string[],
  selected: ReadonlySet<string> | readonly string[],
): SelectAllControlState {
  if (selectableKeys.length === 0) return 'none';
  const selectedSet = selected instanceof Set ? selected : new Set(selected);
  let selectedCount = 0;
  for (const key of selectableKeys) {
    if (selectedSet.has(key)) selectedCount += 1;
  }
  if (selectedCount === 0) return 'unchecked';
  if (selectedCount === selectableKeys.length) return 'checked';
  return 'indeterminate';
}

export function selectAllIsChecked(state: SelectAllControlState): boolean {
  return state === 'checked';
}

export function selectAllIsIndeterminate(state: SelectAllControlState): boolean {
  return state === 'indeterminate';
}
