package data

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"orafo/internal/domain"
)

const deliveryUseDependencyLimit = 5000
const deliveryUseAlgorithm = "fixed-delivery-asset-use-v1"

type deliveryUseGraph struct {
	Dependencies []domain.DeliveryUseDependency `json:"dependencies"`
	Coverage     domain.DeliveryUseCoverage     `json:"coverage"`
	// Runtime-only current checks of generated fixed files. Never written back
	// into the historical frozen dependency graph or its source digest.
	PackageFiles []domain.DeliveryUseDependency `json:"-"`
}

func deliveryUseHash(v any) string { b, _ := json.Marshal(v); return Hash(string(b)) }

func newDeliveryUseGraph() deliveryUseGraph {
	return deliveryUseGraph{Dependencies: []domain.DeliveryUseDependency{}, Coverage: domain.DeliveryUseCoverage{Complete: true, Limit: deliveryUseDependencyLimit, Notes: []domain.DeliveryUseCoverageNote{}}}
}
func (g *deliveryUseGraph) note(req, code, message string, blocking bool) {
	g.Coverage.Complete = false
	g.Coverage.Notes = append(g.Coverage.Notes, domain.DeliveryUseCoverageNote{RequirementID: req, Code: code, Message: message, Blocking: blocking})
}
func (g *deliveryUseGraph) add(d domain.DeliveryUseDependency) error {
	if len(g.Dependencies) >= deliveryUseDependencyLimit {
		return domain.E("delivery_use_unavailable", "交付来源超过 5000 条上限，未按部分结果放行")
	}
	if !domain.ValidID(d.AssetID) || !domain.ValidSHA256(d.SHA256) || d.Size <= 0 {
		return domain.E("delivery_use_unavailable", "交付来源缺少完整的原件身份")
	}
	d.Key = "du-" + deliveryUseHash(d)
	g.Dependencies = append(g.Dependencies, d)
	return nil
}
func deliveryUseAsset(f domain.DeliveryFile, a domain.Row, kind string, original bool) domain.DeliveryUseDependency {
	return domain.DeliveryUseDependency{RequirementID: f.RequirementID, FileKind: f.Kind, Kind: kind, AssetID: domain.String(a, "id"), SHA256: domain.String(a, "sha256"), Size: int64(domain.Number(a, "size")), OriginalDistribution: original, RenderID: f.RenderID, AudioRenderID: f.AudioRenderID}
}
func deliveryUseIndex(rr []domain.Row) (map[string]domain.Row, error) {
	out := map[string]domain.Row{}
	for _, r := range rr {
		id := domain.String(r, "id")
		if !domain.ValidID(id) || out[id] != nil {
			return nil, domain.E("delivery_use_unavailable", "固定来源包含无效或重复身份")
		}
		out[id] = r
	}
	return out, nil
}
func deliveryUseInteger(r domain.Row, key string) (int64, error) {
	n := domain.Number(r, key)
	if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) || math.Abs(n) > 9007199254740991 {
		return 0, domain.E("delivery_use_unavailable", "固定来源的时间或修订不是可精确表示的整数")
	}
	return int64(n), nil
}

func deliveryUseScoped(r domain.Row, p domain.Project, asset bool) bool {
	if domain.String(r, "workspaceId") != p.WorkspaceID || domain.String(r, "projectId") != p.ID {
		return false
	}
	if asset {
		return true
	}
	revision, e := deliveryUseInteger(r, "revision")
	return domain.String(r, "branchId") == p.BranchID && e == nil && revision >= 1
}

