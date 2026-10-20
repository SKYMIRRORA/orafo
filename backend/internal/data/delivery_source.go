package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"sort"
	"strings"
)

// DeliverySourceProject returns only the selected render's frozen editable graph.
// No current project query is permitted here. Generated delivery auxiliaries are
// excluded, and a real reference to one blocks packaging instead of being erased.
func DeliverySourceProject(frozen domain.Snapshot) (domain.Snapshot, domain.DeliverySourceSummary, error) {
	var out domain.Snapshot
	b, err := json.Marshal(frozen)
	if err != nil {
		return out, domain.DeliverySourceSummary{}, err
	}
	if err = json.Unmarshal(b, &out); err != nil {
		return out, domain.DeliverySourceSummary{}, err
	}
	out.History = []domain.Row{}
	out.Reviews = []domain.Row{}
	out.Checkpoints = []domain.Row{}
	out.Comments = []domain.Row{}
	all := out.Assets
	out.Assets = []domain.Row{}
	// Asset-library labels cover the whole project, including old delivery ZIPs.
	// They describe an asset; they do not make it an artwork dependency. Keep
	// labels only after resolving the actual frozen graph and asset provenance.
	allMetadata := out.AssetMetadata
	out.AssetMetadata = []domain.Row{}
	wanted := map[string]bool{}
	var scan func(any, string)
	scan = func(v any, key string) {
		if key == "brandKitPins" || key == "brandSource" || key == "sourceAudit" || key == "assetUseRecords" {
			return
		}
		if key == "brandRef" {
			scan(domain.DecodeRow(v)["assetId"], "assetId")
			return
		}
		switch n := v.(type) {
		case map[string]any:
			for k, v := range n {
				scan(v, k)
			}
		case domain.Row:
			for k, v := range n {
				scan(v, k)
			}
		case []any:
			for _, v := range n {
				scan(v, key)
			}
		case string:
			k := strings.ToLower(strings.ReplaceAll(key, "_", ""))
			if (strings.HasSuffix(k, "assetid") || strings.HasSuffix(k, "assetids")) && domain.ValidID(n) {
				wanted[n] = true
			}
			if (k == "url" || k == "src") && strings.HasPrefix(n, "/api/v1/assets/") {
				parts := strings.Split(strings.TrimPrefix(n, "/api/v1/assets/"), "/")
				if len(parts) > 0 && domain.ValidID(parts[0]) {
					wanted[parts[0]] = true
				}
			}
		}
	}
	scan(domain.DecodeRow(out), "")
	for _, r := range out.BrandKitPins {
		pin, e := brandPin(r)
		if e != nil {
			return out, domain.DeliverySourceSummary{}, e
		}
		for _, pv := range pin.Versions {
			for _, a := range pv.Assets {
				wanted[a.AssetID] = true
			}
		}
	}
	// Provenance can depend on another original asset; close that graph explicitly.
	for prev := -1; prev != len(wanted); {
		prev = len(wanted)
		for _, a := range all {
			if wanted[domain.String(a, "id")] {
				scan(a["metadata"], "metadata")
			}
		}
	}
	summary := domain.DeliverySourceSummary{EntityCount: len(out.Entities), UsageCount: len(out.Clips), CaptionCount: len(out.Captions), Assets: []domain.DeliverySourceAsset{}}
	for _, a := range all {
		id := domain.String(a, "id")
		purpose := domain.String(domain.DecodeRow(a["metadata"]), "purpose")
		if strings.HasPrefix(purpose, "delivery-") {
			if wanted[id] {
				return out, summary, &domain.Error{Code: "delivery_source_recursive", Message: "固定作品实际引用旧交付辅助文件，请先明确替换该依赖后重新导出", Details: domain.Row{"assetId": id, "name": a["name"]}}
			}
			summary.ExcludedAuxiliaryCount++
			continue
		}
		if !wanted[id] {
			continue
		}
		const maxSourceBytes int64 = 100 * 1024 * 1024
		size := int64(domain.Number(a, "size"))
		if size <= 0 {
			return out, summary, domain.E("metadata_invalid", "源工程原件缺少真实字节数")
		}
		if size > maxSourceBytes-summary.OriginalBytes {
			return out, summary, domain.E("file_too_large", "源工程依赖原件合计超过 100 MiB，无法形成当前大小上限内的工程包；不会删减原件凑包")
		}
		summary.OriginalBytes += size
		out.Assets = append(out.Assets, a)
		usages := []domain.DeliverySourceUsage{}
		for _, c := range out.Clips {
			var takeAsset string
			for _, t := range out.Takes {
				if t["id"] == c["takeId"] {
					takeAsset = domain.String(t, "assetId")
					break
				}
			}
			if takeAsset != id {
				continue
			}
			start, duration, sourceIn := int64(domain.Number(c, "startTick")), int64(domain.Number(c, "durationTick")), int64(domain.Number(c, "sourceInTick"))
			end, e := exactSourceAt(domain.Row{"start_tick": start, "source_in_tick": sourceIn, "playback_rate": c["playbackRate"]}, start+duration)
			if e != nil {
				return out, summary, e
			}
			usages = append(usages, domain.DeliverySourceUsage{ID: domain.String(c, "id"), SourceInTick: sourceIn, SourceOutTick: end, SourceTimebase: int64(domain.Number(c, "sourceTimebase")), StartTick: start, DurationTick: duration, Timebase: int64(domain.Number(c, "timebase"))})
		}
		summary.Assets = append(summary.Assets, domain.DeliverySourceAsset{ID: id, Name: domain.String(a, "name"), MIMEType: domain.String(a, "mimeType"), Size: int64(domain.Number(a, "size")), SHA256: domain.String(a, "sha256"), DurationMs: int64(domain.Number(a, "durationMs")), Usages: usages})
	}
	sort.Slice(out.Assets, func(i, j int) bool { return domain.String(out.Assets[i], "id") < domain.String(out.Assets[j], "id") })
	for id := range wanted {
		found := false
		for _, a := range out.Assets {
			if domain.String(a, "id") == id {
				found = true
				break
			}
		}
		if !found {
			return out, summary, &domain.Error{Code: "source_unavailable", Message: "固定快照的原件依赖缺失", Details: domain.Row{"assetId": id}}
		}
	}
	sort.Slice(summary.Assets, func(i, j int) bool { return summary.Assets[i].ID < summary.Assets[j].ID })
	// Policy evidence is typed data, never another artwork edge. Retain only
	// records whose actual original bytes belong to this source package.
	useRecords := []domain.AssetUseRecord{}
	for _, record := range out.AssetUseRecords {
		if wanted[record.AssetID] {
			useRecords = append(useRecords, record)
		}
	}
	out.AssetUseRecords = useRecords
	for _, metadata := range allMetadata {
		if wanted[domain.String(metadata, "assetId")] {
			out.AssetMetadata = append(out.AssetMetadata, metadata)
		}
	}
	if _, err = ValidateArchiveGraph(out); err != nil {
		return out, summary, err
	}
	graphOnly := out
	graphOnly.AssetUseRecords = nil
	b, err = json.Marshal(graphOnly)
	if err != nil {
		return out, summary, err
	}
	summary.SnapshotSHA256 = Hash(string(b))
	summary.UseRecordsDigest = deliveryUseHash(out.AssetUseRecords)
	return out, summary, nil
}

