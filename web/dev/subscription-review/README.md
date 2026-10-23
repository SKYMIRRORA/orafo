# 订阅页设计对照

R-1021-17 的本机只读设计预览。三份完整稿使用同一组五档套餐、原文案与小徽记；A 强调横向比较，B 强调档名和安静排版，C 先呈现每期积分。本轮代理选择 B 继续精修正式页面，仍待用户视觉评阅。

`variants/` 是在冻结原版组件上加载的独立 CSS 设计稿。正式精修使用 `web/components/billing-membership.css`，与三稿分别保留。

## 运行

需要两个生产构建目录：原版 `993bbd10` 的 `base-dist`，以及当前正式页面的 `final-dist`。原版请在独立干净工作树构建，不要重置正在开发的目录。构建命令采用各源码树的 `web/vite.config.ts`，通过 `--outDir` 指向本机 `.local/subscription-studies/` 内的对应目录。

在仓库根目录生成正式构建：

```powershell
node node_modules/vite/bin/vite.js build --config web/vite.config.ts --outDir ../.local/subscription-studies/final-dist --emptyOutDir
```

两个构建就绪后：

```powershell
node web/dev/subscription-review/review-server.mjs --base-dist .local/subscription-studies/base-dist --final-dist .local/subscription-studies/final-dist --shots .local/subscription-studies/shots
```

打开 <http://127.0.0.1:5327/>。对照页可切换原版、A/B/C、正式精修、桌面/手机、月付/年付和选中御风。桌面预览保留实际 1440px 布局，按容器宽度缩放；单独打开会按当前浏览器宽度响应。

`shots` 可放各稿 `a-desktop.png` 等截图，用于上方缩略图。无截图时仍可用交互预览。截图与构建留在本机，不提交源码仓库。

## 数据范围

预览仅监听 loopback，读取合成会话及账单，所有写请求返回 405；没有真实 API 代理、密钥或账号数据。点击套餐可查看原确认区，确认不会生成真实订单。它用于设计比较，不代表主站已部署或真实支付验收。
