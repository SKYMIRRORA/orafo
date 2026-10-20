# ORAFO 长内容制作界面设计（LibTV 风格）

> 作者：产品负责人 + 设计团队
> 日期：2026-10-15
> 状态：技术设计文档
> 前置阅读：`2026-10-15-long-form-content-strategy.md`
> 参考：LibTV、OiiOii 专业创作界面

---

## 执行摘要

本文档定义 ORAFO **短剧工作台（Drama Studio）** 和 **漫剧编辑器（Manga Editor）** 的界面设计、交互模式和技术实现，参考 LibTV/OiiOii 的专业创作界面风格。

**核心设计原则（继承 LibTV）：**
1. **炭灰分层工作面**：深色底色，多层次灰度，专业感
2. **作品中心布局**：创作内容占据画布中心，工具环绕四周
3. **三级信息层次**：导航（左侧）→ 内容（中央）→ 属性（右侧）
4. **紧凑高效**：去掉冗余装饰，每个像素都有意义
5. **专业交互**：快捷键、拖拽、批量操作、悬浮提示

**新增设计（针对长内容）：**
6. **分集导航**：左侧集列表，快速切换不同集
7. **时间线可视化**：底部横向时间轴，支持 5-10 分钟长度
8. **角色/场景库**：右侧浮动面板，可拖拽到画布
9. **批量操作仪表盘**：全局进度监控，队列管理
10. **版本对比**：A/B 版本并排预览

---

## 第一部分：视觉设计系统

### 1.1 色彩系统（LibTV 风格）

#### 基础色（Background Layers）

```css
/* 从深到浅的五层灰 */
--color-bg-base: #0F1114;        /* 最深背景（画布外区域） */
--color-bg-primary: #141618;      /* 主要背景（画布、编辑器） */
--color-bg-secondary: #1A1D20;    /* 次级背景（面板、卡片） */
--color-bg-tertiary: #20252A;     /* 三级背景（浮层、弹窗） */
--color-bg-hover: #272C32;        /* 悬停状态 */

/* 边界与分割线 */
--color-border-subtle: rgba(255, 255, 255, 0.06);   /* 1px 细线 */
--color-border-normal: rgba(255, 255, 255, 0.10);   /* 标准边界 */
--color-border-strong: rgba(255, 255, 255, 0.18);   /* 强调边界 */
```

#### 文字色阶（Typography）

```css
--color-text-primary: #F2F4F6;      /* 主要文字（标题、正文） */
--color-text-secondary: #ABB3BE;    /* 次要文字（说明、辅助） */
--color-text-tertiary: #6B7280;     /* 三级文字（禁用、占位） */
--color-text-inverse: #0F1114;      /* 反色文字（按钮内文字） */
```

#### 强调色（Accent Colors）

```css
/* 主强调色：青绿（ORAFO 品牌色） */
--color-accent-primary: #75DCCA;       /* 主要强调（按钮、链接、选中） */
--color-accent-primary-hover: #8FE5D8; /* 悬停 */
--color-accent-primary-active: #5BC9B5; /* 按下 */
--color-accent-primary-bg: rgba(117, 220, 202, 0.12); /* 背景（选中卡片） */

/* 辅助色 */
--color-success: #10B981;   /* 成功（完成、通过） */
--color-warning: #F59E0B;   /* 警告（需要注意） */
--color-error: #EF4444;     /* 错误（失败、删除） */
--color-info: #3B82F6;      /* 信息（提示、引导） */

/* 状态色（生成进度） */
--color-status-queued: #6B7280;       /* 排队中 */
--color-status-generating: #3B82F6;   /* 生成中 */
--color-status-completed: #10B981;    /* 已完成 */
--color-status-failed: #EF4444;       /* 失败 */
```

#### 语义色（Semantic Colors）

```css
/* 角色相关 */
--color-character: #A78BFA;   /* 紫色（角色标签） */
--color-location: #34D399;    /* 绿色（场景标签） */
--color-prop: #F59E0B;        /* 橙色（道具标签） */

/* 媒体类型 */
--color-media-image: #60A5FA;   /* 蓝色（图片） */
--color-media-video: #F472B6;   /* 粉色（视频） */
--color-media-audio: #FBBF24;   /* 黄色（音频） */
--color-media-text: #A78BFA;    /* 紫色（文本） */
```

---

### 1.2 排版系统（Typography）

#### 字体栈（Font Stack）

```css
/* 无衬线字体（界面主字体） */
--font-sans: -apple-system, BlinkMacSystemFont, "Segoe UI", 
             "Noto Sans SC", "Microsoft YaHei", sans-serif;

/* 等宽字体（代码、ID、时间码） */
--font-mono: "SF Mono", "Consolas", "Liberation Mono", 
             "Courier New", monospace;

/* 数字字体（时长、计数） */
--font-numeric: "SF Pro Display", "Segoe UI", -apple-system, sans-serif;
font-variant-numeric: tabular-nums;  /* 等宽数字 */
```

#### 字号体系（Type Scale）

```css
--font-size-xs: 11px;    /* 极小（状态标签、角标） */
--font-size-sm: 12px;    /* 小（辅助文字、说明） */
--font-size-base: 14px;  /* 基础（正文、按钮） */
--font-size-md: 16px;    /* 中等（小标题） */
--font-size-lg: 18px;    /* 大（卡片标题） */
--font-size-xl: 24px;    /* 特大（页面标题） */
--font-size-2xl: 32px;   /* 超大（空态、引导） */
```

#### 行高（Line Height）

```css
--line-height-tight: 1.25;   /* 紧凑（标题） */
--line-height-normal: 1.5;   /* 标准（正文） */
--line-height-loose: 1.75;   /* 宽松（说明文字） */
```

---

### 1.3 间距系统（Spacing）

