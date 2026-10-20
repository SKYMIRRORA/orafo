package data

import (
	"context"

	"fmt"
	"github.com/jackc/pgx/v5"
	"math/big"
	"orafo/internal/domain"
	"sort"
	"strings"
)

// FilmContext is a read-only projection of current authorized branch facts.
// It does not select a Take, confirm coverage, create a usage or start work.
func (s *Store) FilmContext(ctx context.Context, p Principal, project, branch, script string) (domain.FilmContextV1, error) {
	out := domain.FilmContextV1{SchemaVersion: 1, Identity: domain.FilmIdentityV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch}, OrderedShots: []domain.FilmShotContextV1{}, Auxiliary: []domain.FilmAuxiliaryContextV1{}, Voice: []domain.FilmVoiceContextV1{}, Usages: []domain.FilmUsageContextV1{}, Runs: []domain.FilmRunContextV1{}, Deliveries: []domain.FilmDeliveryContextV1{}, Readiness: domain.FilmReadinessV1{Items: []domain.FilmReadinessItemV1{}, Meaning: "当前依赖与人工确认齐备仅代表可发起固定交付，不代表叙事或声音质量满意"}, RenderHint: domain.FilmRenderHintV1{RenderVersion: 2, PreviewKind: "program"}}
	for _, id := range []string{project, branch, script} {
		if !domain.ValidProjectRecipeID(id) {
			return out, domain.E("invalid_argument", "制作上下文身份无效")
		}
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	row, e := filmRow(ctx, tx, "script_documents", script, project, branch)
	if e != nil {
		return out, e
	}
	var origin string
	e = tx.QueryRow(ctx, `SELECT id::text FROM commands WHERE project_id=$1 AND branch_id=$2 AND type='script.outline.apply' AND payload->'plan'->>'scriptDocumentId'=$3 AND undone_by IS NULL ORDER BY created_at LIMIT 1`, project, branch, script).Scan(&origin)
	if e != nil {
		return out, domain.E("film_source_changed", "此剧本没有可核对的已采用起稿来源")
	}
	source := domain.FilmSourceSelectionV1{SchemaVersion: 1, ScriptDocumentID: script, ScriptRevision: int64(domain.Number(row, "revision")), OriginOutlineCommandID: origin}
	frozen, e := ResolveFilmSourceTx(ctx, tx, p, project, branch, source, domain.FilmSourceDependenciesV1{})
	if e != nil {
		return out, e
	}
	doc, e := decodeScript(row)
	if e != nil {
		return out, e
	}
	entities, e := rows(ctx, tx, `SELECT to_jsonb(t) FROM creative_entities t WHERE project_id=$1 AND branch_id=$2 ORDER BY id`, project, branch)
	if e != nil {
		return out, e
	}
	takes, e := rows(ctx, tx, `SELECT to_jsonb(t) FROM takes t WHERE project_id=$1 AND branch_id=$2 ORDER BY created_at,id`, project, branch)
	if e != nil {
		return out, e
	}
	assets, e := rows(ctx, tx, `SELECT to_jsonb(t) FROM assets t WHERE project_id=$1 ORDER BY id`, project)
	if e != nil {
		return out, e
	}
	clips, e := rows(ctx, tx, `SELECT to_jsonb(t) FROM clips t WHERE project_id=$1 AND branch_id=$2 ORDER BY start_tick,id`, project, branch)
	if e != nil {
		return out, e
	}
	bindings, e := rows(ctx, tx, `SELECT to_jsonb(t) FROM reference_bindings t WHERE project_id=$1 AND branch_id=$2 ORDER BY id`, project, branch)
	if e != nil {
		return out, e
	}
	em, am, tm := map[string]domain.Row{}, map[string]domain.Row{}, map[string]domain.Row{}
	ep, tp, ap := []domain.Row{}, []domain.Row{}, []domain.Row{}
	for _, v := range entities {
		em[domain.String(v, "id")] = v
		ep = append(ep, API(v))
	}
	for _, v := range assets {
		am[domain.String(v, "id")] = v
		ap = append(ap, API(v))
	}
	for _, v := range takes {
		tm[domain.String(v, "id")] = v
		tp = append(tp, API(v))
	}
	title := domain.String(em[frozen.ScriptEntityID], "title")
	out.Source = domain.FilmContextSourceV1{ScriptDocumentID: script, ScriptEntityID: frozen.ScriptEntityID, ScriptRevision: source.ScriptRevision, OriginOutlineCommandID: origin, Title: title}
	candidates := func(entity string) []domain.FilmCandidateV1 {
		v := []domain.FilmCandidateV1{}
		for _, t := range takes {
			if domain.String(t, "entity_id") != entity {
				continue
			}
			a, ok := am[domain.String(t, "asset_id")]
			if !ok {
				continue
			}
			v = append(v, domain.FilmCandidateV1{TakeID: domain.String(t, "id"), Revision: int64(domain.Number(t, "revision")), EntityID: entity, AssetID: domain.String(a, "id"), AssetSHA256: domain.String(a, "sha256"), MIME: domain.String(a, "mime_type"), Width: int(domain.Number(a, "width")), Height: int(domain.Number(a, "height")), DurationMS: int64(domain.Number(a, "duration_ms")), Selected: t["selected"] == true, Status: domain.String(t, "status")})
		}
		return v
	}
	issue := func(code, entity, usage, message string) {
		var ep, up *string
		if entity != "" {
			ep = &entity
		}
		if usage != "" {
			up = &usage
		}
		out.Readiness.Items = append(out.Readiness.Items, domain.FilmReadinessItemV1{Code: code, EntityID: ep, UsageID: up, Message: message})
	}
	coverage := map[string]domain.ScriptCoverageState{}
	for _, v := range domain.ScriptCoverageStates(doc, ep, tp, ap) {
		coverage[v.RequirementID] = v
	}
	owned := map[string]bool{}
	order := map[string]int{}
	for i, b := range doc.Blocks {
		order[b.ID] = i
	}
	shotRows := []domain.FilmShotContextV1{}
	for _, l := range doc.Links {
		if l.Deleted || owned[l.TargetEntityID] {
			continue
		}
		entity, ok := em[l.TargetEntityID]
		if !ok || domain.String(entity, "type") != "shot" {
			continue
		}
		ref := domain.FilmEntityRefV1{EntityID: l.TargetEntityID, Revision: int64(domain.Number(entity, "revision"))}
		src := source
		src.Shot = &ref
		shot := domain.FilmShotContextV1{Entity: ref, Title: domain.String(entity, "title"), Description: domain.String(entity, "content"), Source: src, Links: []domain.ScriptLink{}, Requirements: []domain.ScriptRequirement{}, Candidates: candidates(ref.EntityID), BindingIDs: []string{}, HumanCoverageConfirmed: true}
		for _, link := range doc.Links {
			if link.Deleted || link.TargetEntityID != ref.EntityID {
				continue
			}
			for _, req := range doc.Requirements {
				if req.ID == link.RequirementID && req.Disposition == "active" {
					shot.Links = append(shot.Links, link)
					shot.Requirements = append(shot.Requirements, req)
					state := coverage[req.ID]
					linkDoc := doc
					linkDoc.Links = []domain.ScriptLink{link}
					linkConfirmed := false
					for _, ownState := range domain.ScriptCoverageStates(linkDoc, ep, tp, ap) {
						if ownState.RequirementID == req.ID {
							linkConfirmed = ownState.Review == "confirmed"
						}
					}
					shot.HumanCoverageConfirmed = shot.HumanCoverageConfirmed && linkConfirmed
					if !state.SourceCurrent {
						issue("source_changed", ref.EntityID, "", "本镜头原文锚点已变化，请重新核对")
					}
				}
			}
		}
		if len(shot.Links) == 0 {
			continue
		}
		owned[ref.EntityID] = true
		for _, pr := range doc.Proposals {
			if pr.State == "applied" && pr.TargetEntityID == ref.EntityID {
				shot.SuggestedDurationSeconds = pr.DurationSeconds
				break
			}
		}
		for _, b := range bindings {
			if domain.String(asRow(b["spec"]), "targetEntityId") == ref.EntityID {
				shot.BindingIDs = append(shot.BindingIDs, domain.String(b, "id"))
			}
		}
		if len(shot.Candidates) == 0 {
			issue("missing_picture", ref.EntityID, "", "本镜头还没有真实媒体候选")
		}
		if !shot.HumanCoverageConfirmed {
			issue("human_review_required", ref.EntityID, "", "本镜头尚需人工覆盖确认")
		}
		shotRows = append(shotRows, shot)
	}
	sort.SliceStable(shotRows, func(i, j int) bool {
		a, b := order[shotRows[i].Requirements[0].Anchor.BlockID], order[shotRows[j].Requirements[0].Anchor.BlockID]
		if a == b {
			return shotRows[i].Requirements[0].Anchor.Start < shotRows[j].Requirements[0].Anchor.Start
		}
		return a < b
	})
	for i := range shotRows {
		shotRows[i].Number = fmt.Sprintf("%02d", i+1)
	}
	out.OrderedShots = shotRows
	if len(shotRows) == 0 {
		issue("missing_shot", "", "", "剧本尚没有当前有效镜头")
	}
	if len(shotRows) > 36 {
		return out, filmInvalid("当前制作入口支持1至36个镜头")
	}
	aux, e := rows(ctx, tx, `SELECT DISTINCT jsonb_build_object('id',payload->'request'->'operation'->'target'->>'entityId') FROM commands WHERE project_id=$1 AND branch_id=$2 AND type='film.step.apply' AND payload->'request'->'source'->>'scriptDocumentId'=$3 AND payload->'request'->'operation'->>'kind'='auxiliary-create' AND undone_by IS NULL`, project, branch, script)
	if e != nil {
		return out, e
	}
	sort.Slice(aux, func(i, j int) bool { return domain.String(aux[i], "id") < domain.String(aux[j], "id") })
	for _, a := range aux {
		id := domain.String(a, "id")
		entity, ok := em[id]
		if !ok {
			continue
		}
		owned[id] = true
		ref := domain.FilmEntityRefV1{EntityID: id, Revision: int64(domain.Number(entity, "revision"))}
		out.Auxiliary = append(out.Auxiliary, domain.FilmAuxiliaryContextV1{Entity: ref, Type: domain.String(entity, "type"), Title: domain.String(entity, "title"), Candidates: candidates(id)})
		if domain.String(entity, "type") != "audio" {
			continue
		}
		v := domain.FilmVoiceContextV1{Entity: ref, Title: domain.String(entity, "title"), Candidates: candidates(id)}
		speech, e := rows(ctx, tx, `SELECT to_jsonb(t) FROM speech_documents t WHERE project_id=$1 AND branch_id=$2 AND entity_id=$3`, project, branch, id)
		if e != nil {
			return out, e
		}
		if len(speech) == 1 {
			r := speech[0]
			d, e := decodeSpeech(r)
			if e != nil {
				return out, e
			}
			did, rev := domain.String(r, "id"), int64(domain.Number(r, "revision"))
			v.DocumentID = &did
			v.Revision = &rev
			v.Document = &d
			if len(d.Segments) == 0 {
				issue("voice_unadopted", id, "", "本片声音文稿还没有声句")
			}
			for _, seg := range d.Segments {
				voice, ok := domain.SpeechVoice(d, seg.VoiceVersionID)
				if !ok || !domain.SpeechSelectionCurrent(seg, voice) {
					issue("voice_unadopted", id, "", "声句尚未采用当前文字与送读版本的真实声音")
					break
				}
			}
		} else {
			issue("voice_unadopted", id, "", "本片声音对象尚未建立声句")
		}
		out.Voice = append(out.Voice, v)
	}
	used := map[string]bool{}
	for _, c := range clips {
		id := domain.String(c, "entity_id")
		if !owned[id] {
			continue
		}
		take := domain.String(c, "take_id")
		var takePtr *string
		if take != "" {
			takePtr = &take
		}
		t, takeExists := tm[take]
		_, assetExists := am[domain.String(t, "asset_id")]
		if domain.String(c, "kind") == "media" && takeExists && assetExists && domain.String(t, "entity_id") == id && domain.Number(c, "duration_tick") > 0 {
			used[id] = true
		} else {
			issue("usage_review_required", id, domain.String(c, "id"), "这处使用尚不是具有真实原件和明确时长的媒体")
		}
		u := domain.FilmUsageContextV1{UsageID: domain.String(c, "id"), Revision: int64(domain.Number(c, "revision")), EntityID: id, TakeID: takePtr, Kind: domain.String(c, "kind"), TimelineID: domain.String(c, "timeline_id"), TrackID: domain.String(c, "track_id"), StartTick: int64(domain.Number(c, "start_tick")), SourceInTick: int64(domain.Number(c, "source_in_tick")), DurationTick: int64(domain.Number(c, "duration_tick"))}
		out.Usages = append(out.Usages, u)
	}
	for _, shot := range out.OrderedShots {
		if !used[shot.Entity.EntityID] {
			issue("missing_usage", shot.Entity.EntityID, "", "镜头尚未按明确时长放入剪辑")
		}
	}
	for _, shot := range out.OrderedShots {
		selected := ""
		for _, c := range shot.Candidates {
			if c.Selected {
				selected = c.TakeID
			}
		}
		for _, u := range out.Usages {
			if u.EntityID == shot.Entity.EntityID && (u.TakeID == nil || *u.TakeID != selected) {
				issue("usage_review_required", u.EntityID, u.UsageID, "片中固定候选与当前已采用、人审的镜头不同，请核对这处使用")
			}
		}
	}
	for _, voice := range out.Voice {
		if !used[voice.Entity.EntityID] {
			issue("missing_usage", voice.Entity.EntityID, "", "当前声音尚未按真实时长放入剪辑")
			continue
		}
		if voice.Document == nil || voice.DocumentID == nil {
			continue
		}
		covered := map[string]bool{}
		for _, u := range out.Usages {
			if u.EntityID != voice.Entity.EntityID || u.TakeID == nil {
				continue
			}
			take := tm[*u.TakeID]
			var clip domain.Row
			for _, r := range clips {
				if domain.String(r, "id") == u.UsageID {
					clip = r
					break
				}
			}
			if !filmFullAudioUsage(clip, am[domain.String(take, "asset_id")]) {
				issue("usage_review_required", u.EntityID, u.UsageID, "这处使用未覆盖实际声音的完整源范围，请核对声句和裁切")
				continue
			}
			prov := asRow(take["provenance"])
			if domain.String(prov, "speechDocumentId") != *voice.DocumentID {
				issue("usage_review_required", u.EntityID, u.UsageID, "这处声音使用缺少当前声稿来源")
				continue
			}
			switch domain.String(prov, "kind") {
			case "speech_segment":
				for _, seg := range voice.Document.Segments {
					if seg.ID == domain.String(prov, "speechSegmentId") && seg.SelectedTakeID == *u.TakeID {
						v, ok := domain.SpeechVoice(*voice.Document, seg.VoiceVersionID)
						if ok && domain.SpeechSelectionCurrent(seg, v) {
							covered[seg.ID] = true
						}
					}
				}
			case "speech_assembly":
				assembly := asRow(prov["assembly"])
				if voice.Revision == nil || int64(domain.Number(assembly, "revision")) != *voice.Revision {
					issue("usage_review_required", u.EntityID, u.UsageID, "声音拼接对应旧声稿版本，请核对停顿和句序")
					continue
				}
				parts, ok := assembly["segments"].([]any)
				if !ok || len(parts) != len(voice.Document.Segments) {
					issue("usage_review_required", u.EntityID, u.UsageID, "声音拼接句序暂不可核对")
					continue
				}
				valid := true
				for i, raw := range parts {
					part := asRow(raw)
					seg := voice.Document.Segments[i]
					valid = valid && domain.String(part, "id") == seg.ID && domain.String(part, "takeId") == seg.SelectedTakeID && int(domain.Number(part, "pauseAfterMs")) == seg.PauseAfterMS
				}
				if valid {
					for _, seg := range voice.Document.Segments {
						covered[seg.ID] = true
					}
				} else {
					issue("usage_review_required", u.EntityID, u.UsageID, "声音拼接的已采用句与当前声稿不同")
				}
			default:
				issue("usage_review_required", u.EntityID, u.UsageID, "这处声音缺少逐句或拼接来源")
			}
		}
		for _, seg := range voice.Document.Segments {
			if !covered[seg.ID] {
				issue("missing_usage", voice.Entity.EntityID, "", "当前已采用声句尚未完整进入剪辑")
				break
			}
		}
	}
	// The render endpoint consumes the actual branch timeline, including its real controls.
	for _, c := range clips {
		v := 2
		if c["visual"] != nil {
			v = 3
		}
		if c["audio_fades"] != nil {
			v = 4
		}
		if c["picture_motion"] != nil {
			v = 5
		}
		if v > out.RenderHint.RenderVersion {
			out.RenderHint.RenderVersion = v
		}
	}
	if out.RenderHint.RenderVersion > 2 {
		out.RenderHint.PreviewKind = fmt.Sprintf("program-v%d", out.RenderHint.RenderVersion)
	}
	rr, e := rows(ctx, tx, `SELECT to_jsonb(r)||jsonb_build_object('film_unresolved',EXISTS(SELECT 1 FROM runtime_attempts a WHERE a.run_id=r.id AND a.status IN ('dispatching','unknown_outcome','accepted_pending'))) FROM runtime_runs r WHERE project_id=$1 AND workspace_id=$2 AND data->'scope'->>'branchId'=$3 AND data->'filmSelection'->'request'->'source'->>'scriptDocumentId'=$4 ORDER BY created_at,id`, project, p.WorkspaceID, branch, script)
	if e != nil {
		return out, e
	}
	for _, r := range rr {
		d := asRow(r["data"])
		fs := asRow(d["filmSelection"])
		src := asRow(fs["source"])
		entity := domain.String(asRow(src["target"]), "entityId")
		if entity == "" {
			entity = domain.String(asRow(src["shot"]), "entityId")
		}
		state := domain.String(r, "state")
		unknown := r["film_unresolved"] == true || in(state, "waiting_external", "interrupted")
		out.Runs = append(out.Runs, domain.FilmRunContextV1{RunID: domain.String(r, "id"), State: state, EntityID: entity, HasUnknownOutcome: unknown})
		if unknown {
			issue("unknown_run", entity, "", "制作结果仍未知，请先核对原任务回执")
		} else if !in(state, "succeeded", "failed", "cancelled") {
			issue("pending_run", entity, "", "本片仍有未结束制作任务")
		}
	}
	jobs, e := rows(ctx, tx, `SELECT jsonb_build_object('id',id,'source',source,'state',state) FROM transcription_jobs WHERE project_id=$1 AND branch_id=$2 AND state IN ('queued','preparing','dispatching','unknown_outcome','receipt_saved')`, project, branch)
	if e != nil {
		return out, e
	}
	for _, job := range jobs {
		entity := domain.String(asRow(job["source"]), "entityId")
		if !owned[entity] {
			continue
		}
		state := domain.String(job, "state")
		if in(state, "dispatching", "unknown_outcome") {
			issue("unknown_transcription", entity, "", "转录任务结果仍未知，请核对原任务，不重复派发")
		} else {
			issue("pending_transcription", entity, "", "当前声音还有未完成的转录任务")
		}
	}
	exports, e := rows(ctx, tx, `SELECT to_jsonb(t) FROM media_exports t WHERE project_id=$1 AND workspace_id=$2 AND snapshot->'project'->>'branchId'=$3 ORDER BY created_at,id`, project, p.WorkspaceID, branch)
	if e != nil {
		return out, e
	}
	for _, r := range exports {
		id := domain.String(r, "asset_id")
		var asset *string
		if id != "" {
			asset = &id
		}
		out.Deliveries = append(out.Deliveries, domain.FilmDeliveryContextV1{ExportID: domain.String(r, "id"), State: domain.String(r, "state"), AssetID: asset})
	}
	captions, e := rows(ctx, tx, `SELECT to_jsonb(t) FROM captions t WHERE project_id=$1 AND branch_id=$2`, project, branch)
	if e != nil {
		return out, e
	}
	for _, c := range captions {
		if asRow(c["source_anchor"])["needsReview"] == true {
			issue("caption_review_required", "", domain.String(asRow(c["source_anchor"]), "usageId"), "字幕来源变化，需要核对文字与时间")
		}
	}
	out.Readiness.CanDeliver = len(out.Readiness.Items) == 0
	if e = s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

// Current film voice readiness promises full saved sentences. A partial trim
// cannot satisfy that promise merely by retaining the same Take identity.
func filmFullAudioUsage(clip, asset domain.Row) bool {
	if domain.String(clip, "kind") != "media" || !strings.HasPrefix(domain.String(asset, "mime_type"), "audio/") || domain.Number(clip, "source_in_tick") != 0 || domain.Number(clip, "duration_tick") <= 0 || domain.Number(asset, "duration_ms") <= 0 || domain.Number(clip, "timebase") != 1000 || domain.Number(clip, "source_timebase") != 1000 {
		return false
	}
	rate, e := rateRat(asRow(clip["playback_rate"]))
	if e != nil {
		return false
	}
	end := new(big.Rat).Mul(new(big.Rat).SetInt64(int64(domain.Number(clip, "duration_tick"))), rate)
	return end.Cmp(new(big.Rat).SetInt64(int64(domain.Number(asset, "duration_ms")))) == 0
}
