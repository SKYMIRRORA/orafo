import { z } from 'zod';
import { fillMissingPositions, findNode, nextCardPosition, nextShotPosition, normalizeProject, updateNode, type Project, type StoryCard, type Point } from './studio.ts';

export const ASTRA_MODEL = 'gpt-6-astra';
export const PROMPT_VERSION = 'orafo-2026-09-15-v1';
export type AiAction = 'story' | 'node';
const key = z.string().min(1).max(120);
const title = z.string().trim().min(1).max(60);
const prompt = z.string().trim().min(1).max(4000);
const card = z.object({ key, title, prompt }).strict();
const shot = card.extend({ duration: z.number().min(1).max(60), movement: z.string().min(1).max(100), characters: z.array(key).max(16), scenes: z.array(key).max(16) });
export const storyResultSchema = z.object({ reply: z.string().min(1).max(1000), script: z.object({ title, prompt }).strict(), characters: z.array(card).max(16), scenes: z.array(card).max(16), shots: z.array(shot).min(1).max(36) }).strict();
export const nodeResultSchema = z.object({ reply: z.string().min(1).max(1000), title, prompt }).strict();
export type StoryResult = z.infer<typeof storyResultSchema>;
export type NodeResult = z.infer<typeof nodeResultSchema>;
const contextCard = z.object({ key, title: z.string().max(60), prompt: z.string().max(4000) }).strict();
export const aiInputSchema = z.object({
 requestId: z.string().uuid(), projectId: key, nodeId: key, instruction: z.string().trim().min(1).max(4000),
 context: z.object({
  title: z.string().max(60), story: z.string().max(8000), style: z.string().max(100), ratio: z.string().max(20),
  node: z.object({ kind: z.enum(['script', 'character', 'scene', 'shot']), title: z.string().max(60), prompt: z.string().max(4000), messages: z.array(z.object({ role: z.enum(['user', 'agent']), text: z.string().max(2000) }).strict()).max(8) }).strict(),
  characters: z.array(contextCard).max(16), scenes: z.array(contextCard).max(16),
  shots: z.array(contextCard.extend({ duration: z.number().min(1).max(60), movement: z.string().max(100), characters: z.array(key).max(16), scenes: z.array(key).max(16) })).max(36),
 }).strict(),
 referenceImage: z.string().max(2_800_000).regex(/^data:image\/(?:jpeg|png|webp);base64,[A-Za-z0-9+/]+={0,2}$/).optional(),
}).strict();
export type AiInput = z.infer<typeof aiInputSchema>;
export const aiResponseSchema = z.object({
 requestId: z.string().uuid(), projectId: key, nodeId: key, action: z.enum(['story', 'node']),
 model: z.literal(ASTRA_MODEL), promptVersion: z.literal(PROMPT_VERSION), responseId: z.string().min(1).max(200),
 result: z.union([storyResultSchema, nodeResultSchema]),
 usage: z.object({ inputTokens: z.number().nonnegative(), outputTokens: z.number().nonnegative() }),
}).strict();
export type AiResponse = z.infer<typeof aiResponseSchema>;
export type AiJob = { status: 'running'; instruction: string; action: AiAction } | { status: 'failed' | 'cancelled'; message: string; instruction: string; action: AiAction; loginRequired?: boolean };

export function buildAiContext(project: Project, nodeId: string, action: AiAction): AiInput['context'] {
 const p = normalizeProject(project);
 const node = findNode(p, nodeId);
 if (!node) throw new Error('节点已被删除');
 const currentShot = p.shots.find(s => s.id === nodeId);
 const pick = (c: StoryCard) => ({ key: c.id, title: c.title, prompt: c.prompt });
 return {
  title: p.title, story: p.script.prompt || p.prompt, style: p.style, ratio: p.ratio,
  node: { kind: node.kind, title: node.title, prompt: node.prompt, messages: node.messages.slice(-8).map(m => ({ role: m.role, text: m.text.slice(0, 2000) })) },
  characters: p.characters.filter(c => action === 'story' || c.id === nodeId || currentShot?.characters?.includes(c.id)).map(pick),
  scenes: p.scenes.filter(c => action === 'story' || c.id === nodeId || currentShot?.scenes?.includes(c.id)).map(pick),
  shots: p.shots.filter(s => action === 'story' || s.id === nodeId).map(s => ({ ...pick(s), duration: s.duration, movement: s.movement, characters: s.characters ?? [], scenes: s.scenes ?? [] })),
 };
}

