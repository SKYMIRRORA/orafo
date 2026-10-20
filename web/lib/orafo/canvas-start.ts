import type { Project, Shot, StoryCard } from "@/lib/studio";

const hasText = (value: string | undefined) => !!value?.trim();
const hasCardContent = (card: StoryCard | Shot) => hasText(card.prompt) || hasText(card.image) || hasText(card.takeId) || !!card.messages?.length || !!card.generation;
const atDefault = (position: StoryCard["position"], x: number, y: number) => !position || position.x === x && position.y === y;

// Old projects deliberately stay in their saved view. Only a newly marked blank
// project can conceal its unchanged backing cards behind the start controls.
export function isCanvasStart(project: Project): boolean {
  const studio = project.script.scriptStudio;
  if (studio?.canvasStarted !== false) return false;
  if (hasText(project.prompt) || hasText(project.cover) || project.references?.length) return false;
  if (project.characters.length || project.scenes.length || project.shots.length !== 1) return false;
  if (hasCardContent(project.script) || project.script.title !== "故事" || !atDefault(project.script.position, 24, 24)) return false;
  if (hasText(studio.pendingInstruction) || studio.paintFirst || studio.reveal || studio.issues.length) return false;
  if (Object.values(studio.nodeSessions ?? {}).some(session => session.messages.length || session.proposal || session.issues.length)) return false;
  if (studio.conversationHistory?.length) return false;
  if (Object.values(project.workbook ?? {}).some(hasText)) return false;

  const shot = project.shots[0];
  if (hasCardContent(shot) || hasText(shot.notes) || shot.characters?.length || shot.scenes?.length || !atDefault(shot.position, 0, 200)) return false;
  if (shot.title !== (shot.kind === "poster" ? "主图" : "01")) return false;
  // Poster snapshots normalize these display-only fields to 4 / 固定镜头.
  if (shot.duration !== 5 && !(shot.kind === "poster" && shot.duration === 4)) return false;
  if (shot.movement !== "缓慢推进" && shot.movement !== "固定镜头") return false;
  return ![shot.layout, ...Object.values(shot.layouts ?? {})].some(layout => layout?.elements.length);
}

/** The blank start hides one untouched shot. Adding a real node should not reveal that shot. */
export function dropBlankPlaceholder(project: Project): Project {
  if (!isCanvasStart(project)) return project;
  return { ...project, shots: [] };
}

const DEFAULT_SCRIPT_TITLES = new Set(["故事", "剧本", "脚本", "脚本生成器"]);

/** A leftover blank「主图 / 01」should not sit beside the node the author actually added. */
export function hiddenBlankShot(project: Project, shot: Shot) {
  if (project.shots.length < 2) return false;
  if (hasCardContent(shot) || hasText(shot.notes) || shot.characters?.length || shot.scenes?.length) return false;
  if (shot.title !== (shot.kind === "poster" ? "主图" : "01")) return false;
  if (shot.duration !== 5 && !(shot.kind === "poster" && shot.duration === 4)) return false;
  if (shot.movement !== "缓慢推进" && shot.movement !== "固定镜头") return false;
  return ![shot.layout, ...Object.values(shot.layouts ?? {})].some(layout => layout?.elements.length);
}

/** An empty default story stays off the board while other nodes are present.
 *  When those nodes are gone it comes back, so the stage is not an empty black field. */
export function scriptCardVisible(project: Project) {
  const script = project.script;
  if (script.scriptStudio?.onCanvas) return true;
  if (hasCardContent(script)) return true;
  if (!DEFAULT_SCRIPT_TITLES.has(script.title.trim() || "故事")) return true;
  return project.characters.length + project.scenes.length + project.shots.filter(shot => !hiddenBlankShot(project, shot)).length === 0;
}