```css
/* 4px 基础网格 */
--space-1: 4px;    /* 极小（图标内边距） */
--space-2: 8px;    /* 小（元素间距） */
--space-3: 12px;   /* 标准（卡片内边距） */
--space-4: 16px;   /* 中等（面板内边距） */
--space-5: 20px;   /* 较大（区块间距） */
--space-6: 24px;   /* 大（面板间距） */
--space-8: 32px;   /* 特大（页面级间距） */
--space-10: 40px;  /* 超大（空态） */
--space-12: 48px;  /* 巨大（页面顶部） */
```

---

### 1.4 圆角系统（Border Radius）

```css
--radius-sm: 4px;    /* 小（按钮、输入框） */
--radius-md: 8px;    /* 中（卡片、面板） */
--radius-lg: 12px;   /* 大（模态框、大卡片） */
--radius-xl: 16px;   /* 特大（封面图、预览图） */
--radius-full: 9999px; /* 圆形（头像、标签） */
```

---

### 1.5 阴影系统（Shadows）

```css
/* 浮动层次（从低到高） */
--shadow-sm: 0 1px 2px 0 rgba(0, 0, 0, 0.3);
--shadow-md: 0 4px 8px -2px rgba(0, 0, 0, 0.4);
--shadow-lg: 0 10px 20px -4px rgba(0, 0, 0, 0.5);
--shadow-xl: 0 20px 40px -8px rgba(0, 0, 0, 0.6);

/* 特殊阴影 */
--shadow-focus: 0 0 0 3px rgba(117, 220, 202, 0.3); /* 焦点环 */
--shadow-glow: 0 0 20px rgba(117, 220, 202, 0.4);   /* 发光 */
```

---

## 第二部分：布局架构

### 2.1 整体布局（Global Layout）

```
┌─────────────────────────────────────────────────────────┐
│ TopBar (48px)                                           │
│ ├─ Logo + Project Title                                │
│ ├─ Global Actions (保存、导出、设置)                      │
│ └─ User Avatar                                          │
├──────┬──────────────────────────────────────────┬───────┤
│      │                                          │       │
│      │                                          │       │
│ Left │           Canvas / Editor                │ Right │
│ Nav  │           (主创作区域)                    │ Panel │
│ (220)│                                          │ (320) │
│      │                                          │       │
│      │                                          │       │
├──────┴──────────────────────────────────────────┴───────┤
│ Timeline / Footer (变高：0px / 180px / 320px)          │
└─────────────────────────────────────────────────────────┘
```

#### 尺寸规格

| 区域 | 宽度/高度 | 可变性 | 说明 |
|-----|---------|-------|------|
| **TopBar** | 100% × 48px | 固定 | 全局顶栏 |
| **LeftNav** | 220px | 可收起为 56px | 导航侧栏 |
| **Canvas** | flex-1 | 自适应 | 主创作区 |
| **RightPanel** | 320px | 可收起为 0px | 属性面板 |
| **Timeline** | 100% × 0-320px | 可展开/收起 | 时间线 |

---

### 2.2 顶栏设计（TopBar）

```tsx
// TopBar 布局（48px 高）
<div className="topbar">
  {/* 左侧：Logo + 项目名 */}
  <div className="topbar-left">
    <Logo size={24} />
    <ProjectBreadcrumb>
      <span>我的短剧</span>
      <ChevronRight size={14} />
      <span>霸总的复仇</span>
      <ChevronRight size={14} />
      <span className="text-accent">第 3 集</span>
    </ProjectBreadcrumb>
  </div>

  {/* 中间：全局操作 */}
  <div className="topbar-center">
    {/* 制作进度胶囊 */}
    <ProgressPill>
      <Loader2 className="animate-spin" size={14} />
      <span>3 个生成中</span>
      <Badge variant="error">1 失败</Badge>
    </ProgressPill>
  </div>

  {/* 右侧：主要操作 */}
  <div className="topbar-right">
    <Button variant="ghost" size="sm">
      <Save size={16} />
      <span>保存</span>
      <Kbd>⌘S</Kbd>
    </Button>
    <Button variant="ghost" size="sm">
      <Play size={16} />
      <span>预览</span>
    </Button>
    <Button variant="primary" size="sm">
      <Download size={16} />
      <span>导出</span>
    </Button>
    <Separator orientation="vertical" />
    <IconButton variant="ghost" size="sm">
      <Settings size={18} />
    </IconButton>
    <Avatar size={32} src="/user.jpg" />
  </div>
</div>
```

#### TopBar 样式

```css
.topbar {
  height: 48px;
  background: var(--color-bg-secondary);
  border-bottom: 1px solid var(--color-border-subtle);
  display: flex;
  align-items: center;
  padding: 0 var(--space-4);
  gap: var(--space-4);
}

.topbar-left {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  flex: 1;
}

.topbar-center {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.topbar-right {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}
```

---

### 2.3 左侧导航（LeftNav）

#### 短剧工作台的导航结构

```tsx
// 分为三个区域：顶部、主导航、底部
<Sidebar width={220}>
  {/* 顶部：工作区切换 */}
  <SidebarHeader>
    <WorkspaceSelector>
      <FolderOpen size={18} />
      <span>霸总的复仇</span>
      <ChevronDown size={14} />
    </WorkspaceSelector>
  </SidebarHeader>

  {/* 主导航：集列表 */}
  <SidebarContent>
    {/* 概览 */}
    <NavItem href="/series/123" active>
      <LayoutGrid size={18} />
      <span>概览</span>
    </NavItem>

    {/* 角色库 */}
    <NavItem href="/series/123/characters">
      <Users size={18} />
      <span>角色库</span>
      <Badge>8</Badge>
    </NavItem>

    {/* 场景库 */}
    <NavItem href="/series/123/locations">
      <MapPin size={18} />
      <span>场景库</span>
      <Badge>12</Badge>
    </NavItem>

    <Separator />

    {/* 集列表（可折叠） */}
    <NavSection title="集列表" defaultOpen>
      {episodes.map(ep => (
        <EpisodeNavItem 
          key={ep.id}
          episode={ep}
          active={currentEpisode === ep.id}
        >
          <span className="episode-number">
            {String(ep.number).padStart(2, '0')}
          </span>
          <span className="episode-title">{ep.title}</span>
          {ep.status === 'generating' && (
            <Loader2 size={12} className="animate-spin" />
          )}
          {ep.status === 'completed' && (
            <CheckCircle size={12} className="text-success" />
          )}
        </EpisodeNavItem>
      ))}
    </NavSection>
  </SidebarContent>

  {/* 底部：工具入口 */}
  <SidebarFooter>
    <NavItem href="/assets">
      <Image size={18} />
      <span>素材库</span>
    </NavItem>
    <NavItem href="/settings">
      <Settings size={18} />
      <span>设置</span>
    </NavItem>
  </SidebarFooter>
</Sidebar>
```

