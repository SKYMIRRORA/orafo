# R-1030：双机分叉审计（DESKTOP-N1GVQUH vs origin/master）

2026-10-30。机器：E66（主开发）与 N1（qianye@10.88.0.6）。对照方式：内容哈希（N1 无法稳定 git fetch：HTTPS GCM 失败，GitHub SSH 被代理假 IP 198.18.0.41 卡住）。

## 结论（代码）

**不要从 N1 盲合任何业务代码。** N1 master 停在 384f300d（sandbox/workspace 那轮），远落后于当前 origin/master。

| 区域 | 判定 |
| --- | --- |
| deploy/ugc-lipsync/（Dockerfile / musetalk_cpu.py / README / runtime_manifest） | 与 master **SAME** |
| deploy/video-enhancement/README.md | **SAME** |
| web/components/ugc-lipsync-form.tsx / web/lib/orafo/ugc-lipsync.ts | **DIFF**，但 master **严格超集**（含 AiPreviewFrame、externalCapabilityUnavailableNote / musetalk-gpu 门控，以及更新的 zod z.record(z.string(), z.number())）。N1 无独有功能可合。 |
| ackend/migrations/123_character_identities.sql（仅 N1） | 内容与 master 128_character_identities.sql **相同**；master 的 123_ 已是无关的 product_detail_receipts。废弃 N1 编号，勿合。 |
| 大量 DIFFERS（harness / web / docs） | N1 陈旧副本，不是领先分叉 |

## 结论（文档资产）

N1 独有、master 缺的 somart 文案（本 PR 已收）：

- docs/design/2026-10-28-somart-brand-round1.md
- docs/design/2026-10-28-somart-brand-round3.md
- docs/design/2026-10-28-somart-brand-round4.md

仍留在 N1、未进仓的大体量素材目录（约 10MB+，按需另开 PR 或本地归档）：

- docs/design/assets/2026-10-28-somart-a-expansion/
- docs/design/assets/2026-10-28-somart-round2/
- docs/design/assets/2026-10-28-somart-round3/
- docs/design/assets/2026-10-28-somart-round4/

master 已有 docs/design/2026-10-27-somart-brand.md 与 ssets/2026-10-27-somart/、ssets/2026-10-28-somart/。

## N1 运维建议

1. **勿** git push --force 或把脏树直接推 master。
2. 修好 GitHub 连通（HTTPS GCM 或绕过假 IP）后，在干净工作区 etch + 新分支对齐 origin/master；本地实验用 stash/worktree，不覆盖未备份的 _xfer/.local。
3. GitHub 已登记 N1 公钥 DESKTOP-N1GVQUH-orafo；阻塞在代理假路由，不在缺钥。

## 本轮已合代码（E66）

- SoVITS / audit / G-02 等此前 PR
- [#13](https://github.com/SKYMIRRORA/orafo/pull/13) ComfyUI image.comfy 试点（未定价未部署）

对照底稿：C:\Users\qianye\Documents\ChatGPT\_xfer\n1-vs-master.txt（E66）。
