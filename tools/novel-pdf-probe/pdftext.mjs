// Technical probe only. PDF.js public APIs cannot prove a closed raw PDF
// grammar. A candidate is NEVER a production preview or a save authorization.
import fs from 'node:fs/promises';
import { createHash } from 'node:crypto';
import { fileURLToPath } from 'node:url';
const sha = value => createHash('sha256').update(value).digest('hex');
let diagnostics = [], diagnosticBytes = 0;
for (const name of ['log', 'info', 'debug', 'warn', 'error']) console[name] = (...args) => {
  const value = args.map(String).join(' '); diagnosticBytes += Buffer.byteLength(value);
  if (diagnostics.length < 32) diagnostics.push(sha(value));
};
const pdfjs = await import('./node_modules/pdfjs-dist/legacy/build/pdf.mjs');
if (pdfjs.version !== '6.4.299') throw Error('pinned_dependency_mismatch');
// The legacy build can report Node/rendering capability advisories before it
// receives any bytes. No document diagnostic is discarded after this boundary.
const bootDiagnostics = [...diagnostics]; diagnostics = []; diagnosticBytes = 0;
globalThis.fetch = async () => { throw Error('network_fetch_forbidden'); };
let task, passwordRequested = false, stage = 'input';
function reject(code) { throw Object.assign(Error(code), { code }); }
function check(value, code) { if (!value) reject(code); }
const near = (a, b) => Math.abs(a - b) < 0.001;
const allowed = new Set(['dependency', 'save', 'restore', 'transform', 'beginText', 'endText', 'setCharSpacing', 'setWordSpacing', 'setHScale', 'setLeading', 'setFont', 'setTextRenderingMode', 'setTextRise', 'moveText', 'setLeadingMoveText', 'setTextMatrix', 'nextLine', 'showText', 'showSpacedText', 'nextLineShowText', 'nextLineSetSpacingShowText', 'setFillRGBColor']);
const opName = Object.fromEntries(Object.entries(pdfjs.OPS).map(([key, value]) => [value, key]));
try {
  const stat = await fs.stat('/input/document.pdf'); check(stat.isFile() && stat.size > 0 && stat.size <= 8 * 1024 * 1024, 'input_limit');
  const bytes = new Uint8Array(await fs.readFile('/input/document.pdf')), binarySHA256 = sha(bytes);
  stage = 'document-load';
  task = pdfjs.getDocument({ data: bytes, stopAtErrors: true, isEvalSupported: false, useSystemFonts: false, disableFontFace: true, useWasm: false, enableXfa: false, disableAutoFetch: true, disableRange: true, disableStream: true, useWorkerFetch: false, standardFontDataUrl: fileURLToPath(new URL('./node_modules/pdfjs-dist/standard_fonts/', import.meta.url)), verbosity: pdfjs.VerbosityLevel.INFOS });
  task.onPassword = () => { passwordRequested = true; void task.destroy(); };
  const document = await task.promise;
  stage = 'metadata'; const metadata = await document.getMetadata(), info = metadata.info;
  check(info.EncryptFilterName === null && !passwordRequested, 'encrypted_or_unknown_encryption');
  for (const field of ['IsAcroFormPresent', 'IsXFAPresent', 'IsCollectionPresent', 'IsSignaturesPresent']) check(info[field] === false, 'unsupported_document_structure');
  check(!document.isPureXfa, 'xfa');
  stage = 'catalog'; const [actions, fields, attachments, outline, openAction, layers] = await Promise.all([document.getJSActions(), document.getFieldObjects(), document.getAttachments(), document.getOutline(), document.getOpenAction(), document.getOptionalContentConfig()]);
  check(actions === null && fields === null && attachments === null && outline === null && openAction === null, 'active_or_nontext_catalog');
  check([...layers].length === 0 && layers.getOrder() === null, 'optional_layers');
  check(Number.isInteger(document.numPages) && document.numPages >= 1 && document.numPages <= 100, 'page_limit');
  const pages = []; let text = '', totalOperators = 0, totalItems = 0, totalScalars = 0;
  for (let number = 1; number <= document.numPages; number++) {
    stage = 'page'; const page = await document.getPage(number);
    check(page.rotate === 0 && page.userUnit === 1 && page.view.length === 4 && page.view.every(Number.isFinite) && page.view[0] === 0 && page.view[1] === 0 && page.view[2] > 0 && page.view[3] > 0, 'rotated_or_nonstandard_page');
    check((await page.getAnnotations({ intent: 'any' })).length === 0 && await page.getStructTree() === null, 'annotations_or_marked_structure');
    stage = 'operators'; const operators = await page.getOperatorList({ intent: 'any', annotationMode: pdfjs.AnnotationMode.ENABLE });
    totalOperators += operators.fnArray.length; check(totalOperators <= 200000 && operators.fnArray.length <= 20000, 'operator_limit');
    for (let i = 0; i < operators.fnArray.length; i++) {
      const name = opName[operators.fnArray[i]], args = operators.argsArray[i]; check(allowed.has(name), 'unsupported_operator');
      if (name === 'transform') check(args.every((value, index) => near(value, [1, 0, 0, 1, 0, 0][index])), 'nonidentity_transform');
      if (name === 'setTextRenderingMode' || name === 'setTextRise' || name === 'setCharSpacing' || name === 'setWordSpacing') check(args[0] === 0, 'hidden_or_spaced_text');
      if (name === 'setHScale') check(args[0] === 100, 'scaled_text');
      if (name === 'setFillRGBColor') check(args[0] === '#000000' || args.length === 3 && args.every(value => value === 0), 'nonblack_text');
      if (name === 'setFont') {
        const font = await new Promise(resolve => page.commonObjs.get(args[0], resolve));
        check(font && font.isType3Font === false && font.vertical === false, 'unsupported_or_unverified_font');
      }
    }
    stage = 'text'; const content = await page.getTextContent({ disableNormalization: true, includeMarkedContent: true });
    totalItems += content.items.length; check(totalItems <= 100000 && content.items.length <= 10000, 'text_item_limit');
    let body = '', lineY, lineX, lastEnd, lastHeight;
    for (const item of content.items) {
      check(typeof item.str === 'string' && item.dir === 'ltr' && typeof item.fontName === 'string', 'marked_or_directional_text');
      const t = item.transform;
      check(t?.length === 6 && t.every(Number.isFinite) && t[0] > 0 && t[3] > 0 && near(t[1], 0) && near(t[2], 0) && item.width >= 0 && item.height >= 0, 'nonhorizontal_text');
      if (!item.str) continue;
      check(item.height > 0 && item.width > 0 && t[4] >= 0 && t[5] >= 0 && t[4] + item.width <= page.view[2] + 0.5 && t[5] + item.height <= page.view[3] + 0.5, 'clipped_or_zero_area_text');
      if (lineY === undefined) { lineY = t[5]; lineX = t[4]; }
      else if (Math.abs(t[5] - lineY) > 0.5) {
        check(t[5] < lineY - Math.min(lastHeight, item.height) * 0.8 && Math.abs(t[4] - lineX) <= 2, 'multiple_columns_or_reading_order');
        body += '\n'; lineY = t[5]; lastEnd = undefined;
      }
      if (lastEnd !== undefined) {
        const gap = t[4] - lastEnd; check(gap >= -0.5 && gap <= Math.max(item.height * 1.5, 12), 'overlap_or_column_gap');
        if (gap > item.height * 0.2 && !body.endsWith(' ') && !item.str.startsWith(' ')) body += ' ';
      }
      body += item.str; lastEnd = t[4] + item.width; lastHeight = item.height;
    }
    check(body.trim().length > 0, 'no_extractable_body');
    const length = Array.from(body).length; totalScalars += length;
    check(totalScalars <= 1000000, 'scalar_limit');
    if (pages.length) text += '\n\n';
    const start = Array.from(text).length; text += body;
    pages.push({ page: number, start, end: start + length, operators: operators.fnArray.length, items: content.items.length });
    page.cleanup();
  }
  check(diagnosticBytes === 0 && diagnostics.length === 0, 'document_diagnostic');
  check(Buffer.byteLength(text) <= 8 * 1024 * 1024, 'text_byte_limit');
  await task.destroy();
  process.stdout.write(JSON.stringify({ schemaVersion: 1, state: 'candidate', productionEligible: false, limitation: 'Public PDF.js APIs do not prove a closed raw object/operator grammar. No preview or save authorization.', engine: pdfjs.version, binarySHA256, textSHA256: sha(text), text, pages, totalOperators, totalItems, bootDiagnostics }) + '\n');
} catch (error) {
  try { await task?.destroy(); } catch {}
  process.stdout.write(JSON.stringify({ schemaVersion: 1, state: 'rejected', productionEligible: false, code: passwordRequested ? 'encrypted' : error.code ?? 'parser_failure', failureStage: stage, errorType: error.name, errorSHA256: sha(String(error.message)), diagnosticBytes, diagnosticHashes: diagnostics }) + '\n');
  process.exitCode = 2;
}
