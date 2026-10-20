/** Fixed, use-local picture settings. A null value preserves the legacy opaque fit. */
export interface ClipVisual {
  version: 1;
  crop: { leftBP: number; topBP: number; rightBP: number; bottomBP: number };
  position: { xBP: number; yBP: number };
  scaleBP: number;
  opacityBP: number;
}

export function neutralClipVisual(): ClipVisual {
  return { version: 1, crop: { leftBP: 0, topBP: 0, rightBP: 0, bottomBP: 0 }, position: { xBP: 0, yBP: 0 }, scaleBP: 10000, opacityBP: 10000 };
}

function exact(value: unknown, keys: string[]): Record<string, unknown> {
  if (!value || typeof value !== 'object' || Array.isArray(value) || Object.keys(value).length !== keys.length || keys.some(key => !Object.hasOwn(value, key))) throw new Error('画面参数缺少字段或包含未支持的字段。');
  return value as Record<string, unknown>;
}

export function validateClipVisual(value: unknown): ClipVisual | null {
  if (value === null) return null;
  const v = exact(value, ['version', 'crop', 'position', 'scaleBP', 'opacityBP']);
  if (v.version !== 1) throw new Error('画面参数版本不受支持。');
  const crop = exact(v.crop, ['leftBP', 'topBP', 'rightBP', 'bottomBP']), position = exact(v.position, ['xBP', 'yBP']);
  const int = (n: unknown, min: number, max: number) => typeof n === 'number' && Number.isSafeInteger(n) && n >= min && n <= max;
  if (Object.values(crop).some(n => !int(n, 0, 9900))) throw new Error('每边裁切应为 0–99%。');
  if ((crop.leftBP as number) + (crop.rightBP as number) >= 10000) throw new Error('左右裁切之和必须小于 100%。');
  if ((crop.topBP as number) + (crop.bottomBP as number) >= 10000) throw new Error('上下裁切之和必须小于 100%。');
  if (Object.values(position).some(n => !int(n, -10000, 10000))) throw new Error('画面偏移应为 −100–100%。');
  if (!int(v.scaleBP, 2500, 40000)) throw new Error('缩放应为 25–400%。');
  if (!int(v.opacityBP, 0, 10000)) throw new Error('不透明度应为 0–100%。');
  return structuredClone(v) as unknown as ClipVisual;
}

export function clipVisualEqual(a: ClipVisual | null | undefined, b: ClipVisual | null | undefined): boolean {
  if (a == null || b == null) return a == null && b == null;
  return a.version === b.version && a.scaleBP === b.scaleBP && a.opacityBP === b.opacityBP &&
    a.crop.leftBP === b.crop.leftBP && a.crop.topBP === b.crop.topBP && a.crop.rightBP === b.crop.rightBP && a.crop.bottomBP === b.crop.bottomBP &&
    a.position.xBP === b.position.xBP && a.position.yBP === b.position.yBP;
}
