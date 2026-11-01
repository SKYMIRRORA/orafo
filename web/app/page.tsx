"use client";
import "./workspace-reading.css";
import "./page-completion.css";
import {AppearanceController} from "@/components/appearance-controller";
import {readAuthoring,type DeclarativePlugin} from "@/lib/orafo/account-authoring";
import { ResilientImage } from "@/components/resilient-image";
import { useSkillFavorites } from "@/lib/orafo/use-skill-favorites";
import { Activity, Fragment, useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Tabs as AccessibleTabs } from 'radix-ui';
import { helpActions, type HelpActionId, type HelpNavigationResult } from '@/lib/orafo/help-actions';
import { helpTopicForView, type HelpOpenRequest, type HelpTopicId } from '@/lib/orafo/help-context';
import { FunctionHelp, FunctionHelpOwner, FunctionHelpProvider } from '@/components/function-help';
import { AlertTriangle, Aperture, Archive, ArchiveRestore, AudioLines, Bell, Clapperboard, Copy, Film, FolderOpen, Heart, Image as ImageIcon, LogOut, Mail, MoreHorizontal, Plus, Search, Settings2, Upload, X, Zap } from 'lucide-react';
import { SidebarTrigger } from '@/components/ui/sidebar';
import { StudioShell, StudioSidebar } from '@/components/studio-sidebar';
import { CreativeShellDiscoverSecondary } from '@/components/creative-shell-discover-secondary';
import '@/components/creative-shell-nav-destinations.css';
import { CreativeAdmin } from '@/components/creative-admin';
import { BotDetailShell } from '@/components/bot-mode/bot-detail-shell';
import { CreativeShellDiscoverSecondary } from '@/components/creative-shell-discover-secondary';
import { CreativeShellProjectsWorkbench } from '@/components/creative-shell-projects-workbench';
import { CreativeShellBotEmpty } from '@/components/creative-shell-bot-empty';
import '@/components/creative-shell-nav-destinations.css';
import { CommunityRecommendations } from '@/components/community/community-app';
import { StudioTopbar } from '@/components/studio-topbar';
import { DiscoverySecondary, ProjectSecondary } from '@/components/shell-secondary';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, WorkspacePortalScope } from '@/components/ui/dialog';
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '@/components/ui/alert-dialog';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu';
import { Toaster } from '@/components/ui/sonner';
import { toast } from 'sonner';
import Workbench, {Choice, type WorkbenchHelpRequest} from '@/components/workbench';
import { ProjectArchiveImport } from '@/components/project-archive-import';
import { ProjectAssetLibrary } from '@/components/project-asset-library';
import { saveProjectsBeforeSignOut } from '@/lib/orafo/project-session-exit';
import { openProjectAssetCanvas, projectLibraryHash, projectLibraryHashId, removeProjectAssetReference } from '@/lib/orafo/project-asset-library';
import StudioHome from '@/components/studio-home';
import { BotHomeEntry, BotShell } from '@/components/bot-shell';
import { StudioShellModeSwitch } from '@/components/studio-shell-mode-switch';
import { homeHashForMode, inspectStudioShellMode, resolveBotRoute, resolveHomeDualModeSurface, shellModeFromHash, splitHashRoute, writeStudioShellMode, type BotRoute, type StudioShellMode, type StudioShellModePersistKind } from '@/lib/orafo/studio-shell-mode';
import HelpCenter from '@/components/help-center';
import { useEditorDraft } from '@/lib/orafo/use-editor-draft';
import { EditorDraftStatus } from '@/components/editor-draft-status';
import { ProjectDraftRecovery } from '@/components/project-draft-recovery';
import { WorkspaceSessionBoundary } from '@/components/workspace-session-boundary';
import { DraftPositionBoundary } from '@/components/draft-position-boundary';
import { draftImageLink, isDraftResumeRoute, parseHomeCreationDraft, type DraftImageLink, type HomeCreationDraft } from '@/lib/orafo/home-creation-draft';
import { readDraftImage, saveDraftImage } from '@/lib/orafo/draft-images';
import { referenceIdeas } from '@/lib/reference-design';
import CreationResourceHub, { CreationResourceSelector, type CreationResourcePane } from '@/components/creation-resource-hub';
import CreativeTools from '@/components/creative-tools';
import AssetLibrary from '@/components/asset-library';
import AssetManagement from '@/components/asset-management';
import AccountCenter from '@/components/account-center';
import StorageSpace from '@/components/storage-space';
import type { ToolDirectoryNavigationRequest } from '@/components/creative-tool-directory';
import SkillDetail, { SkillDetailLoading } from '@/components/skill-detail';
import { createManualSkillProject, manualSkillInput } from '@/lib/orafo/skill-manual-project';
import { useManualSkillCreationState } from '@/lib/orafo/use-manual-skill-creation-state';
import { ProductVisualWorkspace } from '@/components/product-visual-workspace';
import { CreationSkillPanel, CreationSkillApplyError } from '@/components/canvas/creation-skill-panel';
import { creationSkillName, isCreationSkillId, type CreationSkillId, type CreationSkillProposal } from '@/lib/orafo/creation-skills';
import { readStructuredScriptState } from '@/lib/orafo/structured-script-save';
import { useSession } from '@/components/auth-gate';
import { CacheScopeProvider, useCacheBootstrap, useCacheScope, cacheScopeKey } from '@/lib/orafo/cache';
import { prepareReferenceImage, REFERENCE_REJECT_MESSAGE } from '@/lib/orafo/images';
import { createStore, type NewProjectInput, type ProjectStore } from '@/lib/orafo/store';
import { HooksSettings } from '@/components/hooks-settings';
import { hookEnablementLabel } from '@/lib/orafo/agent-hooks';
import { VoiceInput } from '@/components/voice-input';
import { ComposerMic } from '@/components/canvas/composer-mic';
import { insertDictationText } from '@/lib/orafo/dictation';
import { XiaopaiProvider, XiaopaiPersonalSettings, useXiaopaiHost } from '@/components/assistant/xiaopai';
import { snapshotCandidates, snapshotToProject } from '@/lib/orafo/mapping';
import { resumeLabel, resumeMarks, type ResumeLabel } from '@/lib/orafo/resume-work';
import { projectListState } from '@/lib/orafo/project-list-state';
import {
  beginHomeProjectsReload,
  homeProjectsPhaseFromError,
  shouldAcceptHomeModeListResult,
  type HomeModeListTicket,
  type HomeProjectsReadPhase,
  type HomeShellMode,
} from '@/lib/orafo/home-mode-list-isolation';
import { projectNeedsLoad } from '@/lib/orafo/project-open';
import { shownError } from '@/lib/orafo/shown-error';
import { homeStudioCreateFailureMessage, homeStudioCreateNotReadyMessage, isRealProjectId } from '@/lib/orafo/home-studio-paw-handoff';
import { FILM_PLAN_REJECT } from '@/lib/orafo/film';
import type { CreationStart } from '@/lib/orafo/creation-brief';
import { fillFilmPlan, filmPlanJobs, isActiveFilmPlanJob, markFilmPlanApplied, recoverFilmPlan, retryFilmPlanAfterConfirmedFailure, repairInvalidFilmPlan, rebuildFilmPlanAfterPreDispatchFailure } from '@/lib/orafo/film-run';
import { createLongFilmFreshGuard, fillLongFilm, isLongFilm, longFilmProgress } from '@/lib/orafo/film-long';
import { POSTER_PLAN_REJECT } from '@/lib/orafo/poster';
import { fillPosterPlan } from '@/lib/orafo/poster-run';
import { PAGE_CAPABILITIES_READ_FAILURE_COPY, pageCapabilitiesErrorRole, pageCapabilitiesErrorVisible, pageCapabilitiesPhase } from '@/lib/orafo/page-capabilities-honesty';
import { getCapabilities, getUsage, listRuns, type Capability, type Usage } from '@/lib/orafo/runtime';
import DeveloperCenter, { DeveloperTypeNav } from '@/components/developer-center';
import FeatureProgressPage from '@/components/feature-progress';
import { DEVELOPER_ACCESS_DENIED_COPY, developerHash, isDeveloper, resolveDeveloperRoute, resolveFeaturesRoute, type DeveloperTool } from '@/lib/orafo/developer-navigation';
import { navigateHash } from '@/lib/orafo/community-routing';
import { rememberEditorReturn, consumeEditorReturn } from '@/lib/orafo/studio-return';
import PlatformMessages, { useMessageUnread } from '@/components/platform-messages';
import KnowledgeLibrary from '@/components/knowledge-library';
import DirectorConsole from '@/components/director/director-console';
import { BotAdminUnavailable } from '@/components/bot-mode/bot-admin-unavailable';
import { ActivityNotices } from '@/components/activity-notices';
import { WorkspaceOverview, WorkspaceUsage } from '@/components/workspace-overview';
import { FrontendUpdateNotice } from '@/components/frontend-update-notice';
import BillingCenter, { type BillingNavigationRequest } from '@/components/billing-center';
import { curateProjects, displayTitle, filters, formatDuration, getSkill, ideas, relatedSkills, modeNames, relativeTime, skillFilters, skills, visualStyles, type Asset, type Idea, type Mode, type Project, type Skill } from '@/lib/studio';

