"use client";

import { canvasRenderIndex, canvasEdgePartition, removableCanvasCount } from '@/lib/orafo/canvas-render-index';

import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, useSyncExternalStore, type PointerEvent as ReactPointerEvent } from 'react';
import { Clapperboard, History, Image as ImageIcon, Images, Keyboard, Layers3, Package, PanelsTopLeft, Pause, Play, Scissors, Sparkles, UserRound, Users, Workflow } from 'lucide-react';
import { FunctionHelp } from '@/components/function-help';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Slider } from '@/components/ui/slider';
import { toast } from 'sonner';
import { CanvasComposer, GenerateCountDialog } from '@/components/canvas/canvas-composer';
import { CanvasFilmstrip } from '@/components/canvas/canvas-filmstrip';
import { BoardModuleDialog } from '@/components/canvas/board-modules';
import { SmartEditDialog } from '@/components/canvas/smart-edit';
import { CanvasBoardSwitch, CanvasHelpMenu, CanvasPlaceMenu, CanvasProjectBar, CanvasSelectionBar, CanvasToolDock, CanvasTopActions, CanvasZoom, type CanvasAddAction } from '@/components/canvas/canvas-chrome';
import { CanvasFinder } from '@/components/canvas/canvas-finder';
import DirectorConsole from '@/components/director/director-console';
import { CanvasTutorialDialog, type CanvasTutorialAction } from '@/components/canvas/canvas-tutorial';
import { ProgressDrawer, ProgressPill } from '@/components/canvas/canvas-progress';
import { CanvasNode, type NodeTry } from '@/components/canvas/canvas-node';
import { NodeRelationsButton, NodeRelationsPanel } from '@/components/canvas/node-relations';
import { PosterEditor } from '@/components/canvas/poster-editor';
import { PosterRepaint } from '@/components/canvas/poster-repaint';
import { ScriptEditor } from '@/components/canvas/script-editor';
import { DramaReworkPanel } from '@/components/canvas/drama-rework-panel';
import { ProjectCollaboration } from '@/components/project-collaboration';
import type { TeamCreativeNavigation, TeamCreativeReturn } from '@/lib/orafo/project-team-creative';
import { WorkspaceAssistant } from '@/components/canvas/workspace-assistant';
import { CanvasAgentActions, CanvasMediaObservations, type CanvasAgentActionReceipt } from '@/components/canvas/canvas-agent-actions';
import type { MediaComposeRequest, MediaKind } from '@/lib/orafo/model-catalog';
import { boardFace, emptyPictureLayout, stickerCardLayout, typefaceCardLayout } from '@/lib/orafo/board-modules';
import { addSticker, STUDIO_FONTS, STUDIO_STICKERS, type StudioFontId, type StudioStickerId } from '@/lib/orafo/studio-packs';
import { batchAdOpenings, type SmartEditMode } from '@/lib/orafo/smart-edit';
import { isAudioNode, isEditNode, isTextNode, nodeStudioKind } from '@/lib/orafo/node-studio';
import { shownError } from '@/lib/orafo/shown-error';
import { CanvasStart } from '@/components/canvas/canvas-start';
import { CanvasAssetDrawer } from '@/components/canvas/canvas-asset-drawer';
import { CanvasShortcutPanel, CharacterLookDialog, GenerationHistoryDialog } from '@/components/canvas/canvas-utility-panels';
import { createCanvasShortcutGuard } from '@/lib/orafo/canvas-shortcuts';
import { CanvasDotField } from '@/components/canvas/canvas-dot-field';
import { dropBlankPlaceholder, hiddenBlankShot, isCanvasStart, scriptCardVisible } from '@/lib/orafo/canvas-start';
import { activeCanvasId, addCanvas, assignNodeCanvas, canvasBoards, nodeOnCanvas, selectCanvas } from '@/lib/orafo/canvas-boards';
import { AudioReferenceBanner, NodePrompt } from '@/components/canvas/node-prompt';
import { Film600CoverageError } from '@/lib/orafo/film-600-coverage';
import { hasFilmContinuity } from '@/lib/orafo/film-prompt';
import { generationQuoteDetail, generationQuoteLabel, quoteError, quoteGeneration, sameGenerationQuote, type GenerationQuote } from '@/lib/orafo/generation-quote';
import { assertSameImageReferencePlan, imageReferencePlanQuoteItems, type ImageReferencePlan } from '@/lib/orafo/image-reference-plan';
import { FilmContinuityEditor } from '@/components/canvas/film-continuity-editor';
import { useXiaopaiWorkspace } from '@/components/assistant/xiaopai';
import { xiaopaiFingerprint } from '@/lib/orafo/xiaopai-protocol';
import { CandidatePreview } from '@/components/canvas/candidate-preview';
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '@/components/ui/alert-dialog';
import { WorkspaceAssets } from '@/components/canvas/workspace-assets';
import { WorkspaceActivity } from '@/components/canvas/workspace-activity';
import { RunTraceDialog } from '@/components/run-trace-dialog';
import type { RunTraceConversationTarget, RunTraceScope } from '@/lib/orafo/run-trace';
import { readRunTraceFocus, runTraceFocusIsCurrent, runTraceSessionIsCurrent } from '@/lib/orafo/run-trace-context';
import { resolveTimelineUsageLocation, type TimelineLocationRequest, type TimelineUsageLocation } from '@/lib/orafo/timeline-location';
import { WorkspaceAnchors } from '@/components/canvas/workspace-anchors';
import { ScriptPreparation } from '@/components/canvas/script-preparation';
import { NovelWorkspace } from '@/components/canvas/novel-workspace';
import { EmotionWorkspace } from '@/components/canvas/emotion-workspace';
import { AuxiliaryCanvas, AuxiliaryInspector } from '@/components/canvas/auxiliary-canvas';
import { auxiliaryLabels, collectAuxiliaryNodes, type AuxiliaryNode } from '@/lib/orafo/auxiliary-canvas';
import { WorkspaceTextTasks } from '@/components/canvas/workspace-text-tasks';
import { isTextTaskActive, textTaskHistory, type TextTaskRecord } from '@/lib/orafo/text-task-history';
import '@/components/canvas/canvas-tokens.css';
import '@/components/canvas/workspace-shell.css';
import '@/components/canvas/canvas-surfaces.css';
import { asksForCurrentPicture, asksForScriptPreparation, creationStarted, markCreationStarted, resolveCreation, type CreationStart } from '@/lib/orafo/creation-brief';
import { creationSkillIds, creationSkillName, isCreationSkillId, type CreationSkillId } from '@/lib/orafo/creation-skills';
import { parseScriptRunReply, requestScriptReply, type CreativeMode, type ScriptTask } from '@/lib/orafo/script-assistant';
import { previewScriptSetter, readScriptSetterBrief, readScriptSetterOperation, saveScriptSetterBrief, isScriptSetterDefiniteRejection, scriptSetterErrorMessage, ScriptSetterProtocolError } from '@/lib/orafo/script-setter-client';
import { scriptSetterSemanticKey, type ScriptSetterBriefRef, type ScriptSetterPreview, type ScriptSetterScope, type ScriptSetterSelectionV2 } from '@/lib/orafo/script-setter-v2';
import { ScriptSetterSubmissionJournal, scriptSetterTextDigest, type ScriptSetterSubmission } from '@/lib/orafo/script-setter-submission';
import { OrafoApiError } from '@/lib/orafo/http';
import { ScriptSetterApplicationJournal } from '@/lib/orafo/script-setter-application';
import { scriptSetterDraftScope } from '@/lib/orafo/script-setter-draft';
import { extractScriptSection } from '@/lib/orafo/script-source';
import { canvasAssistantFingerprint, canvasToolProgressFromRun, parseCanvasReply, requestCanvasReply, type CanvasToolProgress } from '@/lib/orafo/canvas-assistant';
import { canvasAgentActionsFromRun, canvasMediaObservationsFromRun, type CanvasAgentAction, type CanvasImageGenerationAction, type CanvasMediaObservation } from '@/lib/orafo/canvas-agent-actions';
import { confirmCanvasGeneration, readCanvasGeneration, canvasGenerationJournal } from '@/lib/orafo/canvas-agent-generation';
import { workspaceContext, workspaceContextHash, workspaceSession, withWorkspaceSession } from '@/lib/orafo/workspace-sessions';
import { currentConversationId, listConversations } from '@/lib/orafo/conversation-history';
import { nodeConversationContext, nodeConversationMessages, type NodeConversationBinding } from '@/lib/orafo/node-conversation-history';
import { ReadOnlyNodeConversation } from '@/components/canvas/conversation-history';
import { useNodeConversationHistory } from '@/lib/orafo/use-node-conversation-history';
import { useSyncedConversationDraft as useLocalConversationDraft } from '@/lib/orafo/cache/use-synced-conversation-draft';
import { cacheScopeKey, cacheScopeNamespace, useCacheScope } from '@/lib/orafo/cache';
import { sameImageBatchQuote } from '@/lib/orafo/runtime-image-batch';
import { ImageBatchRecovery } from './canvas/image-batch-recovery';
import { BoundedImageAutomation } from './canvas/bounded-image-automation';
import { ImageBatchNotSentError } from '@/lib/orafo/image-batch-journal';
import type { ImageBatchRequest } from '@/lib/orafo/runtime-image-batch';
import { getSessionScope } from '@/lib/orafo/session-scope';
import { conversationDraftScopeKey, type LocalDraftSubmission } from '@/lib/orafo/local-conversation-draft';
import { completedNodeTurnContext, nodeConversationProject, originalNodeRunContext, scriptConversationFingerprint as scriptContextFingerprint } from '@/lib/orafo/node-conversation-context';
import { StudioModules } from '@/components/studio-modules';
import { type AiAction, type AiJob } from '@/lib/ai-contract';
import { AiTasks } from '@/lib/ai-jobs';
import { CanvasUploadScopeFence, canvasUploadPlan, canvasUploadText } from '@/lib/orafo/canvas-upload';
import { prepareImageUpload, prepareReferenceImage, REFERENCE_REJECT_MESSAGE } from '@/lib/orafo/images';
import type { Candidate } from '@/lib/orafo/mapping';
import { assertCurrentProjectReferences } from '@/lib/orafo/project-asset-library';
import type { ProjectProduction } from '@/lib/orafo/production';
import { getSnapshot, stillFrameOffered } from '@/lib/orafo/projects';
import type { PlannedCommand } from '@/lib/orafo/diff';
import type { Snapshot } from '@/lib/orafo/types';
import type { FilmTimelineView } from '@/lib/orafo/timeline';
import { FilmTimeline } from '@/components/timeline/film-timeline';
import { FilmProduction, type FilmProductionSelection } from '@/components/canvas/film-production';
import { FilmExportDialog } from '@/components/timeline/film-export-dialog';
import { useSession } from '@/components/auth-gate';
import { DeliveryWorkbench } from '@/components/delivery-workbench';
import { MethodReuseCenterLauncher } from '@/components/method-reuse-center';
import { useEditorDraft } from '@/lib/orafo/use-editor-draft';
import { useDraftPosition } from '@/lib/orafo/use-draft-position';
import { parseWorkbenchViewDraft } from '@/lib/orafo/workbench-view-draft';
import { legacyCanvasStartInput } from '@/lib/orafo/canvas-start-draft';
import { filmPlanJobs, isActiveFilmPlanJob } from '@/lib/orafo/film-run';
import { createCanvasLog, runCanvasAction, type CanvasLog, type CanvasStep } from '@/lib/orafo/canvas-log';
import { audioNote, spokenAudioText, writeAudioNote } from '@/lib/orafo/node-look';
import { getComposerModels, getComposerModelsServerSnapshot, subscribeComposerModels } from '@/lib/orafo/composer-picks';
import { cancelRun, createSpeechRun, getRun, generationBlocker, getUsage, imageCandidateReadiness, imageEditBlocked, IMAGE_PROVIDER_IDS, imagePrompt, imageSize, speechBlocked, TERMINAL_STATES, type Capability, type ImageCapabilityId, type ImageProviderId, type UsageTotals, IMAGE_GENERATE_BLOCKED } from '@/lib/orafo/runtime';
import { useProductionVersion } from '@/lib/orafo/use-production';
import { precheckProductionCapabilities, requiredImageProductionCapabilities } from '@/lib/orafo/production-capability-precheck-honesty';
import { COPY_FAILED_NOTE, COPY_UNAVAILABLE_NOTE, gateCopySuccess } from '@/lib/orafo/copy-success-write-ack-honesty';
import { downloadFilmSubtitles } from '@/lib/orafo/film-export';
import { posterExportFile, posterExportPages, requestPosterExport } from '@/lib/orafo/poster-export';
import { agentNames, alignMove, alignSelection, arrangePipeline, boxFromPoints, canLinkNodes, canvasNodeIds, captureNodeClipboard, collectGraph, displayTitle, distributeSelection, duplicateNodes, edgePath, emptyImageIds, facingAnchors, fillMissingPositions, findNode, formatDuration, graphEdges, layoutCharacter, layoutScene, linkRefusal, movedFar, neighborShot, nextCardPosition, nextShotPosition, NODE_CLIPBOARD_MARKER, NODE_SIZE, nodeAnchor, nodeLabels, nodesInBox, normalizeProject, parseImportedProject, pasteNodeClipboard, placeNodes, relatedEdges, removeNodes, reorderShots, shotNodeSize, linkSequence, unlinkSequence, toggleNodeLink, updateNode, visualStyles, type Asset, type AlignEdge, type GraphNode, type GuideLine, type NodeClipboard, type Point, type PosterLayout, type Project, type ProjectReference, type Shot } from '@/lib/studio';

type PendingImageGeneration = { ids: string[]; count: number; useReferences?: boolean; imageCapabilityId?: ImageCapabilityId; imageProvider?: ImageProviderId; referenceSnapshot: ProjectReference[]; referenceBasis: Record<string, string>; referencePlans: Record<string, ImageReferencePlan> };
type DragState = { kind: 'pan' | 'node' | 'link' | 'marquee'; id?: string; ids?: string[]; side?: 'left' | 'right'; start: Point; origin: Point; current: Point; scale: number; origins?: Record<string, Point> };

function storedChatLayout(project: Project): { open: boolean; form: 'dock' | 'float' } {
 try {
  const value = JSON.parse(sessionStorage.getItem(`orafo.workspace.chat.${project.id}`) ?? 'null');
  if (typeof value?.open === 'boolean' && (value.form === 'dock' || value.form === 'float')) return value;
 } catch { /* 私密浏览只保留当前页面的展示方式 */ }
 return { open: !isCanvasStart(project), form: 'float' };
}

export function Choice({ value, onChange, options, label }: { value: string; onChange: (v: string) => void; options: string[]; label: string }) {
 return <Select value={value} onValueChange={onChange}><SelectTrigger aria-label={label} className="studio-select"><SelectValue /></SelectTrigger><SelectContent className="canvas-menu">{options.map(item => <SelectItem key={item} value={item}>{item}</SelectItem>)}</SelectContent></Select>;
}

export function bindWorkbenchLifetime(controller:AbortController,lifetimeSignal?:AbortSignal,onAbort?:()=>void){
 const abort=()=>{controller.abort();onAbort?.()};
 if(lifetimeSignal?.aborted)abort();else lifetimeSignal?.addEventListener('abort',abort,{once:true});
 return ()=>lifetimeSignal?.removeEventListener('abort',abort);
}

export function retainedWorkbenchQuote<K>(cache:{current:{key:K;promise:Promise<GenerationQuote>}|null},key:K,create:()=>Promise<GenerationQuote>){
 if(cache.current?.key!==key)cache.current={key,promise:create()};
 return cache.current!.promise;
}

export type WorkbenchHelpRequest = { id: string; projectId: string; branchId: string; target: 'workflow'|'storyboard'|'script'|'assets'|'records'|'timeline'|'history'|'progress'|'shortcuts'; timeline?: FilmTimelineView; entityId?: string; location?: TimelineUsageLocation };

