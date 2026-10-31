/** Actual component fixture; callbacks record locally and never create a project or Run. */
import { useState } from 'react';
import { createRoot } from 'react-dom/client';
import { CanvasStart } from '../components/canvas/canvas-start';
import { CanvasAddMenu, CanvasProjectBar, CanvasToolDock, CanvasZoom } from '../components/canvas/canvas-chrome';
import { CameraButton, MovementPicker, RecipeButton } from '../components/canvas/node-look';
import { CanvasIcon, CanvasMotionIcon, motionDefinitions } from '../components/canvas/canvas-icons';
import type { CanvasIconName } from '../components/canvas/canvas-icons';
import { TooltipProvider } from '../components/ui/tooltip';
import '../app/globals.css';
import '../components/canvas/workspace-shell.css';
import '../components/canvas/canvas-tokens.css';
import '../components/canvas/canvas-surfaces.css';
import './canvas-icon-review.css';
import { BRAND_EN } from '../lib/brand';

const tools: CanvasIconName[] = ['ImageTransform', 'ImageUpscale', 'FirstLastFrame', 'ExtractFrame', 'Repaint', 'RemoveCaptions', 'AudioSpeed', 'AudioSplit', 'AudioCut', 'AudioSeparate', 'Reference', 'ManualPermission'];
function Review() {
 const [receipt, setReceipt] = useState('所有操作仅用于组件预览，不调用生成。');
 const [title, setTitle] = useState('图标设计预览');
 const [tool, setTool] = useState<'select'|'hand'>('select');
 const [value, setValue] = useState('');
 const [movement, setMovement] = useState('固定');
 const record = (value: string) => () => setReceipt(`已触发：${value}（仅本页回调）`);
 return <TooltipProvider><main className="icon-review workspace-v2 canvas-surface">
  <header className="review-heading"><p>{BRAND_EN} · 图标设计</p><h1>放回画布，看每个动作。</h1><p>这里使用实际入口、菜单与摄影控件。图稿和界面共用路径，设计仍待评阅。</p><a href="/docs/design/icons/2026-10-21/index.html">查看完整图稿与尺寸</a></header>
  <section className="review-start"><CanvasStart onImage={record('图片生成')} onVideo={record('视频生成')} onAudio={record('音频生成')} onScript={record('剧本生成')} onEdit={record('智能剪辑')} /></section>
  <section className="review-context"><div className="review-menu"><h2>添加节点</h2><CanvasAddMenu onPick={action => setReceipt(`已选择：${action}（仅本页回调）`)} onClose={record('关闭菜单')} /></div><div className="review-detail"><h2>工程与画布</h2><div className="review-project"><CanvasProjectBar title={title} onTitle={setTitle} onBack={record('返回')} onSettings={record('设置')} onModules={record('制作')} onArrange={record('整理')} onUndo={record('撤销')} onRedo={record('重做')} canUndo canRedo={false} onGenerateEmpty={record('生成空画面')} onHelp={record('快捷键')} onTutorial={record('教程')} onImport={record('导入')} onExport={record('导出')} /></div><div className="review-dock"><CanvasToolDock tool={tool} onTool={setTool} onAdd={record('添加节点')} /><CanvasZoom zoom={100} onZoom={delta => setReceipt(`缩放回调：${delta}`)} onFit={record('适应全部画面')} /></div><h2>节点工具</h2><div className="review-tools">{tools.map(name => <div key={name}><CanvasIcon name={name} size={20}/><span>{name === 'AudioSeparate' ? '音视频分离' : name === 'ManualPermission' ? '手动生成' : name === 'Reference' ? '引用' : name === 'Repaint' ? '局部重绘' : name === 'ImageUpscale' ? '高清' : name === 'ImageTransform' ? '图生图' : name === 'FirstLastFrame' ? '首尾帧' : name === 'ExtractFrame' ? '静帧提取' : name === 'RemoveCaptions' ? '去字幕' : name === 'AudioSpeed' ? '变速' : name === 'AudioSplit' ? '智能切分' : '自定义切分'}</span></div>)}</div><h2>摄影与画面</h2><div className="review-photography"><CameraButton value={value} limit={2000} onChange={setValue}/><RecipeButton value={value} limit={2000} onChange={setValue}/><MovementPicker movement={movement} onMovement={setMovement}/></div><p className="review-note">摄影选项仍只按原逻辑写入本页描述。{value}</p></div></section>
  <section className="review-motions"><h2>不同机制，分别表达</h2><div>{Object.entries(motionDefinitions).map(([glyph, definition]) => <figure key={glyph}><CanvasMotionIcon glyph={glyph} size={32}/><figcaption>{definition.label}</figcaption></figure>)}</div></section><output aria-label="预览回调记录">{receipt}</output>
 </main></TooltipProvider>;
}
document.body.style.overflow = 'auto';
createRoot(document.getElementById('root')!).render(<Review/>);
