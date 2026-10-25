import { draftObject, draftString } from './editor-draft';
import type { InspectionScope } from './sandbox-inspection';
import type { PythonOutput } from './python-execution';
import type { CollaborationLimits } from './execution-workbench';

export type PythonFormDraft = { open: boolean; code: string; assetIds: string[]; outputs: PythonOutput[] };
export type WebFormDraft = { urls: string; expanded: boolean };
export type WorkspaceFormDraft = Omit<PythonFormDraft, 'open'> & { name: string; workspaceId: string; sourceRunId: string; expanded: boolean; codeOpen: boolean };
export type CollaborationFormDraft = Omit<PythonFormDraft, 'open'> & { targetId: string; goal: string; urls: string; workspaceId: string; checkpointId: string; limits: CollaborationLimits; expanded: boolean; preparationOpen: boolean };
const ids = (v: unknown): v is string[] => Array.isArray(v) && v.length <= 16 && v.every(x => typeof x === 'string' && /^[a-f\d-]{36}$/i.test(x));
const id = (v: unknown): v is string => v === '' || typeof v === 'string' && /^[a-f\d-]{36}$/i.test(v);
const outputTypes: Record<string,string> = { 'result-json': 'application/json', 'result-text': 'text/plain', 'result-image': 'image/png' };
function pythonFields(v: unknown): Omit<PythonFormDraft, 'open'> | null {
 if (!draftObject(v) || !draftString(v.code) || !ids(v.assetIds) || !Array.isArray(v.outputs) || v.outputs.length > 3 || v.outputs.some(x => !draftObject(x) || outputTypes[String(x.slot)] !== x.mediaType) || new Set(v.outputs.map(x => x.slot)).size !== v.outputs.length) return null;
 return { code: v.code, assetIds: [...v.assetIds], outputs: v.outputs.map(x => ({ slot:x.slot, mediaType:x.mediaType })) };
}
export function parsePythonFormDraft(v: unknown): PythonFormDraft | null { const fields=pythonFields(v); return fields && draftObject(v) && typeof v.open === 'boolean' ? {...fields,open:v.open} : null; }
export function parseWebFormDraft(v: unknown): WebFormDraft | null { return draftObject(v) && draftString(v.urls) && typeof v.expanded === 'boolean' ? {urls:v.urls,expanded:v.expanded} : null; }
export function parseWorkspaceFormDraft(v: unknown): WorkspaceFormDraft | null {
 const fields=pythonFields(v);return fields && draftObject(v) && draftString(v.name,80) && id(v.workspaceId) && id(v.sourceRunId) && typeof v.expanded === 'boolean' && typeof v.codeOpen === 'boolean' ? {...fields,name:v.name,workspaceId:v.workspaceId,sourceRunId:v.sourceRunId,expanded:v.expanded,codeOpen:v.codeOpen} : null;
}
export function parseCollaborationFormDraft(v: unknown): CollaborationFormDraft | null {
 const fields=pythonFields(v);if(!fields || !draftObject(v) || !id(v.targetId) || !draftString(v.goal) || !draftString(v.urls) || !id(v.workspaceId) || !id(v.checkpointId) || !draftObject(v.limits) || typeof v.expanded !== 'boolean' || typeof v.preparationOpen !== 'boolean') return null;
 const keys=['maxConcurrent','maxModelCalls','maxTotalTokens','maxOutputTokensPerCall','maxStepsPerRole','maxContextBytes','maxToolCallsPerRole','maxDurationSeconds'] as const;
 const values=v.limits;
 if(keys.some(k=>typeof values[k] !== 'number' || !Number.isFinite(values[k]) || Math.abs(values[k] as number)>10_000_000)) return null;
 const limits=Object.fromEntries(keys.map(k=>[k,values[k]])) as CollaborationLimits;
 return {...fields,targetId:v.targetId,goal:v.goal,urls:v.urls,workspaceId:v.workspaceId,checkpointId:v.checkpointId,limits,expanded:v.expanded,preparationOpen:v.preparationOpen};
}
/** Only verified account/service and project identity may reopen a local form. */
export function executionFormDraftScope(namespace: string | null, scope: InspectionScope | undefined, task: readonly string[] | undefined, kind: string) {
 return namespace && scope ? [namespace,scope.projectId,scope.branchId,'execution-form',...(task ?? ['project-task']),kind] : null;
}
