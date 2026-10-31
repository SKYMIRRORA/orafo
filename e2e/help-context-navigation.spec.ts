import { readFileSync } from 'node:fs';
import { writeFile } from 'node:fs/promises';
import { expect, test, type Locator, type Page } from '@playwright/test';
import { actions, capture, catalog, entry, evidence, expectDraft, expectReading, help, helpMember, homeDraft, ids, launch, openWorkbenchHelp, original, prepare, proof, reader, recordLedger, returnHelp, settle } from './help-test-fixtures';

type Topic = { label: string; article: string; heading: string };
const topics = JSON.parse(readFileSync(new URL('../docs/help/topics.json', import.meta.url), 'utf8')) as Record<string, Topic>;
test.afterEach(recordLedger);

async function expectTopic(page: Page, topicId: string) {
  const topic = topics[topicId];
  expect(topic, `Known topic ${topicId}`).toBeTruthy();
  const article = catalog.find(value => value.id === topic.article);
  expect(article).toBeTruthy();
  await settle(help(page));
  await expect(reader(page).getByRole('heading', { level: 1, name: article!.title, exact: true })).toBeAttached();
  const heading = reader(page).getByRole('heading', { name: topic.heading, exact: true });
  await expect(heading).toBeFocused();
  await expect(heading).toBeInViewport();
  const actualId = await heading.getAttribute('id');
  expect(actualId).toMatch(new RegExp(`^help-${topic.article}-heading-`));
  await page.evaluate(async () => { await new Promise(requestAnimationFrame); await new Promise(requestAnimationFrame); });
  await expect(heading).toBeFocused();
  return { topic: topicId, article: topic.article, heading: topic.heading, actualId };
}

async function openShellHelp(page: Page, topic: string) {
  await openStudioMenuItem(page, '帮助');
  return expectTopic(page, topic);
}

async function openStudioMenuItem(page: Page, name: string) {
  await page.getByRole('button', { name: '工作室菜单', exact: true }).click();
  await page.getByRole('menuitem', { name, exact: true }).click();
}

async function openCreativeResources(page: Page) {
  await page.getByRole('navigation', { name: '主导航', exact: true }).getByRole('button', { name: '发现', exact: true }).click();
  await page.getByRole('navigation', { name: '知识库二级导航', exact: true }).getByRole('link', { name: '创作资源', exact: true }).click();
}

async function openTopic(page: Page, topic: string, scope?: Locator) {
  const trigger = (scope ?? page).locator(`[data-help-topic="${topic}"]:visible`).first();
  await expect(trigger).toHaveRole('button');
  await expect(trigger).toHaveAccessibleName(`查看${topics[topic].label}帮助`);
  await expect(trigger.locator('svg')).toBeVisible();
  if (!(await trigger.getAttribute('class'))?.includes('is-compact')) await expect(trigger).toContainText('帮助');
  await trigger.click();
  return expectTopic(page, topic);
}

async function closeHelp(page: Page) {
  await help(page).getByRole('button', { name: '关闭帮助', exact: true }).click();
  await expect(help(page)).toBeHidden();
}

async function chooseUnrelatedArticle(page: Page) {
  const menu = help(page).getByRole('button', { name: '打开文档目录', exact: true });
  if (await menu.isVisible()) await menu.click();
  const article = catalog.find(item => item.id === 'recovery')!;
  await page.getByRole('navigation', { name: '帮助文档目录', exact: true }).getByRole('button', { name: article.title, exact: true }).click();
  await reader(page).evaluate(element => { element.scrollTop = element.scrollHeight; });
  await expect(reader(page).getByRole('heading', { level: 1, name: article.title, exact: true })).toBeAttached();
}

