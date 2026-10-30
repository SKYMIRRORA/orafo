/** Decide whether a library usage row can focus a canvas card after opening its project. */
export type LibraryUsageLocateSource = {
  kind: string;
  project: { id: string; name: string };
  entity?: { id: string; title: string };
  take?: { id: string; selected: boolean };
  clip?: { trackName: string; startTick: number; durationTick: number; timebase: number };
};

const CARD_ID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Entity id from usage-impact that can be focused on the canvas after open. */
export function libraryUsageFocusCardId(use: LibraryUsageLocateSource): string | null {
  const id = use.entity?.id?.trim();
  return id && CARD_ID.test(id) ? id : null;
}

/** Honest secondary label: locate when possible, otherwise open-project-only. */
export function libraryUsageOpenHint(use: LibraryUsageLocateSource): string {
  if (libraryUsageFocusCardId(use)) {
    return "打开并定位到画布卡片";
  }
  return "仅打开所属项目（无可用卡片定位）";
}
