# 来源与交付检查 UI 验证记录（2026-09-22）

该记录汇总 canvas_relations 前端候选；不是全产品完成声明，也不是生产发布证明。

## 设计依据

实际公开界面参考 LibTV https://www.liblib.tv/ 与 OiiOii https://www.oiioii.ai/zh/。未进入它们登录后的私有编辑器。ORAFO 采用自己炭灰工作面、原件大预览、右侧 Inspector、单青绿强调。精确内置 imagegen 提示词、每图 SHA 与拒绝版本见 `design/asset-use-creative-generation-records-20260922.json`；设计与逐图实施限制见 `design/asset-use-creative-self-review.md`。

原件预览使用 contain/原生媒体控件，不裁主体；来源材料不会预取外链；人工登记不构成法律核验。同 SHA 独立 Asset 不继承条件。可见条件按实际依赖分组但不删除任何 finding、身份或决定粒度。

## 当前冻结与测试

- `evidence/asset-delivery-use-ui-frozen-2026-09-22T05-49-26-091Z/frozen-files.json`：十个 UI/草稿文件的精确副本、SHA、其它代理依赖引用。
- `evidence/asset-delivery-use-final-unit-20260922.json`：208/208 聚焦单元通过。
- `evidence/asset-use-ui-races-2026-09-22T05-09-23-508Z/result.json`：11/11 来源 UI 竞态，真实 WebLock 与组件，隔离 HTTP。
- `evidence/delivery-use-ui-2026-09-22T05-41-16-807Z/result.json`：15/15 表单/显示边界，包含44px真实可点击 label、旧条件重核、role/action/actor变化、格式错误、决定动作不自动扩大。
- `evidence/delivery-use-integration-2026-09-22T05-47-43-450Z/result.json`：13/13 交付组件与提交 helper，真实浏览器、隔离 HTTP。首次0→1版本、freeze明确成功后503仍已提交、append/revoke刷新清单/文件/固定页、未知回执viewer只GET、等待auth后关闭/ABA/时间边界0POST、迟到GET/404清数据。

隔离 HTTP 验证前端交互与身份语义，不替代真实数据库检查。源文件 SHA 在脚本前后相同；样例命令没有送到业务后端。Root 的真实专用项目写链另记。

## 真实 App/API GET 像素

- `evidence/delivery-use-native-pixels-2026-09-22T05-27-21-623Z`：清单桌面/390/320；22个实际finding完整保留为7个依赖组。数量是当时真实响应，非产品常数。
- `evidence/asset-use-native-history-media-2026-09-22T05-45-25-805Z`：当前原件历史修订4/3/2日期，Asia/Singapore年月日时分，summary title保留原始精确时间；原视频ready4，暂停首帧与关闭src销毁。
- `evidence/delivery-fixed-native-pixels-2026-09-22T05-46-31-813Z`：真实D1，1440×1000与1280×720文件列在实际Modal header下；首标题中心命中，末文件可独立滚到；390/320保持static文档流。项目快照前后SHA相同。5图均亲看。

真实 App 路由存在既有presence PUT尝试，读测试明确阻断并记录。登录会话 POST 之外没有实际业务写、没有模型调用。未伪造GET数据、未播放或修改媒体来隐藏loading。ready4后自然等待3秒，原生圈已自然消失。

## 修复且保留的失败证据

1. StrictMode第一次cleanup删除原生媒体src，下一setup未恢复，导致真实ready0。现setup恢复同一真实src；卸载仍暂停并清src。
2. freeze已确认但旧context.revisions=0把真实fixed页遮成空态。现成功及GET恢复先按同一operation/scope读取context与项目文件，再精确fixed；后续读取失败不否认已提交。
3. 初版desktop sticky高度过大，被父grid底界挤到Modal header后。现测量实际header/footer/可见高度，并用ResizeObserver跟随；1280×720与1440×1000均验证未遮挡。
4. 首次历史自动测试将嵌套材料details计入修订数，选择器修为直接子级，失败报告保留。
5. 更早截图短暂保留浏览器原生loading圈，不计稳定媒体像素通过；后续自然稳定首帧另存。

## 范围限制

这些结果只覆盖本候选的来源记录及交付检查。生产8089尚未在本记录中发布或复验。PF18.4仍待Root整合实际数据库、权限、历史包、期限和正式发布证据；不得以局部通过更新为全完成。
