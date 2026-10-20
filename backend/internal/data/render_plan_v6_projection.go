package data

import (
	"math/big"
	"orafo/internal/domain"
)

// Checks the accepted source projection independently from the compiler. Probe
// facts still require the worker's byte/probe recheck; no latest timeline is read.
func validateRenderSourceProjectionV6(s domain.Snapshot, p domain.RenderPlanV6) error {
	bad := func() error {
		return domain.E("render_plan_unsupported", "V6计划来源投影与原固定快照不一致")
	}
	scope := p.Scope
	pr := s.Project
	if pr.ID != scope.ProjectID || pr.WorkspaceID != scope.WorkspaceID || pr.BranchID != scope.BranchID || pr.Revision != scope.ProjectRevision || pr.BranchHeadRevision != scope.BranchHeadRevision || pr.TimelineID != scope.TimelineID || domain.String(s.Timeline, "id") != scope.TimelineID || int64(domain.Number(s.Timeline, "revision")) != scope.TimelineRevision {
		return bad()
	}
	index := func(rows []domain.Row) (map[string]domain.Row, bool) {
		out := map[string]domain.Row{}
		for _, r := range rows {
			id := domain.String(r, "id")
			if !ValidRenderIDV6(id) || out[id] != nil {
				return nil, false
			}
			out[id] = r
		}
		return out, true
	}
	tracks, ok := index(s.Tracks)
	if !ok {
		return bad()
	}
	entities, ok := index(s.Entities)
	if !ok {
		return bad()
	}
	takes, ok := index(s.Takes)
	if !ok {
		return bad()
	}
	assets, ok := index(s.Assets)
	if !ok {
		return bad()
	}
	clips, ok := index(s.Clips)
	if !ok {
		return bad()
	}
	if len(tracks) != len(p.Tracks) {
		return bad()
	}
	seen := map[string]bool{}
	for _, t := range p.Tracks {
		r := tracks[t.ID]
		if r == nil || seen[t.ID] || domain.String(r, "timelineId") != scope.TimelineID || t.Revision != int64(domain.Number(r, "revision")) || t.Kind != domain.String(r, "kind") || t.Order != int64(domain.Number(r, "order")) || t.Muted != (r["muted"] == true) || t.Locked != (r["locked"] == true) {
			return bad()
		}
		seen[t.ID] = true
	}
	wanted := map[string]bool{}
	seen = map[string]bool{}
	var end int64
	for _, u := range p.Usages {
		r := clips[u.UsageID]
		if r == nil || seen[u.UsageID] || domain.String(r, "kind") != "media" {
			return bad()
		}
		seen[u.UsageID] = true
		t, e, k := tracks[u.TrackID], entities[u.EntityID], takes[u.TakeID]
		if t == nil || e == nil || k == nil || domain.String(k, "entityId") != u.EntityID || domain.String(k, "assetId") != u.AssetID || domain.String(r, "trackId") != u.TrackID || domain.String(r, "entityId") != u.EntityID || domain.String(r, "takeId") != u.TakeID || domain.String(r, "timelineId") != scope.TimelineID || int64(domain.Number(r, "revision")) != u.UsageRevision || int64(domain.Number(e, "revision")) != u.EntityRevision || int64(domain.Number(k, "revision")) != u.TakeRevision || int64(domain.Number(t, "revision")) != u.TrackRevision {
			return bad()
		}
		start, duration, source := int64(domain.Number(r, "startTick")), int64(domain.Number(r, "durationTick")), int64(domain.Number(r, "sourceInTick"))
		if domain.Number(r, "timebase") != 1000 || domain.Number(r, "sourceTimebase") != 1000 || u.Program != (domain.RenderTickRange{StartTick: start, EndTick: start + duration, Timebase: 1000}) || u.Source.Timebase != 1000 || u.GainLinear != domain.Number(r, "volume") {
			return bad()
		}
		rate, er := rateRat(domain.DecodeRow(r["playbackRate"]))
		if er != nil || !rate.Num().IsInt64() || !rate.Denom().IsInt64() || u.PlaybackRate != (domain.RenderRational{Numerator: rate.Num().Int64(), Denominator: rate.Denom().Int64()}) {
			return bad()
		}
		sourceEnd := new(big.Rat).Add(new(big.Rat).SetInt64(source), new(big.Rat).Mul(new(big.Rat).SetInt64(duration), rate))
		if !sourceEnd.Num().IsInt64() || !sourceEnd.Denom().IsInt64() || u.Source.Start != (domain.RenderRational{Numerator: source, Denominator: 1}) || u.Source.End != (domain.RenderRational{Numerator: sourceEnd.Num().Int64(), Denominator: sourceEnd.Denom().Int64()}) {
			return bad()
		}
		wanted[u.AssetID] = true
		end = max(end, start+duration)
	}
	for _, v := range p.Placeholders {
		r := clips[v.UsageID]
		if r == nil || seen[v.UsageID] || domain.String(r, "kind") != "placeholder" {
			return bad()
		}
		seen[v.UsageID] = true
		start, duration := int64(domain.Number(r, "startTick")), int64(domain.Number(r, "durationTick"))
		if v.Program != (domain.RenderTickRange{StartTick: start, EndTick: start + duration, Timebase: 1000}) || v.Title != domain.String(entities[domain.String(r, "entityId")], "title") {
			return bad()
		}
		end = max(end, start+duration)
	}

	for _, g := range p.Graphics {
		r := clips[g.UsageID]
		if r == nil || seen[g.UsageID] || ValidateGraphicSnapshot(s, r) != nil {
			return bad()
		}
		original, err := domain.GraphicClipFrom(r["graphic"])
		if err != nil || original == nil || domain.RenderDigest(*original) != domain.RenderDigest(g.Graphic) {
			return bad()
		}
		seen[g.UsageID] = true
		for _, layer := range g.Graphic.Design.Document.Elements {
			if layer.AssetID != nil {
				wanted[*layer.AssetID] = true
			}
		}
		end = max(end, g.Program.EndTick)
	}
	if len(seen) != len(clips) || end != p.Output.ProgramDurationTick || len(wanted) != len(p.Sources) {
		return bad()
	}
	seen = map[string]bool{}
	for _, v := range p.Sources {
		a := assets[v.AssetID]
		if !wanted[v.AssetID] || seen[v.AssetID] || a == nil || v.ProjectID != pr.ID || v.SHA256 != domain.String(a, "sha256") || v.Size != int64(domain.Number(a, "size")) || v.MIMEType != domain.String(a, "mimeType") {
			return bad()
		}
		seen[v.AssetID] = true
	}
	captions, ok := index(s.Captions)
	if !ok || len(captions) != len(p.Captions) {
		return bad()
	}
	seen = map[string]bool{}
	for _, c := range p.Captions {
		r := captions[c.ID]
		if r == nil || seen[c.ID] || c.Revision != int64(domain.Number(r, "revision")) || c.StartTick != int64(domain.Number(r, "startTick")) || c.EndTick != int64(domain.Number(r, "endTick")) || c.Timebase != int64(domain.Number(r, "timebase")) || c.Text != domain.String(r, "text") {
			return bad()
		}
		seen[c.ID] = true
		anchor := r["sourceAnchor"]
		if anchor == nil {
			anchor = domain.Row{}
		}
		if !renderCaptionStyleMatches(r["style"], c.Style) || domain.RenderDigest(anchor) != domain.RenderDigest(c.SourceAnchor) {
			return bad()
		}
	}
	return nil
}
