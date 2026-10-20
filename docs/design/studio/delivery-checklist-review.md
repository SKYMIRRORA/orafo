# 交付清单与固定交付版本

## 规格与参考

对应主规格 PF02.4、PF22.1/22.2、15.1–15.6，产品深设计 J1/J3/J5，工具链中实际媒体元数据与固定审核范围要求。使用实际 Brief deliverables、ReviewRound、media_exports；没有新建渲染执行器。

官方参考：

- [Frame.io 版本管理](https://help.frame.io/en/articles/9101068-versioning-in-frame-io)：版本身份和历史查看分开，历史版本不被当前文件覆盖。
- [Adobe Premiere 字幕导出](https://helpx.adobe.com/premiere/desktop/render-and-export/export-files/export-caption-tracks.html)：烧录字幕与独立字幕文件区分；字幕必须对应同一固定成片快照。

## 生成与独立审查

| 稿件 | 结论 | 具体修正条件 |
|---|---|---|
| delivery-checklist-desktop-v1.png | 亲看、自评后由根代理独立条件通过 | 无修改时保存禁用；绑定 3/3 不代表批准；D1 的旧 Brief6 与当前 Brief7 分开；审核人实取有效成员；无正式成片时提供具体制作入口。 |
| delivery-checklist-mobile-v1.png | 否决，留存 | 未绑定封面却出现照片，容易误判为已有文件。 |
| delivery-checklist-mobile-v2.png | 亲看、根代理独立条件通过 | 未绑定占位明确；390px 卡片上下排而非按概念图压小字号；未绑定文件尺寸只显示“要求”。 |
| delivery-checklist-states-v1.png | 亲看、根代理独立条件通过 | 缺件/字幕复核/清单基线过期/旧固定包各为独立状态；查看最新不改提交基线；说明 500 字同决定原子保存。 |
| delivery-fixed-review-desktop-v1.png | 亲看、根代理独立条件通过 | 图中右下成包成功卡仅说明另一状态，未成包页面不可同时显示；封面来源为真实 Asset，不沿用视频 r26；manifest 自身 SHA 在包外元数据；示例日期姓名不硬编码。 |

每稿的提示词保存在 `prompts/` 同名 `.txt`。新页面是在上述审批之后实现。

## 实施语义

1. 清单绑定保存使用草稿修订及 Brief 修订 CAS。显式重新核对后才可用新版 Brief 提交；当前输入在本机存储成功回读后才显示已保存。
2. `delivery.freeze` 再次验证权限、修订、真实文件大小和 SHA256，原子固定 Brief、文件与专属 ReviewRound；SRT 从所选正式成片的冻结字幕快照生成实际 Asset。
3. 同一 Round 的指定有效审核人决定覆盖这一版的全部文件。单条评论完成、旧版批准、成片渲染成功均不等于这次完整交付。
4. `delivery.seal` 在审核通过后重新核验实际文件与指定审核权限，再记录不可变 manifest。ZIP 每次使用相同文件、顺序、名称与时间戳，字节可重复核验。
5. 新固定版本不覆盖旧文件或继承旧批准。项目包的 `audit.json` 携带交付历史；导入仅保存为来源证据，不建立新工作区批准。
6. 内部固定包下载，没有外部发布/公共链接/渠道上传。当前可核验的文件为横版 MP4、PNG/JPG 封面、同源 SRT，单项数量 1；其它渠道/格式仍显示缺项，不伪装支持。

## 验证状态

- 真实 PostgreSQL 隔离 schema：四组 Delivery 回归通过（固定范围、幂等、旧版不变、缺件、CAS、新版显式核对、越权/撤权、字幕快照、停用审核人成包拒绝、新版不继承批准）。
- 真实 HTTP + PostgreSQL + 本机 PNG：CSRF/通用命令绕过拒绝、损坏文件拒绝、固定 ZIP 两次字节相等、旧简报版本不变、已提交送审回执重验通过。
- TypeScript 编译通过。
- `evidence/delivery-checklist/result.json`：真实媒体三件交付、指定审核、ZIP、新 Brief 不改旧包、新必需项阻止完成及重开通过。
- `supplemental.json`：真实双客户端 CAS、390px 保留输入、实际提交后丢回执、随后 403 保留原身份、恢复权限重验且仅一份命令通过。
- `package-verification.json`：下载的三件实际文件和 manifest 哈希/大小一致；包内 MP4 有视频与音轨并完整解码；SRT 精确对应固定 render。
- `final-visual.json`：最终样式只读检查，零域写入与页面异常；具体截图视口见该目录 README，不把局部滚动详情图冒充页面顶端。
- 根代理已亲看真实桌面三件预检、1920px 固定版本、390px 下载与撤权回执，独立有限范围通过。生成稿不作为实际产物或完整规格完成证明。
