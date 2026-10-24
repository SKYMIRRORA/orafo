import topics from '../../../docs/help/topics.json';

export const helpTopics = topics;
export type HelpTopicId = keyof typeof topics;
export type HelpOpenRequest = { id: number; topic: HelpTopicId };
export function helpTopicForView(view: string, filter = '', developerTool = ''): HelpTopicId {
  if (view === 'editor') return 'canvas';
  if (view === 'explore') return filter === 'mine' ? 'assets' : 'examples';
  if (view === 'skill') return 'skill-detail';
  if (view === 'developer') return developerTool === 'agents' ? 'developer-agents' : 'developer';
  return ['projects', 'knowledge', 'skills', 'tools', 'director', 'messages'].includes(view) ? view as HelpTopicId : 'home';
}
