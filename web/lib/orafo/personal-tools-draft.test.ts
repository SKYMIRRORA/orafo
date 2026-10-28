import { describe, expect, it } from 'vitest';
import { defaultAuthoring } from './account-authoring';
import { acknowledgeAuthoring, authoringDocumentDigest, parsePersonalToolsDraft } from './personal-tools-draft';
describe('private authoring draft recovery', () => {
  it('keeps later input and exact CRLF while accepting only a confirmed base revision', () => {
    const working = defaultAuthoring(); working.preferences.watermark.text = '后来输入\r\n“保持原句”';
    const out = acknowledgeAuthoring(working, { ...defaultAuthoring(), revision: 7 });
    expect(out.revision).toBe(7); expect(out.preferences.watermark.text).toBe('后来输入\r\n“保持原句”'); expect(working.revision).toBe(0);
  });
  it('whitelists only authoring fields and rejects credentials and redemption state', () => {
    const value = { schemaVersion: 1, document: defaultAuthoring(), pending: null, composer: { name: '草稿', instruction: '原文\r\n末尾', version: '1', toolId: 'utility-math' } };
    expect(parsePersonalToolsDraft(value)?.composer.instruction).toBe('原文\r\n末尾');
    const transparent=structuredClone(value);transparent.document.preferences.watermark.opacity=0;expect(parsePersonalToolsDraft(transparent)?.document.preferences.watermark.opacity).toBe(0);
    for (const field of ['password', 'code', 'redemption', 'csrfToken']) expect(parsePersonalToolsDraft({ ...value, [field]: 'secret' })).toBeNull();
    expect(parsePersonalToolsDraft({ ...value, composer: { ...value.composer, code: 'secret' } })).toBeNull();
  });
  it('binds pending confirmation to full contents, including protected instruction line endings', async () => {
    const first = defaultAuthoring(); first.preferences.watermark.text = '原文\r\n末尾';
    const second = structuredClone(first); second.preferences.watermark.text = '原文\n末尾';
    expect(await authoringDocumentDigest(first)).not.toBe(await authoringDocumentDigest(second));
    expect(await authoringDocumentDigest({ ...first, revision: 9 })).toBe(await authoringDocumentDigest(first));
  });
});
