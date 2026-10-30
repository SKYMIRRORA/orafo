# R-1030：双机分叉审计（DESKTOP-N1GVQUH vs origin/master）

2026-10-30来源审计。机器：E66（主开发）与 N1（qianye@10.88.0.6）。原对照方式为下列具名路径的内容哈希；当时E66记录N1的HTTPS GCM失败、GitHub SSH被代理假IP 198.18.0.41卡住。此连通性结论只保该时点，不据此断言接续机器现时仍无法fetch。原目录、其他工作树及运行数据未因本篇自动同步。

## 结论（代码）

**不要把N1的旧master整树盲合回主线。** 本次受检旧目录master为384f300d（sandbox/workspace阶段）；下表只判定本次具名路径，不能据此否定N1其他已提交工作树、未审路径或后到功能。每次接续仍先核当次GitHub源码和逐任务交接。

| 区域 | 判定 |
| --- | --- |
| deploy/ugc-lipsync/（Dockerfile / musetalk_cpu.py / README / runtime_manifest） | 与 master **SAME** |
| deploy/video-enhancement/README.md | **SAME** |
| web/components/ugc-lipsync-form.tsx / web/lib/orafo/ugc-lipsync.ts | **DIFF**，但 master **严格超集**（含 AiPreviewFrame、externalCapabilityUnavailableNote / musetalk-gpu 门控，以及更新的 zod z.record(z.string(), z.number())）。N1 无独有功能可合。 |
| backend/migrations/123_character_identities.sql（仅 N1） | 内容与 master 128_character_identities.sql **相同**；master 的 123_ 已是无关的 product_detail_receipts。废弃 N1 编号，勿合。 |
| 其余DIFFERS（harness / web / docs） | 本次抽查含多处陈旧差异；未审路径不能仅凭DIFFERS标签决定覆盖、丢弃或采用 |

## 结论（文档资产）

原审计发现的N1独有somart文案已随PR #14收入当前主线：

- docs/design/2026-10-28-somart-brand-round1.md
- docs/design/2026-10-28-somart-brand-round3.md
- docs/design/2026-10-28-somart-brand-round4.md

原审计记录下列素材目录仍在N1、未随Git入仓（约10MB+是来源估计，本轮未重测体积或取得全部原件；按需单独审收或本地归档）：

- docs/design/assets/2026-10-28-somart-a-expansion/
- docs/design/assets/2026-10-28-somart-round2/
- docs/design/assets/2026-10-28-somart-round3/
- docs/design/assets/2026-10-28-somart-round4/

主线已有docs/design/2026-10-27-somart-brand.md及docs/design/assets/2026-10-27-somart/、docs/design/assets/2026-10-28-somart/；这些不是round3/round4比较板的同源替代。

## N1 运维建议

1. **勿** git push --force 或把脏树直接推 master。
2. 每次先核GitHub现时连通性；能读取后，在独立干净工作树fetch并新建任务分支对齐origin/master，不覆盖原脏目录、未归属内容或_xfer/.local。
3. 原审计记录GitHub已登记N1公钥DESKTOP-N1GVQUH-orafo，当时阻塞点为代理假路由；本轮未重新核远端密钥或修改任何凭据。

## 本轮已合代码（E66）

- SoVITS / audit / G-02 等此前 PR
- [#13](https://github.com/SKYMIRRORA/orafo/pull/13) ComfyUI image.comfy 试点（未定价未部署）

对照底稿：C:\Users\qianye\Documents\ChatGPT\_xfer\n1-vs-master.txt（E66）。
