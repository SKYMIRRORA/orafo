"use client";

import { useId, useRef, useState, type ElementType } from "react";
import { ArrowDown, ArrowRight, BookOpen, Check, ChevronRight, Clapperboard, FileText, Grid2X2, History, Image as ImageIcon, Keyboard, Layers2, MousePointer2, Move, Plus, Search, Sparkles, UserRound, X } from "lucide-react";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import "./canvas-tutorial.css";

export type CanvasTutorialAction = "workflow" | "storyboard" | "assets" | "history" | "characters" | "shortcuts";

export type CanvasTutorialDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onAction: (action: CanvasTutorialAction) => void;
};

type TopicId = "canvas" | "create" | "assets" | "history" | "shortcuts";
type TutorialTopic = {
  id: TopicId;
  title: string;
  caption: string;
  Icon: ElementType;
  heading: string;
  description: string;
  steps: { title: string; text: string }[];
  action: { label: string; value: CanvasTutorialAction };
  secondaryAction?: { label: string; value: CanvasTutorialAction };
};

const topics: TutorialTopic[] = [
  {
    id: "canvas", title: "认识画布", caption: "故事板与工作流", Icon: Grid2X2,
    heading: "用顺手的方式，展开你的想法",
    description: "同一个项目，两种看法。可以随时切换，接着刚才的内容创作。",
    steps: [
      { title: "在故事板里聊想法", text: "故事板以创作对话为主，已有素材按文字、音频、图片和视频分类。空白项目可以直接从输入框开始。" },
      { title: "在工作流里看全局", text: "切换到工作流，节点会出现在点阵画布上。双击空白处或点底部加号，选择要添加的节点。" },
      { title: "把画布整理顺手", text: "拖动节点调整位置；按住空格拖动画布，滚轮平移，按 F 让所有节点回到视野内。" },
    ],
    action: { label: "去工作流试试", value: "workflow" },
    secondaryAction: { label: "打开故事板", value: "storyboard" },
  },
  {
    id: "create", title: "开始一次创作", caption: "描述、参考与生成", Icon: Sparkles,
    heading: "把需求说清楚，再开始生成",
    description: "从一个想法起步，也可以选中已有节点，继续完善当前内容。",
    steps: [
      { title: "先描述你想做什么", text: "在创作区写下主体、场景和用途。故事、人物设定与画面需求可以分开说，讨论和问句也可以先聊清楚。" },
      { title: "补充已有参考", text: "选中需要创作的节点，检查它的描述和参考。图片、视频、音频各有对应的输入与设置。" },
      { title: "核对这一次的内容", text: "生成前检查当前节点、模型、画幅、张数或时长。有确认步骤时，核对后再提交；结果出来后可预览并明确采用。" },
    ],
    action: { label: "打开创作区", value: "storyboard" },
  },
  {
    id: "assets", title: "素材与角色", caption: "找到素材，保持人物一致", Icon: UserRound,
    heading: "让素材和人物都有自己的位置",
    description: "项目素材保留原件与候选，角色造型集中展示这个项目里的人物。",
    steps: [
      { title: "从项目素材找内容", text: "按媒体类型、采用状态或名称查找素材。打开后可以预览，并查看它关联的节点与使用位置。" },
      { title: "为项目建立人物", text: "打开角色造型，查看或创建项目人物。人物有造型画面后，会出现在角色卡片中；未出图的人物也会保留。" },
      { title: "把人物放进当前镜头", text: "先选中一个镜头，再打开角色造型，选择人物后放进当前镜头。人物关联和实际生成的造型画面可以分别检查。" },
    ],
    action: { label: "打开项目素材", value: "assets" },
    secondaryAction: { label: "查看角色造型", value: "characters" },
  },
  {
    id: "history", title: "生成历史", caption: "找回结果，选择采用", Icon: History,
    heading: "每次尝试，都能回头看看",
    description: "这里收集本画布已有的图片、视频和音频，方便比较和继续创作。",
    steps: [
      { title: "按日期与类型找结果", text: "打开底部时钟入口，切换图片、视频或音频，再按时间排序。没有记录时间的素材会单独显示。" },
      { title: "调到合适的显示密度", text: "拖动右上角滑条，调整一行显示的卡片数量。少一些便于看细节，多一些便于快速浏览。" },
      { title: "预览后，再决定用哪一版", text: "点一张结果，先定位到它关联的节点，再从节点候选中预览版本。需要使用这版时，明确点击采用；仅浏览历史不会替换当前内容。" },
    ],
    action: { label: "查看生成历史", value: "history" },
  },
  {
    id: "shortcuts", title: "常用操作", caption: "移动、查找与快捷键", Icon: Keyboard,
    heading: "把常用动作，留给几下按键",
    description: "先记住移动、查找和保存，其余操作用到时再看。",
    steps: [
      { title: "画布大了也不迷路", text: "空格加拖动可平移画布，F 可适应全部节点。使用抓手工具时，也可以直接拖动画布。" },
      { title: "快速找到并保存", text: "用查找快捷键搜索画布节点，保存快捷键可立即保存当前修改。输入文字时，保留编辑器原有的文字快捷键。" },
      { title: "随时查看完整列表", text: "点击底部键盘按钮或按 ?，查看创作、缩放、移动画布和其他操作。故事板也能从更多菜单打开。" },
    ],
    action: { label: "查看完整快捷键", value: "shortcuts" },
    secondaryAction: { label: "去工作流试试", value: "workflow" },
  },
];

