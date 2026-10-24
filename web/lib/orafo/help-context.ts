import topics from '../../../docs/help/topics.json';

export const helpTopics = topics;
export type HelpTopicId = keyof typeof topics;
export type HelpOpenRequest = { id: number; topic: HelpTopicId };
export function helpTopicForView(view: string, filter = ''): HelpTopicId {
  if (view === 'editor') return 'canvas';
  if (view === 'explore') return filter === 'mine' ? 'assets' : 'examples';
  if (view === 'skill') return 'skill-detail';
  return ['projects', 'knowledge', 'skills', 'tools', 'director', 'messages', 'developer'].includes(view) ? view as HelpTopicId : 'home';
}