test('fresh function help overrides a previous article across pages and on a repeated request, while return-help resumes reading', async ({ page }) => {
  const prepared = await prepare(page);
  const input = page.getByRole('textbox', { name: '你的创作想法', exact: true });
  const draft = await capture(input, homeDraft);
  const visited = [await openShellHelp(page, 'home')];
  await page.screenshot({ path: `${evidence}/context-home-section.png` });
  await chooseUnrelatedArticle(page);
  await closeHelp(page);
  await expectDraft(input, draft, false);
  visited.push(await openShellHelp(page, 'home'));
  await closeHelp(page);
  for (const topic of ['projects', 'knowledge', 'messages'] as const) {
    if (topic === 'messages') await openStudioMenuItem(page, '消息');
    else await page.getByRole('navigation', { name: '主导航', exact: true }).getByRole('button', { name: topic === 'projects' ? '项目' : '发现', exact: true }).click();
    visited.push(topic === 'projects' ? await openShellHelp(page, topic) : await openTopic(page, topic));
    await chooseUnrelatedArticle(page);
    await closeHelp(page);
    visited.push(topic === 'projects' ? await openShellHelp(page, topic) : await openTopic(page, topic));
    await closeHelp(page);
  }
  await page.getByRole('navigation', { name: '主导航', exact: true }).getByRole('button', { name: '首页', exact: true }).click();
  await openShellHelp(page, 'home');
  const source = await launch(page, 'nav.tools');
  await returnHelp(page).click();
  await expectReading(page, source);
  await closeHelp(page);
  await original(page).click();
  await expect(page.getByRole('textbox', { name: '你的创作想法', exact: true })).toHaveValue(homeDraft);
  await proof(page, 'context-fresh-and-resume', prepared, { visited, resumedArticle: source.article.id, resumedScroll: source.scroll });
});

test('function help targets the current modal and settings tab without replacing unsubmitted form drafts', async ({ page }) => {
  const prepared = await prepare(page);
  await page.getByRole('button', { name: '首页新建菜单', exact: true }).click();
  await page.getByRole('menuitem', { name: '新建创作', exact: true }).click();
  const form = page.getByRole('dialog', { name: '新建', exact: true });
  const title = form.getByRole('textbox', { name: '项目名称', exact: true });
  const titleDraft = await capture(title, '当前新建表单的未提交名称');
  const idea = form.getByPlaceholder('画面里有谁？故事在哪里发生？你希望它带来什么感受？', { exact: true });
  const ideaDraft = await capture(idea, '当前新建表单的材料与光标需要原样保留。');
  const visited = [await openTopic(page, 'new-project', form)];
  await page.screenshot({ path: `${evidence}/context-new-form-section.png` });
  await closeHelp(page);
  await expectDraft(title, titleDraft, false); await expectDraft(idea, ideaDraft, false);
  await page.screenshot({ path: `${evidence}/context-new-form.png` });
  await page.keyboard.press('Escape'); await expect(form).toBeHidden();
  await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
  await page.getByRole('button', { name: '个人中心', exact: true }).click();
  await page.getByRole('main', { name: '个人中心', exact: true }).getByRole('button', { name: '工作室设置', exact: true }).click();
  const settings = page.locator('.account-settings:visible');
  await settings.getByRole('tab', { name: '个人智能体', exact: true }).click();
  const preference = page.getByRole('textbox', { name: '协作偏好', exact: true });
  const preferenceDraft = await capture(preference, '本次尚未保存的偏好，先列选择再开始。');
  visited.push(await openTopic(page, 'personal-settings', settings));
  await closeHelp(page); await expectDraft(preference, preferenceDraft, false);
  await settings.getByRole('tab', { name: 'Hooks', exact: true }).click();
  visited.push(await openTopic(page, 'hooks', settings));
  await closeHelp(page);
  await expect(settings.getByRole('tab', { name: 'Hooks', exact: true })).toHaveAttribute('aria-selected', 'true');
  await proof(page, 'context-modal-drafts', prepared, { visited });
});

