export type LocalUtilityResult = { text: string; mime: string; extension: string; previewSvg?: string };
export const LOCAL_UTILITY_INPUT_LIMIT = 200000;
const outputLimit = 2000000;

function jsonResult(value: unknown): LocalUtilityResult {
  return { text: JSON.stringify(value, null, 2), mime: 'application/json;charset=utf-8', extension: 'json' };
}

function integerOption(options: Record<string, string>, key: string, fallback: number, min: number, max: number): number {
  const raw = options[key] ?? String(fallback);
  if (!/^\d+$/.test(raw)) throw new Error(`${key} 必须是整数。`);
  const value = Number(raw);
  if (!Number.isSafeInteger(value) || value < min || value > max) throw new Error(`${key} 须在 ${min} 至 ${max} 之间。`);
  return value;
}

function chunkText(input: string, options: Record<string, string>): LocalUtilityResult {
  const size = integerOption(options, 'size', 1000, 1, 20000);
  const overlap = integerOption(options, 'overlap', 100, 0, size - 1);
  const characters = Array.from(input);
  if (!characters.length) throw new Error('请先填写待分块文本。');
  const step = size - overlap;
  const count = characters.length <= size ? 1 : 1 + Math.ceil((characters.length - size) / step);
  if (count > 200) throw new Error('结果超过 200 块，请增大每块字符数或减少重叠。');
  const chunks = [];
  for (let start = 0; start < characters.length; start += step) {
    const end = Math.min(start + size, characters.length);
    chunks.push({ index: chunks.length + 1, start, end, text: characters.slice(start, end).join('') });
    if (end === characters.length) break;
  }
  return jsonResult({ unit: 'Unicode code points', size, overlap, characters: characters.length, chunks });
}

function parseJson(input: string, safeIntegers = true): unknown {
  let value: unknown;
  try { value = JSON.parse(input); } catch { throw new Error('请输入有效 JSON。'); }
  const pending: { value: unknown; depth: number }[] = [{ value, depth: 0 }];
  while (pending.length) {
    const item = pending.pop()!;
    if (item.depth > 64) throw new Error('JSON 嵌套不能超过 64 层。');
    if (typeof item.value === 'number' && (!Number.isFinite(item.value) || safeIntegers && Number.isInteger(item.value) && !Number.isSafeInteger(item.value))) throw new Error('JSON 数值超出安全范围，请将大整数改为字符串。');
    if (item.value && typeof item.value === 'object') for (const child of Object.values(item.value)) pending.push({ value: child, depth: item.depth + 1 });
  }
  return value;
}

function pathParts(raw: string): (string | number)[] {
  const path = raw.trim();
  if (!path.startsWith('$') || path.length > 2000) throw new Error('字段路径须以 $ 开头，最多 2000 个字符。');
  const parts: (string | number)[] = [];
  let cursor = 1;
  while (cursor < path.length) {
    if (parts.length >= 64) throw new Error('字段路径不能超过 64 级。');
    if (path[cursor] === '.') {
      const start = ++cursor;
      while (cursor < path.length && path[cursor] !== '.' && path[cursor] !== '[') cursor++;
      const part = path.slice(start, cursor);
      if (!/^[\p{L}_$][\p{L}\p{N}_$\u200c\u200d]*$/u.test(part)) throw new Error("不支持此路径语法；请使用 $.字段、[索引] 或 ['键']。");
      parts.push(part);
    } else if (path[cursor] === '[') {
      cursor++;
      const quote = path[cursor];
      if (quote === "'" || quote === '"') {
        cursor++;
        let part = '', closed = false;
        while (cursor < path.length) {
          const character = path[cursor++];
          if (character === quote) { closed = true; break; }
          if (character === '\\') {
            const escaped = path[cursor++];
            const escapes: Record<string, string> = { '"': '"', "'": "'", '\\': '\\', '/': '/', b: '\b', f: '\f', n: '\n', r: '\r', t: '\t' };
            if (escaped === 'u') {
              const hex = path.slice(cursor, cursor + 4);
              if (!/^[0-9a-f]{4}$/i.test(hex)) throw new Error('字段路径包含无效 Unicode 转义。');
              part += String.fromCharCode(parseInt(hex, 16)); cursor += 4;
            } else if (Object.hasOwn(escapes, escaped)) part += escapes[escaped];
            else throw new Error('字段路径包含无效转义。');
          } else {
            if (character.charCodeAt(0) < 32) throw new Error('字段路径不能包含未转义的控制字符。');
            part += character;
          }
        }
        if (!closed || path[cursor++] !== ']') throw new Error('字段路径的引号或方括号不完整。');
        parts.push(part);
      } else {
        const start = cursor;
        while (cursor < path.length && path[cursor] !== ']') cursor++;
        const token = path.slice(start, cursor);
        if (path[cursor++] !== ']' || !/^(0|[1-9]\d*)$/.test(token) || !Number.isSafeInteger(Number(token))) throw new Error('数组索引须为非负整数；不支持通配符或过滤器。');
        parts.push(Number(token));
      }
    } else throw new Error("不支持此路径语法；请使用 $.字段、[索引] 或 ['键']。");
  }
  if (parts.some(part => typeof part === 'string' && ['__proto__', 'prototype', 'constructor'].includes(part))) throw new Error('禁止访问原型相关字段。');
  return parts;
}

