# 图标设计原件

自绘图标的原始 SVG 集中在这个目录。按日期分文件夹，同一天的稿放在一起。打开 [`index.html`](index.html) 可以并排查看。

改图标时新建日期目录，把新稿放进去，旧文件留着。不要覆盖已经入库的日期。每张图的 `desc` 写了它从哪段界面抽出。改这里的文件不会自动改页面。

Lucide 一类图标库不收在这里。开源控件图标的对照样本在 [`docs/design/refs/2026-10-20-ai-control-icons/`](../refs/2026-10-20-ai-control-icons/index.html)。整张小拍提案板仍在 [`docs/design/assets/2026-10-15-xiaopai-redesign.svg`](../assets/2026-10-15-xiaopai-redesign.svg)，这一目录里是从那张板拆出的单个形象。

## 2026-10-21

R-1024-04（原图标分支历史别名 R-1021-12）：自绘画布图标与摄影运动同源原件，打开[本轮预览](2026-10-21/index.html)检索并对比16/20/24px、深浅底和薄荷按钮底。标准见[画布图标设计](../2026-10-21-canvas-icon-standard.md)。路径唯一源在 `web/components/canvas/canvas-icon-data.ts`；运行 `node scripts/canvas-icons.mjs` 生成，本轮文件不要手改，`--check`检查一致。旧日期原件元数据保留历史编号，现行进度仅记 R-1024-04。已接代表画布组件，仍待用户视觉评阅。

## 2026-10-19

### 会员线稿

| 文件 | 名称 | 来源 |
| --- | --- | --- |
| [`2026-10-19/tier-chenghuai.svg`](2026-10-19/tier-chenghuai.svg) | 澄怀 · 线稿 | `web/components/billing-marks.tsx TierMark chenghuai` |
| [`2026-10-19/tier-yishi.svg`](2026-10-19/tier-yishi.svg) | 遗世 · 线稿 | `web/components/billing-marks.tsx TierMark yishi` |
| [`2026-10-19/tier-yufeng.svg`](2026-10-19/tier-yufeng.svg) | 御风 · 线稿 | `web/components/billing-marks.tsx TierMark yufeng` |
| [`2026-10-19/tier-lingxu.svg`](2026-10-19/tier-lingxu.svg) | 凌虚 · 线稿 | `web/components/billing-marks.tsx TierMark lingxu` |
| [`2026-10-19/tier-yuhua.svg`](2026-10-19/tier-yuhua.svg) | 羽化 · 线稿 | `web/components/billing-marks.tsx TierMark yuhua` |

### 会员实心徽记

| 文件 | 名称 | 来源 |
| --- | --- | --- |
| [`2026-10-19/plan-chenghuai.svg`](2026-10-19/plan-chenghuai.svg) | 澄怀 · 实心徽记 | `web/components/billing-marks.tsx PlanMark chenghuai` |
| [`2026-10-19/plan-yishi.svg`](2026-10-19/plan-yishi.svg) | 遗世 · 实心徽记 | `web/components/billing-marks.tsx PlanMark yishi` |
| [`2026-10-19/plan-yufeng.svg`](2026-10-19/plan-yufeng.svg) | 御风 · 实心徽记 | `web/components/billing-marks.tsx PlanMark yufeng` |
| [`2026-10-19/plan-lingxu.svg`](2026-10-19/plan-lingxu.svg) | 凌虚 · 实心徽记 | `web/components/billing-marks.tsx PlanMark lingxu` |
| [`2026-10-19/plan-yuhua.svg`](2026-10-19/plan-yuhua.svg) | 羽化 · 实心徽记 | `web/components/billing-marks.tsx PlanMark yuhua` |

### 会员场景

| 文件 | 名称 | 来源 |
| --- | --- | --- |
| [`2026-10-19/artwork-chenghuai.svg`](2026-10-19/artwork-chenghuai.svg) | 澄怀 · 场景 | `web/components/billing-marks.tsx TierArtwork chenghuai` |
| [`2026-10-19/artwork-yishi.svg`](2026-10-19/artwork-yishi.svg) | 遗世 · 场景 | `web/components/billing-marks.tsx TierArtwork yishi` |
| [`2026-10-19/artwork-yufeng.svg`](2026-10-19/artwork-yufeng.svg) | 御风 · 场景 | `web/components/billing-marks.tsx TierArtwork yufeng` |
| [`2026-10-19/artwork-lingxu.svg`](2026-10-19/artwork-lingxu.svg) | 凌虚 · 场景 | `web/components/billing-marks.tsx TierArtwork lingxu` |
| [`2026-10-19/artwork-yuhua.svg`](2026-10-19/artwork-yuhua.svg) | 羽化 · 场景 | `web/components/billing-marks.tsx TierArtwork yuhua` |

