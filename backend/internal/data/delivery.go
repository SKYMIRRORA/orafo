package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type deliveryPreparedKey struct{}

// DeliveryCommandReceipt is read-only, including for viewers/reviewers and
// unknown IDs. It never executes a command to determine whether it committed.
func (s *Store) DeliveryCommandReceipt(ctx context.Context, p Principal, project, branch, id string) (domain.Row, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if !domain.ValidID(id) || !domain.ValidID(branch) {
		return nil, domain.E("invalid_argument", "需要原提交身份与分支")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	var raw, storedPayload []byte
	var kind, actor, requestHash string
	var canonical *string
	e := s.Pool.QueryRow(ctx, `SELECT c.result,c.type,c.actor_id,c.request_hash,c.delivery_request_json,c.payload FROM commands c WHERE c.id=$1 AND c.workspace_id=$2 AND c.project_id=$3 AND c.branch_id=$4 AND (c.type IN ('brief.updateDocument','delivery.saveDraft','delivery.freeze','delivery.seal','delivery.useDecision','delivery.revokeUseDecision') OR (c.type='review.decide' AND EXISTS(SELECT 1 FROM delivery_revisions d WHERE d.project_id=c.project_id AND c.branch_id=d.branch_id AND d.round_id::text=c.payload->>'roundId')))`, id, p.WorkspaceID, project, branch).Scan(&raw, &kind, &actor, &requestHash, &canonical, &storedPayload)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "服务器暂未查到原提交的已完成回执；这不表示请求未到达。本次只查询，没有重新提交。")
	}
	if e != nil {
		return nil, e
	}
	var result domain.Row
	if e = json.Unmarshal(raw, &result); e != nil {
		return nil, e
	}
	out := domain.Row{"commandId": id, "type": kind, "actorId": actor, "result": result, "schemaVersion": 1, "state": "legacy_unverifiable", "request": nil, "canonicalRequest": nil, "requestHash": requestHash}
	if canonical != nil {
		var request domain.Command
		if Hash(*canonical) != requestHash || json.Unmarshal([]byte(*canonical), &request) != nil || request.Validate() != nil || request.CommandID != id || request.Type != kind || request.WorkspaceID != p.WorkspaceID || request.ProjectID != project || request.BranchID != branch || request.Actor != (domain.Actor{Kind: "user", ID: actor}) || len(request.EditLeases) != 0 || !sameTextRevisionJSON(storedPayload, request.Payload) || domain.String(result, "commandId") != id {
			return nil, domain.E("delivery_receipt_unavailable", "原完整交付回执暂不可核对，请保留原提交身份并稍后只查询")
		}
		out["state"], out["request"], out["canonicalRequest"] = "accepted", request, *canonical
	}
	if e = s.recheckDeliveryRead(ctx, p, project); e != nil {
		return nil, e
	}
	return out, nil
}

// Preserve the exact bytes already used by CommandLog's hash. JSONB would
// reorder RawMessage payload keys and cannot reconstruct that original hash.
// Fencing proofs remain excluded exactly as they are in Execute's semantics.
func saveDeliveryCommandRequest(ctx context.Context, tx pgx.Tx, c domain.Command, canonical []byte) error {
	switch c.Type {
	case "brief.updateDocument", "delivery.saveDraft", "delivery.freeze", "delivery.seal", "delivery.useDecision", "delivery.revokeUseDecision", "review.decide":
		_, e := tx.Exec(ctx, `UPDATE commands c SET delivery_request_json=$2 WHERE c.id=$1 AND (c.type<>'review.decide' OR EXISTS(SELECT 1 FROM delivery_revisions d WHERE d.project_id=c.project_id AND d.branch_id=c.branch_id AND d.round_id::text=c.payload->>'roundId'))`, c.CommandID, string(canonical))
		return e
	}
	return nil
}

