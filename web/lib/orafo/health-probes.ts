/** X10: backend health probe paths (not under /api/v1). */
export const HEALTH_LIVE_PATH = '/health/live';
export const HEALTH_READY_PATH = '/health/ready';
export const HEALTH_VERSION_PATH = '/health/version';

export const HEALTH_PROBE_PATHS = [
  HEALTH_LIVE_PATH,
  HEALTH_READY_PATH,
  HEALTH_VERSION_PATH,
] as const;

export type HealthProbePath = (typeof HEALTH_PROBE_PATHS)[number];

/** Legacy mistaken path — do not use for liveness. */
export const LEGACY_API_HEALTH_PATH = '/api/v1/health';

export function isDocumentedHealthProbe(path: string): boolean {
  return (HEALTH_PROBE_PATHS as readonly string[]).includes(path);
}