#### 集列表项设计

```tsx
// EpisodeNavItem 组件（高度 36px）
<div className="episode-nav-item" data-active={active}>
  {/* 左侧：集号 */}
  <div className="episode-badge">
    {String(number).padStart(2, '0')}
  </div>

  {/* 中间：标题 + 状态 */}
  <div className="episode-info">
    <div className="episode-title">{title}</div>
    <div className="episode-meta">
      <span>{shotCount} 镜</span>
      <Dot size={3} />
      <span>{duration}s</span>
    </div>
  </div>

  {/* 右侧：状态图标 */}
  <div className="episode-status">
    {status === 'generating' && <Loader2 className="animate-spin" />}
    {status === 'completed' && <CheckCircle className="text-success" />}
    {status === 'failed' && <AlertCircle className="text-error" />}
  </div>
</div>
```

#### 样式

```css
.episode-nav-item {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  height: 36px;
  padding: 0 var(--space-3);
  border-radius: var(--radius-sm);
  cursor: pointer;
  transition: all 0.15s;
}

.episode-nav-item:hover {
  background: var(--color-bg-hover);
}

.episode-nav-item[data-active="true"] {
  background: var(--color-accent-primary-bg);
  color: var(--color-accent-primary);
}

.episode-badge {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 20px;
  background: var(--color-bg-tertiary);
  border-radius: var(--radius-sm);
  font-size: var(--font-size-xs);
  font-weight: 600;
  font-family: var(--font-numeric);
}

.episode-info {
  flex: 1;
  min-width: 0;  /* 允许省略号 */
}

.episode-title {
  font-size: var(--font-size-sm);
  font-weight: 500;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.episode-meta {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  font-size: var(--font-size-xs);
  color: var(--color-text-tertiary);
}
```

---

### 2.4 画布区域（Canvas）

#### 短剧画布布局（分镜卡片视图）

```tsx
// 画布分为两种模式：
// 1. 卡片视图（Card View）：展示所有分镜
// 2. 时间线视图（Timeline View）：精细剪辑

<CanvasContainer>
  {/* 工具栏 */}
  <CanvasToolbar>
    {/* 左侧：视图切换 */}
    <SegmentedControl value={view} onChange={setView}>
      <SegmentedItem value="cards">
        <LayoutGrid size={16} />
        <span>卡片</span>
      </SegmentedItem>
      <SegmentedItem value="timeline">
        <Film size={16} />
        <span>时间线</span>
      </SegmentedItem>
      <SegmentedItem value="script">
        <FileText size={16} />
        <span>剧本</span>
      </SegmentedItem>
    </SegmentedControl>

    {/* 中间：缩放控制 */}
    <ZoomControls>
      <IconButton size="sm" onClick={() => setZoom(z => z - 0.1)}>
        <ZoomOut size={16} />
      </IconButton>
      <span className="zoom-value">{Math.round(zoom * 100)}%</span>
      <IconButton size="sm" onClick={() => setZoom(z => z + 0.1)}>
        <ZoomIn size={16} />
      </IconButton>
      <IconButton size="sm" onClick={() => setZoom(1)}>
        <Maximize2 size={16} />
      </IconButton>
    </ZoomControls>

    {/* 右侧：批量操作 */}
    <ToolbarActions>
      <Button variant="ghost" size="sm" disabled={selected.length === 0}>
        <Copy size={16} />
        <span>复制 ({selected.length})</span>
      </Button>
      <Button variant="ghost" size="sm">
        <Plus size={16} />
        <span>添加镜头</span>
      </Button>
      <Button variant="primary" size="sm">
        <Wand2 size={16} />
        <span>批量生成</span>
      </Button>
    </ToolbarActions>
  </CanvasToolbar>

  {/* 画布主体：分镜卡片网格 */}
  <CanvasGrid zoom={zoom}>
    {shots.map(shot => (
      <ShotCard 
        key={shot.id}
        shot={shot}
        selected={selected.includes(shot.id)}
        onSelect={handleSelect}
      />
    ))}
  </CanvasGrid>
</CanvasContainer>
```

#### 分镜卡片设计（ShotCard）