export function aiFingerprint(project: Project, nodeId: string, action: AiAction) {
 return JSON.stringify({ context: buildAiContext(project, nodeId, action), image: findNode(project, nodeId)?.image || project.cover });
}

export function validateStory(result: StoryResult, context: AiInput['context']) {
 const groups = [result.characters, result.scenes, result.shots];
 const all = groups.flatMap(items => items.map(item => item.key));
 if (new Set(all).size !== all.length) throw new Error('生成结果包含重复节点');
 const previous = [context.characters, context.scenes, context.shots];
 previous.forEach((items, index) => { if (items.some(item => !groups[index].some(next => next.key === item.key))) throw new Error('生成结果缺少已有节点，请重试'); });
 for (const item of result.shots) {
  if (item.characters.some(id => !result.characters.some(c => c.key === id)) || item.scenes.some(id => !result.scenes.some(c => c.key === id))) throw new Error('生成结果包含无效的分镜关联');
 }
}

export function applyAiResponse(project: Project, nodeId: string, instruction: string, response: AiResponse): Project {
 if (response.projectId !== project.id || response.nodeId !== nodeId) throw new Error('生成结果与当前项目不匹配');
 const p = normalizeProject(project);
 const meta = findNode(p, nodeId);
 if (!meta) throw new Error('节点已被删除');
 const result = response.action === 'story' ? storyResultSchema.parse(response.result) : nodeResultSchema.parse(response.result);
 const messages = [...meta.messages, { role: 'user' as const, text: instruction }, { role: 'agent' as const, text: result.reply }].slice(-20);
 const generation = { model: response.model, responseId: response.responseId, requestId: response.requestId, promptVersion: response.promptVersion, createdAt: Date.now(), ...response.usage };
 if (response.action === 'node') {
  const patch = nodeResultSchema.parse(result);
  return updateNode(p, nodeId, { title: patch.title, prompt: patch.prompt, messages, generation });
 }
 if (nodeId !== p.script.id) throw new Error('故事生成只能写入剧本');
 const story = storyResultSchema.parse(result);
 validateStory(story, buildAiContext(p, nodeId, 'story'));
 const ids = new Map<string, string>();
 for (const group of [story.characters, story.scenes, story.shots]) for (const item of group) {
  const existing = [...p.characters, ...p.scenes, ...p.shots].find(c => c.id === item.key);
  ids.set(item.key, existing?.id ?? crypto.randomUUID());
 }
 const occupied = {
  character: p.characters.flatMap(c => c.position ? [c.position] : []),
  scene: p.scenes.flatMap(c => c.position ? [c.position] : []),
  shot: p.shots.flatMap(c => c.position ? [c.position] : []),
 };
 const mergeCard = (item: StoryResult['characters'][number], old: StoryCard[], kind: 'character' | 'scene' | 'shot') => {
  const existing = old.find(c => c.id === item.key);
  let position = existing?.position;
  if (!position) {
   const positions: Point[] = occupied[kind];
   position = kind === 'shot' ? nextShotPosition(positions.at(-1) ?? { x: 24, y: 724 }, positions, p.ratio) : nextCardPosition(kind, positions);
   positions.push(position);
  }
  return { ...(existing ?? { image: '' }), id: ids.get(item.key)!, title: item.title, prompt: item.prompt, position, generation };
 };
 return fillMissingPositions({
  ...p, prompt: story.script.prompt, script: { ...p.script, ...story.script, messages, generation },
  characters: story.characters.map(c => mergeCard(c, p.characters, 'character')), scenes: story.scenes.map(c => mergeCard(c, p.scenes, 'scene')),
  shots: story.shots.map(s => ({ ...mergeCard(s, p.shots, 'shot'), duration: s.duration, movement: s.movement, characters: s.characters.map(id => ids.get(id)!), scenes: s.scenes.map(id => ids.get(id)!) })), updatedAt: Date.now(),
 });
}