test('Workbench script, novel, timeline, records and progress help land on their actual sections and preserve source drafts', async ({ page }) => {
  test.setTimeout(180_000);
  const assistantText = '工程中的未发送要求保持原来的内容与光标。';
  const instructionText = '这段剧本创作要求还没有发送，请原样保留。';
  const prepared = await prepare(page, { project: true, savedDraft: scope => scope.targetObjectId === ids.story ? instructionText : assistantText });
  const assistant = page.getByRole('textbox', { name: '给创作助手的要求', exact: true });
  const assistantDraft = await capture(assistant, assistantText);
  const caretObservations: Record<string, unknown>[] = [];
  const observeCaret = async (phase: string) => {
    const state = await assistantDraft.handle.evaluate(element => {
      const start = element.selectionStart, end = element.selectionEnd;
      if (start === null || end === null) throw new Error('The original assistant must support text selection');
      return { connected: element.isConnected, value: element.value, start, end, scroll: element.scrollTop };
    });
    expect(state.connected, 'The original assistant remains mounted behind source dialogs').toBe(true);
    caretObservations.push({ phase, ...state });
    await writeFile(`${evidence}/context-workbench-caret-observations.json`, JSON.stringify(caretObservations, null, 2));
    return state;
  };
  await observeCaret('initial-captured-draft');
  await page.getByRole('button', { name: '故事', exact: true }).click();
  const script = page.locator('.script-editor-dialog:visible');
  const instruction = script.getByRole('textbox', { name: '剧本创作指令', exact: true });
  const instructionDraft = await capture(instruction, instructionText);
  await observeCaret('after-ordinary-open-script-before-first-help');
  const visited = [await openTopic(page, 'script', script)];
  await page.screenshot({ path: `${evidence}/context-script-section.png` });
  await closeHelp(page); await expectDraft(instruction, instructionDraft, false);
  await script.getByRole('button', { name: '小说改编', exact: true }).click();
  const novel = page.getByRole('dialog', { name: '小说改编工作区', exact: true });
  const novelTitle = novel.getByPlaceholder('填写原著名称', { exact: true });
  const novelTitleDraft = await capture(novelTitle, '尚未导入的小说原著');
  const novelText = novel.getByPlaceholder('按原文粘贴，章节标题会参与识别。', { exact: true });
  const novelTextDraft = await capture(novelText, '第一章 清晨\n尚未保存的原著全文，不能因阅读帮助丢失。');
  visited.push(await openTopic(page, 'novel', novel));
  await closeHelp(page); await expectDraft(novelTitle, novelTitleDraft, false); await expectDraft(novelText, novelTextDraft, false);
  await novel.getByRole('button', { name: '返回画布', exact: true }).click();
  await expect(script).toBeVisible();
  await script.getByRole('button', { name: '返回画布', exact: true }).click();
  await observeCaret('after-ordinary-script-novel-return');
  for (const [action, topic, selector] of [
    ['project.timeline', 'timeline', '.film-timeline:visible'],
    ['project.records', 'creation-records', '.free-workspace:visible'],
    ['project.progress', 'progress', '.progress-drawer:visible'],
  ] as const) {
    expect(actions[action].project).toBe(true);
    await expect(assistant).toHaveValue(assistantDraft.value);
    expect(await assistant.evaluate((element, previous) => element === previous, assistantDraft.handle)).toBe(true);
    const journeyDraft = { ...assistantDraft, ...await observeCaret(`before-help-journey:${action}`) };
    await openWorkbenchHelp(page);
    await launch(page, action);
    visited.push(await openTopic(page, topic, page.locator(selector)));
    await closeHelp(page);
    await original(page).click();
    await observeCaret(`after-return-original:${action}`);
    await expectDraft(assistant, journeyDraft, false);
  }
  await proof(page, 'context-workbench-panels', prepared, { project: ids.project, visited, unsentScript: true, unsavedNovel: true });
});

