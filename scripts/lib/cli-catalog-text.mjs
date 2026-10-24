import { createHash } from 'node:crypto';

// These hashes describe source text, not immutable Skill packages or media bytes.
// Git's working-tree CRLF conversion must not change the offline API catalog.
export const canonicalCatalogText = text => text.replace(/\r\n/g, '\n');

export const catalogTextSha256 = text => createHash('sha256').update(canonicalCatalogText(text)).digest('hex');

export function replaceCatalogBundle(original, generated) {
  const text = canonicalCatalogText(original);
  const marker = /\/\/ BEGIN GENERATED CATALOG[\s\S]*?\/\/ END GENERATED CATALOG/;
  if (!marker.test(text)) throw new Error('Generated catalog markers are missing.');
  return text.replace(marker, canonicalCatalogText(generated));
}