// DeliveryReplay performs the same current-auth and semantic idempotency checks
// as Execute. It only avoids restaging files when a committed receipt exists.
func (s *Store) DeliveryReplay(ctx context.Context, p Principal, c domain.Command) (domain.Result, bool, error) {
	var out domain.Result
	if e := c.Validate(); e != nil {
		return out, false, e
	}
	if e := s.CheckProject(ctx, p, c.ProjectID); e != nil {
		return out, false, e
	}
	var exists bool
	if e := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3)`, c.CommandID, p.WorkspaceID, c.ProjectID).Scan(&exists); e != nil {
		return out, false, e
	}
	if !exists {
		return out, false, nil
	}
	v, e := s.Execute(ctx, p, c)
	return v, true, e
}

// ExecuteDelivery accepts only server-staged, hash-verified subtitle assets. These
// capabilities are not payload fields and cannot be supplied through /commands.
func (s *Store) ExecuteDelivery(ctx context.Context, p Principal, c domain.Command, prepared map[string]domain.Row) (domain.Result, error) {
	return s.Execute(context.WithValue(ctx, deliveryPreparedKey{}, prepared), p, c)
}
func deliveryBrief(ctx context.Context, q querier, project, branch string) (domain.Row, error) {
	var b []byte
	e := q.QueryRow(ctx, `SELECT to_jsonb(b) FROM briefs b WHERE project_id=$1 AND branch_id=$2`, project, branch).Scan(&b)
	if e != nil {
		return nil, e
	}
	var r domain.Row
	e = json.Unmarshal(b, &r)
	return r, e
}
func deliveryBindings(v any) ([]domain.DeliveryBinding, error) {
	var b []domain.DeliveryBinding
	if e := strictValue(v, &b); e != nil {
		return nil, e
	}
	if b == nil {
		b = []domain.DeliveryBinding{}
	}
	if len(b) > 100 {
		return nil, domain.E("invalid_argument", "交付绑定最多 100 项")
	}
	seen := map[string]bool{}
	for _, v := range b {
		if !domain.ValidID(v.RequirementID) || seen[v.RequirementID] {
			return nil, domain.E("invalid_argument", "交付清单身份无效或重复")
		}
		seen[v.RequirementID] = true
		if len([]rune(v.Language)) > 80 {
			return nil, domain.E("invalid_argument", "语言标注最多 80 字")
		}
		switch v.Kind {
		case "video":
			if !domain.ValidID(v.RenderID) || v.AudioRenderID != "" || v.AssetID != "" || v.Text != "" {
				return nil, domain.E("invalid_argument", "视频必须绑定固定成片导出")
			}
		case "audio":
			if !domain.ValidID(v.AudioRenderID) || v.RenderID != "" || v.AssetID != "" || v.Text != "" {
				return nil, domain.E("invalid_argument", "音频必须绑定独立音频导出身份")
			}
		case "subtitles", "source-project":
			if (v.RenderID == "") == (v.AudioRenderID == "") || (v.RenderID != "" && !domain.ValidID(v.RenderID)) || (v.AudioRenderID != "" && !domain.ValidID(v.AudioRenderID)) || v.AssetID != "" || v.Text != "" {
				return nil, domain.E("invalid_argument", "字幕与源工程必须只选一种固定视频或音频导出")
			}
		case "cover":
			if !domain.ValidID(v.AssetID) || (v.RenderID != "" && !domain.ValidID(v.RenderID)) || v.AudioRenderID != "" || v.Text != "" {
				return nil, domain.E("invalid_argument", "封面必须绑定实际图片")
			}
		case "notes":
			if v.AssetID != "" || v.RenderID != "" || v.AudioRenderID != "" || len(v.Text) > 100000 || !utf8.ValidString(v.Text) || strings.ContainsRune(v.Text, 0) {
				return nil, domain.E("invalid_argument", "说明仅接受最多100000 UTF-8字节正文")
			}

		default:
			return nil, domain.E("invalid_argument", "交付角色不受支持")
		}
	}
	return b, nil
}
func deliveryJSON(v any) any { b, _ := json.Marshal(v); var x any; _ = json.Unmarshal(b, &x); return x }
func deliveryFiles(v any) []domain.DeliveryFile {
	var f []domain.DeliveryFile
	b, _ := json.Marshal(v)
	_ = json.Unmarshal(b, &f)
	return f
}
func deliveryDocument(v any) domain.BriefDocument {
	var d domain.BriefDocument
	b, _ := json.Marshal(v)
	_ = json.Unmarshal(b, &d)
	return d
}
func deliveryMember(ctx context.Context, q querier, workspace, user string) (bool, error) {
	if !domain.ValidID(user) {
		return false, nil
	}
	var ok bool
	e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL AND role IN ('owner','editor','reviewer'))`, workspace, user).Scan(&ok)
	return ok, e
}
func deliveryRender(ctx context.Context, q querier, project, branch, id string) (domain.Row, domain.Snapshot, error) {
	var s domain.Snapshot
	r, e := one(ctx, q, "media_exports", id, project, false)
	if e != nil {
		return nil, s, e
	}
	b, _ := json.Marshal(r["snapshot"])
	if e = json.Unmarshal(b, &s); e != nil {
		return nil, s, e
	}
	opt := domain.DecodeRow(r["options"])
	if s.Project.BranchID != branch {
		return nil, s, domain.E("scope_mismatch", "成片导出不属于此分支")
	}
	if domain.String(r, "state") != "succeeded" || domain.String(opt, "mode") != "final" || domain.String(opt, "kind") == domain.AudioRenderKindV1 {
		return nil, s, domain.E("delivery_incomplete", "只可绑定成功完成的正式成片导出")
	}
	return r, s, nil
}