function extractJson(input: string, options: Record<string, string>): LocalUtilityResult {
  let value = parseJson(input);
  for (const part of pathParts(options.path ?? '$')) {
    if (!value || typeof value !== 'object' || typeof part === 'number' && !Array.isArray(value) || typeof part === 'string' && Array.isArray(value) || !Object.hasOwn(value, part)) throw new Error('字段路径不存在，或字段与数组类型不匹配。');
    value = (value as Record<string | number, unknown>)[part];
  }
  return jsonResult(value);
}

function regexExtract(input: string, options: Record<string, string>): LocalUtilityResult {
  // User expressions must never reach the main browser thread. The host owns
  // the worker lifetime and terminates it if the execution deadline expires.
  const scope = typeof self === 'undefined' ? undefined : self as unknown as { postMessage?: unknown; close?: unknown };
  if (typeof document !== 'undefined' || !scope || typeof scope.postMessage !== 'function' || typeof scope.close !== 'function') throw new Error('正则表达式必须在独立工作线程执行。');
  const pattern = options.pattern ?? '';
  const flags = options.flags ?? 'gmu';
  if (!pattern || pattern.length > 2000) throw new Error('正则表达式须为 1 至 2000 个字符。');
  if (!/^[gimu]*$/.test(flags) || new Set(flags).size !== flags.length) throw new Error('匹配标志仅支持 g、i、m、u，且不能重复。');
  let expression: RegExp;
  try { expression = new RegExp(pattern, flags); } catch { throw new Error('正则表达式语法无效。'); }
  const matches: { match: string; index: number; groups: (string | null)[]; namedGroups?: Record<string, string | null> }[] = [];
  while (matches.length < 500) {
    const match = expression.exec(input);
    if (!match) break;
    matches.push({ match: match[0], index: match.index, groups: Array.from(match).slice(1).map(value => value ?? null), ...(match.groups ? { namedGroups: Object.fromEntries(Object.entries(match.groups).map(([key, value]) => [key, value ?? null])) } : {}) });
    if (!expression.global) break;
    if (match[0] === '') expression.lastIndex += expression.unicode && (input.codePointAt(expression.lastIndex) ?? 0) > 0xffff ? 2 : 1;
  }
  return jsonResult({ indexUnit: 'UTF-16', limitReached: expression.global && matches.length === 500, matches });
}

