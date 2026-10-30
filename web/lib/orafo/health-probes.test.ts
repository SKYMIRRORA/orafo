import { describe, expect, it } from 'vitest';
import {
  HEALTH_LIVE_PATH,
  HEALTH_PROBE_PATHS,
  HEALTH_READY_PATH,
  HEALTH_VERSION_PATH,
  LEGACY_API_HEALTH_PATH,
  isDocumentedHealthProbe,
} from './health-probes';

describe('X10 health probe paths', () => {
  it('documents live/ready/version outside /api/v1', () => {
    expect(HEALTH_PROBE_PATHS).toEqual([
      '/health/live',
      '/health/ready',
      '/health/version',
    ]);
    expect(HEALTH_LIVE_PATH).toBe('/health/live');
    expect(HEALTH_READY_PATH).toBe('/health/ready');
    expect(HEALTH_VERSION_PATH).toBe('/health/version');
  });

  it('rejects the legacy /api/v1/health mistake', () => {
    expect(isDocumentedHealthProbe(LEGACY_API_HEALTH_PATH)).toBe(false);
    expect(isDocumentedHealthProbe('/health/live')).toBe(true);
  });
});
