import fs from 'node:fs/promises';
import path from 'node:path';
import { createHash } from 'node:crypto';
const out = path.resolve(process.argv[2] ?? '../../.local/novel-pdf/fixtures'); await fs.mkdir(out, { recursive: true });
// A fixed licensed PDF.js Type1C font is embedded into synthetic test PDFs.
// No host/system font substitution is needed. Binary PDFs remain local only.
const font = await fs.readFile(new URL('./node_modules/pdfjs-dist/standard_fonts/FoxitSerif.pfb', import.meta.url));
function make({ catalog = '', page = '', resources = '', stream, extra = [] } = {}) {
  const objects = ['<< /Type /Catalog /Pages 2 0 R ' + catalog + ' >>', '<< /Type /Pages /Kids [3 0 R] /Count 1 >>', '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> ' + resources + ' >> /Contents 5 0 R ' + page + ' >>', '<< /Type /Font /Subtype /Type1 /BaseFont /Times-Roman /Encoding /WinAnsiEncoding /FontDescriptor 6 0 R >>'];
  const content = stream ?? 'BT /F1 12 Tf 1 0 0 1 72 740 Tm (Chapter One) Tj 0 -20 Td (A plain line with spaces.) Tj ET';
  objects.push(`<< /Length ${Buffer.byteLength(content)} >>\nstream\n${content}\nendstream`, '<< /Type /FontDescriptor /FontName /Times-Roman /Flags 32 /FontBBox [-168 -281 1000 1053] /ItalicAngle 0 /Ascent 683 /Descent -217 /CapHeight 662 /StemV 80 /FontFile3 7 0 R >>', Buffer.concat([Buffer.from(`<< /Length ${font.length} /Subtype /Type1C >>\nstream\n`), font, Buffer.from('\nendstream')]), ...extra);
  let result = Buffer.from('%PDF-1.4\n'), offsets = [0];
  for (const [index, object] of objects.entries()) { offsets.push(result.length); result = Buffer.concat([result, Buffer.from(`${index + 1} 0 obj\n`), Buffer.isBuffer(object) ? object : Buffer.from(object), Buffer.from('\nendobj\n')]); }
  const xref = result.length; const table = `xref\n0 ${objects.length + 1}\n0000000000 65535 f \n` + offsets.slice(1).map(offset => `${String(offset).padStart(10, '0')} 00000 n \n`).join('');
  return Buffer.concat([result, Buffer.from(table + `trailer\n<< /Size ${objects.length + 1} /Root 1 0 R >>\nstartxref\n${xref}\n%%EOF\n`)]);
}
const cases = {
  'simple-text': {},
  'rotated': { page: '/Rotate 90' },
  'hidden-text': { stream: 'BT /F1 12 Tf 3 Tr 72 740 Td (Invisible text) Tj ET' },
  'vector-path': { stream: '0 0 m 30 40 l S BT /F1 12 Tf 72 740 Td (Text below a path) Tj ET' },
  'two-columns': { stream: 'BT /F1 12 Tf 1 0 0 1 72 740 Tm (Left) Tj 1 0 0 1 350 740 Tm (Right) Tj ET' },
  'unknown-operator': { stream: 'BT /F1 12 Tf 72 740 Td (Known text) Tj ET 1 2 OrafoUnknownOperator' },
  'unknown-catalog': { catalog: '/OrafoUnknown << /Uninspected (This key is not audited by public APIs) >>' },
  'unknown-annotation': { page: '/Annots [8 0 R]', extra: ['<< /Type /Annot /Subtype /OrafoUnknown /Rect [0 0 10 10] >>'] },
  'hidden-annotation': { page: '/Annots [8 0 R]', extra: ['<< /Type /Annot /Subtype /Text /F 2 /Rect [0 0 10 10] /Contents (Hidden annotation) >>'] },
  'javascript': { catalog: '/Names << /JavaScript << /Names [(probe) 8 0 R] >> >>', extra: ['<< /S /JavaScript /JS (app.alert\\(1\\)) >>'] },
  'acroform': { catalog: '/AcroForm << /Fields [8 0 R] >>', page: '/Annots [8 0 R]', extra: ['<< /Type /Annot /Subtype /Widget /FT /Tx /T (field) /Rect [0 0 10 10] /P 3 0 R >>'] },
  'layers': { catalog: '/OCProperties << /OCGs [8 0 R] /D << /Order [8 0 R] >> >>', extra: ['<< /Type /OCG /Name (Optional layer) >>'] },
  'image': { resources: '/XObject << /Im1 8 0 R >>', stream: '/Im1 Do', extra: ['<< /Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /Length 1 >>\nstream\nX\nendstream'] },
  'empty-scan-like': { stream: '' },
};
const manifest = [];
for (const [name, options] of Object.entries(cases)) {
  const raw = make(options); await fs.writeFile(path.join(out, `${name}.pdf`), raw);
  manifest.push({ name, bytes: raw.length, sha256: createHash('sha256').update(raw).digest('hex'), expected: name === 'simple-text' || name === 'unknown-catalog' ? 'candidate' : 'rejected', provesRawClosure: false });
}
await fs.writeFile(path.join(out, 'manifest.json'), JSON.stringify(manifest, null, 2) + '\n');
await fs.copyFile(new URL('./node_modules/pdfjs-dist/standard_fonts/LICENSE_FOXIT', import.meta.url), path.join(out, 'LICENSE_FOXIT'));
await fs.writeFile(path.join(out, 'font-provenance.json'), JSON.stringify({ dependency: 'pdfjs-dist@6.4.299', font: 'standard_fonts/FoxitSerif.pfb', sha256: createHash('sha256').update(font).digest('hex'), license: 'LICENSE_FOXIT', syntheticOnly: true }, null, 2) + '\n');
console.log(JSON.stringify({ synthetic: true, files: manifest.length, out }));