// DeliverySRT serializes only the render's frozen cues, using their explicit timebase.
func DeliverySRT(cues []domain.Row) string {
	cc := append([]domain.Row(nil), cues...)
	sort.SliceStable(cc, func(i, j int) bool { return domain.Number(cc[i], "startTick") < domain.Number(cc[j], "startTick") })
	stamp := func(c domain.Row, key string) string {
		tb := int64(domain.Number(c, "timebase"))
		if tb <= 0 {
			tb = 1000
		}
		ms := int64(domain.Number(c, key)) * 1000 / tb
		return fmt.Sprintf("%02d:%02d:%02d,%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
	}
	var out strings.Builder
	for i, c := range cc {
		fmt.Fprintf(&out, "%d\n%s --> %s\n%s\n\n", i+1, stamp(c, "startTick"), stamp(c, "endTick"), domain.String(c, "text"))
	}
	return out.String()
}
func deliveryPath(n int, title, ext string) string {
	safe := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '-'
		}
		return r
	}, title)
	rr := []rune(strings.Trim(safe, " ."))
	if len(rr) > 60 {
		rr = rr[:60]
	}
	if len(rr) == 0 {
		rr = []rune("交付文件")
	}
	return fmt.Sprintf("files/%02d-%s.%s", n, string(rr), ext)
}
func deliveryPreflight(ctx context.Context, q querier, p Principal, project, branch string, brief, draft domain.Row) (domain.DeliveryPreflight, error) {
	out := domain.DeliveryPreflight{Files: []domain.DeliveryFile{}, Diagnostics: []domain.DeliveryDiagnostic{}}
	var policyReadError error
	add := func(id, code, msg, action string) {
		out.Diagnostics = append(out.Diagnostics, domain.DeliveryDiagnostic{RequirementID: id, Code: code, Message: msg, Action: action})
	}
	if draft == nil {
		add("", "draft_missing", "先按当前简报保存交付清单绑定", "binding")
		return out, nil
	}
	doc := deliveryDocument(draft["brief_document"])
	if domain.Number(brief, "revision") != domain.Number(draft, "brief_revision") || domain.String(brief, "id") != domain.String(draft, "brief_id") {
		add("", "brief_changed", "简报已修订；查看最新清单后明确重新核对，旧选择仍保留", "brief")
	}
	bindings, e := deliveryBindings(draft["bindings"])
	if e != nil {
		return out, e
	}
	byID := map[string]domain.DeliveryBinding{}
	for _, b := range bindings {
		byID[b.RequirementID] = b
	}
	known := map[string]bool{}
	videoRender := map[string]bool{}
	audioRender := map[string]bool{}
	for _, req := range doc.Deliverables {
		if b, ok := byID[req.ID]; ok && b.Kind == "audio" && deliveryExpectedKind(req) == "audio" {
			audioRender[b.AudioRenderID] = true
		}
		if b, ok := byID[req.ID]; ok && b.Kind == "video" && deliveryExpectedKind(req) == "video" {
			videoRender[b.RenderID] = true
		}
	}
	if len(doc.Deliverables) == 0 {
		add("", "requirements_missing", "简报尚未定义交付清单，请添加横版视频、封面与字幕要求", "brief")
	}
	for index, req := range doc.Deliverables {
		known[req.ID] = true
		if req.Required {
			out.Required++
		}
		b, bound := byID[req.ID]
		if !bound {
			if req.Required {
				add(req.ID, "file_missing", "缺少「"+req.Title+"」的实际文件", "binding")
			}
			continue
		}
		out.Bound++
		if req.Quantity != 1 {
			add(req.ID, "quantity_unsupported", "此版本仅支持逐项绑定 1 个文件；请拆分多份交付要求", "brief")
			continue
		}
		expectedKind := deliveryExpectedKind(req)
		if expectedKind == "" || b.Kind != expectedKind {
			add(req.ID, "format_unsupported", "此项格式或角色尚不支持，请明确文件用途；ZIP 仅支持从固定成片生成源工程", "brief")
			continue
		}
		if b.Kind != "video" && b.Kind != "cover" && (req.Width > 0 || req.Height > 0 || req.AspectRatio != "" || (req.DurationSeconds > 0 && b.Kind != "audio")) {
			add(req.ID, "parameters_unsupported", "此文件角色不支持画幅、像素尺寸或视频时长要求，请将这些条件放在对应成片或封面清单项", "brief")
			continue
		}
		if strings.TrimSpace(b.Language) == "" {
			add(req.ID, "language_missing", "请人工标注语言；无语言内容可填「不适用」", "binding")
		}
		member, e := deliveryMember(ctx, q, p.WorkspaceID, req.ApproverID)
		if e != nil {
			return out, e
		}
		if !member {
			add(req.ID, "approver_unavailable", "请在简报中指定当前有效的审核成员", "brief")
		}
		f := domain.DeliveryFile{RequirementID: req.ID, Title: req.Title, Kind: b.Kind, Path: deliveryPath(index+1, req.Title, req.Format), Language: strings.TrimSpace(b.Language), LanguageSource: "human", ApproverID: req.ApproverID, Quality: req.Quality}
		if b.Kind == "notes" {
			if strings.TrimSpace(b.Text) == "" {
				add(req.ID, "notes_missing", "请填写需要固定到本次交付版本的说明正文", "binding")
				continue
			}
			f.Text, f.SHA256, f.Size, f.MIMEType = b.Text, Hash(b.Text), int64(len(b.Text)), "text/plain; charset=utf-8"
			out.Files = append(out.Files, f)
			continue
		}
		var a domain.Row
		if b.Kind == "cover" {
			a, e = one(ctx, q, "assets", b.AssetID, project, false)
			if e == nil && b.RenderID != "" {
				if !videoRender[b.RenderID] {
					add(req.ID, "cover_render_mismatch", "固定封面必须对应本清单已绑定的同一次视频导出", "binding")
					continue
				}
				_, frozen, renderErr := deliveryRender(ctx, q, project, branch, b.RenderID)
				if renderErr != nil {
					add(req.ID, "source_unavailable", "封面绑定的正式成片导出不可用", "binding")
					continue
				}
				if !deliveryCoverMatchesSnapshot(a, frozen) {
					add(req.ID, "cover_source_mismatch", "封面须为该固定成片快照中的原图，且原件 SHA256、字节数与格式须完全一致", "binding")
					continue
				}
				f.RenderID, f.RenderProjectRevision = b.RenderID, frozen.Project.Revision
			}
		} else {
			var render domain.Row
			var snap domain.Snapshot
			render, snap, e = deliveryRenderForBinding(ctx, q, project, branch, b.RenderID, b.AudioRenderID)
			if e == nil {
				f.RenderID = b.RenderID
				f.AudioRenderID = b.AudioRenderID
				if b.Kind == "audio" {
					f.Audio = deliveryAudioProof(req, draft, render)
					if status := domain.String(f.Audio.TargetCheck, "overall"); status != "pass" && status != "not-configured" {
						add(req.ID, "audio_target_"+status, "音频文件已生成，但固定简报目标尚未全部通过", "render")
					}
				}
				f.RenderProjectRevision = snap.Project.Revision
				if b.Kind == "source-project" {
					if !(b.AudioRenderID != "" && audioRender[b.AudioRenderID] || b.RenderID != "" && videoRender[b.RenderID]) {
						add(req.ID, "source_render_mismatch", "源工程必须对应本清单中已绑定的同一次视频或音频导出", "binding")
						continue
					}
					_, summary, sourceErr := DeliverySourceProject(snap)
					if sourceErr != nil {
						add(req.ID, "source_graph_invalid", sourceErr.Error(), "render")
						continue
					}
					_, currentSummary, recordErr := projectDeliveryUseSource(ctx, q, p, project, snap)
					if recordErr != nil {
						policyReadError = recordErr
					} else {
						summary = currentSummary
					}
					f.Source, f.MIMEType = &summary, "application/zip"
					out.Files = append(out.Files, f)
					continue
				}
				f.CaptionMode = "none"
				if len(snap.Captions) > 0 && b.AudioRenderID == "" {
					f.CaptionMode = "burned-in"
				}
				if b.Kind != "audio" {
					if captionErr := ValidateCaptionSources(snap); captionErr != nil {
						add(req.ID, "caption_review_required", "此固定输出的字幕来源待复核，请核对后生成新的固定输出", "transcript")
						continue
					}
				}
				if b.Kind == "subtitles" {
					f.CaptionMode = "sidecar-srt"
					if !(b.AudioRenderID != "" && audioRender[b.AudioRenderID] || b.RenderID != "" && videoRender[b.RenderID]) {
						add(req.ID, "subtitle_render_mismatch", "SRT 必须对应本清单中已绑定的同一次视频或音频导出", "binding")
						continue
					}
					if len(snap.Captions) == 0 {
						add(req.ID, "captions_missing", "所选成片的固定快照没有字幕", "transcript")
						continue
					}
					body := DeliverySRT(snap.Captions)
					f.SHA256 = Hash(body)
					f.Size = int64(len(body))
					f.MIMEType = "text/plain; charset=utf-8"
					f.Captions = snap.Captions
					out.Files = append(out.Files, f)
					continue
				}
				a, e = one(ctx, q, "assets", domain.String(render, "asset_id"), project, false)
			}
		}
		if e != nil {
			add(req.ID, "source_unavailable", "绑定文件已不可用或不是此分支成功的正式导出，请重新选择", "binding")
			continue
		}
		mime := domain.String(a, "mime_type")
		if (b.Kind == "video" && mime != "video/mp4") || (b.Kind == "audio" && mime != "audio/wav") || (req.Format == "png" && mime != "image/png") || (req.Format == "jpg" && mime != "image/jpeg") {
			add(req.ID, "format_mismatch", "实际文件格式与简报要求不一致", "binding")
			continue
		}
		f.AssetID = domain.String(a, "id")
		f.SHA256 = domain.String(a, "sha256")
		f.Size = int64(domain.Number(a, "size"))
		f.MIMEType = mime
		f.Width = int(domain.Number(a, "width"))
		f.Height = int(domain.Number(a, "height"))
		f.DurationMs = int64(domain.Number(a, "duration_ms"))
		if (b.Kind != "audio" && (f.Width <= 0 || f.Height <= 0)) || len(f.SHA256) != 64 || f.Size <= 0 {
			add(req.ID, "metadata_invalid", "实际文件的尺寸或完整性数据不完整", "binding")
			continue
		}
		if (b.Kind == "video" || b.Kind == "audio") && f.DurationMs <= 0 {
			add(req.ID, "metadata_invalid", "实际成片时长不可用", "render")
		}
		if req.Width > 0 && (f.Width != req.Width || f.Height != req.Height) {
			add(req.ID, "dimensions_mismatch", fmt.Sprintf("实际文件为 %d×%d，简报要求 %d×%d", f.Width, f.Height, req.Width, req.Height), "render")
		}
		if req.AspectRatio != "" {
			var w, h int
			if _, e := fmt.Sscanf(req.AspectRatio, "%d:%d", &w, &h); e != nil || w <= 0 || h <= 0 || absInt(f.Width*h-f.Height*w) > w+h {
				add(req.ID, "aspect_mismatch", "实际文件画幅不符合简报要求 "+req.AspectRatio, "render")
			}
		}
		if req.DurationSeconds > 0 && (b.Kind == "video" || b.Kind == "audio") && absInt(int(f.DurationMs)-req.DurationSeconds*1000) > 80 {
			add(req.ID, "duration_mismatch", "实际成片时长不符合简报要求（容差 80 毫秒）", "render")
		}
		out.Files = append(out.Files, f)
	}
	for id := range byID {
		if !known[id] {
			add(id, "requirement_removed", "绑定对应的清单项已不存在，请明确移除旧绑定", "binding")
		}
	}
	if _, e := AudioDeliveryPackageLimit(out.Files); e != nil {
		add("", "audio_package_limit", e.Error(), "binding")
	}
	out.TechnicalReady = len(out.Diagnostics) == 0 && len(out.Files) > 0
	out.Ready = out.TechnicalReady
	if out.TechnicalReady {
		g, err := collectDeliveryUseDependencies(ctx, q, project, branch, out.Files)
		c, contextErr := deliveryUseContext(draft["use_context"])
		var check domain.DeliveryUseCheck
		if err == nil && contextErr == nil {
			check, _, err = evaluateDeliveryUse(ctx, q, p, project, branch, "", g, c, "freeze", false)
		}
		if err != nil || contextErr != nil {
			check = deliveryUseUnavailable(err)
		}
		if policyReadError != nil {
			check = deliveryUseUnavailable(policyReadError)
		}
		out.UseCheck = &check
		out.Ready = out.Ready && check.Ready
	}
	return out, nil
}