```tsx
// 分镜卡片（宽度 240px，高度根据画幅）
<div className="shot-card" data-selected={selected}>
  {/* 顶部：镜号 + 状态 */}
  <div className="shot-header">
    <div className="shot-number">镜 {String(number).padStart(2, '0')}</div>
    <div className="shot-status">
      {status === 'generating' && (
        <Badge variant="info">
          <Loader2 size={10} className="animate-spin" />
          <span>生成中</span>
        </Badge>
      )}
      {status === 'completed' && (
        <Badge variant="success">
          <CheckCircle size={10} />
          <span>已完成</span>
        </Badge>
      )}
      {status === 'failed' && (
        <Badge variant="error">
          <AlertCircle size={10} />
          <span>失败</span>
        </Badge>
      )}
    </div>
  </div>

  {/* 中间：预览图（16:9 或其他画幅） */}
  <div className="shot-preview" style={{ aspectRatio: shot.aspectRatio }}>
    {shot.thumbnail ? (
      <img src={shot.thumbnail} alt={shot.description} />
    ) : (
      <div className="shot-placeholder">
        <ImageIcon size={32} />
        <span>待生成</span>
      </div>
    )}

    {/* 悬浮操作 */}
    <div className="shot-overlay">
      <IconButton size="sm" variant="ghost-inverse">
        <Play size={16} />
      </IconButton>
      <IconButton size="sm" variant="ghost-inverse">
        <Download size={16} />
      </IconButton>
      <IconButton size="sm" variant="ghost-inverse">
        <MoreHorizontal size={16} />
      </IconButton>
    </div>

    {/* 候选指示器 */}
    {shot.candidates.length > 1 && (
      <div className="shot-candidates">
        <Layers size={12} />
        <span>{shot.candidates.length} 个候选</span>
      </div>
    )}
  </div>

  {/* 底部：描述 + 元信息 */}
  <div className="shot-footer">
    <div className="shot-description">{shot.description}</div>
    <div className="shot-meta">
      <Tag variant="character">
        <User size={10} />
        <span>{shot.characters.join(', ')}</span>
      </Tag>
      <Tag variant="duration">
        <Clock size={10} />
        <span>{shot.duration}s</span>
      </Tag>
    </div>
  </div>
</div>
```

#### 样式

```css
.shot-card {
  width: 240px;
  background: var(--color-bg-secondary);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  overflow: hidden;
  transition: all 0.2s;
  cursor: pointer;
}

.shot-card:hover {
  border-color: var(--color-border-normal);
  transform: translateY(-2px);
  box-shadow: var(--shadow-md);
}

.shot-card[data-selected="true"] {
  border-color: var(--color-accent-primary);
  box-shadow: 0 0 0 2px rgba(117, 220, 202, 0.2);
}

.shot-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: var(--space-2) var(--space-3);
  border-bottom: 1px solid var(--color-border-subtle);
}

.shot-number {
  font-size: var(--font-size-xs);
  font-weight: 600;
  font-family: var(--font-numeric);
  color: var(--color-text-secondary);
}

.shot-preview {
  position: relative;
  background: var(--color-bg-base);
  overflow: hidden;
}

.shot-preview img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.shot-placeholder {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  height: 100%;
  color: var(--color-text-tertiary);
  gap: var(--space-2);
}

/* 悬浮操作层（默认隐藏，hover 显示） */
.shot-overlay {
  position: absolute;
  inset: 0;
  background: rgba(0, 0, 0, 0.6);
  display: flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
  opacity: 0;
  transition: opacity 0.2s;
}

.shot-card:hover .shot-overlay {
  opacity: 1;
}

.shot-candidates {
  position: absolute;
  bottom: var(--space-2);
  right: var(--space-2);
  display: flex;
  align-items: center;
  gap: var(--space-1);
  padding: var(--space-1) var(--space-2);
  background: rgba(0, 0, 0, 0.8);
  border-radius: var(--radius-sm);
  font-size: var(--font-size-xs);
  color: var(--color-text-primary);
}

.shot-footer {
  padding: var(--space-3);
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.shot-description {
  font-size: var(--font-size-sm);
  color: var(--color-text-primary);
  line-height: var(--line-height-normal);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.shot-meta {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
}
```

---

### 2.5 右侧面板（RightPanel）

#### 分为四种模式（Tab 切换）

```tsx
<RightPanel width={320}>
  {/* Tab 切换 */}
  <Tabs value={activeTab} onValueChange={setActiveTab}>
    <TabsList>
      <TabsTrigger value="properties">
        <Settings size={16} />
        <span>属性</span>
      </TabsTrigger>
      <TabsTrigger value="candidates">
        <Layers size={16} />
        <span>候选</span>
        {candidateCount > 0 && <Badge>{candidateCount}</Badge>}
      </TabsTrigger>
      <TabsTrigger value="library">
        <Library size={16} />
        <span>素材库</span>
      </TabsTrigger>
      <TabsTrigger value="history">
        <History size={16} />
        <span>历史</span>
      </TabsTrigger>
    </TabsList>

    {/* 属性面板 */}
    <TabsContent value="properties">
      <PropertyPanel shot={selectedShot} />
    </TabsContent>

    {/* 候选面板 */}
    <TabsContent value="candidates">
      <CandidatesPanel shot={selectedShot} />
    </TabsContent>

    {/* 素材库 */}
    <TabsContent value="library">
      <LibraryPanel />
    </TabsContent>

    {/* 历史记录 */}
    <TabsContent value="history">
      <HistoryPanel />
    </TabsContent>
  </Tabs>
</RightPanel>
```

#### 属性面板（PropertyPanel）

