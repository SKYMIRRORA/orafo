package data

import (
	"encoding/json"
	"orafo/internal/domain"
	"sort"
)

// BuildSeriesBoardSourceProjectV1 produces a declared derivative editing graph
// from the exact human-reviewed draft. It does not claim a saved project or
// human-approved render exists. Publication must separately verify the actual
// accepted candidate. ImportProject establishes the new editable lineage.
func BuildSeriesBoardSourceProjectV1(plan domain.SeriesAdaptationInitialPlanV1, rules []domain.SeriesProtectionV1, draft domain.SeriesVariantDraftV1, originals []domain.SeriesFrozenAssetV1) (domain.Snapshot, domain.Row, error) {
	var out domain.Snapshot
	check, e := domain.CheckSeriesVariantPlanV1(plan, rules, draft)
	if e != nil {
		return out, nil, e
	}
	if !check.ReadyForSample || draft.Board == nil {
		return out, nil, domain.E("series_source_project_incomplete", "本版完整编辑稿尚未确认")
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
	if identity.Key == "" || spec.Kind == "video" {
		return out, nil, domain.E("series_source_project_incomplete", "当前不是可编辑静态版")
	}
	project := identity.EditProjectID
	derived := func(kind string) string {
		return domain.SeriesAdaptationDerivedIDV1(plan.InvocationID, "editable-"+kind, draft.VariantKey)
	}
	branch, board, timeline := derived("branch"), derived("board"), derived("timeline")
	row := func(id string) domain.Row {
		return domain.Row{"id": id, "projectId": project, "workspaceId": plan.Master.Scope.WorkspaceID, "branchId": branch, "revision": int64(1)}
	}
	out = domain.Snapshot{Project: domain.Project{ID: project, WorkspaceID: plan.Master.Scope.WorkspaceID, BranchID: branch, DefaultBranchID: branch, BranchHeadRevision: 1, BoardID: board, TimelineID: timeline, Name: spec.Title, Kind: "visual", Status: "active", Tags: []string{}, Revision: 1}, Brief: row(derived("brief")), Timeline: row(timeline), Entities: []domain.Row{}, BoardItems: []domain.Row{}, Relations: []domain.Row{}, Assets: []domain.Row{}, Takes: []domain.Row{}, Tracks: []domain.Row{}, Clips: []domain.Row{}, Captions: []domain.Row{}, Comments: []domain.Row{}, History: []domain.Row{}, Checkpoints: []domain.Row{}, Reviews: []domain.Row{}, Constraints: []domain.Row{}}
	out.Brief["document"] = domain.BriefDocument{SchemaVersion: 1, Goal: plan.Input.Goal, Facts: []domain.BriefFact{}, Constraints: []domain.GoalConstraint{}, Questions: []domain.OpenQuestion{}, Deliverables: []domain.DeliverableRequirement{}}
	out.Brief["goal"] = plan.Input.Goal
	out.Brief["durationSeconds"] = 0
	out.Brief["deliverables"] = []any{}
	out.Timeline["name"] = "创作时间线"
	out.Timeline["timebase"] = 1000
	out.Timeline["frameRate"] = domain.RenderRational{Numerator: 25, Denominator: 1}
	entity := row(identity.OutputEntityID)
	entity["type"], entity["title"], entity["content"], entity["properties"] = "design", spec.Title, "", draft.Board
	out.Entities = append(out.Entities, entity)
	item := row(derived("board-item"))
	item["boardId"], item["entityId"], item["x"], item["y"], item["width"], item["height"] = board, identity.OutputEntityID, 80, 80, 320, max(60, float64(spec.Height)*320/float64(spec.Width))
	out.BoardItems = append(out.BoardItems, item)
	allowed := map[string]domain.SeriesFrozenAssetV1{}
	for _, a := range plan.Master.Assets {
		allowed[a.Pin.AssetID] = a
	}
	if plan.Master.Design == nil {
		frame, e := domain.SeriesFrameAssetIdentityV1(plan, draft, spec)
		if e != nil {
			return domain.Snapshot{}, nil, e
		}
		for _, a := range originals {
			if a.Pin.AssetID == frame && a.Validate(plan.Master.Scope.ProjectID) == nil && a.Proof.Image != nil && a.Proof.Image.Width == spec.Width && a.Proof.Image.Height == spec.Height {
				allowed[a.Pin.AssetID] = a
			}
		}
	}
	provided := map[string]domain.SeriesFrozenAssetV1{}
	for _, a := range originals {
		if _, exists := provided[a.Pin.AssetID]; exists {
			return domain.Snapshot{}, nil, domain.E("series_source_project_incomplete", "原件身份重复")
		}
		provided[a.Pin.AssetID] = a
	}
	used := map[string]bool{}
	for _, l := range draft.Board.Elements {
		if l.Type != "image" || used[l.AssetID] {
			continue
		}
		a, ok := allowed[l.AssetID]
		actual, present := provided[l.AssetID]
		want, _ := json.Marshal(a)
		got, _ := json.Marshal(actual)
		if !ok || !present || string(want) != string(got) || a.Validate(plan.Master.Scope.ProjectID) != nil {
			return domain.Snapshot{}, nil, domain.E("series_source_project_incomplete", "原图像完整证明缺失或已变化")
		}
		asset := domain.Row{"id": a.Pin.AssetID, "projectId": project, "workspaceId": plan.Master.Scope.WorkspaceID, "name": a.Pin.Name, "mimeType": a.Pin.MIMEType, "size": a.Pin.Size, "sha256": a.Pin.SHA256, "width": a.Proof.Image.Width, "height": a.Proof.Image.Height, "durationMs": int64(0), "metadata": domain.Row{}}
		out.Assets = append(out.Assets, asset)
		used[l.AssetID] = true
	}
	if len(used) != len(provided) {
		return domain.Snapshot{}, nil, domain.E("series_source_project_incomplete", "源工程不能包含未使用的原件")
	}
	sort.Slice(out.Assets, func(i, j int) bool { return domain.String(out.Assets[i], "id") < domain.String(out.Assets[j], "id") })
	// Normalize nested objects into the existing archive vocabulary before the
	// public importer consumes it. No method receipts become imported approvals.
	b, e := json.Marshal(out)
	if e != nil {
		return domain.Snapshot{}, nil, e
	}
	if e = json.Unmarshal(b, &out); e != nil {
		return domain.Snapshot{}, nil, e
	}
	if _, e = ValidateArchiveGraph(out); e != nil {
		return domain.Snapshot{}, nil, e
	}
	audit := domain.Row{"schemaVersion": 1, "kind": "series-adaptation-editable-derivative", "invocationId": plan.InvocationID, "variantKey": draft.VariantKey, "masterDigest": plan.MasterDigest, "variantPlanDigest": check.PlanDigest, "protectionDigest": check.ProtectionDigest, "snapshotSHA256": Hash(string(b)), "fonts": plan.Master.Fonts, "draft": draft, "approvalPolicy": "Import creates a new editable lineage. Source checks are evidence, not new approvals."}
	if len(plan.Input.OutputFonts) > 0 {
		audit["outputFonts"] = plan.Input.OutputFonts
	}
	return out, audit, nil
}
