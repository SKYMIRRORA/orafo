import { afterEach, describe, expect, it, vi } from 'vitest';
import { getLocalUtility, LOCAL_UTILITIES } from './local-utility-catalog';
import { LOCAL_UTILITY_INPUT_LIMIT, runLocalUtility } from './local-utility-engine';

afterEach(() => vi.unstubAllGlobals());
const execute = (id: string, input: string, options: Record<string, string> = {}) => runLocalUtility(`utility-${id}`, input, options);
const decoded = (id: string, input: string, options: Record<string, string> = {}) => JSON.parse(execute(id, input, options).text);
function workerContext() { vi.stubGlobal('self', { postMessage() {}, close() {} }); }

describe('local utility metadata and execution boundaries', () => {
  it('defines six distinct executable utility entries without project kinds or model configuration', () => {
    expect(LOCAL_UTILITIES).toHaveLength(6);
    expect(new Set(LOCAL_UTILITIES.map(tool => tool.id)).size).toBe(6);
    for (const tool of LOCAL_UTILITIES) {
      expect(tool).toMatchObject({ mode: 'utility', group: 'utilities' });
      expect(tool.id).toMatch(/^utility-/);
      expect(tool).not.toHaveProperty('kind');
      expect(tool).not.toHaveProperty('connectionKind');
      expect(getLocalUtility(tool.id)).toBe(tool);
      expect(tool.steps.length).toBeGreaterThan(0);
    }
    expect(getLocalUtility('missing')).toBeUndefined();
  });

  it('executes every non-QR example using its actual field options', () => {
    workerContext();
    for (const tool of LOCAL_UTILITIES.filter(tool => tool.id !== 'utility-qrcode')) {
      const result = runLocalUtility(tool.id, tool.exampleInput, { ...tool.exampleOptions });
      expect(result.text.length).toBeGreaterThan(0);
      expect(result.mime).toMatch(/json|text|svg/);
      expect(result.extension).toMatch(/^(json|txt|svg)$/);
    }
    expect(() => execute('qrcode', 'hello')).toThrow(/二维码编码器/);
  });

  it('rejects unknown tools and oversized input before dispatch', () => {
    expect(() => execute('missing', 'data')).toThrow(/没有这个/);
    expect(() => execute('math', '1'.repeat(LOCAL_UTILITY_INPUT_LIMIT + 1))).toThrow(/200000/);
  });
});

describe('Unicode text chunking', () => {
  it('preserves all original Unicode code points and overlapping ranges', () => {
    const original = '甲😀乙\r\n丙👩‍🚀丁';
    const result = decoded('text-chunk', original, { size: '4', overlap: '2' });
    expect(result.unit).toBe('Unicode code points');
    const points = Array.from(original);
    const chunks = result.chunks as { start: number; end: number; text: string }[];
    for (const chunk of chunks) expect(chunk.text).toBe(points.slice(chunk.start, chunk.end).join(''));
    const reconstructed = chunks[0].text + chunks.slice(1).map(chunk => Array.from(chunk.text).slice(2).join('')).join('');
    expect(reconstructed).toBe(original);
    expect(chunks.at(-1)?.end).toBe(points.length);
    expect(chunks.every(chunk => !/^[\udc00-\udfff]|[\ud800-\udbff]$/.test(chunk.text))).toBe(true);
  });

  it('keeps whitespace, includes the final character once, and avoids redundant trailing chunks', () => {
    expect(decoded('text-chunk', '  \n', { size: '3', overlap: '2' }).chunks).toEqual([{ index: 1, start: 0, end: 3, text: '  \n' }]);
    expect(decoded('text-chunk', 'abcdef', { size: '3', overlap: '0' }).chunks.map((chunk: { text: string }) => chunk.text)).toEqual(['abc', 'def']);
    expect(() => execute('text-chunk', '', { size: '3', overlap: '0' })).toThrow(/填写/);
  });

  it('rejects invalid size, overlap, excessive chunk count and excessive output', () => {
    for (const options of [{ size: '0', overlap: '0' }, { size: '3', overlap: '3' }, { size: '3', overlap: '-1' }, { size: '3.5', overlap: '0' }]) expect(() => execute('text-chunk', 'abcd', options)).toThrow();
    expect(() => execute('text-chunk', 'a'.repeat(201), { size: '1', overlap: '0' })).toThrow(/200 块/);
    expect(decoded('text-chunk', 'a'.repeat(200), { size: '1', overlap: '0' }).chunks).toHaveLength(200);
    expect(() => execute('text-chunk', 'a'.repeat(20100), { size: '20000', overlap: '19999' })).toThrow(/2000000/);
  });
});