```tsx
// 当选中一个镜头时，显示其属性
<PropertyPanel>
  {/* 分组 1：基本信息 */}
  <PropertySection title="基本信息">
    <FormField label="镜号">
      <Input value={shot.number} readOnly />
    </FormField>
    <FormField label="画面描述">
      <Textarea 
        value={shot.description}
        onChange={handleDescriptionChange}
        rows={3}
      />
    </FormField>
    <FormField label="时长">
      <NumberInput 
        value={shot.duration}
        onChange={handleDurationChange}
        min={2}
        max={15}
        suffix="秒"
      />
    </FormField>
  </PropertySection>

  {/* 分组 2：角色与场景 */}
  <PropertySection title="角色与场景">
    <FormField label="角色">
      <CharacterSelect 
        value={shot.characters}
        onChange={handleCharactersChange}
        multiple
      />
    </FormField>
    <FormField label="场景">
      <LocationSelect 
        value={shot.location}
        onChange={handleLocationChange}
      />
    </FormField>
  </PropertySection>

  {/* 分组 3：镜头语言 */}
  <PropertySection title="镜头语言">
    <FormField label="景别">
      <Select value={shot.shotSize} onChange={handleShotSizeChange}>
        <option value="close-up">特写</option>
        <option value="medium">中景</option>
        <option value="full">全景</option>
        <option value="wide">远景</option>
      </Select>
    </FormField>
    <FormField label="运镜">
      <Select value={shot.movement} onChange={handleMovementChange}>
        <option value="static">静止</option>
        <option value="pan">摇镜</option>
        <option value="zoom">推拉</option>
        <option value="dolly">移动</option>
      </Select>
    </FormField>
  </PropertySection>

  {/* 分组 4：生成参数 */}
  <PropertySection title="生成参数" collapsible>
    <FormField label="候选数量">
      <NumberInput 
        value={shot.candidateCount}
        onChange={handleCandidateCountChange}
        min={1}
        max={4}
      />
    </FormField>
    <FormField label="参考图">
      <ReferenceImagePicker 
        value={shot.referenceImages}
        onChange={handleReferenceImagesChange}
      />
    </FormField>
  </PropertySection>
</PropertyPanel>
```

#### 候选面板（CandidatesPanel）

```tsx
// 显示当前镜头的所有候选版本
<CandidatesPanel>
  <div className="candidates-header">
    <h3>候选版本 ({candidates.length})</h3>
    <Button variant="ghost" size="sm" onClick={handleGenerateMore}>
      <Plus size={14} />
      <span>生成更多</span>
    </Button>
  </div>

  <div className="candidates-grid">
    {candidates.map(candidate => (
      <CandidateCard 
        key={candidate.id}
        candidate={candidate}
        selected={candidate.id === shot.selectedCandidateId}
        onSelect={() => handleSelectCandidate(candidate.id)}
      >
        {/* 预览图 */}
        <div className="candidate-preview">
          <img src={candidate.thumbnail} alt="" />
          {candidate.id === shot.selectedCandidateId && (
            <div className="candidate-badge">
              <CheckCircle size={14} />
              <span>已采用</span>
            </div>
          )}
        </div>

        {/* 操作按钮 */}
        <div className="candidate-actions">
          <IconButton 
            size="sm" 
            variant={candidate.id === shot.selectedCandidateId ? "primary" : "ghost"}
            onClick={() => handleSelectCandidate(candidate.id)}
          >
            {candidate.id === shot.selectedCandidateId ? (
              <>
                <CheckCircle size={14} />
                <span>已采用</span>
              </>
            ) : (
              <>
                <Check size={14} />
                <span>采用</span>
              </>
            )}
          </IconButton>
          <IconButton size="sm" variant="ghost">
            <Download size={14} />
          </IconButton>
          <IconButton size="sm" variant="ghost">
            <Trash2 size={14} />
          </IconButton>
        </div>
      </CandidateCard>
    ))}
  </div>
</CandidatesPanel>
```

---

### 2.6 时间线（Timeline）

#### 布局（可展开/收起，默认 240px 高）

```tsx
<Timeline height={timelineHeight}>
  {/* 顶部：控制栏 */}
  <TimelineControls>
    {/* 左侧：播放控制 */}
    <div className="timeline-playback">
      <IconButton size="sm" onClick={handlePlayPause}>
        {isPlaying ? <Pause size={18} /> : <Play size={18} />}
      </IconButton>
      <span className="timeline-timecode">
        {formatTime(currentTime)} / {formatTime(duration)}
      </span>
    </div>

    {/* 中间：缩放控制 */}
    <div className="timeline-zoom">
      <IconButton size="sm" onClick={handleZoomOut}>
        <ZoomOut size={16} />
      </IconButton>
      <Slider 
        value={timelineZoom}
        onChange={setTimelineZoom}
        min={0.1}
        max={10}
        step={0.1}
      />
      <IconButton size="sm" onClick={handleZoomIn}>
        <ZoomIn size={16} />
      </IconButton>
    </div>

    {/* 右侧：工具 */}
    <div className="timeline-tools">
      <SegmentedControl value={tool} onChange={setTool}>
        <SegmentedItem value="select">
          <MousePointer size={14} />
        </SegmentedItem>
        <SegmentedItem value="cut">
          <Scissors size={14} />
        </SegmentedItem>
        <SegmentedItem value="trim">
          <Move size={14} />
        </SegmentedItem>
      </SegmentedControl>
    </div>
  </TimelineControls>

  {/* 主体：轨道区域 */}
  <TimelineTracks>
    {/* 视频轨 */}
    <Track label="视频" type="video">
      {videoClips.map(clip => (
        <Clip 
          key={clip.id}
          clip={clip}
          startTime={clip.startTime}
          duration={clip.duration}
          onResize={handleClipResize}
          onMove={handleClipMove}
        />
      ))}
    </Track>

    {/* 音频轨（配音） */}
    <Track label="配音" type="audio">
      {audioClips.map(clip => (
        <Clip 
          key={clip.id}
          clip={clip}
          startTime={clip.startTime}
          duration={clip.duration}
          waveform={clip.waveform}
        />
      ))}
    </Track>

    {/* 音乐轨 */}
    <Track label="音乐" type="audio">
      {musicClips.map(clip => (
        <Clip 
          key={clip.id}
          clip={clip}
          startTime={clip.startTime}
          duration={clip.duration}
        />
      ))}
    </Track>

    {/* 字幕轨 */}
    <Track label="字幕" type="caption">
      {captionClips.map(clip => (
        <Caption 
          key={clip.id}
          clip={clip}
          startTime={clip.startTime}
          duration={clip.duration}
          text={clip.text}
        />
      ))}
    </Track>
  </TimelineTracks>
</Timeline>
```

---

## 第三部分：交互设计

### 3.1 快捷键系统

#### 全局快捷键