test('tool material and plugin help preserve the current material, tag, search and detail instead of opening a previous document', async ({ page }) => {
  // This journey edits a writable preparation form with explicit synthetic
  // capability receipts. The fixture still rejects every HTTP mutation.
  const prepared = await prepare(page, { runtimeCapabilities: ['text.generate', 'image.generate', 'video.generate'].map(id => ({ id, available: true, model: 'synthetic-read-only-help' })) });
  await openCreativeResources(page);
  await page.getByRole('combobox', { name: '创作资源类型', exact: true }).selectOption('tools');
  await page.getByRole('button', { name: '查看剧本转动画详情', exact: true }).click();
  const detail = page.locator('[role="dialog"]:visible').filter({ has: page.locator('[data-help-topic="tool-detail"]') });
  const visited = [await openTopic(page, 'tool-detail', detail)];
  await closeHelp(page);
  await detail.getByRole('button', { name: '打开工具', exact: true }).click();
  const title = page.getByRole('textbox', { name: '作品名称', exact: true });
  const titleDraft = await capture(title, '未准备工程的动画作品');
  const material = page.getByRole('textbox', { name: /^创作要求/ });
  const materialDraft = await capture(material, '保留已有故事、人物与动画风格，不提交创建。');
  const ratio = page.getByRole('combobox', { name: '画幅', exact: true });
  await ratio.selectOption('9:16');
  visited.push(await openTopic(page, 'tool-preparation'));
  await page.screenshot({ path: `${evidence}/context-tool-material-section.png` });
  await closeHelp(page);
  await expectDraft(title, titleDraft, false); await expectDraft(material, materialDraft, false);
  await expect(ratio).toHaveValue('9:16');
  await page.getByRole('button', { name: '全部工具', exact: true }).click();
  await page.getByRole('combobox', { name: '创作资源类型', exact: true }).selectOption('connections');
  const query = page.getByRole('searchbox', { name: '搜索插件与连接', exact: true });
  const queryDraft = await capture(query, '文字');
  const tags = page.getByRole('combobox', { name: '连接用途标签', exact: true });
  const tag = await tags.locator('option').evaluateAll(options => options.map(option => (option as HTMLOptionElement).value).find(value => value !== ''));
  expect(tag).toBeTruthy(); await tags.selectOption(tag!);
  visited.push(await openTopic(page, 'connections'));
  await closeHelp(page); await expectDraft(query, queryDraft, false); await expect(tags).toHaveValue(tag!);
  await tags.selectOption('');
  await page.locator('.ctd-connection-card:visible').first().click();
  const connection = page.locator('[role="dialog"]:visible').filter({ has: page.locator('[data-help-topic="connection-detail"]') });
  const originalDetail = await connection.elementHandle();
  visited.push(await openTopic(page, 'connection-detail', connection));
  await closeHelp(page); await expect(connection).toBeVisible();
  expect(await connection.evaluate((node, originalNode) => node === originalNode, originalDetail)).toBe(true);
  await page.screenshot({ path: `${evidence}/context-connection-detail.png` });
  await proof(page, 'context-tools-and-connections', prepared, { visited, preservedRatio: '9:16', preservedTag: tag, preservedQuery: '文字' });
});

test('local utility help preserves the original input and completed worker result without an API write', async ({ page }) => {
  const prepared = await prepare(page);
  await openCreativeResources(page);
  await page.getByRole('combobox', { name: '创作资源类型', exact: true }).selectOption('tools');
  await page.getByRole('button', { name: '查看正则提取详情', exact: true }).click();
  const detail = page.locator('[role="dialog"]:visible').filter({ has: page.getByRole('heading', { name: '正则提取', exact: true }) });
  await detail.getByRole('button', { name: '打开工具', exact: true }).click();
  const input = page.getByRole('textbox', { name: '待匹配文本', exact: true });
  const value = '镜头 01：雨夜来信\n镜头 02：灯下等候';
  const draft = await capture(input, value);
  await page.getByRole('textbox', { name: '正则表达式', exact: true }).fill('镜头\\s*(\\d+)');
  await page.getByRole('textbox', { name: '匹配标志', exact: true }).fill('gmu');
  await page.getByRole('button', { name: '开始处理', exact: true }).click();
  const output = page.getByRole('textbox', { name: '结果文本', exact: true });
  await expect(output).toBeVisible();
  await expect(output).toHaveAttribute('readonly', '');
  const result = await output.inputValue();
  expect(JSON.parse(result)).toEqual({
    indexUnit: 'UTF-16', limitReached: false,
    matches: [{ match: '镜头 01', index: 0, groups: ['01'] }, { match: '镜头 02', index: 11, groups: ['02'] }],
  });
  const outputDOM = await output.elementHandle();
  await output.focus();
  await output.evaluate(element => (element as HTMLTextAreaElement).setSelectionRange(2, 7));
  const outputScroll = await output.evaluate(element => element.scrollTop);
  const visited = [await openTopic(page, 'local-utility', page.locator('.lu-input-panel'))];
  await page.screenshot({ path: `${evidence}/context-local-utility-section.png` });
  await closeHelp(page);
  await expectDraft(input, draft, false);
  await expect(output).toHaveValue(result);
  expect(await output.evaluate((element, previous) => element === previous, outputDOM)).toBe(true);
  expect(await output.evaluate(element => ({ start: (element as HTMLTextAreaElement).selectionStart, end: (element as HTMLTextAreaElement).selectionEnd, scroll: element.scrollTop }))).toEqual({ start: 2, end: 7, scroll: outputScroll });
  await page.screenshot({ path: `${evidence}/context-local-utility.png` });
  await proof(page, 'context-local-utility', prepared, { visited, utility: 'utility-regex-extract', completedMatches: 2, originalInputAndResultDOM: true });
});

