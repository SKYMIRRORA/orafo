/** An accepted handoff survives leaving the page; it never owns later navigation. */
export async function finishNovelEpisodeNavigation<T extends { projectId: string }>(input: {
  isCurrent: () => boolean;
  prepare: () => Promise<T>;
  refresh: () => Promise<unknown>;
  navigate: (result: T) => void;
}): Promise<boolean> {
  if (!input.isCurrent()) return false;
  const result = await input.prepare();
  if (!input.isCurrent()) return false;
  await input.refresh();
  if (!input.isCurrent()) return false;
  input.navigate(result);
  return true;
}
