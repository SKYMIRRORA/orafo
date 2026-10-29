import { createElement, type ComponentProps, type ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';

vi.mock('@/components/ui/popover', () => ({
 Popover: ({ children }: { children: ReactNode }) => createElement('div', null, children),
 PopoverTrigger: ({ children }: { children: ReactNode }) => createElement('div', null, children),
 PopoverContent: ({ children }: { children: ReactNode }) => createElement('div', null, children),
}));
vi.mock('@/components/ui/dialog', () => ({
 useWorkspacePortalContainer: () => null,
 Dialog: ({ children, open }: { children: ReactNode; open: boolean }) => open ? createElement('div', null, children) : null,
 DialogContent: ({ children }: { children: ReactNode }) => createElement('div', null, children),
 DialogTitle: ({ children }: { children: ReactNode }) => createElement('h1', null, children),
 DialogDescription: ({ children }: { children: ReactNode }) => createElement('p', null, children),
}));
vi.mock('@/components/canvas/director-settings', () => ({ DirectorSettings: () => null }));
vi.mock('@/components/canvas/composer-picks', () => ({ ComposerPicks: () => null }));
vi.mock('@/components/canvas/composer-mic', () => ({ ComposerMic: () => null }));
vi.mock('@/components/canvas/media-studio', () => ({ StudioCompose: () => null }));
vi.mock('@/components/canvas/script-classification-panel', () => ({ ScriptClassificationPanel: () => null }));
vi.mock('@/lib/orafo/model-catalog', () => ({ useModelCatalog: () => [] }));

import { ConversationHistory, ConversationMessageOrigin, ConversationRecordControls, NodeTrajectoryList, ReadOnlyNodeConversation } from '@/components/canvas/conversation-history';
import { WorkspaceAssistant, type WorkspaceAssistantProps } from '@/components/canvas/workspace-assistant';
import { ScriptEditor } from '@/components/canvas/script-editor';
import { snapshotFixture } from './fixtures';
import { snapshotToProject } from './mapping';
import { disabledInputDraftSnapshot } from './cache/input-draft';

const noOp = () => undefined;
const project = snapshotToProject(snapshotFixture()).project;
const workspaceProps: WorkspaceAssistantProps = {
 projectId: project.id, targetId: project.shots[0].id, title: '原节点', kind: 'shot', prompt: '', image: '', mode: 'general', instruction: '保留的未发草稿',
 messages: [{ id: 'stable-user', role: 'user', text: '原问题' }, { id: 'stable-notice', role: 'agent', text: '先补齐资料', source: 'client_notice' }],
 conversations: [], activeConversationId: 'original-thread', scriptId: project.script.id, blockedConversationCards: [], onConversation: async () => true,
 busy: false, issues: [], onMode: noOp, onInstruction: noOp, onSend: noOp, onCancel: noOp, onApply: noOp, onDiscard: noOp,
 onOpenScript: noOp, onEdit: noOp, onReset: noOp, onFocus: noOp, onGenerate: noOp, onProgress: noOp, onFocusTask: noOp,
 summary: { running: 0, failed: 0, waiting: 0, items: [] },
};
const scriptProps: ComponentProps<typeof ScriptEditor> = {
 open: true, project, mode: 'general', section: 'outline', instruction: '剧本未发草稿', messages: workspaceProps.messages,
 busy: false, issues: [], onMode: noOp, onSection: noOp, onInstruction: noOp, onSend: noOp, onCancel: noOp, onClose: noOp,
 onDocument: noOp, onTitle: noOp, onUndo: noOp, onRedo: noOp, canUndo: false, canRedo: false,
 conversations: [], activeConversationId: 'original-thread', onConversation: async () => true, onReset: noOp,
};

describe('node conversation history UI', () => {
 it('disables unsent inputs only while their private draft scope cannot accept edits', () => {
  for (const canEdit of [false, true]) {
   const history = { draft: { snapshot: { text: '保留的输入', saved: true, error: null, alternatives: [] }, onRestore: noOp, server: { ...disabledInputDraftSnapshot, canEdit, refresh: async () => undefined, chooseLocal: noOp, chooseRemote: noOp } } };
   const workspace = renderToStaticMarkup(createElement(WorkspaceAssistant, { ...workspaceProps, history }));
   const script = renderToStaticMarkup(createElement(ScriptEditor, { ...scriptProps, history }));
   const disabledWorkspace = /<textarea(?=[^>]*aria-label="给创作助手的要求")(?=[^>]*disabled="")[^>]*>/;
   const disabledScript = /<textarea(?=[^>]*aria-label="剧本创作指令")(?=[^>]*disabled="")[^>]*>/;
   expect(disabledWorkspace.test(workspace)).toBe(!canEdit);
   expect(disabledScript.test(script)).toBe(!canEdit);
  }
 });
 it('renders a deleted B source from its own title and kind without A images, links, proposals or write actions', () => {
  const mutate = vi.fn(), currentSelection = { title: 'A_PRIVATE_TITLE', image: '/A_PRIVATE_IMAGE.png', references: [{ id: 'A', title: 'A_PRIVATE_LINK' }], proposal: { title: 'A_PRIVATE_PROPOSAL', prompt: 'A_PRIVATE_PROMPT' }, onGenerate: mutate, onApply: mutate };
  const html = renderToStaticMarkup(createElement(ReadOnlyNodeConversation, { ...currentSelection,
   title: '已删除的 B 角色', kind: 'actor', messages: [{ id: 'B-reply', role: 'agent', text: 'B 的原始回复', source: 'model', runId: 'B-run' }],
   history: { readOnlyReason: '原节点已不可用，可阅读原对话。' }, entries: [], activeId: 'B-thread', scriptId: project.script.id, blockedCardIds: [], onSelect: async () => true, onReadRun: mutate,
  }));
  expect(html).toContain('已删除的 B 角色'); expect(html).toContain('角色 · 对话记录'); expect(html).toContain('B 的原始回复'); expect(html).toContain('节点记录');
  expect(html).not.toContain('A_PRIVATE'); expect(html).not.toContain('<img');
  for (const action of ['发送创作要求', '生成画面', '采用', '定位', '写入草稿']) expect(html).not.toContain(action);
  expect(mutate).not.toHaveBeenCalled();
 });
 it('offers explicit thread pagination with a loaded-title filter and list refresh', () => {
  const html = renderToStaticMarkup(createElement(ConversationHistory, { entries: [{ id: 'thread', cardId: project.script.id, title: '原对话', messages: [] }], activeId: 'thread', scriptId: project.script.id, blockedCardIds: [], onSelect: async () => true, history: { hasMoreThreads: true, onMoreThreads: noOp, onRefreshThreads: noOp } }));
  expect(html).toContain('仅筛选已载入的对话标题'); expect(html).toContain('搜索已载入的对话标题');
  expect(html).toContain('加载更多对话'); expect(html).toContain('重新读取列表'); expect(html).toContain('aria-current="true"');
  expect(html).not.toContain('全文搜索');
 });

 it('makes partial legacy coverage and unsaved import progress visible without claiming it is saved', () => {
  const html = renderToStaticMarkup(createElement(ConversationRecordControls, { history: { coverage: 'legacy_partial', legacyAvailable: true, importing: true, onImportLegacy: noOp, readOnlyReason: '保存旧版记录后才可续聊' } }));
  expect(html).toContain('早期缺失内容无法还原'); expect(html).toContain('保存旧版记录后才可续聊');
  expect(html).toMatch(/<button[^>]*disabled=""[^>]*>正在保存旧版记录…/); expect(html).not.toContain('保存成功');
 });

 it('offers older-page reads and independent error recovery without invoking callbacks during render', () => {
  const read = vi.fn();
  const html = renderToStaticMarkup(createElement(ConversationRecordControls, { history: { hasOlder: true, loadingOlder: true, olderError: '历史范围已过期，原内容保留', error: '原任务待核对', onLoadOlder: read, onRefresh: read } }));
  expect(html).toMatch(/<button[^>]*disabled=""[^>]*>正在读取更早记录…/);
  expect(html).toContain('重新读取'); expect(html).toContain('历史范围已过期'); expect(html).toContain('原任务待核对'); expect(read).not.toHaveBeenCalled();
 });

 it('keeps a saved empty draft quiet until there is text or something to recover', () => {
  const refresh = vi.fn();
  const empty = renderToStaticMarkup(createElement(ConversationRecordControls, { history: { onRefresh: refresh, draft: { snapshot: { text: '', saved: true, error: null, alternatives: [] }, onRestore: noOp, server: { ...disabledInputDraftSnapshot, status: 'saved', text: '', refresh: async () => undefined, chooseLocal: noOp, chooseRemote: noOp } } } }));
  expect(empty).toBe('');
  expect(refresh).not.toHaveBeenCalled();
  const written = renderToStaticMarkup(createElement(ConversationRecordControls, { history: { onRefresh: refresh, draft: { snapshot: { text: '还没发送', saved: true, error: null, alternatives: [] }, onRestore: noOp, server: { ...disabledInputDraftSnapshot, status: 'saved', text: '还没发送', refresh: async () => undefined, chooseLocal: noOp, chooseRemote: noOp } } } }));
  expect(written).toContain('草稿已保存到服务器');
  expect(written).toContain('重新读取');
 });

 it('distinguishes client notices and unattributed legacy messages from model receipts', () => {
  const notice = renderToStaticMarkup(createElement(ConversationMessageOrigin, { message: { role: 'agent', text: '提示', source: 'client_notice' } }));
  const legacy = renderToStaticMarkup(createElement(ConversationMessageOrigin, { message: { role: 'user', text: '旧话', source: 'legacy' } }));
  const failed = renderToStaticMarkup(createElement(ConversationMessageOrigin, { message: { role: 'agent', text: '', source: 'model', status: 'failed' } }));
  expect(notice).toContain('客户端提示'); expect(legacy).toContain('旧版记录 · 作者未知'); expect(failed).toContain('本轮未完成');
 });

 it('renders filterable trajectory rows with expandable children', () => {
  const html = renderToStaticMarkup(createElement(NodeTrajectoryList, {
   turns: [{
    id: 't1', conversationId: 'c1', historyOrder: 't1', kind: 'run', instruction: '做一个镜头', instructionSource: 'submitted', createdAt: '2026-01-01T00:00:00.000Z', runId: 'run-1',
    run: { id: 'run-1', state: 'succeeded', step: 1, modality: 'text', goal: '镜头', planRevision: 1, scope: { projectId: 'p', branchId: 'b', objectIds: ['n1'] }, createdAt: '2026-01-01T00:00:00.000Z', updatedAt: '2026-01-01T00:00:01.200Z', result: { text: JSON.stringify({ reply: '写好了' }) } },
   }],
   focusRunId: 'run-1',
   onReadRun: noOp,
   onFocusRun: noOp,
   onShowChat: noOp,
  }));
  expect(html).toContain('节点记录筛选');
  expect(html).toContain('按状态筛选');
  expect(html).toContain('查看证明');
  expect(html).toContain('对话');
  expect(html).toContain('执行步骤 1');
  expect(html).toContain('is-focused');
 });

 it('offers original-task reads only for model replies and never treats notices or legacy rows as Run authority', () => {
  const read = vi.fn();
  const row = { id: 'reply', role: 'agent' as const, text: '原回复', runId: 'original-run', source: 'model' as const };
  expect(renderToStaticMarkup(createElement(ConversationMessageOrigin, { message: row, onReadRun: read }))).toContain('节点记录');
  for (const source of ['client_notice', 'legacy'] as const) expect(renderToStaticMarkup(createElement(ConversationMessageOrigin, { message: { ...row, source }, onReadRun: read }))).not.toContain('节点记录');
  expect(renderToStaticMarkup(createElement(ConversationMessageOrigin, { message: { ...row, role: 'user' }, onReadRun: read }))).not.toContain('节点记录');
  expect(read).not.toHaveBeenCalled();
 });

 it('keeps the workspace draft editable and stable message IDs visible while a legacy thread cannot send', () => {
  const html = renderToStaticMarkup(createElement(WorkspaceAssistant, { ...workspaceProps, history: { readOnlyReason: '请先保存旧版记录', legacyAvailable: true, onImportLegacy: noOp } }));
  expect(html).toContain('保留的未发草稿'); expect(html).toContain('data-message-id="stable-notice"'); expect(html).toContain('客户端提示');
  expect(html).toContain('保存并读取旧版记录'); expect(html).toContain('请先保存旧版记录');
  expect(html).toMatch(/<button(?=[^>]*aria-label="发送创作要求")(?=[^>]*disabled="")[^>]*>/);
  expect(html).not.toMatch(/<textarea[^>]*disabled=""/); expect(html).not.toMatch(/<button[^>]*aria-label="新建对话"[^>]*disabled=""/);
 });

 it('adds the same history and import affordances to the full script editor without replacing its document or draft', () => {
  const html = renderToStaticMarkup(createElement(ScriptEditor, { ...scriptProps, history: { readOnlyReason: '原节点已移除，可继续阅读', hasOlder: true, onLoadOlder: noOp, onRefresh: noOp, coverage: 'legacy_partial' } }));
  expect(html).toContain('新建剧本对话'); expect(html).toContain('对话记录'); expect(html).toContain('查看更早记录');
  expect(html).toContain('原节点已移除，可继续阅读'); expect(html).toContain('剧本未发草稿'); expect(html).toContain('客户端提示');
  expect(html).toMatch(/<button[^>]*aria-label="发送创作指令"[^>]*disabled=""/); expect(html).not.toMatch(/<textarea[^>]*aria-label="剧本创作指令"[^>]*disabled=""/);
 });

 it('blocks creating or sending while loading or importing while preserving editable drafts', () => {
  for (const history of [{ loading: true }, { importing: true }]) {
   const workspace = renderToStaticMarkup(createElement(WorkspaceAssistant, { ...workspaceProps, history }));
   const script = renderToStaticMarkup(createElement(ScriptEditor, { ...scriptProps, history }));
   expect(workspace).toMatch(/<button(?=[^>]*aria-label="新建对话")(?=[^>]*disabled="")[^>]*>/);
   expect(workspace).toMatch(/<button(?=[^>]*aria-label="发送创作要求")(?=[^>]*disabled="")[^>]*>/);
   expect(script).toMatch(/<button(?=[^>]*aria-label="新建剧本对话")(?=[^>]*disabled="")[^>]*>/);
   expect(script).toMatch(/<button(?=[^>]*aria-label="发送创作指令")(?=[^>]*disabled="")[^>]*>/);
   expect(workspace).not.toMatch(/<textarea[^>]*disabled=""/); expect(script).not.toMatch(/<textarea[^>]*aria-label="剧本创作指令"[^>]*disabled=""/);
  }
 });
});
