/** A25-N04: pure-read expand/collapse — state copy, aria-expanded, and panel visibility must agree.
 * Does not judge body completeness, excerpt-vs-full, or content selection.
 */

export type ReadExpandCopy = {
  /** Shown while the associated read panel is collapsed. */
  whenCollapsed: string;
  /** Shown while the associated read panel is expanded. */
  whenExpanded: string;
};

export type ReadExpandPresentation = {
  stateCopy: string;
  ariaExpanded: boolean;
  /** True when the associated read panel should be shown / open. */
  panelExpanded: boolean;
};

/** Single source for the expand triad from the actual open boolean. */
export function readExpandPresentation(
  expanded: boolean,
  copy: ReadExpandCopy,
): ReadExpandPresentation {
  return {
    stateCopy: expanded ? copy.whenExpanded : copy.whenCollapsed,
    ariaExpanded: expanded,
    panelExpanded: expanded,
  };
}
