# LibTV 1.5 实操文章存档（超级AI客，2026-09-25）

R-1021-10。用户给了 [原文](https://mp.weixin.qq.com/s/U-NQwbjRSC34VYSLHzAnZQ)，要把内容和图片取下来保存好。这是**外部资料存档**，不是本项目已实现的能力，也没导入知识库。

| 项 | 值 |
| --- | --- |
| 标题 | LibTV 1.5实操：从拆镜到3D预演，做一条60秒的AI短片。 |
| 公众号 | 超级AI客 |
| 发布时间 | 2026-09-25 19:37:21（原文 `ct=1790336241`） |
| 抓取时间 | 2026-10-21 17:15 |
| 正文图 | 24 张（含 3 个 GIF 录屏动图） |
| 嵌入视频 | 8 段（微信视频号 `wxv_` 托管，只取到标题、md5 和封面） |

## 文件

| 文件 | 用途 |
| --- | --- |
| [article.html](article.html) | 浏览器直接打开，图文按原文顺序 |
| [article.md](article.md) | 纯文字加图片引用，便于引用和检索 |
| `images/` | 24 张正文图 + 8 张视频封面 |
| [content.html](content.html) | 只含 `js_content` 正文容器的原始 HTML |
| [meta.json](meta.json) | 标题、公众号、发布时间、抓取时间、数量 |
| [images.json](images.json) | 每张图/每段视频的原始地址与本地文件名 |
| [videos.json](videos.json) | 8 段视频的 vid、标题、md5 |
| [download-report.json](download-report.json) | 逐个下载结果，32/32 成功 |
| `refetch.mjs` / `render-html.mjs` | 重抓与重渲染 |

## 文章自述的结构

一、确定剧本 → 二、分镜和角色（含换脸）→ 三、复杂运镜先用 3D-BOX 预演 → 四、生成视频。

作者说 LibTV 1.5 这次更新了五件事：原创编剧、角色造型、导演分身、3D-BOX、成片精修，并用一条 60 多秒的短片《谢幕之后》把五个功能串起来。文中可抄的做法：剧本切分要求先出 md 再建节点；视频逐个生成并截上一段尾帧作首帧，避免前后断裂；3D 预演只提供动作和机位，不决定最终画风，白模可导出 GLB 再进 Blender/Unity。

以上是**文章作者的说法**，不是我们对 LibTV 的实测，也不代表本项目已经能做同样的事。

## 视频清单

| # | 标题 | vid | 封面 |
| --- | --- | --- | --- |
| 1 | 谢幕之后开头版 | wxv_4709117027099967490 | cover-01.jpg |
| 17 | 15 (1)(1) | wxv_4709328978132811778 | cover-17.jpg |
| 21 | 111对比视频2 | wxv_4709928443361050626 | cover-21.jpg |
| 25 | 111对比视频 | wxv_4709929759986778113 | cover-25.jpg |
| 28 | 02 | wxv_4709968574763876355 | cover-28.jpg |
| 30 | 9月25日 (2) | wxv_4709379903828459520 | cover-30.jpg |
| 31 | 片头 | wxv_4709951663833497602 | cover-31.jpg |
| 32 | de6d475b20790c4ff5cdf4254a9053a0_raw | wxv_4710097111977918464 | cover-32.jpg |

## 重新抓取

```bash
node refetch.mjs      # 重下原页、正文、24 张图与 8 张封面，重建 article.md / meta.json
node render-html.mjs  # 由 article.md 重渲染 article.html
```

`refetch.mjs` 默认读 `meta.json` 里的原文地址，也可以传一个 URL。2026-10-21 重跑一次，32/32 成功，`article.md` 内容与首次一致。

## 边界

- 8 段视频是微信视频号 `wxv_` 托管。匿名调 `get_mp_video_play_url` 只返回标题、md5、vidsn，`url_info` 为空，所以**没有 mp4**，只存了标题和封面。
- 3 个 GIF 是录屏动图，合计约 20 MB。
- 整页快照（含页面脚本）只在抓本机 `.local` 留过，没有入库；`content.html` 已保留正文结构。
- 存档不改产品代码、不改价目、不放开生成/采用/成片门禁，也不导进知识库。