### 会员小图标

| 文件 | 名称 | 来源 |
| --- | --- | --- |
| [`2026-10-19/realms.svg`](2026-10-19/realms.svg) | 会员境 | `web/components/billing-marks.tsx RealmsMark` |
| [`2026-10-19/pouch.svg`](2026-10-19/pouch.svg) | 积分袋 | `web/components/billing-marks.tsx PouchMark` |
| [`2026-10-19/ledger.svg`](2026-10-19/ledger.svg) | 账本 | `web/components/billing-marks.tsx LedgerMark` |
| [`2026-10-19/picture.svg`](2026-10-19/picture.svg) | 图片额度 | `web/components/billing-marks.tsx PictureMark` |
| [`2026-10-19/film.svg`](2026-10-19/film.svg) | 视频额度 | `web/components/billing-marks.tsx FilmMark` |
| [`2026-10-19/price.svg`](2026-10-19/price.svg) | 价格 | `web/components/billing-marks.tsx PriceMark` |
| [`2026-10-19/cycle.svg`](2026-10-19/cycle.svg) | 周期 | `web/components/billing-marks.tsx CycleMark` |

### 加油包

| 文件 | 名称 | 来源 |
| --- | --- | --- |
| [`2026-10-19/topup-drop.svg`](2026-10-19/topup-drop.svg) | 灵感补给 | `web/components/billing-marks.tsx TopupMark drop` |
| [`2026-10-19/topup-pages.svg`](2026-10-19/topup-pages.svg) | 日常创作 | `web/components/billing-marks.tsx TopupMark pages` |
| [`2026-10-19/topup-loop.svg`](2026-10-19/topup-loop.svg) | 持续创作 | `web/components/billing-marks.tsx TopupMark loop` |
| [`2026-10-19/topup-start.svg`](2026-10-19/topup-start.svg) | 项目启动 | `web/components/billing-marks.tsx TopupMark start` |
| [`2026-10-19/topup-dense.svg`](2026-10-19/topup-dense.svg) | 重度创作 | `web/components/billing-marks.tsx TopupMark dense` |
| [`2026-10-19/topup-open.svg`](2026-10-19/topup-open.svg) | 无忧创作 | `web/components/billing-marks.tsx TopupMark open` |
| [`2026-10-19/topup-custom.svg`](2026-10-19/topup-custom.svg) | 自定义积分 | `web/components/billing-marks.tsx TopupMark custom` |

### 品牌

| 文件 | 名称 | 来源 |
| --- | --- | --- |
| [`2026-10-19/brand-offset.svg`](2026-10-19/brand-offset.svg) | 品牌 · 错位菱形 | `web/components/studio-sidebar.tsx 与 web/components/auth-gate.tsx` |
| [`2026-10-19/brand-nested.svg`](2026-10-19/brand-nested.svg) | 品牌 · 套叠菱形 | `web/components/billing-center.tsx` |
| [`2026-10-19/favicon.svg`](2026-10-19/favicon.svg) | 站点图标 | `web/public/favicon.svg` |

### 运镜

| 文件 | 名称 | 来源 |
| --- | --- | --- |
| [`2026-10-19/motion-still.svg`](2026-10-19/motion-still.svg) | 固定 | `web/components/canvas/node-look.tsx MotionGlyph` |
| [`2026-10-19/motion-text.svg`](2026-10-19/motion-text.svg) | 文字 | `web/components/canvas/node-look.tsx MotionGlyph` |
| [`2026-10-19/motion-dolly-in.svg`](2026-10-19/motion-dolly-in.svg) | 推近 | `web/components/canvas/node-look.tsx MotionGlyph` |
| [`2026-10-19/motion-dolly-out.svg`](2026-10-19/motion-dolly-out.svg) | 拉远 | `web/components/canvas/node-look.tsx MotionGlyph` |
| [`2026-10-19/motion-tilt-up.svg`](2026-10-19/motion-tilt-up.svg) | 上摇 | `web/components/canvas/node-look.tsx MotionGlyph` |
| [`2026-10-19/motion-tilt-down.svg`](2026-10-19/motion-tilt-down.svg) | 下摇 | `web/components/canvas/node-look.tsx MotionGlyph` |
| [`2026-10-19/motion-pan-left.svg`](2026-10-19/motion-pan-left.svg) | 左移 | `web/components/canvas/node-look.tsx MotionGlyph` |
| [`2026-10-19/motion-pan-right.svg`](2026-10-19/motion-pan-right.svg) | 右移 | `web/components/canvas/node-look.tsx MotionGlyph` |
| [`2026-10-19/motion-orbit.svg`](2026-10-19/motion-orbit.svg) | 环绕 | `web/components/canvas/node-look.tsx MotionGlyph` |
| [`2026-10-19/motion-follow.svg`](2026-10-19/motion-follow.svg) | 跟随 | `web/components/canvas/node-look.tsx MotionGlyph` |