describe('restricted JSON field extraction', () => {
  const data = '{"作品":{"镜头":[{"标题":"😀雨夜","时长":8,"选择":false,"空":null}]},"点.键":{"quote\'key":3},"空键":{"":0}}';
  it('extracts Unicode fields, array indices, quoted keys and typed scalar values', () => {
    expect(decoded('json-extract', data, { path: '$.作品.镜头[0].标题' })).toBe('😀雨夜');
    expect(decoded('json-extract', data, { path: '$.作品.镜头[0].选择' })).toBe(false);
    expect(decoded('json-extract', data, { path: '$.作品.镜头[0].空' })).toBeNull();
    expect(decoded('json-extract', data, { path: "$['点.键']['quote\\'key']" })).toBe(3);
    expect(decoded('json-extract', data, { path: '$["空键"][""]' })).toBe(0);
    expect(decoded('json-extract', '[1,2]', { path: '$[1]' })).toBe(2);
    expect(decoded('json-extract', 'null', { path: '$' })).toBeNull();
    expect(decoded('json-extract', data)).toEqual(JSON.parse(data));
  });

  it('rejects complex JSONPath, missing fields and object/array type confusion', () => {
    for (const path of ['$..标题', '$.作品.镜头[*]', '$.作品.镜头[?(@.时长>1)]', '$.作品.镜头[-1]', '$.作品.镜头[01]', '$.作品.镜头[0:1]', '$.作品.镜头.length', '$.missing', '$.作品[0]', '$.作品.镜头[9]']) expect(() => execute('json-extract', data, { path })).toThrow();
  });

  it('blocks own and inherited prototype-related fields without traversing prototypes', () => {
    for (const path of ['$.__proto__', "$['constructor']", '$.prototype', '$.toString']) expect(() => execute('json-extract', '{"__proto__":{"secret":1},"constructor":2,"prototype":3}', { path })).toThrow();
    expect(({} as Record<string, unknown>).secret).toBeUndefined();
  });

  it('rejects malformed JSON, unsafe integers, non-finite values, deep inputs and malformed paths', () => {
    for (const input of ['{bad}', '{"id":9007199254740993}', '{"n":1e400}', '['.repeat(65) + '0' + ']'.repeat(65)]) expect(() => execute('json-extract', input)).toThrow();
    expect(decoded('json-extract', '{"id":"9007199254740993"}', { path: '$.id' })).toBe('9007199254740993');
    for (const path of ['value', "$['unfinished]", "$['a'", "$['\\q']", '$' + '.x'.repeat(65)]) expect(() => execute('json-extract', '{}', { path })).toThrow();
  });
});

describe('worker-only regular expressions', () => {
  it('refuses execution on the main thread rather than evaluating the user expression', () => {
    expect(() => execute('regex-extract', 'aaaa', { pattern: '(a+)+$', flags: 'g' })).toThrow(/工作线程/);
    workerContext();
    vi.stubGlobal('document', {});
    expect(() => execute('regex-extract', 'aaaa', { pattern: 'a', flags: 'g' })).toThrow(/工作线程/);
  });

  it('returns captures, named captures and actual UTF-16 offsets', () => {
    workerContext();
    const result = decoded('regex-extract', '😀A12 B34', { pattern: '(?<letter>[A-Z])(\\d+)(x)?', flags: 'g' });
    expect(result.indexUnit).toBe('UTF-16');
    expect(result.matches).toEqual([
      { match: 'A12', index: 2, groups: ['A', '12', null], namedGroups: { letter: 'A' } },
      { match: 'B34', index: 6, groups: ['B', '34', null], namedGroups: { letter: 'B' } },
    ]);
    expect(result.limitReached).toBe(false);
  });

  it('advances empty Unicode matches without splitting surrogate pairs or looping', () => {
    workerContext();
    expect(decoded('regex-extract', '😀a', { pattern: '(?:)', flags: 'gu' }).matches.map((match: { index: number }) => match.index)).toEqual([0, 2, 3]);
    expect(decoded('regex-extract', 'abc', { pattern: '.', flags: '' }).matches).toHaveLength(1);
  });

  it('enforces the match limit and rejects unsupported or repeated flags and malformed patterns', () => {
    workerContext();
    const limited = decoded('regex-extract', 'a'.repeat(501), { pattern: 'a', flags: 'g' });
    expect(limited.matches).toHaveLength(500);
    expect(limited.limitReached).toBe(true);
    for (const flags of ['gg', 's', 'y', 'd', 'v', 'G', 'g ']) expect(() => execute('regex-extract', 'text', { pattern: '.', flags })).toThrow(/标志/);
    for (const pattern of ['', '[', 'a'.repeat(2001)]) expect(() => execute('regex-extract', 'text', { pattern, flags: 'g' })).toThrow();
  });

  it('uses the documented worker success and failure message protocol', async () => {
    const postMessage = vi.fn();
    const scope = { postMessage, close() {}, onmessage: null as null | ((event: { data: unknown }) => void) };
    vi.stubGlobal('self', scope);
    await import('./local-utility.worker');
    scope.onmessage!({ data: { id: 'utility-regex-extract', input: 'A1', options: { pattern: '(\\d)', flags: 'g' } } });
    expect(postMessage.mock.calls[0][0]).toMatchObject({ ok: true, result: { extension: 'json' } });
    scope.onmessage!({ data: { id: 'utility-regex-extract', input: 'A1', options: { pattern: '.', flags: 's' } } });
    expect(postMessage.mock.calls[1][0]).toMatchObject({ ok: false, error: expect.stringContaining('标志') });
    scope.onmessage!({ data: { id: 'utility-math', input: 123 } });
    expect(postMessage.mock.calls[2][0]).toMatchObject({ ok: false });
  });
});

