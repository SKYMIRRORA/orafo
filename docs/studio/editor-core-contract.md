# 编辑器与时间线核心契约

## 模块入口

- `packages/editor-core/src/index.ts`，领域传输类型、画布投影、个人 WorkContext、选择、相机、交互状态、命令构造和条件逆操作。
- `packages/timeline-core/src/index.ts`，整数时间、有理数帧率、非破坏编辑、使用实例替换预览、字幕序列化和 RenderPlan 编译。

模块不引用 React、React Flow、DOM 节点或 Go 运行状态。服务端仍是身份、权限、修订、命令去重和持久事实的权威。客户端检查用于在写入前展示可解释的预览，服务端须在事务内重新检查。

## 工作室集成

```ts
import { ProjectionStore, projectBoard, createCommand, freezeScope } from '../packages/editor-core/src/index.ts';

const store = new ProjectionStore(await api.project(projectId));
// React: useSyncExternalStore(store.subscribe, store.getSnapshot)
const items = projectBoard(store.getSnapshot());
// React Flow node.id = item.placement.id; entity identity = item.entity.id.
// Loading a new server snapshot never changes camera, selection or submitted scope.
store.replace(await api.project(projectId));

const frozen = freezeScope(workContext, selectedEntityIds, store.getSnapshot().entities, selectedUsageIds);
const command = createCommand({
  project: store.getSnapshot().project,
  actor: authenticatedActor,
  type: 'entity.update',
  scope: frozen,
  expectedRevisions: { [entity.id]: entity.revision },
  payload: { id: entity.id, title: '修订标题' },
});
await api.command(command);
```

`freezeScope` 返回副本并深冻结。换选区、换 Take、移动镜头卡都不能改动既有任务目标。像素区域选区保存源 Take、源版本和像素坐标；没有映射时换 Take 清除当前有效选区并保留草稿引用。

`ProjectionStore.apply` 接收对象补丁，按事件 ID 去重、按对象修订拒绝旧补丁。收到自己的命令回声只更新投影和确认去重状态，不能重新执行命令。`subscribe(listener, id)` 支持对象订阅；`subscribe(listener)` 订阅整个投影。拖动瞬态位置与相机属于适配器个人状态。

## 时间与替换

时间点和时长都是安全整数 tick。`timebase` 表示每秒 tick 数，帧率和速度用 `{numerator, denominator}`。现阶段传输默认 1000 tick/s；高精度场景可用 90000，不累加浮点秒。

每个 `Clip.id` 是一次使用身份。同一对象或 Take 可被多个 Clip 使用，选择新 Take 不自动改任何 Clip。替换要列出目标 usage ID 和源时间对应证据。

```ts
const plan = createClipReplacementPlan({
  timeline,
  clips,
  usageIds: ['ending-shot-use'],
  oldTakeId: 'take-old',
  newTakeId: 'take-new',
  newDurationTick: 3000,
  mapping: {
    oldTimebase: 1000,
    newTimebase: 1000,
    evidence: '已核对旧源 5–8 秒与新源 0–3 秒为同一内容',
    segments: [{ oldStartTick: 5000, oldEndTick: 8000, newStartTick: 0, newEndTick: 3000 }],
  },
});
// plan.status === 'ready' means local alignment checks passed, not server authorization.
const preview = applyClipReplacementPlan(plan, currentTimeline, currentClips);
```

替换保持时间线区间、轨道、Clip 与 Timeline 锚点；源时间关键帧分别映射。缺少映射、非单调/缺段、需要变速曲线或转场余量不足时返回具体问题。当前目标 Clip 已被手动修改时应用报冲突；别处音乐或重复镜头保持当前值。

## 已验证与限制

执行 `node --experimental-strip-types --test rebuild/packages/editor-core/test/core.test.ts rebuild/packages/timeline-core/test/timeline.test.ts`。单元证据覆盖投影独立、冻结作用域、相机变换、IME/取消、条件撤销、命令恢复 ID、时间换算、剪辑和替换冲突。

这些测试不能替代整个创作旅程、真实模型输出、音画合成、目标浏览器或性能验收。RenderPlan 目前是可验证的编译契约；专业图形/嵌套/多机片段、复杂变速、转场曲线、完整混音自动化仍需专门类型和执行适配。核心编辑函数提供纯预览，只有服务端支持的命令才可以在产品内开放写入入口。

`compileRenderPlan` 对最终输出中的占位段报错，预演允许带警示。单个素材播放器不能承担多轨 RenderPlan 合成。浏览器预览与媒体 worker 必须消费相同冻结版本并以采样证据核验一致性。