const storageKey = "orafo:canvas-tutorial:v1";
type ReadingProgress = { lastTopic: TopicId; readTopics: TopicId[] };
const isTopic = (value: unknown): value is TopicId => topics.some(topic => topic.id === value);

function readProgress(): ReadingProgress {
  const empty: ReadingProgress = { lastTopic: "canvas", readTopics: [] };
  if (typeof window === "undefined") return empty;
  try {
    const saved: unknown = JSON.parse(window.localStorage.getItem(storageKey) ?? "null");
    if (!saved || typeof saved !== "object") return empty;
    const value = saved as { version?: unknown; lastTopic?: unknown; readTopics?: unknown };
    if (value.version !== 1) return empty;
    return { lastTopic: isTopic(value.lastTopic) ? value.lastTopic : "canvas", readTopics: Array.isArray(value.readTopics) ? [...new Set(value.readTopics.filter(isTopic))] : [] };
  } catch { return empty; }
}

function saveProgress(value: ReadingProgress) {
  try { window.localStorage.setItem(storageKey, JSON.stringify({ version: 1, ...value })); return true; }
  catch { return false; }
}

function DiagramNode({ Icon, label, className = "" }: { Icon: ElementType; label: string; className?: string }) {
  return <span className={`canvas-tutorial-diagram-node ${className}`}><Icon size={19} strokeWidth={1.6} /><span>{label}</span></span>;
}