describe('restricted math expression parser', () => {
  it('honors arithmetic precedence, right-associative powers, unary signs and functions', () => {
    const cases: [string, string][] = [['2 + 3 * 4', '14'], ['2^3^2', '512'], ['-2^2', '-4'], ['2^-2', '0.25'], ['(-2)^2', '4'], ['sqrt(81) + abs(-3) + pow(2, 3)', '20'], ['floor(2.9) + ceil(2.1) + round(1.6)', '7'], ['1e2 + .5', '100.5'], ['10 % 3', '1'], ['-0', '0']];
    for (const [input, expected] of cases) expect(execute('math', input).text).toBe(expected);
    expect(Number(execute('math', 'pi * 2 + e').text)).toBeCloseTo(Math.PI * 2 + Math.E);
  });

  it('rejects division by zero, invalid domains, overflow and wrong function arity', () => {
    for (const input of ['1 / 0', '1 % 0', 'sqrt(-1)', 'pow(10,1000)', '1e309', 'sqrt(1,2)', 'pow(2)', 'abs()', 'pow(1,2,3)']) expect(() => execute('math', input)).toThrow();
  });

  it('cannot evaluate code, properties, assignments, implicit multiplication or arbitrary identifiers', () => {
    for (const input of ['globalThis.alert(1)', 'Math.sqrt(4)', 'constructor(1)', 'x=2', '2;3', '1**2', '2(3)', 'sin(0)', '({})', '"2"', '1,2', '2 +']) expect(() => execute('math', input)).toThrow();
  });

  it('bounds nested syntax and expression length', () => {
    expect(() => execute('math', '('.repeat(65) + '1' + ')'.repeat(65))).toThrow(/64 层/);
    expect(() => execute('math', '-'.repeat(65) + '1')).toThrow(/64 层/);
    expect(() => execute('math', ' '.repeat(1000) + '1')).toThrow(/1000/);
    expect(() => execute('math', '')).toThrow();
  });
});

describe('self-contained bar chart SVG', () => {
  it('places positive and negative bars on opposite sides of the actual zero baseline', () => {
    const result = execute('chart', '{"title":"收支","labels":["正","负","零"],"values":[10,-5,0]}');
    expect(result).toMatchObject({ mime: 'image/svg+xml;charset=utf-8', extension: 'svg', previewSvg: result.text });
    const baseline = Number(/<line x1="66" y1="([\d.]+)"/.exec(result.text)![1]);
    const bars = [...result.text.matchAll(/<rect x="[\d.]+" y="([\d.]+)" width="[\d.]+" height="([\d.]+)" rx="2"/g)].map(match => ({ y: Number(match[1]), height: Number(match[2]) }));
    expect(bars).toHaveLength(3);
    expect(bars[0].y + bars[0].height).toBeCloseTo(baseline, 2);
    expect(bars[1].y).toBeCloseTo(baseline, 2);
    expect(bars[1].height).toBeCloseTo(bars[0].height / 2, 2);
    expect(bars[2].height).toBe(0);
  });

  it('escapes labels and title, preserving readable originals without executable SVG content', () => {
    const result = execute('chart', JSON.stringify({ title: '<script>alert("x")</script>', labels: ['<img onload="x"> & \' 😀'], values: [1] }));
    expect(result.text).toContain('&lt;script&gt;');
    expect(result.text).toContain('&amp;');
    expect(result.text).toContain('&apos;');
    expect(result.text).not.toMatch(/<script|<img|<foreignObject|<[^>]+\s(?:href|onload)=/);
    expect(result.text).toContain('xmlns="http://www.w3.org/2000/svg"');
    expect(result.text).toContain('😀');
  });

  it('handles all-zero, all-negative, tiny and large finite values without invalid geometry', () => {
    for (const values of [[0, 0], [-2, -4], [1e-300, -1e-300], [1e308, -1e308]]) {
      const result = execute('chart', JSON.stringify({ labels: ['A', 'B'], values }));
      expect(result.text).not.toMatch(/(?:NaN|Infinity)/);
      expect(result.text).not.toMatch(/height="-/);
    }
  });

  it('rejects mismatched, empty, excessive and nonnumeric datasets and invalid XML characters', () => {
    for (const data of [{ labels: [], values: [] }, { labels: ['A'], values: [1, 2] }, { labels: ['A'], values: ['1'] }, { labels: ['A'], values: [null] }, { labels: Array(51).fill('A'), values: Array(51).fill(1) }, { title: 1, labels: ['A'], values: [1] }, { labels: ['\u0000'], values: [1] }, { labels: ['\ud800'], values: [1] }]) expect(() => execute('chart', JSON.stringify(data))).toThrow();
    expect(() => execute('chart', '{"labels":["A"],"values":[1e400]}')).toThrow();
  });
});