export default function Workbench({ isSuspended, lifetimeSignal, navigationOnly = false, suspended = false, helpNavigationRequest, project, onHelp, onProductVisual, onUseCreationSkill, onUpdate, onBack, onHome, onCreateProject, onDeleteProject, assets, onSkills, onImport, production, capabilities, onNewWork, onUpload, onUploadMask, onAddReference, onRemoveReference, onEnsureCard, onSave, onStillFrame, onAdoptSpeech, onEditCaption, onRefresh, onRecoverFilmPlan, onRetryFilmPlan, onContinueFilmPlan, onRepairFilmPlan, onRebuildFilmPlan, onReviewFilmImage, branchId, onAssembleFilm, onEditFilm, onReadFilm, onSaveCreationBasis, onOpenCreationProject, onImportArchive }: { isSuspended?: () => boolean; lifetimeSignal?: AbortSignal; navigationOnly?: boolean; suspended?: boolean; helpNavigationRequest?: WorkbenchHelpRequest; onHelp?: () => void; onProductVisual?: () => void; project: Project; onUseCreationSkill?: (id:CreationSkillId)=>void; onUpdate: (p: Project) => void; onBack: () => void; onHome?: () => void; onCreateProject?: () => void; onDeleteProject?: () => void; assets: Asset[]; onAddAsset?: (asset: Asset) => void; onSkills?: () => void; onImport?: (project: Project) => void; production?: ProjectProduction; capabilities?: Capability[]; onNewWork?: (brief: CreationStart) => void; onUpload?: (cardId: string, file: File, assertCurrent?: () => void) => Promise<{ takeId: string; url: string }>; onUploadMask?: (sourceAssetId: string, file: File) => Promise<{ assetId: string }>; onAddReference?: (file: File) => Promise<void>; onRemoveReference?: (entityId: string) => Promise<void>; onEnsureCard?: (cardId: string) => Promise<void>; onSave?: () => Promise<Project>; onStillFrame?: (shotId: string, capabilities?: Capability[]) => Promise<boolean>; onAdoptSpeech?: (shotId: string, takeId: string) => Promise<"caption" | "written" | "no-duration" | "unwritten" | "missing" | "unsent" | "caption-failed">; onEditCaption?: (shotId: string, next: { text: string; startTick: number; endTick: number }) => Promise<boolean>; onRefresh?: () => Promise<void>; onRecoverFilmPlan?: () => Promise<string>; onRetryFilmPlan?: () => Promise<string>; onContinueFilmPlan?: () => Promise<string>; onRepairFilmPlan?: () => Promise<string>; onRebuildFilmPlan?: () => Promise<string>; onReviewFilmImage?: (takeId: string, decision: "approved" | "rejected", issues: string[]) => Promise<void>; branchId?: string; onAssembleFilm?: (isCurrent?: () => boolean) => Promise<FilmTimelineView | null>; onEditFilm?: (commands: PlannedCommand[], isCurrent?: () => boolean) => Promise<FilmTimelineView | null>; onReadFilm?: () => Promise<FilmTimelineView | null>; onSaveCreationBasis?: (options?: { retryRefusedEdits?: boolean }) => Promise<Snapshot>; onOpenCreationProject?: (id: string) => void; onImportArchive?: () => void }) {
 const suspendedRef = useRef(suspended); suspendedRef.current = suspended;
 const draft = normalizeProject(project);
 const { session } = useSession();
 const viewScope=[session.workspace.id,session.user.id,project.id,branchId||'local','workbench-view'];
 const traceSessionGeneration = getSessionScope().generation;
 const traceContextKey = JSON.stringify([...viewScope, traceSessionGeneration]);
 const traceContextRef = useRef(traceContextKey); traceContextRef.current = traceContextKey;
 const traceAlive = useRef(true);
 const nodeFocusEpoch = useRef(0);
 const [runTrace, setRunTrace] = useState<{ scope: RunTraceScope; contextKey: string; sessionGeneration: number; expectedTakeId?: string } | null>(null);
 const runTraceRef = useRef(runTrace); runTraceRef.current = runTrace;
 const [timelineLocation, setTimelineLocation] = useState<TimelineLocationRequest | null>(null);
 useEffect(() => { traceAlive.current = true; return () => { traceAlive.current = false; }; }, []);
 useEffect(() => { setRunTrace(null); setTimelineLocation(null); }, [traceContextKey]);
 const traceIsCurrent = (value: typeof runTrace) => !!value && runTraceRef.current === value && traceAlive.current && traceContextRef.current === value.contextKey && !lifetimeSignal?.aborted && !(isSuspended?.() ?? suspendedRef.current) && runTraceSessionIsCurrent(value.scope, value.sessionGeneration, getSessionScope());
 function openRunTrace(runId: string, expectedTakeId?: string) {
  if (!branchId || !runId || traceContextRef.current !== traceContextKey || !traceAlive.current || lifetimeSignal?.aborted || (isSuspended?.() ?? suspendedRef.current) || !runTraceSessionIsCurrent({ workspaceId: session.workspace.id, actorId: session.user.id }, traceSessionGeneration, getSessionScope())) return;
  nodeFocusEpoch.current += 1;
  setRunTrace({ scope: { workspaceId: session.workspace.id, actorId: session.user.id, projectId: project.id, branchId, runId }, contextKey: traceContextKey, sessionGeneration: traceSessionGeneration, expectedTakeId });
 }
 const viewDraft=useEditorDraft(viewScope,parseWorkbenchViewDraft);const initialViewDraft=viewDraft.snapshot.value;
 const [filmProductionOpen, setFilmProductionOpen] = useState(false);
 const [teamOpen, setTeamOpen] = useState(false);
 const [teamNavigation, setTeamNavigation] = useState<TeamCreativeNavigation>();
 const [teamReturnRequest, setTeamReturnRequest] = useState<TeamCreativeReturn>();
 const teamScope = `${session.workspace.id}:${session.user.id}:${project.id}:${branchId ?? ''}`, teamScopeRef = useRef(teamScope);
 // Help hides this Activity and later re-runs its effects. Only a real scope
 // change closes the original collaboration form and its pinned revision.
 useEffect(() => { if (teamScopeRef.current !== teamScope) { teamScopeRef.current = teamScope; setTeamOpen(false); setTeamNavigation(undefined); setTeamReturnRequest(undefined); } }, [teamScope]);
 const [dramaReworkOpen, setDramaReworkOpen] = useState(initialViewDraft?.dramaReworkOpen??false);
 const [filmProductionSelection, setFilmProductionSelection] = useState<FilmProductionSelection>();
 const [filmExportOpen, setFilmExportOpen] = useState(false);
 const [deliveryOpen, setDeliveryOpen] = useState(false);
 const [selectedIds, setSelectedIds] = useState<string[]>(()=>{const available=new Set([draft.script,...draft.characters,...draft.scenes,...draft.shots].map(card=>card.id));return initialViewDraft?.scriptOpen?[draft.script.id]:initialViewDraft?.selectedIds.filter(id=>available.has(id))??[draft.shots[0]?.id??draft.script.id]});
 const [zoom, setZoom] = useState(initialViewDraft?.zoom??72);
 const [pan, setPan] = useState<Point>(initialViewDraft?.pan??{ x: 80, y: 90 });
 const [tool, setTool] = useState<'select' | 'hand'>('select');
 const [space, setSpace] = useState(false);
 const [positions, setPositions] = useState<Record<string, Point>>({});
 const [composeTab, setComposeTab] = useState<'agent' | 'prompt'>('agent');
 type WorkspaceView = 'dialogue' | 'workflow' | 'assets' | 'anchors' | 'activity';
 const storedWorkspaceView = (projectId: string): WorkspaceView => {
  try {
   const value = sessionStorage.getItem(`orafo.workspace.view.${projectId}`);
   if (value === 'dialogue' || value === 'workflow' || value === 'assets' || value === 'anchors' || value === 'activity') return value;
  } catch { /* 私密浏览不保留视图 */ }
  return 'dialogue';
 };
 const [workspaceView, setWorkspaceViewState] = useState<WorkspaceView>(initialViewDraft?.view??'dialogue');
 const [assistantFocus, setAssistantFocus] = useState(0);
 const [focusRunRequest, setFocusRunRequest] = useState<{ id: string; runId: string; view?: 'chat' | 'nodes' } | null>(null);
 const workspaceViewRef = useRef(workspaceView);
 workspaceViewRef.current = workspaceView;
 const setWorkspaceView = (view: WorkspaceView) => {
  if (view !== 'workflow') { setDescriptionActive(false); setAssetDrawer(false); }
  workspaceViewRef.current = view;
  setWorkspaceViewState(view);
  try { sessionStorage.setItem(`orafo.workspace.view.${draft.id}`, view); } catch { /* 视图仍在本次页面内生效 */ }
 };
 const [chatOpen, setChatOpen] = useState(() => storedChatLayout(draft).open);
 const [chatForm, setChatForm] = useState<'dock' | 'float'>(() => storedChatLayout(draft).form);
 useEffect(() => {
  try { sessionStorage.setItem(`orafo.workspace.chat.${project.id}`, JSON.stringify({ open: chatOpen, form: chatForm })); } catch { /* 本次页面仍可切换 */ }
 }, [project.id, chatOpen, chatForm]);
 const [assetsCollapsed, setAssetsCollapsed] = useState(false);
 const [assetDrawer, setAssetDrawer] = useState(false);
 const [audioRefFor, setAudioRefFor] = useState<string | null>(null);
 useEffect(() => {
  if (!audioRefFor) return;
  const onKey = (event: KeyboardEvent) => {
   if (event.key !== 'Escape') return;
   const target = event.target;
   if (target instanceof HTMLElement && target.closest('.canvas-asset-drawer')) return;
   setAudioRefFor(null);
   setAssetDrawer(false);
  };
  window.addEventListener('keydown', onKey);
  return () => window.removeEventListener('keydown', onKey);
 }, [audioRefFor]);
 const [assetPreview, setAssetPreview] = useState(false);
 const [narrow, setNarrow] = useState(false);
 const [mobilePane, setMobilePane] = useState<'chat' | 'assets'>('chat');
 const [preparationOpen, setPreparationOpen] = useState(initialViewDraft?.preparationOpen??false);
 const [novelOpen, setNovelOpen] = useState(initialViewDraft?.novelOpen??false);
 const [emotionOpen, setEmotionOpen] = useState(initialViewDraft?.emotionOpen??false);
 const [emotionOpening, setEmotionOpening] = useState(false);
 const emotionOpeningRef = useRef(false);
 const emotionScopeRef = useRef('');
 emotionScopeRef.current = `${project.id}:${branchId ?? ''}:${project.script.id}`;
 const initializedEmotionScope = useRef('');
 useEffect(() => { if (initializedEmotionScope.current === emotionScopeRef.current) return; initializedEmotionScope.current = emotionScopeRef.current; emotionOpeningRef.current = false; setEmotionOpen(false); setEmotionOpening(false); }, [project.id, branchId, project.script.id]);
 const [auxiliaryNodes, setAuxiliaryNodes] = useState<AuxiliaryNode[]>([]);
 const auxiliaryNodesRef = useRef<AuxiliaryNode[]>([]);
 const saveRef = useRef(onSave);
 saveRef.current = onSave;
 const canvasLogRef = useRef<CanvasLog | null>(null);
 if (!canvasLogRef.current) canvasLogRef.current = createCanvasLog();
 const nodeClipboardRef = useRef<NodeClipboard | null>(null);
 const clipboardOnSystemRef = useRef(false);
 const pasteArmRef = useRef(0);
 const lastNodePasteAt = useRef(0);
 const copySelectionRef = useRef<(ids: string[]) => void>(() => {});
 const pasteClipboardRef = useRef<() => void>(() => {});
 const [clipboardReady, setClipboardReady] = useState(false);
 const [auxiliarySelectedId, setAuxiliarySelectedId] = useState('');
 const auxiliarySelectedRef = useRef(auxiliarySelectedId);
 auxiliarySelectedRef.current = auxiliarySelectedId;
 const [anchorSelectionId, setAnchorSelectionId] = useState('');
 const [anchorTargetId, setAnchorTargetId] = useState('');
 const receiveAuxiliaryNodes = useCallback((nodes: AuxiliaryNode[]) => {
  auxiliaryNodesRef.current = nodes;
  setAuxiliaryNodes(current => JSON.stringify(current) === JSON.stringify(nodes) ? current : nodes);
 }, []);
 const selectedAuxiliary = auxiliaryNodes.find(node => node.id === auxiliarySelectedId);
 const [descriptionActive, setDescriptionActive] = useState(false);
 const workflowLayoutRef = useRef({ chatOpen, descriptionActive, chatDocked: false });
 const [assistant, setAssistantState] = useState('');
	const [canvasToolProgress, setCanvasToolProgress] = useState<Record<string, CanvasToolProgress>>({});
	const [canvasAgentDetails, setCanvasAgentDetails] = useState<Record<string, { actions: CanvasAgentAction[]; observations: CanvasMediaObservation[] }>>({});
	const [canvasActionReceipts, setCanvasActionReceipts] = useState<Record<string, CanvasAgentActionReceipt>>({});
	const [canvasActionBusy, setCanvasActionBusy] = useState(false);
	const canvasActionLock = useRef(false);
 const [locatedId, setLocatedId] = useState('');
 const [relationEntityId, setRelationEntityId] = useState<string | null>(null);
 const [relationNeighbors, setRelationNeighbors] = useState<string[]>([]);
 useEffect(() => { setRelationEntityId(null); setRelationNeighbors([]); }, [project.id, branchId, workspaceView]);
 const locateTimer = useRef(0);
 const assistantDrafts = useRef<Record<string, string>>({});
 const assistantDraftStores = useRef(new Map<string, ReturnType<typeof useLocalConversationDraft>['client']>());
 const restoredLegacyCanvasInputs = useRef(new Set<string>());
 const scriptDraftStore = useRef<ReturnType<typeof useLocalConversationDraft>['client'] | null>(null);
 const draftThreadSelections = useRef(new Map<string, string>());
 const assistantNodeRef = useRef(draft.shots[0]?.id ?? draft.script.id);
 function setAssistantForNode(id: string, value: string) {
  assistantDraftStores.current.get(id)?.setText(value);
  assistantDrafts.current[id] = value;
  if (assistantNodeRef.current !== id) return;
  assistantRef.current = value;
  setAssistantState(value);
 }
 function setAssistant(value: string) { setAssistantForNode(assistantNodeRef.current, value); }
 const [jobs, setJobs] = useState<Record<string, AiJob>>({});
 const [textTaskVersion, setTextTaskVersion] = useState(0);
 const [textReview, setTextReview] = useState<{ task: TextTaskRecord; reply: string; eligible: boolean } | null>(null);
 useEffect(() => textTaskHistory.subscribe(() => setTextTaskVersion(value => value + 1)), []);
 const initializedWorkspace = useRef('');const [viewHydrated,setViewHydrated]=useState('');
 useEffect(() => {
  const identity=JSON.stringify(viewScope);if (initializedWorkspace.current === identity) return;
  initializedWorkspace.current = identity;
  const saved=viewDraft.client.getSnapshot().value;
  timelineRequest.current += 1; timelineRef.current = false;
  setTimelineView(null); setPlayheadShot(null); setTimelineBusy(false);
  const view = saved?.view??storedWorkspaceView(project.id);setViewHydrated(identity);
  if(saved){setZoom(saved.zoom);setPan(saved.pan);const ids=new Set([project.script,...project.characters,...project.scenes,...project.shots].map(card=>card.id));setSelectedIds(saved.scriptOpen?[project.script.id]:saved.selectedIds.filter(id=>ids.has(id)));setScriptOpen(saved.scriptOpen);setNovelOpen(saved.novelOpen);setEmotionOpen(saved.emotionOpen);setPreparationOpen(saved.preparationOpen);setDramaReworkOpen(saved.dramaReworkOpen);setTimelineOpen(saved.timelineOpen);setChatOpen(saved.chatOpen);setChatForm(saved.chatForm)}
  else {setZoom(72);setPan({x:80,y:90});setSelectedIds([project.shots[0]?.id??project.script.id]);setScriptOpen(false);setNovelOpen(false);setEmotionOpen(false);setPreparationOpen(false);setDramaReworkOpen(false);setTimelineOpen(false);const chat=storedChatLayout(project);setChatOpen(chat.open);setChatForm(chat.form)}
  workspaceViewRef.current = view;
  setWorkspaceViewState(view);
  try { sessionStorage.setItem(`orafo.workspace.view.${project.id}`, view); } catch { /* 当前视图仍可使用 */ }
 }, [project.id,branchId,viewDraft.client]);
 useEffect(() => {
  const query = window.matchMedia('(max-width: 800px)');
  const apply = () => setNarrow(query.matches);
  apply();
  query.addEventListener('change', apply);
  return () => query.removeEventListener('change', apply);
 }, []);
 useEffect(() => {
  const refresh = () => { void textTaskHistory.refresh(project.id); };
  refresh();
  const timer = setInterval(refresh, 1500);
  return () => clearInterval(timer);
 }, [project.id]);
 const [preview, setPreview] = useState(false);
 const [timelineOpen, setTimelineOpen] = useState(initialViewDraft?.timelineOpen??false);
 const timelineScopeKey = JSON.stringify(viewScope);
 const [ownedTimelineView, setOwnedTimelineView] = useState<{scope:string;view:FilmTimelineView}|null>(null);
 const timelineView = ownedTimelineView?.scope === timelineScopeKey ? ownedTimelineView.view : null;
 function setTimelineView(view: FilmTimelineView | null) { setOwnedTimelineView(view ? {scope:timelineScopeKey,view} : null); }
 const [timelineBusy, setTimelineBusy] = useState(false);
 const [playheadShot, setPlayheadShot] = useState<string | null>(null);
 const timelineRef = useRef(false);
 const timelineRequest = useRef(0);
 const restoredTimelineScope = useRef('');
 const timelineApi = useRef<{ toggle: () => void; seek: (delta: number) => void } | null>(null);
 const closeTimelineRef = useRef<() => void>(() => {});
 const [playing, setPlaying] = useState(false);
 const [playIndex, setPlayIndex] = useState(0);
 const [elapsed, setElapsed] = useState(0);
 const [chooseAsset, setChooseAsset] = useState(false);
 const [settings, setSettings] = useState(false);
 const [projectUsage, setProjectUsage] = useState<UsageTotals | 'error' | null>(null);
 useEffect(() => {
  if (!settings) return;
  let cancelled = false;
  setProjectUsage(null);
  getUsage(project.id).then(
   usage => { if (!cancelled) setProjectUsage(usage.project ?? 'error'); },
   () => { if (!cancelled) setProjectUsage('error'); },
  );
  return () => { cancelled = true; };
 }, [settings, project.id]);
 const [modules, setModules] = useState(false);
 const [showComposer, setShowComposer] = useState(true);
 const [posterEditId, setPosterEditId] = useState<string | null>(null);
 const [scriptOpen, setScriptOpen] = useState(initialViewDraft?.scriptOpen??false);
 const scriptOpenRef = useRef(scriptOpen);
 scriptOpenRef.current = scriptOpen;
 const scriptReturn = useRef<{ projectId: string; view: WorkspaceView; selectedIds: string[]; auxiliaryId: string } | null>(null);
 const [scriptInstruction, setScriptInstructionState] = useState('');
 function setScriptInstruction(value: string | ((previous: string) => string)) {
  const next = typeof value === 'function' ? value(scriptDraftStore.current?.getSnapshot().text ?? scriptInstruction) : value;
  scriptDraftStore.current?.setText(next); setScriptInstructionState(next);
 }
 const [scriptSeed, setScriptSeed] = useState('');
 const [scriptSetterKey, setScriptSetterKey] = useState(0);
 const [scriptSetterCastIntent, setScriptSetterCastIntent] = useState<{ key: string; scopeKey: string }>();
 const [scriptBusy, setScriptBusy] = useState(false);
 const [scriptError, setScriptError] = useState('');
 const scriptTask = useRef<AbortController | null>(null);
 useEffect(() => () => { if (!(isSuspended?.() ?? suspendedRef.current)) scriptTask.current?.abort(); }, []);
 const [repaintId, setRepaintId] = useState<string | null>(null);
 const [repaintBusy, setRepaintBusy] = useState(false);
 const [repaintError, setRepaintError] = useState('');
 const [repaintPhase, setRepaintPhase] = useState('');
 const [exportingPoster, setExportingPoster] = useState(false);
 const [linkLine, setLinkLine] = useState<{ from: Point; to: Point } | null>(null);
 const [linkTarget, setLinkTarget] = useState<string | null>(null);
 const [linkReject, setLinkReject] = useState<string | null>(null);
 const [finderOpen, setFinderOpen] = useState(false);
 const [gesture, setGesture] = useState<'pan' | 'node' | 'marquee' | null>(null);
 const [dragIds, setDragIds] = useState<string[]>([]);
 const [guides, setGuides] = useState<GuideLine[]>([]);
 const [marquee, setMarquee] = useState<{ from: Point; to: Point } | null>(null);
 const [help, setHelp] = useState(false);
 const shortcutTrigger = useRef<HTMLButtonElement>(null);
 const [generationOpen, setGenerationOpen] = useState(false);
 const [looksOpen, setLooksOpen] = useState(false);
 const [tutorialOpen, setTutorialOpen] = useState(false);
 const [directorOpen, setDirectorOpen] = useState(false);
 const [boardModule, setBoardModule] = useState<'sticker' | 'font' | null>(null);
 const [smartEditOpen, setSmartEditOpen] = useState(false);
 const boardPoint = useRef<Point | undefined>(undefined);
 const directorOpenRef = useRef(false);
 directorOpenRef.current = directorOpen;
 const [assetQueryFocus, setAssetQueryFocus] = useState(0);
 const utilityOpenRef = useRef(false);
 utilityOpenRef.current = help || generationOpen || looksOpen || tutorialOpen || boardModule !== null || smartEditOpen;
 const [placeMenu, setPlaceMenu] = useState<{ x: number; y: number; world: Point; fromId?: string; side?: 'left' | 'right' } | null>(null);
 const [composerFocus, setComposerFocus] = useState(0);
 const [mediaStudio, setMediaStudio] = useState<MediaKind | null>(null);
 const [historyTick, setHistoryTick] = useState(0);
 const [count, setCount] = useState(2);
 const [pendingGenerate, setPendingGenerate] = useState<PendingImageGeneration | null>(null);
 const savedComposerModels = useSyncExternalStore(subscribeComposerModels, getComposerModels, getComposerModelsServerSnapshot);
 const quotedImageModel = IMAGE_PROVIDER_IDS.find(id => id === savedComposerModels.image);
 const [pendingQuote, setPendingQuote] = useState<GenerationQuote | null>(null);
 const [pendingQuoteError, setPendingQuoteError] = useState<string | null>(null);
 const [pendingQuoteLoading, setPendingQuoteLoading] = useState(false);
 const [imageQuote, setImageQuote] = useState<GenerationQuote | null>(null);
 const [imageQuoteError, setImageQuoteError] = useState<string | null>(null);
 const [imageQuoteLoading, setImageQuoteLoading] = useState(false);
 const [uploadingIds, setUploadingIds] = useState<string[]>([]);
 const [progressOpen, setProgressOpen] = useState(false);
 const [xiaopaiCandidate, setXiaopaiCandidate] = useState<Candidate | null>(null);
 const [xiaopaiDelete, setXiaopaiDelete] = useState<string | null>(null);
 const [xiaopaiScriptDraft, setXiaopaiScriptDraft] = useState<{before:string;after:string} | null>(null);
 const xiaopaiGenerateBasis = useRef<string | null>(null);
 const productionVersion = useProductionVersion(production);
 const [speechBusy, setSpeechBusy] = useState(false);
 const speechWatch = useRef(0);
 const videoWatch = useRef(0);
 useEffect(() => () => { speechWatch.current += 1; videoWatch.current += 1; }, []);
 const workspaceRoot = useRef<HTMLElement>(null);
 const positionError=useDraftPosition([...viewScope,'editor-position'],workspaceRoot,!suspended&&viewHydrated===JSON.stringify(viewScope));
 const viewSaveFirst=useRef(true);
 useLayoutEffect(()=>{if(initializedWorkspace.current!==JSON.stringify(viewScope)||viewHydrated!==JSON.stringify(viewScope))return;if(viewSaveFirst.current){viewSaveFirst.current=false;return}viewDraft.client.setValue({view:workspaceView,zoom,pan,selectedIds,scriptOpen,novelOpen,emotionOpen,preparationOpen,timelineOpen,dramaReworkOpen,chatOpen,chatForm})},[workspaceView,zoom,pan,selectedIds,scriptOpen,novelOpen,emotionOpen,preparationOpen,timelineOpen,dramaReworkOpen,chatOpen,chatForm,viewHydrated,viewDraft.client]);
 const [assistantInsets, setAssistantInsets] = useState({ bottom: 0, right: 0 });
 useEffect(() => {
  const root = workspaceRoot.current;
  if (!root) return;
  const panels = Array.from(root.querySelectorAll<HTMLElement>('.workspace-assistant, .workspace-legacy-dock'));
  const measure = () => {
   const visible = (element: HTMLElement) => element.getClientRects().length > 0 && getComputedStyle(element).visibility !== 'hidden';
   const panel = panels.find(visible);
   const rootBox = root.getBoundingClientRect();
   const box = panel?.getBoundingClientRect();
   const floating = workspaceView === 'workflow' && panel?.classList.contains('is-floating');
   const floatingBottomDock = !!box && floating && narrow && box.width >= rootBox.width * 0.8 && Math.abs(rootBox.bottom - box.bottom) <= 12;
   const coversPage = !!box && box.width > rootBox.width * 0.9 && box.height > rootBox.height * 0.45;
   const onLeft = !!box && !coversPage && box.left <= rootBox.left + 8 && box.right < rootBox.right - 80;
   const bottomDock = !!box && !coversPage && box.height < rootBox.height * 0.55 && box.bottom >= rootBox.bottom - 8 && box.left <= rootBox.left + 1 && box.right >= rootBox.right - 1;
   const rightDock = !!box && !onLeft && !bottomDock && !coversPage && box.right >= rootBox.right - (floating && !narrow ? 24 : 8);
   const next = floatingBottomDock ? { bottom: Math.ceil(rootBox.bottom - box.top + 12), right: 0 } : bottomDock ? { bottom: Math.ceil(box.height), right: 0 } : rightDock ? { bottom: 0, right: Math.ceil(floating ? Math.max(box.width, rootBox.right - box.left + 12) : box.width) } : { bottom: 0, right: 0 };
   const compose = Array.from(root.querySelectorAll<HTMLElement>('.workspace-chat-compose')).find(visible)?.getBoundingClientRect();
   if (compose && compose.width > 0 && compose.right > rootBox.right - 72 && compose.bottom > rootBox.bottom - 24 && compose.top < rootBox.bottom) next.bottom = Math.max(next.bottom, Math.ceil(rootBox.bottom - compose.top + 12));
   setAssistantInsets(previous => previous.bottom === next.bottom && previous.right === next.right ? previous : next);
  };
  const observer = new ResizeObserver(measure);
  observer.observe(root);
  panels.forEach(panel => observer.observe(panel));
  window.addEventListener('resize', measure);
  root.addEventListener('scroll', measure, { passive: true });
  measure();
  return () => { observer.disconnect(); window.removeEventListener('resize', measure); root.removeEventListener('scroll', measure); };
 }, [descriptionActive, workspaceView, auxiliarySelectedId, chatOpen, narrow, chatForm]);
 const stage = useRef<HTMLDivElement>(null);
 const fileRef = useRef<HTMLInputElement>(null);
 const nodeUploadRef = useRef<HTMLInputElement>(null);
 const uploadFence = useRef(new CanvasUploadScopeFence());
 const uploadAnchor = useRef<{ at?: Point; sourceId?: string; side?: 'left' | 'right'; intent: ReturnType<CanvasUploadScopeFence['begin']> } | null>(null);
 const uploadPictureRef = useRef<(file?: File, targetId?: string) => Promise<void>>(async () => undefined);
 const uploadingRef = useRef(new Set<string>());
 const referenceBusy = useRef(false);
 const importRef = useRef<HTMLInputElement>(null);
 const drag = useRef<DragState | null>(null);
 const posterClick = useRef<{ id: string; at: number } | null>(null);
 const tasks = useRef(new AiTasks());
 const assetTarget = useRef<string | undefined>(undefined);
 const undoStack = useRef<Project[]>([]);
 const redoStack = useRef<Project[]>([]);
 const projectRef = useRef(draft);
 projectRef.current = draft;
 const automationContent=JSON.stringify(draft),automationVersion=useRef({content:automationContent,version:0});
 if(automationVersion.current.content!==automationContent)automationVersion.current={content:automationContent,version:automationVersion.current.version+1};
 const camera = useRef({ zoom, pan });
 camera.current = { zoom, pan };
 const positionsRef = useRef(positions);
 positionsRef.current = positions;
 const placeMenuRef = useRef(placeMenu);
 placeMenuRef.current = placeMenu;
 useEffect(() => {
  if (!placeMenu) return;
  const close = (event: PointerEvent) => {
   const target = event.target;
   if (target instanceof Element && target.closest(".canvas-place")) return;
   setPlaceMenu(null);
  };
  document.addEventListener("pointerdown", close, true);
  return () => document.removeEventListener("pointerdown", close, true);
 }, [placeMenu]);
 const selectedRef = useRef(selectedIds);
 selectedRef.current = selectedIds;
 /** Arrow-key moves inside this window join one undo step. */
 const nudgeUntil = useRef(0);
 const subjectRef = useRef(draft.shots[0]?.id ?? draft.script.id);
 const descriptionActiveRef = useRef(descriptionActive);
 descriptionActiveRef.current = descriptionActive;
 const gestureRef = useRef(gesture);
 gestureRef.current = gesture;
 const composeTabRef = useRef(composeTab);
 composeTabRef.current = composeTab;
 const assistantRef = useRef(assistant);
 assistantRef.current = assistant;
 const jobsRef = useRef(jobs);
 jobsRef.current = jobs;
 const productionRef = useRef(production);
 productionRef.current = production;
 const creationGuard = useRef(new Set<string>());
 useEffect(() => {
  if (navigationOnly) return;
  const studio = project.script.scriptStudio;
  if (!studio) return;
  const pending = studio.pendingInstruction?.trim() ?? '';
  const paint = studio.paintFirst === true;
  const reveal = studio.reveal === true;
  if (!pending && !paint && !reveal) return;
  const scriptKey = `${project.id}:script`;
  const paintKey = `${project.id}:paint`;
  // Strict Mode runs this effect twice and throws the first instance away. Marking
  // or sending in that pass would consume the one-shot before the live page can write.
  let cancelled = false;
  const timer = window.setTimeout(() => {
   if (cancelled) return;
   const scriptFresh = !!pending && !creationStarted(project.id, 'script') && !creationGuard.current.has(scriptKey);
   const paintFresh = paint && !creationStarted(project.id, 'paint') && !creationGuard.current.has(paintKey);
   if (pending) { creationGuard.current.add(scriptKey); markCreationStarted(project.id, 'script'); }
   if (paint) { creationGuard.current.add(paintKey); markCreationStarted(project.id, 'paint'); }
   const nextStudio = { ...studio };
   delete nextStudio.pendingInstruction;
   delete nextStudio.paintFirst;
   delete nextStudio.reveal;
   publish({ ...projectRef.current, script: { ...projectRef.current.script, scriptStudio: nextStudio }, updatedAt: Date.now() });
   if (reveal || scriptFresh) setScriptOpen(true);
   if (scriptFresh) void sendScriptInstruction(pending, nextStudio.mode, undefined, true);
   if (paintFresh) {
    const card = projectRef.current.shots.find(shot => shot.kind === 'poster' && shot.prompt.trim());
    if (!card || !productionRef.current) { toast.message('画面描述已经写在主图上，可以点生成'); return; }
    runImages([card.id], 1);
   }
  }, 0);
  return () => { cancelled = true; window.clearTimeout(timer); };
 }, [navigationOnly, project.id, project.script.scriptStudio?.pendingInstruction, project.script.scriptStudio?.paintFirst, project.script.scriptStudio?.reveal]);
 const countRef = useRef(count);
 countRef.current = count;
 const pendingRef = useRef<PendingImageGeneration | null>(null);
 const confirming = useRef(false);
 const referenceItems = productionVersion >= 0 && production ? production.references() : [];
 const summary = productionVersion >= 0 && production ? production.summary() : { running: 0, failed: 0, waiting: 0, items: [] };
 const canvasStart = isCanvasStart(draft) && !summary.items.length && !auxiliaryNodes.length;
 const initialView = canvasStart && (workspaceView === 'workflow' || workspaceView === 'dialogue');
 const chatDocked = workspaceView === 'workflow' && !narrow && chatOpen && chatForm === 'dock';
 workflowLayoutRef.current = { chatOpen, descriptionActive, chatDocked };
 const timelineCandidates = productionVersion >= 0 && production ? production.timelineCandidates() : [];
 const referenceCount = referenceItems.length;
 // A20-N04: capability precheck before existing Production; missing → honest block (loaded snapshot only; loading stays caller's concern).
 const imageCapabilityPrecheck = Array.isArray(capabilities)
  ? precheckProductionCapabilities({
   required: requiredImageProductionCapabilities({ references: referenceCount }),
   capabilities,
  })
  : null;
 const generateBlocked =
  imageCapabilityPrecheck && !imageCapabilityPrecheck.allowStart
   ? imageCapabilityPrecheck.message
   : generationBlocker(capabilities, { references: referenceCount });
 const canDictate = !!capabilities?.some(item => item.id === 'audio.dictate' && item.available);
 const editBlocked = imageEditBlocked(capabilities);
 const blockedRef = useRef(generateBlocked);
 blockedRef.current = generateBlocked;
 const previewRef = useRef(preview);
 previewRef.current = preview;
 const graph = useMemo(() => collectGraph(draft).map(node => ({ ...node, position: positions[node.id] ?? node.position })), [draft, positions]);
 const renderIndex = useMemo(() => canvasRenderIndex(draft, graph), [draft, graph]);
 const shown = useMemo(() => graph.filter(node => {
  if (node.kind === 'script') return scriptCardVisible(draft) && nodeOnCanvas(draft, node.id);
  const shot = draft.shots.find(item => item.id === node.id);
  if (shot && hiddenBlankShot(draft, shot)) return false;
  return nodeOnCanvas(draft, node.id);
 }), [graph, draft]);
 const shownById = useMemo(() => new Map(shown.map(node => [node.id, node])), [shown]);
 const liveIds = useMemo(() => selectedIds.filter(id => shownById.has(id)), [selectedIds, shownById]);
 const directImageCards = liveIds.flatMap(id => {
  const node = findNode(draft, id);
  if (!node || node.kind === 'script' || skipsPicture(id)) return [];
  return [{ ...node, id }];
 });
 const directPlans = (() => { try { return { plans: imageReferencePlans(directImageCards.map(card => card.id), true, draft), error: '' }; } catch (error) { return { plans: {} as Record<string, ImageReferencePlan>, error: quoteError(error) }; } })();
 const directQuoteKey = navigationOnly || !capabilities || hasFilmContinuity(draft) || generateBlocked || !directImageCards.length ? '' : JSON.stringify({ ratio: draft.ratio, count, plans: directPlans, kinds: directImageCards.map(node => node.kind), model: quotedImageModel ?? '' });
 const directQuoteCache=useRef<{key:string;promise:Promise<GenerationQuote>}|null>(null);
 const pendingQuoteCache=useRef<{key:PendingImageGeneration;promise:Promise<GenerationQuote>}|null>(null);
 useEffect(() => {
  if (!directQuoteKey) { directQuoteCache.current=null;setImageQuote(null); setImageQuoteError(null); setImageQuoteLoading(false); return; }
  let cancelled = false;
  setImageQuoteLoading(true);
  setImageQuoteError(null);
  let items;
  try { if (directPlans.error) throw new Error(directPlans.error); items = imageReferencePlanQuoteItems({ ratio: draft.ratio, count, plans: directPlans.plans, cards: directImageCards, ...(quotedImageModel ? { model: quotedImageModel } : {}) }); }
  catch (error) { setImageQuote(null); setImageQuoteError(quoteError(error)); setImageQuoteLoading(false); return; }
  void retainedWorkbenchQuote(directQuoteCache,directQuoteKey,()=>quoteGeneration(items)).then(quote => { if (!cancelled) { setImageQuote(quote); setImageQuoteLoading(false); } }, error => { if (!cancelled) { setImageQuote(null); setImageQuoteError(quoteError(error)); setImageQuoteLoading(false); } });
  return () => { cancelled = true; };
 }, [directQuoteKey]);
 useEffect(() => {
  if (!pendingGenerate) { pendingQuoteCache.current=null;setPendingQuote(null); setPendingQuoteError(null); setPendingQuoteLoading(false); return; }
  let cancelled = false;
  setPendingQuote(null);
  setPendingQuoteLoading(true);
  setPendingQuoteError(null);
  const cards = pendingGenerate.ids.flatMap(id => { const node = findNode(projectRef.current, id); return node && node.kind !== 'script' ? [{ ...node, id }] : []; });
  let items;
  try { items = imageReferencePlanQuoteItems({ ratio: projectRef.current.ratio, count: pendingGenerate.count, plans: pendingGenerate.referencePlans, cards, ...(pendingGenerate.imageProvider ? { model: pendingGenerate.imageProvider } : {}) }); }
  catch (error) { setPendingQuoteError(quoteError(error)); setPendingQuoteLoading(false); return; }
  void retainedWorkbenchQuote(pendingQuoteCache,pendingGenerate,()=>quoteGeneration(items)).then(quote => { if (!cancelled) { setPendingQuote(quote); setPendingQuoteLoading(false); } }, error => { if (!cancelled) { setPendingQuoteError(quoteError(error)); setPendingQuoteLoading(false); } });
  return () => { cancelled = true; };
 }, [pendingGenerate]);
 const hoverIds = marquee ? nodesInBox(shown, marquee.from, marquee.to) : [];
 if (liveIds.length) subjectRef.current = liveIds[liveIds.length - 1];
 const remembered = graph.some(node => node.id === subjectRef.current) ? subjectRef.current : '';
 const primaryId = liveIds[liveIds.length - 1] ?? (remembered || graph[0]?.id) ?? draft.script.id;
 assistantNodeRef.current = primaryId;
 const selectedNode = graph.find(node => node.id === primaryId) ?? graph[0];
 const selectedMeta = findNode(draft, selectedNode.id) ?? findNode(draft, draft.script.id)!;
 const selectedContinuity = [...draft.characters, ...draft.scenes, ...draft.shots].find(item => item.id === selectedNode.id)?.filmContinuity;
 const selectedShot = draft.shots.find(item => item.id === selectedNode.id);
 const selectedLinks = selectedShot ? [...draft.characters.filter(card => selectedShot.characters?.includes(card.id)).map(card => ({ id: card.id, title: displayTitle(card.title) || '未命名', kind: 'character' as const, image: card.image, text: card.prompt })), ...draft.scenes.filter(card => selectedShot.scenes?.includes(card.id)).map(card => ({ id: card.id, title: displayTitle(card.title) || '未命名', kind: 'scene' as const, image: card.image, text: card.prompt }))] : [];
 const materialLinks = auxiliaryNodes.flatMap(node => {
  if (!node.anchor && !node.media) return [];
  const kind = node.anchor ? (node.type === 'audio' ? 'voice' : node.type === 'prop' ? 'prop' : 'pose') : node.media?.kind === 'audio' ? 'audio' : node.media?.kind === 'video' ? 'video' : 'image';
  return [{ id: node.id, title: node.title || auxiliaryLabels[node.type], kind, image: node.media?.kind === 'image' ? node.media.url : '', text: node.description }];
 });
 const nodeLinks = [{ id: draft.script.id, title: displayTitle(draft.script.title) || '剧本', kind: 'script' as const, image: '', text: draft.script.prompt }, ...selectedLinks, ...materialLinks.filter(link => link.id !== draft.script.id && !selectedLinks.some(item => item.id === link.id))];
 const nodeStudio = nodeStudioKind({ kind: selectedMeta.kind, poster: selectedShot?.kind === 'poster', title: selectedMeta.title });
 const selectedSession = workspaceSession(draft, selectedNode.id);
 const verifiedCacheScope = useCacheScope();
 const batchScopeRef = useRef(verifiedCacheScope); batchScopeRef.current = verifiedCacheScope;
 const batchViewAlive = useRef(true);
 useLayoutEffect(() => { batchViewAlive.current = true; return () => { batchViewAlive.current = false; }; }, []);
 const batchScopeKey = verifiedCacheScope ? cacheScopeKey(verifiedCacheScope) : null;
 const [automationOpen,setAutomationOpen]=useState(false);
 useLayoutEffect(() => {
  const close = () => production?.setImageBatchScope(null);
  if (lifetimeSignal?.aborted) close(); else production?.setImageBatchScope(verifiedCacheScope);
  lifetimeSignal?.addEventListener('abort', close, { once: true });
  return () => { lifetimeSignal?.removeEventListener('abort', close); close(); };
 }, [production, batchScopeKey, lifetimeSignal]);
 const cacheNamespace = verifiedCacheScope ? cacheScopeNamespace(verifiedCacheScope) : null;
 const sessionGeneration = getSessionScope().generation;
 const nodeHistory = useNodeConversationHistory(cacheNamespace, draft.id, branchId ?? '', selectedNode.id, (threadId, targetId) => {
  const scopes = [assistantDraftStores.current.get(targetId), targetId === draft.script.id ? scriptDraftStore.current : null];
  const copied = new Set<string>();
  for (const store of scopes) if (store?.scope.threadId === 'new' && store.scope.namespace === cacheNamespace && store.scope.projectId === draft.id && store.scope.branchId === (branchId ?? '') && store.scope.targetId === targetId) {
   const key = conversationDraftScopeKey(store.scope);
   if (!copied.has(key)) { store.copyToThread(threadId); copied.add(key); }
  }
 }, verifiedCacheScope);
 const frozenConversationMessages = useRef(new Map<string, { threadId: string; messages: { role: 'user' | 'agent'; text: string }[] }>());
 const cachedConversationThreads = useRef(new Map<string, string>());
 const conversationIdentity = `${cacheNamespace ?? 'unverified'}:${sessionGeneration}:${draft.id}:${branchId ?? ''}`;
 const conversationIdentityRef = useRef(conversationIdentity);
 if (conversationIdentityRef.current !== conversationIdentity) {
  conversationIdentityRef.current = conversationIdentity;
  frozenConversationMessages.current.clear(); cachedConversationThreads.current.clear();
  assistantDraftStores.current.clear(); draftThreadSelections.current.clear(); assistantDrafts.current = {};
 }
 const conversationScopeCurrent = () => !!cacheNamespace && conversationIdentityRef.current === conversationIdentity && getSessionScope().generation === sessionGeneration && getSessionScope().phase === 'active';
 uploadFence.current.observe({ key: `${conversationIdentity}:${batchScopeKey ?? ''}`, nodeId: selectedNode.id, enabled: !!cacheNamespace && !lifetimeSignal?.aborted && !(isSuspended?.() ?? suspendedRef.current) });
 useLayoutEffect(() => {
  const retire = () => uploadFence.current.retire();
  lifetimeSignal?.addEventListener('abort', retire, { once: true });
  return () => { retire(); lifetimeSignal?.removeEventListener('abort', retire); };
 }, [lifetimeSignal]);
 const initializedConversation = useRef('');
 useEffect(() => {
  if (initializedConversation.current === conversationIdentity) return;
  initializedConversation.current = conversationIdentity;
  setCanvasAgentDetails({}); setCanvasToolProgress({}); setCanvasActionReceipts({}); setTextReview(null);
 }, [conversationIdentity]);
 const [legacySelection, setLegacySelection] = useState<{ projectId: string; branchId: string; targetId: string; entryId: string } | null>(null);
 const legacyConversations = useMemo(() => listConversations(draft), [draft]);
 const explicitLegacy = legacySelection?.projectId === draft.id && legacySelection.branchId === (branchId ?? '') && legacySelection.targetId === selectedNode.id ? legacyConversations.find(entry => entry.cardId === legacySelection.targetId && `legacy:${entry.id}` === legacySelection.entryId) : undefined;
 const selectedLegacy = explicitLegacy ?? (!nodeHistory.snapshot.detail && !nodeHistory.snapshot.loading && (!nodeHistory.snapshot.loadingList || nodeHistory.snapshot.listOnlyRead) ? legacyConversations.find(entry => entry.cardId === selectedNode.id && entry.id === currentConversationId(draft, selectedNode.id)) : undefined);
 const serverDetail = nodeHistory.snapshot.detail && (nodeHistory.snapshot.detail.conversation.targetObjectId === selectedNode.id || !findNode(draft, nodeHistory.snapshot.detail.conversation.targetObjectId)) ? nodeHistory.snapshot.detail : null;
 const historyDetached = !!serverDetail && (serverDetail.conversation.targetObjectId !== selectedNode.id || serverDetail.conversation.readOnly || !serverDetail.conversation.sourceAvailable || !findNode(draft, serverDetail.conversation.targetObjectId));
 const conversationTargetId = serverDetail?.conversation.targetObjectId ?? primaryId;
 const conversationTitle = serverDetail?.conversation.targetTitle ?? selectedMeta.title;
 const conversationKind = serverDetail?.conversation.targetKind === 'actor' ? 'character' : serverDetail?.conversation.targetKind === 'script' || serverDetail?.conversation.targetKind === 'character' || serverDetail?.conversation.targetKind === 'scene' || serverDetail?.conversation.targetKind === 'shot' ? serverDetail.conversation.targetKind : selectedMeta.kind;
 if (serverDetail) draftThreadSelections.current.set(serverDetail.conversation.targetObjectId, serverDetail.conversation.id);
 const localCanvasDraft = useLocalConversationDraft({ namespace: cacheNamespace ?? 'unverified', projectId: draft.id, branchId: branchId ?? '', targetId: conversationTargetId, threadId: selectedLegacy ? `legacy:${selectedLegacy.id}` : draftThreadSelections.current.get(conversationTargetId) ?? 'new', surface: 'canvas' }, production?.conversationReferenceManifest(conversationTargetId) ?? { kind: 'node', targetId: conversationTargetId, targetAvailable: false, references: [], attachments: [] });
 const localScriptDraft = useLocalConversationDraft({ namespace: cacheNamespace ?? 'unverified', projectId: draft.id, branchId: branchId ?? '', targetId: draft.script.id, threadId: draftThreadSelections.current.get(draft.script.id) ?? 'new', surface: 'canvas' }, production?.conversationReferenceManifest(draft.script.id) ?? { kind: 'node', targetId: draft.script.id, targetAvailable: false, references: [], attachments: [] });
 assistantNodeRef.current = conversationTargetId;
 assistantDraftStores.current.set(conversationTargetId, localCanvasDraft.client); scriptDraftStore.current = localScriptDraft.client;
 useEffect(() => {
  if (!conversationScopeCurrent() || !canvasStart || !localCanvasDraft.server.canSubmit) return;
  const key = `orafo.canvas.startDraft.${session.workspace.id}:${session.user.id}:${draft.id}:${branchId ?? ''}`;
  if (restoredLegacyCanvasInputs.current.has(key)) return;
  try {
   const value = legacyCanvasStartInput({ legacyValue: sessionStorage.getItem(key), ready: localCanvasDraft.server.canSubmit, canvasStart, newThread: !nodeHistory.snapshot.detail && !draftThreadSelections.current.get(conversationTargetId), localText: localCanvasDraft.snapshot.text, serverText: localCanvasDraft.server.draft?.text, serverRevision: localCanvasDraft.server.revision, serverHasDraft: localCanvasDraft.server.draft !== null, dirty: localCanvasDraft.server.dirty });
   if (value !== null) { restoredLegacyCanvasInputs.current.add(key); localCanvasDraft.client.setText(value); }
  } catch { /* The verified local/server draft remains available. */ }
 }, [canvasStart, conversationIdentity, localCanvasDraft.client, localCanvasDraft.server.canSubmit, localCanvasDraft.snapshot.text, localCanvasDraft.server.draft?.text, localCanvasDraft.server.revision, localCanvasDraft.server.dirty, nodeHistory.snapshot.detail, conversationTargetId, branchId, session.workspace.id, session.user.id, draft.id]);
 assistantRef.current = localCanvasDraft.snapshot.text;
 useEffect(() => { const value = localCanvasDraft.snapshot.text; assistantDrafts.current[conversationTargetId] = value; if (assistantNodeRef.current === conversationTargetId) { assistantRef.current = value; setAssistantState(value); } }, [localCanvasDraft.client, localCanvasDraft.snapshot.text, conversationTargetId]);
 useEffect(() => { setScriptInstructionState(localScriptDraft.snapshot.text); }, [localScriptDraft.client, localScriptDraft.snapshot.text]);
 const hasCurrentConversationCache = !!serverDetail && cachedConversationThreads.current.get(selectedNode.id) === serverDetail.conversation.id;
 const historyMessages = useMemo(() => selectedLegacy ? selectedLegacy.messages.map((message, index) => ({ ...message, id: `legacy:${selectedLegacy.id}:${index}`, source: 'legacy' as const })) : nodeConversationMessages(serverDetail), [selectedLegacy, serverDetail]);
 const conversationEntries = [...nodeHistory.snapshot.conversations.map(head => ({ id: head.id, cardId: head.targetObjectId, title: head.title || head.targetTitle, messages: [], updatedAt: Date.parse(head.updatedAt) || undefined, kind: head.targetKind })), ...legacyConversations.map(entry => ({ ...entry, id: `legacy:${entry.id}`, title: `旧版 · ${entry.title}`, kind: entry.kind || 'legacy' }))];
 const nodeHistoryControls = {
  archiveSupported:nodeHistory.snapshot.archiveSupported,archivedList:nodeHistory.snapshot.archivedList,resultArchivedList:nodeHistory.snapshot.resultArchivedList,
  onArchiveFilter:(archived:boolean)=>nodeHistory.client.setArchiveFilter(archived),
  threadArchiveStates:Object.fromEntries(nodeHistory.snapshot.conversations.filter(head=>typeof head.archived==='boolean'&&!!head.metadataRevision).map(head=>[head.id,{archived:!!head.archived,canChange:!!cacheNamespace&&!nodeHistory.snapshot.accessRevoked}])),
  archiveSelection:!selectedLegacy&&serverDetail&&typeof serverDetail.conversation.archived==='boolean'&&serverDetail.conversation.metadataRevision?{threadId:serverDetail.conversation.id,archived:serverDetail.conversation.archived,canChange:!!cacheNamespace&&!nodeHistory.snapshot.accessRevoked}:undefined,
  archivePending:nodeHistory.snapshot.archivePending?{threadId:nodeHistory.snapshot.archivePending.threadId,operationId:nodeHistory.snapshot.archivePending.request.operationId,archived:nodeHistory.snapshot.archivePending.request.archived}:null,
  archiveBusy:nodeHistory.snapshot.archiveBusy,archiveError:nodeHistory.snapshot.archiveError,archiveNotice:nodeHistory.snapshot.archiveNotice,
  onSetThreadArchived:(threadId:string,archived:boolean,isCurrent:()=>boolean)=>nodeHistory.client.setThreadArchived(threadId,archived,()=>isCurrent()&&!lifetimeSignal?.aborted&&!(isSuspended?.()??suspendedRef.current)),
  onRecoverArchive:(isCurrent:()=>boolean)=>nodeHistory.client.recoverArchive(()=>isCurrent()&&!lifetimeSignal?.aborted&&!(isSuspended?.()??suspendedRef.current)),
  draft: { snapshot: localCanvasDraft.snapshot, server: localCanvasDraft.server, onRestore: localCanvasDraft.client.restore, onConfirmSources: localCanvasDraft.client.confirmSources },
  loading: nodeHistory.snapshot.loading || nodeHistory.snapshot.loadingList && !nodeHistory.snapshot.listOnlyRead,
  error: nodeHistory.snapshot.error, loadingOlder: nodeHistory.snapshot.loadingOlder, olderError: nodeHistory.snapshot.olderError,
  hasOlder: !!nodeHistory.snapshot.olderCursor && !nodeHistory.snapshot.olderExpired && !selectedLegacy,
  onLoadOlder: () => nodeHistory.client.loadOlder(), onRefresh: () => nodeHistory.snapshot.accessRevoked ? nodeHistory.client.initialize(selectedNode.id) : nodeHistory.client.refresh().catch(() => undefined),
  legacyAvailable: !!selectedLegacy, onImportLegacy: () => importLegacyConversation(), importing: nodeHistory.snapshot.working,
  coverage: selectedLegacy ? 'legacy_partial' as const : serverDetail?.conversation.coverage,
  onExport: selectedLegacy || !verifiedCacheScope || !serverDetail || nodeHistory.snapshot.accessRevoked ? undefined : (format: 'json' | 'markdown', isCurrent: () => boolean, signal: AbortSignal) => nodeHistory.client.exportTranscript(format,()=>isCurrent()&&!lifetimeSignal?.aborted&&!(isSuspended?.()??suspendedRef.current),undefined,{signal}),
  exportKey: verifiedCacheScope && serverDetail ? `${cacheScopeKey(verifiedCacheScope)}:${serverDetail.conversation.id}` : undefined,
  threadsLoading: nodeHistory.snapshot.loadingList || nodeHistory.snapshot.loadingMore, threadsError: nodeHistory.snapshot.listError,
  hasMoreThreads: !!nodeHistory.snapshot.nextCursor && !nodeHistory.snapshot.listExpired,
  onMoreThreads: () => nodeHistory.client.loadMore(), onRefreshThreads: () => nodeHistory.client.refreshList(),
  searchQuery: nodeHistory.snapshot.listQuery, resultQuery: nodeHistory.snapshot.resultQuery, onSearchThreads: (query: string) => nodeHistory.client.searchList(query),
  searchUnavailableReason: !cacheNamespace || !branchId ? '正在核对当前账号、工程和方案，暂不能搜索。' : nodeHistory.snapshot.accessRevoked ? '原历史访问权限已失效，请恢复权限后重新读取列表。' : undefined,
  readOnlyReason: !cacheNamespace ? '正在核对当前存档服务与账号。' : selectedLegacy ? '这段旧版记录尚未存档，请先保存并读取，再继续对话。' : nodeHistory.snapshot.accessRevoked ? '访问权限已失效，请恢复登录后重新读取。' : serverDetail?.conversation.archived ? '话题已归档，只读查看原记录；明确恢复后才可继续发送。' : historyDetached ? '原节点已不可用，可阅读原对话。' : localCanvasDraft.snapshot.sourceChanged ? '草稿来源已变化，请先核对当前素材。' : undefined,
 };
 function conversationContext(current: Project, cardId: string, messages = frozenConversationMessages.current.get(cardId)?.messages ?? (nodeHistory.client.getSnapshot().detail?.conversation.targetObjectId === cardId ? nodeConversationContext(nodeHistory.client.getSnapshot().detail) : undefined)): Project {
  if (!messages) return workspaceContext(current, cardId);
  return nodeConversationProject(current, cardId, messages);
 }
 async function importLegacyConversation() {
  if (!selectedLegacy || nodeHistory.snapshot.working) return;
  try {
   const snapshot = await getSnapshot(draft.id);
   if (snapshot.project.branchId !== branchId) throw new Error('branch');
   const source = snapshot.entities.find(entity => entity.id === draft.script.id);
   if (!source) throw new Error('source');
   if (await nodeHistory.client.importLegacy(selectedLegacy.cardId, { sourceEntityId: source.id, expectedSourceRevision: source.revision, legacyTopicId: selectedLegacy.id })) setLegacySelection(null);
  } catch { toast.error('旧版记录尚未确认保存，原内容仍保留，请重新读取后核对。'); }
 }
 async function readConversationRun(runId: string) {
  const detail = nodeHistory.client.getSnapshot().detail;
  const original = detail?.turns.find(turn => turn.runId === runId);
  if (!detail || !original) return;
  try {
   const run = await getRun(runId);
   const binding = (run as typeof run & { nodeConversation?: { threadId: string; turnId: string } }).nodeConversation;
   if (!conversationScopeCurrent() || !nodeHistory.client.isActiveThread(detail.conversation.id, detail.conversation.targetObjectId) || run.id !== runId || run.scope.projectId !== draft.id || run.scope.branchId !== branchId || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== detail.conversation.targetObjectId || binding?.threadId !== detail.conversation.id || binding.turnId !== original.id) throw new Error('scope');
   if (detail.conversation.targetObjectId !== draft.script.id) restoreCanvasAgentDetails(run, `${draft.id}:${detail.conversation.targetObjectId}`);
   await nodeHistory.client.refresh();
   if (conversationScopeCurrent() && nodeHistory.client.isActiveThread(detail.conversation.id, detail.conversation.targetObjectId)) openRunTrace(runId);
  } catch { toast.info('原任务暂未核实，已保留原编号，没有重新发送。'); }
 }
 const selectedJob = jobs[selectedNode.id];
 const textRecords = textTaskVersion >= 0 ? textTaskHistory.list(draft.id) : [];
 const activeText = textRecords.find(task => task.cardId === selectedNode.id && isTextTaskActive(task));
 const blockedConversationCards = [...new Set([...textRecords.filter(isTextTaskActive).map(task => task.cardId), ...Object.entries(jobs).filter(([, job]) => job.status === 'running').map(([id]) => id), ...(scriptBusy ? [draft.script.id] : [])])];
 const canvasHistoryControls = { ...nodeHistoryControls, exportHostKey: 'canvas', exportActive: !suspended&&!navigationOnly&&!scriptOpen&&(workspaceView==='workflow'||workspaceView==='dialogue')&&(workspaceView!=='workflow'||!selectedAuxiliary&&chatOpen) };
 const readOnlyConversation = serverDetail && historyDetached ? <ReadOnlyNodeConversation title={serverDetail.conversation.targetTitle} kind={serverDetail.conversation.targetKind} messages={historyMessages} turns={serverDetail.turns} history={canvasHistoryControls} entries={conversationEntries} activeId={serverDetail.conversation.id} scriptId={draft.script.id} blockedCardIds={blockedConversationCards} onSelect={openConversation} onReadRun={readConversationRun} focusRunRequest={focusRunRequest} /> : null;
 const shot = draft.shots.find(item => item.id === selectedNode.id) ?? draft.shots.at(0);
 const posterCard = posterEditId ? draft.shots.find(item => item.id === posterEditId && item.kind === 'poster') : undefined;
 const repaintCard = repaintId ? draft.shots.find(item => item.id === repaintId && item.kind === 'poster') : undefined;
 const selectedIsPoster = !!shot && shot.kind === 'poster' && shot.id === selectedNode.id;
 const total = draft.shots.reduce((sum, item) => sum + item.duration, 0);
 const boardEdges = useMemo(() => graphEdges(draft), [draft]);
 const { edges, restingEdges } = useMemo(() => canvasEdgePartition(boardEdges, shown, liveIds), [boardEdges, shown, liveIds]);

 function locate(node: GraphNode) { return positions[node.id] ?? node.position; }
 function currentGraph() {
  return collectGraph(projectRef.current).map(node => ({ ...node, position: positionsRef.current[node.id] ?? node.position }));
 }
 function toWorld(clientX: number, clientY: number): Point {
  const bounds = stage.current?.getBoundingClientRect();
  const view = camera.current;
  const scale = view.zoom / 100;
  return { x: (clientX - (bounds?.left ?? 0) - view.pan.x) / scale, y: (clientY - (bounds?.top ?? 0) - view.pan.y) / scale };
 }
 function setJob(id: string, job?: AiJob) {
  const next = { ...jobsRef.current };
  if (job) next[id] = job; else delete next[id];
  jobsRef.current = next;
  setJobs(next);
 }
 function cancelJob(id: string, message = '已取消生成') {
  if (id === projectRef.current.script.id && scriptTask.current) { cancelScript(); return; }
  const task = tasks.current.cancel(id);
  if (task) setJob(id, { status: 'cancelled', message, instruction: task.instruction, action: task.action });
  else {
   const saved = textTaskHistory.list(projectRef.current.id).find(task => task.cardId === id && isTextTaskActive(task));
   if (saved) void cancelTextTask(saved);
  }
 }
 function cancelAll() { for (const id of [...tasks.current.pending.keys()]) cancelJob(id); if (scriptTask.current) cancelScript(); }
 function publish(next: Project) {
  if (next.script.scriptStudio?.canvasStarted === false && !isCanvasStart(next)) {
   next = { ...next, script: { ...next.script, scriptStudio: { ...next.script.scriptStudio, canvasStarted: true } } };
  }
  projectRef.current = next;
  automationVersion.current={content:JSON.stringify(next),version:automationVersion.current.version+1};
  for (const task of [...tasks.current.pending.values()]) {
   const node = findNode(next, task.nodeId);
   if (!node || canvasAssistantFingerprint(conversationContext(next, task.nodeId), task.nodeId) !== task.fingerprint) cancelJob(task.nodeId, '内容已修改，已取消旧请求');
  }
  onUpdate(next);
 }
 function commit(next: Project) {
  if (next === projectRef.current) return;
  undoStack.current.push(projectRef.current);
  if (undoStack.current.length > 40) undoStack.current.shift();
  redoStack.current = [];
  setHistoryTick(value => value + 1);
  publish(next);
 }
 function undo() {
  const prev = undoStack.current.pop();
  if (!prev) return;
  cancelAll();
  redoStack.current.push(projectRef.current);
  if (isCanvasStart(prev)) {
   setDescriptionActive(false);
   setChatOpen(true);
   setAuxiliarySelectedId('');
   setPlaceMenu(null);
  }
  setPositions({});
  setHistoryTick(value => value + 1);
  publish(prev);
 }
 function redo() {
  const next = redoStack.current.pop();
  if (!next) return;
  cancelAll();
  undoStack.current.push(projectRef.current);
  setPositions({});
  setHistoryTick(value => value + 1);
  publish(next);
 }
 function workflowViewport() {
  const root = workspaceRoot.current;
  const rootBox = root?.getBoundingClientRect();
  const width = rootBox?.width || window.innerWidth;
  const height = rootBox?.height || window.innerHeight;
  const mobile = width <= 800;
  const layout = workflowLayoutRef.current;
  const header = mobile ? 94 : parseFloat(root ? getComputedStyle(root).getPropertyValue('--workspace-header-height') : '') || 54;
  const left = mobile ? 72 : 24;
  const nav = root?.querySelector<HTMLElement>('.workspace-mobile-nav')?.getBoundingClientRect();
  const top = mobile ? Math.max(16, (nav?.bottom ?? (rootBox?.top ?? 0) + 140) - (rootBox?.top ?? 0) - header + 16, !layout.chatOpen ? 210 - header : 0) : 24;
  const dockWidth = Math.min(520, Math.max(360, Math.round(width * 0.22)));
  const right = mobile ? 16 : 24 + (layout.descriptionActive ? 380 : !layout.chatOpen ? 0 : layout.chatDocked ? dockWidth : (width > 1100 ? 480 : 330) + 16);
  const bottom = mobile ? 16 + (layout.descriptionActive ? window.innerHeight * 0.45 : layout.chatOpen ? Math.min(420, window.innerHeight * 0.52) + 8 : 0) : 24;
  return { left, top, width: Math.max(80, width - left - right), height: Math.max(64, height - header - top - bottom) };
 }
 function locateMention(id: string) {
  setLocatedId(id);
  window.clearTimeout(locateTimer.current);
  locateTimer.current = window.setTimeout(() => setLocatedId(current => current === id ? '' : current), 2600);
  const node = currentGraph().find(item => item.id === id);
  if (!node) return;
  if (workspaceView === 'workflow') {
   frameAt(positionsRef.current[id] ?? node.position, node.width, node.height);
   return;
  }
  if (assetsCollapsed) setAssetsCollapsed(false);
  window.setTimeout(() => {
   const card = document.querySelector<HTMLElement>(`[data-rail-card="${CSS.escape(id)}"]`);
   if (card) { card.scrollIntoView({ block: 'nearest', inline: 'nearest' }); return; }
   toast.message('故事板右侧还没有这个节点的素材');
  }, 40);
 }
 function frameAt(position: Point, width: number, height = 240) {
  const viewport = workflowViewport();
  const nextZoom = Math.max(25, Math.floor(Math.min(camera.current.zoom / 100, viewport.width / width, viewport.height / height) * 100));
  const scale = nextZoom / 100;
  const nextPan = { x: viewport.left + (viewport.width - width * scale) / 2 - position.x * scale, y: viewport.top + Math.min(96, (viewport.height - height * scale) / 2) - position.y * scale };
  camera.current = { zoom: nextZoom, pan: nextPan };
  setZoom(nextZoom);
  setPan(nextPan);
 }
 function fitCanvas() {
  if (!workspaceRoot.current) return;
  if (isCanvasStart(projectRef.current) && !auxiliaryNodesRef.current.length) {
   camera.current = { zoom: 100, pan: { x: 0, y: 0 } };
   setZoom(100);
   setPan({ x: 0, y: 0 });
   return;
  }
  const nodes = [...collectGraph(projectRef.current).map(node => ({ ...node, position: positionsRef.current[node.id] ?? node.position })), ...auxiliaryNodesRef.current];
  if (!nodes.length) return;
  const minX = Math.min(...nodes.map(node => node.position.x));
  const maxX = Math.max(...nodes.map(node => node.position.x + node.width));
  const minY = Math.min(...nodes.map(node => node.position.y));
  const maxY = Math.max(...nodes.map(node => node.position.y + node.height));
  const viewport = workflowViewport();
  const nextZoom = Math.max(25, Math.floor(Math.min(1, viewport.width / Math.max(320, maxX - minX), viewport.height / Math.max(240, maxY - minY)) * 100));
  const scale = nextZoom / 100;
  const nextPan = { x: viewport.left + (viewport.width - (maxX - minX) * scale) / 2 - minX * scale, y: viewport.top + Math.min(72, (viewport.height - (maxY - minY) * scale) / 2) - minY * scale };
  camera.current = { zoom: nextZoom, pan: nextPan };
  setZoom(nextZoom);
  setPan(nextPan);
 }
 useEffect(() => {
  const surface = workspaceRoot.current;
  if (!surface) return;
  let { width, height } = surface.getBoundingClientRect();
  const observer = new ResizeObserver(() => {
   const bounds = surface.getBoundingClientRect();
   if (bounds.width === width && bounds.height === height) return;
   width = bounds.width; height = bounds.height;
   fitCanvas();
  });
  observer.observe(surface);
  return () => observer.disconnect();
 }, []);
 const initializedCanvas = useRef(false);
 useEffect(() => {
  if (initializedCanvas.current) return;
  initializedCanvas.current = true;
  const current = normalizeProject(project);
  if (!navigationOnly && (!current.script.position || current.characters.some(card => !card.position) || current.scenes.some(card => !card.position) || current.shots.some(item => !item.position))) publish(fillMissingPositions(current));
  fitCanvas();
 }, []);
 useEffect(() => { const registry = tasks.current; return () => { if (!(isSuspended?.() ?? suspendedRef.current)) registry.clear(); }; }, []);
 useEffect(() => {
  const value = assistantDrafts.current[primaryId] ?? '';
  assistantRef.current = value;
  setAssistantState(value);
 }, [primaryId]);
 useEffect(() => {
  if (!production || navigationOnly) return;
  void production.start();
 }, [production, navigationOnly]);
 useEffect(() => {
  if (primaryId && !navigationOnly) production?.markSeen(primaryId);
 }, [production, primaryId, navigationOnly]);
 useEffect(() => {
  try {
   const saved = Number(localStorage.getItem('orafo:count'));
   if (saved === 1 || saved === 2 || saved === 3 || saved === 4) {
    countRef.current = saved;
    setCount(saved);
   }
  } catch { /* A saved count is optional. */ }
 }, []);
 useEffect(() => {
  const zoomBy = (delta: number) => {
   const view = camera.current;
   const nextZoom = Math.max(25, Math.min(150, view.zoom + delta));
   const surface = stage.current;
   const centre = { x: (surface?.clientWidth || 1000) / 2, y: (surface?.clientHeight || 700) / 2 };
   const ratio = nextZoom / view.zoom;
   const nextPan = { x: centre.x - (centre.x - view.pan.x) * ratio, y: centre.y - (centre.y - view.pan.y) * ratio };
   camera.current = { zoom: nextZoom, pan: nextPan };
   setZoom(nextZoom);
   setPan(nextPan);
  };
  const shortcutGuard = createCanvasShortcutGuard(document);
  const down = (event: KeyboardEvent) => {
   if (directorOpenRef.current) return;
   if (shortcutGuard.blocked(event)) return;
   const target = event.target as HTMLElement;
   const tag = target?.tagName;
   if (previewRef.current) {
    if (event.code === 'Space') { event.preventDefault(); setPlaying(value => !value); }
    if (event.key === 'ArrowRight') setElapsed(value => value + 1);
    if (event.key === 'ArrowLeft') setElapsed(value => Math.max(0, value - 1));
    if (event.key === 'Escape') { event.preventDefault(); setPreview(false); setPlaying(false); }
    return;
   }
   if (timelineRef.current) {
    const typing = ['INPUT', 'TEXTAREA', 'SELECT'].includes(tag);
    if (!typing && event.code === 'Space') { event.preventDefault(); timelineApi.current?.toggle(); }
    if (!typing && event.key === 'ArrowRight') { event.preventDefault(); timelineApi.current?.seek(1000); }
    if (!typing && event.key === 'ArrowLeft') { event.preventDefault(); timelineApi.current?.seek(-1000); }
    if (event.key === 'Escape') { event.preventDefault(); closeTimelineRef.current(); }
    return;
   }
   if (workspaceViewRef.current !== 'workflow') return;
   if (event.key === 'Escape' && target?.closest('.node-prompt, .canvas-composer, .workspace-chat-compose')) {
    event.preventDefault();
    (target as HTMLElement).blur();
    return;
   }
   if (['INPUT', 'TEXTAREA', 'SELECT'].includes(tag) || target?.isContentEditable) return;
   if (target?.closest('audio,video')) return;
   if (event.key === '?' || (event.key === '/' && event.shiftKey)) { event.preventDefault(); setHelp(open => !open); return; }
   if (utilityOpenRef.current) return;
   if ((event.metaKey || event.ctrlKey) && !event.shiftKey && !event.altKey && event.key.toLowerCase() === 'f') {
    event.preventDefault();
    setFinderOpen(true);
    return;
   }
   if ((event.metaKey || event.ctrlKey) && !event.altKey && (event.key === '+' || event.key === '=' || event.code === 'NumpadAdd' || event.key === 'Add')) {
    event.preventDefault();
    zoomBy(10);
    return;
   }
   if ((event.metaKey || event.ctrlKey) && !event.altKey && (event.key === '-' || event.key === '_' || event.code === 'NumpadSubtract' || event.key === 'Subtract')) {
    event.preventDefault();
    zoomBy(-10);
    return;
   }
   if (auxiliarySelectedRef.current) {
    if (event.key === 'Escape') { event.preventDefault(); setAuxiliarySelectedId(''); return; }
    const fit = event.key.toLowerCase() === 'f' || (event.ctrlKey || event.metaKey) && event.key === '0';
    if (!fit) {
     if (['Delete', 'Backspace', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', '/', '[', ']'].includes(event.key) || ['g', 'n'].includes(event.key.toLowerCase()) || event.ctrlKey || event.metaKey) event.preventDefault();
     return;
    }
   }
   if (target?.closest('[role=dialog],[role=menu],[role=slider]')) return;
   if (isCanvasStart(projectRef.current) && ['Delete', 'Backspace', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', '[', ']'].includes(event.key)) return;
   if (event.code === 'Space') { event.preventDefault(); setSpace(true); }
   if (event.key === 'Escape') {
    event.preventDefault();
    if (placeMenuRef.current) { setPlaceMenu(null); return; }
    if (drag.current?.kind === 'node') { abortNodeDrag(drag.current); return; }
    if (drag.current?.kind === 'link' || drag.current?.kind === 'marquee') { drag.current = null; setLinkLine(null); setLinkTarget(null); setLinkReject(null); setMarquee(null); setGuides([]); setGesture(null); gestureRef.current = null; return; }
    if (descriptionActiveRef.current) { setDescriptionActive(false); return; }
    if (selectedRef.current.length) { setSelectedIds([]); setShowComposer(false); return; }
    setShowComposer(false);
    return;
   }
   if (event.key === '/' && !event.shiftKey && !event.metaKey && !event.ctrlKey && !event.altKey) {
    event.preventDefault();
    setShowComposer(true);
    const id = selectedRef.current.at(-1);
    const node = id ? findNode(projectRef.current, id) : null;
    if (composeTabRef.current === 'prompt') {
     if (id && node && !node.prompt.trim()) patch(id, { prompt: '/' }, false);
    } else if (!assistantRef.current.trim()) setAssistant('/');
    setComposerFocus(value => value + 1);
    return;
   }
   if (!event.metaKey && !event.ctrlKey && !event.altKey && (event.key === 'v' || event.key === 'V')) setTool('select');
   if (event.key === 'h' || event.key === 'H') setTool('hand');
   if (event.key === 'f' || event.key === 'F') { event.preventDefault(); fitCanvas(); }
   if ((event.metaKey || event.ctrlKey) && event.key === '0') { event.preventDefault(); fitCanvas(); }
   if (event.key === 'n' || event.key === 'N') { event.preventDefault(); addShot(); }
   if (event.key === 'g' || event.key === 'G') { event.preventDefault(); generateSelection(); }
   if (event.key === '[' || event.key === ']') {
    event.preventDefault();
    const next = neighborShot(projectRef.current, selectedRef.current[selectedRef.current.length - 1] ?? '', event.key === ']' ? 1 : -1);
    if (next) focusNode(next);
   }
   if (['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(event.key)) {
    event.preventDefault();
    const step = event.shiftKey ? 48 : 16;
    const delta = event.key === 'ArrowLeft' ? { x: -step, y: 0 } : event.key === 'ArrowRight' ? { x: step, y: 0 } : event.key === 'ArrowUp' ? { x: 0, y: -step } : { x: 0, y: step };
    nudge(delta);
   }
   if ((event.metaKey || event.ctrlKey) && !event.shiftKey && !event.altKey && event.key.toLowerCase() === 'c') {
    event.preventDefault();
    copySelectionRef.current(selectedRef.current);
    return;
   }
   if ((event.metaKey || event.ctrlKey) && !event.shiftKey && !event.altKey && event.key.toLowerCase() === 'v') {
    if (!nodeClipboardRef.current?.items.length) return;
    if (!clipboardOnSystemRef.current) {
     event.preventDefault();
     pasteClipboardRef.current();
     return;
    }
    const stamp = ++pasteArmRef.current;
    window.setTimeout(() => { if (pasteArmRef.current === stamp) pasteClipboardRef.current(); }, 30);
    return;
   }
   if (event.key === 'Delete' || event.key === 'Backspace') { event.preventDefault(); if (selectedRef.current.length) deleteSelection(selectedRef.current); return; }
   if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'a') { event.preventDefault(); setSelectedIds(currentGraph().map(node => node.id)); return; }
   if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's') {
    event.preventDefault();
    const save = saveRef.current;
    if (!save) {
     traceCanvas('project.save', undefined, step => step.refuse({ code: 'SAVE_UNREADY', shown: '保存还没接上' }));
     toast.info('保存还没接上');
     return;
    }
    const opened = canvasLogRef.current?.begin({ name: 'project.save', scope: canvasScope() });
    void save().then(() => {
     if (opened?.ok) { canvasLogRef.current?.accept(opened.actionId); canvasLogRef.current?.end(opened.actionId); }
     toast.success('已保存');
    }).catch(error => {
     const shown = `保存失败：${shownError(error, '请再试一次')}`;
     if (opened?.ok) {
      const logged = canvasLogRef.current?.outcome(opened.actionId, { status: 'local', fault: { code: 'LOCAL', shown: shown.length <= 160 ? shown : '保存失败：请再试一次' } });
      if (logged && !logged.ok) canvasLogRef.current?.refuse(opened.actionId, { code: 'LOCAL', shown: '保存失败：请再试一次' });
      canvasLogRef.current?.end(opened.actionId);
     }
     toast.error(shown);
    });
   }
   if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'z') { event.preventDefault(); if (event.shiftKey) redo(); else undo(); }
   if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'y') { event.preventDefault(); redo(); }
   if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'd') { event.preventDefault(); duplicateSelection(selectedRef.current); }
   if ((event.metaKey || event.ctrlKey) && event.key === 'Enter') { event.preventDefault(); submitComposer(); }
  };
  const up = (event: KeyboardEvent) => { if (event.code === 'Space') setSpace(false); };
  const blur = () => {
   setSpace(false);
   const current = drag.current;
   if (current?.kind === 'node' && current.ids) finishNodeDrag(current);
   drag.current = null;
   gestureRef.current = null;
   setGesture(null);
   setDragIds([]);
   setGuides([]);
   setLinkLine(null);
   setLinkTarget(null);
   setLinkReject(null);
   setMarquee(null);
  };
  const paste = (event: ClipboardEvent) => {
   if (directorOpenRef.current) return;
   if (shortcutGuard.blocked(event)) return;
   pasteArmRef.current += 1;
   const text = event.clipboardData?.getData('text/plain') ?? '';
   if (text === NODE_CLIPBOARD_MARKER) {
    event.preventDefault();
    const target = event.target as HTMLElement;
    const typing = ['INPUT', 'TEXTAREA'].includes(target?.tagName) || !!target?.isContentEditable;
    if (!typing && workspaceViewRef.current === 'workflow' && !target?.closest('[role=dialog]')) pasteClipboardRef.current();
    return;
   }
   const target = event.target as HTMLElement;
   if (workspaceViewRef.current !== 'workflow' || target?.closest('[role=dialog]')) return;
   if (['INPUT', 'TEXTAREA'].includes(target?.tagName) || target?.isContentEditable) return;
   const item = [...event.clipboardData?.items ?? []].find(entry => entry.type.startsWith('image/'));
   if (!item) return;
   event.preventDefault();
   void uploadPictureRef.current(item.getAsFile() ?? undefined, selectedRef.current.at(-1));
  };
  window.addEventListener('keydown', shortcutGuard.capture, true);
  window.addEventListener('keydown', down);
  window.addEventListener('keyup', up);
  window.addEventListener('blur', blur);
  window.addEventListener('paste', paste);
  return () => { window.removeEventListener('keydown', shortcutGuard.capture, true); window.removeEventListener('keydown', down); window.removeEventListener('keyup', up); window.removeEventListener('blur', blur); window.removeEventListener('paste', paste); };
 }, []);
 useEffect(() => {
  const surface = stage.current;
  if (!surface) return;
  const wheel = (event: WheelEvent) => {
   event.preventDefault();
   const view = camera.current;
   if (event.ctrlKey || event.metaKey) {
    const nextZoom = Math.max(25, Math.min(150, view.zoom - event.deltaY * 0.08));
    const bounds = surface.getBoundingClientRect();
    const focus = { x: event.clientX - bounds.left, y: event.clientY - bounds.top };
    const ratio = nextZoom / view.zoom;
    setPan({ x: focus.x - (focus.x - view.pan.x) * ratio, y: focus.y - (focus.y - view.pan.y) * ratio });
    setZoom(Math.round(nextZoom));
   } else setPan(point => ({ x: point.x - event.deltaX, y: point.y - event.deltaY }));
  };
  surface.addEventListener('wheel', wheel, { passive: false });
  return () => surface.removeEventListener('wheel', wheel);
 }, []);
 useEffect(() => {
  if (!playing || !preview) return;
  const clock = setInterval(() => setElapsed(value => value + 1), 1000);
  return () => clearInterval(clock);
 }, [playing, preview]);
 useEffect(() => {
  let passed = 0;
  const index = draft.shots.findIndex(item => { passed += item.duration; return elapsed < passed; });
  if (index < 0) { setPlaying(false); setPlayIndex(0); setElapsed(0); } else setPlayIndex(index);
 }, [elapsed, draft.shots]);

 function beginPan(event: ReactPointerEvent<HTMLDivElement>) {
  // React portal events still bubble through the canvas tree; only capture actual canvas content.
  if (!(event.target instanceof Node) || !event.currentTarget.contains(event.target)) return;
  if (event.target instanceof Element && event.target.closest("button, a, input, textarea, select, audio, video, .auxiliary-notice, .node-candidates")) return;
  if (placeMenuRef.current) setPlaceMenu(null);
  if (drag.current?.kind === 'link') return;
  if ((event.target as HTMLElement).closest('.free-node') && tool !== 'hand' && !space) return;
  setAuxiliarySelectedId('');
  if (event.button !== 0 && event.button !== 1) return;
  event.preventDefault();
  if (tool === 'select' && !space && event.button === 0) {
   const origin = toWorld(event.clientX, event.clientY);
   drag.current = { kind: 'marquee', start: { x: event.clientX, y: event.clientY }, origin, current: origin, scale: 1 };
   gestureRef.current = 'marquee';
   setGesture('marquee');
   event.currentTarget.setPointerCapture(event.pointerId);
   return;
  }
  drag.current = { kind: 'pan', start: { x: event.clientX, y: event.clientY }, origin: pan, current: pan, scale: 1 };
  gestureRef.current = 'pan';
  setGesture('pan');
  event.currentTarget.setPointerCapture(event.pointerId);
 }
 function chooseSelection(nodeId: string, shift: boolean) {
  const current = selectedRef.current;
  if (shift) {
   if (current.includes(nodeId) && current.length > 1) return current.filter(id => id !== nodeId);
   return [...current.filter(id => id !== nodeId), nodeId];
  }
  if (current.includes(nodeId) && current.length > 1) return current;
  return [nodeId];
 }
 function beginNode(event: ReactPointerEvent<HTMLElement>, node: GraphNode) {
  if (!(event.target instanceof Node) || !event.currentTarget.contains(event.target)) return;
  if (event.button !== 0 || tool === 'hand' || space) return;
  if ((event.target as HTMLElement).closest('.context-tools, .node-port, .node-run, .node-add, .node-try, .node-talk, .node-candidates, .node-audio-play, button, a, input, textarea, select, audio, video')) return;
  if (audioRefFor && node.id !== audioRefFor && citeAudioReference(node.id)) {
   event.preventDefault();
   return;
  }
  event.preventDefault();
  setAuxiliarySelectedId('');
  const poster = projectRef.current.shots.some(item => item.id === node.id && item.kind === 'poster');
  if (poster || node.kind === 'script') {
   const now = event.timeStamp;
   const last = posterClick.current;
   if (last && last.id === node.id && now > last.at && now - last.at < 500) {
    posterClick.current = null;
    setSelectedIds([node.id]);
    openNodeEditor(node.id, poster);
    return;
   }
   posterClick.current = { id: node.id, at: now };
  }
  const ids = chooseSelection(node.id, event.shiftKey);
  setSelectedIds(ids);
  setShowComposer(true);
  const origins: Record<string, Point> = {};
  for (const id of ids) {
   const item = currentGraph().find(entry => entry.id === id);
   if (item) origins[id] = positionsRef.current[id] ?? item.position;
  }
  drag.current = { kind: 'node', id: node.id, ids, start: { x: event.clientX, y: event.clientY }, origin: origins[node.id] ?? locate(node), current: origins[node.id] ?? locate(node), scale: zoom / 100, origins };
  event.currentTarget.setPointerCapture(event.pointerId);
 }
 function portNodeAt(clientX: number, clientY: number, selfId?: string) {
  const stack = document.elementsFromPoint?.(clientX, clientY) ?? [document.elementFromPoint(clientX, clientY)].filter((item): item is Element => !!item);
  for (const item of stack) {
   const viaPort = item.closest('.node-port')?.closest('[data-node]')?.getAttribute('data-node');
   if (viaPort && viaPort !== selfId) return viaPort;
  }
  for (const item of stack) {
   const viaNode = item.closest('[data-node]')?.getAttribute('data-node');
   if (viaNode && viaNode !== selfId) return viaNode;
  }
  return null;
 }
 function beginLink(event: ReactPointerEvent<HTMLButtonElement>, node: GraphNode, side: 'left' | 'right' = 'right') {
  if (event.button !== 0 || tool === 'hand' || space) return;
  event.preventDefault();
  setSelectedIds([node.id]);
  const from = nodeAnchor(node, side);
  const cursor = toWorld(event.clientX, event.clientY);
  drag.current = { kind: 'link', id: node.id, side, start: { x: event.clientX, y: event.clientY }, origin: from, current: cursor, scale: zoom / 100 };
  event.currentTarget.setPointerCapture(event.pointerId);
 }
 function movePointer(event: ReactPointerEvent<HTMLElement>) {
  const current = drag.current;
  if (!current) return;
  if (current.kind === 'link') {
   if (!movedFar(current.start, { x: event.clientX, y: event.clientY }, 12)) return;
   const next = toWorld(event.clientX, event.clientY);
   current.current = next;
   setLinkLine({ from: current.origin, to: next });
   const hit = portNodeAt(event.clientX, event.clientY, current.id);
   setLinkTarget(hit);
   setLinkReject(null);
   return;
  }
  if (current.kind === 'marquee') {
   const next = toWorld(event.clientX, event.clientY);
   current.current = next;
   if (movedFar(current.origin, next, 8)) setMarquee({ from: current.origin, to: next });
   return;
  }
  let dx = (event.clientX - current.start.x) / current.scale;
  let dy = (event.clientY - current.start.y) / current.scale;
  let locked: 'x' | 'y' | null = null;
  if (current.kind === 'node' && event.shiftKey) {
   if (Math.abs(dx) >= Math.abs(dy)) { dy = 0; locked = 'y'; }
   else { dx = 0; locked = 'x'; }
  }
  if (current.kind === 'node' && current.ids && current.origins) {
   if (movedFar({ x: 0, y: 0 }, { x: dx, y: dy }, 4)) {
    const graphNow = currentGraph();
    const moving = current.ids.flatMap(id => {
     const node = graphNow.find(item => item.id === id);
     const origin = current.origins?.[id];
     if (!node || !origin) return [];
     return [{ x: origin.x + dx, y: origin.y + dy, w: node.width, h: node.height }];
    });
    const still = graphNow.filter(node => !current.ids?.includes(node.id)).map(node => ({ x: node.position.x, y: node.position.y, w: node.width, h: node.height }));
    const aligned = alignMove(moving, still, Math.max(4, 800 / Math.max(zoom, 25)));
    if (locked !== 'x') dx += aligned.dx;
    if (locked !== 'y') dy += aligned.dy;
    setGuides(aligned.guides.filter(guide => guide.axis !== locked));
    if (gestureRef.current !== 'node') { gestureRef.current = 'node'; setGesture('node'); setDragIds(current.ids); }
   } else setGuides([]);
  }
  const next = { x: current.origin.x + dx, y: current.origin.y + dy };
  current.current = next;
  if (current.kind === 'pan') setPan(next);
  else if (current.origins) {
   const map: Record<string, Point> = {};
   for (const [id, origin] of Object.entries(current.origins)) map[id] = { x: origin.x + dx, y: origin.y + dy };
   setPositions(prev => ({ ...prev, ...map }));
  }
 }
 function canvasScope(nodeId?: string) {
  const view = workspaceViewRef.current === 'dialogue' ? 'storyboard' as const : workspaceViewRef.current === 'workflow' ? 'workflow' as const : undefined;
  return { projectId: projectRef.current.id, ...(nodeId ? { nodeId } : {}), ...(view ? { view } : {}) };
 }
 function traceCanvas(name: string, nodeId: string | undefined, apply: (step: CanvasStep) => void) {
  const log = canvasLogRef.current;
  if (!log) return;
  try { runCanvasAction(log, { name, scope: canvasScope(nodeId) }, apply); } catch { /* 记录失败不改变这次操作 */ }
 }
 function finishNodeDrag(current: DragState) {
  const moved = !!(current.ids && current.origins && movedFar(current.origin, current.current));
  if (moved && current.ids && current.origins) {
   const map: Record<string, Point> = {};
   const delta = { x: current.current.x - current.origin.x, y: current.current.y - current.origin.y };
   for (const [id, origin] of Object.entries(current.origins)) map[id] = { x: origin.x + delta.x, y: origin.y + delta.y };
   commit(placeNodes(projectRef.current, map));
  }
  if (current.ids?.length) {
   const count = current.ids.length;
   traceCanvas('node.drag', current.ids[0], step => {
    step.decide({ moved, count });
    if (!moved) return;
    step.accept({ count });
    step.command({ command: 'board.move' });
   });
  }
  setPositions(prev => {
   const copy = { ...prev };
   for (const id of Object.keys(current.origins ?? {})) delete copy[id];
   return copy;
  });
 }
 /** Esc during a drag puts every card back where the drag started. Nothing is committed. */
 function abortNodeDrag(current: DragState) {
  if (current.ids?.length) traceCanvas('node.drag', current.ids[0], step => { step.decide({ aborted: true }); });
  setPositions(prev => {
   const copy = { ...prev };
   for (const id of Object.keys(current.origins ?? {})) delete copy[id];
   return copy;
  });
  drag.current = null;
  gestureRef.current = null;
  setGesture(null);
  setDragIds([]);
  setGuides([]);
 }
 function releaseBoardSelection() {
  setAudioRefFor(null);
  setSelectedIds([]);
  setShowComposer(false);
  const active = document.activeElement;
  if (active instanceof HTMLElement && active.closest('.node-prompt, .canvas-composer')) active.blur();
 }
 function endPointer(event: ReactPointerEvent<HTMLElement>) {
  const current = drag.current;
  if (!current) return;
  if (event.currentTarget.hasPointerCapture(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId);
  if (current.kind === 'link' && current.id) {
   const tapped = !movedFar(current.start, { x: event.clientX, y: event.clientY }, 12);
   if (tapped && current.side) openPlaceMenu(event.clientX, event.clientY, { id: current.id, side: current.side });
   const target = tapped ? null : portNodeAt(event.clientX, event.clientY, current.id);
   if (target && current.side) {
    const from = current.side === 'left' ? target : current.id;
    const to = current.side === 'left' ? current.id : target;
    const refusal = linkRefusal(projectRef.current, from, to);
    if (refusal) {
     setLinkReject(target);
     window.setTimeout(() => setLinkReject(current => current === target ? null : current), 1200);
     toast.info(refusal);
    } else {
     const next = linkSequence(projectRef.current, from, to);
     if (next === projectRef.current) toast.info('这两张卡已经连上');
     else {
      setLinkReject(null);
      commit(next);
      toast.success('已连线');
      traceCanvas('node.link', current.id, step => { step.accept(); step.command({ command: 'relation.create' }); });
     }
    }
   }
  } else if (current.kind === 'marquee') {
   if (movedFar(current.origin, current.current, 8)) {
    const ids = nodesInBox(currentGraph(), current.origin, current.current);
    if (ids.length) setSelectedIds(event.shiftKey ? [...new Set([...selectedRef.current, ...ids])] : ids);
    else if (!event.shiftKey && !descriptionActive) releaseBoardSelection();
   } else if (!event.shiftKey && !descriptionActive) releaseBoardSelection();
  } else if (current.kind === 'node') {
   finishNodeDrag(current);
   if (current.id && !event.shiftKey && !movedFar(current.origin, current.current, 4)) {
    setSelectedIds([current.id]);
    setShowComposer(true);
    if (descriptionActive) setComposerFocus(value => value + 1);
   }
  }
  drag.current = null;
  gestureRef.current = null;
  setGesture(null);
  setDragIds([]);
  setGuides([]);
  setLinkLine(null);
  setLinkTarget(null);
  setLinkReject(null);
  setMarquee(null);
 }
 function changeZoom(delta: number) {
  const next = Math.max(25, Math.min(150, zoom + delta));
  const centre = { x: (stage.current?.clientWidth || 1000) / 2, y: (stage.current?.clientHeight || 700) / 2 };
  setPan({ x: centre.x - (centre.x - pan.x) * next / zoom, y: centre.y - (centre.y - pan.y) * next / zoom });
  setZoom(next);
 }
 function focusNode(id: string, isCurrent: () => boolean = () => true) {
  if (!isCurrent()) return;
  const epoch = ++nodeFocusEpoch.current;
  const current = () => nodeFocusEpoch.current === epoch && isCurrent();
  setWorkspaceView('workflow');
  const node = currentGraph().find(item => item.id === id);
  if (!node) {
   const projectId = projectRef.current.id;
   const locate = (nodes: AuxiliaryNode[]) => {
    if (!current() || projectRef.current.id !== projectId) return;
    const auxiliary = nodes.find(item => item.id === id);
    if (!auxiliary) { setAnchorSelectionId(id); setWorkspaceView('anchors'); return; }
    receiveAuxiliaryNodes(nodes);
    setDescriptionActive(false);
    setSelectedIds([]);
    setAuxiliarySelectedId(id);
    frameAt(auxiliary.position, auxiliary.width, auxiliary.height);
   };
   const saved = auxiliaryNodesRef.current.find(item => item.id === id);
   if (saved) locate(auxiliaryNodesRef.current);
   else void readRunTraceFocus(() => getSnapshot(projectId), current, snapshot => locate(collectAuxiliaryNodes(snapshot))).catch(() => { if (current()) toast.error('节点暂时无法定位，请刷新后再试。'); });
   return;
  }
  setAuxiliarySelectedId('');
  setSelectedIds([id]);
  setShowComposer(true);
  setComposerFocus(value => value + 1);
  if (!node) return;
  frameAt(positionsRef.current[id] ?? node.position, node.width, node.height);
 }
 function focusTraceEntity(id: string) {
  const origin = runTrace;
  if (!origin || !traceIsCurrent(origin)) return;
  // Keep an independent identity: closing the dialog must not invalidate a
  // legitimate pending focus, while leaving its workspace must invalidate it.
  const context = { identity: { workspaceId: origin.scope.workspaceId, actorId: origin.scope.actorId }, contextKey: origin.contextKey, sessionGeneration: origin.sessionGeneration, route: typeof location === 'undefined' ? '' : location.hash };
  const current = () => runTraceFocusIsCurrent(context, { contextKey: traceContextRef.current, session: getSessionScope(), route: typeof location === 'undefined' ? '' : location.hash, enabled: traceAlive.current && !lifetimeSignal?.aborted && !(isSuspended?.() ?? suspendedRef.current) });
  setRunTrace(null);
  focusNode(id, current);
 }
 async function openTraceConversation(target: RunTraceConversationTarget) {
  const origin = runTrace, route = typeof location === 'undefined' ? '' : location.hash;
  const current = () => traceIsCurrent(origin) && conversationScopeCurrent() && (typeof location === 'undefined' || location.hash === route);
  const preserveDrafts = () => {
   const stores = new Set([...assistantDraftStores.current.values(), scriptDraftStore.current]);
   for (const store of stores) if (store) {
    store.flush();
    if (!store.getSnapshot().saved) throw new Error('当前草稿尚未保存到本机，请保留输入后再打开原会话。');
   }
  };
  if (!origin || !current() || conversationBlocked(target.targetObjectId)) throw new Error('原会话范围尚未核实。');
  preserveDrafts();
  const opened = await nodeHistory.client.openOriginalRun({ ...target, runId: origin.scope.runId }, current, preserveDrafts);
  if (!current()) return;
  if (!opened) { if (nodeHistory.client.getSnapshot().accessRevoked) setRunTrace(null); throw new Error('原会话暂未核实。'); }
  setLegacySelection(null); setJob(target.targetObjectId);
  if (findNode(projectRef.current, target.targetObjectId)) setSelectedIds([target.targetObjectId]);
  setAuxiliarySelectedId(''); setDescriptionActive(false); setMediaStudio(null);
  setScriptOpen(false); setChatOpen(true); setMobilePane('chat'); setWorkspaceView('workflow');
  setFocusRunRequest({ id: crypto.randomUUID(), runId: origin.scope.runId, view: 'chat' });
  setRunTrace(null);
 }
 function conversationBlocked(cardId: string) {
  return tasks.current.pending.has(cardId) || cardId === projectRef.current.script.id && !!scriptTask.current || textTaskHistory.list(projectRef.current.id).some(task => task.cardId === cardId && isTextTaskActive(task));
 }
 async function newConversation() {
  const current = projectRef.current;
  const id = selectedNode.id;
  if (conversationBlocked(id)) return;
  setJob(id);
  if (id === current.script.id) setScriptError('');
  try { await onEnsureCard?.(id); await nodeHistory.client.create(id); setLegacySelection(null); }
  catch { toast.error('新对话尚未核实，请重新读取列表。'); return; }
  setAssistantFocus(value => value + 1);
 }
 async function openConversation(entryId: string) {
  const current = projectRef.current;
  const entry = conversationEntries.find(item => item.id === entryId);
  if (!entry || conversationBlocked(entry.cardId)) return false;
  if (entryId.startsWith('legacy:')) setLegacySelection({ projectId: current.id, branchId: branchId ?? '', targetId: entry.cardId, entryId });
  else { if (!await nodeHistory.client.open(entryId, entry.cardId)) return false; setLegacySelection(null); }
  setJob(entry.cardId);
  if (entry.cardId === current.script.id) setScriptError('');
  if (findNode(current, entry.cardId)) setSelectedIds([entry.cardId]);
  setAuxiliarySelectedId('');
  setDescriptionActive(false);
  setMediaStudio(null);
  setChatOpen(true);
  setMobilePane('chat');
  if (workspaceView !== 'workflow' && workspaceView !== 'dialogue') setWorkspaceView('workflow');
  return true;
 }
 function nudge(delta: Point) {
  const ids = selectedRef.current;
  if (!ids.length) return;
  const map: Record<string, Point> = {};
  for (const id of ids) {
   const node = currentGraph().find(item => item.id === id);
   if (!node) continue;
   const origin = positionsRef.current[id] ?? node.position;
   map[id] = { x: origin.x + delta.x, y: origin.y + delta.y };
  }
  // Holding an arrow key should undo as one move, not forty separate ones.
  const now = Date.now();
  const grouped = now < nudgeUntil.current;
  nudgeUntil.current = now + 700;
  applyPositions(placeNodes(projectRef.current, map), grouped);
 }
 function applyPositions(next: Project, grouped = false) {
  if (next === projectRef.current) return;
  if (grouped) { publish(next); return; }
  commit(next);
 }
 function alignNow(edge: AlignEdge) {
  const map = alignSelection(projectRef.current, selectedRef.current, edge);
  if (!Object.keys(map).length) return;
  commit(placeNodes(projectRef.current, map));
 }
 function distributeNow(axis: 'x' | 'y') {
  const map = distributeSelection(projectRef.current, selectedRef.current, axis);
  if (!Object.keys(map).length) { toast.info('等距至少要选中三个节点'); return; }
  commit(placeNodes(projectRef.current, map));
 }
 function citeAudioReference(nodeId: string) {
  const hostId = audioRefFor;
  if (!hostId || nodeId === hostId) return false;
  const host = projectRef.current.shots.find(item => item.id === hostId);
  const other = findNode(projectRef.current, nodeId);
  if (!host || !isAudioNode({ title: host.title, poster: host.kind === 'poster' }) || !other) return false;
  const title = (displayTitle(other.title) || other.title || '未命名').trim();
  const token = `@${title}`;
  if (host.prompt.includes(token)) { toast.info('这个引用已经在描述里'); return true; }
  const next = host.prompt.trim() ? `${host.prompt.trim()} ${token}` : token;
  if (Array.from(next).length > 2000) { toast.info('描述写满了，这条引用没有写进去'); return true; }
  patch(hostId, { prompt: next });
  toast.success(`已引用 ${title}`);
  return true;
 }
 function skipsPicture(id: string) {
  const shot = projectRef.current.shots.find(item => item.id === id);
  const title = shot?.title ?? findNode(projectRef.current, id)?.title;
  const poster = shot?.kind === 'poster';
  return isTextNode({ title, poster }) || isAudioNode({ title, poster }) || isEditNode({ title, poster });
 }
 function patch(id: string, change: Partial<Shot>, record = true) {
  const next = updateNode(projectRef.current, id, change);
  if (record) commit(next); else publish(next);
 }
 function patchFilmText(id: string, text: string) {
  const card = [...projectRef.current.characters, ...projectRef.current.scenes, ...projectRef.current.shots].find(item => item.id === id);
  const design = card?.filmContinuity;
  if (design?.kind === "character") patch(id, { filmContinuity: { ...design, identity: text } });
  else if (design?.kind === "scene") patch(id, { filmContinuity: { ...design, layout: text } });
  else if (design?.kind === "shot") patchFilmMovement(id, text);
  else patch(id, { prompt: text }, false);
 }
 function patchFilmMovement(id: string, movement: string) {
  const current = projectRef.current.shots.find(item => item.id === id);
  patch(id, current?.filmContinuity?.kind === 'shot' ? { movement, filmContinuity: { ...current.filmContinuity, camera: { ...current.filmContinuity.camera, movement } } } : { movement });
 }
 function startedProject() {
  const current = projectRef.current;
  const studio = current.script.scriptStudio;
  if (studio?.canvasStarted !== false) return current;
  return { ...current, script: { ...current.script, scriptStudio: { ...studio, canvasStarted: true } }, updatedAt: Date.now() };
 }
 function openFromBlank(project: Project) {
  const cleared = dropBlankPlaceholder(project);
  const studio = cleared.script.scriptStudio;
  if (studio?.canvasStarted !== false) return cleared;
  return { ...cleared, script: { ...cleared.script, scriptStudio: { ...studio, canvasStarted: true } }, updatedAt: Date.now() };
 }
 function revealScript() {
  let current = openFromBlank(projectRef.current);
  const studio = current.script.scriptStudio ?? { mode: 'general' as const, section: 'outline', issues: [] as string[] };
  if (!studio.onCanvas) current = { ...current, script: { ...current.script, scriptStudio: { ...studio, onCanvas: true } }, updatedAt: Date.now() };
  if (current !== projectRef.current) commit(current);
 }
 function startCanvas() {
  const next = startedProject();
  if (next !== projectRef.current) commit(next);
 }
 function prepareVideo() {
  setChatOpen(true);
  setMediaStudio('video');
  if (projectRef.current.script.scriptStudio?.mode !== 'general') scriptSettings({ mode: 'general', task: null });
  if (!assistantRef.current.trim()) setAssistant('我想创作一段视频，内容是：');
  setAssistantFocus(value => value + 1);
 }
 function startScript(task: ScriptTask = 'original') {
  revealScript();
  setMediaStudio(null);
  scriptSettings({ mode: 'screenwriter', task });
  openScript();
 }
 function startPicture() {
  setChatOpen(true);
  setMediaStudio('image');
  const prompt = projectRef.current.shots[0]?.prompt.trim();
  if (!assistantRef.current.trim() && prompt) setAssistant(prompt);
  setAssistantFocus(value => value + 1);
 }
 function startAudio() {
  setChatOpen(true);
  setMediaStudio('audio');
  setAssistantFocus(value => value + 1);
 }
 function placeStartNode(kind: 'image' | 'video' | 'audio' | 'script' | 'edit') {
  setMediaStudio(null);
  setChatOpen(false);
  if (kind === 'script') {
   revealScript();
   const id = projectRef.current.script.id;
   setSelectedIds([id]);
   setAuxiliarySelectedId('');
   setDescriptionActive(false);
   setShowComposer(true);
   setComposeTab('prompt');
   const node = currentGraph().find(item => item.id === id);
   if (node) frameAt(node.position, node.width, node.height);
   return;
  }
  if (kind === 'edit') {
   const count = projectRef.current.shots.filter(item => isEditNode({ title: item.title, poster: item.kind === 'poster' })).length + 1;
   addBoard(`智能剪辑节点 ${count}`, '', emptyPictureLayout());
   return;
  }
  addFromMenu(kind);
 }
 function addShot(at?: Point, prompt = '', linkNeighbors = true) {
  const current = openFromBlank(projectRef.current);
  const id = crypto.randomUUID();
  const graphNow = currentGraph();
  const origin = graphNow.find(node => node.id === selectedRef.current.at(-1)) ?? graphNow.find(node => node.kind === 'shot');
  const occupied = current.shots.map((item, index) => graphNow.find(node => node.id === item.id)?.position ?? item.position ?? { x: index * 330, y: 724 });
  const position = at ?? nextShotPosition(origin?.position ?? occupied[0] ?? { x: 24, y: 724 }, occupied, current.ratio);
  const next: Shot = { id, title: String(current.shots.length + 1).padStart(2, '0'), prompt, duration: 5, movement: '固定镜头', image: '', position, messages: [], characters: linkNeighbors && current.characters[0] ? [current.characters[0].id] : [], scenes: linkNeighbors && current.scenes[0] ? [current.scenes[0].id] : [] };
  commit(assignNodeCanvas({ ...current, shots: [...current.shots, next], updatedAt: Date.now() }, id));
  setSelectedIds([id]);
  setComposeTab('agent');
  setDescriptionActive(false);
  setShowComposer(true);
  setComposerFocus(value => value + 1);
  frameAt(position, shotNodeSize(current.ratio).width, currentGraph().find(node => node.id === id)?.height);
  return id;
 }
 function addCard(kind: 'character' | 'scene', at?: Point) {
  const current = openFromBlank(projectRef.current);
  const id = crypto.randomUUID();
  const list = kind === 'character' ? current.characters : current.scenes;
  const occupied = list.map((card, index) => card.position ?? (kind === 'character' ? layoutCharacter(index) : layoutScene(index)));
  const position = at ?? nextCardPosition(kind, occupied);
  const card = { id, title: `${kind === 'character' ? '人物' : '场地'} ${list.length + 1}`, prompt: '', image: '', position, messages: [] };
  const added = kind === 'character' ? { ...current, characters: [...current.characters, card], updatedAt: Date.now() } : { ...current, scenes: [...current.scenes, card], updatedAt: Date.now() };
  commit(assignNodeCanvas(added, id));
  setSelectedIds([id]);
  setComposeTab('agent');
  setDescriptionActive(false);
  setShowComposer(true);
  setComposerFocus(value => value + 1);
  frameAt(position, kind === 'character' ? 168 : 220, currentGraph().find(node => node.id === id)?.height);
  return id;
 }
 function deleteSelection(ids: string[]) {
  if (!ids.length) return;
  const current = projectRef.current;
  const targets = canvasNodeIds(current, ids);
  if (!targets.length) { toast.info(ids.includes(current.script.id) ? '故事还要留着' : '没有可删的节点'); return; }
  const next = removeNodes(current, targets);
  if (next === current) { toast.info('没有可删的节点'); return; }
  commit(next);
  const keep = selectedRef.current.filter(id => findNode(next, id));
  const fallback = next.shots.find(shot => !hiddenBlankShot(next, shot))?.id ?? next.script.id;
  const nextIds = keep.length ? keep : [fallback];
  setSelectedIds(nextIds);
  if (!keep.length) {
   const node = collectGraph(next).find(item => item.id === nextIds[0]);
   if (node) frameAt(node.position, node.width, node.height);
  }
  if (targets.length > 1) toast.success(`已删除 ${targets.length} 个节点`);
  traceCanvas('node.delete', targets[0], step => {
   step.decide({ count: targets.length });
   step.accept({ count: targets.length });
   step.command({ command: 'board.delete' });
  });
 }
 function duplicateSelection(ids: string[]) {
  if (!ids.length) { toast.info('先点中要复制的节点'); return; }
  const { project: next, created } = duplicateNodes(projectRef.current, ids);
  if (!created.length) { toast.info('故事只需一份'); return; }
  commit(next);
  setSelectedIds(created);
  setShowComposer(true);
  const node = collectGraph(next).find(item => item.id === created[0]);
  if (node) frameAt(node.position, node.width, node.height);
 }
 function idsFor(id: string) {
  return liveIds.includes(id) && liveIds.length > 1 ? liveIds : [id];
 }
 function removeNode(id: string) {
  deleteSelection(idsFor(id));
 }
 function duplicateNode(id: string) {
  duplicateSelection(idsFor(id));
 }
 function copySelection(ids: string[]) {
  const captured = captureNodeClipboard(projectRef.current, ids);
  if (!captured) { toast.info(ids.includes(projectRef.current.script.id) ? '故事只需一份' : '先点中要复制的节点'); return; }
  nodeClipboardRef.current = captured;
  clipboardOnSystemRef.current = false;
  setClipboardReady(true);
  const copied = captured;
  const successMsg = captured.items.length > 1 ? `已复制 ${captured.items.length} 个节点` : '已复制节点';
  // A23-N06: success toast waits for clipboard write ack — never fire-and-forget.
  const write = navigator.clipboard?.writeText(NODE_CLIPBOARD_MARKER);
  traceCanvas('node.copy', captured.items[0].sourceId, step => {
   step.decide({ count: captured.items.length });
   step.accept({ count: captured.items.length });
  });
  if (!write) {
   clipboardOnSystemRef.current = false;
   if (!gateCopySuccess({ hasWriteApi: false, claimSuccess: true }).allow) {
    toast.error(COPY_UNAVAILABLE_NOTE);
   }
   return;
  }
  void write.then(() => {
   if (nodeClipboardRef.current === copied) clipboardOnSystemRef.current = true;
   if (gateCopySuccess({ writeState: 'acked' }).allow) toast.success(successMsg);
  }, () => {
   if (nodeClipboardRef.current === copied) clipboardOnSystemRef.current = false;
   if (!gateCopySuccess({ writeState: 'failed', claimSuccess: true }).allow) {
    toast.error(COPY_FAILED_NOTE);
   }
  });
 }
 function pasteClipboard() {
  const now = Date.now();
  if (now - lastNodePasteAt.current < 80) return;
  const current = nodeClipboardRef.current;
  if (!current?.items.length) { toast.info('还没有复制节点'); return; }
  const { project: next, created, clipboard } = pasteNodeClipboard(projectRef.current, current);
  if (!created.length) { toast.info('没有可粘贴的节点'); return; }
  lastNodePasteAt.current = now;
  nodeClipboardRef.current = clipboard;
  commit(next);
  setSelectedIds(created);
  setAuxiliarySelectedId('');
  setDescriptionActive(false);
  setShowComposer(true);
  const node = collectGraph(next).find(item => item.id === created[0]);
  if (node) frameAt(node.position, node.width, node.height);
  traceCanvas('node.paste', created[0], step => {
   step.decide({ count: created.length });
   step.accept({ count: created.length });
   step.command({ command: 'board.paste' });
  });
  toast.success(created.length > 1 ? `已粘贴 ${created.length} 个节点` : '已粘贴节点');
 }
 copySelectionRef.current = copySelection;
 pasteClipboardRef.current = pasteClipboard;
 function openDescription(id: string) {
  const node = findNode(projectRef.current, id);
  if (!node) return;
  if (node.kind === 'script') { openScript(); return; }
  const writing = projectRef.current.shots.find(item => item.id === id);
  if (isTextNode({ title: writing?.title, poster: writing?.kind === 'poster' })) { focusNodeComposer(id); return; }
  startCanvas();
  setWorkspaceView('workflow');
  setAuxiliarySelectedId('');
  setSelectedIds([id]);
  setComposeTab('prompt');
  setDescriptionActive(true);
  setShowComposer(true);
  setComposerFocus(value => value + 1);
 }
 /**
  * Double-click and Enter open the same thing for every card: the document for
  * the script, the poster editor for a picture, the description for the rest.
  * A card that only selected on double-click looked broken next to the others.
  */
 function openNodeEditor(id: string, poster: boolean) {
  const shot = projectRef.current.shots.find(item => item.id === id);
  if (isAudioNode({ title: shot?.title, poster: shot?.kind === 'poster' })) { focusNodeComposer(id); return; }
  if (isEditNode({ title: shot?.title, poster: shot?.kind === 'poster' })) { focusNodeComposer(id); return; }
  if (findNode(projectRef.current, id)?.kind === 'script') { setSelectedIds([id]); openScript(); return; }
  const writing = projectRef.current.shots.find(item => item.id === id);
  if (isTextNode({ title: writing?.title, poster: writing?.kind === 'poster' })) { focusNodeComposer(id); return; }
  if (poster) { setSelectedIds([id]); setPosterEditId(id); return; }
  openDescription(id);
 }
 function openScript() {
  startCanvas();
  if (!scriptOpenRef.current) scriptReturn.current = { projectId: projectRef.current.id, view: workspaceViewRef.current, selectedIds: [...selectedRef.current], auxiliaryId: auxiliarySelectedRef.current };
  setAuxiliarySelectedId('');
  setSelectedIds([projectRef.current.script.id]);
  scriptOpenRef.current = true;
  setScriptOpen(true);
 }
 function openPreparation(announce = false) {
  const current = projectRef.current;
  const section = current.script.scriptStudio?.section ?? 'outline';
  try {
   extractScriptSection(current.script.prompt ?? '', section);
  } catch (error) {
   toast.info(error instanceof Error && error.message ? error.message : '当前章节还没有正文，请先在剧本里写好这一章。');
   openScript();
   return;
  }
  startCanvas();
  setPreparationOpen(true);
  if (announce) toast.info('先按当前章节做制作准备。人物、场景和道具要核对后才建立，这一步不出图。');
 }
 function closeScript() {
  scriptOpenRef.current = false;
  setScriptOpen(false);
  const origin = scriptReturn.current;
  scriptReturn.current = null;
  if (!origin || origin.projectId !== projectRef.current.id) return;
  const ids = origin.selectedIds.filter(id => findNode(projectRef.current, id));
  if (ids.length || origin.auxiliaryId) setSelectedIds(ids);
  setAuxiliarySelectedId(origin.auxiliaryId);
  setWorkspaceView(origin.view);
 }
 async function applyPreparedShots(changes: { id: string; prompt: string; characters?: string[]; scenes?: string[]; expectedPromptHash?: string }[]) {
  await onSave?.();
  const current = projectRef.current;
  const ids = new Set<string>();
  const characters = new Set(current.characters.map(card => card.id));
  const scenes = new Set(current.scenes.map(card => card.id));
  for (const change of changes) {
   const shot = current.shots.find(card => card.id === change.id && card.kind !== 'poster');
   if (!shot || ids.has(change.id) || !change.prompt.trim() || change.prompt.length > 24000 || change.characters?.some(id => !characters.has(id)) || change.scenes?.some(id => !scenes.has(id))) throw new Error('准备方案的目标或引用已改变，请重新核对。');
   if (change.expectedPromptHash && await workspaceContextHash(shot.prompt) !== change.expectedPromptHash) throw new Error('分镜描述已改变，准备方案没有覆盖新稿。');
   ids.add(change.id);
  }
  if (!changes.length) return;
  if (projectRef.current !== current) throw new Error('相关内容正在更新，请重新核对准备方案。');
  const byId = new Map(changes.map(change => [change.id, change]));
  commit({ ...current, shots: current.shots.map(shot => {
   const change = byId.get(shot.id);
   return change ? { ...shot, prompt: change.prompt, ...(change.characters ? { characters: [...new Set(change.characters)] } : {}), ...(change.scenes ? { scenes: [...new Set(change.scenes)] } : {}) } : shot;
  }), updatedAt: Date.now() });
  await onSave?.();
  await onRefresh?.();
 }
 function scriptSettings(change: { mode?: CreativeMode; section?: string; issues?: string[]; task?: ScriptTask | null }) {
  const current = projectRef.current;
  if (scriptTask.current && (change.mode !== undefined && change.mode !== (current.script.scriptStudio?.mode ?? 'screenwriter') || change.section !== undefined && change.section !== (current.script.scriptStudio?.section ?? 'outline'))) cancelScript();
  const { task, ...rest } = change;
  const studio = { mode: 'screenwriter' as CreativeMode, section: 'outline', issues: [] as string[], ...current.script.scriptStudio, ...rest };
  if ((rest.mode && rest.mode !== 'screenwriter') || task === null) delete studio.task;
  else if (task) studio.task = task;
  publish({ ...current, script: { ...current.script, scriptStudio: studio }, updatedAt: Date.now() });
 }
 function cancelScript() {
  scriptTask.current?.abort();
  scriptTask.current = null;
  setScriptBusy(false);
  setScriptError('已停止等待，这次结果不会写入正文');
  setJob(projectRef.current.script.id);
 }
 function setterScope() {
  if (!verifiedCacheScope || !branchId) throw new ScriptSetterProtocolError('当前账号、工程和方案尚未核对，请先保存再试。');
  return { projectId: projectRef.current.id, branchId, scriptEntityId: projectRef.current.script.id };
 }
 async function previewScriptSetterForNode(selection: ScriptSetterSelectionV2) {
  const scope = setterScope(), cache = verifiedCacheScope!, sessionGeneration = getSessionScope().generation;
  const original = scriptContextFingerprint(projectRef.current);
  const requireCurrent = () => { if (lifetimeSignal?.aborted || !conversationScopeCurrent() || getSessionScope().generation !== sessionGeneration || !batchScopeRef.current || cacheScopeKey(batchScopeRef.current) !== cacheScopeKey(cache) || projectRef.current.id !== scope.projectId || projectRef.current.script.id !== scope.scriptEntityId || scriptContextFingerprint(projectRef.current) !== original) throw new ScriptSetterProtocolError('内容或账号已变化，请按当前稿重新核对设定。'); };
  await onEnsureCard?.(scope.scriptEntityId);
  requireCurrent();
  if (onSaveCreationBasis) await onSaveCreationBasis();
  else await onSave?.();
  requireCurrent();
  return previewScriptSetter(scope, selection);
 }
 function syncScriptSetterFocus(runId?: string) {
  const scriptId = projectRef.current.script.id;
  setSelectedIds([scriptId]);
  setAuxiliarySelectedId('');
  setDescriptionActive(false);
  setChatOpen(true);
  setAssistantFocus(value => value + 1);
  if (runId) setFocusRunRequest({ id: crypto.randomUUID(), runId, view: 'nodes' });
 }
 async function submitScriptSetterForNode(selection: ScriptSetterSelectionV2, preview: ScriptSetterPreview): Promise<{ accepted: boolean; runId?: string; error?: string }> {
  let journal: ScriptSetterSubmissionJournal | undefined;
  try {
   const scope = setterScope(), cache = verifiedCacheScope!, sessionGeneration = getSessionScope().generation;
   const original = scriptContextFingerprint(projectRef.current);
   const current = () => !lifetimeSignal?.aborted && conversationScopeCurrent() && getSessionScope().generation === sessionGeneration && !!batchScopeRef.current && cacheScopeKey(batchScopeRef.current) === cacheScopeKey(cache) && projectRef.current.id === scope.projectId && projectRef.current.script.id === scope.scriptEntityId && scriptContextFingerprint(projectRef.current) === original;
   const requireCurrent = () => { if (!current()) throw new ScriptSetterProtocolError('原稿、账号或工程已变化，请按当前稿重新核对设定。'); };
   if (scriptSetterSemanticKey(selection) !== scriptSetterSemanticKey(preview.selection)) throw new ScriptSetterProtocolError('设定已修改，请重新预览后确认。');
   const selectionDigest = await scriptSetterTextDigest(scriptSetterSemanticKey(selection));
   journal = new ScriptSetterSubmissionJournal(cache, scope);
   const activeJournal = journal;
   return await activeJournal.withLock(async () => {
    requireCurrent();
    let record = activeJournal.read();
    const unresolved = record && record.state !== 'resolved' && record.state !== 'refused';
    if (record && unresolved && record.runId) {
     const originalRun = await getRun(record.runId).catch(() => { throw new ScriptSetterProtocolError('原任务暂不可读取，已保留原编号和输入；请继续查询原任务，没有再次生成。'); }); requireCurrent();
     const bound = originalRun.scriptSetter?.briefRef;
     if (originalRun.id !== record.runId || originalRun.scope.projectId !== scope.projectId || originalRun.scope.branchId !== scope.branchId || originalRun.scope.objectIds?.length !== 1 || originalRun.scope.objectIds[0] !== scope.scriptEntityId || !bound || bound.id !== record.briefRef?.id || bound.revision !== record.briefRef?.revision || bound.digest !== record.briefRef?.digest) throw new ScriptSetterProtocolError();
     if (selectionDigest !== record.selectionDigest || preview.digest !== record.previewDigest) {
      const application = new ScriptSetterApplicationJournal(cache, scope, record.runId, { assertCurrent: requireCurrent });
      const applicationState = application.read()?.state;
      if (applicationState === 'pending' && record.briefRef) await application.apply(record.briefRef);
      if (applicationState === 'retryable_refusal') return { accepted: false, runId: record.runId, error: '原结果尚未写回，请先核对原写作结果，再确认新的设定；没有再次生成。' };
      if (['succeeded', 'failed', 'cancelled'].includes(originalRun.state) && !/UNKNOWN|RECONCILE/.test(originalRun.reason ?? '')) activeJournal.patch(record, { state: 'resolved' });
      return { accepted: false, runId: record.runId, error: '已查询原生成任务，请先核对原结果，再明确确认新的设定。没有再次生成。' };
     }
    } else if (record && unresolved && record.state === 'saving') {
     const receipt = await readScriptSetterOperation(scope, record.commandId); requireCurrent();
     if (receipt.commandId !== record.commandId || record.expectedId && receipt.id !== record.expectedId || receipt.revision !== record.expectedRevision + 1 || receipt.digest !== record.previewDigest || receipt.actorId !== cache.actorId || await scriptSetterTextDigest(scriptSetterSemanticKey(receipt.selection)) !== record.selectionDigest) throw new ScriptSetterProtocolError();
     record = activeJournal.patch(record, { state: 'ready', briefRef: { id: receipt.id, revision: receipt.revision, digest: receipt.digest } });
     if (!record) throw new ScriptSetterProtocolError();
    }
    if (record && record.state !== 'resolved' && record.state !== 'refused' && record.selectionDigest !== selectionDigest) return { accepted: false, error: '原设定保存结果已核对，输入仍保留。请重新预览并确认这份新设定。' };
    if (!record || record.state === 'resolved' || record.state === 'refused') {
     const previous = await readScriptSetterBrief(scope); requireCurrent();
     record = activeJournal.write({ schemaVersion: 1, scopeKey: activeJournal.scopeKey, commandId: crypto.randomUUID(), selectionDigest, previewDigest: preview.digest, expectedRevision: previous?.revision ?? 0, ...(previous ? { expectedId: previous.id } : {}), state: 'saving', updatedAt: Date.now() });
     try {
      const receipt = await saveScriptSetterBrief(scope, { commandId: record.commandId, expectedRevision: record.expectedRevision, selection, previewDigest: preview.digest, expectedId: previous?.id, actorId: cache.actorId, assertCurrent: requireCurrent }); requireCurrent();
      record = activeJournal.patch(record, { state: 'ready', briefRef: { id: receipt.id, revision: receipt.revision, digest: receipt.digest } });
     } catch (error) {
      if (record && isScriptSetterDefiniteRejection(error)) activeJournal.patch(record, { state: 'refused' });
      throw error;
     }
    }
    if (!record?.briefRef) throw new ScriptSetterProtocolError();
    const submitted = { ...record, briefRef: record.briefRef };
    const instruction = '按已经确认的剧本设定，写一场可拍摄的分镜脚本。';
    let resolveStarted!: (result: { accepted: boolean; runId?: string; error?: string }) => void;
    let started = false;
    const startedPromise = new Promise<{ accepted: boolean; runId?: string; error?: string }>(resolve => { resolveStarted = resolve; });
    const resumed: TextTaskRecord | undefined = submitted.runId && submitted.sourceHash ? { runId: submitted.runId, projectId: scope.projectId, cardId: scope.scriptEntityId, kind: 'script', instruction, mode: 'general', section: projectRef.current.script.scriptStudio?.section ?? 'outline', sourceHash: submitted.sourceHash, createdAt: submitted.updatedAt, state: 'queued' } : undefined;
    const execution = sendScriptInstruction(instruction, 'general', resumed, false, {
     briefRef: submitted.briefRef,
     onPrepared: (runId, sourceHash) => { requireCurrent(); if (!activeJournal.patch(submitted, { runId, sourceHash, state: 'submitting' })) throw new ScriptSetterProtocolError(); },
     onStarted: runId => {
      started = true;
      try { activeJournal.patch(submitted, { runId, state: 'accepted' }); syncScriptSetterFocus(runId); }
      finally { resolveStarted({ accepted: true, runId }); }
     },
     onRejected: (_id, error) => { if (error?.status !== 409 || error.code.startsWith('SCRIPT_SETTER_')) activeJournal.patch(submitted, { state: 'refused' }); },
    });
    void execution.then(async outcome => {
     if (!started) resolveStarted(outcome ?? { accepted: false, error: '这次生成尚未受理，设定与原请求记录仍保留。请查看文字创作记录。' });
     // Completion is outside the submission lock. An old callback can only
     // retire its own original marker and can never clear a successor's record.
     try {
      const latest = activeJournal.read();
      if (!latest?.runId || latest.commandId !== submitted.commandId) return;
      const applicationState = new ScriptSetterApplicationJournal(cache, scope, latest.runId).read()?.state;
      if (applicationState === 'pending' || applicationState === 'retryable_refusal') return;
      const run = await getRun(latest.runId);
      if (['succeeded', 'failed', 'cancelled'].includes(run.state) && !/UNKNOWN|RECONCILE/.test(run.reason ?? '')) await activeJournal.withLock(async () => { activeJournal.patch(latest, { state: 'resolved' }); });
     } catch { /* Keep the original marker for read-only recovery. */ }
    }).catch(error => { if (!started) resolveStarted({ accepted: false, error: scriptSetterErrorMessage(error) }); });
    return startedPromise;
   });
  } catch (error) { return { accepted: false, error: scriptSetterErrorMessage(error) }; }
 }
 function pendingScriptSetterRun() {
  try {
   if (!verifiedCacheScope || !branchId) return undefined;
   const record = new ScriptSetterSubmissionJournal(verifiedCacheScope, setterScope()).read();
   return record && record.state !== 'resolved' && record.state !== 'refused' ? record.runId : undefined;
  } catch { return undefined; }
 }
 async function recoverScriptSetterForNode(runId: string): Promise<{ accepted: boolean; runId?: string; error?: string }> {
  try {
   const scope = setterScope(), cache = verifiedCacheScope!, generation = getSessionScope().generation;
   const current = () => !lifetimeSignal?.aborted && conversationScopeCurrent() && getSessionScope().generation === generation && !!batchScopeRef.current && cacheScopeKey(batchScopeRef.current) === cacheScopeKey(cache) && projectRef.current.id === scope.projectId && projectRef.current.script.id === scope.scriptEntityId;
   const journal = new ScriptSetterSubmissionJournal(cache, scope);
   return await journal.withLock(async () => {
    const record = journal.read();
    if (!record?.runId || record.runId !== runId || !record.briefRef) throw new ScriptSetterProtocolError('原任务编号无法核对，请从文字创作记录读取；没有创建新任务。');
    const run = await getRun(runId).catch(() => { throw new ScriptSetterProtocolError('原任务暂不可读取，原编号仍保留；没有再次生成。'); });
    const ref = run.scriptSetter?.briefRef;
    if (!current() || run.id !== runId || run.scope.projectId !== scope.projectId || run.scope.branchId !== scope.branchId || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== scope.scriptEntityId || ref?.id !== record.briefRef.id || ref.revision !== record.briefRef.revision || ref.digest !== record.briefRef.digest) throw new ScriptSetterProtocolError();
    if (run.state !== 'succeeded') {
     if (['failed', 'cancelled'].includes(run.state) && !/UNKNOWN|RECONCILE/.test(run.reason ?? '')) journal.patch(record, { state: 'resolved' });
     return { accepted: true, runId };
    }
    const context = originalNodeRunContext(run, 'script');
    if (!context || !record.sourceHash) throw new ScriptSetterProtocolError('当前稿已变化，原结果仍在文字创作记录中，没有覆盖当前稿。');
    const original = scriptContextFingerprint(conversationContext(projectRef.current, scope.scriptEntityId, context));
    const assertApplicationCurrent = () => {
     if (!current() || original !== scriptContextFingerprint(conversationContext(projectRef.current, scope.scriptEntityId, context))) throw new ScriptSetterProtocolError('原稿、账号或工程已变化，原结果仍保留；没有覆盖当前稿。');
    };
    if (record.sourceHash !== await workspaceContextHash(original)) throw new ScriptSetterProtocolError('当前稿已变化，原结果仍在文字创作记录中，没有覆盖当前稿。');
    assertApplicationCurrent();
    await new ScriptSetterApplicationJournal(cache, scope, runId, { assertCurrent: assertApplicationCurrent }).apply(record.briefRef);
    assertApplicationCurrent();
    await onRefresh?.();
    journal.patch(record, { state: 'resolved' });
    syncScriptSetterFocus(runId);
    return { accepted: true, runId };
   });
  } catch (error) { return { accepted: false, runId, error: scriptSetterErrorMessage(error) }; }
 }
 async function sendScriptInstruction(instruction: string, requestedMode?: CreativeMode, resumedTask?: TextTaskRecord, ignoreShotChanges = false, setter?: { briefRef: ScriptSetterBriefRef; onPrepared: (id: string, sourceHash: string) => void; onStarted: (id: string) => void; onRejected: (id: string, error?: OrafoApiError) => void }): Promise<{ accepted: boolean; runId?: string; error?: string } | undefined> {
  if (!instruction.trim() || scriptTask.current || lifetimeSignal?.aborted) return;
  if (selectedLegacy && !resumedTask) { setScriptError('请先保存并读取旧版记录，再继续这段对话。'); return; }
  const current = projectRef.current;
  const sentScriptDraft = scriptDraftStore.current;
  const sentCanvasDraft = assistantDraftStores.current.get(current.script.id);
  if (!resumedTask && textTaskHistory.list(current.id).some(task => task.cardId === current.script.id && isTextTaskActive(task))) { toast.info('这个节点已有文字任务，请先在文字创作记录核对状态'); return; }
  const controller = new AbortController();
  const releaseLifetime = bindWorkbenchLifetime(controller,lifetimeSignal);
  scriptTask.current = controller;
  setScriptBusy(true);
  setScriptError('');
  setJob(current.script.id, { status: 'running', instruction, action: 'node' });
  let original = '';
  let binding: NodeConversationBinding | undefined;
  let contextMessages: { role: 'user' | 'agent'; text: string }[] = [];
  let originalContext: { role: 'user' | 'agent'; text: string }[] | null = null;
  const mode = requestedMode ?? current.script.scriptStudio?.mode ?? 'screenwriter';
  const section = current.script.scriptStudio?.section ?? 'outline';
  let runId = resumedTask?.runId;
  let scriptSubmission: LocalDraftSubmission | undefined, canvasSubmission: LocalDraftSubmission | undefined;
  const acknowledgeDraft = () => {
   if (resumedTask) return;
   if (scriptSubmission) sentScriptDraft?.clearAccepted(scriptSubmission); if (canvasSubmission) sentCanvasDraft?.clearAccepted(canvasSubmission);
   const currentScript = scriptDraftStore.current, currentCanvas = assistantDraftStores.current.get(current.script.id);
   if (scriptSubmission && currentScript && sentScriptDraft && currentScript.scope.namespace === sentScriptDraft.scope.namespace && currentScript.scope.threadId === binding?.threadId) currentScript.clearAccepted(scriptSubmission);
   if (canvasSubmission && currentCanvas && sentCanvasDraft && currentCanvas.scope.namespace === sentCanvasDraft.scope.namespace && currentCanvas.scope.threadId === binding?.threadId) currentCanvas.clearAccepted(canvasSubmission);
  };
  try {
   if (!resumedTask && !setter) {
    scriptSubmission = sentScriptDraft?.captureSubmission(instruction);
    if (sentCanvasDraft && (!sentScriptDraft || conversationDraftScopeKey(sentCanvasDraft.scope) !== conversationDraftScopeKey(sentScriptDraft.scope))) canvasSubmission = sentCanvasDraft.captureSubmission(instruction);
   }
   await onEnsureCard?.(current.script.id);
   if (controller.signal.aborted || !conversationScopeCurrent()) return;
   if (!resumedTask) binding = await nodeHistory.client.prepare(current.script.id);
   else {
    const originalRun = await getRun(resumedTask.runId);
    originalContext = originalNodeRunContext(originalRun, 'script');
    const thread = (originalRun as typeof originalRun & { nodeConversation?: { threadId: string } }).nodeConversation;
    if (thread) { if (!originalContext || !await nodeHistory.client.open(thread.threadId, current.script.id)) throw new Error('history'); binding = { threadId: thread.threadId, baseHead: nodeHistory.client.getSnapshot().detail!.conversation.headOrder }; }
   }
   contextMessages = originalContext ?? nodeConversationContext(nodeHistory.client.getSnapshot().detail);
   const contextual = conversationContext(current, current.script.id, contextMessages);
   original = scriptContextFingerprint(contextual, !ignoreShotChanges);
   const sourceHash = await workspaceContextHash(original);
   if (controller.signal.aborted) return;
   if (resumedTask && sourceHash !== resumedTask.sourceHash) { setScriptError('相关内容已修改，原回复保留在文字创作记录中'); setJob(current.script.id); return; }
   const result = await requestScriptReply({ project: contextual, branchId, nodeConversation: binding, stillCurrent: () => !lifetimeSignal?.aborted && conversationScopeCurrent() && (!binding || nodeHistory.client.isActiveThread(binding.threadId, current.script.id)), instruction, mode, section, ...(setter ? { scriptSetter: { schemaVersion: 2 as const, briefRef: setter.briefRef } } : { task: current.script.scriptStudio?.task }), signal: controller.signal, resumeId: resumedTask?.runId, onRunPrepared: id => {
    runId = id;
    if (scriptSubmission) scriptDraftStore.current?.assertSubmissionSources(scriptSubmission);
    if (canvasSubmission) assistantDraftStores.current.get(current.script.id)?.assertSubmissionSources(canvasSubmission);
    if (binding) nodeHistory.client.noteRun(binding.threadId, id);
    if (!binding) textTaskHistory.put({ runId: id, projectId: current.id, cardId: current.script.id, kind: 'script', instruction, mode, section, sourceHash, createdAt: Date.now(), state: 'submitting' });
    setter?.onPrepared(id, sourceHash);
   }, onRunRejected: (id, error) => { textTaskHistory.update(id, { state: 'failed' }); nodeHistory.client.rejectRun(id); setter?.onRejected(id, error); }, onRunStarted: id => {
    runId = id;
    acknowledgeDraft();
    if (!binding) textTaskHistory.put({ runId: id, projectId: current.id, cardId: current.script.id, kind: 'script', instruction, mode, section, sourceHash, createdAt: Date.now(), state: 'queued' });
    setter?.onStarted(id);
   } });
   if (result.notice) {
    if (!binding) throw new Error('notice binding');
    await nodeHistory.client.saveNotice(binding, { id: crypto.randomUUID(), instruction, creativeMode: mode, section, ...(current.script.scriptStudio?.task ? { task: current.script.scriptStudio.task } : {}), notice: result.notice });
    acknowledgeDraft();
   } else if (binding) await nodeHistory.client.refresh().catch(() => undefined);
   if (runId) textTaskHistory.update(runId, { state: 'succeeded', reply: result.reply });
   if (controller.signal.aborted || scriptTask.current !== controller || !conversationScopeCurrent() || binding && !nodeHistory.client.isActiveThread(binding.threadId, current.script.id)) return;
   const latest = projectRef.current;
   if (latest.id !== current.id || latest.script.id !== current.script.id || original !== scriptContextFingerprint(conversationContext(latest, current.script.id, contextMessages), !ignoreShotChanges)) {
    setScriptError('正文已修改，这次结果没有写入，请按新稿继续对话');
    setJob(current.script.id);
    return;
   }
   if (result.scriptSetterRef && branchId) {
    const formal = await readScriptSetterBrief({ projectId: current.id, branchId, scriptEntityId: current.script.id });
    if (formal?.id !== result.scriptSetterRef.id || formal.revision !== result.scriptSetterRef.revision || formal.digest !== result.scriptSetterRef.digest || controller.signal.aborted || !conversationScopeCurrent() || original !== scriptContextFingerprint(conversationContext(projectRef.current, current.script.id, contextMessages), !ignoreShotChanges)) {
     setScriptError('设定或正文已在别处变化，原生成结果保留在文字创作记录中，没有覆盖当前稿。'); setJob(current.script.id); return { accepted: true, runId };
    }
    if (result.document != null && result.issues.length === 0 && runId) {
     const cache = batchScopeRef.current;
     if (!cache) throw new ScriptSetterProtocolError('当前账号尚未核对，原结果保留在任务中，没有覆盖正文。');
     const assertApplicationCurrent = () => {
      if (controller.signal.aborted || scriptTask.current !== controller || !conversationScopeCurrent() || projectRef.current.id !== current.id || projectRef.current.script.id !== current.script.id || binding && !nodeHistory.client.isActiveThread(binding.threadId, current.script.id) || original !== scriptContextFingerprint(conversationContext(projectRef.current, current.script.id, contextMessages), !ignoreShotChanges)) throw new ScriptSetterProtocolError('原稿、账号或工程已变化，结果仍保留；没有覆盖当前稿。');
     };
     await new ScriptSetterApplicationJournal(cache, { projectId: current.id, branchId, scriptEntityId: current.script.id }, runId, { assertCurrent: assertApplicationCurrent }).apply(result.scriptSetterRef);
     assertApplicationCurrent();
     await onRefresh?.();
     if (!controller.signal.aborted && conversationScopeCurrent() && projectRef.current.id === current.id) {
      setJob(current.script.id);
      syncScriptSetterFocus(runId);
     }
     return { accepted: true, runId };
    }
   }
   commit({ ...projectRef.current, script: {
    ...latest.script,
    prompt: result.document != null && result.issues.length === 0 ? result.document : latest.script.prompt,
    messages: latest.script.messages,
    scriptStudio: { mode, section, ...latest.script.scriptStudio, issues: result.issues },
   }, updatedAt: Date.now() });
   if (binding && conversationScopeCurrent()) cachedConversationThreads.current.set(current.script.id, binding.threadId);
   setJob(current.script.id);
   return { accepted: !!runId, ...(runId ? { runId } : {}) };
  } catch (error) {
   if (controller.signal.aborted || scriptTask.current !== controller || !conversationScopeCurrent()) {
    if (conversationScopeCurrent() && error instanceof Error && error.name === 'ScriptAssistantError' && error.message === '取消没有发出，可以再试一次') setScriptError(error.message);
    return;
   }
   // Only our assistant's fixed messages are suitable for the interface.
   const message = error instanceof ScriptSetterProtocolError || setter && error instanceof OrafoApiError ? scriptSetterErrorMessage(error) : error instanceof Error && error.name === 'ScriptAssistantError' ? error.message : '创作没有完成，可以再试一次';
   setScriptError(message);
   setJob(current.script.id, { status: 'failed', message, instruction, action: 'node' });
   return { accepted: false, ...(runId ? { runId } : {}), error: message };
  } finally {
   releaseLifetime();
   if (scriptTask.current === controller) { scriptTask.current = null; setScriptBusy(false); }
   void textTaskHistory.refresh(current.id);
   if (binding && conversationScopeCurrent() && nodeHistory.client.isActiveThread(binding.threadId, current.script.id)) void nodeHistory.client.refresh().catch(() => undefined);
  }
 }
 async function runAi(id: string, instruction: string, action: AiAction, resumedTask?: TextTaskRecord) {
  if(lifetimeSignal?.aborted)return;
  const current = projectRef.current;
  const sentDraft = assistantDraftStores.current.get(id);
  const node = findNode(current, id);
  if (!node || !instruction.trim()) return;
  if (selectedLegacy && !resumedTask) { toast.info('请先保存并读取旧版记录，再继续这段对话。'); return; }
  if (node.kind === 'script') { await sendScriptInstruction(instruction, resumedTask?.mode ?? current.script.scriptStudio?.mode ?? 'general', resumedTask); return; }
  if (!resumedTask && textTaskHistory.list(current.id).some(task => task.cardId === id && isTextTaskActive(task))) { toast.info('这个节点已有文字任务，请先在文字创作记录核对状态'); return; }
  let binding: NodeConversationBinding | undefined;
  let submission: LocalDraftSubmission | undefined;
  let originalContext: { role: 'user' | 'agent'; text: string }[] | null = null;
  try {
   if (!resumedTask) submission = sentDraft?.captureSubmission(instruction);
   await onEnsureCard?.(id);
   if(lifetimeSignal?.aborted)return;
   if (!resumedTask) binding = await nodeHistory.client.prepare(id);
   else {
    const original = await getRun(resumedTask.runId);
    originalContext = originalNodeRunContext(original, 'node');
    const thread = (original as typeof original & { nodeConversation?: { threadId: string } }).nodeConversation;
    if (thread) { if (!originalContext || !await nodeHistory.client.open(thread.threadId, id)) throw new Error('history'); binding = { threadId: thread.threadId, baseHead: nodeHistory.client.getSnapshot().detail!.conversation.headOrder }; }
   }
  } catch { toast.error('原对话尚未核实，请重新读取后发送。'); return; }
  if (!conversationScopeCurrent() || lifetimeSignal?.aborted) return;
  const contextMessages = originalContext ?? nodeConversationContext(nodeHistory.client.getSnapshot().detail);
  const context = conversationContext(current, id, contextMessages);
  const task = { requestId: crypto.randomUUID(), projectId: current.id, nodeId: id, instruction, action, fingerprint: canvasAssistantFingerprint(context, id), controller: new AbortController() };
  const releaseLifetime=bindWorkbenchLifetime(task.controller,lifetimeSignal,()=>tasks.current.finish(task));
  if(task.controller.signal.aborted){releaseLifetime();return}
  if (!tasks.current.begin(task)) { releaseLifetime();toast.info('请等待当前生成完成，或先取消生成'); return; }
  if (binding) frozenConversationMessages.current.set(id, { threadId: binding.threadId, messages: contextMessages });
  setJob(id, { status: 'running', instruction, action });
  setCanvasToolProgress(previous => ({ ...previous, [`${current.id}:${id}`]: { calls: [], completedSteps: 0, visionAvailable: false } }));
  let runId = resumedTask?.runId;
  let receivedActions: CanvasAgentAction[] = [];
  setCanvasAgentDetails(previous => ({ ...previous, [`${current.id}:${id}`]: { actions: [], observations: [] } }));
  try {
   if (!resumedTask) {
    await onEnsureCard?.(id);
    const saved = await onSave?.();
    if (!conversationScopeCurrent() || !tasks.current.isCurrent(task) || binding && !nodeHistory.client.isActiveThread(binding.threadId, id)) return;
    const latest = projectRef.current;
    if (latest.id !== current.id || canvasAssistantFingerprint(conversationContext(latest, id, contextMessages), id) !== task.fingerprint || saved && canvasAssistantFingerprint(conversationContext(saved, id, contextMessages), id) !== task.fingerprint) {
     cancelJob(id, '相关内容在保存时变化，请核对后重新发送'); return;
    }
   }
   const sourceHash = await workspaceContextHash(task.fingerprint);
   if (!tasks.current.isCurrent(task)) return;
   if (resumedTask && sourceHash !== resumedTask.sourceHash) { setJob(id, { status: 'failed', instruction, action, message: '相关内容已修改，原回复保留在文字创作记录中' }); return; }
   const mode = resumedTask?.mode ?? current.script.scriptStudio?.mode ?? 'general';
   const result = await requestCanvasReply({ project: context, branchId, nodeConversation: binding, stillCurrent: () => !lifetimeSignal?.aborted && conversationScopeCurrent() && (!binding || nodeHistory.client.isActiveThread(binding.threadId, id)), cardId: id, instruction, mode, task: mode === 'screenwriter' ? current.script.scriptStudio?.task : undefined, signal: task.controller.signal, resumeId: resumedTask?.runId, onToolProgress: progress => {
    if (conversationScopeCurrent() && tasks.current.isCurrent(task)) setCanvasToolProgress(previous => ({ ...previous, [`${current.id}:${id}`]: progress }));
   }, onActionProposals: actions => {
    receivedActions = actions;
    if (conversationScopeCurrent() && tasks.current.isCurrent(task)) setCanvasAgentDetails(previous => ({ ...previous, [`${current.id}:${id}`]: { actions, observations: previous[`${current.id}:${id}`]?.observations ?? [] } }));
   }, onMediaObservations: observations => {
    if (conversationScopeCurrent() && tasks.current.isCurrent(task)) setCanvasAgentDetails(previous => ({ ...previous, [`${current.id}:${id}`]: { actions: previous[`${current.id}:${id}`]?.actions ?? [], observations } }));
   }, onRunPrepared: run => {
    runId = run;
    if (submission) assistantDraftStores.current.get(id)?.assertSubmissionSources(submission);
    if (binding) nodeHistory.client.noteRun(binding.threadId, run);
    if (!binding) textTaskHistory.put({ runId: run, projectId: current.id, cardId: id, kind: 'node', instruction, mode, sourceHash, createdAt: Date.now(), state: 'submitting' });
   }, onRunRejected: run => { textTaskHistory.update(run, { state: 'failed' }); nodeHistory.client.rejectRun(run); }, onRunStarted: run => {
    runId = run;
    if (!resumedTask) {
     if (submission) sentDraft?.clearAccepted(submission);
     const currentDraft = assistantDraftStores.current.get(id);
     if (submission && currentDraft && sentDraft && currentDraft.scope.namespace === sentDraft.scope.namespace && currentDraft.scope.threadId === binding?.threadId) currentDraft.clearAccepted(submission);
    }
    if (!binding) textTaskHistory.put({ runId: run, projectId: current.id, cardId: id, kind: 'node', instruction, mode, sourceHash, createdAt: Date.now(), state: 'queued' });
   } });
   if (binding) await nodeHistory.client.refresh().catch(() => undefined);
   if (runId) textTaskHistory.update(runId, { state: 'succeeded', reply: result.reply });
   if (!conversationScopeCurrent() || !tasks.current.isCurrent(task) || binding && !nodeHistory.client.isActiveThread(binding.threadId, id)) return;
   const latest = projectRef.current;
   if (latest.id !== task.projectId || !findNode(latest, id) || canvasAssistantFingerprint(conversationContext(latest, id, contextMessages), id) !== task.fingerprint) {
    cancelJob(id, '内容已修改，旧结果未写入'); return;
   }
   const session = { messages: workspaceSession(latest, id).messages, issues: result.issues };
   let next = withWorkspaceSession(latest, id, session);
   if (result.proposal) {
    const originalTurn = nodeHistory.client.getSnapshot().detail?.turns.find(turn => turn.runId === runId);
    const proposalContext = originalTurn ? completedNodeTurnContext(contextMessages, originalTurn) : null;
    if (binding && !proposalContext) { setJob(id, { status: 'failed', instruction, action, message: '原提案回执尚未核实，请读取原任务后继续。' }); return; }
    const sourceHash = await workspaceContextHash(canvasAssistantFingerprint(conversationContext(next, id, proposalContext ?? contextMessages), id));
    if (!conversationScopeCurrent() || !tasks.current.isCurrent(task) || binding && !nodeHistory.client.isActiveThread(binding.threadId, id)) return;
    const newest = projectRef.current;
    if (canvasAssistantFingerprint(conversationContext(newest, id, contextMessages), id) !== task.fingerprint) { cancelJob(id, '内容已修改，旧结果未写入'); return; }
    next = withWorkspaceSession(newest, id, { ...session, proposal: { ...result.proposal, sourceHash } });
   }
   tasks.current.finish(task);
   setJob(id);
   if (conversationScopeCurrent()) frozenConversationMessages.current.delete(id);
   if (binding && conversationScopeCurrent()) cachedConversationThreads.current.set(id, binding.threadId);
   commit(next);
   if (receivedActions.length) {
    const hash = await workspaceContextHash(canvasAssistantFingerprint(conversationContext(next, id), id));
    if (!conversationScopeCurrent() || binding && !nodeHistory.client.isActiveThread(binding.threadId, id)) return;
    for (const proposal of receivedActions) try { localStorage.setItem(canvasActionContextKey(proposal), hash); } catch { /* Missing durable context keeps a later confirmation closed. */ }
   }
  } catch (error) {
   if (!conversationScopeCurrent() || !tasks.current.isCurrent(task)) {
    if (conversationScopeCurrent() && error instanceof Error && error.name === 'CanvasAssistantError' && error.message === '取消没有发出，可以再试一次') toast.error(error.message);
    return;
   }
   const message = error instanceof Error && error.name === 'CanvasAssistantError' ? error.message : '创作没有完成，可以再试一次';
   setJob(id, { status: 'failed', message, instruction, action });
   toast.error(message);
  } finally { releaseLifetime();tasks.current.finish(task); if (conversationScopeCurrent()) frozenConversationMessages.current.delete(id); void textTaskHistory.refresh(current.id); if (binding && conversationScopeCurrent() && nodeHistory.client.isActiveThread(binding.threadId, id)) void nodeHistory.client.refresh().catch(() => undefined); }
 }
 async function cancelTextTask(task: TextTaskRecord) {
  if (tasks.current.pending.has(task.cardId) || task.kind === 'script' && scriptTask.current) { cancelJob(task.cardId); return; }
  try {
   const run = await getRun(task.runId);
   if (run.id !== task.runId || run.modality !== 'text' || run.scope.projectId !== task.projectId || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== task.cardId) throw new Error('scope');
   if (!TERMINAL_STATES.includes(run.state)) await cancelRun(run);
   await textTaskHistory.refresh(task.projectId);
  } catch { toast.error('取消没有发出，可以再试一次'); }
 }
 function canvasActionContextKey(action: CanvasAgentAction) { return `orafo:canvas-action-context:${action.projectId}:${action.branchId}:${action.targetObjectId}:${action.parentRunId}`; }
 function restoreCanvasAgentDetails(run: unknown, key: string) {
  const actions = canvasAgentActionsFromRun(run), observations = canvasMediaObservationsFromRun(run);
  setCanvasAgentDetails(previous => ({ ...previous, [key]: { actions, observations } }));
  for (const action of actions) if (action.kind === 'image_generation') {
   try { const journal = canvasGenerationJournal(action);
    if (journal) setCanvasActionReceipts(previous => ({ ...previous, [action.id]: { state: journal.state === 'submitted' ? 'submitted' : journal.state === 'rejected' ? 'rejected' : 'unknown', runId: action.childRunId } }));
   } catch { setCanvasActionReceipts(previous => ({ ...previous, [action.id]: { state: 'unknown', runId: action.childRunId } })); }
  }
 }
 async function confirmCanvasAction(action: CanvasImageGenerationAction) {
  if (canvasActionLock.current || !conversationScopeCurrent()) return;
  const current = projectRef.current;
  if (current.id !== action.projectId || branchId !== action.branchId || !findNode(current, action.targetObjectId)) return;
  canvasActionLock.current = true; setCanvasActionBusy(true);
  try {
   if (!canvasGenerationJournal(action)) {
    let reviewedHash = ''; try { reviewedHash = localStorage.getItem(canvasActionContextKey(action)) ?? ''; } catch { /* Confirmation requires the original local review context. */ }
    const fingerprint = canvasAssistantFingerprint(conversationContext(current, action.targetObjectId), action.targetObjectId);
    if (!reviewedHash || await workspaceContextHash(fingerprint) !== reviewedHash) { toast.info('相关内容已更新或原审阅记录缺失，请重新提出生成要求'); return; }
    if (!conversationScopeCurrent()) return;
    await onSave?.();
    const latest = projectRef.current;
    if (!conversationScopeCurrent() || latest.id !== current.id || canvasAssistantFingerprint(conversationContext(latest, action.targetObjectId), action.targetObjectId) !== fingerprint) { toast.info('保存时内容发生变化，请重新提出生成要求'); return; }
   }
   if (!conversationScopeCurrent()) return;
   setCanvasActionReceipts(previous => ({ ...previous, [action.id]: { state: 'submitting', runId: action.childRunId } }));
   const receipt = await confirmCanvasGeneration(action);
   setCanvasActionReceipts(previous => ({ ...previous, [action.id]: { state: receipt.state === 'submitted' ? 'submitted' : receipt.state === 'unknown' ? 'unknown' : 'rejected', runId: receipt.runId } }));
   if (receipt.state === 'submitted') { toast.success('已提交原图片任务，结果进入候选后再采用'); await productionRef.current?.start(); }
   else if (receipt.state === 'unknown') toast.info('结果待核对，保留原任务，没有重新生成');
   else toast.info('这份提案未提交，请按当前节点和报价重新提出生成要求');
  } catch { setCanvasActionReceipts(previous => ({ ...previous, [action.id]: { state: 'unknown', runId: action.childRunId } })); toast.info('原任务待核对，没有自动重发'); }
  finally { canvasActionLock.current = false; setCanvasActionBusy(false); }
 }
 async function viewCanvasActionRun(runId: string) {
  const current = projectRef.current;
  const action = Object.values(canvasAgentDetails).flatMap(value => value.actions).find((value): value is CanvasImageGenerationAction => value.kind === 'image_generation' && value.childRunId === runId && value.projectId === current.id && value.branchId === branchId);
  if (!action) return;
  const receipt = await readCanvasGeneration(action);
  setCanvasActionReceipts(previous => ({ ...previous, [action.id]: { state: receipt.state === 'submitted' ? 'submitted' : receipt.state === 'rejected' ? 'rejected' : 'unknown', runId: receipt.runId } }));
  if (receipt.run) { await productionRef.current?.start(); if (TERMINAL_STATES.includes(receipt.run.state)) await onRefresh?.(); openRunTrace(receipt.run.id); }
  else toast.info('原任务结果仍待核对，没有重新生成');
 }
 async function reviewTextTask(task: TextTaskRecord) {
  try {
   const run = await getRun(task.runId);
   if (!conversationScopeCurrent()) return;
   if (run.id !== task.runId || run.state !== 'succeeded' || run.modality !== 'text' || run.scope.projectId !== task.projectId || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== task.cardId) throw new Error('scope');
   if (task.kind !== 'script') restoreCanvasAgentDetails(run, `${task.projectId}:${task.cardId}`);
   if (task.kind !== 'script') {
    const progress = canvasToolProgressFromRun(run);
    setCanvasToolProgress(previous => {
     const next = { ...previous }; const key = `${task.projectId}:${task.cardId}`;
     if (progress) next[key] = progress; else delete next[key];
     return next;
    });
   }
   const reply = task.kind === 'script' ? parseScriptRunReply(run) : parseCanvasReply(run.result?.text ?? '');
   const current = projectRef.current;
   const raw = task.kind === 'script' ? scriptContextFingerprint(current) : findNode(current, task.cardId) ? canvasAssistantFingerprint(workspaceContext(current, task.cardId), task.cardId) : '';
   const eligible = !!raw && await workspaceContextHash(raw) === task.sourceHash;
   if (!conversationScopeCurrent()) return;
   setTextReview({ task, reply: reply.reply, eligible });
  } catch { toast.error('这次文字回复无法核对，原稿没有改动'); }
 }
 async function applyWorkspaceProposal(id: string) {
  const current = projectRef.current;
  const threadId = nodeHistory.client.getSnapshot().detail?.conversation.id;
  if (cachedConversationThreads.current.get(id) !== nodeHistory.client.getSnapshot().detail?.conversation.id || nodeHistoryControls.readOnlyReason) return;
  const session = workspaceSession(current, id);
  if (!session.proposal || session.issues.length || tasks.current.pending.has(id)) return;
  const fingerprint = canvasAssistantFingerprint(conversationContext(current, id), id);
  const hash = await workspaceContextHash(fingerprint);
  if (!conversationScopeCurrent() || !threadId || cachedConversationThreads.current.get(id) !== threadId || !nodeHistory.client.isActiveThread(threadId, id)) return;
  const latest = projectRef.current;
  if (tasks.current.pending.has(id) || workspaceSession(latest, id).issues.length) return;
  if (!findNode(latest, id) || JSON.stringify(workspaceSession(latest, id).proposal) !== JSON.stringify(session.proposal) || hash !== session.proposal.sourceHash || canvasAssistantFingerprint(conversationContext(latest, id), id) !== fingerprint) {
   toast.info('相关内容已修改，请按新稿重新提出修改要求');
   return;
  }
  const next = updateNode(latest, id, { title: session.proposal.title, prompt: session.proposal.prompt });
  commit(withWorkspaceSession(next, id, { messages: session.messages, issues: [] }));
  toast.success('已采用修改');
 }
 function chooseCount(next: number) {
  countRef.current = next;
  setCount(next);
  try { localStorage.setItem('orafo:count', String(next)); } catch { /* A saved count is optional. */ }
 }
 function mediaPlanReady() {
  if (!branchId) return true;
  try {
   if (!filmPlanJobs({ session, projectId: projectRef.current.id, branchId }).some(isActiveFilmPlanJob)) return true;
   toast.info('原文字方案尚未通过核对与保存，请先处理文字方案');
  } catch { toast.info('原文字方案记录暂不可核对，没有制作媒体'); }
  setFilmProductionSelection(undefined); setFilmProductionOpen(true); return false;
 }
 function pictureCapability(ids: string[], capability?: ImageCapabilityId) {
  if (!capability) return undefined;
  if (ids.some(id => projectRef.current.shots.some(item => item.id === id && item.kind !== 'poster'))) return undefined;
  return capability;
 }
 function automationCurrent() {
  return batchViewAlive.current && !lifetimeSignal?.aborted && !(isSuspended?.() ?? suspendedRef.current) && projectRef.current.id === project.id && getSessionScope().generation === sessionGeneration && !!batchScopeRef.current && batchScopeKey === cacheScopeKey(batchScopeRef.current);
 }
 function automationInputs(targetId: string) {
  const current=projectRef.current,producer=productionRef.current,node=findNode(current,targetId);
  if(!automationCurrent()||!branchId||!producer||!onSave||!onEnsureCard)throw new Error('当前工程、账号或保存入口尚未核对，没有派发。');
  if(hasFilmContinuity(current)||!producer.automationTargetIds().includes(targetId)||!node||node.kind!=='shot'||skipsPicture(targetId))throw new Error('本批只支持普通分镜与图像卡，请使用该对象原来的制作入口。');
  if(blockedRef.current)throw new Error(blockedRef.current);
  if(filmPlanJobs({session,projectId:current.id,branchId}).some(isActiveFilmPlanJob))throw new Error('原文字方案尚未通过核对与保存，请先在制作面板处理原方案。');
  const goal=imagePrompt(current,targetId);if(!goal.trim())throw new Error('先填写并保存画面描述，再准备自动出图计划。');
  const plan=producer.planImageReferences(targetId,node.prompt,true),capability:ImageCapabilityId=plan.assetIds.length?'image.multireference':'image.generate';
  if(!capabilities?.some(item=>item.id===capability&&item.available))throw new Error('本次所需图片通道尚未就绪，没有派发。');
  return{current,producer,node,goal,plan,capability};
 }
 async function prepareAutomation(targetId:string,n:number) {
  automationInputs(targetId);await onSave?.();await onEnsureCard?.(targetId);await onRefresh?.();
  const input=automationInputs(targetId),generation=getSessionScope().generation,version=automationVersion.current.version;
  await assertCurrentProjectReferences(input.current.id,branchId!,structuredClone(input.producer.references()));
  const quote=await quoteGeneration(imageReferencePlanQuoteItems({ratio:input.current.ratio,count:n,plans:{[targetId]:input.plan},cards:[{...input.node,id:targetId}]}));
  if(!automationCurrent()||generation!==getSessionScope().generation||automationVersion.current.version!==version||productionRef.current!==input.producer)throw new Error('描述、工程或账号已变化，请重新准备完整计划。');
  const latest=automationInputs(targetId);assertSameImageReferencePlan(input.plan,latest.plan);
  const request=input.producer.freezeAutomationBatch({cardId:targetId,count:n,goal:input.goal,size:imageSize(input.current.ratio,input.node.kind),referenceAssetIds:input.plan.assetIds,referenceSnapshot:input.plan.sourceSnapshot,imageCapabilityId:input.capability,generationQuote:quote});
  return{request,title:displayTitle(input.node.title)||'未命名图像卡'};
 }
 async function executeAutomation(request:ImageBatchRequest) {
  let producer:ProjectProduction;
  try{producer=automationInputs(request.targetObjectId).producer;}catch(cause){throw new ImageBatchNotSentError(cause instanceof Error?cause.message:'当前范围尚未核对，没有派发。');}
  await producer.executeAutomationBatch(request,async()=>{
   const input=automationInputs(request.targetObjectId),first=request.items[0],version=automationVersion.current.version;
   if(input.producer!==producer||request.projectId!==input.current.id||request.branchId!==branchId||first.goal!==input.goal||first.size!==imageSize(input.current.ratio,input.node.kind)||first.imageCapabilityId!==input.capability||JSON.stringify(first.referenceAssetIds??[])!==JSON.stringify(input.plan.assetIds))throw new Error('已批准的描述、尺寸或引用已变化，请重新准备计划；本次没有派发。');
   await assertCurrentProjectReferences(input.current.id,branchId!,structuredClone(producer.references()));
   const quote=await quoteGeneration(imageReferencePlanQuoteItems({ratio:input.current.ratio,count:request.items.length,plans:{[request.targetObjectId]:input.plan},cards:[{...input.node,id:request.targetObjectId}]}));
   if(!automationCurrent()||automationVersion.current.version!==version||productionRef.current!==producer)throw new Error('核价期间工程或账号已变化，本次没有派发。');
   assertSameImageReferencePlan(input.plan,automationInputs(request.targetObjectId).plan);
   if(!sameImageBatchQuote(request.expectedQuote,quote))throw new Error('完整总报价已变化，请重新准备并批准新报价；原计划没有派发。');
  });
 }
 async function runImages(ids: string[], n: number, useReferences = true, imageCapabilityId?: ImageCapabilityId, imageProvider?: ImageProviderId, confirmedReferences?: ProjectReference[], confirmedBasis?: Record<string, string>, confirmedPlans?: Record<string, ImageReferencePlan>, approvedQuote?: GenerationQuote) {
  if (!mediaPlanReady()) return;
  if (hasFilmContinuity(projectRef.current)) {
   const first = ids[0]; if (!first) return;
   const reference = [...projectRef.current.characters, ...projectRef.current.scenes].some(card => card.id === first);
   setFilmProductionSelection({ kind: reference ? "reference" : "keyframe", ids: ids.filter(id => reference === [...projectRef.current.characters, ...projectRef.current.scenes].some(card => card.id === id)) });
   setFilmProductionOpen(true);
   traceCanvas('node.generate', first, step => step.accept({ film: true }));
   return;
  }
  if (blockedRef.current && useReferences) { toast.info(blockedRef.current); return; }
  const currentProduction = productionRef.current;
  if (!currentProduction) return;
  const current = projectRef.current;
  const generation = getSessionScope().generation, cacheKey = batchScopeRef.current ? cacheScopeKey(batchScopeRef.current) : null;
  const isSameView = () => batchViewAlive.current && !lifetimeSignal?.aborted && !(isSuspended?.() ?? suspendedRef.current) && productionRef.current === currentProduction && projectRef.current.id === current.id && generation === getSessionScope().generation && cacheKey === (batchScopeRef.current ? cacheScopeKey(batchScopeRef.current) : null);
  const isCurrent = () => isSameView() && projectRef.current === current;
  const referenceSnapshot = useReferences ? structuredClone(confirmedReferences ?? currentProduction.references()) : [];
  const sourceVersion = currentProduction.version;
  let referencePlans: Record<string, ImageReferencePlan>;
  if (confirmedBasis && ids.some(id => confirmedBasis[id] !== JSON.stringify(currentProduction.conversationReferenceManifest(id)))) { toast.info('已选参考或来源版本已改变，请重新确认生成参数；本次没有发送。'); return; }
  try {
   referencePlans = imageReferencePlans(ids, useReferences, current);
   if (confirmedPlans) for (const id of ids) { if (!confirmedPlans[id]) throw new Error('原参考计划缺失，请重新确认。'); assertSameImageReferencePlan(confirmedPlans[id], referencePlans[id]); }
   if (useReferences) await assertCurrentProjectReferences(current.id, branchId!, referenceSnapshot);
   if (projectRef.current !== current || productionRef.current !== currentProduction || currentProduction.version !== sourceVersion) throw new Error('工程或参考已改变，请重新确认；本次没有发送。');
  } catch (error) { toast.info(error instanceof Error ? error.message : '参考图暂不能核对，本次没有发送。'); return; }
  const capability = pictureCapability(ids, imageCapabilityId);
  if (!useReferences && !capabilities?.some(item => item.id === 'image.generate' && item.available)) {
   const shown = IMAGE_GENERATE_BLOCKED;
   toast.info(shown);
   traceCanvas('node.generate', ids[0], step => step.refuse({ code: 'LOCAL', shown }));
   return;
  }
  const batchQuotes: Record<string, GenerationQuote> = {};
  if (n > 1) {
   if (!Number.isSafeInteger(n) || n > 4) { toast.info('普通单卡整批准入只支持2至4张；本次没有提交，不能改为逐项发送。'); return; }
   const cards = ids.flatMap(id => { const node = findNode(current, id); return node && node.kind !== 'script' ? [{ ...node, id }] : []; });
   const visibleQuote = directQuoteCache.current?.key === directQuoteKey && !imageQuoteLoading && !imageQuoteError && JSON.stringify(directImageCards.map(card => card.id)) === JSON.stringify(ids) && count === n ? imageQuote : null;
   const expected = approvedQuote ?? visibleQuote;
   try {
    const fresh = await quoteGeneration(imageReferencePlanQuoteItems({ ratio: current.ratio, count: n, plans: referencePlans, cards, ...(imageProvider ? { model: imageProvider } : {}) }));
    if (!isCurrent()) return;
    if (currentProduction.version !== sourceVersion) throw new Error('工程或参考已改变，请重新核对完整报价；本次没有发送。');
    if (!expected || !sameImageBatchQuote(expected, fresh)) {
     const pending = pendingImageGeneration(ids, n, useReferences, imageCapabilityId, imageProvider); pendingRef.current = pending; setPendingGenerate(pending); setPendingQuote(fresh); toast.info('请核对本次全部图片的完整报价后确认。'); return;
    }
    if (fresh.lines.length !== cards.length) throw new Error('各卡完整报价尚未核对，没有提交请求。');
    cards.forEach((card, i) => { const line = fresh.lines[i]; batchQuotes[card.id] = { version: fresh.version, credits: line.credits, estimate: fresh.estimate, lines: [line] }; });
   } catch (cause) { if (isCurrent()) toast.info(quoteError(cause)); return; }
  }
  for (const id of ids) {
   const node = findNode(current, id);
   if (!node || node.kind === 'script') continue;
   if (skipsPicture(id)) continue;
   const goal = imagePrompt(current, id);
   if (!goal) { toast.info('先写画面描述'); traceCanvas('node.generate', id, step => step.refuse({ code: 'LOCAL', shown: '先写画面描述' })); continue; }
   const plan = referencePlans[id];
   const sentReferences = plan.assetIds;
   void currentProduction.generate({ cardId: id, goal, size: imageSize(current.ratio, node.kind), referenceAssetIds: sentReferences, referenceSnapshot: plan.sourceSnapshot, count: n, ...(batchQuotes[id] ? { generationQuote: batchQuotes[id] } : {}), ...(imageProvider ? { imageProvider } : capability ? { imageCapabilityId: capability } : {}) }).then(() => {
    if (!isSameView()) return;
    toast.success(n > 1 ? `已整批接单 ${n} 张，请跟踪原任务；结果仍待审阅。` : sentReferences.length ? `已开始用参考图生成 ${n} 张` : `已开始生成 ${n} 张`);
   }, error => {
    if (isSameView()) toast.info(error instanceof Error && error.message ? error.message : '这次没有提交出图');
   });
   traceCanvas('node.generate', id, step => {
    step.decide({ count: n, references: sentReferences.length });
    step.command({ command: 'runtime.run', fields: { route: imageProvider ?? capability ?? (sentReferences.length ? 'image.multireference' : 'image.generate') } });
   });
  }
 }
 async function speak(id: string) {
  if (!mediaPlanReady()) return;
  if (speechBlocked(capabilities) || !branchId) return;
  const current = projectRef.current;
  const card = current.shots.find(item => item.id === id && item.kind !== 'poster');
  if (!card) return;
  if (!onSave || !onRefresh || !onAdoptSpeech) { toast.info('制作面板尚未就绪，未提交配音'); return; }
  setFilmProductionSelection({ kind: 'speech', ids: [id] });
  setFilmProductionOpen(true);
  traceCanvas('node.generate', id, step => step.accept({ speech: true }));
 }
 async function startVideo(id: string, goal: string, modelId?: string) {
  if (!mediaPlanReady()) return;
  if (!branchId) { toast.info('分支还没准备好，可以再试一次'); return; }
  const current = projectRef.current;
  const shot = current.shots.find(item => item.id === id && item.kind !== 'poster');
  if (!shot) { toast.info('先选一个分镜'); return; }
  if (!onSave || !onRefresh || !onAdoptSpeech) { toast.info('制作面板尚未就绪，未提交视频'); return; }
  if (shot.filmContinuity?.kind === "shot") { if (shot.filmContinuity.camera.movement !== goal) patchFilmMovement(id, goal); }
  else if (shot.prompt !== goal) patch(id, { prompt: goal });
  setFilmProductionSelection({ kind: 'video', ids: [id], ...(modelId ? { videoModelId: modelId } : {}) });
  setFilmProductionOpen(true);
  traceCanvas('node.generate', id, step => step.accept({ video: true }));
 }
 async function followRun(runId: string, token: number, watch: { current: number }, success: string, failure: string, attempts = 80) {
  for (let attempt = 0; attempt < attempts; attempt += 1) {
   await new Promise(resolve => setTimeout(resolve, 2000));
   if (watch.current !== token) return;
   try {
    const run = await getRun(runId);
    if (run.id !== runId || !TERMINAL_STATES.includes(run.state)) continue;
    if (run.state === 'succeeded') { await onRefresh?.(); toast.success(success); }
    else toast.error(failure);
    return;
   } catch { /* A missed status read is not the outcome. */ }
  }
 }
 async function followSpeech(runId: string, token: number) {
  for (let attempt = 0; attempt < 80; attempt += 1) {
   await new Promise(resolve => setTimeout(resolve, 1500));
   if (speechWatch.current !== token) return;
   try {
    const run = await getRun(runId);
    if (run.id !== runId || !TERMINAL_STATES.includes(run.state)) continue;
    if (run.state === 'succeeded') { await onRefresh?.(); toast.success('配音已经回到这张卡上'); }
    else toast.error('配音没有完成，可以再试一次');
    return;
   } catch { /* A missed status read is not the outcome. */ }
  }
 }
 async function adoptSpeechTake(takeId: string) {
  if (!onAdoptSpeech || !shot || speechBusy) return;
  setSpeechBusy(true);
  try {
   const outcome = await onAdoptSpeech(shot.id, takeId);
   if (outcome === 'caption') toast.success('已采用这句配音');
   else if (outcome === 'written') toast.success('字幕已写上');
   else if (outcome === 'no-duration') toast.info('已采用这句配音，没有读到时长，字幕没有写上');
   else if (outcome === 'unwritten') toast.info('没有读到时长，字幕没有写上');
   else if (outcome === 'missing') toast.info('这句配音还没有出现，可以再试一次');
   else toast.error('字幕没有写上，可以再试一次');
  } catch {
   toast.error('配音没有采用，可以再试一次');
  } finally {
   setSpeechBusy(false);
  }
 }
 async function saveShotCaption(next: { text: string; startTick: number; endTick: number }) {
  if (!onEditCaption || !shot) return;
  try {
   const saved = await onEditCaption(shot.id, next);
   if (saved) toast.success('字幕已更新');
   else toast.error('字幕没有改成，可以再试一次');
  } catch {
   toast.error('字幕没有改成，可以再试一次');
  }
 }
 async function placeStill(id: string) {
  const shot = projectRef.current.shots.find(item => item.id === id);
  if (!shot || !stillFrameOffered({ poster: shot.kind === 'poster', takeId: shot.takeId, capabilities })) return;
  if (!onStillFrame) return;
  try {
   const placed = await onStillFrame(id, capabilities);
   if (!placed) throw new Error('still');
   toast.success('已放上静帧');
  } catch { toast.error('静帧没有放上，可以再试一次'); }
 }
 function imageReferenceBasis(ids: string[]) { return Object.fromEntries(ids.map(id => [id, JSON.stringify(productionRef.current?.conversationReferenceManifest(id))])); }
 function imageReferencePlans(ids: string[], useReferences = true, current = projectRef.current): Record<string, ImageReferencePlan> {
  const producer = productionRef.current;
  if (!producer) throw new Error('制作服务尚未就绪，请稍后重试。');
  return Object.fromEntries(ids.map(id => { const node = findNode(current, id); if (!node || node.kind === 'script') throw new Error('要制作的卡片已变化，请重新确认。'); return [id, producer.planImageReferences(id, node.prompt, useReferences)]; }));
 }
 function pendingImageGeneration(ids: string[], n: number, useReferences = true, imageCapabilityId?: ImageCapabilityId, imageProvider?: ImageProviderId): PendingImageGeneration {
  return { ids: [...ids], count: n, useReferences, imageCapabilityId, imageProvider, referenceSnapshot: useReferences ? structuredClone(productionRef.current?.references() ?? []) : [], referenceBasis: imageReferenceBasis(ids), referencePlans: imageReferencePlans(ids, useReferences) };
 }
 function askOrGenerate(ids: string[]) {
  const pictures = ids.filter(id => {
   const shot = projectRef.current.shots.find(item => item.id === id);
   return !isTextNode({ title: shot?.title, poster: shot?.kind === 'poster' });
  });
  if (!pictures.length) return;
  ids = pictures;
  if (blockedRef.current) { toast.info(blockedRef.current); return; }
  const n = countRef.current;
  if (ids.length * n > 4) {
   let pending: PendingImageGeneration; try { pending = pendingImageGeneration(ids, n); } catch (error) { toast.info(quoteError(error)); return; }
   pendingRef.current = pending;
   setPendingGenerate(pending);
   return;
  }
  runImages(ids, n);
 }
 function xiaopaiSource(cardId: string) {
  const current=projectRef.current;const p=productionRef.current;
  return xiaopaiFingerprint({page:'editor',projects:[],project:current,selectedId:cardId,referenceIds:p?.references().map(item=>item.assetId)??[],candidateIds:Object.fromEntries([current.script,...current.characters,...current.scenes,...current.shots].map(card=>[card.id,p?.card(card.id).candidates.map(item=>item.takeId)??[]])),runIds:p?.summary().items.flatMap(item=>item.runIds)??[]});
 }
 async function confirmGenerate() {
  if (xiaopaiGenerateBasis.current) {
   const candidate = pendingRef.current ?? pendingGenerate;
   const current = projectRef.current;
   const signature = candidate ? JSON.stringify({count:candidate.count,source:xiaopaiSource(candidate.ids[0])}) : '';
   const valid = signature === xiaopaiGenerateBasis.current;
   xiaopaiGenerateBasis.current = null;
   if (!valid) { pendingRef.current=null;setPendingGenerate(null);toast.info('内容已改变，请重新确认生成参数');return; }
  }
  const pending = pendingRef.current ?? pendingGenerate;
  if (!pending || !pendingQuote) return;
  const cards = pending.ids.flatMap(id => { const node = findNode(projectRef.current, id); return node && node.kind !== 'script' ? [{ ...node, id }] : []; });
  try {
   const currentPlans = imageReferencePlans(pending.ids, pending.useReferences !== false);
   for (const id of pending.ids) assertSameImageReferencePlan(pending.referencePlans[id], currentPlans[id]);
   const fresh = await quoteGeneration(imageReferencePlanQuoteItems({ ratio: projectRef.current.ratio, count: pending.count, plans: pending.referencePlans, cards, ...(pending.imageProvider ? { model: pending.imageProvider } : {}) }));
   if (!(pending.count > 1 ? sameImageBatchQuote(pendingQuote, fresh) : sameGenerationQuote(pendingQuote, fresh))) { setPendingQuote(fresh); toast.info('价目已更新，请再看一次积分后确认'); return; }
  } catch (error) { setPendingQuoteError(quoteError(error)); return; }
  confirming.current = true;
  pendingRef.current = null;
  setPendingGenerate(null);
  await runImages(pending.ids, pending.count, pending.useReferences !== false, pending.imageCapabilityId, pending.imageProvider, pending.referenceSnapshot, pending.referenceBasis, pending.referencePlans, pendingQuote);
 }
 function generate(id: string) {
  const node = findNode(projectRef.current, id);
  if (!node) return;
  if (node.kind === 'script') {
   openScript();
   return;
  }
  if (skipsPicture(id)) return;
  askOrGenerate([id]);
 }
 function sendPictures(id: string, n: number, useReferences: boolean, imageCapabilityId?: ImageCapabilityId, imageProvider?: ImageProviderId) {
  if (n > 4) {
   let pending: PendingImageGeneration; try { pending = pendingImageGeneration([id], n, useReferences, imageCapabilityId, imageProvider); } catch (error) { toast.info(quoteError(error)); return; }
   pendingRef.current = pending;
   setPendingGenerate(pending);
   return;
  }
  runImages([id], n, useReferences, imageCapabilityId, imageProvider);
 }
 async function speakAudioCard(id: string | undefined, text: string, audio: NonNullable<MediaComposeRequest['audio']>) {
  if (!id) return;
  const spoken = spokenAudioText(text);
  if (!spoken) { toast.info('先写下要生成的声音。@ 引用不会送进模型。'); return; }
  if (Array.from(spoken).length > 2000) { toast.info('音频描述最多 2000 字'); return; }
  if (!branchId) { toast.info('分支还没准备好，可以再试一次'); return; }
  try {
   await onEnsureCard?.(id);
   await onSave?.();
   const run = await createSpeechRun({ id: crypto.randomUUID(), projectId: projectRef.current.id, branchId, shots: [{ id, line: spoken }], shotId: id, capabilities: capabilities ?? [], language: audio.language, model: audio.model, sampleRate: audio.sampleRate, format: audio.format });
   if (!run) { toast.info('这个音频模型还没有配上密钥，未发送请求。'); return; }
   toast.success('已交给所选音频模型');
   void followSpeech(run.id, ++speechWatch.current);
  } catch (error) {
   toast.error(error instanceof Error && error.message.trim() ? error.message : '音频没有发出，可以再试一次');
  }
 }
 function submitMedia(request: MediaComposeRequest) {
  const text = request.text.trim();
  if (!text) return;
  const id = request.cardId || projectRef.current.shots[0]?.id;
  const node = id ? findNode(projectRef.current, id) : undefined;
  const canWrite = !!node && node.kind !== 'script' && request.canFocus !== false;
  if (request.modality === 'image') {
   if (id && skipsPicture(id)) return;
   if (canWrite && id && node && node.prompt !== text) patchFilmText(id, text);
   if (request.ready && request.modelId && IMAGE_PROVIDER_IDS.includes(request.modelId as ImageProviderId)) {
    if (!canWrite || !id) { toast.info('先选一张可以出图的卡片'); return; }
    if (!request.cardId) { assistantRef.current = ''; setAssistant(''); setMediaStudio(null); }
    sendPictures(id, request.cardId ? Math.max(1, countRef.current || 1) : 1, true, undefined, request.modelId as ImageProviderId);
    return;
   }
   if (request.ready && request.capability === 'image.generate') {
    if (!canWrite || !id) { toast.info('先选一张可以出图的卡片'); return; }
    if (!request.cardId) { assistantRef.current = ''; setAssistant(''); setMediaStudio(null); }
    sendPictures(id, request.cardId ? Math.max(1, countRef.current || 1) : 1, false, 'image.generate');
    return;
   }
   if (request.ready && request.capability === 'image.multireference') {
    if (!canWrite || !id) { toast.info('先选一张可以出图的卡片'); return; }
    const references = productionRef.current?.references() ?? [];
    if (!references.length) { toast.info('Seedream 需要至少一张参考图。没有参考图时改用 image-01。'); return; }
    sendPictures(id, request.cardId ? Math.max(1, countRef.current || 1) : 1, true, 'image.multireference');
    return;
   }
   if (request.ready && request.capability === 'image.edit') {
    if (id) openRepaint(id);
    return;
   }
   toast.info(`${request.modelName} 已记录，生成通道还没接上。`);
   return;
  }
  if (request.modality === 'audio' && request.audio?.speech && id && isAudioNode({ title: node?.title, poster: projectRef.current.shots.find(item => item.id === id)?.kind === 'poster' })) {
   if (canWrite && node && node.prompt !== text) patch(id, { prompt: text }, false);
   void speakAudioCard(id, text, request.audio);
   return;
  }
  if (request.modality === 'audio' && id && isAudioNode({ title: node?.title, poster: projectRef.current.shots.find(item => item.id === id)?.kind === 'poster' })) {
   if (canWrite && node && node.prompt !== text) patch(id, { prompt: text }, false);
   toast.info(`${request.modelName} 已记录，生成通道还没接上。语种、采样率和格式留在这张卡上，发送时不会交给模型。`);
   return;
  }
  if (request.modality === 'audio' && request.ready && request.capability === 'audio.tts') {
   const shot = projectRef.current.shots.find(item => item.id === id && item.kind !== 'poster') ?? (request.cardId ? undefined : projectRef.current.shots.find(item => item.kind !== 'poster'));
   if (!shot) { toast.info('先选一个分镜'); return; }
   if (Array.from(text).length > 600) { toast.info('配音一句最多 600 字'); return; }
   if ((shot.notes ?? '') !== text) patch(shot.id, { notes: text });
   void speak(shot.id);
   return;
  }
  if (request.modality === 'video' && request.ready && request.capability === 'video.generate') {
   const shot = projectRef.current.shots.find(item => item.id === id && item.kind !== 'poster');
   if (!shot) { toast.info('先选一个分镜'); return; }
   void startVideo(shot.id, text, request.modelId);
   return;
  }
  toast.info(`${request.modelName} 已记录，生成通道还没接上。`);
 }
 function openRepaint(id: string) {
  if (imageEditBlocked(capabilities)) return;
  const card = projectRef.current.shots.find(item => item.id === id && item.kind === 'poster');
  const adopted = productionRef.current?.card(id).candidates.find(candidate => candidate.selected && candidate.takeId === card?.takeId);
  if (!card?.image || !card.takeId || !adopted) {
   toast.info('先采用一张画面');
   return;
  }
  setRepaintError('');
  setRepaintPhase('');
  setRepaintId(id);
 }
 async function submitRepaint(file: File, size: string) {
  const id = repaintId;
  const current = productionRef.current;
  if (repaintBusy) return;
  if (!id || !current || imageEditBlocked(capabilities)) { setRepaintError('局部重绘暂时不可用，请保留涂抹后稍后再试。'); return; }
  const card = projectRef.current.shots.find(item => item.id === id && item.kind === 'poster');
  const adopted = current.card(id).candidates.find(candidate => candidate.selected && candidate.takeId === card?.takeId);
  if (!card?.image || !card.takeId || !adopted) {
   setRepaintError('原图的采用状态已改变，请关闭后重新选择画面。');
   return;
  }
  if (!onUploadMask) {
   setRepaintError('蒙版暂时无法上传，请保留当前涂抹后再试。');
   return;
  }
  setRepaintError('');
  setRepaintPhase('正在上传蒙版');
  setRepaintBusy(true);
  let uploadedMask = false;
  try {
   const uploaded = await onUploadMask(adopted.assetId, file);
   uploadedMask = true;
   setRepaintPhase('正在提交重绘');
   const goal = imagePrompt(projectRef.current, id) || '修改涂抹的区域';
   const started = await current.repaint({ cardId: id, goal, size, capabilities, imageEdit: { sourceAssetId: adopted.assetId, sourceTakeId: adopted.takeId, maskAssetId: uploaded.assetId } });
   if (!started) { setRepaintError('还没收到重绘确认，请到制作进度核对原任务。'); return; }
   setRepaintId(null);
   toast.success('已开始局部重绘');
  } catch (error) {
   setRepaintError(shownError(error, uploadedMask ? '重绘提交未完成，请到制作进度核对原任务。' : '蒙版上传失败，当前涂抹已保留，可以再试一次。'));
  } finally {
   setRepaintBusy(false);
   setRepaintPhase('');
  }
 }
 function generateSelection() {
  const current = projectRef.current;
  const targets = selectedRef.current.filter(id => findNode(current, id));
  if (!targets.length) { toast.info('先点中要生成的节点'); return; }
  if (targets.length === 1) { generate(targets[0]); return; }
  for (const id of targets) if (findNode(current, id)?.kind === 'script') generate(id);
  askOrGenerate(targets.filter(id => findNode(current, id)?.kind !== 'script'));
 }
 async function exportPoster(layout: PosterLayout) {
  if (!posterCard || exportingPoster) return;
  const pages = posterExportPages(projectRef.current.shots, posterCard.id, layout);
  setExportingPoster(true);
  try {
   const file = posterExportFile(pages.length);
   const blob = await requestPosterExport(projectRef.current.id, pages);
   const url = URL.createObjectURL(blob);
   const link = document.createElement('a');
   link.href = url;
   link.download = file.filename;
   link.click();
   setTimeout(() => URL.revokeObjectURL(url), 1000);
   toast.success('图文已导出');
  } catch {
   toast.error('导出没有完成，可以再试一次');
  } finally {
   setExportingPoster(false);
  }
 }
 function exportProject() {
  const blob = new Blob([JSON.stringify(draft, null, 2)], { type: 'application/json' });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = `${draft.title.replace(/[<>:"/\\|?*]/g, '_') || '未命名项目'}.json`;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
  toast.success('项目文件已导出');
 }
 async function importProject(file?: File) {
  if (!file) return;
  try {
   const imported = parseImportedProject(await file.text());
   onImport?.(imported);
  } catch (error) {
   toast.error(error instanceof Error ? error.message : '无法导入这个文件');
  }
 }
 function generateEmpty() {
  const ids = emptyImageIds(projectRef.current).filter(id => {
   const shot = projectRef.current.shots.find(item => item.id === id);
   return !isAudioNode({ title: shot?.title, poster: shot?.kind === 'poster' });
  });
  if (!ids.length) { toast.info('没有空画面'); return; }
  askOrGenerate(ids);
 }
 async function adoptCandidate(candidate: Candidate) {
  const current = projectRef.current;
  const card = [current.script, ...current.characters, ...current.scenes, ...current.shots].find(item => item.id === candidate.entityId);
  if (!card || (card.takeId === candidate.takeId && (card.image === candidate.url || ('video' in card && card.video === candidate.url)))) return;
  commit(updateNode(current, candidate.entityId, candidate.mimeType?.startsWith('video/') ? { takeId: candidate.takeId, image: '', video: candidate.url } : { takeId: candidate.takeId, image: candidate.url, video: undefined }));
  await onSave?.();
  await onRefresh?.();
  toast.success('已采用');
 }
 function clearPicture(id: string) {
  const current = projectRef.current;
  const card = [current.script, ...current.characters, ...current.scenes, ...current.shots].find(item => item.id === id);
  if (!card?.image && !card?.takeId) return;
  commit(updateNode(current, id, { takeId: '', image: '' }));
 }
 function retryFailed(cardId: string) {
  const view = productionRef.current?.card(cardId);
  if (!view) return;
  for (const failure of view.failures) void productionRef.current?.retry(failure.runId);
 }
 function cancelRuns(cardId: string) {
  void productionRef.current?.cancel(cardId).catch(() => { toast.error('取消没有发出，可以再试一次'); });
 }
 function cardTakeId(id: string) {
  return renderIndex.cards.get(id)?.takeId ?? '';
 }
 function dropFiles(event: React.DragEvent<HTMLDivElement>) {
  event.preventDefault();
  const file = event.dataTransfer.files[0];
  if (!file) return;
  const hit = (event.target as HTMLElement).closest('[data-node]')?.getAttribute('data-node') ?? undefined;
  if (!hit) {
   toast.info('把图片拖到一张卡片上');
   return;
  }
  setSelectedIds([hit]);
  void uploadPicture(file, hit);
 }
 function toggleLink(kind: 'characters' | 'scenes', id: string) {
  if (selectedMeta.kind !== 'shot' || !shot) return;
  commit(toggleNodeLink(projectRef.current, shot.id, id));
 }
 function submitComposer() {
  if (composeTabRef.current === 'agent') {
   const text = assistantRef.current.trim();
   if (!text) return;
   void runAi(selectedRef.current.at(-1) ?? projectRef.current.script.id, text, 'node');
   return;
  }
  generateSelection();
 }
 async function copyPrompt(id: string) {
  const node = findNode(projectRef.current, id);
  if (!node?.prompt) { toast.info('还没有提示词'); return; }
  try { await navigator.clipboard.writeText(node.prompt); toast.success('已复制'); }
  catch { toast.error('无法访问剪贴板'); }
 }
 async function uploadPicture(file: File | undefined, targetId?: string, assertCurrent?: () => void) {
  if (!file) return;
  try {
   assertCurrent ??= uploadFence.current.begin(() => {
    if (!conversationScopeCurrent() || lifetimeSignal?.aborted || (isSuspended?.() ?? suspendedRef.current)) throw new Error('原上传页面已改变');
   }).assertCurrent;
   assertCurrent();
  } catch { return; }
  const meta = targetId ? findNode(projectRef.current, targetId) : null;
  const writing = targetId ? projectRef.current.shots.find(item => item.id === targetId) : undefined;
  if (!targetId || !meta || meta.kind === 'script' || isTextNode({ title: writing?.title, poster: writing?.kind === 'poster' })) {
   toast.info(meta?.kind === 'script' ? '剧本卡片不放图片' : isTextNode({ title: writing?.title, poster: writing?.kind === 'poster' }) ? '文本节点不放图片' : '把图片拖到一张卡片上');
   return;
  }
  if (uploadingRef.current.has(targetId)) return;
  let prepared: File;
  try {
   assertCurrent?.();
   prepared = await prepareImageUpload(file);
   assertCurrent?.();
  } catch (error) {
   if (assertCurrent && !uploadStillCurrent(assertCurrent)) return;
   toast.error(error instanceof Error ? error.message : '上传失败，可以重试');
   return;
  }
  if (!uploadStillCurrent(assertCurrent)) return;
  if (!onUpload) {
   toast.error('上传失败，可以重试');
   return;
  }
  const id = targetId;
  uploadingRef.current.add(id);
  setUploadingIds(ids => ids.includes(id) ? ids : [...ids, id]);
  setChooseAsset(false);
  try {
   assertCurrent?.();
   const uploaded = assertCurrent ? await onUpload(id, prepared, assertCurrent) : await onUpload(id, prepared);
   assertCurrent?.();
   const current = findNode(projectRef.current, id);
   if (!current || current.kind === 'script') return;
   if (current.image) toast.success('已加入候选');
   else commit(updateNode(projectRef.current, id, { takeId: uploaded.takeId, image: uploaded.url }));
  } catch {
   if (assertCurrent && !uploadStillCurrent(assertCurrent)) return;
   toast.error('上传失败，可以重试');
  } finally {
   uploadingRef.current.delete(id);
   setUploadingIds(ids => ids.filter(item => item !== id));
  }
 }
 uploadPictureRef.current = uploadPicture;
 function uploadStillCurrent(assertCurrent: () => void) {
  try { assertCurrent(); return true; } catch { return false; }
 }
 async function uploadNodeMedia(file: File, targetId: string, kind: 'video' | 'audio', assertCurrent: () => void) {
  assertCurrent();
  if (uploadingRef.current.has(targetId)) return;
  if (!onUpload) { toast.error('上传失败，可以重试'); return; }
  uploadingRef.current.add(targetId);
  setUploadingIds(ids => ids.includes(targetId) ? ids : [...ids, targetId]);
  try {
   const uploaded = await onUpload(targetId, file, assertCurrent);
   assertCurrent();
   // An uploaded audio/video Take remains a candidate. Only the existing
   // explicit adoption action may write takeId (and thus take.select).
   await onRefresh?.();
   assertCurrent();
   const candidate = productionRef.current?.card(targetId).candidates.find(item => item.takeId === uploaded.takeId);
   if (kind === 'video' && candidate) setXiaopaiCandidate(candidate);
   toast.success(kind === 'video' ? '视频已加入候选，尚未采用' : '音频已加入候选，尚未采用');
  } catch {
   if (uploadStillCurrent(assertCurrent)) toast.error('上传结果尚未确认，请在原节点核对候选');
  } finally {
   uploadingRef.current.delete(targetId);
   setUploadingIds(ids => ids.filter(id => id !== targetId));
  }
 }
 function uploadedAnchorPoint(anchor: { at?: Point; sourceId?: string; side?: 'left' | 'right' }) {
  if (!anchor.sourceId || !anchor.side) return anchor.at;
  const source = currentGraph().find(node => node.id === anchor.sourceId);
  if (!source) return anchor.at;
  const width = shotNodeSize(projectRef.current.ratio).width;
  return { x: source.position.x + (anchor.side === 'left' ? -width - 80 : width + 80) + width / 2, y: source.position.y + 40 };
 }
 function connectUploadedNode(sourceId: string, side: 'left' | 'right' | undefined, created: string) {
  const forward = side === 'left' ? linkSequence(projectRef.current, created, sourceId) : linkSequence(projectRef.current, sourceId, created);
  const linked = canLinkNodes(forward, sourceId, created) ? toggleNodeLink(forward, sourceId, created) : forward;
  if (linked !== projectRef.current) commit(linked);
 }
 async function placeUploadedFiles(list: File[]) {
  const anchor = uploadAnchor.current;
  uploadAnchor.current = null;
  if (!anchor) return;
  const { intent } = anchor;
  let placed = false;
  try {
   for (const file of list) {
    intent.assertCurrent();
    const plan = canvasUploadPlan(file);
    if ('error' in plan) { toast.error(plan.error); continue; }
    let written: ReturnType<typeof canvasUploadText> = null;
    if (plan.kind === 'text') {
     const raw = await file.text();
     intent.assertCurrent();
     written = canvasUploadText(raw);
     if (!written) { toast.info('文件是空的，没有添加节点'); continue; }
    }
    intent.assertCurrent();
    const id = addFromMenu(plan.kind, placed ? undefined : uploadedAnchorPoint(anchor));
    if (typeof id !== 'string') continue;
    intent.createdNode(id);
    const assertTarget = () => { intent.assertCurrent(); if (!findNode(projectRef.current, id)) throw new Error('原上传节点已不存在'); };
    assertTarget();
    if (!placed && anchor.sourceId) connectUploadedNode(anchor.sourceId, anchor.side, id);
    placed = true;
    if (plan.kind === 'text' && written) {
     assertTarget(); patch(id, { prompt: written.text });
     if (written.truncated) toast.info('已写入前 8000 字，原文件没有改变');
    } else if (plan.kind === 'image') await uploadPicture(file, id, assertTarget);
    else if (plan.kind === 'video' || plan.kind === 'audio') await uploadNodeMedia(file, id, plan.kind, assertTarget);
    intent.assertCurrent();
   }
  } catch {
   // Retirement leaves the file, any already-created node, and any server
   // candidate intact; it grants no retry, adoption, or write in a new view.
   if (uploadStillCurrent(intent.assertCurrent)) toast.error('文件暂时无法读取，可以重新选择');
  }
 }
 async function reusePicture(url: string, targetId?: string) {
  let file: File;
  try {
   const response = await fetch(url);
   if (!response.ok) throw new Error('fetch');
   const blob = await response.blob();
   const type = (response.headers.get('content-type') || blob.type || 'image/png').split(';')[0].trim() || 'image/png';
   const ext = type === 'image/jpeg' ? 'jpg' : type === 'image/gif' ? 'gif' : type === 'image/webp' ? 'webp' : type === 'image/avif' ? 'avif' : 'png';
   file = new File([blob], `画面.${ext}`, { type });
  } catch {
   toast.error('上传失败，可以重试');
   return;
  }
  await uploadPicture(file, targetId);
 }
 async function addReferenceFile(file?: File) {
  if (!file || referenceBusy.current) return;
  if ((productionRef.current?.references().length ?? 0) >= 3) {
   toast.info('最多 3 张参考图');
   return;
  }
  referenceBusy.current = true;
  try {
   let prepared: File;
   try {
    prepared = await prepareReferenceImage(file);
   } catch {
    toast.error(REFERENCE_REJECT_MESSAGE);
    return;
   }
   if (!onAddReference) {
    toast.error('参考图没有更新，可以重试');
    return;
   }
   await onAddReference(prepared);
   toast.success('参考图已更新');
  } catch {
   toast.error('参考图没有更新，可以重试');
  } finally {
   referenceBusy.current = false;
  }
 }
 async function removeReference(entityId: string) {
  if (!onRemoveReference || referenceBusy.current) {
   if (!onRemoveReference) toast.error('参考图没有更新，可以重试');
   return;
  }
  referenceBusy.current = true;
  try {
   await onRemoveReference(entityId);
   toast.success('参考图已更新');
  } catch {
   toast.error('参考图没有更新，可以重试');
  } finally {
   referenceBusy.current = false;
  }
 }
 function pictureChoices() {
  if (productionVersion < 0 || !production) return [];
  const seen = new Set<string>();
  const list: { assetId: string; url: string }[] = [];
  for (const card of [draft.script, ...draft.characters, ...draft.scenes, ...draft.shots]) {
   for (const candidate of production.card(card.id).candidates) {
    if (!candidate.assetId || seen.has(candidate.assetId)) continue;
    seen.add(candidate.assetId);
    list.push({ assetId: candidate.assetId, url: candidate.url });
   }
  }
  return list;
 }
 function linkedCards(node: GraphNode) {
  return node.kind === 'shot' ? renderIndex.linked.get(node.id) ?? [] : [];
 }
 function openPlaceMenu(clientX: number, clientY: number, from?: { id: string; side: 'left' | 'right' }) {
  const bounds = stage.current?.getBoundingClientRect();
  const x = clientX - (bounds?.left ?? 0);
  const y = clientY - (bounds?.top ?? 0);
  setPlaceMenu({
   x: (stage.current?.offsetLeft ?? 0) + Math.min(Math.max(12, x), Math.max(12, (bounds?.width ?? 400) - 360)),
   y: (stage.current?.offsetTop ?? 0) + Math.min(Math.max(12, y), Math.max(12, (bounds?.height ?? 400) - 520)),
   world: toWorld(clientX, clientY),
   fromId: from?.id,
   side: from?.side,
  });
 }
 function placeNode(kind: 'shot' | 'character' | 'scene', at?: Point) {
  const point = at ?? placeMenuRef.current?.world;
  setPlaceMenu(null);
  const width = kind === 'shot' ? shotNodeSize(projectRef.current.ratio).width : NODE_SIZE[kind].width;
  const position = point ? { x: Math.round(point.x - width / 2), y: Math.round(point.y - 20) } : undefined;
  if (kind === 'shot') return addShot(position);
  return addCard(kind, position);
 }
 function addBoard(title: string, prompt: string, layout: PosterLayout, at?: Point, typeface?: string) {
  const current = openFromBlank(projectRef.current);
  const id = crypto.randomUUID();
  const graphNow = currentGraph();
  const origin = graphNow.find(node => node.id === selectedRef.current.at(-1)) ?? graphNow.find(node => node.kind === 'shot');
  const occupied = current.shots.map((item, index) => graphNow.find(node => node.id === item.id)?.position ?? item.position ?? { x: index * 330, y: 724 });
  const position = at ?? nextShotPosition(origin?.position ?? occupied[0] ?? { x: 24, y: 724 }, occupied, current.ratio);
  const next: Shot = { id, title, prompt, duration: 5, movement: '固定镜头', image: '', position, messages: [], characters: [], scenes: [], kind: 'poster', layout };
  const workbook = typeface ? { design: '', film: '', comic: '', method: '', ...current.workbook, typeface } : current.workbook;
  commit(assignNodeCanvas({ ...current, ...(workbook ? { workbook } : {}), shots: [...current.shots, next], updatedAt: Date.now() }, id));
  setSelectedIds([id]);
  setComposeTab('prompt');
  setDescriptionActive(false);
  setShowComposer(true);
  frameAt(position, shotNodeSize(current.ratio).width, currentGraph().find(node => node.id === id)?.height);
  return id;
 }
 function addFromMenu(action: CanvasAddAction, at?: Point) {
  if (action === 'video') return placeNode('shot', at);
  if (action === 'scene') return placeNode('scene', at);
  if (action === 'image') {
   const point = at ?? placeMenuRef.current?.world;
   setPlaceMenu(null);
   const count = projectRef.current.shots.filter(item => item.kind === 'poster' && item.title.startsWith('图片节点')).length + 1;
   const cardW = shotNodeSize(projectRef.current.ratio).width;
   return addBoard(`图片节点 ${count}`, '', emptyPictureLayout(), point ? { x: Math.round(point.x - cardW / 2), y: Math.round(point.y - 40) } : undefined);
  }
  if (action === 'sticker' || action === 'font') {
   boardPoint.current = at ?? placeMenuRef.current?.world;
   setPlaceMenu(null);
   setBoardModule(action);
   return;
  }
  setPlaceMenu(null);
  if (action === 'text') {
   const point = at ?? placeMenuRef.current?.world;
   const textW = shotNodeSize(projectRef.current.ratio).width;
   const count = projectRef.current.shots.filter(item => isTextNode({ title: item.title, poster: item.kind === 'poster' })).length + 1;
   return addBoard(`文本节点 ${count}`, '', emptyPictureLayout(), point ? { x: Math.round(point.x - textW / 2), y: Math.round(point.y - 40) } : undefined);
  }
  if (action === 'script') { revealScript(); openScript(); return; }
  if (action === 'script-original') { startScript('original'); return; }
  if (action === 'script-adapt') { startScript('adaptation'); return; }
  if (action === 'edit') { setSmartEditOpen(true); return; }
  if (action === 'director') { openDirector(); return; }
  if (action === 'frames') { void openTimeline(); return; }
  if (action === 'audio') {
   const point = at ?? placeMenuRef.current?.world;
   const cardW = shotNodeSize(projectRef.current.ratio).width;
   const count = projectRef.current.shots.filter(item => isAudioNode({ title: item.title, poster: item.kind === 'poster' })).length + 1;
   return addBoard(`音频节点 ${count}`, '', emptyPictureLayout(), point ? { x: Math.round(point.x - cardW / 2), y: Math.round(point.y - 40) } : undefined);
  }
  if (action === 'library') { setAssetDrawer(false); setWorkspaceView('assets'); return; }
  if (action === 'assets') { setAssetDrawer(true); return; }
  if (action === 'history') { setGenerationOpen(true); return; }
  if (action === 'upload') {
   const sourceId = placeMenuRef.current?.fromId;
   try {
    const intent = uploadFence.current.begin(() => {
     if (!conversationScopeCurrent() || lifetimeSignal?.aborted || (isSuspended?.() ?? suspendedRef.current) || sourceId && !findNode(projectRef.current, sourceId)) throw new Error('原上传页面已改变');
    });
    uploadAnchor.current = { at: at ?? placeMenuRef.current?.world, sourceId, side: placeMenuRef.current?.side, intent };
    setPlaceMenu(null);
    nodeUploadRef.current?.click();
   } catch { toast.info('上传页面尚未就绪，请稍后重新选择文件'); }
  }
 }
 function focusNodeComposer(id: string) {
  startCanvas();
  setWorkspaceView('workflow');
  setAuxiliarySelectedId('');
  setSelectedIds([id]);
  setDescriptionActive(false);
  setShowComposer(true);
  setComposeTab('prompt');
  window.setTimeout(() => document.querySelector<HTMLTextAreaElement>('section.node-prompt textarea')?.focus(), 0);
 }
 function runSmartEdit(mode: SmartEditMode) {
  if (mode === 'ads') return;
  setSmartEditOpen(false);
  if (mode === 'talk') {
   const shot = projectRef.current.shots.find(item => item.id === selectedRef.current.at(-1) && item.kind !== 'poster') ?? projectRef.current.shots.find(item => item.kind !== 'poster');
   if (shot) { setSelectedIds([shot.id]); setShowComposer(true); setComposeTab('prompt'); }
   startAudio();
   toast.info('在台词里写要对着镜头说的话。');
   return;
  }
  if (!timelineRef.current) void openTimeline();
  if (mode === 'explain') toast.info('时间线里改字幕，让讲解对上已有画面。');
  if (mode === 'mix') toast.info('只用已经采用的画面调整顺序。');
 }
 function writeAdOpenings() {
  const current = projectRef.current;
  const sourceId = selectedRef.current.find(id => current.shots.some(shot => shot.id === id && shot.kind !== 'poster')) ?? current.shots.find(shot => shot.kind !== 'poster' && shot.prompt.trim())?.id ?? '';
  const result = batchAdOpenings(current.shots.map(shot => ({ id: shot.id, prompt: shot.prompt, kind: shot.kind })), sourceId);
  if (!result.filled) { toast.info(result.reason); return; }
  const prompts = new Map(result.shots.map(shot => [shot.id, shot.prompt]));
  commit({ ...current, shots: current.shots.map(shot => prompts.get(shot.id) === shot.prompt ? shot : { ...shot, prompt: prompts.get(shot.id) ?? shot.prompt }), updatedAt: Date.now() });
  toast.success(`已写入 ${result.filled} 个空镜`);
  setSmartEditOpen(false);
 }
 function openVideoMake(id: string) {
  if (!mediaPlanReady()) return;
  if (!branchId) { toast.info('分支还没准备好，可以再试一次'); return; }
  const shot = projectRef.current.shots.find(item => item.id === id && item.kind !== 'poster');
  if (!shot) { toast.info('先选一个分镜'); return; }
  if (!onSave || !onRefresh || !onAdoptSpeech) { toast.info('制作面板尚未就绪，未提交视频'); return; }
  setFilmProductionSelection({ kind: 'video', ids: [id] });
  setFilmProductionOpen(true);
  traceCanvas('node.generate', id, step => step.accept({ video: true }));
 }
 function tryNode(id: string, intent: NodeTry) {
  if (intent === 'edit-timeline') { setSelectedIds([id]); void openTimeline(); return; }
  if (intent === 'edit-talk') {
   const shot = projectRef.current.shots.find(item => item.kind !== 'poster');
   if (!shot) { toast.info('先放一个视频节点，再写台词'); return; }
   setSelectedIds([shot.id]);
   setShowComposer(true);
   setComposeTab('prompt');
   toast.info('在这一镜下面的台词里写要对着镜头说的话。');
   return;
  }
  if (intent === 'edit-ads') { writeAdOpenings(); return; }
  if (intent === 'smart-edit') { setSelectedIds([id]); setSmartEditOpen(true); return; }
  if (intent === 'edit-image') {
   assetTarget.current = id;
   setSelectedIds([id]);
   setAuxiliarySelectedId('');
   fileRef.current?.click();
   return;
  }
  if (intent === 'long-video') {
   focusNodeComposer(id);
   toast.info('单段视频是 4 到 15 秒。五分钟成片要在时间线里把多段接起来。');
   return;
  }
  if (intent === 'basic-video') {
   focusNodeComposer(id);
   const shot = projectRef.current.shots.find(item => item.id === id && item.kind !== 'poster');
   if (shot?.prompt.trim()) openVideoMake(id);
   return;
  }
  if (intent === 'bridge-video') {
   focusNodeComposer(id);
   const shot = projectRef.current.shots.find(item => item.id === id && item.kind !== 'poster');
   if (shot?.takeId || shot?.image) openVideoMake(id);
   else toast.info('首尾帧用这一镜已经采用的画面当开头。先采用画面，再在下面写下视频怎么动。');
   return;
  }
  if (intent === 'hd-image') {
   const card = [...projectRef.current.characters, ...projectRef.current.scenes, ...projectRef.current.shots].find(item => item.id === id);
   const text = '提高清晰度，主体和构图保持不变。';
   if (card?.filmContinuity) {
    focusNodeComposer(id);
    toast.info('这张卡的描述在下面。当前没有单独的高清模型。');
    return;
   }
   if (card && !card.prompt.includes(text)) {
    const next = card.prompt.trim() ? `${card.prompt.trim()}\n${text}` : text;
    if (next.length <= 2000) patch(id, { prompt: next }, false);
   }
  focusNodeComposer(id);
  toast.info('已写进描述。当前没有单独的高清模型，发送时按这段要求出图。');
  return;
 }
 if (intent === 'script-write') { setSelectedIds([id]); openScript(); return; }
 if (intent === 'script-from-play') {
  setSelectedIds([projectRef.current.script.id]);
  focusNodeComposer(projectRef.current.script.id);
  setScriptSetterKey(value => value + 1);
  setScriptSeed('把这段故事写成可拍的分镜脚本。每一镜写清景别、人物、动作和台词。\n');
  toast.info('补充故事，解析设定后确认写一场。');
  return;
 }
 if (intent === 'script-from-cast') {
  setSelectedIds([projectRef.current.script.id]);
  focusNodeComposer(projectRef.current.script.id);
  const names = projectRef.current.characters.map(item => item.title.trim()).filter(Boolean);
  if (!names.length) { toast.info('还没有角色。先添加角色，再按角色写分镜脚本。'); return; }
  const cache = batchScopeRef.current;
  if (!cache || !branchId) { toast.info('正在核对当前账号和方案，请稍后再按角色写。'); return; }
  const projectId = projectRef.current.id, scriptId = projectRef.current.script.id, generation = getSessionScope().generation;
  const scopeKey = JSON.stringify(scriptSetterDraftScope({ cacheScope: cache, projectId, branchId, nodeId: scriptId }));
  const current = () => !lifetimeSignal?.aborted && conversationScopeCurrent() && generation === getSessionScope().generation && !!batchScopeRef.current && cacheScopeKey(batchScopeRef.current) === cacheScopeKey(cache) && projectRef.current.id === projectId && projectRef.current.script.id === scriptId;
  void (async () => {
   await onEnsureCard?.(scriptId); if (!current()) return;
   if (onSaveCreationBasis) await onSaveCreationBasis(); else await onSave?.();
   if (!current()) return;
   setScriptSetterCastIntent({ key: crypto.randomUUID(), scopeKey });
   setScriptSetterKey(value => value + 1);
  })().catch(() => { if (current()) toast.info('角色还没有保存完成，原输入仍保留，请稍后再试。'); });
  setScriptSeed(`根据角色${names.join('、')}，写成可拍的分镜脚本。每一镜写清谁在场、景别、动作和台词。`);
  return;
 }
 if (intent === 'write-text') { focusNodeComposer(id); return; }
 if (intent === 'text-video') {
  const source = projectRef.current.shots.find(item => item.id === id);
  const text = source?.prompt.trim() ?? '';
  if (!text) { focusNodeComposer(id); toast.info('先在下面写下这段内容'); return; }
  const node = currentGraph().find(item => item.id === id);
  addShot(node ? { x: node.position.x + node.width + 48, y: node.position.y } : undefined, text, false);
  setComposeTab('prompt');
  toast.info('视频节点在旁边，用下面的视频框生成');
  return;
 }
 if (intent === 'reverse-prompt') { focusNodeComposer(id); toast.info('先把画面说明写在下面。这里还没有单独的反推模型。'); return; }
 if (intent === 'text-music') { focusNodeComposer(id); toast.info('先把要变成音乐的话写在下面。音乐仍从音频入口做。'); return; }
 if (intent === 'audio-video') {
  focusNodeComposer(id);
  const source = projectRef.current.shots.find(item => item.id === id);
  const text = source?.prompt.trim() ?? '';
  if (!text) { toast.info('先在下面写下音频效果。当前还不能直接把音频做成视频。'); return; }
  const node = currentGraph().find(item => item.id === id);
  addShot(node ? { x: node.position.x + node.width + 48, y: node.position.y } : undefined, text, false);
  setComposeTab('prompt');
  const heard = productionRef.current?.speechOffers(id).some(offer => offer.url);
  toast.info(heard ? '视频节点在旁边。描述已经带过去。这段配音还不能作为视频的声音输入。' : '视频节点在旁边。当前视频通道还不能直接读取音频文件，描述已经带过去。');
  return;
 }
 focusNodeComposer(id);
 }
 function openDirector() {
  setPlaceMenu(null);
  setDirectorOpen(true);
 }
 function onStageDoubleClick(event: React.MouseEvent<HTMLDivElement>) {
  if (!(event.target instanceof Node) || !event.currentTarget.contains(event.target)) return;
  if ((event.target as HTMLElement).closest('.free-node, .canvas-place')) return;
  openPlaceMenu(event.clientX, event.clientY);
 }
 function onStageContextMenu(event: React.MouseEvent<HTMLDivElement>) {
  if (!(event.target instanceof Node) || !event.currentTarget.contains(event.target)) return;
  if ((event.target as HTMLElement).closest('.free-node, [data-slot=context-menu]')) return;
  event.preventDefault();
  openPlaceMenu(event.clientX, event.clientY);
 }

 const candidateGroups = Object.fromEntries([draft.script, ...draft.characters, ...draft.scenes, ...draft.shots].map(card => [card.id, production?.card(card.id).candidates ?? []]));
 const xiaopai = useXiaopaiWorkspace({
  project, branchId, selectedId: auxiliarySelectedId || primaryId, scriptOpen, editorOpen: Boolean(posterEditId), bottomInset: assistantInsets.bottom, rightInset: assistantInsets.right,
  candidateIds: Object.fromEntries(Object.entries(candidateGroups).map(([id, candidates]) => [id, candidates.map(candidate => candidate.takeId)])),
  summary:{running:summary.running,failed:summary.failed,waiting:summary.waiting},
  runIds: summary.items.flatMap(item => item.runIds), referenceIds: referenceItems.map(item=>item.assetId), version: productionVersion,
  referenceManifest: cardId => productionRef.current?.conversationReferenceManifest(cardId) ?? { kind: 'node', targetId: cardId, targetAvailable: false, references: [], attachments: [] },
  ensure:async cardId=>{await onEnsureCard?.(cardId)},
  cancelPending:()=>{if(xiaopaiGenerateBasis.current){xiaopaiGenerateBasis.current=null;pendingRef.current=null;setPendingGenerate(null)}},
  execute: async step => {
   const current = projectRef.current;
   const target = (id: string) => document.querySelector<HTMLElement>(`[data-node="${id}"]`);
   const painted = () => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve())));
   if (step.action === 'open_script') { openScript(); await painted();const element=document.querySelector<HTMLElement>('.script-editor-document');if(!element)throw new Error('not-open');return {message:'已打开剧本，正文未改动。',target:element}; }
   if (step.action === 'open_progress') { setScriptOpen(false);setProgressOpen(true); await painted();const element=document.querySelector<HTMLElement>('.progress-drawer');if(!element)throw new Error('not-open');return {message:'已打开真实制作进度。',target:element}; }
   if (step.action === 'select_card') { focusNode(step.cardId); await painted();const element=target(step.cardId);if(!element)throw new Error('not-found');return {message:`已定位「${findNode(current,step.cardId)?.title}」。`,target:element}; }
   if (step.action === 'open_editor') {
    focusNode(step.cardId);
    openNodeEditor(step.cardId, current.shots.some(card => card.id === step.cardId && card.kind === 'poster'));
    await painted();return {message:'已打开这张卡的编辑入口。',target:target(step.cardId)};
   }
   if (step.action === 'open_candidates') { focusNode(step.cardId);setWorkspaceView('assets');await painted();return {message:'已打开项目素材，可以查看这张卡的候选。',target:document.querySelector<HTMLElement>('.workspace-assets')}; }
   if (step.action === 'prepare_script') {
    openScript(); xiaopai.setExpanded(false);
    if (scriptInstruction.trim()) setXiaopaiScriptDraft({before:scriptInstruction,after:step.text});
    else setScriptInstruction(step.text);
    await painted();return {message:'写作问题已准备到原创作入口，点「发送创作指令」后才开始写作。',target:document.querySelector<HTMLElement>('.script-chat-compose')};
   }
   if (step.action === 'preview_candidate') {
    const candidate=productionRef.current?.card(step.cardId).candidates.find(item=>item.takeId===step.takeId);
    if(!candidate)throw new Error('candidate');setScriptOpen(false);setXiaopaiCandidate(candidate);return {message:'已打开候选预览，采用需要你明确点击。'};
   }
   if (step.action === 'open_delete') { if(!findNode(current,step.cardId)||step.cardId===current.script.id)throw new Error('target');setScriptOpen(false);setXiaopaiDelete(step.cardId);return {message:'删除确认已打开，最后一下需要你来按。'}; }
   if (step.action === 'cancel_run') {
    if(!productionRef.current?.summary().items.some(item=>item.runIds.includes(step.runId)))throw new Error('run');
    const run=await getRun(step.runId);if(run.scope.projectId!==current.id)throw new Error('scope');await cancelRun(run);
    return {message:'已发送指定运行的取消请求，最终状态请查看制作进度。',runIds:[run.id]};
   }
   throw new Error('unavailable');
  },
  apply: async (proposal, original) => {
   const current=projectRef.current;const node=findNode(current,proposal.cardId);const before=findNode(original,proposal.cardId);
   if(!node||!before||current.id!==original.id||node.kind==='script'||node.title!==before.title||node.prompt!==before.prompt)throw new Error('stale');
   if(proposal.kind==='edit') {
    const next=updateNode(current,proposal.cardId,{title:proposal.title,prompt:proposal.prompt});commit(next);
    const saved=await onSave?.();const persisted=saved&&findNode(saved,proposal.cardId);
    if(!persisted||persisted.title!==proposal.title||persisted.prompt!==proposal.prompt)throw new Error('save');
    return {message:'文字已保存，可以从画布撤销。',target:document.querySelector<HTMLElement>(`[data-node="${proposal.cardId}"]`)};
   }
   if(blockedRef.current||!productionRef.current)throw new Error('unavailable');
   const goal=imagePrompt(current,proposal.cardId);if(!goal)throw new Error('empty');
   if(proposal.count>1) {
    const pending=pendingImageGeneration([proposal.cardId],proposal.count);
    xiaopaiGenerateBasis.current=JSON.stringify({count:pending.count,source:xiaopaiSource(proposal.cardId)});
    setScriptOpen(false);pendingRef.current=pending;setPendingGenerate(pending);return {message:'已打开原有数量确认，确认后才开始制作。'};
   }
   const producer=productionRef.current; const referenceSnapshot=structuredClone(producer.references()); const version=producer.version; const referencePlan=producer.planImageReferences(proposal.cardId,node.prompt,true);
   await assertCurrentProjectReferences(current.id,branchId!,referenceSnapshot);
   if(projectRef.current!==current||productionRef.current!==producer||producer.version!==version)throw new Error('工程或参考已变化，请重新确认。');
   const receipts=await producer.generate({cardId:proposal.cardId,goal,size:imageSize(current.ratio,node.kind),referenceAssetIds:referencePlan.assetIds,referenceSnapshot:referencePlan.sourceSnapshot,count:proposal.count});
   const accepted=receipts.filter((row):row is NonNullable<typeof row>=>Boolean(row));
   if(accepted.length!==proposal.count) return {message:`已核实提交 ${accepted.length} 项，其余项需在制作进度核对；没有自动重试。`,runIds:accepted.map(row=>row.id)};
   return {message:`${accepted.length} 张图已提交，完成后会进入这张卡的候选。`,runIds:accepted.map(row=>row.id)};
  },
 });
 const handledHelpNavigation = useRef('');
 useEffect(() => {
  const request = helpNavigationRequest;
  if (!request || request.projectId !== project.id || request.branchId !== branchId || handledHelpNavigation.current === request.id) return;
  handledHelpNavigation.current = request.id;
  if (request.target !== 'script') { scriptOpenRef.current = false; setScriptOpen(false); }
  if (request.target !== 'history') setGenerationOpen(false);
  if (request.target !== 'progress') setProgressOpen(false);
  if (request.target !== 'shortcuts') setHelp(false);
  if (request.target !== 'timeline' && timelineRef.current) closeTimeline();
  if (request.target === 'workflow') {setWorkspaceView('workflow');if(request.entityId)focusNode(request.entityId,()=>projectRef.current.id===request.projectId&&!lifetimeSignal?.aborted&&!(isSuspended?.()??suspendedRef.current));}
  else if (request.target === 'storyboard') setWorkspaceView('dialogue');
  else if (request.target === 'assets') setWorkspaceView('assets');
  else if (request.target === 'records') setWorkspaceView('activity');
  else if (request.target === 'script') { scriptOpenRef.current = true; setScriptOpen(true); }
  else if (request.target === 'history') setGenerationOpen(true);
  else if (request.target === 'progress') setProgressOpen(true);
  else if (request.target === 'shortcuts') setHelp(true);
  else if (request.target === 'timeline' && request.timeline) {
   timelineRequest.current += 1; timelineRef.current = true;
   setTimelineView(request.timeline); setTimelineBusy(false); setTimelineOpen(true);
   if(request.location&&resolveTimelineUsageLocation(request.timeline,request.location))setTimelineLocation({...request.location,requestId:request.id});
   setPreview(false); setPlaying(false);
  }
 }, [helpNavigationRequest]);
 function closeTimeline() {
  timelineRequest.current += 1;
  timelineRef.current = false;
  setTimelineLocation(null);
  setTimelineOpen(false);
  setTimelineView(null);
  setPlayheadShot(null);
  setTimelineBusy(false);
 }
 closeTimelineRef.current = closeTimeline;
 async function locateTraceUsage(location: TimelineUsageLocation) {
  const origin = runTrace;
  const current = () => runTraceRef.current === origin && traceIsCurrent(origin);
  if (!current() || !onReadFilm) throw new Error('原任务范围已改变，请重新读取关联。');
  const next = await onReadFilm();
  if (!current()) throw new Error('已离开原任务，没有切换剪辑位置。');
  if (!next || !resolveTimelineUsageLocation(next, location)) throw new Error('此片段已变化，请刷新原任务关联后重新定位。');
  timelineRequest.current += 1;
  timelineRef.current = true;
  setTimelineView(next); setTimelineBusy(false); setWorkspaceView('workflow'); setTimelineOpen(true); setPreview(false); setPlaying(false);
  setTimelineLocation({ ...location, requestId: crypto.randomUUID() });
  setRunTrace(null);
 }
 async function assembleTimeline() {
  if (!onAssembleFilm || timelineBusy) return;
  const request = timelineRequest.current;
  setTimelineBusy(true);
  try {
   const next = await onAssembleFilm(() => request === timelineRequest.current && timelineRef.current && !lifetimeSignal?.aborted && !(isSuspended?.() ?? suspendedRef.current));
   if (request !== timelineRequest.current) return;
   if (!next) { toast.error('时间线没有写上，可以再试一次'); return; }
   setTimelineView(next);
  } catch (error) {
   if (request === timelineRequest.current) toast.error(error instanceof Film600CoverageError ? error.message : '时间线没有写上，可以再试一次');
  } finally { if (request === timelineRequest.current) setTimelineBusy(false); }
 }
 async function openTimeline() {
  if (timelineRef.current) return;
  if (!onReadFilm) { toast.error('时间线暂时无法读取，请刷新后再试'); return; }
  const request = timelineRequest.current + 1;
  timelineRequest.current = request;
  timelineRef.current = true;
  setTimelineOpen(true);
  setTimelineBusy(true);
  setPreview(false);
  setPlaying(false);
  try {
   const next = await onReadFilm();
   if (request !== timelineRequest.current) return;
   if (!next) {setTimelineView(null);setPlayheadShot(null);toast.error('时间线没有读到，可在此重新读取原时间线');return;}
   setTimelineView(next);
  } catch (error) {
   if (request !== timelineRequest.current) return;
   setTimelineView(null);
   setPlayheadShot(null);
   toast.error(error instanceof Film600CoverageError ? error.message : '时间线没有读到，请刷新后再试');
  } finally {
   if (request === timelineRequest.current) setTimelineBusy(false);
  }
 }
 useEffect(() => {
  const scope = JSON.stringify(viewScope);
  if (viewHydrated !== scope || restoredTimelineScope.current === scope) return;
  restoredTimelineScope.current = scope;
  if (viewDraft.client.getSnapshot().value?.timelineOpen && !timelineRef.current) void openTimeline();
 }, [viewHydrated, viewDraft.client]);
 useEffect(() => () => { timelineRequest.current += 1; timelineRef.current = false; restoredTimelineScope.current = ''; }, [project.id, branchId]);
 return <main ref={workspaceRoot} data-draft-scroll="workbench" data-view={workspaceView} className={`free-workspace workspace-v2${initialView ? ' workspace-start' : ''}${workspaceView === 'workflow' && !narrow ? (chatDocked ? ' chat-dock' : ' chat-float') : ''}${workspaceView === 'dialogue' ? ' workspace-dialogue' : ''}${workspaceView === 'workflow' ? ' workspace-workflow' : ''}${workspaceView === 'workflow' && !chatOpen ? ' chat-collapsed' : ''}${narrow && workspaceView === 'dialogue' ? ` is-mobile-${canvasStart ? 'chat' : mobilePane}` : ''}${workspaceView === 'dialogue' && !canvasStart && !narrow && assetsCollapsed ? ' assets-collapsed' : ''}${assetPreview && workspaceView === 'dialogue' && !canvasStart ? ' asset-preview' : ''}${descriptionActive ? ' workspace-description-active' : ''}${timelineOpen ? ' timeline-open' : ''}${assetDrawer ? ' asset-drawer-open' : ''}`}>
  {(viewDraft.snapshot.error||positionError)&&<p role="alert" style={{position:"absolute",top:8,left:16,zIndex:40}}>{viewDraft.snapshot.error||positionError}</p>}
  <ImageBatchRecovery key={`${draft.id}:${branchId ?? ''}:${batchScopeKey ?? 'unverified'}`} production={production} />
  <div className="workspace-main">
  <div ref={stage} style={{ visibility: workspaceView === 'workflow' ? 'visible' : 'hidden' }} aria-hidden={workspaceView !== 'workflow'} className={`free-stage ${tool === 'hand' || space ? 'pan-mode' : ''}${linkLine ? ' is-linking' : ''}${gesture === 'pan' ? ' is-panning' : ''}${gesture === 'node' ? ' is-dragging' : ''}${gesture === 'marquee' ? ' is-selecting' : ''}`} onPointerDown={beginPan} onPointerMove={movePointer} onPointerUp={endPointer} onPointerCancel={endPointer} onDoubleClick={onStageDoubleClick} onContextMenu={onStageContextMenu} onDragOver={event => event.preventDefault()} onDrop={dropFiles}>
   <CanvasDotField pan={pan} zoom={zoom} active={workspaceView === 'workflow'} tone={canvasStart && !descriptionActive ? 'start' : 'work'} />
   <div className="canvas-world" aria-hidden={canvasStart || undefined} style={{ visibility: canvasStart ? 'hidden' : undefined, transform: `translate(${pan.x}px, ${pan.y}px) scale(${zoom / 100})` }}>
    <svg className="graph-edges" aria-hidden="true">
     {restingEdges.map(edge => {
      const from = shownById.get(edge.from);
      const to = shownById.get(edge.to);
      if (!from || !to) return null;
      const anchors = facingAnchors(from, to);
      return <path key={`rest-${edge.from}-${edge.to}`} className="is-resting" d={edgePath(anchors.start, anchors.end)} />;
     })}
     {edges.map(edge => {
      const from = shownById.get(edge.from);
      const to = shownById.get(edge.to);
      if (!from || !to) return null;
      const anchors = facingAnchors(from, to);
      return <path key={`${edge.from}-${edge.to}`} d={edgePath(anchors.start, anchors.end)} />;
     })}
     {linkLine && <path className="link-preview" d={edgePath(linkLine.from, linkLine.to)} />}
    </svg>
    {marquee && <div className="canvas-marquee" style={((box) => ({ left: box.x, top: box.y, width: box.w, height: box.h }))(boxFromPoints(marquee.from, marquee.to))} />}
    {guides.map(guide => guide.axis === 'x'
     ? <div key={`x-${guide.at}`} className="canvas-align-x" style={{ left: guide.at, top: guide.from, height: Math.max(1, guide.to - guide.from) }} />
     : <div key={`y-${guide.at}`} className="canvas-align-y" style={{ top: guide.at, left: guide.from, width: Math.max(1, guide.to - guide.from) }} />)}
    {shown.map(node => {
     const item = renderIndex.shots.get(node.id);
     const actionIds = idsFor(node.id);
     const batchCount = removableCanvasCount(renderIndex.removable, actionIds);
     return <CanvasNode
      key={node.id}
      node={node}
      active={liveIds.includes(node.id) && node.id === selectedNode.id}
      located={node.id === locatedId}
      picked={(liveIds.includes(node.id) && node.id !== selectedNode.id) || hoverIds.includes(node.id)}
      dropTarget={linkTarget === node.id}
      reject={linkReject === node.id}
      dragging={dragIds.includes(node.id)}
      ratio={draft.ratio}
      tab={node.id === selectedNode.id ? composeTab : undefined}
      job={jobs[node.id]}
      onCancel={() => cancelJob(node.id)}
      linked={linkedCards(node)}
      duration={item?.kind === 'poster' ? undefined : item?.duration}
      canDelete={batchCount > 0}
      deleteLabel={batchCount > 1 ? `删除 ${batchCount} 个节点` : '删除'}
      canCopy={batchCount > 0}
      canPaste={clipboardReady}
      onPointerDown={event => beginNode(event, node)}
      onPointerMove={movePointer}
      onPointerUp={endPointer}
      onSelect={() => { if (tool === 'hand' || space) return; setShowComposer(true); }}
      onDoubleClick={event => { event.preventDefault(); event.stopPropagation(); openNodeEditor(node.id, !!item?.kind && item.kind === 'poster'); }}
      onOpenEditor={() => openNodeEditor(node.id, !!item?.kind && item.kind === 'poster')}
      onUnlink={item && item.kind !== 'poster' ? cardId => {
       const next = toggleNodeLink(projectRef.current, node.id, cardId);
       if (next === projectRef.current) return;
       commit(next);
       toast.success('已解除关联');
      } : undefined}
      onGenerate={() => generate(node.id)}
      poster={item?.kind === 'poster'}
      face={item?.kind === 'poster' && !item.image ? boardFace(item.layout) : null}
      audioClip={item && isAudioNode({ title: item.title, poster: item.kind === 'poster' }) ? (() => { const offers = production?.speechOffers(node.id) ?? []; const offer = offers.find(row => row.selected && row.url) ?? offers.find(row => row.url); return offer?.url ? { url: offer.url, durationMs: offer.durationMs } : null; })() : null}
      editBlocked={item?.kind === 'poster' ? editBlocked : undefined}
      onRepaint={() => openRepaint(node.id)}
      stillFrame={!!item && !isTextNode({ title: item.title, poster: item.kind === 'poster' }) && !isAudioNode({ title: item.title, poster: item.kind === 'poster' }) && stillFrameOffered({ poster: item.kind === 'poster', takeId: item.takeId, capabilities })}
      onStillFrame={() => { void placeStill(node.id); }}
      onAgent={() => { setSelectedIds([node.id]); setAuxiliarySelectedId(''); setComposeTab('agent'); setDescriptionActive(false); setChatOpen(true); setAssistantFocus(value => value + 1); setShowComposer(true); setComposerFocus(value => value + 1); }}
      onPrompt={() => openDescription(node.id)}
      onRelations={() => setRelationEntityId(node.id)}
      relationRelated={relationNeighbors.includes(node.id)}
      onReference={() => { assetTarget.current = node.id; setSelectedIds([node.id]); setChooseAsset(true); }}
      onDuplicate={() => duplicateNode(node.id)}
      onCopyNodes={() => copySelection(actionIds)}
      onPasteNodes={() => pasteClipboard()}
      onDelete={() => removeNode(node.id)}
      onCopyPrompt={() => { void copyPrompt(node.id); }}
      onClearImage={() => clearPicture(node.id)}
      onLinkStart={beginLink}
      wires={(draft.script.scriptStudio?.sequence ?? []).flatMap(link => {
       const other = link.from === node.id ? link.to : link.to === node.id ? link.from : '';
       if (!other) return [];
       return [{ id: other, title: displayTitle(renderIndex.graph.get(other)?.title ?? '') || '节点' }];
      })}
      onUnwire={otherId => { const next = unlinkSequence(projectRef.current, node.id, otherId); if (next !== projectRef.current) { commit(next); toast.success('已断开连线'); } }}
      onTry={intent => tryNode(node.id, intent)}
      view={production?.card(node.id)}
      takeId={cardTakeId(node.id)}
      isOld={candidate => imageCandidateReadiness(draft, node.id, candidate.prompt).old}
      onAdopt={adoptCandidate}
      onOpenRun={openRunTrace}
      onRetryFailed={() => retryFailed(node.id)}
      onCancelRuns={() => cancelRuns(node.id)}
      generateBlocked={generateBlocked}
      uploading={uploadingIds.includes(node.id)}
      timelineActive={timelineOpen && playheadShot === node.id && item?.kind !== 'poster'}
     />;
    })}
    <AuxiliaryCanvas projectId={draft.id} version={productionVersion} zoom={zoom} selectedId={auxiliarySelectedId} onSelect={id => { setSelectedIds([]); setAuxiliarySelectedId(id); setDescriptionActive(false); }} onOpenAnchor={id => { setAnchorSelectionId(id); setWorkspaceView('anchors'); }} onNodes={receiveAuxiliaryNodes} onRefresh={onRefresh} targets={graph} />
   </div>
  </div>
  {(workspaceView === 'assets' || (workspaceView === 'dialogue' && !canvasStart)) && <WorkspaceAssets variant={workspaceView === 'dialogue' ? 'rail' : 'page'} railCollapsed={workspaceView === 'dialogue' && !narrow && assetsCollapsed} onToggleRail={workspaceView === 'dialogue' && !narrow ? () => setAssetsCollapsed(value => !value) : undefined} project={draft} candidates={candidateGroups} cancelledRunIds={Object.fromEntries(Object.keys(candidateGroups).map(id => [id, production?.card(id).cancelledRunIds ?? []]))} selectedId={selectedNode.id} locatedId={locatedId} onFocus={focusNode} onAdopt={adoptCandidate} onOpenScript={openScript} onOpenPoster={setPosterEditId} onRefresh={onRefresh} onPreviewChange={setAssetPreview} ratio={draft.ratio} onRatio={ratio => commit({ ...projectRef.current, ratio, updatedAt: Date.now() })} onCompose={submitMedia} canDictate={canDictate} />}
  {workspaceView === 'workflow' && liveIds.length > 0 && !canvasStart && !selectedAuxiliary && !descriptionActive && !assetDrawer && (!narrow || !chatOpen) && <NodePrompt nodeId={selectedNode.id} title={selectedMeta.title} kind={selectedMeta.kind} onLocate={locateMention} canDictate={canDictate} layoutToken={`${pan.x}:${pan.y}:${zoom}:${positions[selectedNode.id]?.x ?? ''}:${positions[selectedNode.id]?.y ?? ''}`} onGenerate={() => generate(selectedNode.id)} generateBlocked={generateBlocked} quoteLabel={directQuoteKey && imageQuote ? generationQuoteLabel(imageQuote) : null} quotePending={!!directQuoteKey && imageQuoteLoading} quoteBlocked={directQuoteKey ? imageQuoteError : null} onOpenScript={openScript} updatedAt={draft.updatedAt} onUpload={selectedMeta.kind === 'script' ? undefined : () => { assetTarget.current = selectedNode.id; setChooseAsset(true); }} onDuplicate={() => duplicateNode(selectedNode.id)} onCopy={() => { void copyPrompt(selectedNode.id); }} onClear={selectedMeta.image && selectedMeta.kind !== 'script' ? () => clearPicture(selectedNode.id) : undefined} onStill={shot && shot.id === selectedNode.id && stillFrameOffered({ poster: shot.kind === 'poster', takeId: shot.takeId, capabilities }) ? () => { void placeStill(selectedNode.id); } : undefined} onRepaint={selectedIsPoster && nodeStudio === 'image' ? () => openRepaint(selectedNode.id) : undefined} repaintBlocked={selectedIsPoster && nodeStudio === 'image' ? editBlocked : null} onOpenStoryboard={() => setWorkspaceView('dialogue')} poster={selectedShot?.kind === 'poster'} text={isTextNode({ title: selectedShot?.title, poster: selectedShot?.kind === 'poster' })} textModel={capabilities?.find(item => item.id === 'text.generate' && item.available)?.model} scriptAsk={scriptSeed} scriptBusy={scriptBusy} scriptSetterKey={scriptSetterKey} scriptSetterCastIntent={scriptSetterCastIntent} scriptSetterPendingRunId={pendingScriptSetterRun()} onScriptSetterRecover={recoverScriptSetterForNode} onScriptFromCast={() => tryNode(draft.script.id, 'script-from-cast')} scriptSetterContext={verifiedCacheScope && branchId ? { cacheScope: verifiedCacheScope, projectId: draft.id, branchId, nodeId: draft.script.id, characters: production?.scriptSetterCharacters?.() ?? [] } : null} onScriptSetterPreview={previewScriptSetterForNode} onScriptSetterSubmit={submitScriptSetterForNode} onScriptAsk={text => { void sendScriptInstruction(text); }} image={selectedMeta.image} links={nodeLinks} ratio={draft.ratio} onRatio={ratio => commit({ ...projectRef.current, ratio, updatedAt: Date.now() })} count={count} onCount={chooseCount} projectStyle={draft.style} onProjectStyle={style => commit({ ...projectRef.current, style, updatedAt: Date.now() })} styleLocked={!!selectedContinuity} movement={nodeStudio === 'video' ? selectedShot?.filmContinuity?.kind === 'shot' ? selectedShot.filmContinuity.camera.movement : selectedShot?.movement : undefined} onMovement={nodeStudio === 'video' && selectedShot ? value => patchFilmMovement(selectedShot.id, value) : undefined} duration={nodeStudio === 'video' ? selectedShot?.duration : undefined} onDuration={nodeStudio === 'video' && selectedShot ? seconds => patch(selectedShot.id, { duration: seconds }) : undefined} suggestion={selectedSession.proposal?.prompt} onUseSuggestion={() => { void applyWorkspaceProposal(selectedNode.id); }} onOpenTimeline={selectedShot && (selectedShot.kind !== 'poster' || isEditNode({ title: selectedShot.title, poster: selectedShot.kind === 'poster' })) ? () => { void openTimeline(); } : undefined} notes={selectedShot?.notes ?? ''} onNotes={selectedShot ? value => patch(selectedShot.id, { notes: value }, false) : undefined} referencePicking={audioRefFor === selectedNode.id} onReferencePick={() => setAudioRefFor(current => current === selectedNode.id ? null : selectedNode.id)} mentions={shown.filter(node => node.id !== selectedNode.id).map(node => ({ id: node.id, title: displayTitle(node.title) || '未命名', kind: nodeLabels[node.kind] }))} audioOutput={audioNote(selectedShot?.notes)} onAudioOutput={next => { if (selectedShot && isAudioNode({ title: selectedShot.title, poster: selectedShot.kind === 'poster' })) patch(selectedShot.id, { notes: writeAudioNote(selectedShot.notes, next) }, false); }} speechReady={!speechBlocked(capabilities)} onDispatch={submitMedia} valueLimit={selectedContinuity?.kind === "shot" ? 160 : selectedContinuity ? 180 : undefined} valueHint={selectedContinuity?.kind === "shot" ? "此处只改运镜；角色、动作和起止状态在镜头连续性中编辑。" : selectedContinuity?.kind === "character" ? "此处修改角色身份与材质；轮廓、脸眼和配色在角色造型约束中编辑。" : selectedContinuity?.kind === "scene" ? "此处修改空间布局；灯具位置与状态在场景布局约束中编辑。" : undefined} continuity={(() => { const card = [...draft.characters, ...draft.scenes, ...draft.shots].find(item => item.id === selectedNode.id); return card?.filmContinuity ? <FilmContinuityEditor nodeId={card.id} value={card.filmContinuity} project={draft} onSave={(value, metadata) => patch(card.id, { ...metadata, filmContinuity: value })} /> : undefined; })()} value={selectedContinuity?.kind === 'shot' ? selectedContinuity.camera.movement : selectedContinuity?.kind === 'character' ? selectedContinuity.identity : selectedContinuity?.kind === 'scene' ? selectedContinuity.layout : selectedMeta.prompt} onChange={value => patchFilmText(selectedNode.id, value)} />}
  {workspaceView === 'anchors' && <WorkspaceAnchors project={draft} selectedId={anchorSelectionId || selectedNode.id} initialTargetId={anchorTargetId || selectedNode.id} branchId={branchId ?? ''} onBeforeMutation={async () => { await onSave?.(); }} onRefresh={onRefresh} onFocus={focusNode} />}
  {workspaceView === 'activity' && <WorkspaceActivity projectId={draft.id} branchId={branchId ?? ''} onOpenRun={openRunTrace} onFocus={focusNode} onSave={onSaveCreationBasis} onOpenProject={onOpenCreationProject} />}
  {workspaceView === 'workflow' && <>
   {canvasStart && <CanvasStart onImage={() => placeStartNode('image')} onVideo={() => placeStartNode('video')} onAudio={() => placeStartNode('audio')} onScript={() => placeStartNode('script')} onEdit={() => placeStartNode('edit')} />}
   <button type="button" className="canvas-asset-toggle" aria-pressed={assetDrawer} aria-label="资产管理" onClick={() => setAssetDrawer(open => !open)}><Images size={16} /><span className="canvas-asset-toggle-label">资产管理</span></button>
   <CanvasAssetDrawer open={assetDrawer} project={draft} candidates={candidateGroups} selectedId={selectedNode.id} selectedIds={liveIds} canvasStart={canvasStart} queryFocus={assetQueryFocus} onClose={() => setAssetDrawer(false)} onFocus={id => { if (audioRefFor) { if (id !== audioRefFor) citeAudioReference(id); return; } focusNode(id); }} onDelete={id => deleteSelection([id])} onCopy={() => copySelection(liveIds)} onPaste={() => pasteClipboard()} canPaste={clipboardReady} onDeleteSelected={() => deleteSelection(liveIds)} onOpenLibrary={() => { setAssetDrawer(false); setWorkspaceView('assets'); }} onInspect={() => { setAssetDrawer(false); xiaopai.openPersonal(true); }} />
   <CanvasToolDock tool={tool} onTool={setTool} onAdd={addFromMenu} extras={<><span /><button type="button" className={generationOpen ? 'selected-tool' : ''} aria-label="生成历史" title="生成历史" onClick={() => setGenerationOpen(true)}><History size={16} /></button><button type="button" className={looksOpen ? 'selected-tool' : ''} aria-label="角色造型" title="角色造型" onClick={() => setLooksOpen(true)}><UserRound size={16} /></button><button type="button" ref={shortcutTrigger} className={help ? 'selected-tool' : ''} aria-label="画布快捷键" aria-haspopup="dialog" aria-expanded={help} title="快捷键" onClick={() => setHelp(open => !open)}><Keyboard size={16} /></button><CanvasHelpMenu onTutorial={() => setTutorialOpen(true)} onShortcuts={() => setHelp(true)} onActivity={canvasStart ? () => setWorkspaceView('activity') : undefined} /></>} />
   <CanvasZoom zoom={zoom} onZoom={changeZoom} onFit={fitCanvas} />
   {liveIds.length > 1 && <CanvasSelectionBar
    count={liveIds.length}
    onAlign={alignNow}
    onDistribute={distributeNow}
    onCopy={() => copySelection(selectedRef.current)}
    onPaste={() => pasteClipboard()}
    canPaste={clipboardReady}
    onDelete={() => deleteSelection(selectedRef.current)}
    onClear={() => setSelectedIds([])}
   />}
   {placeMenu && <CanvasPlaceMenu x={placeMenu.x} y={placeMenu.y} onPick={action => {
    const menu = placeMenu;
    setPlaceMenu(null);
    const source = menu.fromId ? currentGraph().find(node => node.id === menu.fromId) : undefined;
    const beside = action === 'image' || action === 'text' || action === 'video' || action === 'scene' || action === 'audio';
    let at = menu.world;
    if (source && menu.side && beside) {
     const width = action === 'scene' ? NODE_SIZE.scene.width : shotNodeSize(projectRef.current.ratio).width;
     const gap = 80;
     const left = menu.side === 'right' ? source.position.x + source.width + gap : source.position.x - width - gap;
     at = { x: left + width / 2, y: source.position.y + (action === 'image' || action === 'text' || action === 'audio' ? 40 : 20) };
    }
    const created = addFromMenu(action, at);
    if (created && source) {
     const forward = menu.side === 'left' ? linkSequence(projectRef.current, created, source.id) : linkSequence(projectRef.current, source.id, created);
     const linked = canLinkNodes(forward, source.id, created) ? toggleNodeLink(forward, source.id, created) : forward;
     if (linked !== projectRef.current) commit(linked);
    }
   }} onClose={() => setPlaceMenu(null)} />}
  </>}
  {timelineOpen && <FilmTimeline key={timelineScopeKey} locationRequest={timelineLocation} lifetimeSignal={lifetimeSignal} isPlaybackCurrent={()=>timelineRef.current&&!lifetimeSignal?.aborted&&!(isSuspended?.()??suspendedRef.current)&&projectRef.current.id===project.id} draftScope={[session.workspace.id,session.user.id,draft.id,branchId||'local','timeline']} view={timelineView} shots={draft.shots} candidates={timelineCandidates} busy={timelineBusy} commandScope={branchId ? { workspaceId: session.workspace.id, actorId: session.user.id, projectId: draft.id, branchId } : undefined} onRecovered={async () => { const request = timelineRequest.current; const next = await onReadFilm?.(); if (request === timelineRequest.current && next) setTimelineView(next); }} onAssemble={onAssembleFilm ? assembleTimeline : undefined} apiRef={timelineApi} onClose={closeTimeline} onShot={setPlayheadShot} onExport={() => setFilmExportOpen(true)} readOnly={navigationOnly} onSubtitles={async captionCount => { if (!branchId) return; const request = timelineRequest.current; await downloadFilmSubtitles({ projectId: projectRef.current.id, branchId, captionCount, workspaceId: session.workspace.id, userId: session.user.id }, () => request === timelineRequest.current && !lifetimeSignal?.aborted && !(isSuspended?.() ?? suspendedRef.current)); }} onEdit={async commands => {
   if (!onEditFilm) throw new Error('时间线暂时无法保存，请刷新后再试');
   const request = timelineRequest.current;
   setTimelineBusy(true);
   try {
    const next = await onEditFilm(commands, () => request === timelineRequest.current && timelineRef.current && !lifetimeSignal?.aborted && !(isSuspended?.() ?? suspendedRef.current));
    if (request !== timelineRequest.current) throw new Error('时间线已关闭或切换，请重新打开核对');
    if (!next) throw new Error('时间线没有回读到，请刷新核对原修改');
    setTimelineView(next);
   } catch (error) {
    if (request === timelineRequest.current) toast.error('时间线没有写上，请核对原记录后再试');
    throw error;
   }
   finally { if (request === timelineRequest.current) setTimelineBusy(false); }
  }} />}
  </div>

  <div className="workspace-header">
  <div className="workspace-navigation" role="group" aria-label="画布与显示方式">
  <div className="workspace-view-switch" role="tablist" aria-label="画布显示方式">
   <button type="button" role="tab" aria-label="工作流" title="工作流" aria-selected={workspaceView === 'workflow'} onClick={() => setWorkspaceView('workflow')}><Workflow size={13} /><span>工作流</span></button>
   <button type="button" role="tab" aria-label="故事板" title="故事板" aria-selected={workspaceView === 'dialogue'} onClick={() => { if (narrow) setMobilePane('chat'); setWorkspaceView('dialogue'); }}><PanelsTopLeft size={13} /><span>故事板</span></button>
  </div>
  {!canvasStart && <CanvasBoardSwitch boards={canvasBoards(draft)} activeId={activeCanvasId(draft)} onSelect={id => { const next = selectCanvas(projectRef.current, id); if (next !== projectRef.current) { commit(next); setSelectedIds([]); } }} onAdd={() => { const next = addCanvas(projectRef.current); if (!next) { toast.info('最多 12 张画布'); return; } commit(next); setSelectedIds([]); }} />}
  {narrow && !canvasStart && <><button type="button" className="workspace-mobile-extra" aria-label="故事板项目素材" title="项目素材" aria-pressed={workspaceView === 'dialogue' && mobilePane === 'assets'} onClick={() => { setMobilePane('assets'); setWorkspaceView('dialogue'); }}><Images size={17} /></button><button type="button" className="workspace-mobile-extra" aria-label="创作记录" title="创作记录" aria-pressed={workspaceView === 'activity'} onClick={() => setWorkspaceView('activity')}><History size={17} /></button></>}
  </div>
  <div className="workspace-view-extra" role="tablist" aria-label="更多工作区">
   <button type="button" role="tab" aria-selected={workspaceView === 'assets'} aria-label="项目素材" onClick={() => setWorkspaceView('assets')}><Images size={15} /></button>
   <button type="button" role="tab" aria-selected={workspaceView === 'anchors'} aria-label="创作锚点" onClick={() => { setAnchorTargetId(''); setWorkspaceView('anchors'); }}><Layers3 size={15} /></button>
   {selectedMeta.kind === 'shot' && !selectedIsPoster && <button type="button" role="tab" aria-selected={workspaceView === 'anchors' && anchorTargetId === selectedNode.id} aria-label="本镜道具参考" title="本镜道具参考" onClick={() => { setAnchorSelectionId(''); setAnchorTargetId(selectedNode.id); setWorkspaceView('anchors'); }}><Package size={15} /></button>}
   <button type="button" role="tab" aria-selected={workspaceView === 'activity'} aria-label="创作记录" onClick={() => setWorkspaceView('activity')}><History size={15} /></button>
  </div>

  <CanvasProjectBar
   title={draft.title}
   onBack={onBack}
   onHome={onHome}
   onCreate={onCreateProject}
   onDelete={onDeleteProject}
   onTitle={title => publish({ ...projectRef.current, title, updatedAt: Date.now() })}
   onSettings={() => setSettings(true)}
   onModules={() => setModules(true)}
   onArrange={() => { commit(arrangePipeline(draft)); setPositions({}); requestAnimationFrame(() => { positionsRef.current = {}; fitCanvas(); }); }}
   onUndo={undo}
   onRedo={redo}
   canUndo={historyTick >= 0 && undoStack.current.length > 0}
   canRedo={redoStack.current.length > 0}
   onGenerateEmpty={generateEmpty}
   onHelp={() => setHelp(true)}
   onTutorial={() => setTutorialOpen(true)}
   onImport={() => importRef.current?.click()}
   onArchiveImport={onImportArchive}
   onExport={exportProject}
  />
  <CanvasTopActions progress={<>{branchId && <button type="button" className="personal-agent-canvas-entry" aria-label="项目协作" title="项目协作 · 分工、固定成果与智能体协助" onClick={() => setTeamOpen(true)}><Users size={17} /></button>}{branchId && <MethodReuseCenterLauncher projectId={draft.id} draftScope={[session.workspace.id,session.user.id,draft.id,"method-reuse"]} readOnly={navigationOnly || !["owner","editor"].includes(session.role)} disabled={suspended}/>} {branchId && <button type="button" className="personal-agent-canvas-entry" aria-label="交付工作台" title="交付工作台 · 规格、审核与固定包" onClick={() => setDeliveryOpen(true)}><Package size={17} /></button>}{onReadFilm && <button type="button" className="personal-agent-canvas-entry" aria-label="剪辑时间线" title="剪辑时间线 · 原制作素材、片段与成片" onClick={() => { void openTimeline(); }}><Scissors size={17} /></button>}{draft.kind === 'image' && onProductVisual && <button type="button" className="personal-agent-canvas-entry" aria-label="商品视觉包" title="商品视觉包 · 原图、背景比较、逐张检查与工程包" onClick={onProductVisual}><Package size={17} /></button>}<FunctionHelp topic={workspaceView === 'assets' ? 'project-assets' : workspaceView === 'anchors' ? 'references' : workspaceView === 'activity' ? 'creation-records' : workspaceView === 'dialogue' ? 'storyboard' : 'canvas'} compact className="personal-agent-canvas-entry" onOpen={onHelp} />{onUseCreationSkill&&<Select value="" onValueChange={id=>{if(isCreationSkillId(id))onUseCreationSkill(id)}}><SelectTrigger aria-label="运行创作技能" className="secondary-button" style={{width:'auto',fontSize:12}}><SelectValue placeholder="创作技能"/></SelectTrigger><SelectContent className="canvas-menu">{creationSkillIds.map(id=><SelectItem key={id} value={id}>{creationSkillName(id)}</SelectItem>)}</SelectContent></Select>}{(draft.kind === 'agent' || draft.kind === 'video') && <button type="button" className="personal-agent-canvas-entry" aria-label="制作短剧" title="制作短剧 · 首帧、视频、配音与交付" onClick={() => { setFilmProductionSelection(undefined); setFilmProductionOpen(true); }}><Clapperboard size={17} /></button>}<button type="button" className="personal-agent-canvas-entry" aria-label="打开个人智能体工作区" title="小拍 · 当前项目与选中对象" onClick={() => xiaopai.openPersonal()}><Sparkles size={17} /></button><ProgressPill summary={summary} onOpen={() => setProgressOpen(true)} /></>} onPreview={() => { if (draft.kind === 'video' || draft.kind === 'agent') { void openTimeline(); return; } setPreview(true); setPlaying(false); setElapsed(0); }} onExport={() => { if (draft.kind === 'video' || draft.kind === 'agent') { void openTimeline(); return; } exportProject(); }} />
  </div>
  {!suspended && !navigationOnly && (workspaceView === 'workflow' || workspaceView === 'dialogue') && liveIds.length > 0 && !canvasStart && !selectedAuxiliary && !assetDrawer && !descriptionActive && <NodeRelationsButton title={selectedMeta.title} onClick={() => { if (!isSuspended?.()) setRelationEntityId(selectedNode.id); }} />}
  {!suspended && !navigationOnly && relationEntityId && <NodeRelationsPanel key={`${draft.id}:${branchId ?? ''}:${relationEntityId}`} projectId={draft.id} branchId={branchId ?? ''} entityId={relationEntityId} locatableIds={shown.map(node => node.id)} onLocate={locateMention} onRelatedIds={setRelationNeighbors} isSuspended={() => isSuspended?.() ?? suspendedRef.current} onClose={() => { setRelationEntityId(null); setRelationNeighbors([]); }} />}
  {audioRefFor && <AudioReferenceBanner onAssets={() => setAssetDrawer(true)} onBack={() => { const id = audioRefFor; setAudioRefFor(null); setAssetDrawer(false); focusNode(id); }} onClose={() => { setAudioRefFor(null); setAssetDrawer(false); }} />}
  {filmProductionOpen && branchId && onSave && onRefresh && onAdoptSpeech && <FilmProduction initialSelection={filmProductionSelection} project={draft} branchId={branchId} capabilities={capabilities ?? []} production={production} onClose={() => setFilmProductionOpen(false)} onRecoverFilmPlan={onRecoverFilmPlan} onRetryFilmPlan={onRetryFilmPlan} onContinueFilmPlan={onContinueFilmPlan} onRepairFilmPlan={onRepairFilmPlan} onRebuildFilmPlan={onRebuildFilmPlan} onReviewFilmImage={onReviewFilmImage} onSave={onSave} onRefresh={onRefresh} onAdopt={adoptCandidate} onAdoptSpeech={onAdoptSpeech} onProgress={() => { setFilmProductionOpen(false); setProgressOpen(true); }} onTimeline={() => { setFilmProductionOpen(false); void openTimeline(); }} onFocus={id => { setFilmProductionOpen(false); focusNode(id); }} />}
  {deliveryOpen && branchId && <DeliveryWorkbench key={`${session.workspace.id}:${session.user.id}:${draft.id}:${branchId}`} session={session} projectId={draft.id} branchId={branchId} title={draft.title} canWrite={!navigationOnly && ["owner","editor"].includes(session.role)} onClose={() => setDeliveryOpen(false)} onOpenImport={onImportArchive ? () => { setDeliveryOpen(false); onImportArchive(); } : undefined} onOpenTimeline={() => { setDeliveryOpen(false); void openTimeline(); }}/>}
  {filmExportOpen && branchId && onSave && <FilmExportDialog key={`${session.workspace.id}:${session.user.id}:${draft.id}:${branchId}`} project={draft} branchId={branchId} onSave={onSave} isCurrent={() => !lifetimeSignal?.aborted && !(isSuspended?.() ?? suspendedRef.current) && projectRef.current.id === project.id} onClose={() => setFilmExportOpen(false)} />}
  {automationOpen && branchId && <BoundedImageAutomation key={`${batchScopeKey}:${sessionGeneration}:${draft.id}:${branchId}`} open={automationOpen} onClose={()=>setAutomationOpen(false)} projectId={draft.id} branchId={branchId} scope={verifiedCacheScope} targets={hasFilmContinuity(draft)?[]:draft.shots.filter(node=>production?.automationTargetIds().includes(node.id)&&!skipsPicture(node.id)).map(node=>({id:node.id,title:displayTitle(node.title)||'未命名图像卡'}))} initialTargetId={selectedNode.id} isCurrent={automationCurrent} onPrepare={prepareAutomation} onExecute={executeAutomation} onRefresh={async()=>{await onRefresh?.();}} />}
  <ProgressDrawer
   open={progressOpen}
   onOpenChange={setProgressOpen}
   summary={summary}
   cardTitle={id => displayTitle(findNode(draft, id)?.title ?? '')}
   cardImage={id => findNode(draft, id)?.image ?? ''}
   onFocus={id => { focusNode(id); productionRef.current?.markSeen(id); }}
   onCancel={id => productionRef.current?.cancel(id)}
   onRetry={id => productionRef.current?.retry(id)}
   onDismiss={id => { productionRef.current?.dismiss(id); }}
  />
  {workspaceView === 'workflow' && selectedAuxiliary && <AuxiliaryInspector node={selectedAuxiliary} onClose={() => setAuxiliarySelectedId('')} onOpenAnchor={id => { setAnchorSelectionId(id); setAnchorTargetId(selectedMeta.kind === 'shot' && !selectedIsPoster ? selectedNode.id : ''); setWorkspaceView('anchors'); }} />}
  {workspaceView === 'workflow' && !chatOpen && <button type="button" className={`workspace-chat-reopen${canvasStart ? ' is-initial' : ''}`} aria-label="打开创作对话" title="打开创作对话" onClick={() => { setChatOpen(true); setAssistantFocus(value => value + 1); }}>{canvasStart ? <span className="workspace-start-orb" aria-hidden="true" /> : '打开创作对话'}</button>}
  <div hidden={workspaceView === 'workflow' && (!!selectedAuxiliary || !chatOpen)}>{readOnlyConversation ?? <WorkspaceAssistant
   initial={initialView}
   focusToken={assistantFocus}
   focusRunRequest={focusRunRequest}
   onSkills={onSkills}
   onCreationSkill={onUseCreationSkill}
   onStartScript={startScript}
   projectTitle={draft.title}
   projectId={draft.id} branchId={branchId} targetId={conversationTargetId}
   documents={[{ id: draft.script.id, title: draft.script.title || '剧本文稿', onOpen: openScript }]}
   documentsVersion={draft.script.prompt}
   mentions={canvasStart ? [] : graph.map(node => ({ id: node.id, title: displayTitle(node.title) || '未命名', kind: node.kind }))}
   references={selectedLinks}
   onMention={locateMention}
   floating={workspaceView === 'workflow' && !chatDocked && !narrow}
   chatFloating={workspaceView === 'workflow' && !chatDocked && !narrow}
   onChatForm={workspaceView === 'workflow' && !narrow ? () => setChatForm(chatDocked ? 'float' : 'dock') : undefined}
   onCollapse={workspaceView === 'workflow' ? () => setChatOpen(false) : undefined}
   onOpenWorkflow={workspaceView === 'dialogue' ? () => setWorkspaceView('workflow') : undefined}
   title={displayTitle(conversationTitle) || '未命名'} kind={conversationKind} prompt={selectedMeta.prompt} image={selectedMeta.image}
   mode={draft.script.scriptStudio?.mode ?? 'general'} task={draft.script.scriptStudio?.task} canDictate={canDictate} onMode={(mode, task) => scriptSettings({ mode, task: mode === 'screenwriter' ? task ?? 'original' : null })}
   instruction={localCanvasDraft.snapshot.text} onInstruction={value => { assistantRef.current = value; setAssistant(value); }}
   messages={historyMessages}
   conversationTurns={selectedLegacy ? null : serverDetail?.turns}
   history={canvasHistoryControls} onReadRun={readConversationRun}
   conversations={conversationEntries} activeConversationId={selectedLegacy ? `legacy:${selectedLegacy.id}` : serverDetail?.conversation.id ?? ''} scriptId={draft.script.id} blockedConversationCards={blockedConversationCards} onConversation={openConversation}
   busy={!!activeText || (selectedMeta.kind === 'script' ? scriptBusy : jobs[selectedNode.id]?.status === 'running')}
   toolProgress={selectedMeta.kind === 'script' || !hasCurrentConversationCache ? undefined : canvasToolProgress[`${draft.id}:${selectedNode.id}`]}
   toolActivity={selectedMeta.kind === 'script' || selectedLegacy ? undefined : <><CanvasMediaObservations observations={hasCurrentConversationCache ? canvasAgentDetails[`${draft.id}:${selectedNode.id}`]?.observations ?? [] : []} /><CanvasAgentActions actions={(canvasAgentDetails[`${draft.id}:${selectedNode.id}`]?.actions ?? []).filter(action => action.kind === 'image_generation' && serverDetail?.turns.some(turn => turn.runId === action.parentRunId))} targetTitle={selectedMeta.title} busy={canvasActionBusy || !!activeText || !!nodeHistoryControls.readOnlyReason} receipts={canvasActionReceipts} onConfirmGeneration={action => { void confirmCanvasAction(action); }} onDiscard={action => setCanvasAgentDetails(previous => ({ ...previous, [`${draft.id}:${selectedNode.id}`]: { actions: (previous[`${draft.id}:${selectedNode.id}`]?.actions ?? []).filter(value => value.id !== action.id), observations: previous[`${draft.id}:${selectedNode.id}`]?.observations ?? [] } }))} onViewRun={id => { void viewCanvasActionRun(id); }} /></>}
   error={selectedMeta.kind === 'script' ? scriptError : selectedJob && 'message' in selectedJob ? selectedJob.message : undefined}
   proposal={hasCurrentConversationCache && !selectedLegacy ? selectedSession.proposal : undefined} issues={hasCurrentConversationCache ? selectedMeta.kind === 'script' ? draft.script.scriptStudio?.issues ?? [] : selectedSession.issues : []}
   onSend={() => {
    const text = assistantRef.current.trim();
    const mode = projectRef.current.script.scriptStudio?.mode ?? 'general';
    if (asksForScriptPreparation(text)) {
     assistantRef.current = '';
     setAssistant('');
     openPreparation(true);
     return;
    }
    if (mode === 'general' && onNewWork && canvasStart) {
     const brief = resolveCreation({ text, choice: { mode: 'general' }, style: projectRef.current.style, ratio: projectRef.current.ratio });
     if (brief && !brief.hold && brief.explicit) {
      assistantRef.current = '';
      setAssistant('');
      void onNewWork(brief);
      return;
     }
    }
    startCanvas();
    void runAi(selectedNode.id, text, 'node');
   }} onCancel={() => cancelJob(selectedNode.id)}
   onApply={() => { void applyWorkspaceProposal(selectedNode.id); }}
   onDiscard={() => commit(withWorkspaceSession(projectRef.current, selectedNode.id, { messages: workspaceSession(projectRef.current, selectedNode.id).messages, issues: [] }))}
   onReset={newConversation}
   onEdit={() => openDescription(selectedNode.id)}
   onOpenScript={openScript} onPrepare={() => openPreparation()} onFocus={() => focusNode(selectedNode.id)} onGenerate={() => generate(selectedNode.id)} generateBlocked={generateBlocked} onOpenAutomation={production&&branchId&&onSave&&onEnsureCard?()=>setAutomationOpen(true):undefined}
   studio={initialView || workspaceView === 'workflow' ? mediaStudio ?? undefined : undefined} onExitStudio={() => setMediaStudio(null)} onStudioSubmit={submitMedia} ratio={draft.ratio} onRatio={ratio => commit({ ...projectRef.current, ratio, updatedAt: Date.now() })}
   summary={{ ...summary, items: summary.items.map(item => ({ ...item, title: findNode(draft, item.cardId)?.title })) }} onProgress={() => setProgressOpen(true)} onFocusTask={id => { focusNode(id); productionRef.current?.markSeen(id); }}
   activity={textRecords.length > 0 ? <WorkspaceTextTasks records={textRecords} cardTitle={id => findNode(draft, id)?.title ?? ''} onFocus={focusNode} onReview={reviewTextTask} onCancel={cancelTextTask} onRefresh={() => textTaskHistory.refresh(draft.id)} /> : undefined}
  />}</div>

  <div className="canvas-dock workspace-legacy-dock">
   <div className="canvas-sheet">{readOnlyConversation ?? <>
    {selectedMeta.kind === 'shot' && !selectedIsPoster && <CanvasFilmstrip
     shots={draft.shots}
     selectedId={selectedNode.id}
     selectedIds={liveIds}
     onSelect={focusNode}
     onAdd={addShot}
     onReorder={(source, target) => commit({ ...draft, shots: reorderShots(draft.shots, source, target), updatedAt: Date.now() })}
    />}
    {showComposer ? <CanvasComposer
     tab={composeTab}
     kind={conversationKind}
     canDictate={canDictate}
     title={conversationTitle}
     prompt={selectedMeta.prompt}
     assistant={localCanvasDraft.snapshot.text}
     messages={historyMessages}
     image={selectedMeta.image}
     style={draft.style}
     ratio={draft.ratio}
     movement={selectedMeta.kind === 'shot' && !selectedIsPoster ? shot?.movement : undefined}
     duration={selectedMeta.kind === 'shot' && !selectedIsPoster ? shot?.duration : undefined}
     characters={draft.characters}
     scenes={draft.scenes}
     linkedCharacters={shot?.characters ?? []}
     linkedScenes={shot?.scenes ?? []}
     job={jobs[selectedNode.id]}
     onCancel={() => cancelJob(selectedNode.id)}
     onRetry={() => { const job = jobsRef.current[selectedNode.id]; if (job) void runAi(selectedNode.id, job.instruction, job.action); }}
     onSignIn={() => {
      const job = jobsRef.current[selectedNode.id];
      if (job) setAssistantForNode(selectedNode.id, job.instruction);
      const originalDraft = assistantDraftStores.current.get(selectedNode.id);
      originalDraft?.flush();
      if (!originalDraft?.getSnapshot().saved) { toast.error('无法保存待发送内容，请保留当前页面'); return; }
      const returnTo = `${location.pathname}${location.search}${location.hash}`;
      location.assign(`/signin-with-chatgpt?return_to=${encodeURIComponent(returnTo)}`);
     }}
     selectionCount={liveIds.length}
     onPrompt={value => patch(selectedNode.id, { prompt: value }, false)}
     onAssistant={value => { assistantRef.current = value; setAssistant(value); }}
     onSubmit={submitComposer}
     onAttach={() => { assetTarget.current = selectedNode.id; setChooseAsset(true); }}
     onClearImage={() => clearPicture(selectedNode.id)}
     references={referenceItems}
     onAddReference={file => { void addReferenceFile(file); }}
     onRemoveReference={id => { void removeReference(id); }}
     count={count}
     onCount={chooseCount}
     generateBlocked={generateBlocked}
     quoteLabel={directQuoteKey && imageQuote ? generationQuoteLabel(imageQuote) : null}
     quotePending={!!directQuoteKey && imageQuoteLoading}
     quoteBlocked={directQuoteKey ? imageQuoteError : null}
     onMovement={shot && !selectedIsPoster ? movement => patchFilmMovement(shot.id, movement) : undefined}
     onDuration={shot && !selectedIsPoster ? duration => patch(shot.id, { duration }) : undefined}
     line={selectedMeta.kind === 'shot' && !selectedIsPoster ? shot?.notes ?? '' : undefined}
     onLine={!shot || selectedIsPoster || selectedMeta.kind !== 'shot' ? undefined : value => patch(shot.id, { notes: value }, false)}
     speechBlocked={selectedMeta.kind === 'shot' && !selectedIsPoster ? speechBlocked(capabilities) : undefined}
     onSpeech={!shot || selectedIsPoster || selectedMeta.kind !== 'shot' ? undefined : () => { void speak(shot.id); }}
     speechOffers={productionVersion >= 0 && production && shot && selectedMeta.kind === 'shot' && !selectedIsPoster ? production.speechOffers(shot.id) : []}
     speechBusy={speechBusy}
     onAdoptSpeech={!shot || selectedIsPoster || selectedMeta.kind !== 'shot' ? undefined : takeId => { void adoptSpeechTake(takeId); }}
     caption={productionVersion >= 0 && production && shot && selectedMeta.kind === 'shot' && !selectedIsPoster ? production.captionOf(shot.id) : null}
     onCaption={!shot || selectedIsPoster || selectedMeta.kind !== 'shot' ? undefined : next => { void saveShotCaption(next); }}
     onToggleLink={toggleLink}
     onTitle={value => patch(selectedNode.id, { title: value }, false)}
     onCreationSkill={onUseCreationSkill}
     onSkill={text => {
      const id = selectedRef.current.at(-1) ?? '';
      if (composeTab === 'prompt') { patch(id, { prompt: text }, false); return; }
      void runAi(id, text, 'node');
      setShowComposer(true);
     }}
     onLibrary={onSkills}
     onSettings={() => setSettings(true)}
     onCollapse={() => { setDescriptionActive(false); setComposeTab('agent'); }}
     onTab={tab => { if (tab === 'prompt') { openDescription(selectedNode.id); return; } setComposeTab(tab); setDescriptionActive(false); setComposerFocus(value => value + 1); }}
     onJump={focusNode}
     onOpenScript={openScript}
     focusToken={composerFocus}
    /> : <button className="reopen-composer" onClick={() => { setShowComposer(true); setComposerFocus(value => value + 1); }}>
     <span className="composer-thumb">{selectedMeta.image ? <img src={selectedMeta.image} alt="" /> : <i>{selectedMeta.title.slice(0, 1)}</i>}</span>
     跟{agentNames[selectedMeta.kind]}说…
    </button>}
    </>}
   </div>
  </div>

  <input className="sr-only" ref={fileRef} type="file" accept="image/jpeg,image/png,image/gif,image/webp,image/avif" tabIndex={-1} onChange={event => { const file = event.target.files?.[0]; const target = assetTarget.current; event.target.value = ''; void uploadPicture(file, target); }} />
  <input className="sr-only" ref={nodeUploadRef} type="file" multiple aria-label="按文件类型添加节点" accept="image/png,image/jpeg,image/gif,image/webp,image/avif,audio/*,video/*,text/plain,.txt,.md,.wav,.mp3,.m4a,.aac,.ogg,.flac,.mp4,.mov,.webm" tabIndex={-1} {...({ onCancel: () => { uploadAnchor.current = null; } } as object)} onChange={event => { const files = Array.from(event.target.files ?? []); event.target.value = ''; void placeUploadedFiles(files); }} />
  <input className="sr-only" ref={importRef} type="file" accept="application/json,.json" tabIndex={-1} onChange={event => { void importProject(event.target.files?.[0]); event.target.value = ''; }} />
  <Dialog open={preparationOpen} onOpenChange={setPreparationOpen}><DialogContent className="workspace-preparation-dialog canvas-surface" style={{ translate: 'none', transform: 'none' }}><DialogHeader><DialogTitle>剧本制作准备</DialogTitle><DialogDescription>先读当前章节，整理人物、场景和道具。核对后再写入已有分镜，这一步不出图。</DialogDescription></DialogHeader><ScriptPreparation project={draft} branchId={branchId ?? ''} section={draft.script.scriptStudio?.section ?? 'outline'} onBeforeMutation={async () => { await onSave?.(); }} onRefresh={onRefresh} onFocus={id => { setPreparationOpen(false); setScriptOpen(false); focusNode(id); }} onApplyShots={applyPreparedShots} /></DialogContent></Dialog>
  <Dialog open={novelOpen} onOpenChange={open => { setNovelOpen(open); if (!open) setScriptOpen(true); }}><DialogContent className="novel-workspace-dialog canvas-surface" showCloseButton={false} style={{ translate: 'none', transform: 'none' }}><DialogTitle className="sr-only">小说改编工作区</DialogTitle><DialogDescription className="sr-only">核对原著章节、梳理全书资料、设置改编目标、编排并编辑全部分集，逐集交给制作。</DialogDescription>{novelOpen && <NovelWorkspace isSuspended={isSuspended} lifetimeSignal={lifetimeSignal} suspended={suspended} project={draft} branchId={branchId ?? ''} onBeforeMutation={async () => { await onSave?.(); }} onRefresh={onRefresh} onOpenPropReference={id => { setNovelOpen(false); setScriptOpen(false); setAnchorSelectionId(id); setAnchorTargetId(selectedMeta.kind === 'shot' && !selectedIsPoster ? selectedNode.id : ''); setWorkspaceView('anchors'); }} onClose={() => { setNovelOpen(false); setScriptOpen(true); }} />}</DialogContent></Dialog>
  <Dialog open={emotionOpen} onOpenChange={open => { setEmotionOpen(open); if (!open) setScriptOpen(true); }}><DialogContent className="emotion-workspace-dialog canvas-surface" showCloseButton={false} onEscapeKeyDown={event => event.preventDefault()} onPointerDownOutside={event => event.preventDefault()} style={{ translate: 'none', transform: 'none' }}><DialogTitle className="sr-only">创作意图与关键节拍</DialogTitle><DialogDescription className="sr-only">保存情绪意图，引用原文标记关键节拍，安排信息揭示，并对选中节拍做结构审校。</DialogDescription>{emotionOpen && <EmotionWorkspace project={draft} branchId={branchId ?? ''} onBeforeMutation={async () => { const scope = emotionScopeRef.current; const subjectId = projectRef.current.script.id; if (!onSave || !branchId) return false; const saved = await onSave(); return emotionScopeRef.current === scope && saved.id === projectRef.current.id && saved.script.id === subjectId; }} onRefresh={onRefresh} onClose={() => { setEmotionOpen(false); setScriptOpen(true); }} />}</DialogContent></Dialog>
  <Dialog open={dramaReworkOpen} onOpenChange={open => { setDramaReworkOpen(open); if (!open) setScriptOpen(true); }}><DialogContent className="drama-rework-dialog canvas-surface" showCloseButton={false} style={{ translate: 'none', transform: 'none' }}><DialogTitle className="sr-only">文字返工与审校</DialogTitle><DialogDescription className="sr-only">沿原计划和任务核对文字差异、独立复验，并明确采用到当前原稿。</DialogDescription>{dramaReworkOpen && branchId && onSaveCreationBasis && onRefresh && <DramaReworkPanel key={`${session.workspace.id}:${session.user.id}:${draft.id}:${branchId}:${draft.script.id}`} project={draft} branchId={branchId} session={session} navigation={teamNavigation} onReturnToTeam={request => { setTeamReturnRequest({ id: crypto.randomUUID(), ...request }); setTeamNavigation(undefined); setDramaReworkOpen(false); setScriptOpen(false); setTeamOpen(true); }} onBeforeMutation={onSaveCreationBasis} onRefresh={onRefresh} onClose={() => { setTeamNavigation(undefined); setDramaReworkOpen(false); setScriptOpen(true); }} />}</DialogContent></Dialog>
  <ScriptEditor
   storyStateScope={branchId && onSaveCreationBasis ? {branchId,beforeSave:onSaveCreationBasis} : undefined}
   draftScope={[session.workspace.id,session.user.id,draft.id,branchId||'local',draft.script.id,'script']}
   onHelp={onHelp}
   onDramaRework={branchId && onSaveCreationBasis && onRefresh ? () => { setScriptOpen(false); setDramaReworkOpen(true); } : undefined}
   onCreationSkill={onUseCreationSkill ? id=>{setScriptOpen(false);onUseCreationSkill(id)} : undefined}
   onEmotion={() => {
    if (emotionOpeningRef.current || !onSave || !branchId) {
     if (!onSave || !branchId) toast.info('请先保存当前工程，再打开创作意图');
     return;
    }
    const scope = emotionScopeRef.current;
    const subjectId = projectRef.current.script.id;
    emotionOpeningRef.current = true;
    setEmotionOpening(true);
    void (async () => {
     try {
      await onEnsureCard?.(subjectId);
      if (emotionScopeRef.current !== scope) return;
      const saved = await onSave();
      if (emotionScopeRef.current !== scope || saved.id !== projectRef.current.id || saved.script.id !== subjectId) return;
      setScriptOpen(false);
      setEmotionOpen(true);
     } catch {
      if (emotionScopeRef.current === scope) toast.error('文稿暂未保存，请保存后再打开创作意图');
     } finally {
      if (emotionScopeRef.current === scope) { emotionOpeningRef.current = false; setEmotionOpening(false); }
     }
    })();
   }}
   emotionOpening={emotionOpening}
   onNovel={() => { void (async () => { try { await onSave?.(); setScriptOpen(false); setNovelOpen(true); } catch { toast.error('剧本暂未保存，请保存后再打开小说改编'); } })(); }}
   onPreparation={() => setPreparationOpen(true)}
   assistantLauncher={<div className="xiaopai-script-launcher">{xiaopai.trigger}</div>}
   assistantSlot={xiaopai.panel}
   assistantOpen={xiaopai.expanded}
   onAssistantChange={xiaopai.setExpanded}
   open={scriptOpen}
   project={draft}
   mode={draft.script.scriptStudio?.mode ?? 'screenwriter'}
   onMode={(mode, task) => scriptSettings({ mode, task: mode === 'screenwriter' ? task ?? 'original' : null })}
   section={draft.script.scriptStudio?.section ?? 'outline'}
   onSection={section => scriptSettings({ section })}
   instruction={localScriptDraft.snapshot.text}
   onInstruction={setScriptInstruction}
   messages={historyMessages}
   conversationTurns={selectedLegacy ? null : serverDetail?.turns}
   history={{ ...nodeHistoryControls, exportHostKey: 'script', exportActive: scriptOpen&&!suspended&&!navigationOnly, readOnlyReason: localScriptDraft.snapshot.sourceChanged ? '草稿来源已变化，请先核对当前素材。' : nodeHistoryControls.readOnlyReason, draft: { snapshot: localScriptDraft.snapshot, server: localScriptDraft.server, onRestore: localScriptDraft.client.restore, onConfirmSources: localScriptDraft.client.confirmSources } }} onReadRun={readConversationRun}
   conversations={conversationEntries} activeConversationId={selectedLegacy ? `legacy:${selectedLegacy.id}` : serverDetail?.conversation.id ?? ''} blockedConversationCards={blockedConversationCards} onConversation={openConversation} onReset={newConversation}
   busy={scriptBusy || textRecords.some(task => task.cardId === draft.script.id && isTextTaskActive(task))}
   error={scriptError}
   issues={draft.script.scriptStudio?.issues ?? []}
   task={draft.script.scriptStudio?.task} canDictate={canDictate} onSend={(text, mode) => { void sendScriptInstruction(text ?? localScriptDraft.snapshot.text, mode); }}
   onCancel={() => cancelJob(draft.script.id)}
   activity={textRecords.length > 0 ? <WorkspaceTextTasks records={textRecords} cardTitle={id => findNode(draft, id)?.title ?? ''} onFocus={id => { setScriptOpen(false); focusNode(id); }} onReview={reviewTextTask} onCancel={cancelTextTask} onRefresh={() => textTaskHistory.refresh(draft.id)} /> : undefined}
   onClose={closeScript}
   onDocument={prompt => {
    const current = projectRef.current;
    commit({ ...current, script: { ...current.script, prompt }, updatedAt: Date.now() });
   }}
   onTitle={title => patch(projectRef.current.script.id, { title }, false)}
   onUndo={undo}
   onRedo={redo}
   canUndo={historyTick >= 0 && undoStack.current.length > 0}
   canRedo={redoStack.current.length > 0}
   onMedia={kind => {
    const current = projectRef.current;
    const target = current.shots.find(card => card.kind !== 'poster') ?? current.shots[0];
    if (!target) return;
    setScriptOpen(false);
    focusNode(target.id);
    openDescription(target.id);
    if (kind === 'video') toast.info('选中分镜后继续制作视频');
   }}
  />
  {xiaopaiCandidate && <CandidatePreview onOpenRun={(id, takeId) => { setXiaopaiCandidate(null); openRunTrace(id, takeId); }} candidate={production?.card(xiaopaiCandidate.entityId).candidates.find(item=>item.takeId===xiaopaiCandidate.takeId)??xiaopaiCandidate} adopted={cardTakeId(xiaopaiCandidate.entityId)===xiaopaiCandidate.takeId} old={imageCandidateReadiness(draft,xiaopaiCandidate.entityId,xiaopaiCandidate.prompt).old} cancelled={Boolean(xiaopaiCandidate.runId&&production?.card(xiaopaiCandidate.entityId).cancelledRunIds.includes(xiaopaiCandidate.runId))} onOpenChange={open=>{if(!open)setXiaopaiCandidate(null)}} onAdopt={()=>{const candidate=productionRef.current?.card(xiaopaiCandidate.entityId).candidates.find(item=>item.takeId===xiaopaiCandidate.takeId);if(candidate)adoptCandidate(candidate);setXiaopaiCandidate(null)}} />}
  <AlertDialog open={xiaopaiDelete!==null} onOpenChange={open=>{if(!open)setXiaopaiDelete(null)}}><AlertDialogContent className="canvas-surface canvas-modal canvas-confirm-dialog"><AlertDialogHeader><AlertDialogTitle>删除这张卡？</AlertDialogTitle><AlertDialogDescription>将删除「{xiaopaiDelete&&findNode(draft,xiaopaiDelete)?.title}」。这一步需要你自己确认。</AlertDialogDescription></AlertDialogHeader><AlertDialogFooter><AlertDialogCancel>保留</AlertDialogCancel><AlertDialogAction className="canvas-danger" onClick={()=>{if(xiaopaiDelete)deleteSelection([xiaopaiDelete]);setXiaopaiDelete(null)}}>确认删除</AlertDialogAction></AlertDialogFooter></AlertDialogContent></AlertDialog>
  <Dialog open={xiaopaiScriptDraft!==null} onOpenChange={open=>{if(!open)setXiaopaiScriptDraft(null)}}><DialogContent className="canvas-surface canvas-modal"><DialogHeader><DialogTitle>已有未发送的写作问题</DialogTitle><DialogDescription>原问题已保留，选择替换或追加后仍需在原创作入口发送。</DialogDescription></DialogHeader><p className="canvas-draft-copy">{xiaopaiScriptDraft?.after}</p><div className="canvas-modal-actions"><button className="primary-button" onClick={()=>{if(xiaopaiScriptDraft&&scriptInstruction===xiaopaiScriptDraft.before)setScriptInstruction(xiaopaiScriptDraft.after);setXiaopaiScriptDraft(null)}}>替换草稿</button><button className="secondary-button" onClick={()=>{if(xiaopaiScriptDraft&&scriptInstruction===xiaopaiScriptDraft.before)setScriptInstruction(`${xiaopaiScriptDraft.before}\n${xiaopaiScriptDraft.after}`);setXiaopaiScriptDraft(null)}}>追加草稿</button></div></DialogContent></Dialog>
  <Dialog open={textReview !== null} onOpenChange={open => { if (!open) setTextReview(null); }}><DialogContent className="canvas-settings-dialog canvas-surface canvas-modal" style={{ zIndex: 110 }}><DialogHeader><DialogTitle>文字创作回复</DialogTitle><DialogDescription>{textReview?.task.instruction}</DialogDescription></DialogHeader><p style={{ whiteSpace: 'pre-wrap', maxHeight: '50dvh', overflow: 'auto', lineHeight: 1.8 }}>{textReview?.reply}</p>{textReview?.eligible ? <button type="button" className="primary-button" onClick={() => {
   const task = textReview.task;
   setTextReview(null);
   setSelectedIds([task.cardId]);
   setDescriptionActive(false);
   if (task.kind === 'script') void sendScriptInstruction(task.instruction, task.mode, task);
   else void runAi(task.cardId, task.instruction, 'node', task);
  }}>恢复到当前对话</button> : <p style={{ color: '#999', fontSize: 12 }}>回复已合并或上下文已更新，仅查看，不会覆盖当前内容。</p>}</DialogContent></Dialog>
  <Dialog open={modules} onOpenChange={setModules}>
   <DialogContent className="canvas-settings-dialog canvas-surface canvas-modal">
    <DialogHeader className="settings-head">
     <DialogTitle className="settings-title">制作</DialogTitle>
     <DialogDescription>{displayTitle(draft.title)}</DialogDescription>
    </DialogHeader>
    <div className="canvas-modal-body"><StudioModules project={draft} assets={assets} onChange={commit} onOpenTimeline={() => { setModules(false); void openTimeline(); }} /></div>
   </DialogContent>
  </Dialog>
  <Dialog open={settings} onOpenChange={open => { setSettings(open); if (open) setProjectUsage(null); }}>
   <DialogContent className="canvas-settings-dialog canvas-surface canvas-modal is-project-settings">
    <DialogHeader className="settings-head">
     <DialogTitle className="settings-title">项目设置</DialogTitle>
     <DialogDescription>{displayTitle(draft.title)}</DialogDescription>
    </DialogHeader>
    <div className="canvas-settings-body">
    <label className="settings-block">
     <span>{nodeLabels[selectedMeta.kind]}</span>
     <input aria-label="当前卡片名称" value={selectedMeta.title} maxLength={50} onChange={event => patch(selectedNode.id, { title: event.target.value }, false)} />
    </label>
    <label className="settings-block">
     <span>故事</span>
     <textarea aria-label="故事" value={draft.prompt} maxLength={4000} onChange={event => patch(projectRef.current.script.id, { prompt: event.target.value }, false)} />
    </label>
    <div className="settings-block">
     <span>画幅</span>
     <div className="settings-ratio" role="radiogroup" aria-label="画面比例">
      {[{ id: '16:9', w: 32, h: 18 }, { id: '9:16', w: 18, h: 32 }, { id: '1:1', w: 22, h: 22 }, { id: '2.35:1', w: 36, h: 15 }].map(item => (
       <button type="button" key={item.id} role="radio" aria-checked={draft.ratio === item.id} className={draft.ratio === item.id ? 'is-on' : ''} onClick={() => commit({ ...draft, ratio: item.id, updatedAt: Date.now() })}>
        <i className="settings-frame" style={{ width: item.w, height: item.h }} />
        {item.id}
       </button>
      ))}
     </div>
    </div>
    <div className="settings-block">
     <span>风格</span>
     <div className="settings-styles" role="radiogroup" aria-label="视觉风格">
      {visualStyles.map(item => (
       <button type="button" key={item} role="radio" aria-checked={draft.style === item} className={draft.style === item ? 'is-on' : ''} onClick={() => commit({ ...draft, style: item, updatedAt: Date.now() })}>{item}</button>
      ))}
     </div>
    </div>
    {projectUsage === 'error' ? <p className="project-usage">用量暂时取不到，可以再打开一次</p> : projectUsage ? <p className="project-usage">本项目用量：图片 {projectUsage.images} 张 · 视频 {projectUsage.videoSeconds} 秒 · 配音 {projectUsage.speechSeconds} 秒 · 文本 {projectUsage.textTokens} tokens</p> : null}
    </div>
    <div className="settings-foot"><button className="primary-button" onClick={() => setSettings(false)}>完成</button></div>
   </DialogContent>
  </Dialog>
  <Dialog open={chooseAsset} onOpenChange={open => { setChooseAsset(open); if (!open) assetTarget.current = undefined; }}><DialogContent className="asset-picker-dialog canvas-surface"><DialogHeader><DialogTitle>画面</DialogTitle><DialogDescription>{selectedMeta.title}</DialogDescription></DialogHeader><div className="asset-picker-toolbar"><button className="secondary-button" onClick={() => fileRef.current?.click()}>上传图片</button></div><div className="asset-picker-grid">{pictureChoices().length === 0 && <div className="canvas-picker-empty"><ImageIcon size={30} strokeWidth={1.2} /><p>还没有可选的画面</p><span>上传图片后，即可在这里复用</span></div>}{pictureChoices().map((picture, index) => <button type="button" aria-label={`选用画面 ${index + 1}`} key={picture.assetId} onClick={() => { const target = assetTarget.current; void reusePicture(picture.url, target); }}><img src={picture.url} alt="" /></button>)}</div></DialogContent></Dialog>
  <Dialog open={teamOpen} onOpenChange={open => { if (!(isSuspended?.() ?? suspendedRef.current)) setTeamOpen(open); }}><DialogContent className="project-collaboration-dialog" style={{ translate: 'none', transform: 'none' }}><DialogHeader><DialogTitle>项目协作</DialogTitle><DialogDescription>分清谁负责、交哪一版，以及下一步需要谁处理。</DialogDescription></DialogHeader>{teamOpen && branchId && <ProjectCollaboration projectId={draft.id} branchId={branchId} projectName={draft.title} scriptTargetId={draft.script.id} returnRequest={teamReturnRequest} onFocus={id => { setTeamOpen(false); focusNode(id); }} beforePrepare={onSaveCreationBasis ? async () => { await onSaveCreationBasis(); } : undefined} onOpenCreative={onSaveCreationBasis && onRefresh ? navigation => { setTeamNavigation(navigation); setTeamOpen(false); setScriptOpen(false); setDramaReworkOpen(true); } : undefined} />}</DialogContent></Dialog>
  <Dialog open={preview} onOpenChange={open => { setPreview(open); if (!open) setPlaying(false); }}><DialogContent className="preview-dialog canvas-surface"><DialogHeader><DialogTitle>{draft.title}</DialogTitle><DialogDescription>按分镜顺序播放参考静帧</DialogDescription></DialogHeader><div className="preview-stage" style={{ aspectRatio: draft.ratio.replace(':', '/') }}>{draft.shots[playIndex]?.image ? <img src={draft.shots[playIndex].image} alt={draft.shots[playIndex].title} /> : <div className="empty-preview"><Clapperboard size={40} /><p>为这个镜头添加参考画面</p></div>}<span>{draft.shots[playIndex]?.title}</span></div><div className="preview-controls"><button aria-label={playing ? '暂停序列' : '播放序列'} onClick={() => setPlaying(!playing)}>{playing ? <Pause size={20} /> : <Play size={20} />}</button><span>{formatDuration(elapsed)} / {formatDuration(total)}</span><Slider aria-label="分镜预览进度" value={[elapsed]} min={0} max={Math.max(1, total - 1)} step={1} onValueChange={([value]) => setElapsed(value)} /><small>{playIndex + 1} / {draft.shots.length}</small></div></DialogContent></Dialog>
  <GenerateCountDialog open={pendingGenerate !== null} cards={pendingGenerate?.ids.length ?? 0} count={pendingGenerate?.count ?? count} quote={pendingQuote ? generationQuoteDetail(pendingQuote) : null} pending={pendingQuoteLoading} blocked={pendingQuoteError} onOpenChange={open => { if (open) return; setPendingGenerate(null); if (!confirming.current) { pendingRef.current = null; xiaopaiGenerateBasis.current = null; } confirming.current = false; }} onConfirm={() => { void confirmGenerate(); }} />
  {posterCard && <PosterEditor key={`${project.id}:${posterCard.id}`} canDictate={canDictate} typeface={draft.workbook?.typeface} assistantTarget={{ projectId: project.id, cardId: posterCard.id }} assistantSlot={xiaopai.surface} title={posterCard.title} image={posterCard.image} layout={posterCard.layout ?? { width: 1080, height: 1080, background: '#141414', elements: [] }} layouts={posterCard.layouts} onApply={({ layout, layouts }) => patch(posterCard.id, { layout, layouts })} onExport={layout => { void exportPoster(layout); }} exporting={exportingPoster} onClose={() => setPosterEditId(null)} />}
  {repaintCard?.image && <PosterRepaint image={repaintCard.image} busy={repaintBusy} error={repaintError} status={repaintPhase} onClose={() => { if (!repaintBusy) setRepaintId(null); }} onPaint={submitRepaint} />}
  <CanvasShortcutPanel open={help} onOpenChange={setHelp} anchorRef={shortcutTrigger} workspaceRef={workspaceRoot} />
  {workspaceView === 'workflow' && <CanvasFinder open={finderOpen} nodes={graph} onOpenChange={setFinderOpen} onFocus={focusNode} />}
  <CanvasTutorialDialog open={tutorialOpen} onOpenChange={setTutorialOpen} onAction={(action: CanvasTutorialAction) => {
   if (action === 'storyboard') { setWorkspaceView('dialogue'); return; }
   if (action === 'assets') { setWorkspaceView('assets'); return; }
   setWorkspaceView('workflow');
   if (action === 'history') setGenerationOpen(true);
   else if (action === 'characters') setLooksOpen(true);
   else if (action === 'shortcuts') setHelp(true);
  }} />
  <RunTraceDialog open={!!runTrace && traceIsCurrent(runTrace)} scope={runTrace?.scope ?? null} expectedTakeId={runTrace?.expectedTakeId} isCurrent={() => traceIsCurrent(runTrace)} onOpenChange={open => { if (!open) setRunTrace(null); }} onOpenUsage={locateTraceUsage} onFocusEntity={focusTraceEntity} onOpenConversation={openTraceConversation} /><GenerationHistoryDialog onOpenRun={(id, takeId) => { setGenerationOpen(false); openRunTrace(id, takeId); }} open={generationOpen} onOpenChange={setGenerationOpen} project={draft} candidates={candidateGroups} onOpenAsset={asset => { if (asset.canFocus === false || !asset.cardId) { toast.info('这条结果还没挂在画布节点上'); return; } setGenerationOpen(false); focusNode(asset.cardId); }} />
  <CharacterLookDialog open={looksOpen} onOpenChange={setLooksOpen} project={draft} candidates={candidateGroups} shotId={!canvasStart && selectedMeta.kind === 'shot' ? selectedNode.id : undefined} onFocus={id => { setLooksOpen(false); focusNode(id); }} onCreate={() => { setLooksOpen(false); addCard('character'); }} onUse={id => { if (selectedMeta.kind !== 'shot') return; const linked = shot?.characters?.includes(id); toggleLink('characters', id); toast.success(linked ? '已从当前镜头拿下' : '已放进当前镜头'); }} />
  {directorOpen && <DirectorConsole overlay launch="latest" onClose={() => setDirectorOpen(false)} onAddReference={onAddReference} />}
  <SmartEditDialog open={smartEditOpen} shotCount={draft.shots.filter(shot => shot.kind !== 'poster').length} videoCount={draft.shots.filter(shot => shot.kind !== 'poster' && (shot.video || shot.image)).length} selectedTitle={draft.shots.find(shot => shot.id === selectedNode.id && shot.kind !== 'poster')?.title ?? ''} canBatch={batchAdOpenings(draft.shots.map(shot => ({ id: shot.id, prompt: shot.prompt, kind: shot.kind })), draft.shots.find(shot => shot.id === selectedNode.id && shot.kind !== 'poster')?.id ?? draft.shots.find(shot => shot.kind !== 'poster' && shot.prompt.trim())?.id ?? '').filled > 0} batchReason={batchAdOpenings(draft.shots.map(shot => ({ id: shot.id, prompt: shot.prompt, kind: shot.kind })), draft.shots.find(shot => shot.id === selectedNode.id && shot.kind !== 'poster')?.id ?? draft.shots.find(shot => shot.kind !== 'poster' && shot.prompt.trim())?.id ?? '').reason} onOpenChange={setSmartEditOpen} onMode={runSmartEdit} onBatch={writeAdOpenings} />
  <BoardModuleDialog kind={boardModule} onOpenChange={open => { if (!open) setBoardModule(null); }} onSticker={(id: StudioStickerId) => {
   const sticker = STUDIO_STICKERS.find(item => item.id === id);
   if (!sticker) return;
   const point = boardPoint.current;
   setBoardModule(null);
   const current = startedProject();
   const selectedId = selectedRef.current.at(-1);
   const selected = current.shots.find(item => item.id === selectedId && item.kind === 'poster' && item.layout);
   if (selected?.layout) {
    commit({ ...current, shots: current.shots.map(item => item.id === selected.id ? { ...item, layout: addSticker(selected.layout!, sticker.id, crypto.randomUUID()) } : item), updatedAt: Date.now() });
    setSelectedIds([selected.id]);
    return;
   }
   addBoard(`表情 ${sticker.label}`, sticker.label, stickerCardLayout(sticker.id, crypto.randomUUID()), point ? { x: Math.round(point.x - shotNodeSize(projectRef.current.ratio).width / 2), y: Math.round(point.y - 20) } : undefined);
  }} onTypeface={(id: StudioFontId, text: string) => {
   const face = STUDIO_FONTS.find(item => item.id === id);
   if (!face) return;
   const point = boardPoint.current;
   setBoardModule(null);
   const sample = text.trim() || face.sample;
   addBoard(`字体 ${face.label}`, sample, typefaceCardLayout(face.id, crypto.randomUUID(), sample), point ? { x: Math.round(point.x - shotNodeSize(projectRef.current.ratio).width / 2), y: Math.round(point.y - 20) } : undefined, face.id);
  }} />
 </main>;
}
