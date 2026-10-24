import type { Project } from '@/lib/studio';

// Importing a legacy JSON draft grants no permission to consume its saved
// launch intent. Keep the authoring data and ordinary view preferences.
export function withoutImportedLaunchIntent(project: Project): Project {
  const studio = project.script.scriptStudio;
  if (!studio) return project;
  const { pendingInstruction: _instruction, paintFirst: _paint, reveal: _reveal, ...authoring } = studio;
  return { ...project, script: { ...project.script, scriptStudio: authoring } };
}