| 快捷键 | 功能 | 说明 |
|-------|------|------|
| `⌘S` / `Ctrl+S` | 保存 | 保存当前项目 |
| `⌘Z` / `Ctrl+Z` | 撤销 | 撤销上一步操作 |
| `⌘⇧Z` / `Ctrl+Shift+Z` | 重做 | 重做上一步撤销 |
| `⌘C` / `Ctrl+C` | 复制 | 复制选中的镜头 |
| `⌘V` / `Ctrl+V` | 粘贴 | 粘贴镜头 |
| `⌘A` / `Ctrl+A` | 全选 | 选中所有镜头 |
| `Delete` / `Backspace` | 删除 | 删除选中的镜头 |
| `Space` | 播放/暂停 | 预览播放 |
| `⌘E` / `Ctrl+E` | 导出 | 导出成片 |
| `⌘/` / `Ctrl+/` | 快捷键面板 | 显示所有快捷键 |

#### 画布快捷键

| 快捷键 | 功能 | 说明 |
|-------|------|------|
| `⌘+` / `Ctrl++` | 放大 | 画布放大 |
| `⌘-` / `Ctrl+-` | 缩小 | 画布缩小 |
| `⌘0` / `Ctrl+0` | 适应 | 画布适应窗口 |
| `1` | 卡片视图 | 切换到卡片视图 |
| `2` | 时间线视图 | 切换到时间线视图 |
| `3` | 剧本视图 | 切换到剧本视图 |
| `N` | 新建镜头 | 添加新镜头 |
| `G` | 生成 | 生成选中镜头 |
| `Enter` | 编辑 | 进入编辑模式 |
| `Esc` | 取消 | 取消编辑/取消选择 |

#### 时间线快捷键

| 快捷键 | 功能 | 说明 |
|-------|------|------|
| `J` | 倒放 | 时间线倒放 |
| `K` | 暂停 | 时间线暂停 |
| `L` | 快进 | 时间线快进 |
| `I` | 入点 | 标记入点 |
| `O` | 出点 | 标记出点 |
| `C` | 剪切 | 在播放头位置剪切 |
| `[` | 跳到入点 | 播放头跳到入点 |
| `]` | 跳到出点 | 播放头跳到出点 |
| `,` | 上一帧 | 播放头后退一帧 |
| `.` | 下一帧 | 播放头前进一帧 |

---

### 3.2 拖拽交互

#### 支持的拖拽操作

1. **角色库 → 画布**
   - 从右侧角色库拖拽角色到分镜卡片
   - 自动将角色添加到该镜头的角色列表

2. **场景库 → 画布**
   - 拖拽场景到分镜卡片
   - 自动更新该镜头的场景

3. **素材库 → 时间线**
   - 拖拽视频/音频素材到时间线
   - 自动创建新的片段

4. **分镜卡片 → 时间线**
   - 拖拽分镜卡片到时间线
   - 在指定位置插入该镜头的视频片段

5. **时间线片段重排**
   - 拖拽片段改变顺序
   - 拖拽片段边缘调整时长

#### 拖拽反馈

```tsx
// 拖拽时的视觉反馈
<DragPreview>
  {/* 半透明预览 */}
  <div className="drag-preview" style={{ opacity: 0.8 }}>
    <img src={item.thumbnail} />
    <span>{item.name}</span>
  </div>
</DragPreview>

// 放置目标高亮
<DropZone highlighted={isDragOver}>
  {/* 虚线边框 + 背景色变化 */}
</DropZone>
```

---

### 3.3 批量操作

#### 多选模式

```tsx
// 按住 Shift 连续选择
// 按住 ⌘/Ctrl 单个添加/移除

<SelectionToolbar visible={selectedCount > 0}>
  <span>{selectedCount} 个镜头已选中</span>
  <Separator orientation="vertical" />
  <Button variant="ghost" size="sm" onClick={handleBatchGenerate}>
    <Wand2 size={14} />
    <span>批量生成</span>
  </Button>
  <Button variant="ghost" size="sm" onClick={handleBatchDelete}>
    <Trash2 size={14} />
    <span>删除</span>
  </Button>
  <Button variant="ghost" size="sm" onClick={handleBatchExport}>
    <Download size={14} />
    <span>导出</span>
  </Button>
  <Button variant="ghost" size="sm" onClick={handleClearSelection}>
    <X size={14} />
    <span>取消选择</span>
  </Button>
</SelectionToolbar>
```

---

### 3.4 上下文菜单（右键菜单）

#### 分镜卡片右键菜单

```tsx
<ContextMenu>
  <ContextMenuItem onClick={handleGenerate}>
    <Wand2 size={14} />
    <span>生成</span>
    <Kbd>G</Kbd>
  </ContextMenuItem>
  <ContextMenuItem onClick={handleRegenerate}>
    <RefreshCw size={14} />
    <span>重新生成</span>
  </ContextMenuItem>
  <ContextMenuSeparator />
  <ContextMenuItem onClick={handleCopy}>
    <Copy size={14} />
    <span>复制</span>
    <Kbd>⌘C</Kbd>
  </ContextMenuItem>
  <ContextMenuItem onClick={handleDuplicate}>
    <Files size={14} />
    <span>复制镜头</span>
  </ContextMenuItem>
  <ContextMenuSeparator />
  <ContextMenuItem onClick={handleDelete} destructive>
    <Trash2 size={14} />
    <span>删除</span>
    <Kbd>Del</Kbd>
  </ContextMenuItem>
</ContextMenu>
```

---

## 第四部分：技术实现

### 4.1 前端架构

#### 技术栈

```json
{
  "framework": "React 19",
  "bundler": "Vite 6",
  "styling": "Tailwind CSS 4",
  "ui": "Radix UI (headless)",
  "state": "Zustand + Immer",
  "canvas": "自研画布（基于 CSS Grid + Transform）",
  "timeline": "@orafo/timeline-core（自研）",
  "drag": "dnd-kit",
  "virtualization": "react-window",
  "animation": "Framer Motion"
}
```