// projectDeliveryUseSource preserves the old render graph and overlays only the
// current typed source declarations for the originals actually being packaged.
// The separate digest fences preparation without modifying media_exports.
func projectDeliveryUseSource(ctx context.Context, q querier, p Principal, project string, frozen domain.Snapshot) (domain.Snapshot, domain.DeliverySourceSummary, error) {
	snap, summary, e := DeliverySourceProject(frozen)
	if e != nil {
		return snap, summary, e
	}
	ids := []domain.AssetUseIdentity{}
	for _, a := range snap.Assets {
		ids = append(ids, domain.AssetUseIdentity{AssetID: domain.String(a, "id"), SHA256: domain.String(a, "sha256"), Size: int64(domain.Number(a, "size"))})
	}
	snap.AssetUseRecords, e = LoadAssetUseRecords(ctx, q, p, project, ids, false)
	if e != nil {
		return snap, summary, e
	}
	summary.UseRecordsDigest = deliveryUseHash(snap.AssetUseRecords)
	return snap, summary, nil
}

func deliveryExpectedKind(req domain.DeliverableRequirement) string {
	if req.Role != "" {
		switch req.Role {
		case "audio":
			if req.Format == "wav" {
				return "audio"
			}
		case "video":
			if req.Format == "mp4" {
				return req.Role
			}
		case "cover":
			if req.Format == "png" || req.Format == "jpg" {
				return req.Role
			}
		case "subtitles":
			if req.Format == "srt" {
				return req.Role
			}
		case "source-project":
			if req.Format == "zip" {
				return req.Role
			}
		case "notes":
			if req.Format == "txt" || req.Format == "md" {
				return req.Role
			}
		}
		return ""
	}
	switch req.Format {
	case "mp4":
		return "video"
	case "png", "jpg":
		return "cover"
	case "srt":
		return "subtitles"
	}
	return ""
}

