package data

import (
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
)

type longVideoPreviewKey struct{}
type longVideoPreview struct {
	Plan     domain.LongVideoPlanV1
	ReadOnly bool
}
type longVideoApplyKey struct{}
type LongVideoMethodCutPreviewV1 struct {
	ShortKey string               `json:"shortKey"`
	Plan     domain.PaperEditPlan `json:"plan"`
}
type LongVideoMethodDraftPreviewV1 struct {
	SchemaVersion int                           `json:"schemaVersion"`
	SourceDigest  string                        `json:"sourceDigest"`
	DraftDigest   string                        `json:"draftDigest"`
	Cuts          []LongVideoMethodCutPreviewV1 `json:"cuts"`
	DiagnosticIDs []string                      `json:"diagnosticIds"`
	Ready         bool                          `json:"ready"`
	Digest        string                        `json:"digest"`
}

func BuildLongVideoMethodDraftPreviewV1(invocation string, in domain.LongVideoMethodInputV1, source domain.LongVideoMethodSourceV1, p domain.LongVideoMethodProposalV1) (LongVideoMethodDraftPreviewV1, error) {
	out := LongVideoMethodDraftPreviewV1{SchemaVersion: 1, SourceDigest: source.Digest, DraftDigest: domain.LongVideoMethodHash(p), Cuts: []LongVideoMethodCutPreviewV1{}, DiagnosticIDs: []string{}, Ready: true}
	if e := domain.ValidateLongVideoMethodDraftV1(in, source, p); e != nil {
		return out, e
	}
	for _, s := range p.Shorts {
		spec := domain.PaperEditSpec{SchemaVersion: 1, Name: s.Title, StartTick: 0, Entries: []domain.PaperEditEntry{}}
		for _, e := range s.Entries {
			spec.Entries = append(spec.Entries, domain.PaperEditEntry{ID: domain.LongVideoMethodID(invocation, s.Key+":"+e.Key), SegmentID: e.SegmentID, SourceStartTick: e.SourceStartTick, SourceEndTick: e.SourceEndTick})
		}
		plan, e := BuildPaperEdit(source.Document, source.Media, spec, []domain.Row{})
		if e != nil {
			return out, e
		}
		out.Ready = out.Ready && plan.Ready
		for _, d := range plan.Diagnostics {
			out.DiagnosticIDs = append(out.DiagnosticIDs, s.Key+":"+d.ID)
		}
		out.Cuts = append(out.Cuts, LongVideoMethodCutPreviewV1{ShortKey: s.Key, Plan: plan})
	}
	out.Digest = domain.LongVideoMethodHash(out)
	return out, nil
}
func (x *commandTx) applyLongVideoProgram() error {
	in, e := domain.DecodeLongVideoPayload(x.c.Payload)
	if e != nil {
		return e
	}
	if token, _ := x.ctx.Value(longVideoApplyKey{}).(string); token != in.Request.InvocationID {
		return domain.E("long_video_adoption_required", "独立短片只能经已核对的专用采用入口创建")
	}
	request := in.Request
	actual, e := ResolveLongVideoMethodSourceTx(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, request.Input.Source)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(actual, request.Source) {
		return domain.E("long_video_source_changed", "原片或完整转录已变化")
	}
	for _, ref := range request.Source.Selection.Transcripts {
		if _, e = x.load("transcript", ref.TranscriptID, true); e != nil {
			return e
		}
	}
	c, e := loadPaperContext(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, request.Source.Selection.Transcripts[0].TranscriptID)
	if e != nil {
		return e
	}
	for _, v := range []struct{ kind, id string }{{"project", x.c.ProjectID}, {"branch", x.c.BranchID}, {"entity", request.Source.Media.EntityID}, {"take", request.Source.Media.TakeID}} {
		if _, e = x.load(v.kind, v.id, true); e != nil {
			return e
		}
	}
	cuts, e := BuildLongVideoMethodDraftPreviewV1(request.InvocationID, request.Input, request.Source, request.Proposal)
	if e != nil {
		return e
	}
	if !cuts.Ready {
		return domain.E("long_video_review_required", "切口或原转录尚未完成校正")
	}
	outputs := []domain.LongVideoOutputV1{}
	originalBranch, originalProject, originalCommand := x.c.BranchID, x.project, x.c
	defer func() { x.c = originalCommand; x.project = originalProject }()
	for i, s := range request.Proposal.Shorts {
		for _, variant := range s.Variants {
			label := s.Key + ":" + variant.Format
			id := func(k string) string { return domain.LongVideoMethodID(request.InvocationID, label+":"+k) }
			branchID, boardID, timelineID := id("branch"), id("board"), id("timeline")
			var raw []byte
			if e = x.tx.QueryRow(x.ctx, `INSERT INTO branches(id,project_id,workspace_id,name,board_id,timeline_id)VALUES($1,$2,$3,$4,$5,$6)RETURNING to_jsonb(branches)-'base_snapshot'`, branchID, x.c.ProjectID, x.p.WorkspaceID, s.Title+" · "+variant.Format, boardID, timelineID).Scan(&raw); e != nil {
				return e
			}
			branch := domain.Row{}
			if e = json.Unmarshal(raw, &branch); e != nil {
				return e
			}
			if e = x.record("branch", nil, branch, []string{"*"}); e != nil {
				return e
			}
			x.c.BranchID = branchID
			x.project = branchContext(originalProject, branch)
			if e = x.insert("board", domain.Row{"id": boardID, "name": s.Title}); e != nil {
				return e
			}
			if e = x.insert("timeline", domain.Row{"id": timelineID, "name": s.Title, "timebase": 1000, "frame_rate": domain.Row{"numerator": 25, "denominator": 1}}); e != nil {
				return e
			}
			// A branch is also an independently importable project view. Its own
			// brief is required by the original archive graph, not just a UI label.
			aspect := "16:9"
			if variant.Format == "vertical" {
				aspect = "9:16"
			}
			duration := int((cuts.Cuts[i].Plan.EndTick + 999) / 1000)
			width, height := 1920, 1080
			if variant.Format == "vertical" {
				width, height = 1080, 1920
			}
			brief := domain.BriefDocument{SchemaVersion: 1, OriginalStatement: request.Input.Goal, Goal: request.Input.Goal, Audience: request.Input.TargetAudience, Channel: "short-video", AspectRatio: aspect, DurationSeconds: duration, Facts: []domain.BriefFact{}, Constraints: []domain.GoalConstraint{}, Questions: []domain.OpenQuestion{}, Deliverables: []domain.DeliverableRequirement{}}
			for _, item := range []struct{ role, format, title string }{{"video", "mp4", "最终成片"}, {"subtitles", "srt", "同版字幕"}, {"cover", "png", "独立封面"}, {"source-project", "zip", "完整可编辑工程"}} {
				r := domain.DeliverableRequirement{ID: id("requirement-" + item.role), Title: item.title, Role: item.role, Format: item.format, Required: true, Quantity: 1, ApproverID: x.p.UserID, AssetIDs: []string{}}
				if item.role == "video" || item.role == "cover" {
					r.Width, r.Height, r.AspectRatio = width, height, aspect
				}
				if item.role == "video" {
					r.DurationSeconds = duration
				}
				brief.Deliverables = append(brief.Deliverables, r)
			}
			if e = validateBrief(&brief); e != nil {
				return e
			}
			if e = x.insert("brief", domain.Row{"id": id("brief"), "goal": request.Input.Goal, "audience": request.Input.TargetAudience, "channel": "short-video", "aspect_ratio": aspect, "duration_seconds": duration, "deliverables": []any{"成片", "字幕", "封面", "可编辑工程"}, "document": asRow(brief)}); e != nil {
				return e
			}
			sourceEntityID, sourceTakeID, transcriptID := id("source-entity"), id("source-take"), id("transcript")
			provenance := domain.Row{"kind": "long-video-fixed-source", "invocationId": request.InvocationID, "branchId": originalBranch, "source": asRow(request.Source), "shortKey": s.Key, "format": variant.Format}
			properties := asRow(c.entity["properties"])
			// Preserve only supported creative properties. The exact original source
			// collection lives in Take.provenance, which the original ZIP can reopen.
			if e = x.insert("entity", domain.Row{"id": sourceEntityID, "type": c.entity["type"], "title": c.entity["title"], "content": c.entity["content"], "properties": properties}); e != nil {
				return e
			}
			if e = x.insert("boardItem", domain.Row{"id": id("source-placement"), "board_id": boardID, "entity_id": sourceEntityID, "x": 0, "y": 0}); e != nil {
				return e
			}
			// The author explicitly reviewed and adopted this new branch's source.
			// Its selected Take is accepted; the original candidate and its status
			// remain untouched in the source branch and pinned in the frozen record.
			if e = x.insert("take", domain.Row{"id": sourceTakeID, "entity_id": sourceEntityID, "asset_id": request.Source.Media.AssetID, "label": c.take["label"], "status": "accepted", "selected": true, "provenance": provenance}); e != nil {
				return e
			}
			clonedSource := request.Source.Media
			clonedSource.EntityID, clonedSource.TakeID = sourceEntityID, sourceTakeID
			clonedSource.EntityRevision, clonedSource.TakeRevision = 1, 1
			// This new transcript is a derived document. Every untouched original ASR
			// document remains separately pinned in take/entity provenance.Source.Parts.
			if e = x.insert("transcript", domain.Row{"id": transcriptID, "source": asRow(clonedSource), "document": asRow(request.Source.Document), "original_document": asRow(request.Source.Document)}); e != nil {
				return e
			}
			paperID := id("paper-edit")
			spec := domain.PaperEditSpec{SchemaVersion: 1, Name: s.Title, StartTick: 0, Entries: []domain.PaperEditEntry{}}
			for _, entry := range s.Entries {
				spec.Entries = append(spec.Entries, domain.PaperEditEntry{ID: id(entry.Key), SegmentID: entry.SegmentID, SourceStartTick: entry.SourceStartTick, SourceEndTick: entry.SourceEndTick})
			}
			if e = x.insert("paperEdit", domain.Row{"id": paperID, "transcript_id": transcriptID, "transcript_revision": 1, "source": asRow(clonedSource), "transcript_document": asRow(request.Source.Document), "specification": asRow(spec)}); e != nil {
				return e
			}
			// Reuse the original paper-edit mutation rather than reimplement its source,
			// cut mapping or caption guards. New clone revision=1 is known inside this tx.
			x.c.ExpectedRevisions = map[string]int64{}
			for k, v := range originalCommand.ExpectedRevisions {
				x.c.ExpectedRevisions[k] = v
			}
			for _, k := range []string{transcriptID, sourceEntityID, sourceTakeID, paperID} {
				x.c.ExpectedRevisions[k] = 1
			}
			plan, e := BuildPaperEdit(request.Source.Document, clonedSource, spec, []domain.Row{})
			if e != nil {
				return e
			}
			context, e := loadPaperContext(x.ctx, x.tx, x.c.ProjectID, branchID, transcriptID)
			if e != nil {
				return e
			}
			proposal, e := one(x.ctx, x.tx, "paper_edits", paperID, x.c.ProjectID, false)
			if e != nil {
				return e
			}
			ack := []string{}
			for _, d := range plan.Diagnostics {
				ack = append(ack, d.ID)
			}
			x.c.Payload = marshalJSON(domain.Row{"id": paperID, "previewDigest": paperDigest(plan, context.expected(proposal)), "acknowledgedDiagnosticIds": ack})
			if e = x.applyPaperEdit(); e != nil {
				return e
			}
			usages, captions := []string{}, []string{}
			for j, entry := range s.Entries {
				usageID := paperIDForLongVideo(originalCommand.CommandID, "clip", spec.Entries[j].ID)
				captionID := paperIDForLongVideo(originalCommand.CommandID, "caption", spec.Entries[j].ID)
				// Original paperID key includes branch-specific entry IDs, ensuring variants
				// do not share media usages. The source sentence itself stays fixed.
				usages = append(usages, usageID)
				captions = append(captions, captionID)
				clip, e := one(x.ctx, x.tx, "clips", usageID, x.c.ProjectID, false)
				if e != nil {
					return e
				}
				if e = x.update("clip", clip, domain.Row{"visual": asRow(variant.Visual)}); e != nil {
					return e
				}
				caption, e := one(x.ctx, x.tx, "captions", captionID, x.c.ProjectID, false)
				if e != nil {
					return e
				}
				anchor := asRow(caption["source_anchor"])
				anchor["usageRevision"] = int64(domain.Number(clip, "revision")) + 1
				if domain.String(caption, "text") != entry.CaptionText {
					anchor["needsReview"] = true
					anchor["originalSourceText"] = plan.Clips[j].Text
				}
				if e = x.update("caption", caption, domain.Row{"text": entry.CaptionText, "source_anchor": anchor}); e != nil {
					return e
				}
			}
			outputs = append(outputs, domain.LongVideoOutputV1{ShortKey: s.Key, Format: variant.Format, Title: s.Title, BranchID: branchID, TimelineID: timelineID, EntityID: sourceEntityID, TakeID: sourceTakeID, TranscriptID: transcriptID, PaperEditID: paperID, UsageIDs: usages, CaptionIDs: captions, DurationTick: cuts.Cuts[i].Plan.EndTick, CoverSourceTick: s.CoverSourceTick, CoverTitle: s.CoverTitle, BRollSuggestions: s.BRollSuggestions})
			x.c = originalCommand
			x.project = originalProject
		}
	}
	x.c = originalCommand
	x.project = originalProject
	state, _ := x.ctx.Value(longVideoPreviewKey{}).(*longVideoPreview)
	if state == nil {
		return domain.E("long_video_adoption_required", "缺少专用采用上下文")
	}
	state.Plan = domain.LongVideoPlanV1{SchemaVersion: 1, Kind: "long-video-program-plan", Command: originalCommand, Outputs: outputs}
	return nil
}
func (x *commandTx) finishLongVideoProgramPlan() error {
	state, _ := x.ctx.Value(longVideoPreviewKey{}).(*longVideoPreview)
	if state == nil {
		return domain.E("long_video_adoption_required", "缺少专用采用上下文")
	}
	in, e := domain.DecodeLongVideoPayload(x.c.Payload)
	if e != nil {
		return e
	}
	x.changes = mergedFilmChanges(x.changes, false)
	required, e := x.requiredEditLeases()
	if e != nil {
		return e
	}
	plan := state.Plan
	plan.Command = x.c
	plan.Command.EditLeases = nil
	plan.Changes = normalizedFilmChanges(x.changes)
	plan.RequiredEditLeases = required
	plan.Digest = ""
	supplied := in.PlanDigest
	in.PlanDigest = ""
	plan.Command.Payload = marshalJSON(in)
	plan.Digest = domain.LongVideoMethodHash(plan)
	in.PlanDigest = plan.Digest
	plan.Command.Payload = marshalJSON(in)
	state.Plan = plan
	if !state.ReadOnly && supplied != plan.Digest {
		return domain.E("long_video_adoption_changed", "实际独立方案与原全量采用预览不同")
	}
	return nil
}
func paperIDForLongVideo(command, kind, entry string) string { return paperID(command, kind, entry) }
