import { useCallback, useSyncExternalStore } from "react";
import type { ProjectProduction } from "./production";

export function useProductionVersion(production?: ProjectProduction): number {
  const subscribe = useCallback((onChange: () => void) => production?.subscribe(onChange) ?? (() => undefined), [production]);
  return useSyncExternalStore(subscribe, () => production?.version ?? 0);
}