func deliveryCoverMatchesSnapshot(asset domain.Row, snapshot domain.Snapshot) bool {
	for _, original := range snapshot.Assets {
		if domain.String(original, "id") == domain.String(asset, "id") {
			mime := domain.String(original, "mimeType")
			return (mime == "image/png" || mime == "image/jpeg") && mime == domain.String(asset, "mime_type") && len(domain.String(original, "sha256")) == 64 && domain.String(original, "sha256") == domain.String(asset, "sha256") && domain.Number(original, "size") > 0 && domain.Number(original, "size") == domain.Number(asset, "size") && !strings.HasPrefix(domain.String(domain.DecodeRow(original["metadata"]), "purpose"), "delivery-")
		}
	}
	return false
}
func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (s *Store) DeliveryContext(ctx context.Context, p Principal, project, branch string) (domain.Row, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if _, e = branchRow(ctx, tx, project, branch); e != nil {
		return nil, e
	}
	brief, e := deliveryBrief(ctx, tx, project, branch)
	if e != nil {
		return nil, e
	}
	ds, e := rows(ctx, tx, `SELECT to_jsonb(d) FROM delivery_drafts d WHERE project_id=$1 AND branch_id=$2`, project, branch)
	if e != nil {
		return nil, e
	}
	var draft domain.Row
	if len(ds) > 0 {
		draft = ds[0]
	}
	pf, e := deliveryPreflight(ctx, tx, p, project, branch, brief, draft)
	if e != nil {
		return nil, e
	}
	revisions, e := rows(ctx, tx, `SELECT to_jsonb(d)||jsonb_build_object('reviewStatus',r.status,'roundRevision',r.revision,'package',CASE WHEN p.id IS NULL THEN NULL ELSE to_jsonb(p)-'manifest_json' END) FROM delivery_revisions d JOIN review_rounds r ON r.id=d.round_id AND r.purpose='project' LEFT JOIN delivery_packages p ON p.delivery_revision_id=d.id WHERE d.project_id=$1 AND d.branch_id=$2 ORDER BY d.ordinal DESC`, project, branch)
	if e != nil {
		return nil, e
	}
	renders, e := rows(ctx, tx, `SELECT to_jsonb(e)-'snapshot' FROM media_exports e WHERE project_id=$1 AND snapshot->'project'->>'branchId'=$2 AND state='succeeded' AND options->>'mode'='final' AND COALESCE(options->>'kind','')<>'audio-render' ORDER BY created_at DESC LIMIT 200`, project, branch)
	if e != nil {
		return nil, e
	}
	audioRows, e := rows(ctx, tx, `SELECT to_jsonb(e)-'snapshot' FROM media_exports e WHERE project_id=$1 AND snapshot->'project'->>'branchId'=$2 AND state='succeeded' AND options->>'kind'='audio-render' AND options->>'mode'='final' ORDER BY created_at DESC LIMIT 200`, project, branch)
	if e != nil {
		return nil, e
	}
	audioRenders := []domain.Row{}
	for _, r := range audioRows {
		verified, _, err := deliveryAudioRender(ctx, tx, project, branch, domain.String(r, "id"))
		if err != nil {
			continue
		}
		delete(verified, "snapshot")
		audioRenders = append(audioRenders, API(verified))
	}

	members, e := rows(ctx, tx, `SELECT jsonb_build_object('id',u.id,'name',u.name,'role',m.role) FROM memberships m JOIN users u ON u.id=m.user_id WHERE m.workspace_id=$1 AND m.disabled_at IS NULL AND m.role IN ('owner','editor','reviewer') ORDER BY u.name`, p.WorkspaceID)
	if e != nil {
		return nil, e
	}
	mapRows := func(rr []domain.Row) []domain.Row {
		o := []domain.Row{}
		for _, v := range rr {
			o = append(o, API(v))
		}
		return o
	}
	var outputDraft any
	if draft != nil {
		outputDraft = API(draft)
	}
	var projectRevision int64
	if e = tx.QueryRow(ctx, `SELECT revision FROM projects WHERE id=$1`, project).Scan(&projectRevision); e != nil {
		return nil, e
	}
	if e = s.recheckDeliveryRead(ctx, p, project); e != nil {
		return nil, e
	}
	return domain.Row{"projectRevision": projectRevision, "brief": API(brief), "document": briefDocument(brief), "draft": outputDraft, "preflight": pf, "revisions": mapRows(revisions), "renders": mapRows(renders), "audioRenders": audioRenders, "members": members}, nil
}