// Each file resolves its own frozen render. Neither today's selected Take nor
// freeze's review snapshot can replace these historic production inputs.
func collectDeliveryUseDependencies(ctx context.Context, q querier, project, branch string, files []domain.DeliveryFile) (deliveryUseGraph, error) {
	g := newDeliveryUseGraph()
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return g, err
		}
		switch f.Kind {
		case "notes":
			g.note(f.RequirementID, "human_text", "固定用户正文；没有从文字推断来源或许可", false)
		case "cover":
			a, e := one(ctx, q, "assets", f.AssetID, project, false)
			if e != nil {
				return g, e
			}
			if e = g.add(deliveryUseAsset(f, a, "direct_file", true)); e != nil {
				return g, e
			}
			g.note(f.RequirementID, "flattened_composition_unverified", "只检查这份封面原件的记录；扁平图片的历史构成未核验", false)
		case "video", "audio", "subtitles", "source-project":
			render, snap, e := deliveryRenderForBinding(ctx, q, project, branch, f.RenderID, f.AudioRenderID)
			if e != nil {
				return g, e
			}
			if snap.Project.ID != project || snap.Project.BranchID != branch {
				return g, domain.E("delivery_use_unavailable", "固定导出来源的项目或方案不一致")
			}
			assets, e := deliveryUseIndex(snap.Assets)
			if e != nil {
				return g, e
			}
			takes, e := deliveryUseIndex(snap.Takes)
			if e != nil {
				return g, e
			}
			entities, e := deliveryUseIndex(snap.Entities)
			if e != nil {
				return g, e
			}
			tracks, e := deliveryUseIndex(snap.Tracks)
			if e != nil {
				return g, e
			}
			snapshotDigest := deliveryUseHash(snap)
			if f.Kind == "source-project" {
				source, _, err := DeliverySourceProject(snap)
				if err != nil {
					return g, err
				}
				for _, a := range source.Assets {
					d := deliveryUseAsset(f, a, "source_project_original", true)
					d.RenderSnapshotDigest = snapshotDigest
					if f.Source != nil {
						d.SourceProjectionDigest = f.Source.UseRecordsDigest
					}
					if err = g.add(d); err != nil {
						return g, err
					}
				}
				g.note(f.RequirementID, "source_project_scope", "检查源工程实际包含的原件；来源文字不扩展作品依赖集合", false)
				continue
			}
			if f.Kind != "audio" {
				if e = ValidateCaptionSources(snap); e != nil {
					return g, e
				}
			}
			if f.Kind == "audio" {
				out, err := one(ctx, q, "assets", domain.String(render, "asset_id"), project, false)
				if err != nil {
					return g, err
				}
				d := deliveryUseAsset(f, out, "direct_file", true)
				d.RenderSnapshotDigest = snapshotDigest
				if err = g.add(d); err != nil {
					return g, err
				}
				if err = addAudioDeliveryUseDependencies(&g, f, render, snap); err != nil {
					return g, err
				}
				// Independent WAV consumes no caption or font, even if its editable
				// snapshot retains captions for a separately bound SRT requirement.
				continue
			}

			if f.Kind == "video" {
				out, e := one(ctx, q, "assets", domain.String(render, "asset_id"), project, false)
				if e != nil {
					return g, e
				}
				d := deliveryUseAsset(f, out, "direct_file", true)
				d.RenderSnapshotDigest = snapshotDigest
				if e = g.add(d); e != nil {
					return g, e
				}
				if len(snap.Clips) == 0 || len(snap.Clips) > 150 {
					return g, domain.E("delivery_use_unavailable", "固定成片没有可完整核验的片段来源")
				}
				var expectedClipIDs, expectedAssetIDs []string
				seenClips := map[string]bool{}
				graphicPlanChecked := false
				for _, c := range snap.Clips {
					id := domain.String(c, "id")
					if domain.String(c, "kind") == "graphic" {
						if !domain.ValidID(id) || seenClips[id] {
							return g, domain.E("delivery_use_unavailable", "包装使用位置身份无效或重复")
						}
						if !graphicPlanChecked {
							if e = validateGraphicDeliveryRender(render, snap, out); e != nil {
								return g, e
							}
							graphicPlanChecked = true
						}
						aa, err := addGraphicDeliveryUse(&g, f, snap, c, snapshotDigest, assets, entities, tracks)
						if err != nil {
							return g, err
						}
						seenClips[id] = true
						expectedClipIDs = append(expectedClipIDs, id)
						expectedAssetIDs = append(expectedAssetIDs, aa...)
						continue
					}
					t := takes[domain.String(c, "takeId")]
					a := assets[domain.String(t, "assetId")]
					track := tracks[domain.String(c, "trackId")]
					if !domain.ValidID(id) || seenClips[id] || domain.String(c, "kind") == "placeholder" || t == nil || a == nil || track == nil || entities[domain.String(c, "entityId")] == nil || domain.String(t, "entityId") != domain.String(c, "entityId") || domain.String(c, "timelineId") != snap.Project.TimelineID || domain.String(track, "timelineId") != snap.Project.TimelineID {
						return g, domain.E("delivery_use_unavailable", "固定片段、Take、轨道与原件的身份链损坏")
					}
					if !deliveryUseScoped(c, snap.Project, false) || !deliveryUseScoped(t, snap.Project, false) || !deliveryUseScoped(track, snap.Project, false) || !deliveryUseScoped(entities[domain.String(c, "entityId")], snap.Project, false) || !deliveryUseScoped(a, snap.Project, true) {
						return g, domain.E("delivery_use_unavailable", "固定片段来源包含不同范围或无效修订")
					}
					seenClips[id] = true
					start, e := deliveryUseInteger(c, "startTick")
					if e != nil {
						return g, e
					}
					duration, e := deliveryUseInteger(c, "durationTick")
					if e != nil {
						return g, e
					}
					in, e := deliveryUseInteger(c, "sourceInTick")
					if e != nil {
						return g, e
					}
					rate := domain.DecodeRow(c["playbackRate"])
					num, e := deliveryUseInteger(rate, "numerator")
					if e != nil {
						return g, e
					}
					den, e := deliveryUseInteger(rate, "denominator")
					if e != nil {
						return g, e
					}
					if start < 0 || duration <= 0 || start+duration > 9007199254740991 || in < 0 || num <= 0 || den <= 0 || float64(num)/float64(den) < 0.125 || float64(num)/float64(den) > 8 || domain.Number(c, "timebase") != 1000 || domain.Number(c, "sourceTimebase") != 1000 {
						return g, domain.E("delivery_use_unavailable", "固定导出的时间基准或范围不可核验")
					}
					end, e := exactSourceAt(domain.Row{"start_tick": start, "source_in_tick": in, "playback_rate": rate}, start+duration)
					if e != nil {
						return g, e
					}
					if !strings.HasPrefix(domain.String(a, "mimeType"), "image/") && (domain.Number(a, "durationMs") <= 0 || float64(end) > domain.Number(a, "durationMs")+60) {
						return g, domain.E("delivery_use_unavailable", "固定片段超过原件范围")
					}
					d := deliveryUseAsset(f, a, "render_clip", false)
					d.RenderSnapshotDigest = snapshotDigest
					d.EntityID = domain.String(c, "entityId")
					d.TakeID = domain.String(t, "id")
					d.TakeRevision = int64(domain.Number(t, "revision"))
					d.ResourceID = id
					d.ResourceRevision = int64(domain.Number(c, "revision"))
					d.TrackID = domain.String(c, "trackId")
					d.TimelineID = snap.Project.TimelineID
					d.StartTick = start
					d.DurationTick = duration
					d.Timebase = 1000
					d.SourceInTick = in
					d.SourceOutTick = end
					d.SourceTimebase = 1000
					d.RateNumerator = num
					d.RateDenominator = den
					if e = g.add(d); e != nil {
						return g, e
					}
					expectedClipIDs = append(expectedClipIDs, id)
					expectedAssetIDs = append(expectedAssetIDs, d.AssetID)
				}
				report := domain.DecodeRow(render["report"])
				if len(report) == 0 {
					g.note(f.RequirementID, "legacy_render_report", "旧导出没有完整报告；已核对冻结片段来源，未验证历史编译器版本", false)
				} else {
					var clips, aa []string
					if strictValue(report["clipIds"], &clips) != nil || strictValue(report["assetIds"], &aa) != nil || !sameDeliveryUseIDs(clips, expectedClipIDs) || !sameDeliveryUseIDs(aa, expectedAssetIDs) {
						return g, domain.E("delivery_use_unavailable", "实际导出报告与冻结片段来源不一致")
					}
				}
				g.note(f.RequirementID, "producer_lineage_scope", "核对导出消费的固定输入；扁平输入内部派生和历史编译器版本未全部核验", false)
			}
			for _, c := range snap.Captions {
				anchor := domain.DecodeRow(c["sourceAnchor"])
				if len(anchor) == 0 {
					anchor = domain.DecodeRow(c["source_anchor"])
				}
				if len(anchor) == 0 {
					g.note(f.RequirementID, "handwritten_caption", "存在手写字幕；没有推断其媒体来源", false)
					continue
				}
				a := assets[domain.String(anchor, "assetId")]
				t := takes[domain.String(anchor, "takeId")]
				if a == nil || t == nil || domain.String(t, "assetId") != domain.String(a, "id") {
					return g, domain.E("delivery_use_unavailable", "字幕固定来源身份缺失")
				}
				var transcript domain.Row
				for _, tr := range snap.Transcripts {
					if domain.String(tr, "id") == domain.String(anchor, "transcriptId") {
						transcript = tr
						break
					}
				}
				document, source, err := decodeTranscript(transcript)
				if !deliveryUseScoped(c, snap.Project, false) || !deliveryUseScoped(transcript, snap.Project, false) || !deliveryUseScoped(t, snap.Project, false) || !deliveryUseScoped(a, snap.Project, true) {
					return g, domain.E("delivery_use_unavailable", "字幕来源包含不同范围或无效修订")
				}
				if err != nil || source.Timebase != 1000 || source.AssetID != domain.String(a, "id") || source.SHA256 != domain.String(a, "sha256") || source.TakeID != domain.String(t, "id") || source.EntityID != domain.String(t, "entityId") || entities[source.EntityID] == nil || source.StartTick < 0 || source.EndTick <= source.StartTick || float64(source.EndTick) > domain.Number(a, "durationMs") || source.DurationTick != int64(domain.Number(a, "durationMs")) {
					return g, domain.E("delivery_use_unavailable", "字幕的转录源字节与范围不可核验")
				}
				found := false
				for _, seg := range document.Segments {
					if seg.ID == domain.String(anchor, "segmentId") && seg.StartTick >= source.StartTick && seg.EndTick <= source.EndTick && seg.EndTick > seg.StartTick {
						found = true
					}
				}
				if !found {
					return g, domain.E("delivery_use_unavailable", "字幕句段不在固定转录源范围内")
				}
				d := deliveryUseAsset(f, a, "caption_source", false)
				d.RenderSnapshotDigest = snapshotDigest
				d.ResourceID = domain.String(c, "id")
				d.TakeID = domain.String(t, "id")
				d.EntityID = domain.String(t, "entityId")
				d.SourceTimebase = 1000
				d.SourceInTick = int64(domain.Number(anchor, "sourceStartTick"))
				d.SourceOutTick = int64(domain.Number(anchor, "sourceEndTick"))
				if d.SourceInTick < 0 || d.SourceOutTick <= d.SourceInTick || float64(d.SourceOutTick) > domain.Number(a, "durationMs") {
					return g, domain.E("delivery_use_unavailable", "字幕原件范围不可核验")
				}
				if e = g.add(d); e != nil {
					return g, e
				}
			}
			if len(snap.Captions) > 0 {
				g.note(f.RequirementID, "font_scope", "字幕字体不属于本片 Asset 使用记录覆盖范围", false)
			}
		default:
			return g, domain.E("delivery_use_unavailable", fmt.Sprintf("尚不能完整核验文件类型 %s", f.Kind))
		}
	}
	sort.Slice(g.Dependencies, func(i, j int) bool { return g.Dependencies[i].Key < g.Dependencies[j].Key })
	seen := map[string]bool{}
	for _, d := range g.Dependencies {
		seen[d.AssetID] = true
	}
	g.Coverage.DependencyCount = len(g.Dependencies)
	g.Coverage.AssetCount = len(seen)
	return g, nil
}
func sameDeliveryUseIDs(a, b []string) bool {
	a = append([]string(nil), a...)
	b = append([]string(nil), b...)
	sort.Strings(a)
	sort.Strings(b)
	return deliveryUseHash(a) == deliveryUseHash(b)
}
