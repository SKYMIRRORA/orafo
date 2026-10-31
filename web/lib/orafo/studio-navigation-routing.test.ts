import { readFileSync } from 'node:fs';
import ts from 'typescript';
import { describe, expect, it, vi } from 'vitest';
import { resolveDeveloperRoute, resolveFeaturesRoute } from './developer-navigation';
import { resolveBotRoute, splitHashRoute } from './studio-shell-mode';

const page = ts.createSourceFile('page.tsx', readFileSync(new URL('../../app/page.tsx', import.meta.url), 'utf8'), ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
const routing = ts.createSourceFile('community-routing.ts', readFileSync(new URL('./community-routing.ts', import.meta.url), 'utf8'), ts.ScriptTarget.Latest, true);

function findOne(root: ts.SourceFile, predicate: (node: ts.Node) => boolean): ts.Node {
  const matches: ts.Node[] = [];
  function visit(node: ts.Node) {
    if (predicate(node)) matches.push(node);
    ts.forEachChild(node, visit);
  }
  visit(root);
  if (matches.length !== 1) throw new Error(`Expected one replay target, found ${matches.length}`);
  return matches[0];
}

function arrow(name: string): ts.ArrowFunction {
  const declaration = findOne(page, node => ts.isVariableDeclaration(node) && ts.isIdentifier(node.name) && node.name.text === name) as ts.VariableDeclaration;
  if (!declaration.initializer || !ts.isArrowFunction(declaration.initializer)) throw new Error(`${name} is no longer an arrow function`);
  return declaration.initializer;
}

function replay<T>(node: ts.Node, file: ts.SourceFile, bindings: Record<string, unknown>): T {
  const expression = ts.isFunctionDeclaration(node) && node.body
    ? ts.factory.createFunctionExpression(undefined, node.asteriskToken, node.name, node.typeParameters, node.parameters, node.type, node.body)
    : node;
  const source = ts.createPrinter().printNode(ts.EmitHint.Unspecified, expression, file);
  const output = ts.transpileModule(`return (${source});`, {
    compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.None },
  }).outputText;
  return new Function(...Object.keys(bindings), output)(...Object.values(bindings)) as T;
}

// The actual page closures run against in-memory state. No React render,
// browser storage, API request or business mutation is involved in this replay.
function replayContext(initialHash: string) {
  const state = {
    view: 'explore', filter: 'mine', botId: 'old-bot',
    botRoute: resolveBotRoute(initialHash), shellMode: 'agent', unknownRoute: null as unknown,
  };
  const location = { hash: initialHash };
  const history = { pushState: vi.fn((_data: unknown, _title: string, hash: string) => { location.hash = hash; }) };
  let handleHash = () => {};
  const window = {
    location, history, scrollTo: vi.fn(),
    dispatchEvent: vi.fn((event: { type: string }) => { if (event.type === 'popstate') handleHash(); return true; }),
  };
  const setters = {
    setNavigationNotice: vi.fn(), clearHelpNavigation: vi.fn(), setQuery: vi.fn(), setActiveSkillId: vi.fn(),
    setView: (value: string) => { state.view = value; },
    setFilter: (value: string) => { state.filter = value; },
    setBotId: (value: string) => { state.botId = value; },
    setBotRoute: (value: ReturnType<typeof resolveBotRoute>) => { state.botRoute = value; },
    setShellMode: (value: string) => { state.shellMode = value; },
    setUnknownRoute: (value: unknown) => { state.unknownRoute = value; },
    setModePersistKind: vi.fn(),
  };
  const navigate = replay<(view: string) => void>(arrow('navigate'), page, {
    ...setters, developer: false, developerTool: null, history, window,
  });
  handleHash = replay<() => void>(arrow('handleHash'), page, {
    ...setters, location, navigation: 0, helpHistoryHandler: { current: () => false },
    developerAccess: { current: false }, resolveDeveloperRoute, resolveFeaturesRoute,
    splitHashRoute, resolveBotRoute, writeStudioShellMode: () => true,
  });
  const declaration = findOne(routing, node => ts.isFunctionDeclaration(node) && node.name?.text === 'navigateHash');
  const navigateHash = replay<(hash: string) => void>(declaration, routing, {
    window, PopStateEvent: class { constructor(public type: string) {} },
  });
  const sidebar = findOne(page, node => ts.isJsxSelfClosingElement(node) && node.tagName.getText(page) === 'StudioSidebar') as ts.JsxSelfClosingElement;
  const callback = sidebar.attributes.properties.find(attribute => ts.isJsxAttribute(attribute) && attribute.name.getText(page) === 'onNavigate');
  if (!callback || !ts.isJsxAttribute(callback) || !callback.initializer || !ts.isJsxExpression(callback.initializer) || !callback.initializer.expression) throw new Error('Sidebar onNavigate callback missing');
  const sidebarNavigate = replay<(view: string) => void>(callback.initializer.expression, page, { ...setters, navigate, navigateHash });
  return { state, location, history, window, navigate, sidebarNavigate };
}

describe('studio navigation actual closure replay', () => {
  it('clears the old project-material filter when a home link navigates directly to examples', () => {
    const target = replayContext('#assets/project-original');
    target.navigate('home');
    expect(target.state.filter).toBe('mine');
    target.navigate('explore');
    expect(target.state.view).toBe('explore');
    expect(target.state.filter).toBe('all');
    expect(target.location.hash).toBe('#explore');
    // This path does not rely on a hash/popstate event to clear the filter.
    expect(target.window.dispatchEvent).not.toHaveBeenCalled();
  });

  it.each(['#bot/local-assistant', '#bot-admin', '#bot/4b8e6125-2cad-49c0-aacb-4155856c894e'])('reparses the resident Bot list after leaving %s', initialHash => {
    const target = replayContext(initialHash);
    target.sidebarNavigate('bot');
    expect(target.location.hash).toBe('#bot');
    expect(target.state.view).toBe('bot');
    expect(target.state.botRoute).toEqual({ kind: 'list', hash: '#bot' });
    expect(target.state.botId).toBe('');
    expect(target.state.shellMode).toBe('bot');
    expect(target.window.dispatchEvent).toHaveBeenCalledTimes(1);
    expect(target.history.pushState).toHaveBeenCalledTimes(1);
  });
});
