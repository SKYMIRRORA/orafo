"use client";
import type { ReactNode } from "react";
import { Aperture, Mail, Plus, Upload } from "lucide-react";
import { SidebarTrigger } from "@/components/ui/sidebar";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import BillingCenter, { type BillingNavigationRequest } from "@/components/billing-center";
import type { PersonalCenterActions } from "@/components/personal-center";
import { CreationResourceSelector, type CreationResourcePane } from "@/components/creation-resource-hub";
import { DeveloperTypeNav } from "@/components/developer-center";
import type { DeveloperTool } from "@/lib/orafo/developer-navigation";
import type { Mode, Skill } from "@/lib/studio";

export type StudioTopbarProps = {
  view: string;
  filter: string;
  projectFilter: string;
  onProjectFilter: (value: string) => void;
  onFilter: (value: string) => void;
  skillFilter: string;
  onSkillFilter: (value: string) => void;
  skillFilters: readonly { id: string; name: string }[];
  libraryFilters: readonly { id: string; name: string }[];
  resourcePane: CreationResourcePane;
  onResourcePane: (pane: CreationResourcePane) => void;
  developerTool: DeveloperTool | null;
  onDeveloperTool: (tool: DeveloperTool | null) => void;
  activeSkill: Skill | null | undefined;
  viewTitle: string;
  searchSlot: ReactNode;
  onArchiveImport: () => void;
  messageUnread: number;
  onMessages: () => void;
  billingNavigationRequest?: BillingNavigationRequest;
  workspaceId: string;
  owner: boolean;
  billingProfile: PersonalCenterActions;
  onNewProject: () => void;
  onHome?: () => void;
};

export function StudioTopbar(props: StudioTopbarProps) {
  const {
    view, filter, projectFilter, onProjectFilter, onFilter, skillFilter, onSkillFilter,
    skillFilters, libraryFilters, resourcePane, onResourcePane, developerTool, onDeveloperTool, developer,
    viewTitle, searchSlot, onArchiveImport, messageUnread, onMessages,
    billingNavigationRequest, workspaceId, owner, billingProfile, onNewProject, onHome,
  } = props;
  const crumbParent = view !== "home" && view !== "editor" && onHome;
  return (
    <header className={`topbar${view === "projects" ? " topbar-projects" : ""}`}>
      <div className="topbar-start">
        <SidebarTrigger className="mobile-trigger" />
        {view === "home" && <span className="home-breadcrumb"><Aperture size={16} /><i />创作空间</span>}
        {crumbParent && (
          <nav className="studio-nav-crumb" aria-label="当前位置">
            <button type="button" className="studio-nav-crumb-link" onClick={onHome}>创作空间</button>
            <span aria-hidden="true">›</span>
            {(view === "tools" || view === "skills")
              ? <CreationResourceSelector pane={resourcePane} onChange={onResourcePane} />
              : <strong>{viewTitle}</strong>}
          </nav>
        )}
        {!crumbParent && (view === "tools" || view === "skills")
          ? <CreationResourceSelector pane={resourcePane} onChange={onResourcePane} />
          : !crumbParent && view !== "home" && <strong>{viewTitle}</strong>}
      </div>
      <div className="topbar-tools">
        {view === "developer" && developer === true && <DeveloperTypeNav tool={developerTool} onChange={onDeveloperTool} />}
        {view === "projects" && (
          <Tabs value={projectFilter} onValueChange={onProjectFilter}>
            <TabsList className="filter-tabs">
              <TabsTrigger value="all">全部</TabsTrigger>
              <TabsTrigger value="starred">收藏</TabsTrigger>
              <TabsTrigger value="agent">故事</TabsTrigger>
              <TabsTrigger value="image">图像</TabsTrigger>
              <TabsTrigger value="video">视频</TabsTrigger>
              <TabsTrigger value="audio">声音</TabsTrigger>
              <TabsTrigger value="archived">已归档</TabsTrigger>
            </TabsList>
          </Tabs>
        )}
        {view === "explore" && filter !== "mine" && (
          <Tabs value={filter} onValueChange={onFilter}>
            <TabsList className="filter-tabs">{libraryFilters.map(f => <TabsTrigger key={f.id} value={f.id}>{f.name}</TabsTrigger>)}</TabsList>
          </Tabs>
        )}
        {view === "skills" && (
          <>
            <Tabs className="crh-top-categories" value={skillFilter} onValueChange={onSkillFilter}>
              <TabsList className="filter-tabs" aria-label="技能分类">{skillFilters.map(f => <TabsTrigger key={f.id} value={f.id}>{f.name}</TabsTrigger>)}</TabsList>
            </Tabs>
            <select className="crh-skill-category-select" aria-label="技能分类" value={skillFilter} onChange={event => onSkillFilter(event.target.value)}>
              {skillFilters.map(f => <option key={f.id} value={f.id}>{f.name}</option>)}
            </select>
          </>
        )}
        {(view === "projects" || (view === "explore" && filter !== "mine") || view === "skills") && searchSlot}
      </div>
      <div className="top-actions">
        {(view === "home" || view === "projects") && (
          <button type="button" className="secondary-button project-archive-open" aria-label="导入完整工程" onClick={onArchiveImport}>
            <Upload size={15} /><span>导入工程</span>
          </button>
        )}
        <button type="button" className="message-entry" aria-label={messageUnread ? `消息，${messageUnread} 条未读` : "消息"} onClick={onMessages}>
          <Mail size={16} />{messageUnread > 0 && <i />}
        </button>
        <BillingCenter navigationRequest={billingNavigationRequest} key={workspaceId} owner={owner} profile={billingProfile} />
        {view === "projects" && <button className="primary-button" onClick={onNewProject}><Plus size={15} />新建</button>}
      </div>
    </header>
  );
}