#### 目录结构

```
web/
├── components/
│   ├── drama-studio/          # 短剧工作台
│   │   ├── layout/
│   │   │   ├── DramaStudioLayout.tsx
│   │   │   ├── TopBar.tsx
│   │   │   ├── LeftNav.tsx
│   │   │   ├── RightPanel.tsx
│   │   │   └── Timeline.tsx
│   │   ├── canvas/
│   │   │   ├── ShotCard.tsx
│   │   │   ├── CanvasGrid.tsx
│   │   │   └── CanvasToolbar.tsx
│   │   ├── property-panel/
│   │   │   ├── PropertyPanel.tsx
│   │   │   ├── CandidatesPanel.tsx
│   │   │   └── LibraryPanel.tsx
│   │   └── timeline/
│   │       ├── TimelineTrack.tsx
│   │       ├── TimelineClip.tsx
│   │       └── TimelinePlayhead.tsx
│   ├── manga-editor/          # 漫剧编辑器
│   │   └── ...
│   └── ui/                    # 通用 UI 组件
│       ├── button.tsx
│       ├── input.tsx
│       └── ...
├── lib/
│   ├── drama/                 # 短剧业务逻辑
│   │   ├── store.ts           # Zustand store
│   │   ├── types.ts
│   │   └── utils.ts
│   └── orafo/                 # ORAFO API 适配层
│       ├── http.ts
│       ├── repository.ts
│       └── production.ts
└── app/
    └── drama-studio/
        └── [seriesId]/
            └── [episodeId]/
                └── page.tsx
```

---

### 4.2 状态管理（Zustand）

#### DramaStudioStore

```typescript
// lib/drama/store.ts
import { create } from 'zustand';
import { immer } from 'zustand/middleware/immer';

type DramaStudioState = {
  // 系列信息
  series: Series | null;
  currentEpisode: Episode | null;
  
  // 画布状态
  view: 'cards' | 'timeline' | 'script';
  zoom: number;
  selectedShots: string[];
  
  // 时间线状态
  isPlaying: boolean;
  currentTime: number;
  timelineZoom: number;
  
  // 右侧面板
  rightPanelTab: 'properties' | 'candidates' | 'library' | 'history';
  
  // Actions
  setView: (view: DramaStudioState['view']) => void;
  setZoom: (zoom: number) => void;
  selectShot: (id: string, append?: boolean) => void;
  deselectShot: (id: string) => void;
  clearSelection: () => void;
  playPause: () => void;
  seek: (time: number) => void;
};

export const useDramaStudio = create<DramaStudioState>()(
  immer((set) => ({
    series: null,
    currentEpisode: null,
    view: 'cards',
    zoom: 1,
    selectedShots: [],
    isPlaying: false,
    currentTime: 0,
    timelineZoom: 1,
    rightPanelTab: 'properties',
    
    setView: (view) => set((state) => { state.view = view; }),
    setZoom: (zoom) => set((state) => { state.zoom = zoom; }),
    
    selectShot: (id, append = false) => set((state) => {
      if (append) {
        if (!state.selectedShots.includes(id)) {
          state.selectedShots.push(id);
        }
      } else {
        state.selectedShots = [id];
      }
    }),
    
    deselectShot: (id) => set((state) => {
      state.selectedShots = state.selectedShots.filter(s => s !== id);
    }),
    
    clearSelection: () => set((state) => { state.selectedShots = []; }),
    
    playPause: () => set((state) => { state.isPlaying = !state.isPlaying; }),
    
    seek: (time) => set((state) => { state.currentTime = time; }),
  }))
);
```

---

### 4.3 性能优化

#### 1. 虚拟滚动（大量分镜卡片）

```tsx
import { FixedSizeGrid } from 'react-window';

function CanvasGrid({ shots, zoom }) {
  const CARD_WIDTH = 240 * zoom;
  const CARD_HEIGHT = (240 * 9/16 + 120) * zoom;
  const GAP = 16 * zoom;
  
  const columnCount = Math.floor(
    (containerWidth - GAP) / (CARD_WIDTH + GAP)
  );
  const rowCount = Math.ceil(shots.length / columnCount);
  
  return (
    <FixedSizeGrid
      columnCount={columnCount}
      columnWidth={CARD_WIDTH + GAP}
      height={containerHeight}
      rowCount={rowCount}
      rowHeight={CARD_HEIGHT + GAP}
      width={containerWidth}
    >
      {({ columnIndex, rowIndex, style }) => {
        const index = rowIndex * columnCount + columnIndex;
        if (index >= shots.length) return null;
        
        return (
          <div style={style}>
            <ShotCard shot={shots[index]} />
          </div>
        );
      }}
    </FixedSizeGrid>
  );
}
```

#### 2. 懒加载缩略图

```tsx
import { useState, useEffect, useRef } from 'react';

function LazyImage({ src, alt }) {
  const [isLoaded, setIsLoaded] = useState(false);
  const [isInView, setIsInView] = useState(false);
  const imgRef = useRef<HTMLImageElement>(null);
  
  useEffect(() => {
    const observer = new IntersectionObserver(
      ([entry]) => {
        if (entry.isIntersecting) {
          setIsInView(true);
          observer.disconnect();
        }
      },
      { rootMargin: '200px' }  // 提前 200px 加载
    );
    
    if (imgRef.current) {
      observer.observe(imgRef.current);
    }
    
    return () => observer.disconnect();
  }, []);
  
  return (
    <img
      ref={imgRef}
      src={isInView ? src : undefined}
      alt={alt}
      onLoad={() => setIsLoaded(true)}
      className={isLoaded ? 'opacity-100' : 'opacity-0'}
      style={{ transition: 'opacity 0.3s' }}
    />
  );
}
```

#### 3. 时间线渲染优化

