# 大素材上传会话

S01 实现固定 8 MiB 分片协议，不宣称兼容 tus。普通 `/projects/{id}/assets` 上传继续保留原 100 MiB 路径。新通道默认图片 50 MiB、音频 500 MiB、视频 2 GiB、文本 20 MiB；对应 `ORAFO_UPLOAD_{IMAGE,AUDIO,VIDEO,TEXT}_BYTES` 可由部署管理员配置。

## 请求与恢复

1. 浏览器 Worker 以 2 MiB 窗口读取原件，增量计算完整 SHA-256。身份、目标范围、类型、大小和 hash 先写入按工作区、账户、项目、方案隔离的 IndexedDB 意图记录。
2. `POST /uploads` 提交 `id,projectId,branchId,entityId?,name,kind,mimeType,size,sha256`。同一 ID 与完全相同输入返回原会话；不同输入拒绝。会话固定 24 小时有效期。
3. `GET /uploads/{id}` 返回服务器确认的分片索引、大小、hash、状态和已确认字节数。`GET /uploads?projectId=…&branchId=…` 返回当前账户最近 200 次任务及空间用量。
4. `PUT /uploads/{id}/parts/{part}?sha256=…` 提交该片实际二进制，索引从 0 开始。除末片外必须恰好 8 MiB；内容校验一致才能确认。相同分片重复传输不会累计进度，不同内容不能覆盖确认片。
5. `POST /uploads/{id}/complete` 按顺序拼接，核对完整原件 SHA-256，再识别实际文件类型并解码图片或运行 ffprobe，最后执行确定身份的 `asset.import` 命令。已登记素材和 Take 均唯一，Take 默认候选，不自动采用。
6. `POST /uploads/{id}/cancel` 停止未完成任务接收新内容。取消结果需要服务端确认；完成素材不能用取消接口删除。

刷新后浏览器不持有 File 对象，用户重新选择同一原件。必须全件 hash 与大小都一致才能继续，不能以文件名相同代替。服务器查询决定缺片范围，客户端不把已发送字节当作已确认。

完整性检查开始后即便页面关闭，服务器请求仍有 10 分钟边界继续处理。若 API 进程中止，状态保留为 `checking`；再次完成只处理同一会话。若素材命令已提交而会话回执没提交，读取时通过确定的 Asset/Take 身份恢复完成记录，无需重新上传原件。

## 存储、配额与隔离

- 数据库保存意图和分片元数据；二进制写入素材数据目录并同步到配置的 S3 后才确认。生产 SeaweedFS 丢失本地分片缓存后可重新物化。没有配置对象存储的部署使用其持久数据目录。
- 默认工作区额度 `ORAFO_UPLOAD_WORKSPACE_BYTES=21474836480`，统计全部已登记 assets（包括旧上传和生成路径）以及此通道有效会话的完整预留。新会话用工作区锁串行保留空间；重复创建不重复预留。旧路径不在本变更中增加配额拦截。
- 每次操作按当前成员角色检查。会话只对创建账户开放；只读 API token 不能提交，Cookie 写入需 CSRF token。上传完成最终命令事务再次检查权限与项目状态。
- API 启动及每 15 分钟清理过期、取消、失败、已完成会话的暂存前缀。精确限定到工作区和上传 UUID 的 `/uploads/` 目录，永久原件采用内容寻址目录，不会被此清理删除。会话记录继续保留供查询。
- 采用同源 API 分片传输，浏览器不会接触 Docker 内部 S3 地址或存储凭据。每请求最多 8 MiB，不需要增加 nginx 普通上传请求上限。

## 产品状态

界面分别显示上传、暂停、等待原件、检查原件、待核验、可用、失败、已取消和过期。关闭面板暂停这个窗口的新传输；服务器已开始的完整性检查继续。未知完成只查询同一任务，不能另建素材替代。

S01 不等于 PF18 全部完成：OCR/语义检索、批量命名与撤销、授权期限、代理/波形衍生处理及跨项目原件替换仍由独立工作面负责。

设计研究：[Uppy Dashboard](https://uppy.io/docs/dashboard/)、[tus protocol](https://tus.io/protocols/resumable-upload)。设计与实际验证见 `design/upload-tasks-review.md`、`evidence/resumable-uploads/`。
