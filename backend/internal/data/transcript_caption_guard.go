package data

import "orafo/internal/domain"

// CaptionReviewIDs checks frozen source anchors against the current usage. Manual
// captions have no anchor and remain independently editable.
func CaptionReviewIDs(snapshot domain.Snapshot) []string {
	clips := map[string]domain.Row{}
	transcripts := map[string]domain.Row{}
	for _, r := range snapshot.Clips {
		clips[domain.String(r, "id")] = r
	}
	for _, r := range snapshot.Transcripts {
		transcripts[domain.String(r, "id")] = r
	}
	var ids []string
	for _, c := range snapshot.Captions {
		a := asRow(c["sourceAnchor"])
		if len(a) == 0 {
			a = asRow(c["source_anchor"])
		}
		if len(a) == 0 {
			continue
		}
		bad := a["needsReview"] == true
		t, exists := transcripts[domain.String(a, "transcriptId")]
		if !exists {
			bad = true
		} else {
			d, s, err := decodeTranscript(t)
			found := false
			for _, seg := range d.Segments {
				if seg.ID == domain.String(a, "segmentId") {
					found = true
					if seg.StartTick != int64(domain.Number(a, "sourceStartTick")) || seg.EndTick != int64(domain.Number(a, "sourceEndTick")) {
						bad = true
					}
				}
			}
			if err != nil || !found || s.TakeID != domain.String(a, "takeId") || s.AssetID != domain.String(a, "assetId") {
				bad = true
			}
		}
		if !captionAnchorMatchesUsage(c, a, clips[domain.String(a, "usageId")]) {
			bad = true
		}
		if bad {
			ids = append(ids, domain.String(c, "id"))
		}
	}
	return ids
}

func ValidateCaptionSources(snapshot domain.Snapshot) error {
	ids := CaptionReviewIDs(snapshot)
	if len(ids) == 0 {
		return nil
	}
	e := domain.E("caption_review_required", "字幕来源或时间映射已变化。请在转录与字幕中重新预览并明确替换待复核字幕，再导出 SRT、VTT 或视频；可编辑项目包仍可下载。")
	e.Details = domain.Row{"captionIds": ids}
	return e
}

func captionAnchorMatchesUsage(c, a, clip domain.Row) bool {
	if clip == nil {
		return false
	}
	// Snapshots use camelCase; transaction rows use SQL names.
	r := domain.Row{}
	for k, v := range clip {
		r[k] = v
	}
	for _, keys := range [][2]string{{"takeId", "take_id"}, {"playbackRate", "playback_rate"}, {"sourceTimebase", "source_timebase"}, {"sourceInTick", "source_in_tick"}, {"durationTick", "duration_tick"}, {"startTick", "start_tick"}} {
		if v, ok := clip[keys[0]]; ok {
			r[keys[1]] = v
		}
	}
	d := domain.TranscriptDocument{Segments: []domain.TranscriptSegment{{ID: domain.String(a, "segmentId"), StartTick: int64(domain.Number(a, "sourceStartTick")), EndTick: int64(domain.Number(a, "sourceEndTick")), Text: "source interval"}}}
	mapped, err := MapTranscriptCaptions(d, domain.TranscriptSource{TakeID: domain.String(a, "takeId")}, r, nil)
	start, end := timelineTick(c, "start_tick"), timelineTick(c, "end_tick")
	if _, ok := c["startTick"]; ok {
		start = int64(domain.Number(c, "startTick"))
		end = int64(domain.Number(c, "endTick"))
	}
	return err == nil && len(mapped) == 1 && mapped[0].StartTick == start && mapped[0].EndTick == end
}

// Every command, including undo and merge, invalidates only captions whose
// referenced usage now maps differently. Volume-only changes remain harmless.
func (x *commandTx) invalidateMovedUsageCaptions() error {
	changes := append([]domain.Change(nil), x.changes...)
	for _, change := range changes {
		if change.ResourceType != "clip" || change.Before == nil {
			continue
		}
		list, err := rows(x.ctx, x.tx, `SELECT to_jsonb(c) FROM captions c WHERE project_id=$1 AND branch_id=$2 AND source_anchor->>'usageId'=$3`, x.c.ProjectID, x.c.BranchID, change.ResourceID)
		if err != nil {
			return err
		}
		for _, c := range list {
			a := asRow(c["source_anchor"])
			if a["needsReview"] == true || captionAnchorMatchesUsage(c, a, change.After) {
				continue
			}
			a["needsReview"] = true
			if err = x.update("caption", c, domain.Row{"source_anchor": a}); err != nil {
				return err
			}
		}
	}
	return nil
}