// DeliveryPreparation returns bytes to stage without mutating any project facts.
// ExecuteDelivery recomputes these bytes under the command's aggregate lock.
func (s *Store) DeliveryPreparation(ctx context.Context, p Principal, project, branch, draftID string) ([]domain.DeliveryFile, map[string][]byte, error) {
	v, e := s.DeliveryContext(ctx, p, project, branch)
	if e != nil {
		return nil, nil, e
	}
	draft := domain.DecodeRow(v["draft"])
	if domain.String(draft, "id") != draftID {
		return nil, nil, domain.E("not_found", "清单草稿不存在")
	}
	pf := v["preflight"].(domain.DeliveryPreflight)
	if !pf.TechnicalReady {
		return nil, nil, &domain.Error{Code: "delivery_incomplete", Message: "当前交付清单尚不具备送审条件", Details: pf}
	}
	if pf.UseCheck != nil {
		for _, f := range pf.UseCheck.Findings {
			if deliveryUseHard(f.Status) {
				return nil, nil, requireDeliveryUse(*pf.UseCheck)
			}
		}
		for _, n := range pf.UseCheck.Coverage.Notes {
			if n.Blocking {
				return nil, nil, requireDeliveryUse(*pf.UseCheck)
			}
		}
	}
	bodies := map[string][]byte{}
	for _, f := range pf.Files {
		if f.Kind == "subtitles" {
			bodies[f.RequirementID] = []byte(DeliverySRT(f.Captions))
		} else if f.Kind == "notes" {
			bodies[f.RequirementID] = []byte(f.Text)
		}
	}
	return pf.Files, bodies, nil
}