function TopicDiagram({ topic }: { topic: TopicId }) {
  const mac = typeof navigator !== "undefined" && /Mac|iPhone|iPad|iPod/.test(navigator.platform);
  const modifier = mac ? "⌘" : "Ctrl";
  return <div className={`canvas-tutorial-diagram is-${topic}`} aria-hidden="true">
    <span className="canvas-tutorial-diagram-label">操作示意</span>
    {topic === "canvas" && <>
      <div className="canvas-tutorial-storyboard"><span><Grid2X2 size={13} />故事板</span><i /><i /><b><ImageIcon size={16} /><Clapperboard size={16} /></b><em>对话与分类素材</em></div>
      <span className="canvas-tutorial-view-switch">随时切换<ArrowRight size={15} /></span>
      <div className="canvas-tutorial-flow"><span><Layers2 size={13} />工作流</span><div><DiagramNode Icon={FileText} label="剧本" /><i /><DiagramNode Icon={ImageIcon} label="画面" /></div><em><MousePointer2 size={13} />拖动整理节点</em></div>
    </>}
    {topic === "create" && <div className="canvas-tutorial-create-demo">
      <div className="canvas-tutorial-prompt-demo"><Sparkles size={19} /><strong>描述主体、场景和画面</strong><span><Plus size={12} />补充参考</span><b>核对设置<Check size={13} /></b></div>
      <ArrowRight className="canvas-tutorial-demo-arrow" size={22} />
      <div className="canvas-tutorial-result-demo"><ImageIcon size={29} strokeWidth={1.3} /><span>预览结果</span><b><Check size={12} />明确采用</b></div>
    </div>}
    {topic === "assets" && <div className="canvas-tutorial-assets-demo">
      <div className="canvas-tutorial-library-demo"><span><Search size={13} />项目素材</span><div><DiagramNode Icon={FileText} label="文字" /><DiagramNode Icon={ImageIcon} label="图片" /><DiagramNode Icon={Clapperboard} label="视频" /></div></div>
      <span className="canvas-tutorial-demo-arrow"><ArrowRight size={21} /></span>
      <div className="canvas-tutorial-person-demo"><UserRound size={34} strokeWidth={1.2} /><span>项目人物</span><b>关联到镜头<ChevronRight size={13} /></b></div>
    </div>}
    {topic === "history" && <div className="canvas-tutorial-history-demo">
      <div className="canvas-tutorial-history-top"><span><History size={14} />生成历史</span><span><Grid2X2 size={12} /><i><b /></i><Grid2X2 size={14} /></span></div>
      <div className="canvas-tutorial-history-cards">{[0, 1, 2, 3, 4, 5].map(index => <span key={index} className={index === 2 ? "is-adopted" : ""}>{index === 4 ? <Clapperboard size={22} strokeWidth={1.3} /> : <ImageIcon size={22} strokeWidth={1.3} />}{index === 2 && <b><Check size={11} />已采用</b>}</span>)}</div>
      <small>浏览候选 → 预览 → 选择采用</small>
    </div>}
    {topic === "shortcuts" && <div className="canvas-tutorial-keys-demo">
      <div><span><Move size={15} />移动画布</span><b><kbd>Space</kbd><i>+</i><span>拖动</span></b></div>
      <div><span><Grid2X2 size={15} />适应画布</span><b><kbd>F</kbd></b></div>
      <div><span><Search size={15} />查找节点</span><b><kbd>{modifier}</kbd><i>+</i><kbd>F</kbd></b></div>
      <div><span><Check size={15} />保存修改</span><b><kbd>{modifier}</kbd><i>+</i><kbd>S</kbd></b></div>
    </div>}
  </div>;
}

