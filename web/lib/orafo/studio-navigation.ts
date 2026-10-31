import { CREATIVE_SHELL_RESIDENT_NAV } from './creative-shell-resident-nav';

// WEB1's rendering adapter reads feat-c's registry instead of a second list.
export const STUDIO_PRIMARY_NAV = CREATIVE_SHELL_RESIDENT_NAV.map(item => ({
  id: item.key, name: item.label, target: item.routeKey,
}));

export type StudioPrimaryDestination = typeof STUDIO_PRIMARY_NAV[number]['id'];

export function studioPrimaryDestination(view: string): StudioPrimaryDestination | null {
  if (view === 'home') return 'home';
  if (['projects', 'editor', 'director'].includes(view)) return 'projects';
  if (['discover', 'knowledge', 'explore', 'assets', 'asset-management', 'tools', 'skills', 'skill', 'creative-admin', 'community'].includes(view)) return 'discover';
  if (['bot', 'bot-detail', 'bot-admin'].includes(view)) return 'bot';
  return null;
}

export function isKnowledgeDestination(view: string) {
  return ['knowledge', 'tools', 'skills', 'skill'].includes(view);
}
