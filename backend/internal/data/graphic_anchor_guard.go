package data

import (
	"reflect"

	"orafo/internal/domain"
)

// Follow only the already-approved source/usage identity. Fixed graphics are
// excluded from ordinary ripple edits and never inherit a neighbour's offset.
// This guard runs in the original transaction for commands, undo and recipes.
func (x *commandTx) resolveGraphicAnchorChanges() error {
	relevant := false
	for _, change := range x.changes {
		if change.ResourceType == "clip" || change.ResourceType == "transcript" {
			relevant = true
			break
		}
	}
	if !relevant {
		return nil
	}
	list, err := rows(x.ctx, x.tx, `SELECT to_jsonb(c) FROM clips c WHERE project_id=$1 AND branch_id=$2 AND kind='graphic' ORDER BY id`, x.c.ProjectID, x.c.BranchID)
	if err != nil {
		return err
	}
	for _, row := range list {
		g, err := domain.GraphicClipFrom(row["graphic"])
		if err != nil {
			return err
		}
		if g == nil {
			return domain.E("graphic_invalid", "包装缺少完整文档引用")
		}
		if g.Design.EntityID != domain.String(row, "entity_id") || g.Timing.DurationTick != timelineTick(row, "duration_tick") || g.Resolution.StartTick != timelineTick(row, "start_tick") {
			return domain.E("graphic_edit_required", "请从动态包装中修改时长或开始方式，原位置锚不得被普通素材编辑覆盖")
		}
		if g.Anchor.Source == nil {
			continue
		}
		source, usage, err := x.graphicSource(g.Anchor)
		if err != nil {
			return err
		}
		resolution := domain.ResolveGraphicAnchorV1(g.Anchor, source, usage)
		if resolution.State == "resolved" {
			g.Anchor.Source.TranscriptRevision = source.TranscriptRevision
			g.Anchor.Source.UsageRevision = usage.Revision
			g.Anchor.Source.LastResolvedStartTick = resolution.StartTick
			// Persist the normalized current binding. Change flags are transient
			// comparison output, not a reason to create another revision later.
			resolution.SourceRevisionChanged = false
			resolution.UsageRevisionChanged = false
		}
		g.Resolution = resolution
		if err = g.Validate(); err != nil {
			return err
		}
		next := graphicRow(g)
		if sameTextRevisionJSON(marshalJSON(next), marshalJSON(row["graphic"])) {
			continue
		}
		if resolution.StartTick != timelineTick(row, "start_tick") {
			if err = x.assertTrackUnlocked(domain.String(row, "track_id")); err != nil {
				return err
			}
		}
		patch := domain.Row{"graphic": map[string]any(next)}
		if resolution.StartTick != timelineTick(row, "start_tick") {
			patch["start_tick"] = resolution.StartTick
		}
		if err = x.update("clip", row, patch); err != nil {
			return err
		}
	}
	return nil
}

func graphicEvidenceOnly(change domain.Change) bool {
	if change.ResourceType != "clip" || change.Before == nil || change.After == nil || domain.String(change.Before, "kind") != "graphic" || domain.String(change.After, "kind") != "graphic" {
		return false
	}
	for _, field := range change.Fields {
		if field != "graphic" {
			return false
		}
	}
	a, e := domain.GraphicClipFrom(change.Before["graphic"])
	if e != nil || a == nil {
		return false
	}
	b, e := domain.GraphicClipFrom(change.After["graphic"])
	if e != nil || b == nil {
		return false
	}
	// Source corrections can mark review state without seizing the timeline.
	// No document, motion, target or position changes qualify as evidence-only.
	a.Resolution = b.Resolution
	if a.Anchor.Source != nil && b.Anchor.Source != nil {
		a.Anchor.Source.TranscriptRevision = b.Anchor.Source.TranscriptRevision
		a.Anchor.Source.UsageRevision = b.Anchor.Source.UsageRevision
	}
	return reflect.DeepEqual(a, b)
}