// DeliverySourceSnapshot loads the immutable render input, not a fresh project.
// Freeze recomputes the digest inside its command transaction before insertion.
func (s *Store) DeliverySourceSnapshot(ctx context.Context, p Principal, project, branch, renderID string) (domain.Snapshot, domain.DeliverySourceSummary, domain.Row, error) {
	return s.deliverySourceSnapshot(ctx, p, project, branch, renderID, "")
}
func (s *Store) DeliveryAudioSourceSnapshot(ctx context.Context, p Principal, project, branch, audioRenderID string) (domain.Snapshot, domain.DeliverySourceSummary, domain.Row, error) {
	return s.deliverySourceSnapshot(ctx, p, project, branch, "", audioRenderID)
}
func (s *Store) deliverySourceSnapshot(ctx context.Context, p Principal, project, branch, renderID, audioRenderID string) (domain.Snapshot, domain.DeliverySourceSummary, domain.Row, error) {
	var empty domain.Snapshot
	var summary domain.DeliverySourceSummary
	if e := s.CheckProject(ctx, p, project); e != nil {
		return empty, summary, nil, e
	}
	render, snap, e := deliveryRenderForBinding(ctx, s.Pool, project, branch, renderID, audioRenderID)
	if e != nil {
		return empty, summary, nil, e
	}
	snap, summary, e = projectDeliveryUseSource(ctx, s.Pool, p, project, snap)
	if e != nil {
		return empty, domain.DeliverySourceSummary{}, nil, e
	}
	if e = s.recheckDeliveryRead(ctx, p, project); e != nil {
		return empty, domain.DeliverySourceSummary{}, nil, e
	}
	audit := domain.Row{"kind": "orafo-fixed-render-source", "renderId": renderID, "renderProjectRevision": snap.Project.Revision, "snapshotSha256": summary.SnapshotSHA256, "useRecordsDigest": summary.UseRecordsDigest, "createdAt": render["created_at"], "approvalPolicy": "Historical context only; this imported project has no new approval.", "assetUsePolicy": "Source records contain user text and URLs. No URL is fetched; import does not inherit exceptions or approvals."}
	if audioRenderID != "" {
		delete(audit, "renderId")
		audit["kind"] = "orafo-fixed-audio-render-source"
		audit["audioRenderId"] = audioRenderID
	}
	return snap, summary, audit, e
}