export function CanvasTutorialDialog({ open, onOpenChange, onAction }: CanvasTutorialDialogProps) {
  const [progress, setProgress] = useState(readProgress);
  const [persisted, setPersisted] = useState(true);
  const selected = topics.find(topic => topic.id === progress.lastTopic) ?? topics[0];
  const selectedIndex = topics.indexOf(selected);
  const completed = progress.readTopics.includes(selected.id);
  const articleId = useId();
  const activeTopicButton = useRef<HTMLButtonElement>(null);
  const article = useRef<HTMLDivElement>(null);
  const returnFocus = useRef<HTMLElement | null>(null);
  const pendingAction = useRef<CanvasTutorialAction | null>(null);

  const update = (next: ReadingProgress) => {
    setProgress(next);
    setPersisted(saveProgress(next));
  };
  const selectTopic = (id: TopicId) => {
    update({ ...progress, lastTopic: id });
    article.current?.scrollTo({ top: 0, behavior: "instant" });
  };
  const tryAction = (action: CanvasTutorialAction) => {
    // Dispatch only after the modal's focus scope exits, including its closing animation.
    pendingAction.current = action;
    onOpenChange(false);
  };

  return <Dialog open={open} onOpenChange={onOpenChange}>
    <DialogContent className="canvas-surface canvas-tutorial-dialog" showCloseButton={false}
      onOpenAutoFocus={event => {
        event.preventDefault();
        pendingAction.current = null;
        returnFocus.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
        activeTopicButton.current?.focus({ preventScroll: true });
        activeTopicButton.current?.scrollIntoView({ block: "nearest", inline: "nearest" });
      }}
      onCloseAutoFocus={event => {
        event.preventDefault();
        const action = pendingAction.current;
        pendingAction.current = null;
        if (action) queueMicrotask(() => onAction(action));
        else {
          const previous = returnFocus.current;
          const target = previous?.isConnected && previous !== document.body && previous !== document.documentElement && previous.getClientRects().length > 0
            ? previous
            : Array.from(document.querySelectorAll<HTMLButtonElement>('button[aria-label="帮助与教程"], button.canvas-more')).find(button => !button.disabled && button.getClientRects().length > 0);
          target?.focus({ preventScroll: true });
        }
      }}
      onKeyDown={event => event.stopPropagation()}>
      <header className="canvas-tutorial-header">
        <div><BookOpen size={19} strokeWidth={1.6} /><DialogTitle>使用教程</DialogTitle><span>随时回来，接着学</span></div>
        <DialogClose asChild><button type="button" className="canvas-tutorial-close" aria-label="关闭使用教程"><X size={20} strokeWidth={1.7} /></button></DialogClose>
      </header>
      <DialogDescription className="sr-only">选择主题阅读画布使用说明，也可以打开对应功能亲自尝试。教程不会自动创建内容或发起生成。</DialogDescription>
      <div className="canvas-tutorial-layout">
        <aside className="canvas-tutorial-sidebar">
          <div className="canvas-tutorial-nav-heading"><span>从这里开始</span><small>{progress.readTopics.length} / {topics.length} 已读</small></div>
          <nav className="canvas-tutorial-nav" aria-label="教程主题">
            {topics.map(({ id, title, caption, Icon }, index) => <button key={id} ref={selected.id === id ? activeTopicButton : undefined} type="button" aria-current={selected.id === id ? "page" : undefined} aria-controls={articleId} onClick={() => selectTopic(id)}>
              <span className="canvas-tutorial-nav-icon"><Icon size={19} strokeWidth={1.6} /></span>
              <span className="canvas-tutorial-nav-copy"><strong>{title}</strong><small>{caption}</small></span>
              <span className={`canvas-tutorial-nav-state${progress.readTopics.includes(id) ? " is-read" : ""}`}>{progress.readTopics.includes(id) ? <><Check size={14} /><span className="sr-only">已读</span></> : <><span aria-hidden="true">{index + 1}</span><span className="sr-only">未读</span></>}</span>
            </button>)}
          </nav>
          <p className="canvas-tutorial-sidebar-note"><BookOpen size={15} /><span>按需要阅读就好<br />试用入口只打开对应功能</span></p>
        </aside>
        <div className="canvas-tutorial-main">
          <div ref={article} className="canvas-tutorial-article-scroll">
            <article id={articleId} data-topic={selected.id} className="canvas-tutorial-article" aria-label={selected.title}>
              <div className="canvas-tutorial-lesson"><span>第 {String(selectedIndex + 1).padStart(2, "0")} 课</span><i />约 1 分钟</div>
              <h2>{selected.heading}</h2>
              <p className="canvas-tutorial-intro">{selected.description}</p>
              <TopicDiagram topic={selected.id} />
              <ol className="canvas-tutorial-steps">{selected.steps.map((step, index) => <li key={step.title}><span>{index + 1}</span><div><h3>{step.title}</h3><p>{step.text}</p></div></li>)}</ol>
              {selectedIndex < topics.length - 1 && <button type="button" className="canvas-tutorial-next" onClick={() => selectTopic(topics[selectedIndex + 1].id)}>下一课<span>{topics[selectedIndex + 1].title}</span><ArrowDown size={14} /></button>}
            </article>
          </div>
          <footer className="canvas-tutorial-footer">
            <div className="canvas-tutorial-reading"><button type="button" aria-pressed={completed} onClick={() => update({ ...progress, readTopics: completed ? progress.readTopics.filter(id => id !== selected.id) : [...progress.readTopics, selected.id] })}><span>{completed && <Check size={12} />}</span>{completed ? "已标为已读" : "标记为已读"}</button><small role="status">{persisted ? "阅读进度保存在本浏览器" : "阅读进度仅在当前页面保留"}</small></div>
            <div className="canvas-tutorial-actions">{selected.secondaryAction && <button type="button" className="canvas-tutorial-secondary" onClick={() => tryAction(selected.secondaryAction!.value)}>{selected.secondaryAction.label}</button>}<button type="button" className="canvas-tutorial-primary" onClick={() => tryAction(selected.action.value)}>{selected.action.label}<ArrowRight size={15} /></button></div>
          </footer>
        </div>
      </div>
    </DialogContent>
  </Dialog>;
}