class MathParser {
  private cursor = 0;
  private depth = 0;
  constructor(private source: string) {}
  private whitespace() { while (/\s/.test(this.source[this.cursor] ?? '') && this.cursor < this.source.length) this.cursor++; }
  private take(character: string): boolean { this.whitespace(); if (this.source[this.cursor] !== character) return false; this.cursor++; return true; }
  private finite(value: number): number { if (!Number.isFinite(value)) throw new Error('计算结果不是有限数值。'); return value; }
  parse(): number { const value = this.sum(); this.whitespace(); if (this.cursor !== this.source.length) throw new Error('表达式包含不支持的符号或语法。'); return this.finite(value); }
  private sum(): number {
    let value = this.product();
    while (true) { if (this.take('+')) value = this.finite(value + this.product()); else if (this.take('-')) value = this.finite(value - this.product()); else return value; }
  }
  private product(): number {
    let value = this.unary();
    while (true) {
      if (this.take('*')) value = this.finite(value * this.unary());
      else if (this.take('/')) { const next = this.unary(); if (next === 0) throw new Error('不能除以零。'); value = this.finite(value / next); }
      else if (this.take('%')) { const next = this.unary(); if (next === 0) throw new Error('不能对零取余。'); value = this.finite(value % next); }
      else return value;
    }
  }
  private unary(): number {
    if (++this.depth > 64) throw new Error('表达式嵌套不能超过 64 层。');
    try { if (this.take('+')) return this.unary(); if (this.take('-')) return this.finite(-this.unary()); return this.power(); }
    finally { this.depth--; }
  }
  private power(): number { const value = this.primary(); return this.take('^') ? this.finite(Math.pow(value, this.unary())) : value; }
  private primary(): number {
    if (this.take('(')) { const value = this.sum(); if (!this.take(')')) throw new Error('缺少右括号。'); return value; }
    this.whitespace();
    const number = /^(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?/.exec(this.source.slice(this.cursor));
    if (number) { this.cursor += number[0].length; return this.finite(Number(number[0])); }
    const identifier = /^[a-z]+/.exec(this.source.slice(this.cursor));
    if (!identifier) throw new Error('这里需要数字、括号或受支持的函数。');
    const name = identifier[0]; this.cursor += name.length;
    if (name === 'pi') return Math.PI;
    if (name === 'e') return Math.E;
    const functions: Record<string, { count: number; call: (...args: number[]) => number }> = {
      sqrt: { count: 1, call: Math.sqrt }, abs: { count: 1, call: Math.abs }, floor: { count: 1, call: Math.floor },
      ceil: { count: 1, call: Math.ceil }, round: { count: 1, call: Math.round }, pow: { count: 2, call: Math.pow },
    };
    if (!Object.hasOwn(functions, name) || !this.take('(')) throw new Error('只支持 sqrt、abs、floor、ceil、round、pow 函数。');
    const args: number[] = [];
    if (!this.take(')')) { do { args.push(this.sum()); if (args.length > 2) throw new Error('函数参数过多。'); } while (this.take(',')); if (!this.take(')')) throw new Error('函数参数或右括号无效。'); }
    if (args.length !== functions[name].count) throw new Error(`${name} 需要 ${functions[name].count} 个参数。`);
    return this.finite(functions[name].call(...args));
  }
}

function calculate(input: string): LocalUtilityResult {
  if (!input.trim() || input.length > 1000) throw new Error('数学表达式须为 1 至 1000 个字符。');
  const result = new MathParser(input).parse();
  return { text: String(Object.is(result, -0) ? 0 : result), mime: 'text/plain;charset=utf-8', extension: 'txt' };
}

function xml(value: string): string {
  if (/[\u0000-\u0008\u000b\u000c\u000e-\u001f\ufffe\uffff]/.test(value) || Array.from(value).some(character => { const code = character.codePointAt(0)!; return code >= 0xd800 && code <= 0xdfff; })) throw new Error('图表标签包含 SVG 不支持的控制字符。');
  return value.replace(/[&<>"']/g, character => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&apos;' })[character]!);
}
function position(value: number): string { return String(Number(value.toFixed(3))); }

function chart(input: string): LocalUtilityResult {
  const value = parseJson(input, false);
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error('图表数据须为含 title、labels、values 的 JSON 对象。');
  const data = value as { title?: unknown; labels?: unknown; values?: unknown };
  const title = data.title ?? '数据柱状图';
  if (typeof title !== 'string' || title.length > 100 || !Array.isArray(data.labels) || !Array.isArray(data.values) || !data.labels.length || data.labels.length > 50 || data.labels.length !== data.values.length || data.labels.some(label => typeof label !== 'string' || label.length > 100) || data.values.some(number => typeof number !== 'number' || !Number.isFinite(number))) throw new Error('图表需要 1 至 50 对标签与有限数值，标题和标签最多 100 个字符。');
  const labels = data.labels as string[], values = data.values as number[];
  const width = Math.max(720, values.length * 56 + 100), height = 440, left = 66, top = 64, plotWidth = width - left - 24, plotHeight = 274;
  const scale = Math.max(...values.map(Math.abs)) || 1;
  const normalized = values.map(number => number / scale);
  const minimum = Math.min(0, ...normalized), maximum = Math.max(0, ...normalized) || (minimum === 0 ? 1 : 0), span = maximum - minimum;
  const y = (number: number) => top + (maximum - number) / span * plotHeight;
  const zero = y(0), slot = plotWidth / values.length, barWidth = Math.min(56, slot * 0.64);
  const bars = values.map((number, index) => {
    const endpoint = y(normalized[index]), x = left + slot * (index + 0.5), barTop = Math.min(zero, endpoint), barHeight = Math.abs(endpoint - zero);
    const shortLabel = Array.from(labels[index]).length > 10 ? Array.from(labels[index]).slice(0, 9).join('') + '…' : labels[index];
    return `<g><title>${xml(`${labels[index]}: ${number}`)}</title><rect x="${position(x - barWidth / 2)}" y="${position(barTop)}" width="${position(barWidth)}" height="${position(barHeight)}" rx="2" fill="${number < 0 ? '#e27667' : '#5275d8'}"/><text x="${position(x)}" y="${position(number < 0 ? endpoint + 17 : endpoint - 9)}" text-anchor="middle" font-size="12">${xml(String(number))}</text><text x="${position(x)}" y="370" text-anchor="end" font-size="12" transform="rotate(-32 ${position(x)} 370)">${xml(shortLabel)}</text></g>`;
  }).join('');
  const rawMinimum = Math.min(0, ...values), rawMaximum = Math.max(0, ...values);
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}" role="img" aria-labelledby="chart-title"><title id="chart-title">${xml(title)}</title><rect width="100%" height="100%" fill="#ffffff"/><g font-family="sans-serif" fill="#283245"><text x="${left}" y="30" font-size="19" font-weight="600">${xml(title)}</text><line x1="${left}" y1="${position(zero)}" x2="${width - 24}" y2="${position(zero)}" stroke="#8891a3"/><line x1="${left}" y1="${top}" x2="${left}" y2="${top + plotHeight}" stroke="#c6cbd5"/><text x="${left - 9}" y="${top + 4}" text-anchor="end" font-size="11">${xml(String(rawMaximum))}</text><text x="${left - 9}" y="${top + plotHeight + 4}" text-anchor="end" font-size="11">${xml(String(rawMinimum))}</text>${bars}</g></svg>`;
  return { text: svg, mime: 'image/svg+xml;charset=utf-8', extension: 'svg', previewSvg: svg };
}

export function runLocalUtility(id: string, input: string, options: Record<string, string> = {}): LocalUtilityResult {
  if (typeof input !== 'string' || input.length > LOCAL_UTILITY_INPUT_LIMIT) throw new Error('输入最多 200000 个 UTF-16 单元。');
  let result: LocalUtilityResult;
  switch (id) {
    case 'utility-text-chunk': result = chunkText(input, options); break;
    case 'utility-json-extract': result = extractJson(input, options); break;
    case 'utility-regex-extract': result = regexExtract(input, options); break;
    case 'utility-math': result = calculate(input); break;
    case 'utility-chart': result = chart(input); break;
    case 'utility-qrcode': throw new Error('二维码由界面的本机二维码编码器生成。');
    default: throw new Error('没有这个本机工具。');
  }
  if (result.text.length > outputLimit) throw new Error('结果超过 2000000 个字符，请缩小输入或调整参数。');
  return result;
}
