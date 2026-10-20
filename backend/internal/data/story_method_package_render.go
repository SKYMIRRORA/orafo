package data

import (
	"encoding/json"
	"orafo/internal/domain"
)

// Read the original fixed render protocol. A later delivery command advances
// project revisions, so current edit resources are compared separately.
func storyFixedRender(row domain.Row, snap domain.Snapshot) (version int, digest string, scope domain.RenderScope, output domain.RenderOutput, err error) {
	bad := func() (int, string, domain.RenderScope, domain.RenderOutput, error) {
		return 0, "", scope, output, storyActionConflict("成片的固定计划、实际报告或原快照无法完整核验")
	}
	raw := marshalJSON(row["options"])
	var common StoredRenderOptions
	if json.Unmarshal(raw, &common) != nil {
		return bad()
	}
	version = common.SchemaVersion
	var valid error
	switch version {
	case 2:
		p := common.RenderPlan
		digest, scope, output = p.PlanDigest, p.Scope, p.Output
		valid = domain.ValidateRenderPlanIdentity(p)
	case 3:
		var opt StoredRenderOptionsV3
		if json.Unmarshal(raw, &opt) != nil {
			return bad()
		}
		p := opt.RenderPlan
		digest, scope, output = p.PlanDigest, p.Scope, p.Output
		valid = domain.ValidateRenderPlanIdentityV3(p)
		if valid == nil {
			valid = domain.ValidateRenderVisualSnapshotV3(snap, p)
		}
	case 4:
		var opt StoredRenderOptionsV4
		if json.Unmarshal(raw, &opt) != nil {
			return bad()
		}
		p := opt.RenderPlan
		digest, scope, output = p.PlanDigest, p.Scope, p.Output
		valid = domain.ValidateRenderPlanIdentityV4(p)
		if valid == nil {
			valid = domain.ValidateRenderVisualSnapshotV4(snap, p)
		}
	case 5:
		var opt StoredRenderOptionsV5
		if json.Unmarshal(raw, &opt) != nil {
			return bad()
		}
		p := opt.RenderPlan
		digest, scope, output = p.PlanDigest, p.Scope, p.Output
		valid = validateStoredRenderV5(snap, opt)
	default:
		return bad()
	}
	want := 2
	for _, c := range snap.Clips {
		if c["visual"] != nil {
			want = max(want, 3)
		}
		if c["audioFades"] != nil {
			want = max(want, 4)
		}
		if c["pictureMotion"] != nil {
			want = 5
		}
	}
	pr := snap.Project
	if valid != nil || version != want || common.Mode != "final" || output.Mode != "final" || common.Width != output.Width || common.Height != output.Height || common.RequestIdentity != (RenderRequestIdentity{BranchID: scope.BranchID, Mode: "final", Width: output.Width, Height: output.Height, ExpectedPlanDigest: digest}) || scope.ProjectID != pr.ID || scope.WorkspaceID != pr.WorkspaceID || scope.BranchID != pr.BranchID || scope.ProjectRevision != pr.Revision || scope.BranchHeadRevision != pr.BranchHeadRevision || scope.TimelineID != pr.TimelineID || scope.TimelineID != domain.String(snap.Timeline, "id") || scope.TimelineRevision != int64(domain.Number(snap.Timeline, "revision")) {
		return bad()
	}
	actual, e := domain.RenderSnapshotDigest(snap)
	if e != nil || actual != scope.SnapshotDigest {
		return bad()
	}
	var report struct {
		RenderPlan struct {
			PlanDigest string `json:"planDigest"`
		} `json:"renderPlan"`
		Output struct {
			SHA256 string `json:"sha256"`
			Size   int64  `json:"size"`
		} `json:"output"`
	}
	if json.Unmarshal(marshalJSON(row["report"]), &report) != nil || report.RenderPlan.PlanDigest != digest || !domain.ValidSHA256(report.Output.SHA256) || report.Output.Size < 1 {
		return bad()
	}
	// The actual output Asset is queried by the caller; retain and compare the
	// report's byte identity there rather than trusting its filename or status.
	return version, digest, scope, output, nil
}