test('developer function help preserves transfer filters while non-developers cannot reach the center through legacy routes', async ({ page }) => {
  const prepared = await prepare(page, { developer: true });
  await page.route('**/api/v1/uploads/history?*',route=>{
    const request=route.request(),url=new URL(request.url());
    expect(request.method()).toBe('GET');expect(Object.fromEntries(url.searchParams)).toEqual({scope:'active'});
    expect(request.headers()['x-orafo-actor-id']).toBe(prepared.session.user.id);expect(request.headers()['x-orafo-workspace-id']).toBe(prepared.session.workspace.id);
    prepared.ledger.reads.push(url.pathname+url.search);return route.fulfill({json:{items:[],nextCursor:''}});
  });
  await openStudioMenuItem(page, '开发者中心');
  const center = page.getByRole('region', { name: '开发者中心', exact: true });
  const navigation = page.getByRole('navigation', { name: '开发者工具', exact: true });
  await navigation.getByRole('button', { name: '智能体', exact: true }).click();
  const directory = center.getByRole('region', { name: '系统智能体目录', exact: true });
  await expect(directory).toBeVisible();
  await expect(navigation.getByRole('button', { name: '智能体', exact: true })).toHaveAttribute('aria-current', 'page');
  const agentQuery = directory.getByRole('searchbox', { name: '搜索系统智能体', exact: true });
  const agentDraft = await capture(agentQuery, '主导演');
  const agentRole = directory.getByRole('button', { name: new RegExp('^' + helpMember.title + '，' + helpMember.name + '$') });
  await expect(agentRole).toBeVisible();
  const agentTag = await agentRole.locator('.resource-tag').first().innerText();
  expect(agentTag).not.toBe('');
  const category = directory.getByRole('complementary', { name: '智能体职责分类', exact: true });
  const agentTagButton = category.getByRole('button').filter({ has: page.getByText(agentTag, { exact: true }) });
  await agentTagButton.click();await expect(agentTagButton).toHaveAttribute('aria-pressed','true');
  const visited = [await openTopic(page,'developer-agents',center)];await closeHelp(page);
  await expectDraft(agentQuery,agentDraft,false);await expect(agentTagButton).toHaveAttribute('aria-pressed','true');
  await agentRole.click();
  const agentDetail = directory.getByRole('article', { name: helpMember.title+'详情', exact: true });
  await expect(agentDetail.getByRole('heading', { name: helpMember.name, exact: true })).toBeVisible();
  const prompt = agentDetail.getByRole('textbox', { name: '专业系统提示词', exact: true });
  await expect(prompt).toHaveValue(helpMember.professionalPrompt);
  const promptText=helpMember.professionalPrompt+'\n本机帮助验收：未保存或启用的配置注记。';
  const promptDraft=await capture(prompt,promptText);
  const request=agentDetail.getByRole('textbox',{name:'给'+helpMember.name+'的请求',exact:true});
  const requestText='主导演尚未发送的请求，保留原句。';
  const requestDraft=await capture(request,requestText);
  await expect(agentQuery).toHaveCount(0);expect(await agentDraft.handle.evaluate(element=>element.isConnected)).toBe(false);
  const agentDetailDOM=await agentDetail.elementHandle();
  visited.push(await openTopic(page,'developer-agents',center));await page.screenshot({path:evidence+'/context-developer-agent-section.png'});await closeHelp(page);
  await expectDraft(prompt,promptDraft,false);await expectDraft(request,requestDraft,false);
  expect(await agentDetail.evaluate((element,previous)=>element===previous,agentDetailDOM)).toBe(true);
  visited.push(await openShellHelp(page,'developer-agents'));await closeHelp(page);
  await expectDraft(prompt,promptDraft,false);await expectDraft(request,requestDraft,false);
  expect(await agentDetail.evaluate((element,previous)=>element===previous,agentDetailDOM)).toBe(true);
  await page.screenshot({path:evidence+'/context-developer-agent-source.png'});
  await agentDetail.getByRole('button',{name:'全部智能体',exact:true}).click();
  await expect(agentQuery).toHaveValue(agentDraft.value);await expect(agentTagButton).toHaveAttribute('aria-pressed','true');await expect(agentRole).toBeVisible();
  // Reopening proves both actual local editors recover their own unsent bytes;
  // no configuration save, activation or member request is sent to the API.
  await agentRole.click();await expect(prompt).toHaveValue(promptText);await expect(request).toHaveValue(requestText);
  await agentDetail.getByRole('button',{name:'全部智能体',exact:true}).click();
  await expect(agentQuery).toHaveValue(agentDraft.value);await expect(agentTagButton).toHaveAttribute('aria-pressed','true');
  await navigation.getByRole('button', { name: '传输台', exact: true }).click();
  await expect(navigation.getByRole('button', { name: '传输台', exact: true })).toHaveAttribute('aria-current', 'page');
  await expect(center.getByRole('button', { name: '刷新记录', exact: true })).toBeEnabled();
  const query = center.getByRole('searchbox', { name: '搜索传输文件', exact: true });
  const draft = await capture(query, '未完成的镜头原件');
  const state = center.getByRole('combobox', { name: '上传状态', exact: true });
  await state.selectOption('pending');
  const stateDOM = await state.elementHandle();
  const projectReadsBeforeHelp = prepared.ledger.reads.filter(value => value.startsWith('/api/v1/projects/page')).length;
  visited.push(await openTopic(page, 'developer', center));
  await page.screenshot({ path: `${evidence}/context-developer-section.png` });
  await closeHelp(page);
  await expectDraft(query, draft, false);
  await expect(state).toHaveValue('pending');
  expect(await state.evaluate((element, previous) => element === previous, stateDOM)).toBe(true);
  expect(prepared.ledger.reads.filter(value => value.startsWith('/api/v1/projects/page')).length).toBe(projectReadsBeforeHelp);
  await page.screenshot({ path: `${evidence}/context-developer-source.png` });
  await proof(page, 'context-developer-draft', prepared, { visited, preservedState: 'pending', projectReadsBeforeHelp, preservedAgentQuery: '主导演', preservedAgentTag: agentTag, directoryControlsRemountForMemberNavigation: true, preservedAgentDetailDOM: true, preservedMemberPromptDOM: true, memberDTO: 'explicit synthetic GET shape with tracked director text; no runtime or writes', agentHelpSources: ['header', 'sidebar'] });

  const denied = await page.context().newPage();
  try {
    const deniedPrepared = await prepare(denied);
    await denied.getByRole('button', { name: '工作室菜单', exact: true }).click();
    await expect(denied.getByRole('menuitem', { name: '开发者中心', exact: true })).toHaveCount(0);
    await expect(denied.getByRole('menuitem', { name: '功能与进度', exact: true })).toHaveCount(0);
    await denied.keyboard.press('Escape');
    const deniedRoutes = ['#transfers', '#developer/console', '#developer/agents'];
    for (const hash of deniedRoutes) {
      await denied.evaluate(value => { window.location.hash = value; }, hash);
      await expect.poll(() => new URL(denied.url()).hash).toBe('#home');
      await expect(denied.getByRole('textbox', { name: '你的创作想法', exact: true })).toBeVisible();
      await expect(denied.locator('.developer-center')).toHaveCount(0);
      await expect(denied.locator('[data-help-topic="developer"]')).toHaveCount(0);
    }
    await proof(denied, 'context-nondeveloper-gate', deniedPrepared, { deniedRoutes });
  } finally {
    await recordLedger({ page: denied }, test.info(), 'nondeveloper');
    await denied.close();
  }
});
