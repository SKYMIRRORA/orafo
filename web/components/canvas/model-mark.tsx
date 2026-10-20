import { Hexagon } from "lucide-react";
import { modelIconKnockout, modelIconSrc, resolveModelIcon, type ModelIconSource } from "@/lib/orafo/model-icon";
import "./model-mark.css";

export function ModelMark({ model, size = 16 }: { model: ModelIconSource; size?: number }) {
  const icon = resolveModelIcon(model);
  if (!icon) return <Hexagon size={size} strokeWidth={1.75} />;
  return <img className={modelIconKnockout(icon) ? "model-brand-mark is-knockout" : "model-brand-mark"} src={modelIconSrc(icon)} alt="" width={size} height={size} draggable={false} />;
}
