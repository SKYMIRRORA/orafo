package data

import (
	"encoding/json"
	"math/big"
	"orafo/internal/domain"
)

// This is the real editable timeline for the derivative, not an opaque JSON
// recipe. The master remains a fixed source asset; every cut, transform and
// subtitle stays independently editable through the original project importer.
func BuildSeriesVideoSourceProjectV1(plan domain.SeriesAdaptationInitialPlanV1, rules []domain.SeriesProtectionV1, draft domain.SeriesVariantDraftV1) (domain.Snapshot, domain.Row, error) {
	return BuildSeriesVideoSourceProjectWithDubbingV1(plan, rules, draft, nil)
}

func BuildSeriesVideoSourceProjectWithDubbingV1(plan domain.SeriesAdaptationInitialPlanV1, rules []domain.SeriesProtectionV1, draft domain.SeriesVariantDraftV1, dubbing *domain.SeriesDubbingSourceV1) (domain.Snapshot, domain.Row, error) {
	var out domain.Snapshot
	bad := func(message string) (domain.Snapshot, domain.Row, error) {
		return domain.Snapshot{}, nil, domain.E("series_video_incomplete", message)
	}
	check, e := domain.CheckSeriesVariantPlanV1(plan, rules, draft)
	if e != nil {
		return out, nil, e
	}
	if !check.ReadyForSample {
		return bad("本版内容和构图仍有未确认决定")
	}
	var spec domain.SeriesVariantSpecV1
	var identity domain.SeriesVariantIdentityV1
	for _, v := range plan.Input.Variants {
		if v.Key == draft.VariantKey {
			spec = v
		}
	}
	for _, v := range plan.Variants {
		if v.Key == draft.VariantKey {
			identity = v
		}
	}
	if identity.Key == "" || spec.Kind != "video" || len(draft.Pieces) > 150 {
		return bad("本版需要可实际执行的视频片段，最多150段；不会截断")
	}
	if spec.AudioPolicy == "dub" {
		if dubbing == nil || dubbing.Validate() != nil || dubbing.Plan.Source.Request.InvocationID != plan.InvocationID || dubbing.Plan.Source.Request.VariantKey != draft.VariantKey || dubbing.Plan.Source.Request.ExpectedPlanDigest != check.PlanDigest || dubbing.Plan.Source.MasterDigest != plan.MasterDigest || dubbing.Plan.DurationMS != spec.DurationMS {
			return bad("配音版须先固定已人工核对的实际声音与对齐结果")
		}
	} else if dubbing != nil {
		return bad("本版原声选择不能附带未经选定的配音")
	}
	assetID := ""
	if plan.Master.Selection.Media != nil {
		assetID = plan.Master.Selection.Media.AssetID
	}
	if plan.Master.Program != nil {
		assetID = plan.Master.Program.AssetID
	}
	var original domain.SeriesFrozenAssetV1
	for _, a := range plan.Master.Assets {
		if a.Pin.AssetID == assetID {
			original = a
		}
	}
	if original.Pin.AssetID == "" || original.Validate(plan.Master.Scope.ProjectID) != nil {
		return bad("固定主片的完整媒体证明缺失")
	}
	var width, height, videos, audios int
	var durationMS int64
	audio := false
	for _, s := range original.Proof.Streams {
		if s.Type == "video" {
			width, height = s.Width, s.Height
			videos++
			n := new(big.Int).Mul(big.NewInt(s.DurationPTS), big.NewInt(s.Timebase.Numerator))
			n.Mul(n, big.NewInt(1000))
			n.Quo(n, big.NewInt(s.Timebase.Denominator))
			if !n.IsInt64() {
				return bad("原视频时长超出可表示范围")
			}
			durationMS = n.Int64()
		}
		if s.Type == "audio" {
			audio = true
			audios++
		}
	}
	if width < 1 || height < 1 || videos != 1 || audios > 1 {
		return bad("固定主片没有可执行的视频轨道")
	}
	if spec.AudioPolicy == "preserve" && !audio {
		return bad("固定原件没有声音轨道，不能声明保留原声")
	}
	project := identity.EditProjectID
	id := func(kind string) string {
		return domain.SeriesAdaptationDerivedIDV1(plan.InvocationID, "editable-"+kind, draft.VariantKey)
	}
	branch, board, timeline := id("branch"), id("board"), id("timeline")
	row := func(v string) domain.Row {
		return domain.Row{"id": v, "workspaceId": plan.Master.Scope.WorkspaceID, "projectId": project, "branchId": branch, "revision": int64(1)}
	}
	out = domain.Snapshot{Project: domain.Project{ID: project, WorkspaceID: plan.Master.Scope.WorkspaceID, BranchID: branch, DefaultBranchID: branch, BranchHeadRevision: 1, BoardID: board, TimelineID: timeline, Name: spec.Title, Kind: "narrative", Status: "active", Tags: []string{}, Revision: 1}, Brief: row(id("brief")), Timeline: row(timeline), Entities: []domain.Row{}, BoardItems: []domain.Row{}, Relations: []domain.Row{}, Assets: []domain.Row{}, Takes: []domain.Row{}, Tracks: []domain.Row{}, Clips: []domain.Row{}, Captions: []domain.Row{}, Comments: []domain.Row{}, History: []domain.Row{}, Checkpoints: []domain.Row{}, Reviews: []domain.Row{}, Constraints: []domain.Row{}}
	out.Brief["goal"] = plan.Input.Goal
	out.Brief["durationSeconds"] = float64(spec.DurationMS) / 1000
	out.Brief["deliverables"] = []any{}
	out.Brief["document"] = domain.BriefDocument{SchemaVersion: 1, Goal: plan.Input.Goal, Facts: []domain.BriefFact{}, Constraints: []domain.GoalConstraint{}, Questions: []domain.OpenQuestion{}, Deliverables: []domain.DeliverableRequirement{}}
	out.Timeline["name"] = "本版剪辑"
	out.Timeline["timebase"] = int64(1000)
	out.Timeline["frameRate"] = domain.RenderRational{Numerator: 25, Denominator: 1}
	entity, take, track := row(id("source-entity")), row(id("source-take")), row(id("video-track"))
	entity["type"], entity["title"], entity["content"], entity["properties"] = "video", "固定主作品", "", domain.Row{}
	take["entityId"], take["assetId"], take["label"], take["status"], take["selected"], take["provenance"] = entity["id"], assetID, "固定原片", "candidate", false, domain.Row{}
	track["timelineId"], track["kind"], track["name"], track["order"], track["muted"], track["locked"] = timeline, "video", "本版画面", 0, false, false
	// The original archive importer consumes sortOrder; the render projection
	// consumes order. Both represent the same persisted track order.
	track["sortOrder"] = 0
	out.Entities = append(out.Entities, entity)
	out.Takes = append(out.Takes, take)
	out.Tracks = append(out.Tracks, track)
	item := row(id("board-item"))
	item["boardId"], item["entityId"], item["x"], item["y"], item["width"], item["height"] = board, entity["id"], 80, 80, 320, 180
	out.BoardItems = append(out.BoardItems, item)
	out.Assets = append(out.Assets, domain.Row{"id": assetID, "workspaceId": plan.Master.Scope.WorkspaceID, "projectId": project, "name": original.Pin.Name, "mimeType": original.Pin.MIMEType, "size": original.Pin.Size, "sha256": original.Pin.SHA256, "width": width, "height": height, "durationMs": durationMS, "metadata": domain.Row{}})
	visuals := map[string]domain.ClipVisual{}
	for _, v := range draft.Visuals {
		visuals[v.PieceID] = v.Visual
	}
	for _, p := range draft.Pieces {
		clip := row(domain.SeriesAdaptationDerivedIDV1(plan.InvocationID, "editable-clip", draft.VariantKey+":"+p.ID))
		rate := new(big.Rat).SetFrac64(p.Source.EndTick-p.Source.StartTick, p.Target.EndTick-p.Target.StartTick)
		clip["timelineId"], clip["trackId"], clip["entityId"], clip["takeId"], clip["kind"] = timeline, track["id"], entity["id"], take["id"], "media"
		clip["startTick"], clip["durationTick"], clip["timebase"], clip["sourceTimebase"], clip["sourceInTick"] = p.Target.StartTick, p.Target.EndTick-p.Target.StartTick, int64(1000), int64(1000), p.Source.StartTick
		clip["playbackRate"] = domain.RenderRational{Numerator: rate.Num().Int64(), Denominator: rate.Denom().Int64()}
		clip["volume"] = 1
		if spec.AudioPolicy == "mute" || spec.AudioPolicy == "dub" {
			clip["volume"] = 0
		}
		clip["visual"] = visuals[p.ID]
		out.Clips = append(out.Clips, clip)
	}
	texts := map[string]string{}
	for _, u := range draft.TargetText {
		texts[u.ID] = u.Text
	}
	for _, c := range draft.Captions {
		if dubbing != nil {
			continue
		}
		r := row(domain.SeriesAdaptationDerivedIDV1(plan.InvocationID, "editable-caption", draft.VariantKey+":"+c.UnitID))
		r["timelineId"], r["text"], r["startTick"], r["endTick"], r["timebase"], r["style"] = timeline, texts[c.UnitID], c.Range.StartTick, c.Range.EndTick, int64(1000), draft.CaptionStyle
		out.Captions = append(out.Captions, r)
	}
	if dubbing != nil {
		c, p := dubbing.Candidate, dubbing.Plan
		entity, take, track, clip := row(id("dub-entity")), row(id("dub-take")), row(id("dub-track")), row(id("dub-clip"))
		entity["type"], entity["title"], entity["content"], entity["properties"] = "audio", "人工核对的本版拼接", "", domain.Row{}
		take["entityId"], take["assetId"], take["label"], take["status"], take["selected"], take["provenance"] = entity["id"], c.AssetID, "固定本版声音", "candidate", false, domain.Row{"assemblyPlanDigest": p.Digest, "sourceDigest": p.SourceDigest}
		track["timelineId"], track["kind"], track["name"], track["order"], track["sortOrder"], track["muted"], track["locked"] = timeline, "audio", "本版配音", 1, 1, false, false
		clip["timelineId"], clip["trackId"], clip["entityId"], clip["takeId"], clip["kind"] = timeline, track["id"], entity["id"], take["id"], "media"
		clip["startTick"], clip["durationTick"], clip["timebase"], clip["sourceTimebase"], clip["sourceInTick"], clip["playbackRate"], clip["volume"] = int64(0), p.DurationMS, int64(1000), int64(1000), int64(0), domain.RenderRational{Numerator: 1, Denominator: 1}, 1
		out.Entities = append(out.Entities, entity)
		out.Takes = append(out.Takes, take)
		out.Tracks = append(out.Tracks, track)
		out.Clips = append(out.Clips, clip)
		out.Assets = append(out.Assets, domain.Row{"id": c.AssetID, "workspaceId": plan.Master.Scope.WorkspaceID, "projectId": project, "name": "本版逐句拼接.wav", "mimeType": "audio/wav", "size": c.Bytes, "sha256": c.SHA256, "durationMs": p.DurationMS, "metadata": domain.Row{}})
		placed := map[string]domain.SeriesTimeRangeV1{}
		for _, planned := range draft.Captions {
			placed[planned.UnitID] = planned.Range
		}
		actual := map[string]domain.SeriesTimeRangeV1{}
		for _, caption := range p.Captions {
			x, exists := actual[caption.SegmentID]
			if !exists {
				x = domain.SeriesTimeRangeV1{StartTick: caption.StartMS, EndTick: caption.EndMS, Timebase: 1000}
			} else {
				x.StartTick = min(x.StartTick, caption.StartMS)
				x.EndTick = max(x.EndTick, caption.EndMS)
			}
			actual[caption.SegmentID] = x
			if domain.SeriesVariantCaptionLanguageV1(spec, draft) != "" {
				r := row(domain.SeriesAdaptationDerivedIDV1(plan.InvocationID, "editable-asr-caption", draft.VariantKey+":"+caption.SegmentID+":"+caption.PartID))
				r["timelineId"], r["text"], r["startTick"], r["endTick"], r["timebase"], r["style"] = timeline, caption.Text, caption.StartMS, caption.EndMS, int64(1000), draft.CaptionStyle
				out.Captions = append(out.Captions, r)
			}
		}
		if domain.SeriesVariantCaptionLanguageV1(spec, draft) != "" {
			for _, unit := range draft.TargetText {
				if actual[unit.ID] != placed[unit.ID] {
					return bad("本版已确认字幕时点与实际校时声音不一致，请明确采用实际时点后重新核对")
				}
			}
		}
		seen := map[string]bool{c.AssetID: true}
		for _, part := range p.Source.Parts {
			source := part.Candidate
			if seen[source.AssetID] {
				continue
			}
			seen[source.AssetID] = true
			out.Assets = append(out.Assets, domain.Row{"id": source.AssetID, "workspaceId": plan.Master.Scope.WorkspaceID, "projectId": project, "name": "原句-" + part.SegmentID + ".wav", "mimeType": "audio/wav", "size": source.Bytes, "sha256": source.SHA256, "durationMs": (source.Samples + 23) / 24, "metadata": domain.Row{}})
		}
	}
	encoded, e := json.Marshal(out)
	if e != nil {
		return domain.Snapshot{}, nil, e
	}
	if e = json.Unmarshal(encoded, &out); e != nil {
		return domain.Snapshot{}, nil, e
	}
	if _, e = ValidateArchiveGraph(out); e != nil {
		return domain.Snapshot{}, nil, e
	}
	audit := domain.Row{"schemaVersion": 1, "kind": "series-adaptation-editable-video", "invocationId": plan.InvocationID, "variantKey": draft.VariantKey, "masterDigest": plan.MasterDigest, "variantPlanDigest": check.PlanDigest, "protectionDigest": check.ProtectionDigest, "snapshotSHA256": Hash(string(encoded)), "draft": draft, "sourceAsset": original, "approvalPolicy": "The fixed master is retained. Imported cuts, visual transforms and captions are editable, not new approvals."}
	if dubbing != nil {
		audit["dubbing"] = dubbing
	}
	return out, audit, nil
}