type View='assets'|'asset-management'|'account'|'storage'|'home'|'projects'|'explore'|'editor'|'tools'|'skills'|'skill'|'developer'|'features'|'knowledge'|'director'|'messages'|'creative-admin'|'bot'|'bot-detail'|'bot-admin';
const viewNames:Record<View,string>={assets:'素材库', 'asset-management':'整理与回收',account:'个人中心',storage:'存储空间',home:'首页',tools:'创作资源',projects:'项目',explore:'创意示例',editor:'画布',skills:'创作资源',skill:'技能',developer:'开发者中心',features:'功能与进度',knowledge:'创作知识库',director:'3D导演台',messages:'消息','creative-admin':'创作管理员',bot:'助手','bot-detail':'助手详情','bot-admin':'助手管理'};
async function fileFromDataUrl(dataUrl:string,filename:string){
 const response=await fetch(dataUrl);
 if(!response.ok)throw new Error('unreadable');
 const blob=await response.blob();
 const type=blob.type||'image/png';
 const ext=type==='image/jpeg'?'jpg':type==='image/gif'?'gif':type==='image/webp'?'webp':type==='image/avif'?'avif':'png';
 const base=(filename||'参考图').replace(/\.[^.]+$/,'')||'参考图';
 return new File([blob],`${base}.${ext}`,{type});
}
async function dataUrlFromBlob(blob:Blob){
 return await new Promise<string>((resolve,reject)=>{const reader=new FileReader();reader.onload=()=>resolve(reader.result as string);reader.onerror=()=>reject(new Error('unreadable'));reader.readAsDataURL(blob)});
}
const inspirationIdeas:Idea[]=[...referenceIdeas,...ideas];
const libraryFilters=filters;
const toolList=[{icon:Clapperboard,title:'故事成片',text:'按故事流程创建工程',tag:'AGENT',color:'orange',mode:'agent'},{icon:ImageIcon,title:'图像创作',text:'创建图片类工程',tag:'IMAGE',color:'purple',mode:'image'},{icon:Film,title:'视频创作',text:'创建视频类工程',tag:'VIDEO',color:'blue',mode:'video'},{icon:AudioLines,title:'声音创作',text:'创建声音类工程',tag:'AUDIO',color:'green',mode:'audio'}] as const;
function ProjectPreview({project}:{project:Project}){
 const images=[...new Set([project.cover,...project.shots.map(s=>s.image)].filter(Boolean))].slice(0,3);
 return images.length ? <div className="project-mosaic">{images.map((image,i)=><ResilientImage key={image} src={image} alt="" style={images.length===1?{gridColumn:'1 / -1'}:images.length===2&&i===1?{gridRow:'span 2'}:undefined}/>)}</div> : null;
}
function HelpJourneyControls({ frameId, onHelp, onReturn }: { frameId: string; onHelp: () => void; onReturn: () => void }) {
 const [container,setContainer]=useState<HTMLElement|null>(null);
 useEffect(()=>{
  const host=document.createElement('div');host.style.cssText='flex:0 0 auto;min-width:0;grid-column:1 / -1';let layoutRoot:HTMLElement|null=null;
  const usable=(node:HTMLElement)=>{if(!node.isConnected||node.closest('[data-state="closed"], [aria-hidden="true"], [inert]')||!node.getClientRects().length)return false;const style=getComputedStyle(node);return style.pointerEvents!=='none'&&style.display!=='none'&&style.visibility!=='hidden'&&style.visibility!=='collapse'};
  const update=()=>{
   const dialog=[...document.querySelectorAll<HTMLElement>('[role="dialog"], [role="alertdialog"]')].filter(usable).at(-1);
   const main=[...document.querySelectorAll<HTMLElement>('[data-help-frame]')].find(node=>node.dataset.helpFrame===frameId)?.querySelector<HTMLElement>('.app-main');
   const header=dialog?[...dialog.querySelectorAll<HTMLElement>('[data-slot="dialog-header"], [data-slot="alert-dialog-header"], [data-slot="sheet-header"]')].find(node=>usable(node)&&node.getBoundingClientRect().height>8):undefined;
   const parent=header??dialog??main;if(!parent)return;
   const nextLayout=dialog?null:main??null;if(layoutRoot!==nextLayout){layoutRoot?.removeAttribute('data-help-return-layout');layoutRoot=nextLayout;layoutRoot?.setAttribute('data-help-return-layout','')}
   host.dataset.helpReturnHost=dialog?'dialog':'page';
   if(host.parentElement!==parent){if(header)parent.append(host);else parent.prepend(host)}setContainer(host);
  };
  update();const observer=new MutationObserver(update);observer.observe(document.body,{childList:true,subtree:true,attributes:true,attributeFilter:['style','data-state','aria-hidden','inert','hidden','class']});return()=>{observer.disconnect();layoutRoot?.removeAttribute('data-help-return-layout');host.remove()};
 },[frameId]);
 return container?createPortal(<><style>{`[data-help-return-host] > nav{display:flex;flex-wrap:wrap;justify-content:flex-end;gap:6px;min-width:0;color:var(--text,#e4e4e7)}[data-help-return-host="dialog"] > nav{justify-content:flex-start;padding:8px 48px 8px 0;border-top:1px solid var(--line,#ffffff18)}[data-help-return-host="page"] > nav{padding:8px 16px;border-bottom:1px solid var(--line,#ffffff18);background:var(--bg,#101010)}[data-help-return-host] > nav > button{width:auto;min-height:32px;padding:6px 10px;font-size:12px;white-space:nowrap}[data-help-return-layout]{height:100dvh;min-height:0;overflow:hidden}[data-help-return-layout] > .free-workspace,[data-help-return-layout] > .dashboard{height:0;flex:1;min-height:0}[data-help-return-layout] > .dashboard{overflow:auto}[data-help-return-layout] > .dashboard > .director-console,[data-help-return-layout] > .dashboard > .director-shelf{height:100%}`}</style><nav aria-label="帮助功能返回"><button type="button" className="secondary-button" aria-label="返回帮助" onClick={onHelp}>返回帮助</button><button type="button" className="secondary-button" aria-label="返回原创作" onClick={onReturn}>返回原创作</button></nav></>,container):null;
}
function HomeContent(){
 const {session,signOut}=useSession();
 const skillCacheScope=useCacheScope();
 const homeDraft=useEditorDraft([session.workspace.id,session.user.id,'home-creation'],parseHomeCreationDraft);const initialHome=useRef(homeDraft.snapshot.value).current;
 const [view,setView]=useState<View>('home');const [shellMode,setShellMode]=useState<StudioShellMode>(()=>inspectStudioShellMode().mode);const [modePersistKind,setModePersistKind]=useState<StudioShellModePersistKind|null>(()=>inspectStudioShellMode().status==='fail'?'read-fail':null);const [botRoute,setBotRoute]=useState<BotRoute|null>(null);const [botId,setBotId]=useState('');const [mode,setMode]=useState<Mode>(initialHome?.mode??'image');const [draftMode,setDraftMode]=useState<Mode>(initialHome?.draftMode??'agent');const [prompt,setPrompt]=useState(initialHome?.prompt??'');
 const storeRef=useRef<ProjectStore|null>(null);const [capabilities,setCapabilities]=useState<Capability[]|undefined>();const [capabilitiesError,setCapabilitiesError]=useState<string|null>(null);
 const skillCacheRef=useRef(skillCacheScope);skillCacheRef.current=skillCacheScope;
 const developer=isDeveloper(session);const developerAccess=useRef(developer);developerAccess.current=developer;
 const [developerTool,setDeveloperTool]=useState<DeveloperTool|null>('transfers');
 const [unknownRoute,setUnknownRoute]=useState<{hash:string;kind:'unknown-link'|'unknown-developer-tool'|'unknown-skill'|'missing-project'|'unavailable-project'|'developer-access-denied'}|null>(null);
 const [projects,setProjects]=useState<Project[]>([]);const [archived,setArchived]=useState<Project[]>([]);const [activeList,setActiveList]=useState<HomeProjectsReadPhase>('loading');const [archivedList,setArchivedList]=useState<HomeProjectsReadPhase>('loading');const [ready,setReady]=useState(false);const [activeId,setActiveId]=useState('');const [resumeLabels,setResumeLabels]=useState<Record<string,ResumeLabel>>({});
 const resumeVisit=useRef(0);const activeAttempt=useRef(0);const archivedAttempt=useRef(0);const homeListTicket=useRef<HomeModeListTicket>({mode:'agent',epoch:0});const homeShellModeRef=useRef<HomeShellMode>('agent');
 useLayoutEffect(()=>{if(!location.hash)try{const raw=localStorage.getItem('orafo:last-creation-route:v1:'+session.workspace.id+':'+session.user.id);if(raw&&isDraftResumeRoute(raw))history.replaceState(null,'',raw)}catch{}},[]);
 const creationScopeKey=`${session.workspace.id}:${session.user.id}`;const creationOpenScope=useRef({view,activeId,scopeKey:creationScopeKey,epoch:0});if(creationOpenScope.current.view!==view||creationOpenScope.current.activeId!==activeId||creationOpenScope.current.scopeKey!==creationScopeKey)creationOpenScope.current={view,activeId,scopeKey:creationScopeKey,epoch:creationOpenScope.current.epoch+1};
 const [archiveImportOpen,setArchiveImportOpen]=useState(false);const [archiveImportTarget,setArchiveImportTarget]=useState<string|null>(null);
 const [temporaryAssets,setTemporaryAssets]=useState<Asset[]>([]);const [libraryProjectId,setLibraryProjectId]=useState('');const [newOpen,setNewOpen]=useState(initialHome?.newOpen??false);const [draftTitle,setDraftTitle]=useState(initialHome?.title??'');const [draftPrompt,setDraftPrompt]=useState(initialHome?.text??'');const draftPromptBox=useRef<HTMLTextAreaElement>(null);const [draftStyle,setDraftStyle]=useState(initialHome?.style??'电影写实');const [draftRatio,setDraftRatio]=useState(initialHome?.ratio??'16:9');const [draftCover,setDraftCover]=useState(initialHome?.cover&&'path' in initialHome.cover?initialHome.cover.path:'');const [draftCoverLink,setDraftCoverLink]=useState<DraftImageLink|null>(initialHome?.cover??null);const [imageWarning,setImageWarning]=useState('');
 const [filter,setFilter]=useState('all');const [query,setQuery]=useState('');const [projectFilter,setProjectFilter]=useState('all');const [skillFilter,setSkillFilter]=useState('all');const [signingOut,setSigningOut]=useState(false);
 const signOutLock=useRef(false);
 async function exitCurrentSession(){
  if(signOutLock.current)return;
  const store=storeRef.current;if(!store)throw new Error('项目尚未就绪，请稍后退出');
  signOutLock.current=true;setSigningOut(true);
  try{await saveProjectsBeforeSignOut(store,()=>storeRef.current===store,signOut)}
  finally{signOutLock.current=false;if(storeRef.current===store)setSigningOut(false)}
 }
 const [detail,setDetail]=useState<Idea|null>(null);const [deleteId,setDeleteId]=useState<string|null>(null);const [renameId,setRenameId]=useState<string|null>(null);const [renameValue,setRenameValue]=useState('');const [info,setInfo]=useState<'guide'|'pro'|'account'|'notifications'|null>(null);const [accountModel,setAccountModel]=useState<{capabilities:Capability[];usage:Usage}|'error'|null>(null);const [settingsPane,setSettingsPane]=useState<'studio'|'hooks'|'personal'>('studio');const [reference,setReference]=useState<(Asset&{localDraftImageId?:string})|null>(null);
 const [skillChoice,setSkillChoice]=useState<{skillId:CreationSkillId;instruction:string}|null>(null);
 const [skillProjectId,setSkillProjectId]=useState('');const [skillSelecting,setSkillSelecting]=useState(false);
 const [productChoice,setProductChoice]=useState(false),[productProjectId,setProductProjectId]=useState(''),[productInstruction,setProductInstruction]=useState(''),[productSelecting,setProductSelecting]=useState(false);
 const productSelectingRef=useRef(false);
 const [productTarget,setProductTarget]=useState<{projectId:string;branchId:string;scopeKey:string;instruction:string;token:string}|null>(null);
 const productTargetRef=useRef(productTarget);productTargetRef.current=productTarget;
 useEffect(()=>{setProductChoice(false);setProductSelecting(false);setProductTarget(null);productSelectingRef.current=false},[creationScopeKey]);
 const [skillTarget,setSkillTarget]=useState<{skillId:CreationSkillId;projectId:string;instruction:string;token:string;scopeKey:string}|null>(null);
 const skillTargetRef=useRef(skillTarget);skillTargetRef.current=skillTarget?.scopeKey===creationScopeKey?skillTarget:null;
 useEffect(()=>{setSkillChoice(null);setSkillSelecting(false)},[creationScopeKey]);
 const [activeSkillId,setActiveSkillId]=useState<string|null>(null);const manualSkillState=useManualSkillCreationState(session,activeSkillId,skillCacheScope);const favorites=useSkillFavorites(session.workspace.id,session.user.id,skills.map(skill=>skill.id));const starredSkills=favorites.items;const setStarredSkills=favorites.setItems;const [directorPreset,setDirectorPreset]=useState<string|null>(null);const messageUnread=useMessageUnread();
 const [resourceContext,setResourceContext]=useState<{resource:DeclarativePlugin;scope:string}|null>(null);
 const [navigationNotice,setNavigationNotice]=useState('');const [projectSort,setProjectSort]=useState('updated');
 const [helpOpen,setHelpOpen]=useState(false);const helpOpenRef=useRef(false);helpOpenRef.current=helpOpen;const focusRestoreRef=useRef<()=>void>(()=>{});
 const [helpRequest,setHelpRequest]=useState<HelpOpenRequest>();const helpRequestId=useRef(0);
 useEffect(()=>()=>focusRestoreRef.current(),[]);
 const helpFocus=useRef<HTMLElement|null>(null);const helpCaret=useRef<{node:HTMLInputElement|HTMLTextAreaElement;start:number|null;end:number|null;direction:'forward'|'backward'|'none'|null;top:number;left:number}|null>(null);const helpAttempt=useRef(0);const helpHistoryHandler=useRef<()=>boolean>(()=>false);
 const frameVisibility=useRef(new Map<string,{hidden:boolean;isSuspended:()=>boolean}>());const frameLifetimes=useRef(new Map<string,AbortController>());const invalidLifetime=useRef(AbortSignal.abort());const [,refreshLifetimes]=useState(0);const wantedLifetimes=new Set<string>();const wantedVisibility=new Set<string>();
 useEffect(()=>{refreshLifetimes(value=>value+1);return()=>{for(const controller of frameLifetimes.current.values())controller.abort();frameLifetimes.current.clear()}},[]);
 useEffect(()=>{for(const [key,controller]of frameLifetimes.current)if(!wantedLifetimes.has(key)){controller.abort();frameLifetimes.current.delete(key)}for(const key of frameVisibility.current.keys())if(!wantedVisibility.has(key))frameVisibility.current.delete(key)});
 const [toolNavigationRequest,setToolNavigationRequest]=useState<ToolDirectoryNavigationRequest>();
 const [billingNavigationRequest,setBillingNavigationRequest]=useState<BillingNavigationRequest>();
 const [workbenchNavigationRequest,setWorkbenchNavigationRequest]=useState<WorkbenchHelpRequest>();
 const [frameNavigationOnly,setFrameNavigationOnly]=useState(false);const [frameId,setFrameId]=useState('main');const frameIdRef=useRef(frameId);frameIdRef.current=frameId;const frameHashRef=useRef(typeof location==='undefined'?'':location.hash);
 useEffect(()=>{frameHashRef.current=location.hash});
 function captureWorkspace(){return {view,mode,draftMode,prompt,activeId,developerTool,libraryProjectId,filter,query,projectFilter,projectSort,skillFilter,activeSkillId,directorPreset,info,settingsPane,newOpen,archiveImportOpen,archiveImportTarget,detail,renameId,renameValue,deleteId,skillChoice,skillProjectId,skillSelecting,skillTarget,draftTitle,draftPrompt,draftStyle,draftRatio,draftCover,draftCoverLink,reference,toolNavigationRequest,billingNavigationRequest,workbenchNavigationRequest,resourceContext}}
 type WorkspaceState=ReturnType<typeof captureWorkspace>;
 type WorkspaceFrame={caret:typeof helpCaret.current;id:string;data:WorkspaceState;navigationOnly:boolean;hash:string;focus:HTMLElement|null;scroll:{node:HTMLElement;top:number;left:number}[];windowScroll:{x:number;y:number};branchId:string;scopeKey:string};
 type HelpJourney={id:string;origin:WorkspaceFrame;target:WorkspaceFrame;active:'origin'|'target'};
 const [journey,setJourney]=useState<HelpJourney|null>(null);const journeyRef=useRef<HelpJourney|null>(null);journeyRef.current=journey;
 const returnMode=useRef<'help'|'creative'>('help');
 useEffect(()=>{const remember=(event:FocusEvent)=>{const node=event.target;if(helpOpenRef.current||!(node instanceof HTMLInputElement||node instanceof HTMLTextAreaElement)||node.closest('.help-center'))return;helpCaret.current={node,start:node.selectionStart,end:node.selectionEnd,direction:node.selectionDirection,top:node.scrollTop,left:node.scrollLeft}};document.addEventListener('focusout',remember,true);return()=>document.removeEventListener('focusout',remember,true)},[]);
 const openHelp=()=>{focusRestoreRef.current();if(!helpOpenRef.current){const node=document.activeElement;if(node instanceof HTMLInputElement||node instanceof HTMLTextAreaElement)helpCaret.current={node,start:node.selectionStart,end:node.selectionEnd,direction:node.selectionDirection,top:node.scrollTop,left:node.scrollLeft};helpFocus.current=helpCaret.current?.node.isConnected&&helpCaret.current.node.getClientRects().length?helpCaret.current.node:node instanceof HTMLElement?node:null}setHelpOpen(true)};
 const changeHelpOpen=(open:boolean)=>{if(!open)helpAttempt.current+=1;setHelpOpen(open)};
 const openFeatureHelp=(topic:HelpTopicId)=>{setHelpRequest({id:++helpRequestId.current,topic});openHelp()};
 const openCurrentHelp=()=>openFeatureHelp(newOpen?'new-project':archiveImportOpen?'import-archive':info==='account'?(settingsPane==='personal'?'personal-settings':settingsPane==='hooks'?'hooks':'settings'):info==='notifications'?'notifications':view==='tools'&&toolNavigationRequest?.target==='connections'?'connections':helpTopicForView(view,filter,developerTool ?? ''));
 function helpOwnerLifetime(frame:WorkspaceFrame){const key=JSON.stringify(['help-owner',creationScopeKey,frame.id]);wantedLifetimes.add(key);let controller=frameLifetimes.current.get(key);if(!controller){controller=new AbortController();frameLifetimes.current.set(key,controller)}return controller.signal}
 function captureFrame(id=frameId,navigationOnly=frameNavigationOnly):WorkspaceFrame{
  const nodes=[...document.querySelectorAll<HTMLElement>('[data-help-frame="'+id+'"] *, [role="dialog"] *')].filter(node=>node.scrollTop!==0||node.scrollLeft!==0);
  return {caret:helpCaret.current,id,data:captureWorkspace(),navigationOnly,hash:frameHashRef.current,focus:helpOpenRef.current?helpFocus.current:document.activeElement instanceof HTMLElement?document.activeElement:null,scroll:nodes.map(node=>({node,top:node.scrollTop,left:node.scrollLeft})),windowScroll:{x:window.scrollX,y:window.scrollY},branchId:view==='editor'&&activeId?storeRef.current?.snapshot(activeId)?.project.branchId??'':'',scopeKey:creationScopeKey};
 }
 function restoreWorkspace(frame:WorkspaceFrame){
  homeDraft.client.checkpoint();
  const d=frame.data;setFrameNavigationOnly(frame.navigationOnly);frameIdRef.current=frame.id;setFrameId(frame.id);setView(d.view);setMode(d.mode);setDraftMode(d.draftMode);setPrompt(d.prompt);setActiveId(d.activeId);setDeveloperTool(d.developerTool);setLibraryProjectId(d.libraryProjectId);setFilter(d.filter);setQuery(d.query);setProjectFilter(d.projectFilter);setProjectSort(d.projectSort);setSkillFilter(d.skillFilter);setActiveSkillId(d.activeSkillId);setDirectorPreset(d.directorPreset);setInfo(d.info);setSettingsPane(d.settingsPane);setNewOpen(d.newOpen);setArchiveImportOpen(d.archiveImportOpen);setArchiveImportTarget(d.archiveImportTarget);setDetail(d.detail);setRenameId(d.renameId);setRenameValue(d.renameValue);setDeleteId(d.deleteId);setSkillChoice(d.skillChoice);setSkillProjectId(d.skillProjectId);setSkillSelecting(d.skillSelecting);setSkillTarget(d.skillTarget);setDraftTitle(d.draftTitle);setDraftPrompt(d.draftPrompt);setDraftStyle(d.draftStyle);setDraftRatio(d.draftRatio);setDraftCover(d.draftCover);setDraftCoverLink(d.draftCoverLink);setReference(d.reference);setToolNavigationRequest(d.toolNavigationRequest);setBillingNavigationRequest(d.billingNavigationRequest);setWorkbenchNavigationRequest(d.workbenchNavigationRequest);setResourceContext(d.resourceContext);
 }
 function restoreFramePosition(frame:WorkspaceFrame,focus:boolean){
  focusRestoreRef.current();const attempt=helpAttempt.current;let observer:MutationObserver|undefined;let timer:number|undefined;let cancelled=false;
  const clear=()=>{cancelled=true;observer?.disconnect();if(timer!==undefined)window.clearTimeout(timer)};focusRestoreRef.current=clear;
  const current=()=>!cancelled&&frameIdRef.current===frame.id&&frame.scopeKey===creationOpenScope.current.scopeKey&&!helpOpenRef.current&&attempt===helpAttempt.current;
  const restoreFocus=()=>{
   if(!current()||!frame.focus?.isConnected){clear();return true}
   if(frame.focus.matches(':disabled')||!frame.focus.getClientRects().length)return false;
   frame.focus.focus({preventScroll:true});const caret=frame.caret;
   if(caret?.node===frame.focus&&caret.start!==null&&caret.end!==null)try{caret.node.setSelectionRange(caret.start,caret.end,caret.direction??'none');caret.node.scrollTop=caret.top;caret.node.scrollLeft=caret.left}catch{}
   clear();return true;
  };
  requestAnimationFrame(()=>requestAnimationFrame(()=>{
   if(!current()){clear();return}
   for(const item of frame.scroll)if(item.node.isConnected){item.node.scrollTop=item.top;item.node.scrollLeft=item.left}window.scrollTo(frame.windowScroll.x,frame.windowScroll.y);
   if(!focus||restoreFocus())return;
   observer=new MutationObserver(()=>{restoreFocus()});observer.observe(document.body,{subtree:true,attributes:true,attributeFilter:['disabled','style']});timer=window.setTimeout(clear,10000);
  }));
 }
 function frameAvailable(frame:WorkspaceFrame){return frame.scopeKey===creationScopeKey&&(frame.data.view!=='editor'||!!projectRef.current.find(p=>p.id===frame.data.activeId)&&(!frame.branchId||storeRef.current?.snapshot(frame.data.activeId)?.project.branchId===frame.branchId))}
 function showJourneyFrame(side:'origin'|'target',showHelp:boolean){
  const current=journeyRef.current;if(!current)return false;const destination=current[side];if(!frameAvailable(destination)){toast.error('原工程或分支已变化，请从项目列表重新打开。现有草稿仍留在本页。');return false}
  const outgoing=captureFrame();const next={...current,[current.active]:outgoing,active:side};journeyRef.current=next;setJourney(next);restoreWorkspace(destination);setHelpOpen(showHelp);if(showHelp)helpFocus.current=destination.focus;else restoreFramePosition(destination,true);return true;
 }
 helpHistoryHandler.current=()=>{
  const marker=history.state?.orafoHelpJourney;const current=journeyRef.current;
  if(!current||marker?.id!==current.id)return false;
  if(marker.side==='origin'||marker.side==='target'){
   if(current.active===marker.side)return false;
   helpAttempt.current+=1;const showHelp=marker.side==='origin'&&returnMode.current==='help';returnMode.current='help';const destination=current[marker.side as 'origin'|'target'];showJourneyFrame(marker.side,showHelp);return showHelp||location.hash===destination.hash;
  }return false;
 };
 function returnToCreation(){helpAttempt.current+=1;const current=journeyRef.current;if(!current)return;if(current.active==='origin'){setHelpOpen(false);return}if(showJourneyFrame('origin',false))history.replaceState({...history.state,orafoHelpJourney:{id:current.id,side:'origin'}},'',current.origin.hash)}
 const clearHelpNavigation=()=>{setUnknownRoute(null);setFrameNavigationOnly(false);setWorkbenchNavigationRequest(undefined);setToolNavigationRequest(undefined);setBillingNavigationRequest(undefined)};
 const openAssets=()=>{clearHelpNavigation();setView('assets');setQuery('');history.pushState(null,'','#assets');window.dispatchEvent(new PopStateEvent('popstate'))};
 const selectLibraryProject=useCallback((id:string)=>{setLibraryProjectId(id);history.replaceState(null,'',projectLibraryHash(id))},[]);
 const refreshLibraryProject=useCallback(async(id:string)=>{const store=storeRef.current;if(!store)throw new Error('项目尚未就绪');await store.refresh(id)},[]);
 const homeDraftFirst=useRef(true);const homeImageEpoch=useRef(0);const homeCoverEpoch=useRef(0);const pendingHomeReference=useRef(initialHome?.reference??null);
 useLayoutEffect(()=>{if(homeDraftFirst.current){homeDraftFirst.current=false;return}homeDraft.client.setValue({mode,prompt,newOpen,draftMode,title:draftTitle,text:draftPrompt,style:draftStyle,ratio:draftRatio,cover:draftCover?draftImageLink(draftCover,draftCoverLink&&'id' in draftCoverLink?draftCoverLink.id:undefined):draftCoverLink,reference:reference?{id:reference.id,name:reference.name,category:reference.category,image:draftImageLink(reference.image,reference.localDraftImageId)!}:pendingHomeReference.current})},[mode,prompt,newOpen,draftMode,draftTitle,draftPrompt,draftStyle,draftRatio,draftCover,draftCoverLink,reference,homeDraft.client]);
 async function recoverHomeImages(value:HomeCreationDraft){const epoch=++homeImageEpoch.current,coverEpoch=homeCoverEpoch.current;pendingHomeReference.current=value.reference;const current=()=>epoch===homeImageEpoch.current;const load=async(link:DraftImageLink|null)=>{if(!link)return '';if('path' in link)return link.path;if('missing' in link){if(current())setImageWarning('参考图片未保存到本机，请重新选择原文件。');return ''}const image=await readDraftImage(creationScopeKey,link.id);if(!image&&current())setImageWarning('参考图片暂时无法恢复，请重新选择原文件；文字草稿已保留。');return image??''};try{const [cover,image]=await Promise.all([load(value.cover),load(value.reference?.image??null)]);if(!current())return;if(coverEpoch===homeCoverEpoch.current){setDraftCover(cover);setDraftCoverLink(value.cover)}if(value.reference&&image){pendingHomeReference.current=null;setReference({...value.reference,image,uploaded:true,...('id' in value.reference.image?{localDraftImageId:value.reference.image.id}:{})})}}catch{if(current())setImageWarning('参考图片暂时无法读取，请重新选择原文件；文字草稿已保留。')}}
 useEffect(()=>{if(initialHome)void recoverHomeImages(initialHome);return()=>{homeImageEpoch.current++}},[]);
 const restoreHomeDraft=(id:string)=>{homeDraft.client.restore(id);const value=homeDraft.client.getSnapshot().value;if(!value)return;setMode(value.mode);setPrompt(value.prompt);setNewOpen(value.newOpen);setDraftMode(value.draftMode);setDraftTitle(value.title);setDraftPrompt(value.text);setDraftStyle(value.style);setDraftRatio(value.ratio);setReference(null);setDraftCover('');setDraftCoverLink(value.cover);void recoverHomeImages(value)};
 useEffect(()=>{setTemporaryAssets([])},[session.workspace.id,session.user.id]);
 const referenceRef=useRef<HTMLInputElement>(null);const projectRef=useRef(projects);projectRef.current=projects;
 useEffect(()=>{
  let cancelled=false;
  const replace=(p:Project)=>{if(cancelled||storeRef.current!==store)return;setProjects(prev=>prev.map(item=>item.id===p.id?p:item));setArchived(prev=>prev.map(item=>item.id===p.id?p:item))};
  const store=createStore({session,onRemote:replace,onError:message=>{if(!cancelled&&storeRef.current===store)toast.error(message)}});
  storeRef.current=store;
  let navigation=0;
  const handleHash=()=>{
   if(helpHistoryHandler.current())return;
   const turn=++navigation;
   if(!location.hash){try{const raw=localStorage.getItem('orafo:last-creation-route:v1:'+creationScopeKey);if(raw&&isDraftResumeRoute(raw))history.replaceState(null,'',raw)}catch{}}
   const hashRaw=location.hash.slice(1);const hashQ=hashRaw.indexOf('?');const hash=hashQ>=0?hashRaw.slice(0,hashQ):hashRaw;
   setNavigationNotice('');
   const developerRoute=resolveDeveloperRoute(hash,developerAccess.current);
   if(developerRoute){setActiveSkillId(null);setUnknownRoute(developerRoute.denied?{hash:`#${hash}`,kind:'developer-access-denied'}:developerRoute.unknown?{hash:`#${hash}`,kind:'unknown-developer-tool'}:null);setView(developerRoute.tool||developerRoute.hash==='#developer'?'developer':'home');setDeveloperTool(developerRoute.tool);if(location.hash!==developerRoute.hash)history.replaceState(null,'',developerRoute.hash);return}
   const featuresRoute=resolveFeaturesRoute(hash,developerAccess.current);
   if(featuresRoute){setActiveSkillId(null);setUnknownRoute(featuresRoute.denied?{hash:`#${hash}`,kind:'developer-access-denied'}:null);setView(featuresRoute.hash==='#features'?'features':'home');if(location.hash!==featuresRoute.hash)history.replaceState(null,'',featuresRoute.hash);return}
   if(hash.startsWith('editor/')){setUnknownRoute(null);const id=hash.slice(7);if(projectRef.current.some(p=>p.id===id)){setActiveId(id);setView('editor')}else if(/^[a-f0-9-]{36}$/i.test(id)){void store.load(id).then(project=>{if(cancelled||turn!==navigation)return;projectRef.current=[project,...projectRef.current.filter(item=>item.id!==id)];setProjects(prev=>[project,...prev.filter(item=>item.id!==id)]);setActiveId(id);setView('editor')}).catch((reason)=>{if(!cancelled&&turn===navigation){setActiveId('');setView('projects');setUnknownRoute({hash:`#editor/${id}`,kind:reason instanceof Error && /不存在|未找到|删除|404|not found/i.test(reason.message)?'missing-project':'unavailable-project'});if(location.hash.startsWith('#editor/'))history.replaceState(null,'','#projects');toast.error((reason instanceof Error && /不存在|未找到|删除|404|not found/i.test(reason.message))?'项目不存在或已删除，已返回项目列表':'项目暂时无法打开，已返回项目列表，可以重试')}})}else{setView('projects');if(id)toast.error('项目链接无效，已返回项目列表')}}
   else if(hash.startsWith('skill/')){const id=hash.slice(6);if(skills.some(s=>s.id===id)){setUnknownRoute(null);setActiveSkillId(id);setView('skill')}else{setActiveSkillId(null);setUnknownRoute(id?{hash:`#skill/${id}`,kind:'unknown-skill'}:null);setView('skills');if(location.hash!=='#skills')history.replaceState(null,'','#skills')}}
   else if(['assets','asset-management','account','storage'].includes(hash)){setUnknownRoute(null);setActiveSkillId(null);setView(hash as View)}
   else if(hash.startsWith('assets/')){setUnknownRoute(null);setActiveSkillId(null);setView('explore');setFilter('mine');setLibraryProjectId(projectLibraryHashId('#'+hash)??'')}
   else if(hash==='discover'){setUnknownRoute(null);setActiveSkillId(null);setBotRoute(null);setBotId('');setView('knowledge')}
   else if(hash==='examples'){setUnknownRoute(null);setActiveSkillId(null);setView('explore');setFilter('all')}
   else if(hash==='tools'||hash.startsWith('tools/')){setUnknownRoute(null);setActiveSkillId(null);setView('tools');setToolNavigationRequest(hash==='tools'||hash==='tools/connections'?{id:crypto.randomUUID(),target:hash==='tools/connections'?'connections':'tools'}:undefined)}
   else if(hash==='messages'||hash.startsWith('messages/')){setUnknownRoute(null);setActiveSkillId(null);setView('messages')}
   else if((()=>{
    const raw=hash.startsWith('#')?hash:'#'+hash;
    const {path}=splitHashRoute(raw);
    const clean=path.split('?')[0];
    if(clean==='bot/local-assistant'){
      setUnknownRoute(null);setActiveSkillId(null);
      setBotRoute({kind:'local-assistant',hash:'#bot/local-assistant'});setBotId('');
      setShellMode('bot');setModePersistKind(writeStudioShellMode('bot')?null:'write-fail');setView('bot');return true;
    }
    if(clean.startsWith('bot/')&&clean.length>4){
      const id=decodeURIComponent(clean.slice(4));
      if(id){
        setUnknownRoute(null);setActiveSkillId(null);setBotId(id);setBotRoute(null);
        setShellMode('bot');setModePersistKind(writeStudioShellMode('bot')?null:'write-fail');setView('bot-detail');return true;
      }
    }
    const bot=resolveBotRoute(raw);
    if(bot){
      setUnknownRoute(null);setActiveSkillId(null);setBotRoute(bot);setBotId('');
      setShellMode('bot');setModePersistKind(writeStudioShellMode('bot')?null:'write-fail');
      if(bot.kind==='admin'||bot.kind==='admin-new'||bot.kind==='admin-supervise'||bot.kind==='admin-supervise-detail'||(bot.kind==='not-open'&&clean.startsWith('bot-admin'))){setView('bot-admin');}
      else{setView('bot');}
      return true;
    }
    return false;
   })()){}
   else if((()=>{const {path,query}=splitHashRoute(hash);if(['home','projects','explore','skills','knowledge','director','creative-admin'].includes(path)){setUnknownRoute(null);setActiveSkillId(null);setBotRoute(null);setBotId('');if(path==='home'){const fromQuery=shellModeFromHash('#'+hash);const inspected=fromQuery?null:inspectStudioShellMode();const next=fromQuery??(inspected?.mode??'agent');setShellMode(next);if(fromQuery){setModePersistKind(writeStudioShellMode(fromQuery)?null:'write-fail')}else if(inspected?.status==='fail'){setModePersistKind('read-fail')}else{setModePersistKind(null)}const wanted=homeHashForMode(next);if(location.hash!==wanted&&(!!fromQuery||(next==='bot'&&!query.includes('mode='))))history.replaceState(null,'',wanted)}if(path==='explore')setFilter('all');setView(path as View);return true}return false})()){}
   else{setActiveSkillId(null);setBotRoute(null);setBotId('');setUnknownRoute(hash?{hash:`#${hash}`,kind:'unknown-link'}:null);setView('home')}
  };
  window.addEventListener('hashchange',handleHash);window.addEventListener('popstate',handleHash);
  const flush=()=>store.flushNow();window.addEventListener('pagehide',flush);
  (async()=>{
   const attempt=++activeAttempt.current;homeListTicket.current={mode:homeShellModeRef.current,epoch:attempt};const listTicket={...homeListTicket.current};
   const opening=location.hash.match(/^#editor\/([a-f0-9-]{36})$/i)?.[1];
   try{
    if(opening){try{const project=await store.load(opening);if(cancelled)return;projectRef.current=[project];setProjects([project]);setReady(true);handleHash()}catch{if(!cancelled)toast.error('项目暂时无法打开，可以重试')}}
    const list=await store.list('active',opening?[opening]:[]);if(cancelled||attempt!==activeAttempt.current||!shouldAcceptHomeModeListResult(homeListTicket.current,listTicket))return;
    const current=new Map(projectRef.current.map(project=>[project.id,project]));
    const merged=curateProjects([...current.values(),...list.filter(project=>!current.has(project.id))]);
    projectRef.current=merged;setProjects(merged);setActiveList('ready');
   }
   catch(error){if(!cancelled&&attempt===activeAttempt.current&&shouldAcceptHomeModeListResult(homeListTicket.current,listTicket)){const phase=homeProjectsPhaseFromError(error);setActiveList(phase);const failed=projectListState({phase,count:0,query:'',message:error instanceof Error?error.message:undefined});if(failed)toast.error(failed.title)}}
   finally{if(!cancelled){setReady(true);handleHash()}}
  })();
  return()=>{cancelled=true;navigation+=1;activeAttempt.current+=1;archivedAttempt.current+=1;resumeVisit.current+=1;window.removeEventListener('hashchange',handleHash);window.removeEventListener('popstate',handleHash);window.removeEventListener('pagehide',flush);if(storeRef.current===store)storeRef.current=null;store.dispose()};
 },[creationScopeKey]);
 useEffect(()=>{storeRef.current?.resumeAll()},[session]);
 useEffect(()=>{window.dispatchEvent(new PopStateEvent('popstate'))},[developer,session.role]);
 useEffect(()=>{
  let cancelled=false;
  const load=()=>{getCapabilities().then(list=>{if(!cancelled){setCapabilities(list);setCapabilitiesError(null)}}).catch(cause=>{if(!cancelled)setCapabilitiesError(shownError(cause,PAGE_CAPABILITIES_READ_FAILURE_COPY))})};
  load();
  window.addEventListener('focus',load);
  return()=>{cancelled=true;window.removeEventListener('focus',load)};
 },[session.user.id]);
 useEffect(()=>{
  if(info!=='account')return;
  let cancelled=false;
  setAccountModel(null);
  Promise.all([getCapabilities(),getUsage()]).then(([capabilities,usage])=>{if(!cancelled)setAccountModel({capabilities,usage})},()=>{if(!cancelled)setAccountModel('error')});
  return()=>{cancelled=true};
 },[info]);
 useEffect(()=>{if(projectFilter!=='archived'||!storeRef.current)return;const store=storeRef.current;const attempt=++archivedAttempt.current;setArchivedList('loading');void store.list('archived').then(list=>{if(attempt!==archivedAttempt.current)return;setArchived(list);setArchivedList('ready')}).catch(error=>{if(attempt!==archivedAttempt.current)return;const phase=homeProjectsPhaseFromError(error);setArchivedList(phase);const failed=projectListState({phase,count:0,query:'',message:error instanceof Error?error.message:undefined});if(failed)toast.error(failed.title)});return()=>{archivedAttempt.current+=1}},[projectFilter]);

 useEffect(()=>{
  if(!ready||view!=='home')return;
  const store=storeRef.current;if(!store)return;
  const visit=++resumeVisit.current;
  const pending=projectRef.current.flatMap(project=>{
   const snapshot=store.snapshot(project.id);
   const branchId=snapshot?.project.branchId;
   if(!snapshot||!branchId)return [];
   return [{project,snapshot,branchId}];
  });
  if(pending.length)void (async()=>{
   const settled=await Promise.all(pending.map(async({project,snapshot,branchId})=>{
    try{
     const runs=await listRuns(project.id,branchId);
     return {id:project.id,ok:true as const,label:resumeLabel({runs,candidates:Object.values(snapshotCandidates(snapshot)).flat(),cards:[project.script,...project.characters,...project.scenes,...project.shots].map(card=>card.id),...resumeMarks(project.id,localStorage)})};
    }catch{return {id:project.id,ok:false as const}}
   }));
   if(visit!==resumeVisit.current)return;
   setResumeLabels(prev=>{
    if(visit!==resumeVisit.current)return prev;
    const next={...prev};let changed=false;
    for(const item of settled){
     if(!item.ok)continue;
     if(item.label){if(next[item.id]!==item.label){next[item.id]=item.label;changed=true}}
     else if(next[item.id]){delete next[item.id];changed=true}
    }
    return changed?next:prev;
   });
  })();
  return()=>{resumeVisit.current+=1};
 },[ready,view]);
 useEffect(()=>{const remember=()=>{if(helpOpenRef.current)return;const hash=location.hash||'#home';if(isDraftResumeRoute(hash))try{localStorage.setItem('orafo:last-creation-route:v1:'+creationScopeKey,hash)}catch{}};remember();window.addEventListener('hashchange',remember);window.addEventListener('popstate',remember);window.addEventListener('pagehide',remember);return()=>{remember();window.removeEventListener('hashchange',remember);window.removeEventListener('popstate',remember);window.removeEventListener('pagehide',remember)}},[creationScopeKey,view,activeId]);
 const applyShellMode=(next:StudioShellMode)=>{const persisted=writeStudioShellMode(next);setShellMode(next);setModePersistKind(persisted?null:'write-fail');const dest=resolveHomeDualModeSurface(next).destination;if(next==='agent'){setBotRoute(null);setBotId('');if(view==='bot'||view==='bot-detail'||view==='bot-admin'||view==='home'){setView('home');history.pushState(null,'',dest);if(persisted)window.dispatchEvent(new HashChangeEvent('hashchange'));}else if(location.hash.startsWith('#home'))history.replaceState(null,'',dest);}else{if(view==='home'||view==='bot'||view==='bot-detail'||view==='bot-admin'){setBotRoute(null);setBotId('');setView('home');history.pushState(null,'',dest);if(persisted)window.dispatchEvent(new HashChangeEvent('hashchange'));}}};
 const navigate=(next:View)=>{setNavigationNotice('');clearHelpNavigation();const target=next==='developer'&&!developer?'home':next;setView(target);if(target==='bot')setBotId('');if(target==='explore')setFilter('all');setQuery('');if(target==='tools')setToolNavigationRequest({id:crypto.randomUUID(),target:'tools'});if(target!=='editor'&&target!=='skill'){setActiveSkillId(null);history.pushState(null,'',target==='developer'?(developerTool?developerHash(developerTool):'#developer'):`#${target}`);window.scrollTo({top:0,behavior:'smooth'})}};
 const openDeveloperTool=(tool:DeveloperTool)=>{clearHelpNavigation();if(!developer){navigate('home');return}setDeveloperTool(tool);setView('developer');setQuery('');setActiveSkillId(null);navigateHash(developerHash(tool))};
 const startNew=(nextMode:Mode=mode,idea?:Idea)=>{homeCoverEpoch.current++;const turn=homeCoverEpoch.current;const scope=creationScopeKey;setDraftMode(nextMode);setDraftTitle(idea?.title||'');setDraftPrompt(idea?.prompt||prompt);setDraftStyle(idea?.category==='anime'?'手绘动画':idea?.category==='fantasy'?'超现实':idea?.category==='ad'?'商业广告':'电影写实');setDraftRatio('16:9');if(idea?.image){setDraftCover('');setDraftCoverLink(null);void fetch(idea.image).then(response=>{if(!response.ok)throw new Error('unreadable');return response.blob()}).then(blob=>dataUrlFromBlob(blob)).then(data=>{if(turn!==homeCoverEpoch.current||creationScopeKey!==scope)return;setDraftCover(data);setDraftCoverLink(draftImageLink(data));toast.message('参考画面已带入，创建工程时会保存为工程参考')}).catch(()=>{if(turn!==homeCoverEpoch.current||creationScopeKey!==scope)return;toast.message('参考画面暂时无法带入，将只按文字描述创建')})}else{setDraftCover(reference?.image||'');setDraftCoverLink(draftImageLink(reference?.image||'',reference?.localDraftImageId))}setNewOpen(true)};
 const openCreated=useCallback((p:Project,message:string)=>{clearHelpNavigation();rememberEditorReturn(creationScopeKey,view);setProjects(prev=>[p,...prev.filter(item=>item.id!==p.id)]);setActiveId(p.id);setView('editor');history.pushState(null,'',`#editor/${p.id}`);if(message)toast.success(message)},[creationScopeKey,view]);
 const commitNew=useCallback(async(input:NewProjectInput, notice?: string, prepare?: (project: Project) => Project, planning: 'automatic' | 'manual' = 'automatic', options?: {isCurrent:()=>boolean;preserveHomeDraft?:boolean;create?:()=>Promise<Project>})=>{
  const store=storeRef.current;if(!store){toast.error(homeStudioCreateNotReadyMessage());return undefined;}const createScopeKey=creationOpenScope.current.scopeKey;const createFrameId=frameIdRef.current;
  const attached=input.cover?.startsWith('data:')?input.cover:'';
  const creating=attached?{...input,cover:''}:input;
  const pending=creating.blank?undefined:toast.loading('正在创建项目…');
  try{
   const p=await(options?.create?options.create():store.create(creating));
   if(!isRealProjectId(p.id)){toast.error(homeStudioCreateFailureMessage(new Error('missing server project id')));return undefined;}
   if(attached){
    let prepared:File|null=null;
    try{prepared=await prepareReferenceImage(await fileFromDataUrl(attached,reference?.image===attached?reference.name:'参考图'))}
    catch{toast.error(REFERENCE_REJECT_MESSAGE)}
    if(prepared){
     try{
      await store.addReference(p.id,prepared);
      toast.success('参考图已更新');
     }catch{
      toast.error('参考图没有更新，可以重试');
     }
    }
   }
   if(storeRef.current===store&&creationOpenScope.current.scopeKey===createScopeKey&&frameIdRef.current===createFrameId&&(!options||options.isCurrent())){openCreated(p,notice||(creating.blank?'':'已创建'));setNewOpen(false);if(!options?.preserveHomeDraft){homeImageEpoch.current++;pendingHomeReference.current=null;setPrompt('');setReference(null)}}else if(storeRef.current===store&&creationOpenScope.current.scopeKey===createScopeKey){setProjects(prev=>[p,...prev.filter(item=>item.id!==p.id)])}if(pending!==undefined)toast.dismiss(pending);
   const mergeScript=(live:Project|undefined,incoming:Project)=>!live||(live.script.prompt?.length??0)<=(incoming.script.prompt?.length??0)?incoming:{...incoming,script:{...incoming.script,prompt:live.script.prompt,messages:live.script.messages??incoming.script.messages,scriptStudio:live.script.scriptStudio??incoming.script.scriptStudio}};
   const adopt=async(incoming:Project)=>{const saved=mergeScript(projectRef.current.find(item=>item.id===incoming.id),incoming);projectRef.current=[saved,...projectRef.current.filter(item=>item.id!==saved.id)];setProjects(prev=>[saved,...prev.filter(item=>item.id!==saved.id)]);current=saved;store.update(saved);await store.flushAll()};
   let current=p;
   if(prepare){current=prepare(p);setProjects(prev=>prev.map(item=>item.id===current.id?current:item));projectRef.current=projectRef.current.map(item=>item.id===current.id?current:item);store.update(current)}
   if(planning==='manual')return current;
   try{
    const outcome=await fillPosterPlan({project:p,branchId:store.snapshot(p.id)?.project.branchId??'',latest:()=>projectRef.current.find(item=>item.id===p.id)??p});
    if(outcome.notice)toast(outcome.notice);
    if(outcome.wrote)await adopt(outcome.project);
   }catch{toast(POSTER_PLAN_REJECT)}
   try{
    const branchId=store.snapshot(p.id)?.project.branchId??'';
    if(isLongFilm(current)&&!creating.remake){
     const film=await fillLongFilm({project:current,branchId,latest:()=>projectRef.current.find(item=>item.id===p.id)??current,journal:{session},persist:adopt,onSegment:count=>toast.message(`十分钟分镜已保存 ${count}/10 段`)});
     if(film.notice)toast(film.notice);
    }else{
     const film=await fillFilmPlan({project:current,branchId,latest:()=>projectRef.current.find(item=>item.id===p.id)??current,remake:!!creating.remake,journal:{session}});
     if(film.notice)toast(film.notice);
     if(film.wrote)await adopt(film.project);
     if(film.runId&&film.job?.state==='ready'&&!film.notice&&!film.conflicts?.length)markFilmPlanApplied({session,projectId:p.id,branchId},film.runId);
    }
   }catch{toast(FILM_PLAN_REJECT)}
   return current;
  }
  catch(error){toast.error(homeStudioCreateFailureMessage(error));return undefined}
  finally{if(pending!==undefined)toast.dismiss(pending)}
 },[openCreated,reference,session]);
 const importProject=async(imported:Project)=>{const store=storeRef.current;if(!store)return;try{openCreated(await store.importProject(imported),'已导入项目')}catch(error){toast.error(shownError(error,'导入失败，可以再试一次'))}};
 const startArchiveImport=()=>{setArchiveImportTarget(null);setArchiveImportOpen(true)};
 const changeArchiveImportOpen=(open:boolean)=>{setArchiveImportOpen(open);if(open)return;setArchiveImportTarget(null);const store=storeRef.current;if(!store)return;const attempt=++activeAttempt.current;void store.list('active','all').then(list=>{if(storeRef.current!==store||attempt!==activeAttempt.current)return;const current=new Map(projectRef.current.map(project=>[project.id,project]));const merged=curateProjects([...current.values(),...list.filter(project=>!current.has(project.id))]);projectRef.current=merged;setProjects(merged);setActiveList('ready')}).catch(()=>{if(storeRef.current===store&&attempt===activeAttempt.current)toast.error('项目列表暂时无法刷新，已导入工程仍保留，可稍后重新读取')})};
 const [duplicating,setDuplicating]=useState<Record<string,boolean>>({});const duplicateKeys=useRef(new Map<string,string>());
 const duplicate=async(p:Project)=>{const store=storeRef.current;if(!store)return;const key=duplicateKeys.current.get(p.id)??crypto.randomUUID();duplicateKeys.current.set(p.id,key);setDuplicating(prev=>({...prev,[p.id]:true}));try{const copy=await store.duplicate(p.id,key);setProjects(prev=>[copy,...prev]);duplicateKeys.current.delete(p.id);toast.success('已创建项目副本')}catch(error){toast.error(shownError(error,'复制失败，可以再试一次'))}finally{setDuplicating(prev=>({...prev,[p.id]:false}))}};
 const setProjectArchived=async(id:string,value:boolean)=>{const store=storeRef.current;if(!store)return false;try{await store.setArchived(id,value);if(value){setProjects(prev=>prev.filter(p=>p.id!==id));if(view==='editor'&&activeId===id)navigate('projects');toast.success('项目已移到已归档，可随时恢复')}else{setArchived(prev=>prev.filter(p=>p.id!==id));const restored=await store.load(id);setProjects(prev=>curateProjects([restored,...prev.filter(p=>p.id!==id)]));toast.success('项目已恢复')}return true}catch(error){toast.error(shownError(error,'操作失败，可以再试一次'));return false}};
 useEffect(()=>{type Tool={name:string;title:string;description:string;inputSchema:object;annotations:{readOnlyHint:boolean};execute:(input:unknown)=>unknown};const context=(document as Document&{modelContext?:{registerTool:(tool:Tool,options:{signal:AbortSignal})=>void|Promise<void>}}).modelContext;if(!context?.registerTool)return;const lifecycle=new AbortController();const register=(tool:Tool)=>{try{Promise.resolve(context.registerTool(tool,{signal:lifecycle.signal})).catch(()=>{})}catch{}};
 register({name:'list_local_projects',title:'查看本机创作项目',description:'读取本机工作室里的 梦绘星图项目摘要。',inputSchema:{type:'object',properties:{},additionalProperties:false},annotations:{readOnlyHint:true},execute:()=>projectRef.current.map(p=>({id:p.id,title:p.title,kind:p.kind,shots:p.shots.length}))});
 register({name:'create_local_project',title:'创建本机创作项目',description:'在本机工作室创建一个项目并打开画布，不调用生成服务。',inputSchema:{type:'object',properties:{title:{type:'string',minLength:1,maxLength:60},prompt:{type:'string',maxLength:4000},kind:{type:'string',enum:['agent','video','image','audio']}},required:['title','prompt','kind'],additionalProperties:false},annotations:{readOnlyHint:false},execute:async input=>{if(!input||typeof input!=='object')throw Error('需要项目参数');const p=input as Record<string,unknown>;if(typeof p.title!=='string'||!p.title.trim()||p.title.length>60||typeof p.prompt!=='string'||p.prompt.length>4000||typeof p.kind!=='string'||!Object.keys(modeNames).includes(p.kind))throw Error('项目参数无效');const created=await commitNew({title:p.title,prompt:p.prompt,kind:p.kind as Mode,style:'电影写实',ratio:'16:9'},undefined,undefined,'manual');if(!created)throw Error('项目创建失败');return{id:created.id,title:created.title,status:'created',view:'editor'}}});return()=>lifecycle.abort()},[commitNew]);
 const updateProject=(p:Project)=>{projectRef.current=projectRef.current.map(item=>item.id===p.id?p:item);setProjects(prev=>prev.map(item=>item.id===p.id?p:item));storeRef.current?.update(p)};
 const recoverOriginalFilmPlan=async(projectId:string)=>{
  const store=storeRef.current;if(!store)throw new Error('项目尚未就绪');
  await store.flushAll();
  const branchId=store.snapshot(projectId)?.project.branchId;
  const current=projectRef.current.find(item=>item.id===projectId);
  if(!current||!branchId)throw new Error('原项目或分支尚未就绪');
  if(isLongFilm(current)){const outcome=await fillLongFilm({project:current,branchId,journal:{session},recoveryOnly:true,latest:()=>projectRef.current.find(item=>item.id===projectId)??current,persist:async incoming=>{updateProject(incoming);await store.flushAll();await store.refresh(projectId)}});return outcome.notice||'原分段已核对并保存，没有提交新的分段。'}
  const jobs=filmPlanJobs({session,projectId,branchId}).filter(isActiveFilmPlanJob);
  if(!jobs.length)return '没有待恢复的原文字方案；未重新生成。';
  const notices:string[]=[];
  for(const job of jobs){
   const outcome=await recoverFilmPlan({session,job,project:current,branchId,latest:()=>projectRef.current.find(item=>item.id===projectId)??current});
   if(outcome.wrote||(outcome.runId&&outcome.job?.state==='ready'&&!outcome.notice&&!outcome.conflicts?.length)){updateProject(outcome.project);await store.flushAll();await store.refresh(projectId)}
   if(outcome.runId&&outcome.job?.state==='ready'&&!outcome.notice&&!outcome.conflicts?.length){markFilmPlanApplied({session,projectId,branchId},outcome.runId);notices.push('原文字方案已核对并保存。')}
   else notices.push(outcome.notice||'原方案仍需核对，未重新生成。');
  }
  return notices.join(' ');
 };
 const continueLongFilmPlan=async(projectId:string)=>{
  const store=storeRef.current;if(!store)throw new Error('项目尚未就绪');
  await store.flushAll();
  const branchId=store.snapshot(projectId)?.project.branchId;
  const current=projectRef.current.find(item=>item.id===projectId);
  if(!current||!branchId||!isLongFilm(current))throw new Error('十分钟原作品尚未就绪');
  const outcome=await fillLongFilm({project:current,branchId,journal:{session},latest:()=>projectRef.current.find(item=>item.id===projectId)??current,persist:async incoming=>{updateProject(incoming);await store.flushAll();await store.refresh(projectId)},onSegment:count=>toast.message(`十分钟分镜已保存 ${count}/10 段`)});
  return outcome.notice||'十段分镜已保存，可逐段制作和重做。';
 };
 const retryOriginalFilmPlan=async(projectId:string)=>{
  const store=storeRef.current;if(!store)throw new Error('项目尚未就绪');
  await store.flushAll();
  const branchId=store.snapshot(projectId)?.project.branchId;
  const current=projectRef.current.find(item=>item.id===projectId);
  if(!current||!branchId)throw new Error('原项目或分支尚未就绪');
  const job=filmPlanJobs({session,projectId,branchId}).find(job=>isActiveFilmPlanJob(job)&&job.state==='rejected'&&job.failure?.code==='OUTPUT_INCOMPLETE'&&job.failure.finishReason==='length');
  if(!job)throw new Error('尚未核实原文字方案截断失败，请先核对原任务。');
  if(isLongFilm(current))longFilmProgress(current,filmPlanJobs({session,projectId,branchId}));
  const outcome=await retryFilmPlanAfterConfirmedFailure({session,project:current,branchId,range:job.range,failedRunId:job.runId,confirmNewPlan:true,latest:()=>projectRef.current.find(item=>item.id===projectId)??current,assertFreshBeforeCreate:isLongFilm(current)?createLongFilmFreshGuard({project:current,branchId,journal:{session},latest:()=>projectRef.current.find(item=>item.id===projectId)??current},job.range):undefined});
  if(outcome.wrote||(outcome.runId&&outcome.job?.state==='ready'&&!outcome.notice&&!outcome.conflicts?.length)){updateProject(outcome.project);await store.flushAll();await store.refresh(projectId)}
  if(outcome.runId&&outcome.job?.state==='ready'&&!outcome.notice&&!outcome.conflicts?.length){markFilmPlanApplied({session,projectId,branchId},outcome.runId);return '新的文字方案已生成并保存，原失败记录保留。'}
  return outcome.notice||'新文字方案已保留原任务身份，请核对原运行。';
 };
 const repairOriginalFilmPlan=async(projectId:string)=>{
  const store=storeRef.current;if(!store)throw new Error('项目尚未就绪');
  await store.flushAll();
  const branchId=store.snapshot(projectId)?.project.branchId;
  const current=projectRef.current.find(item=>item.id===projectId);
  if(!current||!branchId)throw new Error('原项目或分支尚未就绪');
  const jobs=filmPlanJobs({session,projectId,branchId});
  const job=jobs.find(job=>isActiveFilmPlanJob(job)&&!job.failure);
  if(!job)throw new Error('没有可核对的原文字输出');
  if(isLongFilm(current))longFilmProgress(current,jobs);
  const outcome=await repairInvalidFilmPlan({session,project:current,branchId,range:job.range,originalRunId:job.runId,confirmNewPlan:true,latest:()=>projectRef.current.find(item=>item.id===projectId)??current,assertFreshBeforeCreate:isLongFilm(current)?createLongFilmFreshGuard({project:current,branchId,journal:{session},latest:()=>projectRef.current.find(item=>item.id===projectId)??current},job.range):undefined});
  if(outcome.wrote||(outcome.runId&&outcome.job?.state==='ready'&&!outcome.notice&&!outcome.conflicts?.length)){updateProject(outcome.project);await store.flushAll();await store.refresh(projectId)}
  if(outcome.runId&&outcome.job?.state==='ready'&&!outcome.notice&&!outcome.conflicts?.length){markFilmPlanApplied({session,projectId,branchId},outcome.runId);return '修复方案已保存，原文字输出和用量记录保留。'}
  return outcome.notice||'修复方案已保留原任务身份，请核对原运行。';
 };
 const rebuildOriginalFilmPlan=async(projectId:string)=>{
  const store=storeRef.current;if(!store)throw new Error('项目尚未就绪');
  await store.flushAll();
  const branchId=store.snapshot(projectId)?.project.branchId;
  const current=projectRef.current.find(item=>item.id===projectId);
  if(!current||!branchId)throw new Error('原项目或分支尚未就绪');
  const jobs=filmPlanJobs({session,projectId,branchId});
  const job=jobs.find(isActiveFilmPlanJob);
  if(!job)throw new Error('没有可核对的原文字任务');
  if(isLongFilm(current))longFilmProgress(current,jobs);
  const outcome=await rebuildFilmPlanAfterPreDispatchFailure({session,project:current,branchId,range:job.range,originalRunId:job.runId,confirmNewPlan:true,latest:()=>projectRef.current.find(item=>item.id===projectId)??current,assertFreshBeforeCreate:isLongFilm(current)?createLongFilmFreshGuard({project:current,branchId,journal:{session},latest:()=>projectRef.current.find(item=>item.id===projectId)??current},job.range):undefined});
  if(outcome.wrote||(outcome.runId&&outcome.job?.state==='ready'&&!outcome.notice&&!outcome.conflicts?.length)){updateProject(outcome.project);await store.flushAll();await store.refresh(projectId)}
  if(outcome.runId&&outcome.job?.state==='ready'&&!outcome.notice&&!outcome.conflicts?.length){markFilmPlanApplied({session,projectId,branchId},outcome.runId);return '文字方案已保存，原派发前失败记录保留。'}
  return outcome.notice||'新候选已保留原任务身份，请核对原运行。';
 };
 const beginCreation=async(brief:CreationStart)=>{
  if(brief.hold)return;
  const studioNow=brief.mode!=='general'||!!brief.task||!!brief.scriptInstruction||!!brief.paintFirst;
  const created=await commitNew({title:brief.title,prompt:brief.prompt,kind:brief.kind,style:brief.style,ratio:brief.ratio,...(brief.cover?{cover:brief.cover}:{}),...(brief.kind==='image'&&brief.count?{count:brief.count}:{}),...((brief.kind==='video'||brief.kind==='agent')&&brief.duration?{duration:brief.duration}:{})},brief.notice,studioNow?project=>({...project,script:{...project.script,scriptStudio:{mode:brief.mode,section:'outline',issues:[],...(brief.task?{task:brief.task}:{}),...(brief.scriptInstruction?{pendingInstruction:brief.scriptInstruction,reveal:true}:{}),...(brief.paintFirst?{paintFirst:true}:{})}}}):undefined);
  if(!created)return;
  setMode(brief.kind);
 };
 const openProject=(p:Project)=>{clearHelpNavigation();rememberEditorReturn(creationScopeKey,view);if(projectNeedsLoad(p.id,projectRef.current)){const store=storeRef.current;if(!store){toast.error('工程暂时无法打开，可以重试');return}void store.load(p.id).then(loaded=>{projectRef.current=[loaded,...projectRef.current.filter(item=>item.id!==loaded.id)];setProjects(prev=>[loaded,...prev.filter(item=>item.id!==loaded.id)]);setActiveId(loaded.id);setView('editor');history.pushState(null,'',`#editor/${loaded.id}`);window.scrollTo(0,0)}).catch(()=>toast.error('工程暂时无法打开，可以重试'));return}setActiveId(p.id);setView('editor');history.pushState(null,'',`#editor/${p.id}`);window.scrollTo(0,0)};
 async function openAssetUsage(projectId:string,hint?:{entityId?:string;takeId?:string;clip?:{trackName:string;startTick:number;durationTick:number;timebase:number}}){
  const store=storeRef.current;if(!store)return;const epoch=creationOpenScope.current.epoch,hash=location.hash;const current=()=>storeRef.current===store&&creationOpenScope.current.epoch===epoch&&location.hash===hash;
  try{const project=await store.load(projectId);if(!current())return;const branchId=store.snapshot(projectId)?.project.branchId;if(!branchId)throw new Error('工程范围尚未核对');let timeline:Awaited<ReturnType<typeof store.readFilm>>|undefined;if(hint?.clip&&!hint.entityId)timeline=await store.readFilm(projectId);if(!current())return;openCreated(project,'已打开原素材所在项目');
   if(hint?.entityId)setWorkbenchNavigationRequest({id:crypto.randomUUID(),projectId,branchId,target:'workflow',entityId:hint.entityId});
   else if(hint?.clip&&timeline){const matches=[...timeline.picture,...timeline.narration].filter(clip=>clip.kind==='media'&&clip.takeId===hint.takeId&&clip.startTick===hint.clip!.startTick&&clip.durationTick===hint.clip!.durationTick&&clip.timebase===hint.clip!.timebase);if(matches.length===1){const clip=matches[0];if(clip.kind==='media'&&clip.takeId&&Number.isSafeInteger(clip.revision))setWorkbenchNavigationRequest({id:crypto.randomUUID(),projectId,branchId,target:'timeline',timeline,location:{usageId:clip.id,takeId:clip.takeId,revision:clip.revision!}})}else setNavigationNotice('已打开原项目；片段引用已变化或存在多处匹配，请在生成历史或时间线核对。')}
  }catch(error){if(current())toast.error(shownError(error,'原素材关联暂时无法打开，请重试'))}
 }
 useEffect(()=>{
  const openImport=(event:Event)=>{const value=(event as CustomEvent<{workspaceId?:string;userId?:string;operationId?:string}>).detail;if(value?.workspaceId!==session.workspace.id||value.userId!==session.user.id)return;if(typeof value.operationId!=='string'||!/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value.operationId))return;setArchiveImportTarget(value.operationId);setArchiveImportOpen(true)};
  const useResource=(event:Event)=>{const value=(event as CustomEvent<{workspaceId?:string;userId?:string;revision?:number;kind?:string;id?:string}>).detail;if(value?.workspaceId!==session.workspace.id||value.userId!==session.user.id||!value.id)return;const store=storeRef.current,epoch=creationOpenScope.current.epoch,hash=location.hash,resourceFrameId=frameIdRef.current;const current=()=>storeRef.current===store&&creationOpenScope.current.epoch===epoch&&location.hash===hash&&frameIdRef.current===resourceFrameId;void readAuthoring().then(async document=>{if(!current())return;if(document.revision!==value.revision)throw new Error('私有资源已更新，请重新读取并使用固定版本');if(value.kind==='skill'){const skill=document.skills.find(item=>item.id===value.id);if(!skill)throw new Error('此技能已不可用');await commitNew({title:skill.name.slice(0,60),prompt:skill.instruction,kind:'agent',style:'电影写实',ratio:'16:9'},'已创建私有技能材料工程',undefined,'manual',{preserveHomeDraft:true,isCurrent:current})}else if(value.kind==='plugin'){const plugin=document.plugins.find(item=>item.id===value.id);if(!plugin)throw new Error('此扩展已不可用');setResourceContext({resource:plugin,scope:creationScopeKey});setView('tools');setActiveSkillId(null);history.pushState(null,'','#tools/'+encodeURIComponent(plugin.toolId));window.dispatchEvent(new HashChangeEvent('hashchange'))}}).catch(error=>{if(current())toast.error(shownError(error,'私有资源暂时无法使用'))})};
  window.addEventListener('orafo:open-archive-import',openImport);window.addEventListener('orafo:use-private-resource',useResource);return()=>{window.removeEventListener('orafo:open-archive-import',openImport);window.removeEventListener('orafo:use-private-resource',useResource)}
 },[creationScopeKey]);
 const openResourcePane=(pane:CreationResourcePane)=>{clearHelpNavigation();setActiveSkillId(null);setView(pane==='skills'?'skills':'tools');if(pane!=='skills')setToolNavigationRequest({id:crypto.randomUUID(),target:pane});history.pushState(null,'',pane==='skills'?'#skills':pane==='connections'?'#tools/connections':'#tools')};
 const openSkill=(skill:Skill)=>{clearHelpNavigation();
  setActiveSkillId(skill.id);
  setView('skill');
  const next=`#skill/${skill.id}`;
  if(location.hash!==next){
   const url=new URL(location.href);
   url.hash=`skill/${skill.id}`;
   history.pushState(history.state,'',url);
  }
  window.scrollTo({top:0,behavior:'smooth'});
 };
 const toggleSkillStar=(id:string)=>{setStarredSkills(prev=>prev.includes(id)?prev.filter(item=>item!==id):[...prev,id]);toast.message(starredSkills.includes(id)?'已从本机收藏移除':'已收藏到本机（当前跟随本机浏览器与账号）')};
 const useSkill=async(skill:Skill,idea:string)=>{if(skill.id==='product-ad'){setProductProjectId(activeId||projects[0]?.id||'');setProductInstruction(idea);setProductChoice(true);return true;}if(isCreationSkillId(skill.id)){setSkillProjectId(activeId||projects[0]?.id||'');setSkillChoice({skillId:skill.id,instruction:idea});return true;}try{const input=manualSkillInput(skill,idea),store=storeRef.current;if(!store)return undefined;const epoch=creationOpenScope.current.epoch,hash=location.hash,cacheKey=skillCacheScope?cacheScopeKey(skillCacheScope):null;const isCurrent=()=>cacheKey!==null&&skillCacheRef.current!==null&&cacheScopeKey(skillCacheRef.current)===cacheKey&&storeRef.current===store&&creationOpenScope.current.epoch===epoch&&creationOpenScope.current.scopeKey===creationScopeKey&&location.hash===hash;return await commitNew(input,'已带入技能，可在画布中继续创作',undefined,'manual',{preserveHomeDraft:true,isCurrent,create:()=>createManualSkillProject(session,skill.id,idea,input,{create:operationId=>store.create(input,operationId,isCurrent),load:id=>store.load(id),isCurrent,cacheScope:skillCacheScope,getCacheScope:()=>skillCacheRef.current,onRetained:message=>toast(message)})})}catch(error){toast.error(shownError(error,'创作要求过长，请精简后再使用'));return undefined}};
 const toggleFavorite=(p:Project)=>{updateProject({...p,favorite:!p.favorite});toast.success(p.favorite?'已取消收藏':'已收藏项目')};
 const active=projects.find(p=>p.id===activeId);
 useEffect(()=>{if(productTarget&&(productTarget.scopeKey!==creationScopeKey||view!=='editor'||activeId!==productTarget.projectId))setProductTarget(null)},[productTarget,creationScopeKey,view,activeId]);
 async function openProductVisual(projectId:string,instruction=''){
  if(productSelectingRef.current)return;
  const store=storeRef.current,epoch=creationOpenScope.current.epoch,hash=location.hash;
  if(!store)return;
  productSelectingRef.current=true;setProductSelecting(true);
  try{
   let project=projectRef.current.find(p=>p.id===projectId);
   if(!store.snapshot(projectId))project=await store.load(projectId);
   if(storeRef.current!==store||creationOpenScope.current.epoch!==epoch||location.hash!==hash)return;
   const branchId=store.snapshot(projectId)?.project.branchId;if(!project||!branchId)throw new Error('原工程尚未读到，请重新选择');
   openProject(project);setProductChoice(false);setProductTarget({projectId,branchId,instruction,scopeKey:creationScopeKey,token:crypto.randomUUID()});
  }catch(error){toast.error(shownError(error,'商品工程暂时无法读取，请重新选择'))}finally{productSelectingRef.current=false;if(storeRef.current===store){setProductSelecting(false)}}
 }
 const skillProject=skillTarget?projects.find(p=>p.id===skillTarget.projectId):undefined;
 useEffect(()=>{if(skillTarget&&(view!=='editor'||activeId!==skillTarget.projectId||skillTarget.scopeKey!==creationScopeKey))setSkillTarget(null)},[view,activeId,skillTarget,creationScopeKey]);
 async function chooseSkillProject(){
  if(!skillChoice||!skillProjectId||skillSelecting)return;
  const store=storeRef.current, choice=skillChoice, epoch=creationOpenScope.current.epoch;
  if(!store)return;
  setSkillSelecting(true);
  try{
   let target=projectRef.current.find(item=>item.id===skillProjectId);
   if(!store.snapshot(skillProjectId))target=await store.load(skillProjectId);
   if(!target||storeRef.current!==store||creationOpenScope.current.epoch!==epoch)return;
   if(!projectRef.current.some(item=>item.id===target!.id)){projectRef.current=[target,...projectRef.current];setProjects(projectRef.current)}
   openProject(target);setSkillChoice(null);setSkillTarget({...choice,projectId:target.id,token:crypto.randomUUID(),scopeKey:creationScopeKey});
  }catch{toast.error('工程暂时无法打开，现有草稿已保留')}
  finally{setSkillSelecting(false)}
 }
 function openProjectSkill(skillId:CreationSkillId){
  if(!active)return;
  setSkillTarget(current=>current?.scopeKey===creationScopeKey&&current.projectId===active.id&&current.skillId===skillId?current:{skillId,projectId:active.id,instruction:'',token:crypto.randomUUID(),scopeKey:creationScopeKey});
 }
 async function prepareSkillTarget(target:NonNullable<typeof skillTarget>){
  const store=storeRef.current;
  if(!store||skillTargetRef.current?.token!==target.token)throw new CreationSkillApplyError('创作工程已切换，请重新打开技能。');
  const saved=await store.save(target.projectId);
  if(storeRef.current!==store||skillTargetRef.current?.token!==target.token)throw new CreationSkillApplyError('创作工程已切换，请重新打开技能。');
  const snapshot=store.snapshot(target.projectId);
  if(!snapshot?.entities.some(item=>item.id===saved.script.id&&(item.type==='text'||item.type==='script')))throw new CreationSkillApplyError('请先在剧本编辑器中写入并保存真实正文，再使用这项技能；创作简述不能代替剧本。');
  const row=snapshot.scripts?.find(item=>item.entityId===saved.script.id);
  if(target.skillId==='script-rewrite'&&row&&!readStructuredScriptState(row)?.plainEditable)throw new CreationSkillApplyError('这份剧本按场次分段保存，请在剧本编辑器中逐段修改对白；本次没有调用模型。');
  return saved;
 }
 async function adoptSkillTarget(target:NonNullable<typeof skillTarget>,next:Project,sourceFingerprint:string,_proposal:CreationSkillProposal){
  const store=storeRef.current;
  const check=()=>{if(!store||storeRef.current!==store||skillTargetRef.current?.token!==target.token||next.id!==target.projectId)throw new CreationSkillApplyError('工程已切换，方案没有写入。')};
  check();
  try{
   const saved=await store!.adoptCreationSkill(next,sourceFingerprint);
   check();
   projectRef.current=projectRef.current.map(item=>item.id===saved.id?saved:item);
   setProjects(prev=>prev.map(item=>item.id===saved.id?saved:item));
  }catch(error){if(error instanceof CreationSkillApplyError)throw error;throw new CreationSkillApplyError('未确认保存成功，候选已保留。若工程已有新稿或部分内容已保存，请先核对当前工程，旧方案不会自动覆盖或补写。')}
 }
 const xiaopai=useXiaopaiHost({presentation:view==='skill'||view==='messages'?'inline':'floating',page:view==='features'||view==='developer'||view==='knowledge'||view==='director'||view==='messages'||view==='creative-admin'||view==='tools'||view==='assets'||view==='asset-management'||view==='account'||view==='storage'?'home':view,namespace:`${session.workspace.id}:${session.user.id}`,projects,homeDraft:prompt,capabilities,navigate:next=>{if(next==='settings'){setAccountModel(null);setInfo('account')}else navigate(next)},openProject:id=>{const found=projectRef.current.find(p=>p.id===id);if(found)openProject(found)},prepareDraft:setPrompt});
 const activeSkill=activeSkillId?getSkill(activeSkillId):null;
 const visibleIdeas=filter==='mine'?[]:inspirationIdeas.filter(i=>(filter==='all'||i.category===filter)&&`${i.title}${i.label}${i.prompt}`.toLowerCase().includes(query.toLowerCase()));
 const visibleProjects=(projectFilter==='archived'?archived:projects).filter(p=>(projectFilter==='all'||projectFilter==='archived'||(projectFilter==='starred'?p.favorite:p.kind===projectFilter))&&`${p.title} ${displayTitle(p.title)}`.toLowerCase().includes(query.toLowerCase())).sort((a,b)=>projectSort==='name'?displayTitle(a.title).localeCompare(displayTitle(b.title),'zh-CN'):projectSort==='oldest'?a.updatedAt-b.updatedAt:b.updatedAt-a.updatedAt);
 const projectEmpty=projectListState({phase:(()=>{const p=projectFilter==='archived'?archivedList:activeList;return p==='refreshing'?'ready':p;})(),count:visibleProjects.length,query});
 function retryProjectList(){const store=storeRef.current;if(!store)return;const note=(error:unknown)=>{const phase=homeProjectsPhaseFromError(error);const failed=projectListState({phase,count:0,query:'',message:error instanceof Error?error.message:undefined});if(failed)toast.error(failed.title);return phase};if(projectFilter==='archived'){const attempt=++archivedAttempt.current;setArchivedList(beginHomeProjectsReload({itemCount:archived.length}));void store.list('archived').then(list=>{if(attempt!==archivedAttempt.current)return;setArchived(list);setArchivedList('ready')}).catch(error=>{if(attempt!==archivedAttempt.current)return;setArchivedList(note(error))});return}const attempt=++activeAttempt.current;homeListTicket.current={mode:homeShellModeRef.current,epoch:attempt};const listTicket={...homeListTicket.current};setActiveList(beginHomeProjectsReload({itemCount:projectRef.current.length}));void store.list('active').then(list=>{if(attempt!==activeAttempt.current||!shouldAcceptHomeModeListResult(homeListTicket.current,listTicket))return;const current=new Map(projectRef.current.map(project=>[project.id,project]));const merged=curateProjects([...current.values(),...list.filter(project=>!current.has(project.id))]);projectRef.current=merged;setProjects(merged);setActiveList('ready')}).catch(error=>{if(attempt!==activeAttempt.current||!shouldAcceptHomeModeListResult(homeListTicket.current,listTicket))return;setActiveList(note(error))})}
 function applyProjectEmpty(action?:string){if(action==='再试一次'){retryProjectList();return}if(action==='清除搜索'){setQuery('');return}startNew('agent')}
 const resumeRank:Record<ResumeLabel,number>={'生成中':0,'失败':1,'待选':2};
 const unfinished=projects.flatMap(project=>{const label=resumeLabels[project.id];return label?[{project,label}]:[]}).sort((a,b)=>resumeRank[a.label]-resumeRank[b.label]||b.project.updatedAt-a.project.updatedAt);
 async function uploadReference(file:File|undefined){if(!file)return;if(!['image/jpeg','image/png','image/webp','image/avif'].includes(file.type)){toast.error('请选择 JPG、PNG、WebP 或 AVIF 图片');return}if(file.size>2*1024*1024){toast.error('临时参考预览支持 2 MB 以内的图片；项目原件可从素材入口上传');return}const epoch=++homeImageEpoch.current;const scope=creationScopeKey;try{const image=await new Promise<string>((resolve,reject)=>{const reader=new FileReader();reader.onload=()=>resolve(reader.result as string);reader.onerror=reject;reader.readAsDataURL(file)});await new Promise<void>((resolve,reject)=>{const check=new window.Image();check.onload=()=>resolve();check.onerror=reject;check.src=image});let localDraftImageId:string|undefined;try{localDraftImageId=await saveDraftImage(scope,image)}catch{if(epoch===homeImageEpoch.current)setImageWarning('参考图片尚未保存到本机，请保留原文件。')}if(epoch!==homeImageEpoch.current||creationOpenScope.current.scopeKey!==scope)return;const a:Asset&{localDraftImageId?:string}={id:crypto.randomUUID(),name:file.name,image,category:'临时参考',uploaded:true,localDraftImageId};pendingHomeReference.current=null;homeCoverEpoch.current++;setReference(a);setDraftCover(image);setDraftCoverLink(draftImageLink(image,localDraftImageId));if(localDraftImageId){setImageWarning('');toast.success('参考图片已保存到本机草稿；创建工程时再保存到工程')}else toast.message('图片可在本页使用，请保留原文件')}catch{toast.error('无法读取图片，请选择有效的图片文件')}}
 function ProjectCard({project:p}:{project:Project}){const title=displayTitle(p.title);const mark=title==='未命名项目'?'':(title.match(/[\p{L}\p{N}]/u)||[])[0]||'';const KindIcon=p.kind==='image'?ImageIcon:p.kind==='audio'?AudioLines:p.kind==='video'?Film:Clapperboard;return <article className="project-card" data-kind={p.kind}><button className="project-open" onClick={()=>openProject(p)}><div className="project-art" style={{backgroundImage:p.cover?`url("${p.cover}")`:undefined}}><ProjectPreview project={p}/>{!(p.cover||p.shots.some(s=>s.image))&&<span className="text-cover">{p.prompt&&p.prompt!==title?<em>{p.prompt}</em>:mark?<b aria-hidden="true">{mark}</b>:null}</span>}<span className="project-type"><KindIcon size={12}/>{modeNames[p.kind]}</span>{p.favorite&&<Heart className="project-favorite" size={15} fill="currentColor"/>}<span className="duration">{formatDuration(p.shots.reduce((n,s)=>n+s.duration,0))}</span></div><div className="project-info"><div><h3>{title}</h3><p>{p.shots.filter(s=>s.image).length} 个画面 · {relativeTime(p.updatedAt)}</p></div></div></button><DropdownMenu><DropdownMenuTrigger asChild><button className="project-menu" aria-label={`${p.title}的项目操作`}><MoreHorizontal size={18}/></button></DropdownMenuTrigger><DropdownMenuContent align="end">{projectFilter==='archived'?<DropdownMenuItem onSelect={()=>{void setProjectArchived(p.id,false)}}><ArchiveRestore/>恢复项目</DropdownMenuItem>:<><DropdownMenuItem onSelect={()=>toggleFavorite(p)}><Heart/>{p.favorite?'取消收藏':'收藏项目'}</DropdownMenuItem><DropdownMenuItem onSelect={()=>{setRenameId(p.id);setRenameValue(p.title)}}><Settings2/>重命名</DropdownMenuItem><DropdownMenuItem disabled={!!duplicating[p.id]} onSelect={()=>{void duplicate(p)}}><Copy/>{duplicating[p.id]?'正在复制…':'创建副本'}</DropdownMenuItem><DropdownMenuItem variant="destructive" onSelect={()=>setDeleteId(p.id)}><Archive/>归档项目</DropdownMenuItem></>}</DropdownMenuContent></DropdownMenu></article>}
 function BlankProject(){return <button className="blank-project" onClick={()=>startNew('agent')}><span className="blank-project-art"><Plus size={18}/></span><span className="blank-project-label"><strong>新建项目</strong><small>从空白画布开始</small></span></button>}
 function IdeaCard({idea}:{idea:Idea}){return <button className="inspiration-card" onClick={()=>setDetail(idea)}><span className="inspiration-art"><ResilientImage src={idea.image} alt={idea.title} loading="lazy" style={{width:"100%",height:"100%",objectFit:"cover"}}/><span className="inspiration-kind">{idea.label}</span></span><h3>{idea.title}</h3><span className="inspiration-credit"><span className="creator-initial">{idea.author.slice(0, 1)}</span>{idea.author}<small>创意示例</small></span></button>}
 function SearchInput(){return <div className="search-field"><Search size={15}/><input type={view==='skills'?'search':undefined} aria-label={view==='skills'?'搜索创作技能':'搜索'} placeholder={view==='projects'?'搜索项目':view==='skills'?'搜索技能':'搜索示例'} value={query} onChange={e=>setQuery(e.target.value)}/>{query&&<button aria-label="清除搜索" onClick={()=>setQuery('')}><X size={13}/></button>}</div>}
 async function navigateFromHelp(id:HelpActionId):Promise<HelpNavigationResult>{
  const action=helpActions[id];if(!action)return {ok:false,message:'这个入口暂时无法打开。'};
  const attempt=++helpAttempt.current;const scope=creationScopeKey;const store=storeRef.current;const navigationFrame=frameIdRef.current;const navigationEpoch=creationOpenScope.current.epoch;const navigationHash=location.hash;
  const project=activeId?projectRef.current.find(item=>item.id===activeId):undefined;
  const branch=project&&store?.snapshot(project.id)?.project.branchId;
  if(action.project&&(!project||!branch))return {ok:false,message:'请先打开已有工程，再从帮助进入这项功能。'};
  let timeline:WorkbenchHelpRequest['timeline'];
  if(id==='project.timeline'){
   try{timeline=(await store!.readFilm(project!.id))??undefined;if(!timeline)return {ok:false,message:'时间线暂时没有读到，请回到工程核对后再打开。'}}catch{return {ok:false,message:'时间线读取失败，当前帮助和创作草稿已保留。'}}
  }
  if(attempt!==helpAttempt.current||!helpOpenRef.current||scope!==creationOpenScope.current.scopeKey||store!==storeRef.current||navigationFrame!==frameIdRef.current||navigationEpoch!==creationOpenScope.current.epoch||navigationHash!==location.hash)return {ok:false,message:'页面已变化，请重新选择入口。'};
  if(action.project&&(store?.snapshot(project!.id)?.project.branchId!==branch||!projectRef.current.some(item=>item.id===project!.id)))return {ok:false,message:'工程或分支已变化，请重新打开工程后再试。'};
  if(id==='open.team'&&session.role!=='owner')return {ok:false,message:'只有工作室所有者可以打开成员管理。'};
  homeDraft.client.checkpoint();
  const existing=journeyRef.current;const origin=existing?.active==='origin'?captureFrame(existing.origin.id,false):existing?.origin??captureFrame();
  if(!frameAvailable(origin))return {ok:false,message:'原工程已变化，请先返回项目列表核对。'};
  const token=crypto.randomUUID();const nextId='help-'+token;
  const target:WorkspaceFrame={...captureFrame(nextId,true),id:nextId,navigationOnly:true};
  const next:HelpJourney={id:existing?.id??token,origin,target,active:'target'};
  if(!existing)history.replaceState({...history.state,orafoHelpJourney:{id:next.id,side:'origin'}},'',origin.hash);
  journeyRef.current=next;setJourney(next);setFrameNavigationOnly(true);frameIdRef.current=nextId;setFrameId(nextId);
  setInfo(null);setNewOpen(false);setArchiveImportOpen(false);setArchiveImportTarget(null);setDetail(null);setRenameId(null);setDeleteId(null);setSkillChoice(null);setSkillTarget(null);setToolNavigationRequest(undefined);setBillingNavigationRequest(undefined);setWorkbenchNavigationRequest(undefined);setResourceContext(null);
  let hash=location.hash;
  if(id.startsWith('project.')){setView('editor');setActiveId(project!.id);setWorkbenchNavigationRequest({id:token,projectId:project!.id,branchId:branch!,target:id.slice(8) as WorkbenchHelpRequest['target'],...(timeline?{timeline}:{})});hash='#editor/'+project!.id}
  else if(id.startsWith('skill.')){const skillId=id==='skill.dialogue'?'script-rewrite':id==='skill.cast'?'cast-sheet':'shot-prompt';setView('skill');setActiveSkillId(skillId);hash='#skill/'+skillId}
  else if(id.startsWith('nav.')){
   const route=id.slice(4);const targetView:View=route==='assets'||route==='examples'?'explore':route==='connections'?'tools':route as View;
   setView(targetView);setQuery('');setActiveSkillId(null);if(route==='assets'){setFilter('mine');setLibraryProjectId(libraryProjectId||activeId);hash=projectLibraryHash(libraryProjectId||activeId)}else if(route==='examples'){setFilter('all');hash='#examples'}else hash=route==='connections'?'#tools/connections':'#'+route;
   if(route==='connections'||route==='tools')setToolNavigationRequest({id:token,target:route==='connections'?'connections':'tools'});
  }else{
   if(id==='open.settings'||id==='open.personal-settings'||id==='open.hooks'){setInfo('account');setSettingsPane(id==='open.hooks'?'hooks':id==='open.personal-settings'?'personal':'studio')}
   else if(id==='open.notifications')setInfo('notifications');
   else if(id==='open.new-project')setNewOpen(true);
   else if(id==='open.import-archive')startArchiveImport();
   else {setBillingNavigationRequest({id:token,target:id.slice(5) as BillingNavigationRequest['target']})}
  }
  history[existing?.active==='target'?'replaceState':'pushState']({...history.state,orafoHelpJourney:{id:next.id,side:'target'}},'',hash);
  return {ok:true};
 }
 function isFrameSuspended(frame:WorkspaceFrame){
  wantedVisibility.add(frame.id);
  let cell=frameVisibility.current.get(frame.id);
  if(!cell){const created:{hidden:boolean;isSuspended:()=>boolean}={hidden:false,isSuspended:()=>created.hidden};cell=created;frameVisibility.current.set(frame.id,cell)}
  cell.hidden=helpOpen||frame.id!==frameId;return cell.isSuspended;
 }
 function frameLifetime(frame:WorkspaceFrame,project:Project|undefined){
  if(frame.data.view!=='editor'||!project)return undefined;
  const branch=storeRef.current?.snapshot(project.id)?.project.branchId??'';
  if(frame.scopeKey!==creationScopeKey||frame.branchId&&frame.branchId!==branch)return invalidLifetime.current;
  const key=JSON.stringify([creationScopeKey,frame.id,project.id,branch]);wantedLifetimes.add(key);
  let controller=frameLifetimes.current.get(key);if(!controller||controller.signal.aborted){controller=new AbortController();frameLifetimes.current.set(key,controller)}
  return controller.signal;
 }
 function renderWorkspace(frame:WorkspaceFrame){
  const {view,mode,draftMode,prompt,activeId,developerTool,libraryProjectId,filter,query,projectFilter,projectSort,skillFilter,activeSkillId,directorPreset,info,settingsPane,newOpen,archiveImportOpen,archiveImportTarget,detail,renameId,renameValue,deleteId,skillChoice,skillProjectId,skillSelecting,skillTarget,draftTitle,draftPrompt,draftStyle,draftRatio,draftCover,draftCoverLink,reference,toolNavigationRequest,billingNavigationRequest,workbenchNavigationRequest,resourceContext}=frame.data;
  const active=projects.find(p=>p.id===activeId);const activeSkill=activeSkillId?getSkill(activeSkillId):null;const skillProject=skillTarget?projects.find(p=>p.id===skillTarget.projectId):undefined;
  const visibleIdeas=filter==='mine'?[]:inspirationIdeas.filter(i=>(filter==='all'||i.category===filter)&&`${i.title}${i.label}${i.prompt}`.toLowerCase().includes(query.toLowerCase()));
  const visibleProjects=(projectFilter==='archived'?archived:projects).filter(p=>(projectFilter==='all'||projectFilter==='archived'||(projectFilter==='starred'?p.favorite:p.kind===projectFilter))&&`${p.title} ${displayTitle(p.title)}`.toLowerCase().includes(query.toLowerCase())).sort((a,b)=>projectSort==='name'?displayTitle(a.title).localeCompare(displayTitle(b.title),'zh-CN'):projectSort==='oldest'?a.updatedAt-b.updatedAt:b.updatedAt-a.updatedAt);
  const projectEmpty=projectListState({phase:(()=>{const p=projectFilter==='archived'?archivedList:activeList;return p==='refreshing'?'ready':p;})(),count:visibleProjects.length,query});
  const resourcePane:CreationResourcePane=view==='skills'?'skills':toolNavigationRequest?.target==='connections'?'connections':'tools';
 return <StudioShell className={`app-shell${view==='tools'||view==='skills'?' is-creation-resources':''}${view==='messages'?' is-workspace-reading':''}${view==='editor'?' is-editor':''}${view==='home'||view==='bot'?' is-home':''}${view==='director'?' is-director':''}${view==='developer'?' is-developer':''}${view==='assets'||view==='asset-management'||view==='account'||view==='storage'||view==='features'||view==='projects'||view==='explore'||view==='tools'||view==='skills'||view==='skill'||view==='developer'||view==='knowledge'||view==='messages'||view==='creative-admin'||view==='bot'||view==='bot-detail'||view==='bot-admin'?' is-library':''}`}><Toaster theme="dark" position="bottom-center" closeButton/><VoiceInput available={!!capabilities?.some(item => item.id === 'audio.dictate' && item.available)} />
 <StudioSidebar owner={session.role==='owner'} developer={developer} view={view==='bot-detail'||view==='bot-admin'?'bot':view} unreadMessages={messageUnread} onNavigate={next=>{navigate(next);if(next==='explore')setFilter('all')}} onHelp={openCurrentHelp} onAccount={()=>{setAccountModel(null);setInfo('account')}} onAssets={openAssets} assetView={view==='assets'||view==='asset-management'||view==='explore'&&filter==='mine'} workspaceName={session.workspace.name}/>
 <div className="app-main"><StudioTopbar
   view={view}
   filter={filter}
   projectFilter={projectFilter}
   onProjectFilter={value=>{setProjectFilter(value);if(value==='archived')setArchivedList('loading')}}
   onFilter={setFilter}
   skillFilter={skillFilter}
   onSkillFilter={setSkillFilter}
   skillFilters={skillFilters}
   libraryFilters={libraryFilters}
   resourcePane={resourcePane}
   onResourcePane={openResourcePane}
   developerTool={developerTool ?? 'transfers'}
   onDeveloperTool={openDeveloperTool}
   activeSkill={activeSkill}
   viewTitle={view==='explore'&&filter==='mine'?'素材库':view==='skill'&&activeSkill?activeSkill.name:viewNames[view]}
   searchSlot={SearchInput()}
   onArchiveImport={startArchiveImport}
   messageUnread={messageUnread}
   onMessages={()=>navigate('messages')}
   billingNavigationRequest={billingNavigationRequest}
   workspaceId={session.workspace.id}
   owner={session.role==='owner'}
   billingProfile={{session,onSettings:()=>{setAccountModel(null);setInfo('account')},onAssets:openAssets,onAccount:()=>navigate('account'),onStorage:()=>navigate('storage'),onNotifications:()=>setInfo('notifications'),onMessages:()=>navigate('messages'),messageUnread,onHelp:openCurrentHelp,onSignOut:exitCurrentSession}}
   onNewProject={()=>startNew('agent')}
   onHome={()=>navigate('home')}
  />
 {pageCapabilitiesErrorVisible(pageCapabilitiesPhase({capabilities,error:capabilitiesError}))&&<div className="workspace-recovery" role={pageCapabilitiesErrorRole()}><p>{capabilitiesError??PAGE_CAPABILITIES_READ_FAILURE_COPY}</p><button type="button" className="secondary-button" onClick={()=>{setCapabilitiesError(null);getCapabilities().then(list=>{setCapabilities(list);setCapabilitiesError(null)}).catch(cause=>setCapabilitiesError(shownError(cause,PAGE_CAPABILITIES_READ_FAILURE_COPY)))}}>重新读取</button></div>}
 <DiscoverySecondary view={view==='explore'&&filter==='mine'?'assets':view}/><ProjectSecondary view={view}/>
 {navigationNotice&&<div className="workspace-recovery" role="status"><p>{navigationNotice}</p><button className="secondary-button" onClick={()=>navigate('projects')}>返回项目</button><button className="secondary-button" onClick={()=>setNavigationNotice('')}>关闭提示</button></div>}
 {view==='tools'&&resourceContext?.scope===creationScopeKey&&<div className="workspace-recovery"><div><strong>工作流扩展：{resourceContext.resource.name} · {resourceContext.resource.version}</strong><p>已打开指定工具。下面保留扩展的固定指令，请核对并填入材料；准备、报价和运行仍分别确认。</p><details><summary>查看并复制完整指令</summary><textarea readOnly aria-label="扩展完整指令" value={resourceContext.resource.instructions} onFocus={event=>event.target.select()} style={{width:'100%',minHeight:160}}/></details></div><button className="secondary-button" onClick={()=>setResourceContext(null)}>关闭说明</button></div>}
  {unknownRoute&&<div className="unknown-route-notice" role="status"><AlertTriangle size={15} aria-hidden="true"/><span>{unknownRoute.kind==='developer-access-denied'?DEVELOPER_ACCESS_DENIED_COPY:unknownRoute.kind==='unknown-developer-tool'?`开发者入口 ${unknownRoute.hash} 已不存在或已改名。请从上面六项工具选择一项进入，你的数据都保留。`:unknownRoute.kind==='unknown-skill'?`技能 ${unknownRoute.hash} 不存在或已下线，已返回创作资源。未发送的草稿都保留。`:unknownRoute.kind==='unavailable-project'?`项目 ${unknownRoute.hash} 暂时无法读取或当前无权访问，已返回项目列表；可稍后重新打开原链接核对。`:unknownRoute.kind==='missing-project'?`项目 ${unknownRoute.hash} 不存在或已删除，已返回项目列表。`: `链接 ${unknownRoute.hash} 无法识别，已回到首页。未发送的草稿和当前内容都保留。`}</span><button type="button" className="unknown-route-dismiss" onClick={()=>setUnknownRoute(null)}>知道了</button></div>}
 {view==='editor'&&!active&&<div className="editor-missing" role="status"><h2>工程未载入或已归档</h2><p>已归档的工程需要先在项目列表里恢复，才能继续创作；也可以直接刷新本页重试载入。</p><button type="button" className="primary-button" onClick={()=>{setProjectFilter('archived');navigate('projects')}}>去已归档恢复</button></div>}
 {view==='editor'&&active?<Fragment key={active.id}><ProjectDraftRecovery status={storeRef.current?.editRecovery(active.id)??null} onServer={()=>storeRef.current?.viewServerVersion(active.id)??Promise.reject(new Error('unavailable'))} onLocal={()=>storeRef.current?.viewRecoveredEdits(active.id)} onSave={version=>storeRef.current?.saveRecoveredEdits(active.id,version?{expectedServerVersion:version}:undefined)??Promise.reject(new Error('unavailable'))} onSelect={revision=>storeRef.current?.selectRecoveredDraft(active.id,revision)??Promise.reject(new Error('unavailable'))}/><Workbench isSuspended={isFrameSuspended(frame)} lifetimeSignal={frameLifetime(frame,active)} onHelp={()=>openFeatureHelp('canvas')} navigationOnly={frame.navigationOnly} suspended={helpOpen||frame.id!==frameId} helpNavigationRequest={workbenchNavigationRequest} onImportArchive={startArchiveImport} project={active} onUseCreationSkill={openProjectSkill} onProductVisual={()=>{void openProductVisual(active.id)}} onUpdate={updateProject} onBack={()=>navigate(consumeEditorReturn(creationScopeKey,'projects'))} onHome={()=>{consumeEditorReturn(creationScopeKey,'home');navigate('home')}} onCreateProject={()=>startNew('agent')} onDeleteProject={()=>active&&setDeleteId(active.id)} assets={temporaryAssets} onAddAsset={a=>setTemporaryAssets(prev=>[a,...prev])} onSkills={()=>navigate('skills')} onImport={imported=>{void importProject(imported)}} onSave={async()=>{const store=storeRef.current;if(!store)throw new Error("save");return store.save(active.id)}} onEnsureCard={cardId=>{const store=storeRef.current;if(!store)return Promise.reject(new Error('save'));return store.ensureCard(active.id,cardId)}} production={storeRef.current?.production(active.id)} capabilities={capabilities} onNewWork={beginCreation} onUpload={(cardId,file,assertCurrent)=>{const store=storeRef.current;if(!store)return Promise.reject(new Error('upload'));return store.uploadToCard(active.id,cardId,file,assertCurrent)}} onAddReference={file=>{const store=storeRef.current;if(!store)return Promise.reject(new Error('reference'));return store.addReference(active.id,file)}} onRemoveReference={async entityId=>{const store=storeRef.current;if(!store)throw new Error('reference');const branchId=store.snapshot(active.id)?.project.branchId;if(branchId&&await removeProjectAssetReference(session,active.id,branchId,entityId)){await store.refresh(active.id);return}await store.removeReference(active.id,entityId)}} onUploadMask={(sourceAssetId,file)=>{const store=storeRef.current;if(!store)return Promise.reject(new Error('upload'));return store.uploadMask(active.id,sourceAssetId,file)}} branchId={storeRef.current?.snapshot(active.id)?.project.branchId ?? ''} onRecoverFilmPlan={()=>recoverOriginalFilmPlan(active.id)} onRetryFilmPlan={()=>retryOriginalFilmPlan(active.id)} onContinueFilmPlan={()=>continueLongFilmPlan(active.id)} onRepairFilmPlan={()=>repairOriginalFilmPlan(active.id)} onRebuildFilmPlan={()=>rebuildOriginalFilmPlan(active.id)} onRefresh={()=>{const store=storeRef.current;return store?store.refresh(active.id):Promise.resolve()}} onReviewFilmImage={(takeId,decision,issues)=>{const store=storeRef.current;if(!store)return Promise.reject(new Error('review'));return store.reviewFilmImage(active.id,takeId,decision,issues)}} onAdoptSpeech={(shotId,takeId)=>{const store=storeRef.current;if(!store)return Promise.reject(new Error('speech'));return store.adoptSpeech(active.id,shotId,takeId)}} onEditCaption={(shotId,next)=>{const store=storeRef.current;if(!store)return Promise.reject(new Error('caption'));return store.editCaption(active.id,shotId,next)}} onStillFrame={(shotId,caps)=>{const store=storeRef.current;if(!store)return Promise.reject(new Error('still'));return store.stillFrame(active.id,shotId,caps)}} onOpenCreationProject={id=>{const store=storeRef.current;if(!store)return;const scope=creationOpenScope.current.epoch;const hash=location.hash;void store.load(id).then(project=>{if(storeRef.current!==store||creationOpenScope.current.epoch!==scope||location.hash!==hash)return;openCreated(project,"已打开新方案")}).catch(()=>{if(storeRef.current===store&&creationOpenScope.current.epoch===scope&&location.hash===hash)toast.error("新方案暂时无法打开，可以从项目列表重试")})}} onSaveCreationBasis={options=>{const store=storeRef.current;if(!store)return Promise.reject(new Error("save"));return store.saveCreationBasis(active.id,options)}} onReadFilm={()=>{const store=storeRef.current;if(!store)return Promise.reject(new Error("timeline"));return store.readFilm(active.id)}} onAssembleFilm={isCurrent=>{const store=storeRef.current;if(!store)return Promise.reject(new Error('timeline'));const epoch=creationOpenScope.current.epoch,hash=location.hash;return store.assembleFilm(active.id,()=>storeRef.current===store&&creationOpenScope.current.epoch===epoch&&location.hash===hash&&(isCurrent?.()??true))}} onEditFilm={(commands,isCurrent)=>{const store=storeRef.current;if(!store)return Promise.reject(new Error('timeline'));const epoch=creationOpenScope.current.epoch,hash=location.hash;return store.editFilm(active.id,commands,()=>storeRef.current===store&&creationOpenScope.current.epoch===epoch&&location.hash===hash&&(isCurrent?.()??true))}}/></Fragment>:<main data-draft-scroll="dashboard" className="dashboard">
 {(view==='tools'||view==='skills')&&(favorites.error||favorites.legacy.length>0)&&<div className="workspace-favorites-recovery" role="status"><p>{favorites.error||`本浏览器保留了 ${favorites.legacy.length} 个旧版收藏，可复制到当前账号和工作室。`}</p>{favorites.error?<button onClick={favorites.retry}>重新读取</button>:<button onClick={favorites.importLegacy}>复制旧收藏到当前范围</button>}</div>}
 {view==='features'&&<FeatureProgressPage key={creationScopeKey}/>}
 {view==='developer'&&developer&&<DeveloperCenter key={`${session.workspace.id}:${session.user.id}`} tool={developerTool} onSelect={openDeveloperTool} onOpenAssets={openAssets} onOpenProject={id=>{const found=projectRef.current.find(p=>p.id===id);if(found)openProject(found);else{history.pushState(null,'',`#editor/${id}`);window.dispatchEvent(new PopStateEvent('popstate'))}}}/>}
{view==='bot'&&(!botRoute||botRoute.kind==='list')&&<BotShell route={botRoute??{kind:'list',hash:'#bot'}} shellMode={shellMode} onShellMode={applyShellMode} persistKind={modePersistKind} onOpenBotHome={()=>{history.pushState(null,'','#bot');window.dispatchEvent(new HashChangeEvent('hashchange'))}}/>}
 {view==='bot'&&botRoute&&(botRoute.kind==='local-assistant'||botRoute.kind==='not-open'||botRoute.kind==='admin'||botRoute.kind==='admin-new'||botRoute.kind==='admin-supervise'||botRoute.kind==='admin-supervise-detail')&&<BotShell route={botRoute} shellMode={shellMode} onShellMode={applyShellMode} persistKind={modePersistKind} onOpenBotHome={()=>{history.pushState(null,'','#bot');window.dispatchEvent(new HashChangeEvent('hashchange'))}}/>}
 {view==='bot-admin'&&(botRoute&&(botRoute.kind==='admin'||botRoute.kind==='admin-new'||botRoute.kind==='admin-supervise'||botRoute.kind==='admin-supervise-detail'||botRoute.kind==='not-open')?<BotShell route={botRoute} shellMode={shellMode} onShellMode={applyShellMode} persistKind={modePersistKind} onOpenBotHome={()=>{history.pushState(null,'','#bot');window.dispatchEvent(new HashChangeEvent('hashchange'))}}/>:<BotAdminUnavailable onBack={()=>{setView('bot');history.pushState(null,'','#bot');window.dispatchEvent(new HashChangeEvent('hashchange'))}}/>)}
 {view==='bot-detail'&&<BotDetailShell key={`${session.workspace.id}:${session.user.id}:bot:${botId||'none'}`} botId={botId||'missing-bot-id'} onBack={()=>{setBotId('');setBotRoute({kind:'list',hash:'#bot'});history.pushState(null,'','#bot');window.dispatchEvent(new HashChangeEvent('hashchange'))}} />}
 {view==='knowledge'&&<KnowledgeLibrary key={`${session.workspace.id}:${session.user.id}`} namespace={`${session.workspace.id}:${session.user.id}`} onCreate={beginCreation} canManage={session.role==='owner'||session.role==='editor'}/>}
 {view==='messages'&&<PlatformMessages key={`${session.workspace.id}:${session.user.id}`} namespace={`${session.workspace.id}:${session.user.id}`} assistantTrigger={xiaopai.trigger} owner={session.role==='owner'} developer={developer} onOpen={action=>{if(action==='membership'){window.dispatchEvent(new Event('orafo:open-membership'));return}if(action==='console'){openDeveloperTool('console');return}if(action==='home'||action==='projects'||action==='skills'||action==='knowledge'||action==='explore'||action==='director')navigate(action)}}/>}
 {view==='director'&&<DirectorConsole initialPreset={directorPreset} onConsumePreset={()=>setDirectorPreset(null)} onClose={()=>navigate('home')} />}
 {view==='creative-admin'&&<CreativeAdmin key={`${session.workspace.id}:${session.user.id}:creative-admin`} namespace={`${session.workspace.id}:${session.user.id}`} projectId={activeId || undefined} projectTitle={active?.title} hasProject={Boolean(activeId)} isOwner={session.role==='owner' && Boolean(developer)} isAuthenticated={true} onPickProject={()=>navigate('projects')} onClose={()=>navigate('knowledge')} />}
{view==='home'&&(resolveHomeDualModeSurface(shellMode).content==='bot-entry'?<BotHomeEntry shellMode={shellMode} onShellMode={applyShellMode} persistKind={modePersistKind} onEnterBot={()=>{history.pushState(null,'','#bot');window.dispatchEvent(new HashChangeEvent('hashchange'))}}/>:<>{homeDraft.snapshot&&<EditorDraftStatus snapshot={homeDraft.snapshot} onRestore={restoreHomeDraft}/>}{imageWarning&&<p role="alert">{imageWarning}</p>}<StudioShellModeSwitch mode={shellMode} onChange={applyShellMode} persistKind={modePersistKind}/><StudioHome draftScope={[session.workspace.id,session.user.id]} mode={mode} setMode={setMode} prompt={prompt} setPrompt={setPrompt} reference={reference} onUpload={()=>referenceRef.current?.click()} onRemoveReference={()=>{homeImageEpoch.current++;pendingHomeReference.current=null;setReference(null)}} onStart={beginCreation} canDictate={!!capabilities?.some(item => item.id === 'audio.dictate' && item.available)} onBlank={()=>commitNew({title:'未命名项目',prompt:'',kind:'image',style:'电影写实',ratio:'16:9',blank:true})} onNewProject={()=>startNew('agent')} onRemake={()=>commitNew({title:reference?`拉片复刻 · ${reference.name.replace(/\.[^.]+$/,'').slice(0,18)}`:'拉片复刻',prompt:prompt.trim()||skills.find(item=>item.id==='remake')!.prompt,kind:'agent',style:'电影写实',ratio:'16:9',cover:reference?.image,remake:true})} onUseSkill={useSkill} projects={projects} resumeWork={unfinished} onProject={openProject} onProjects={()=>navigate('projects')} ideas={inspirationIdeas} onIdea={setDetail} onExplore={()=>navigate('explore')} skills={skills} onSkill={openSkill} onSkills={()=>navigate('skills')} onOpenDirector={preset=>{setDirectorPreset(preset);navigate('director')}} onOpenMessage={id=>{history.pushState(null,'',`#messages/${id}`);window.dispatchEvent(new HashChangeEvent('hashchange'))}} listPhase={activeList} onRetryProjects={retryProjectList}/></>)}
 {(view==='tools'||view==='skills')&&<CreationResourceHub onResetFilters={()=>{setQuery('');setSkillFilter('all')}} renderCreativeTool={id=><CreativeTools key={creationScopeKey+':'+id} projects={projects} capabilities={capabilities} onOpenProject={id=>{history.pushState(null,'',`#editor/${id}`);window.dispatchEvent(new HashChangeEvent('hashchange'))}} onAssets={openAssets}/>} pane={resourcePane} filter={skillFilter} query={query} starred={starredSkills} onOpenSkill={openSkill} onUseSkill={skill=>{void useSkill(skill,'')}} onStarSkill={toggleSkillStar} onClearQuery={()=>setQuery('')} navigationRequest={toolNavigationRequest} key={creationScopeKey} onCreate={(input,isMounted)=>{const epoch=creationOpenScope.current.epoch;const hash=location.hash;const store=storeRef.current;return commitNew(input,'已准备工程，可在画布继续创作',undefined,'manual',{preserveHomeDraft:true,isCurrent:()=>isMounted()&&storeRef.current===store&&creationOpenScope.current.epoch===epoch&&creationOpenScope.current.scopeKey===creationScopeKey&&location.hash===hash})}} onProjects={()=>navigate('projects')}/>}
 {view==='skill'&&activeSkill&&manualSkillState.loading&&<SkillDetailLoading skill={activeSkill} onBack={()=>openResourcePane('skills')}/>}
 {view==='skill'&&activeSkill&&!manualSkillState.loading&&<SkillDetail key={isCreationSkillId(activeSkill.id)||activeSkill.id==='product-ad'?activeSkill.id:activeSkill.id+':'+(skillCacheScope?cacheScopeKey(skillCacheScope):'unverified')} skill={activeSkill} initialIdea={manualSkillState.idea} pendingCreation={()=>manualSkillState.state==='pending'} creationUnavailable={manualSkillState.message} assistantTrigger={xiaopai.trigger} related={relatedSkills(activeSkill,skills,4)} starred={starredSkills.includes(activeSkill.id)} onBack={()=>openResourcePane('skills')} onStar={()=>toggleSkillStar(activeSkill.id)} onOpen={openSkill} onUse={(skill,idea)=>useSkill(skill??activeSkill,idea??'').then(project=>!!project)}/>}
 {view==='assets'&&<AssetLibrary key={creationScopeKey} onProjects={()=>navigate('projects')} onManage={()=>navigate('asset-management')} onStorage={()=>navigate('storage')} onOpenProject={(id,hint)=>{void openAssetUsage(id,hint)}}/>}
 {view==='asset-management'&&<AssetManagement key={creationScopeKey} onBack={openAssets} onOpenProject={id=>{history.pushState(null,'',`#editor/${id}`);window.dispatchEvent(new HashChangeEvent('hashchange'))}}/>}
 {view==='storage'&&<StorageSpace key={creationScopeKey} session={session} onAssets={openAssets} onOpenProject={id=>{history.pushState(null,'',`#editor/${id}`);window.dispatchEvent(new HashChangeEvent('hashchange'))}} onMembership={()=>setBillingNavigationRequest({id:crypto.randomUUID(),target:'membership'})}/>}
 {view==='account'&&<AccountCenter key={creationScopeKey} session={session} onSettings={()=>{setAccountModel(null);setInfo('account')}} onAssets={openAssets} onStorage={()=>navigate('storage')} onNotifications={()=>setInfo('notifications')} onMessages={()=>navigate('messages')} messageUnread={messageUnread} onHelp={openCurrentHelp} onSignOut={exitCurrentSession} onMembership={()=>setBillingNavigationRequest({id:crypto.randomUUID(),target:'membership'})} onTopup={()=>setBillingNavigationRequest({id:crypto.randomUUID(),target:'topup'})} onManage={()=>setBillingNavigationRequest({id:crypto.randomUUID(),target:'orders'})}/>}
 {view==='projects'&&<><CreativeShellProjectsWorkbench onOpenDirector={()=>{setDirectorPreset(null);navigate('director')}} />{visibleProjects.length>0&&(()=>{const phase=projectFilter==='archived'?archivedList:activeList;if(phase!=='unauthorized'&&phase!=='forbidden'&&phase!=='error')return null;const note=projectListState({phase,count:0,query:''});if(!note)return null;return <p className="form-note" role="alert">{note.title}{note.action==='再试一次'&&<button type="button" onClick={retryProjectList}>{note.action}</button>}</p>})()}{visibleProjects.length>0&&<><section className="project-resume"><div className="project-resume-copy"><small><Film size={13}/>{projectResumeEyebrow(projectFilter)}</small><h2>{displayTitle([...visibleProjects].sort((a,b)=>b.updatedAt-a.updatedAt)[0].title)}</h2><p>{relativeTime([...visibleProjects].sort((a,b)=>b.updatedAt-a.updatedAt)[0].updatedAt)}</p><button className="primary-button" onClick={()=>openProject([...visibleProjects].sort((a,b)=>b.updatedAt-a.updatedAt)[0])}>{projectResumeAction(projectFilter)}</button></div><div className="project-resume-art"><ProjectPreview project={[...visibleProjects].sort((a,b)=>b.updatedAt-a.updatedAt)[0]}/></div></section><div className="project-collection-heading"><h2>{projectCollectionHeading(projectFilter)}</h2><span>{visibleProjects.length} 个项目</span></div></>}{visibleProjects.length?<div className="project-grid library-grid">{visibleProjects.map(p=><ProjectCard key={p.id} project={p}/>)}<BlankProject/></div>:<div className="empty-state" role={projectEmpty?.title?.includes('401')||projectEmpty?.title?.includes('403')||projectEmpty?.action==='再试一次'?'alert':'status'}><FolderOpen size={36}/><h2>{projectEmpty?.title??'正在读取项目'}</h2>{projectEmpty?.action&&<button className="primary-button" onClick={()=>applyProjectEmpty(projectEmpty.action)}>{projectEmpty.action}</button>}</div>}</>}
 {view==='explore'&&filter==='mine'&&<ProjectAssetLibrary key={creationScopeKey} projects={projects} projectId={libraryProjectId} loadingProjects={activeList==='loading'} listError={activeList==='error'} listUnauthorized={activeList==='unauthorized'} listDenied={activeList==='forbidden'} onRetryList={retryProjectList} onSelectProject={selectLibraryProject} onRefreshProject={refreshLibraryProject} onOpenProject={async(project,isCurrent)=>{const store=storeRef.current;if(!store)throw new Error('项目尚未就绪');const epoch=creationOpenScope.current.epoch;const hash=location.hash;await openProjectAssetCanvas(store,project.id,()=>storeRef.current===store&&creationOpenScope.current.epoch===epoch&&location.hash===hash&&isCurrent(),openProject)}} onCreateProject={()=>startNew('image')}/>}
 {view==='explore'&&filter!=='mine'&&<div className="explore-content"><CreativeShellDiscoverSecondary onOpenAssets={openAssets} onOpenCreationResources={()=>openResourcePane('skills')} onOpenKnowledge={()=>navigate('knowledge')} onOpenCreativeAdmin={()=>{history.pushState(null,'','#bot-admin');window.dispatchEvent(new HashChangeEvent('hashchange'))}} /><section className="explore-intro"><div><h1>创意示例</h1><p>点一张参考，带到画布里继续做。</p></div><span className="explore-total">{visibleIdeas.length}<small>个示例</small></span></section><CommunityRecommendations session={session} />{visibleIdeas.length?<div className="inspiration-grid explore-grid">{visibleIdeas.map(i=><IdeaCard idea={i} key={i.id}/>)}</div>:<div className="empty-state"><Search size={32}/><h2>没有匹配的示例</h2><p>换个关键词，或先查看全部示例。</p><div className="empty-state-actions"><button type="button" className="secondary-button" onClick={()=>{setQuery('');setFilter('all')}}>查看全部</button></div></div>}</div>}
 </main>}</div>
 <Dialog open={skillChoice!==null} onOpenChange={open=>{if(!open&&!skillSelecting)setSkillChoice(null)}}><DialogContent className="create-dialog"><DialogHeader><DialogTitle>{skillChoice?creationSkillName(skillChoice.skillId):'创作技能'}</DialogTitle><DialogDescription>选择已有工程，使用当前剧本和设定准备待审方案。</DialogDescription></DialogHeader><label>用于哪个工程<select aria-label="技能目标工程" value={skillProjectId} disabled={skillSelecting||activeList!=='ready'} onChange={event=>setSkillProjectId(event.target.value)}><option value="">{activeList==='loading'?'正在读取项目…':activeList==='error'?'项目读不出来':activeList==='unauthorized'?'登录已失效':activeList==='forbidden'?'没有权限查看项目':'选择工程'}</option>{projects.map(item=><option value={item.id} key={item.id}>{item.title}</option>)}</select></label>{activeList==='loading'&&!projects.length&&<p role="status">正在读取项目…</p>}{activeList==='error'&&!projects.length&&<p role="alert">项目暂时没有读出来，可以关闭后重试。这不是空列表。</p>}{activeList==='unauthorized'&&!projects.length&&<p role="alert">登录已失效，无法读取项目（401）。这不是空列表，也不是加载失败。</p>}{activeList==='forbidden'&&!projects.length&&<p role="alert">当前账号没有权限查看这些项目。这不是空列表，也不是读取失败。</p>}{activeList==='ready'&&!projects.length&&<p>先创建工程并写入剧本，再使用这项技能。</p>}<button type="button" className="primary-button full-button" disabled={skillSelecting||!skillProjectId} onClick={()=>{void chooseSkillProject()}}>{skillSelecting?'正在打开…':'在此工程中使用'}</button><p className="form-note">打开不会调用模型或改稿；进入后明确生成，再审阅采用。</p></DialogContent></Dialog>
 {skillTarget?.scopeKey===creationScopeKey&&skillProject&&<CreationSkillPanel key={skillTarget.token} project={skillProject} branchId={storeRef.current?.snapshot(skillProject.id)?.project.branchId??''} skillId={skillTarget.skillId} scope={creationScopeKey} initialInstruction={skillTarget.instruction} onClose={()=>setSkillTarget(null)} onPrepare={()=>prepareSkillTarget(skillTarget)} onApply={(next,source,proposal)=>adoptSkillTarget(skillTarget,next,source,proposal)}/>}
 <Dialog open={productChoice} onOpenChange={next=>{if(!productSelecting)setProductChoice(next)}}><DialogContent><DialogTitle>选择商品视觉工程</DialogTitle><DialogDescription>商品展示模板将打开原商品视觉方法工作区；不会自动安装、启用或生成。</DialogDescription><label>已有工程<select value={productProjectId} disabled={productSelecting||activeList!=='ready'} onChange={e=>setProductProjectId(e.target.value)}><option value="">{activeList==='loading'?'正在读取项目…':activeList==='error'?'项目读不出来':activeList==='unauthorized'?'登录已失效':activeList==='forbidden'?'没有权限查看项目':'请选择工程'}</option>{projects.map(p=><option key={p.id} value={p.id}>{p.title}</option>)}</select></label>{activeList==='loading'&&!projects.length&&<p role="status">正在读取项目…</p>}{activeList==='error'&&!projects.length&&<p role="alert">项目暂时没有读出来，可以关闭后重试。这不是空列表。</p>}{activeList==='unauthorized'&&!projects.length&&<p role="alert">登录已失效，无法读取项目（401）。这不是空列表，也不是加载失败。</p>}{activeList==='forbidden'&&!projects.length&&<p role="alert">当前账号没有权限查看这些项目。这不是空列表，也不是读取失败。</p>}{activeList==='ready'&&!projects.length&&<p>先创建或打开一个工程，再使用商品视觉方法。</p>}<p className="form-note">原商品视觉方法 v1.0.0。打开后核对版本、原件与已确认事实，再明确准备。</p><button className="primary-button" disabled={productSelecting||!productProjectId} onClick={()=>{void openProductVisual(productProjectId,productInstruction)}}>{productSelecting?'正在读取原工程…':'打开商品视觉工作区'}</button></DialogContent></Dialog>
 {productTarget?.scopeKey===creationScopeKey&&active?.id===productTarget.projectId&&<ProductVisualWorkspace key={productTarget.token} scope={{workspaceId:session.workspace.id,actorId:session.user.id,projectId:productTarget.projectId,branchId:productTarget.branchId}} title={active.title} instruction={productTarget.instruction} onClose={()=>setProductTarget(null)} onBeforeMutation={async()=>{const store=storeRef.current;if(!store||productTargetRef.current?.token!==productTarget.token)throw new Error('原商品工程已切换');await store.saveCreationBasis(productTarget.projectId);if(storeRef.current!==store||productTargetRef.current?.token!==productTarget.token)throw new Error('原商品工程已切换')}} onRefresh={async()=>{const store=storeRef.current;if(!store||productTargetRef.current?.token!==productTarget.token)return;await store.refresh(productTarget.projectId)}}/>}
 <ProjectArchiveImport key={`${session.workspace.id}:${session.user.id}`} open={archiveImportOpen} recoveryOperationId={archiveImportTarget??undefined} onOpenChange={changeArchiveImportOpen} scopeKey={`${session.workspace.id}:${session.user.id}`} onImported={async id=>{const store=storeRef.current;if(!store)throw new Error("项目尚未就绪");const epoch=creationOpenScope.current.epoch;const hash=location.hash;const isCurrent=()=>storeRef.current===store&&creationOpenScope.current.epoch===epoch&&creationOpenScope.current.scopeKey===creationScopeKey&&location.hash===hash;const project=await store.openImported(id,creationScopeKey,isCurrent,()=>projectRef.current.find(item=>item.id===id));if(!isCurrent())throw new Error("页面已切换，可从项目列表打开已导入工程");openCreated(project,"已打开导入的工程");setArchiveImportOpen(false);setArchiveImportTarget(null)}}/>
 <input className="sr-only" ref={referenceRef} type="file" accept="image/jpeg,image/png,image/webp,image/avif" tabIndex={-1} onChange={e=>{void uploadReference(e.target.files?.[0]);e.target.value=''}}/>
 <Dialog open={newOpen} onOpenChange={setNewOpen}><DialogContent className="create-dialog"><DialogHeader><div className="dialog-symbol"><Aperture size={27}/></div><DialogTitle>新建</DialogTitle><FunctionHelp topic="new-project"/><DialogDescription>先写下名字和想法。</DialogDescription></DialogHeader><form onSubmit={e=>{e.preventDefault();try{commitNew({title:draftTitle,prompt:draftPrompt,kind:draftMode,style:draftStyle,ratio:draftRatio,cover:draftCover})}catch(error){toast.error(shownError(error,'创建失败，可以再试一次'))}}}><Tabs value={draftMode} onValueChange={v=>setDraftMode(v as Mode)}><TabsList className="creation-mode-tabs">{toolList.map(t=><TabsTrigger key={t.mode} value={t.mode}><t.icon size={14}/>{t.mode==='agent'?'故事':t.mode==='image'?'图片':t.mode==='video'?'视频':'声音'}</TabsTrigger>)}</TabsList></Tabs><label>项目名称<input data-draft-field="new-title" autoFocus required maxLength={60} value={draftTitle} onChange={e=>setDraftTitle(e.target.value)} placeholder="给项目取个名字"/></label><label>{draftMode==='audio'?'声音设计需求':'故事想法'}<span className="create-voice"><textarea data-draft-field="new-prompt" ref={draftPromptBox} data-voice-ignore value={draftPrompt} maxLength={4000} onChange={e=>setDraftPrompt(e.target.value)} placeholder={draftMode==='audio'?'希望是什么情绪？有什么乐器、节奏或环境音？':'画面里有谁？故事在哪里发生？你希望它带来什么感受？'}/><ComposerMic available={!!capabilities?.some(item=>item.id==='audio.dictate'&&item.available)} onText={text=>{const field=draftPromptBox.current;const next=insertDictationText(draftPrompt,field?.selectionStart??draftPrompt.length,field?.selectionEnd??draftPrompt.length,4000,text);if(next.status==='full'){toast.error('这里已经写满了，语音没有写进去');return;}setDraftPrompt(next.value);requestAnimationFrame(()=>field?.setSelectionRange(next.caret,next.caret));}}/></span></label><div className="form-columns"><label>视觉风格<Choice value={draftStyle} onChange={setDraftStyle} options={visualStyles} label="新项目视觉风格"/></label><label>画面比例<Choice value={draftRatio} onChange={setDraftRatio} options={['16:9','9:16','1:1','2.35:1']} label="新项目画面比例"/></label></div>{draftCover&&<div className="draft-reference"><img src={draftCover} alt="项目参考图"/><span>已添加参考画面</span><button type="button" aria-label="移除参考图" onClick={()=>{homeCoverEpoch.current++;setDraftCover('');setDraftCoverLink(null)}}><X size={14}/></button></div>}<EditorDraftStatus snapshot={homeDraft.snapshot} onRestore={restoreHomeDraft}/>{imageWarning&&<p role="alert">{imageWarning}</p>}<p className="form-note">先创建草稿，进入画布后可用 Agent 完善剧本和分镜。</p><button className="primary-button full-button" type="submit" disabled={!draftTitle.trim()}>进入创作工作台</button></form></DialogContent></Dialog>
 <Dialog open={!!detail} onOpenChange={v=>{if(!v)setDetail(null)}}><DialogContent className="idea-dialog">{detail&&<>
 <div className="idea-visual-column"><div className="idea-detail-image"><img src={detail.image} alt={detail.title}/><span>{detail.label} / 创意示例</span></div><div className="idea-visual-caption"><h2>{detail.title}</h2><p>{detail.author} · {detail.label}</p></div><span className="idea-related-title">继续探索</span><div className="idea-related-grid">{inspirationIdeas.filter(item=>item.id!==detail.id).slice(0,3).map(item=><button key={item.id} onClick={()=>setDetail(item)}><img src={item.image} alt={item.title}/><small>{item.title}</small></button>)}</div></div>
 <div className="idea-detail-body"><DialogHeader><DialogTitle>创作配方</DialogTitle><FunctionHelp topic="examples"/><DialogDescription>从参考画面开始，建立自己的故事与分镜。</DialogDescription></DialogHeader>
 <div className="idea-recipe-step"><span>01</span><h3>画面与提示</h3><p>{detail.prompt}</p><img src={detail.image} alt="示例参考图"/></div>
 <div className="idea-recipe-step"><span>02</span><h3>建立创作画布</h3><p>带入这张参考图和创作描述，在画布里组织人物、场景与分镜。</p></div>
 <div className="idea-recipe-step"><span>03</span><h3>继续你的创作</h3><p>选中画面，调整提示词，或与创作助手一起完善细节。</p></div>
 <div className="idea-detail-actions"><button className="primary-button" onClick={()=>{startNew('agent',detail);setDetail(null)}}><Plus size={15}/>以此开始创作</button><button className="secondary-button" onClick={async()=>{try{await navigator.clipboard.writeText(detail.prompt);toast.success('创作描述已复制')}catch{toast.error('无法访问剪贴板，可选中上方文本复制')}}}><Copy size={15}/>复制创作描述</button></div><p className="recipe-note">参考图与描述会带入新项目，创建后可继续编辑。</p>
 </div></>}</DialogContent></Dialog>
 <Dialog open={!!renameId} onOpenChange={v=>{if(!v)setRenameId(null)}}><DialogContent><DialogHeader><DialogTitle>给项目一个新名字</DialogTitle><DialogDescription>项目中的镜头和素材会完整保留。</DialogDescription></DialogHeader><form className="rename-form" onSubmit={e=>{e.preventDefault();const target=projects.find(p=>p.id===renameId);if(!renameValue.trim()||!target)return;updateProject({...target,title:renameValue.trim(),updatedAt:Date.now()});setRenameId(null);toast.success('项目已重命名')}}><label>项目名称<input autoFocus required maxLength={60} value={renameValue} onChange={e=>setRenameValue(e.target.value)}/></label><button className="primary-button" disabled={!renameValue.trim()}>保存名称</button></form></DialogContent></Dialog>
 <AlertDialog open={!!deleteId} onOpenChange={v=>{if(!v)setDeleteId(null)}}><AlertDialogContent><AlertDialogHeader><AlertDialogTitle>归档「{projects.find(p=>p.id===deleteId)?.title}」？</AlertDialogTitle><AlertDialogDescription>项目会移到“已归档”，里面的镜头、素材和生成结果都会保留，可随时恢复。</AlertDialogDescription></AlertDialogHeader><AlertDialogFooter><AlertDialogCancel>保留项目</AlertDialogCancel><AlertDialogAction className="delete-confirm" onClick={()=>{if(deleteId)void setProjectArchived(deleteId,true);setDeleteId(null)}}>归档项目</AlertDialogAction></AlertDialogFooter></AlertDialogContent></AlertDialog>
 <Dialog open={!!info&&info!=='guide'} onOpenChange={v=>{if(!v){setInfo(null);setSettingsPane('studio')}}}><AccessibleTabs.Root value={settingsPane} onValueChange={value=>{if(value==='studio'||value==='personal'||value==='hooks')setSettingsPane(value)}} activationMode="manual" asChild><DialogContent className={info==='account'?`account-settings workspace-settings account-card-surface${settingsPane==='hooks'?' is-hooks':settingsPane==='personal'?' is-personal':''}`:info==='notifications'?'info-dialog activity-dialog':'info-dialog'}>{info==='account'?<>
 <DialogHeader className="settings-head"><DialogTitle className="settings-title">{session.workspace.name}</DialogTitle><FunctionHelp topic={settingsPane==='personal'?'personal-settings':settingsPane==='hooks'?'hooks':'settings'}/><DialogDescription className="settings-intro">工作室偏好与 Hooks 在此调整。账户资料、会员与账单请打开个人中心。</DialogDescription></DialogHeader>
 <AccessibleTabs.List asChild><div className="settings-panes" aria-label="设置分区"><AccessibleTabs.Trigger value="studio" asChild><button type="button" className={settingsPane==='studio'?'is-on':''}>工作室</button></AccessibleTabs.Trigger><AccessibleTabs.Trigger value="personal" asChild><button type="button" className={settingsPane==='personal'?'is-on':''}>个人智能体</button></AccessibleTabs.Trigger><AccessibleTabs.Trigger value="hooks" asChild><button type="button" className={settingsPane==='hooks'?'is-on':''}>Hooks</button></AccessibleTabs.Trigger></div></AccessibleTabs.List>
 <AccessibleTabs.Content value={settingsPane} className="settings-tab-panel" style={{minHeight:0,overflowY:'auto'}}>{settingsPane==='hooks'?<HooksSettings/>:settingsPane==='personal'?<XiaopaiPersonalSettings onOpenTask={()=>setInfo(null)} />:<>
 <WorkspaceOverview userName={session.user.name} workspaceName={session.workspace.name} owner={session.role==='owner'} projectCount={projects.length} hooksLabel={hookEnablementLabel()} onAssets={()=>{setInfo(null);openAssets()}} onHooks={()=>setSettingsPane('hooks')} onAccount={()=>{setInfo(null);navigate('account')}}><WorkspaceUsage initial={accountModel}/></WorkspaceOverview></>}</AccessibleTabs.Content>
 <div className="settings-foot"><button className="secondary-button" disabled={signingOut} onClick={()=>{void exitCurrentSession().catch(error=>toast.error(shownError(error,'保存尚未完成，请完成保存后再退出')))}}><LogOut size={15}/>{signingOut?'正在保存':'退出登录'}</button><button className="secondary-button" onClick={()=>{setInfo(null);navigate('account')}}>个人中心</button><button className="primary-button" onClick={()=>{setInfo(null);navigate('projects')}}>打开项目</button></div>
</>:<><DialogHeader><div className="dialog-symbol">{info==='pro'?<Zap/>:<Bell/>}</div><DialogTitle>{info==='pro'?'给创作，更多可能':'创作动态'}</DialogTitle><FunctionHelp topic={info==='pro'?'membership':'notifications'}/><DialogDescription>{info==='pro'?'Pro 方案预览':'最近的制作任务与待处理事项'}</DialogDescription></DialogHeader>{info==='pro'?<div className="info-content"><h3>订阅在个人中心</h3><p>右上角头像里可以看会员、积分和订单。</p></div>:<div className="info-content notification-content"><ActivityNotices onOpen={id=>{setInfo(null);const found=projectRef.current.find(p=>p.id===id);if(found)openProject(found);else{history.pushState(null,'',`#editor/${id}`);window.dispatchEvent(new PopStateEvent('popstate'))}}} onCreate={()=>{setInfo(null);startNew('agent')}} /></div>}</>}</DialogContent></AccessibleTabs.Root></Dialog>
 </StudioShell>;
 }
 const currentFrame:WorkspaceFrame={caret:null,id:frameId,data:captureWorkspace(),navigationOnly:frameNavigationOnly,hash:'',focus:null,scroll:[],windowScroll:{x:0,y:0},branchId:'',scopeKey:creationScopeKey};
 const frames=journey?[journey.origin.id===frameId?currentFrame:journey.origin,journey.target.id===frameId?currentFrame:journey.target]:[currentFrame];
 return <FunctionHelpProvider onOpen={openFeatureHelp}>{frames.map(frame=><FunctionHelpOwner key={frame.id} signal={helpOwnerLifetime(frame)} isSuspended={isFrameSuspended(frame)}><Activity mode={frame.data.view==='developer'||frame.id===frameId&&!helpOpen?'visible':'hidden'}><div data-help-frame={frame.id} inert={frame.id!==frameId||helpOpen} style={{display:frame.data.view==='developer'&&(frame.id!==frameId||helpOpen)?'none':'contents'}}><DraftPositionBoundary enabled={frame.data.view==='home'||frame.data.newOpen} scope={[creationScopeKey,frame.data.newOpen?'new-project':frame.data.view,'workspace']}><WorkspacePortalScope><WorkspaceSessionBoundary identity={creationScopeKey} render={()=>renderWorkspace(frame)}/></WorkspacePortalScope></DraftPositionBoundary></div></Activity></FunctionHelpOwner>)}{journey?.active==='target'&&!helpOpen&&<HelpJourneyControls frameId={frameId} onHelp={openHelp} onReturn={returnToCreation}/>}<HelpCenter request={helpRequest} open={helpOpen} onOpenChange={changeHelpOpen} onNavigate={navigateFromHelp} context={view==='explore'&&filter==='mine'?'assets':view} fallbackFocusSelector='[aria-label="打开个人中心"]'/></FunctionHelpProvider>;
}

export default function Home(){const {session}=useSession();const cache=useCacheBootstrap({workspaceId:session.workspace.id,userId:session.user.id});return <CacheScopeProvider value={cache.scope}><XiaopaiProvider key={`${session.workspace.id}:${session.user.id}`}><AppearanceController scope={JSON.stringify([session.workspace.id,session.user.id])}/><HomeContent/><FrontendUpdateNotice/>{cache.error&&<div role="status" className="auth-dev-recovery"><span>{cache.error}</span><button type="button" onClick={()=>void cache.refresh()}>重新核对存档服务</button></div>}</XiaopaiProvider></CacheScopeProvider>;}
