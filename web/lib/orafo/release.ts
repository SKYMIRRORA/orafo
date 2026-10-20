export type WebRelease = {
  release: string;
  commit: string;
  dirty: boolean | null;
  display: string;
};

export const webRelease: WebRelease = {
  release: __ORAFO_RELEASE__,
  commit: __ORAFO_COMMIT__,
  dirty: __ORAFO_DIRTY__,
  display: __ORAFO_DISPLAY__,
};
