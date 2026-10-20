# Brief 清单到固定交付版本

迁移：`022_delivery_revisions.sql`。运行域复用已有 `media_exports`、Asset 与 ReviewRound，不增加渲染器或模型调用。

## 资源与操作

| 资源 | 操作 | 并发及权限 |
|---|---|---|
| delivery_drafts | `delivery.saveDraft {id, briefId, bindings, rebase?}` | owner/editor，已有草稿和 Brief 修订 CAS；Brief 改版必须显式 rebase |
| delivery_revisions | `delivery.freeze {id, draftId}` | 专用 HTTP 先校验物理文件，再事务内校验身份、项目/草稿/Brief 修订，原子插入固定版本及 ReviewRound |
| review_rounds | `review.decide {roundId, decision, note?}` | 仅本轮有效指定审核人；note 最多 500 Unicode 字，同评论和决定原子提交 |
| delivery_packages | `delivery.seal {id, deliveryRevisionId}` | 专用 HTTP 再校验所有物理 SHA/字节数；事务中核验本轮全部审批及成员当前权限，固定 manifest |

固定和成包是审计事实，不支持 command.undo。修改交付文件后必须创建新固定版本，批准不继承。草稿修改继续使用正常字段安全撤销机制；存在已固定版本引用时不删除其底稿身份。

`DeliveryBinding` 使用稳定 requirementId；video/subtitles/source-project 指定 renderId，cover 指定 assetId，notes 使用明确正文 text。源工程不能接受任意外部 ZIP assetId。语言标注由用户人工填写并保留 `languageSource: human`，不从文件名推断。mime、尺寸、时长、大小和 SHA 均来自真实素材注册结果。

## API

- `GET /projects/{id}/delivery/commands/{commandId}?branchId=...`：只读取原已保存回执，核对 workspace/project/branch，允许当前有效 viewer/reviewer；无 Execute、无隐式 POST，404仍未知。
- `GET /projects/{id}/delivery?branchId=...`：当前 Brief、草稿、实际产物选择、预检和历史固定版本。
- `GET /projects/{id}/delivery/source/{renderId}?branchId=...`：只读重验固定来源原件 SHA 与大小，返回真实检查时间，不生成 ZIP、不建立审核。
- `POST /projects/{id}/delivery/freeze`：完整命令 envelope。SRT 从所选 **成功正式成片的冻结 snapshot.captions** 派生、核验并成为独立不可变 Asset。
- `POST /projects/{id}/delivery/seal`：完整命令 envelope。生成内部固定包的不可变 manifest 记录。
- `GET /projects/{id}/delivery/{deliveryId}?branchId=...`：固定文件、实际指定审核人和决定。
- `GET /projects/{id}/delivery/{deliveryId}/download?branchId=...`：固定文件与 manifest 的确定 ZIP，成员鉴权；没有外部发布。

通用 commands 不具备物理校验能力，不能绕过 freeze/seal 专用入口。服务端准备证明通过私有 context 传入，客户端 payload 不可携带 storage_key 或伪造证明。

请求回执丢失后保留同一个 commandId。“核验原提交”严格只 GET 已保存回执，返回 commandId/type/actorId 全部一致才解除 pending；404仍未知，不自动重发。已确认回执后的界面刷新失败不恢复 pending。显式“重试同一提交”是另一操作，仅原 actor、当前动作权限有效、当前 pending 的GET404后可使用同一ID/冻结payload。重试 POST 的服务器幂等仍保留；401/403或任意未知重试失败不据此判定此前未提交。

## 包与历史

manifest 固定 Brief 原文结构、修订、清单、每个文件身份和参数、该 Round 的审批范围/成员/决定以及内部下载用途。manifest 自身的 SHA 存在包外元数据，避免自引用。ZIP 使用固定顺序、文件名、时间戳和不可变字节；每次下载先重新核验实际文件。

普通可编辑项目 ZIP 的 audit.json 携带 deliveryRevisions 和 deliveryPackages。重新导入保留其历史来源资料，不插入新的活动交付版本或批准。原项目/分支的交付版本不随新分支或导入自动复用。

## 验证与边界

见 `evidence/delivery-checklist/README.md`。当前支持单项单文件：MP4（按明确横/竖/方尺寸、画幅、时长核验）、PNG/JPG、同源 SRT、可编辑 ORAFO 源工程 ZIP、UTF-8 TXT/Markdown 说明。未知渠道、多数量、其他格式继续保留为交付要求，不能因部分渲染成功显示全部完成。质量描述需要指定成员人工审查；系统没有把自然语言质量标准冒充自动像素检测。


## 固定源工程与说明增量

不需要新迁移；022 的 JSON 结构增加明确 role、可选成对 width/height 以及源信息。无尺寸要求时不猜测数值；字幕、工程和说明若填写不适用的图像/视频参数，会成为预检缺项，不能静默忽略。

源工程必须对应本清单绑定的某个成功 final render。服务端从其持久化 Snapshot 深拷贝可编辑实体、Take、使用位置、字幕与资料依赖，按语义引用收集原件及 provenance 依赖。不查询当前项目替换旧内容。删除讨论/审核/检查点/命令历史，避免把历史快照再嵌入源包；完整源导出身份记录写在 audit.json。旧 delivery-* 辅助资产没有实际引用时剔除，真的被编辑图引用则阻塞，不静默删依赖。

源图 digest 与 ZIP byte SHA 是两个不同概念。预检只显示源图与原件，ZIP size/hash 为未知；冻结时复用同一项目 ZIP writer 构建，核验实际原件，并在复制时再次流式校验字节。资产 staging 不创建 Take，私有 proof 携带 renderId 和 sourceSnapshotSha256；事务内重新计算源图并 CAS，才将实际 ZIP 身份加入 DeliveryRevision。当前单个源工程 ZIP 受 100 MB 资产限额。

说明保存 100000 UTF-8 字节以内，TXT/MD 扩展名来自 Brief 的真实格式，MIME 按实际文本检测，不渲染任意 HTML。正文随清单 CAS 固定，生成独立不可变 Asset。两类辅助文件同其它文件一起进入同一个 ReviewRound；补件新版本不得继承旧批准。普通项目 ZIP 可携带辅助 ZIP 作为不展开的二进制素材，导入不会给予这些 bytes 新批准或新的可编辑工程绑定身份。

新增证据见 `evidence/delivery-extended/README.md`。实际横竖 FFmpeg、两次源项目 ZIP 导入、普通整项目辅助 ZIP 导入、新旧包字节稳定及双客户端说明冲突/撤权未知提交均通过。竖版是含黑边技术适配，构图是否合格仍须实际审核。

原件合计超过100 MiB在源图预检阶段直接阻止，不删减原件凑包；最终不压缩ZIP含索引/正文/条目开销也单独核验实际不超过100 MiB。