func (x *commandTx) saveDeliveryDraft() error {
	r, e := payload(x.c, "id", "briefId", "bindings", "rebase", "useContext")
	if e != nil {
		return e
	}
	id := domain.String(r, "id")
	if !domain.ValidID(id) {
		return domain.E("invalid_argument", "清单草稿需要稳定 UUID")
	}
	brief, e := x.load("brief", domain.String(r, "briefId"), true)
	if e != nil {
		return e
	}
	bindings, e := deliveryBindings(r["bindings"])
	if e != nil {
		return e
	}
	useContext, e := deliveryUseContext(r["useContext"])
	if e != nil {
		return e
	}
	if value, present := r["useContext"]; present && value == nil {
		return domain.E("invalid_argument", "用途上下文不能为 null；请明确选择或保留 unspecified")
	}
	prior, e := rows(x.ctx, x.tx, `SELECT to_jsonb(d) FROM delivery_drafts d WHERE project_id=$1 AND branch_id=$2 FOR UPDATE`, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return e
	}
	patch := domain.Row{"brief_id": brief["id"], "brief_revision": brief["revision"], "brief_document": deliveryJSON(briefDocument(brief)), "bindings": deliveryJSON(bindings), "use_context": deliveryJSON(useContext), "updated_at": Now()}
	if len(prior) == 0 {
		if x.c.ExpectedRevisions[id] != 0 {
			return domain.E("revision_conflict", "新交付草稿应以版本 0 创建")
		}
		patch["id"] = id
		return x.insert("deliveryDraft", patch)
	}
	if domain.String(prior[0], "id") != id {
		return &domain.Error{Code: "revision_conflict", Message: "此分支已有另一个交付草稿", Details: API(prior[0])}
	}
	// Older clients cannot silently erase a previously declared delivery purpose.
	if _, supplied := r["useContext"]; !supplied {
		patch["use_context"] = prior[0]["use_context"]
	}
	before, e := x.load("deliveryDraft", id, true)
	if e != nil {
		return e
	}
	if domain.Number(before, "brief_revision") != domain.Number(brief, "revision") {
		rebase, _ := r["rebase"].(bool)
		if !rebase {
			return domain.E("brief_changed", "需要明确按新版简报重新核对绑定；查看最新不会自动重置基线")
		}
	}
	return x.update("deliveryDraft", before, patch)
}
func (x *commandTx) freezeDelivery() error {
	r, e := payload(x.c, "id", "draftId", "useCheckDigest", "useDecision")
	if e != nil {
		return e
	}
	id := domain.String(r, "id")
	if !domain.ValidID(id) {
		return domain.E("invalid_argument", "固定版本需要稳定 UUID")
	}
	if _, e = x.load("project", x.c.ProjectID, true); e != nil {
		return e
	}
	draft, e := x.load("deliveryDraft", domain.String(r, "draftId"), true)
	if e != nil {
		return e
	}
	brief, e := x.load("brief", domain.String(draft, "brief_id"), true)
	if e != nil {
		return e
	}
	pf, e := deliveryPreflight(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, brief, draft)
	if e != nil {
		return e
	}
	if !pf.TechnicalReady {
		return &domain.Error{Code: "delivery_incomplete", Message: "当前交付清单尚不具备送审条件", Details: pf}
	}
	useGraph, e := collectDeliveryUseDependencies(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, pf.Files)
	if e != nil {
		return e
	}
	useContext, e := deliveryUseContext(draft["use_context"])
	if e != nil {
		return e
	}
	useCheck, allUnknown, e := evaluateDeliveryUse(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, "", useGraph, useContext, "freeze", true)
	if e != nil {
		return e
	}
	if e = deliveryUsePreviewMatches(r["useCheckDigest"], useCheck, allUnknown); e != nil {
		return e
	}
	var useDecision *domain.DeliveryUseDecision
	if raw, ok := r["useDecision"]; ok {
		d, err := x.validateDeliveryUseDecision(raw, id, useCheck)
		if err != nil {
			return err
		}
		useDecision = &d
		useCheck.Decisions = append(useCheck.Decisions, d)
		now, err := AssetUseDatabaseTime(x.ctx, x.tx)
		if err != nil {
			return err
		}
		applyDeliveryUseDecisions(&useCheck, "freeze", now)
	}
	if e = requireDeliveryUse(useCheck); e != nil {
		return e
	}
	prepared, _ := x.ctx.Value(deliveryPreparedKey{}).(map[string]domain.Row)
	_, inspectingLeases := x.ctx.Value(leaseInspectionKey{}).(*leaseInspection)
	for i, f := range pf.Files {
		// The private lease trial is rolled back by Execute. It must still
		// validate scope/CAS/use decisions, but cannot verify or materialize
		// files before the real freeze HTTP handler prepares their proof.
		// Auxiliary assets never require an editing lease. No public command
		// can set this context, so actual freezes retain every proof below.
		if inspectingLeases {
			continue
		}
		if f.Kind != "subtitles" && f.Kind != "notes" && f.Kind != "source-project" {
			proof := prepared["asset:"+f.AssetID]
			if domain.String(proof, "sha256") != f.SHA256 || int64(domain.Number(proof, "size")) != f.Size {
				return domain.E("delivery_preparation_required", "送审前必须核验实际文件完整性")
			}
			continue
		}
		a, ok := prepared[f.RequirementID]
		if !ok || domain.String(a, "storage_key") == "" {
			return domain.E("delivery_preparation_required", "请通过交付送审入口核验并固定字幕文件")
		}
		if f.Kind == "source-project" {
			if f.Source == nil || domain.String(a, "sourceSnapshotSha256") != f.Source.SnapshotSHA256 || domain.String(a, "sourceUseRecordsDigest") != f.Source.UseRecordsDigest || domain.String(a, "sourceRenderId") != f.RenderID || domain.String(a, "sourceAudioRenderId") != f.AudioRenderID || domain.String(a, "mime_type") != "application/zip" || len(domain.String(a, "sha256")) != 64 || domain.Number(a, "size") <= 0 {
				return domain.E("delivery_preparation_required", "源工程必须由所选成片的同一固定快照生成并核验")
			}
		} else if domain.String(a, "sha256") != f.SHA256 || int64(domain.Number(a, "size")) != f.Size {
			return domain.E("delivery_preparation_required", "生成文件与此清单修订不一致")
		}
		a = domain.DecodeRow(a)
		delete(a, "sourceSnapshotSha256")
		delete(a, "sourceUseRecordsDigest")
		delete(a, "sourceRenderId")
		delete(a, "sourceAudioRenderId")
		a["id"] = domain.ID()
		a["metadata"] = domain.Row{"purpose": "delivery-" + f.Kind, "deliveryRevisionId": id, "renderId": f.RenderID, "audioRenderId": f.AudioRenderID, "source": deliveryJSON(f.Source)}
		if e = x.insert("asset", a); e != nil {
			return e
		}
		pf.Files[i].AssetID = domain.String(a, "id")
		pf.Files[i].MIMEType = domain.String(a, "mime_type")
		pf.Files[i].SHA256 = domain.String(a, "sha256")
		pf.Files[i].Size = int64(domain.Number(a, "size"))
		pf.Files[i].Prepared = true
	}
	var ordinal int
	if e = x.tx.QueryRow(x.ctx, `SELECT coalesce(max(ordinal),0)+1 FROM delivery_revisions WHERE project_id=$1 AND branch_id=$2`, x.c.ProjectID, x.c.BranchID).Scan(&ordinal); e != nil {
		return e
	}
	snap, e := snapshot(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return e
	}
	snap.History = []domain.Row{}
	reviewSnapshot := domain.DecodeRow(snap)
	reviewSnapshot["deliveryTarget"] = domain.Row{"id": id, "ordinal": ordinal, "briefId": brief["id"], "briefRevision": brief["revision"], "briefDocument": draft["brief_document"], "files": deliveryJSON(pf.Files)}
	roundID := domain.ID()
	if e = x.insert("review", domain.Row{"id": roundID, "title": fmt.Sprintf("交付固定版本 D%d · 简报 %v", ordinal, brief["revision"]), "reviewed_revision": x.project["revision"], "snapshot": reviewSnapshot, "created_by": x.p.UserID}); e != nil {
		return e
	}
	seen := map[string]bool{}
	for _, f := range pf.Files {
		if seen[f.ApproverID] {
			continue
		}
		seen[f.ApproverID] = true
		if e = x.insert("reviewRequirement", domain.Row{"round_id": roundID, "reviewer_id": f.ApproverID}); e != nil {
			return e
		}
	}
	// The protected rows remain locked, but time continues while files and the
	// review snapshot are inserted. Re-evaluate immediately before the fixed row.
	useCheck, _, e = evaluateDeliveryUse(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, "", useGraph, useContext, "freeze", true)
	if e != nil {
		return e
	}
	if useDecision != nil {
		useCheck.Decisions = append(useCheck.Decisions, *useDecision)
		now, clockErr := AssetUseDatabaseTime(x.ctx, x.tx)
		if clockErr != nil {
			return clockErr
		}
		applyDeliveryUseDecisions(&useCheck, "freeze", now)
	}
	if e = requireDeliveryUse(useCheck); e != nil {
		return e
	}
	if e = x.insert("deliveryRevision", domain.Row{"id": id, "ordinal": ordinal, "draft_id": draft["id"], "draft_revision": draft["revision"], "brief_id": brief["id"], "brief_revision": brief["revision"], "project_revision": x.project["revision"], "brief_document": draft["brief_document"], "files": deliveryJSON(pf.Files), "round_id": roundID, "created_by": x.p.UserID, "use_context": deliveryJSON(useContext), "use_dependencies": deliveryJSON(useGraph), "use_check": deliveryJSON(useCheck)}); e != nil {
		return e
	}
	if useDecision != nil {
		return x.insertDeliveryUseDecision(*useDecision)
	}
	return nil
}
func (x *commandTx) sealDelivery() error {
	r, e := payload(x.c, "id", "deliveryRevisionId")
	if e != nil {
		return e
	}
	if !domain.ValidID(domain.String(r, "id")) {
		return domain.E("invalid_argument", "固定包需要稳定 UUID")
	}
	d, e := x.load("deliveryRevision", domain.String(r, "deliveryRevisionId"), true)
	if e != nil {
		return e
	}
	round, e := x.load("review", domain.String(d, "round_id"), true)
	if e != nil {
		return e
	}
	target := domain.DecodeRow(domain.DecodeRow(round["snapshot"])["deliveryTarget"])
	if domain.String(round, "purpose") != "project" || domain.String(target, "id") != domain.String(d, "id") || domain.String(round, "status") != "approved" {
		return domain.E("delivery_review_required", "必须由指定审核人批准本固定版本的全部文件")
	}
	var exists bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM delivery_packages WHERE delivery_revision_id=$1)`, d["id"]).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return domain.E("already_packaged", "此固定版本已形成交付包，请下载原包")
	}
	decisions, e := rows(x.ctx, x.tx, `SELECT to_jsonb(d)||jsonb_build_object('reviewerName',u.name) FROM review_decisions d JOIN users u ON u.id=d.reviewer_id WHERE d.round_id=$1 ORDER BY d.reviewer_id`, round["id"])
	if e != nil {
		return e
	}
	required, e := rows(x.ctx, x.tx, `SELECT to_jsonb(r) FROM reviewer_requirements r WHERE round_id=$1 AND required ORDER BY reviewer_id`, round["id"])
	if e != nil {
		return e
	}
	if len(required) == 0 {
		return domain.E("delivery_review_required", "固定版本缺少指定审核人")
	}
	for _, a := range required {
		uid := domain.String(a, "reviewer_id")
		active, e := deliveryMember(x.ctx, x.tx, x.p.WorkspaceID, uid)
		if e != nil {
			return e
		}
		approved := false
		for _, d := range decisions {
			if domain.String(d, "reviewer_id") == uid && domain.String(d, "decision") == "approved" {
				approved = true
			}
		}
		if !active || !approved {
			return domain.E("delivery_review_required", "指定审核人未批准或权限已失效，需要建立新的固定审核版本")
		}
	}
	files := deliveryFiles(d["files"])
	useGraph, _, e := fixedDeliveryUseGraph(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, d)
	if e != nil {
		return e
	}
	useContext, e := deliveryUseContext(d["use_context"])
	if e != nil {
		return e
	}
	useCheck, _, e := evaluateDeliveryUse(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, domain.String(d, "id"), useGraph, useContext, "seal", true)
	if e != nil {
		return e
	}
	if e = requireDeliveryUse(useCheck); e != nil {
		return e
	}
	prepared, _ := x.ctx.Value(deliveryPreparedKey{}).(map[string]domain.Row)
	_, inspectingLeases := x.ctx.Value(leaseInspectionKey{}).(*leaseInspection)
	for _, f := range files {
		proof := prepared["asset:"+f.AssetID]
		// The private lease trial rolls back its transaction. File verification
		// belongs to the real seal handler; the trial still checks every stored
		// asset identity, approval, use decision and expected revision below.
		if !inspectingLeases && (domain.String(proof, "sha256") != f.SHA256 || int64(domain.Number(proof, "size")) != f.Size) {
			return domain.E("delivery_preparation_required", "成包前必须核验全部实际文件完整性")
		}
		a, e := x.load("asset", f.AssetID, false)
		if e != nil {
			return e
		}
		if domain.String(a, "sha256") != f.SHA256 || int64(domain.Number(a, "size")) != f.Size {
			return domain.E("checksum_mismatch", "固定文件身份或哈希发生异常")
		}
	}
	useCheck, _, e = evaluateDeliveryUse(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, domain.String(d, "id"), useGraph, useContext, "seal", true)
	if e != nil {
		return e
	}
	if e = requireDeliveryUse(useCheck); e != nil {
		return e
	}
	manifest := domain.Row{"schemaVersion": 1, "kind": "orafo-fixed-delivery", "deliveryRevisionId": d["id"], "ordinal": d["ordinal"], "workspaceId": x.p.WorkspaceID, "projectId": x.c.ProjectID, "branchId": x.c.BranchID, "briefId": d["brief_id"], "briefRevision": d["brief_revision"], "briefDocument": d["brief_document"], "projectRevision": d["project_revision"], "files": d["files"], "review": domain.Row{"roundId": round["id"], "scope": "exact-delivery-files-and-brief", "decisions": decisions, "requirements": required}, "createdAt": Now(), "createdBy": x.p.UserID, "distribution": "workspace-internal-download", "importPolicy": "approval records are historical evidence, not approval in another workspace"}
	manifest["useCheck"] = deliveryJSON(useCheck)
	manifest["useContext"] = deliveryJSON(useContext)
	b, e := json.MarshalIndent(manifest, "", "  ")
	if e != nil {
		return e
	}
	return x.insert("deliveryPackage", domain.Row{"id": r["id"], "delivery_revision_id": d["id"], "manifest": manifest, "manifest_json": string(b), "manifest_sha256": Hash(string(b)), "created_by": x.p.UserID})
}

func (s *Store) FixedDelivery(ctx context.Context, p Principal, project, branch, id string) (domain.Row, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	d, e := one(ctx, tx, "delivery_revisions", id, project, false)
	if e != nil {
		return nil, e
	}
	if domain.String(d, "branch_id") != branch {
		return nil, domain.E("scope_mismatch", "固定版本不属于此分支")
	}
	rr, e := one(ctx, tx, "review_rounds", domain.String(d, "round_id"), project, false)
	if e != nil {
		return nil, e
	}
	if domain.String(rr, "purpose") != "project" {
		return nil, domain.E("delivery_review_required", "交付只接受原项目正式审核")
	}
	decisions, e := rows(ctx, tx, `SELECT to_jsonb(d)||jsonb_build_object('reviewerName',u.name) FROM review_decisions d JOIN users u ON u.id=d.reviewer_id WHERE round_id=$1 ORDER BY d.created_at`, rr["id"])
	if e != nil {
		return nil, e
	}
	req, e := rows(ctx, tx, `SELECT to_jsonb(q)||jsonb_build_object('name',u.name,'active',m.disabled_at IS NULL AND m.role IN ('owner','editor','reviewer')) FROM reviewer_requirements q JOIN users u ON u.id=q.reviewer_id LEFT JOIN memberships m ON m.user_id=q.reviewer_id AND m.workspace_id=q.workspace_id WHERE q.round_id=$1 ORDER BY u.name`, rr["id"])
	if e != nil {
		return nil, e
	}
	pk, e := rows(ctx, tx, `SELECT to_jsonb(p) FROM delivery_packages p WHERE delivery_revision_id=$1`, id)
	if e != nil {
		return nil, e
	}
	var pack any
	if len(pk) > 0 {
		pack = API(pk[0])
	}
	out := domain.Row{"delivery": API(d), "round": API(rr), "decisions": decisions, "reviewers": req, "package": pack}
	useGraph, legacy, err := fixedDeliveryUseGraph(ctx, tx, project, branch, d)
	c, contextErr := deliveryUseContext(d["use_context"])
	action := "seal"
	if pack != nil {
		action = "download"
	}
	out["currentUseAction"] = action
	if err == nil && contextErr == nil {
		check, _, checkErr := evaluateDeliveryUse(ctx, tx, p, project, branch, id, useGraph, c, action, false)
		if checkErr == nil {
			out["currentUseCheck"] = check
		} else {
			out["currentUseCheck"] = deliveryUseUnavailable(checkErr)
		}
	} else {
		out["currentUseCheck"] = deliveryUseUnavailable(err)
	}
	out["legacyUnchecked"] = legacy
	if e = s.recheckDeliveryRead(ctx, p, project); e != nil {
		return nil, e
	}
	return out, nil
}
