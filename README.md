# ORAFO 影像创作平台

参考 OiiOii 的输入与画布体验，制作的中文 AI 影像创作前端。采用中性黑色工作区、克制的浅绿色操作提示与以作品为主的展示。

## 已实现

- 以创作输入为中心的首页，行业分类、风格和画幅选择、参考图上传，Ctrl / Cmd + Enter 直接进入创作。
- 最近项目横向列表、精选灵感展示与自由画布快捷入口。
- 项目列表、搜索、分类、收藏、重命名、复制、删除。
- 灵感广场、风格筛选、创意详情、复制描述、从灵感新建项目。
- 素材库、图片上传、按类别筛选、素材用于创作。
- 全屏自由画布，拖动镜头标题移动节点，空格或手型工具平移；滚轮平移、Ctrl / Cmd + 滚轮缩放。
- 浮动镜头编辑面板、参考画面与助手入口，分镜顺序面板支持拖动和按钮排序。播放顺序与节点位置独立保存。
- 故事设定、视觉风格、画幅、镜头描述、运镜与时长编辑。
- 示例生成进度、创作需求补充、静帧序列预览、JSON 项目导出。
- 响应式布局，手机侧栏与浮动工具适配。

## 运行

Node.js >= 22.13，推荐 Node.js 24。

```sh
npm run install:ci
npm run dev
```

默认访问 http://localhost:5173 或 http://localhost:5173/studio。

```sh
npx tsc --noEmit
node scripts/test-studio.mjs
npm run build
```

Windows 如遇系统 npm 启动脚本错误，可通过 Node 直接调用本机 npm-cli.js。

## 架构

React 19 + TypeScript + Vinext/Vite + Tailwind CSS 4 + Radix UI。

- `app/page.tsx`：首页、项目、灵感、素材与应用状态。
- `components/studio-home.tsx`：创作输入、最近项目与精选灵感。
- `components/workbench.tsx`：分镜编辑、序列预览与项目导出。
- `lib/studio.ts`：数据结构、画布布局、种子项目、排序与本机草稿序列化。
- `app/globals.css`：产品主题、布局与响应式样式。
- `public/images/SOURCES.md`：参考图片来源与作者信息。

## 当前边界

这是前端演示。未接入真实图片 / 视频 / 音频生成、用户登录、计费、云端存储和多人协作。演示生成使用已提供的示例素材，预览播放的是静态分镜序列。Pro 介绍为说明性界面。

项目保存在当前浏览器的 localStorage。引用图片去重保存；上传文件上限 2 MB。新上传素材仅保留在当前会话，被项目使用后会随草稿保存。存储失败有明确提示，可从工作台导出 JSON。清除浏览器数据会删除本机草稿；当前版本暂不支持 JSON 导入。

页面对支持 WebMCP 的浏览器提供 `list_local_projects` 与 `create_local_project`，复用同一项目状态与创建逻辑。当前环境未提供可验证的 WebMCP 浏览器上下文，因此不声称该扩展已完成浏览器契约验证。

图片来自 Unsplash，灵感卡片标题、作者名与创意描述为界面示例，不代表真实用户作品；真实图片作者见素材来源文件。