```tsx
// 只渲染可见区域的片段
function TimelineTrack({ clips, viewportStart, viewportEnd }) {
  const visibleClips = useMemo(() => {
    return clips.filter(clip => 
      clip.startTime < viewportEnd && 
      clip.endTime > viewportStart
    );
  }, [clips, viewportStart, viewportEnd]);
  
  return (
    <div className="timeline-track">
      {visibleClips.map(clip => (
        <TimelineClip key={clip.id} clip={clip} />
      ))}
    </div>
  );
}
```

---

### 4.4 快捷键实现

```tsx
import { useEffect } from 'react';
import { useHotkeys } from 'react-hotkeys-hook';

function DramaStudioLayout() {
  const { playPause, seek, setView } = useDramaStudio();
  
  // 播放/暂停
  useHotkeys('space', (e) => {
    e.preventDefault();
    playPause();
  });
  
  // 视图切换
  useHotkeys('1', () => setView('cards'));
  useHotkeys('2', () => setView('timeline'));
  useHotkeys('3', () => setView('script'));
  
  // 撤销/重做
  useHotkeys('mod+z', () => {
    // 撤销逻辑
  });
  useHotkeys('mod+shift+z', () => {
    // 重做逻辑
  });
  
  // ... 其他快捷键
}
```

---

## 第五部分：漫剧编辑器（Manga Editor）

### 5.1 布局差异（相比短剧工作台）

```
┌─────────────────────────────────────────────────────────┐
│ TopBar                                                  │
├──────┬──────────────────────────────────────────┬───────┤
│      │                                          │       │
│      │      Page Canvas (页面画布)               │       │
│ Left │      ├─ Panel 1 (格子 1)                 │ Right │
│ Nav  │      ├─ Panel 2 (格子 2)                 │ Panel │
│      │      ├─ Panel 3 (格子 3)                 │       │
│      │      └─ ...                              │       │
│      │                                          │       │
├──────┴──────────────────────────────────────────┴───────┤
│ PageStrip (页条：横向滑动的页面缩略图)                  │
└─────────────────────────────────────────────────────────┘
```

**核心差异：**
1. **画布**：从"分镜卡片网格"变为"漫画页面"（竖屏长图）
2. **底部**：从"时间线"变为"页条"（所有页面的缩略图）
3. **右侧面板**：增加"分格工具"、"气泡工具"、"拟声字工具"

### 5.2 页面画布（Page Canvas）

```tsx
<PageCanvas aspectRatio="9:16">
  {/* 页面背景 */}
  <PageBackground color="#FFFFFF" />
  
  {/* 分格层（Panels） */}
  <PanelLayer>
    {page.panels.map(panel => (
      <Panel 
        key={panel.id}
        layout={panel.layout}  // {x, y, width, height}
        content={panel.content}
        border={panel.border}
      >
        {/* 格子内的图像 */}
        <PanelImage src={panel.image} />
        
        {/* 气泡层 */}
        {panel.bubbles.map(bubble => (
          <SpeechBubble 
            key={bubble.id}
            position={bubble.position}
            type={bubble.type}  // 'speech' | 'thought' | 'narration'
            text={bubble.text}
          />
        ))}
        
        {/* 拟声字层 */}
        {panel.soundEffects.map(sfx => (
          <SoundEffect 
            key={sfx.id}
            position={sfx.position}
            text={sfx.text}
            style={sfx.style}  // 字体、大小、颜色、描边
          />
        ))}
      </Panel>
    ))}
  </PanelLayer>
</PageCanvas>
```

---

## 第六部分：实施路线图

### Phase 1：R3（2027 Q2）

**目标**：基础短剧工作台可用

| 功能 | 优先级 | 工作量 |
|-----|-------|--------|
| 顶栏 + 左侧导航 | ⭐⭐⭐⭐⭐ | 3 天 |
| 分镜卡片视图 | ⭐⭐⭐⭐⭐ | 5 天 |
| 右侧属性面板 | ⭐⭐⭐⭐⭐ | 3 天 |
| 候选面板 | ⭐⭐⭐⭐ | 2 天 |
| 基础时间线 | ⭐⭐⭐⭐ | 5 天 |
| 快捷键系统 | ⭐⭐⭐ | 2 天 |
| 拖拽交互 | ⭐⭐⭐ | 3 天 |

**总计：约 23 天（1 人月）**

### Phase 2：R4（2027 Q3）

**目标**：专业功能 + 漫剧编辑器

| 功能 | 优先级 | 工作量 |
|-----|-------|--------|
| 批量生成队列 | ⭐⭐⭐⭐⭐ | 5 天 |
| 版本对比 | ⭐⭐⭐⭐ | 3 天 |
| 时间线高级编辑 | ⭐⭐⭐⭐ | 5 天 |
| 漫剧页面画布 | ⭐⭐⭐⭐ | 7 天 |
| 分格工具 | ⭐⭐⭐⭐ | 4 天 |
| 气泡工具 | ⭐⭐⭐ | 3 天 |
| 拟声字工具 | ⭐⭐⭐ | 2 天 |

**总计：约 29 天（1.5 人月）**

---

## 总结：设计原则 checklist

设计任何新界面时，检查是否符合以下原则：

- [ ] **炭灰分层**：背景色从深到浅的五层灰，视觉层次清晰
- [ ] **作品中心**：创作内容占据画布中心，工具环绕四周
- [ ] **紧凑高效**：去掉冗余装饰，间距统一（4px 网格）
- [ ] **专业交互**：支持快捷键、拖拽、批量操作
- [ ] **性能优先**：虚拟滚动、懒加载、只渲染可见区域
- [ ] **响应式**：适配 1920×1080 到 1280×720 的常见分辨率
- [ ] **可访问性**：键盘导航、焦点环、屏幕阅读器支持

---

> 文档结束。如需进一步讨论某个组件的实现细节，请随时联系。