### 画布

| 文件 | 名称 | 来源 |
| --- | --- | --- |
| [`2026-10-19/character-empty.svg`](2026-10-19/character-empty.svg) | 角色库空状态 | `web/components/canvas/character-look.tsx EmptyPortraits` |

### 小拍

| 文件 | 名称 | 来源 |
| --- | --- | --- |
| [`2026-10-19/xiaopai-idle.svg`](2026-10-19/xiaopai-idle.svg) | 小拍 · 待命 | `web/components/assistant/xiaopai-avatar.tsx 56px` |
| [`2026-10-19/xiaopai-thinking.svg`](2026-10-19/xiaopai-thinking.svg) | 小拍 · 理解中 | `web/components/assistant/xiaopai-avatar.tsx 56px` |
| [`2026-10-19/xiaopai-working.svg`](2026-10-19/xiaopai-working.svg) | 小拍 · 操作中 | `web/components/assistant/xiaopai-avatar.tsx 56px` |
| [`2026-10-19/xiaopai-confirmation.svg`](2026-10-19/xiaopai-confirmation.svg) | 小拍 · 等确认 | `web/components/assistant/xiaopai-avatar.tsx 56px` |
| [`2026-10-19/xiaopai-done.svg`](2026-10-19/xiaopai-done.svg) | 小拍 · 完成 | `web/components/assistant/xiaopai-avatar.tsx 56px` |
| [`2026-10-19/xiaopai-attention.svg`](2026-10-19/xiaopai-attention.svg) | 小拍 · 需处理 | `web/components/assistant/xiaopai-avatar.tsx 56px` |
| [`2026-10-19/xiaopai-48.svg`](2026-10-19/xiaopai-48.svg) | 小拍 · 48px 待命 | `web/components/assistant/xiaopai-avatar.tsx 48px idle` |
| [`2026-10-19/xiaopai-32.svg`](2026-10-19/xiaopai-32.svg) | 小拍 · 32px 待命 | `web/components/assistant/xiaopai-avatar.tsx 32px idle` |

## 2026-10-15

### 小拍提案

| 文件 | 名称 | 来源 |
| --- | --- | --- |
| [`2026-10-15/xiaopai-idle.svg`](2026-10-15/xiaopai-idle.svg) | 小拍提案 · 待命 | `docs/design/assets/2026-10-15-xiaopai-redesign.svg` |
| [`2026-10-15/xiaopai-thinking.svg`](2026-10-15/xiaopai-thinking.svg) | 小拍提案 · 理解中 | `docs/design/assets/2026-10-15-xiaopai-redesign.svg` |
| [`2026-10-15/xiaopai-working.svg`](2026-10-15/xiaopai-working.svg) | 小拍提案 · 操作中 | `docs/design/assets/2026-10-15-xiaopai-redesign.svg` |
| [`2026-10-15/xiaopai-confirmation.svg`](2026-10-15/xiaopai-confirmation.svg) | 小拍提案 · 等确认 | `docs/design/assets/2026-10-15-xiaopai-redesign.svg` |
| [`2026-10-15/xiaopai-done.svg`](2026-10-15/xiaopai-done.svg) | 小拍提案 · 完成 | `docs/design/assets/2026-10-15-xiaopai-redesign.svg` |
| [`2026-10-15/xiaopai-attention.svg`](2026-10-15/xiaopai-attention.svg) | 小拍提案 · 需处理 | `docs/design/assets/2026-10-15-xiaopai-redesign.svg` |
| [`2026-10-15/xiaopai-32.svg`](2026-10-15/xiaopai-32.svg) | 小拍提案 · 32px | `docs/design/assets/2026-10-15-xiaopai-redesign.svg #compact32` |
