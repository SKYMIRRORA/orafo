package data

import "orafo/internal/domain"

// ValidateGraphicSnapshot is shared by V6 admission and source-package checks.
// It reads the exact approved usage and never searches for replacement text.
func ValidateGraphicSnapshot(snap domain.Snapshot, row domain.Row) error {
	return validateGraphicSnapshot(snap, row, true)
}
func validateGraphicSnapshot(snap domain.Snapshot, row domain.Row, requireResolved bool) error {
	g, err := domain.GraphicClipFrom(row["graphic"])
	if err != nil {
		return err
	}
	bad := func() error {
		return domain.E("graphic_anchor_review_required", "包装位置或原设计来源已变化，请重新核对；原位置和文档保留")
	}
	if g == nil || domain.String(row, "kind") != "graphic" || domain.String(row, "entityId") != g.Design.EntityID || domain.String(row, "timelineId") != snap.Project.TimelineID || int64(domain.Number(row, "startTick")) != g.Resolution.StartTick || int64(domain.Number(row, "durationTick")) != g.Timing.DurationTick || domain.Number(row, "timebase") != 1000 || domain.Number(row, "sourceTimebase") != 1000 || domain.String(row, "takeId") != "" || domain.Number(row, "sourceInTick") != 0 || domain.Number(row, "volume") != 0 || row["visual"] != nil || row["pictureMotion"] != nil || row["audioFades"] != nil || (requireResolved && g.Resolution.State != "resolved") {
		return bad()
	}
	rate := domain.DecodeRow(row["playbackRate"])
	if len(rate) != 2 || domain.Number(rate, "numerator") != 1 || domain.Number(rate, "denominator") != 1 {
		return bad()
	}
	found := false
	for _, e := range snap.Entities {
		if domain.String(e, "id") == g.Design.EntityID {
			found = domain.String(e, "type") == "design" && int64(domain.Number(e, "revision")) >= g.Design.Revision
			if found && int64(domain.Number(e, "revision")) == g.Design.Revision {
				d, er := graphicArchiveDocument(e["properties"])
				found = er == nil && domain.RenderDigest(d) == g.Design.DocumentDigest
			}
		}
	}
	if !found {
		return bad()
	}
	if e := graphicArchiveImageReferences(snap, g); e != nil {
		return e
	}
	trackOK := false
	for _, t := range snap.Tracks {
		if domain.String(t, "id") == domain.String(row, "trackId") {
			trackOK = domain.String(t, "timelineId") == snap.Project.TimelineID && (domain.String(t, "kind") == "video" || domain.String(t, "kind") == "image")
		}
	}
	if !trackOK {
		return bad()
	}
	if !requireResolved && g.Resolution.State != "resolved" {
		return nil
	}
	if g.Anchor.Absolute != nil {
		return nil
	}
	a := g.Anchor.Source
	var source *domain.GraphicSourceViewV1
	for _, t := range snap.Transcripts {
		if domain.String(t, "id") == a.TranscriptID {
			d, origin, e := decodeTranscript(t)
			if e != nil {
				return e
			}
			if e = validateTranscript(d, origin); e != nil {
				return e
			}
			for _, seg := range d.Segments {
				if seg.ID == a.SegmentID {
					source = &domain.GraphicSourceViewV1{Alignment: seg.Alignment, TranscriptID: a.TranscriptID, TranscriptRevision: int64(domain.Number(t, "revision")), SegmentID: seg.ID, SegmentText: seg.Text, SourceStartTick: seg.StartTick, SourceEndTick: seg.EndTick, TakeID: origin.TakeID, AssetID: origin.AssetID, AssetSHA256: origin.SHA256}
				}
			}
		}
	}
	var usage *domain.GraphicUsageViewV1
	for _, u := range snap.Clips {
		if domain.String(u, "id") == a.UsageID {
			rate := domain.DecodeRow(u["playbackRate"])
			usage = &domain.GraphicUsageViewV1{ID: a.UsageID, Revision: int64(domain.Number(u, "revision")), Kind: domain.String(u, "kind"), TakeID: domain.String(u, "takeId"), StartTick: int64(domain.Number(u, "startTick")), DurationTick: int64(domain.Number(u, "durationTick")), SourceInTick: int64(domain.Number(u, "sourceInTick")), Timebase: int64(domain.Number(u, "timebase")), SourceTimebase: int64(domain.Number(u, "sourceTimebase")), PlaybackRate: domain.RenderRational{Numerator: int64(domain.Number(rate, "numerator")), Denominator: int64(domain.Number(rate, "denominator"))}}
		}
	}
	resolved := domain.ResolveGraphicAnchorV1(g.Anchor, source, usage)
	if resolved.State != "resolved" || resolved.StartTick != g.Resolution.StartTick {
		return bad()
	}
	assetOK, takeOK := false, false
	for _, r := range snap.Assets {
		if domain.String(r, "id") == a.AssetID {
			assetOK = domain.String(r, "sha256") == a.AssetSHA256 && domain.String(r, "projectId") == snap.Project.ID
		}
	}
	for _, r := range snap.Takes {
		if domain.String(r, "id") == a.TakeID {
			takeOK = domain.String(r, "assetId") == a.AssetID
		}
	}
	if !assetOK || !takeOK {
		return bad()
	}
	return nil
}
