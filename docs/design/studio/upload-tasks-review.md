# S01 上传与原件恢复设计评审

日期：2026-09-16。范围为大文件上传任务、恢复与完成核验，不代表 PF18 全部素材管理能力完成。

## 参考研究

- [Uppy Dashboard](https://uppy.io/docs/dashboard/)：参考逐文件任务、真实确认进度、暂停/恢复/取消的区别，以及完成后素材链接。未接入远程网盘、批量选中等能力不显示对应入口。
- [tus resumable protocol](https://tus.io/protocols/resumable-upload)：参考先查询服务端状态再恢复、校验失败不得改变已确认内容。实现为 ORAFO 固定分片接口，不宣称兼容 tus。

## 生成与自审

使用内置 imagegen。提示词保存于 prompts/upload-tasks-*.txt。

| 设计稿 | 自审结果 |
|---|---|
| generated/upload-tasks-desktop-v1.png | 旧稿未采用；空间占用数值、筛选状态和处理阶段需纠正。 |
| generated/upload-tasks-desktop-v2.png | 通过。真实列表筛选、逐项操作、详情和独立处理阶段。代码严格按字节算 meter，生成图的像素比例仅作视觉参考。 |
| generated/upload-tasks-states-v1.png | 通过。断网、刷新、原件不符、完成回执丢失、探测失败、取消分别有可执行解释。100% 仅指传输完成。 |
| generated/upload-tasks-mobile-v1.png | 拒绝。筛选选中“进行中”却列完成项，额外生成无后端能力的批量选框。 |
| generated/upload-tasks-mobile-v2.png | 通过。改为全部筛选，移除选框。390px 实现保持单列、44px 目标及底部详情，不照搬画稿外框尺寸。 |

## 冻结行为与实现门槛

- 原件整体 SHA-256 与大小冻结；每分片独立 SHA-256、序号、大小。重传相同片幂等，不同内容拒绝。
- 刷新不能持有浏览器 File，提示重新选同原件；全件校验一致才续传，不能仅凭文件名或大小。
- 完成接口仅处理同一会话，命令与 Asset/Take 身份确定性，重复完成或丢回执后查询不创建新素材。
- 暂停只停止客户端发新片；取消需服务器确认，不把断网时本地点击显示为服务端已取消。
- 上传字节完成、完整性校验、媒体探测与素材可用分开。所有成功来自服务器确认。
- 限制默认 image 50 MiB、audio 500 MiB、video 2 GiB；存储配额使用实际已存与待完成预留。
- 已完成只提供查看对象，保留候选，不替换采用版本；未完成过期后可清理临时数据，不能删已登记原件。
- root 已亲看桌面 v2、状态 v1、手机 v2 并条件放行：占用比例按服务器字节算；进行中包含暂停和待文件；关闭、取消和未知结果分别处理；旧上传已登记 assets 计入总空间。随后才实现 UI。

## 实现与验证进展

- 独立 `UploadTasks`、按账户/项目/方案隔离的 IndexedDB 上传意图、Worker 增量 SHA-256、同原件恢复、单文件进度与手机详情已实现。面板关闭说明明确暂停本窗口文件传输，服务端已开始的校验继续。
- 真实 PostgreSQL + SeaweedFS 四组集成验证通过，原始 JSONL 在 `../evidence/resumable-uploads/backend-tests.jsonl`。涵盖并发三次完成、API 重建、完整回执丢失、分片冲突、原件 hash、配额、过期、权限撤销与媒体伪装。
- 101 MiB WAV 通过实际 ffprobe；删除此测试的本地分片目录后，从 SeaweedFS 重新恢复完成，不依赖缓存。测试使用独立 schema/bucket 并清理。
- root 代码复审指出状态数据库写入错误被丢弃，已修复。真实 PG trigger 注入 `checking/cancelled/expired` 写失败时验证无资产登记、无假取消、无暂存删除；解除故障后同一会话恢复。
- Worker hash 已与 Node crypto 对照已知向量、64 字节块及 56 字节 padding 边界、8 MiB 分段输入。最终 `npx tsc --noEmit` 通过。

## 实际浏览器评审与验收

2026-09-16，Chrome 对 Vite 5174 和 native v4 API 8789 实测，后端为真实 PostgreSQL 与 SeaweedFS。故障测试只中断真实请求，不替换成功响应。两份结果为 `../evidence/resumable-uploads/result.json` 与 `controls-result.json`，均通过，页面运行错误为 0。

- 17 MiB WAV 在确认 8 MiB 后断网，刷新必须重选原件；同大小但内容变化的文件不能发送新分片。恢复只发缺失分片。
- 完成请求失败、服务端实际完成后回执丢失，都核验原会话；重复完成仍是唯一 Asset/Take，保持未采用候选，下载 SHA-256 等于原件。
- 实际非媒体文件声明为视频时检查失败，不登记素材；取消只在服务器确认后显示已取消。
- 真正点击暂停，中断当前分片；关闭、重开后沿原会话恢复。列表筛选数量与服务器一致。
- 点击“在项目中查看”后，原始候选可由真实音频播放器播放且时间前进；下载文件逐字节一致，不自动采用。
- 390px 无横向溢出，可见操作高度至少 44px；详情使用独立底部面板。离线时标题与提示均可见。

亲看全部 13 张最终截图。第一次实测发现的英文网络错误、已完成卡片残留失败提示、手机离线说明不在当前视野、创建后配额暂未刷新，均已修复并重新完整跑过恢复脚本。最终配额显示 17 MiB 实际预留，未完成阶段没有完成绿勾，取消与失败阶段不宣称已登记素材。

| 场景 | 最终截图 |
|---|---|
| 空列表、限额和关闭说明 | `empty-desktop.png` |
| 已确认分片后连接中断、真实预留 | `interrupted-confirmed-chunk.png` |
| 刷新后重选原件 | `refresh-select-original.png` |
| 同大小错误原件 | `different-original-rejected.png` |
| 已传完但完成回执未知 | `complete-receipt-unconfirmed.png` |
| 服务端已完成候选 | `complete-candidate-desktop.png` |
| 实际内容不符且没有素材 | `failed-media-no-asset.png` |
| 服务器确认取消 | `cancel-server-confirmed.png` |
| 手机列表、离线、详情 | `mobile-upload-tasks.png`、`mobile-offline.png`、`mobile-details.png` |
| 实际暂停操作 | `actual-pause-control.png` |
| 查看候选、播放与下载 | `candidate-playback-and-download.png` |

截图目录为 `../evidence/resumable-uploads/`。集成测试独立 schema/bucket 已清理；浏览器验收项目已归档。取消和失败会话的暂存文件由服务端定时清理，不删除已登记原件。结论限于 S01 上传/恢复以及 PF18.1 相应入口，不代替完整素材管理验收。

根代理随后独立亲看正常、手机失败列表和手机离线三张实际图，布局通过，并确认状态与进度没有伪造。主导入入口的发现性由根代理继续收口。

## 入口与只读核验补验

2026-09-16 根代理实际浏览器补验通过，见 `../evidence/import-entry-receipts/result.json`。主导入、图片工具、真实文件拖放统一进入已审分片面板，关闭重开仍恰好三次创建和三份未采用候选，SHA256 与各自原件一致。手机通过更多菜单访问上传任务。实际审核人对显式本机待核验夹具只发 GET，404 保留原身份，不提交创建/完成；素材生成回执同样保持。测试项目已归档、测试成员已停用。根代理亲看两张390只读回执截图，操作没有横向裁切，正文可读。
