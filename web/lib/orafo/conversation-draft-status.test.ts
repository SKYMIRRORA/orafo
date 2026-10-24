import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { ConversationDraftStatus } from '@/components/canvas/conversation-draft-status';

describe('unsent draft saving feedback', () => {
  it('distinguishes a saved local draft from a sent or server-synchronized message', () => {
    const html = renderToStaticMarkup(createElement(ConversationDraftStatus, { snapshot: { text: '草稿', saved: true, error: null, alternatives: [] }, onRestore: () => undefined }));
    expect(html).toContain('已保存在本机'); expect(html).toContain('尚未发送'); expect(html).toContain('其他设备尚未同步'); expect(html).not.toContain('已发送');
  });
  it('keeps conflicting drafts readable and offers explicit restoration without doing it during render', () => {
    const restore = vi.fn(), text = '另一窗口\n完整的未发输入';
    const html = renderToStaticMarkup(createElement(ConversationDraftStatus, { snapshot: { text: '当前', saved: true, error: null, alternatives: [{ id: 'another', text, updatedAt: 1 }] }, onRestore: restore }));
    expect(html).toContain(text); expect(html).toContain('均已保留'); expect(html).toContain('恢复这份草稿'); expect(restore).not.toHaveBeenCalled();
  });
  it('shows failed persistence as an alert and never claims it was saved', () => {
    const html = renderToStaticMarkup(createElement(ConversationDraftStatus, { snapshot: { text: '保留', saved: false, error: '尚未保存到本机', alternatives: [] }, onRestore: () => undefined }));
    expect(html).toContain('role="alert"'); expect(html).not.toContain('草稿已保存在本机');
  });
  it('requires explicit source review and describes text-only recovery without claiming attachments were restored', () => {
    const confirm = vi.fn(), html = renderToStaticMarkup(createElement(ConversationDraftStatus, { snapshot: { text: '恢复的文字', saved: true, error: null, alternatives: [], sourceChanged: true, textOnly: true }, onRestore: () => undefined, onConfirmSources: confirm }));
    expect(html).toContain('原引用的版本、顺序或可用性已变化'); expect(html).toContain('只恢复文字与来源编号，不恢复附件'); expect(html).toContain('已核对当前来源，保留文字继续'); expect(html).toContain('只保存文字'); expect(confirm).not.toHaveBeenCalled();
  });
});
