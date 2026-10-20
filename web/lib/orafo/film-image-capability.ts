import type { Project } from "@/lib/studio";
import type { Capability, ImageCapabilityId } from "./runtime";

export type FilmImageChannel = { id?: ImageCapabilityId; model: string };
export const hasFilmImageContinuity = (project: Project) => [...project.characters, ...project.scenes, ...project.shots].some(card => card.filmContinuity?.schemaVersion === 1);

/** New typed film jobs prefer the configured reference-capable model. Existing
 * Runs are immutable and generic jobs retain the omitted legacy route. */
export function defaultFilmImageCapability(project: Project, capabilities: Capability[]): ImageCapabilityId | undefined {
  if (!hasFilmImageContinuity(project)) return undefined;
  return capabilities.some(cap => cap.id === "image.multireference" && cap.available) ? "image.multireference" : capabilities.some(cap => cap.id === "image.generate" && cap.available) ? "image.generate" : undefined;
}

export function filmImageChannel(capabilities: Capability[], id: ImageCapabilityId | undefined, referenceCounts: number[]): FilmImageChannel {
  if (id !== undefined && !["image.generate", "image.multireference"].includes(id)) throw new Error("图片制作通道无效，未发送请求。");
  if (referenceCounts.some(count => !Number.isSafeInteger(count) || count < 0 || count > 3)) throw new Error("本批实际参考数量不受支持，未发送请求。");
  if (id === "image.generate" && referenceCounts.some(count => count > 0)) throw new Error("本镜使用已采用参考，必须选择支持参考图的制作通道，未发送请求。");
  const routes = [...new Set(referenceCounts.map(count => id ?? (count ? "image.multireference" : "image.generate")))];
  const selected = routes.map(route => {
    const cap = capabilities.find(cap => cap.id === route && cap.available);
    if (!cap?.model?.trim()) throw new Error("所选图片模型尚未就绪，未发送请求。");
    return `${cap.model}（${route === "image.multireference" ? "支持参考图" : "无参考图"}）`;
  });
  return { ...(id ? { id } : {}), model: selected.join(" / ") };
}
