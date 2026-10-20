package data

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func storySourceChanged(message string) error {
	return domain.E("story_method_source_changed", message)
}

// Only a missing or foreign scoped object is a deterministic source change.
// Transport, cancellation and database failures must never become durable rejection.
func storySourceLookupError(e error, message string) error {
	if e == nil {
		return nil
	}
	var de *domain.Error
	if errors.Is(e, pgx.ErrNoRows) || (errors.As(e, &de) && (de.Code == "not_found" || de.Code == "scope_mismatch")) {
		return storySourceChanged(message)
	}
	return e
}
func errorIsTransientStorySource(e error) bool {
	var de *domain.Error
	return !errors.As(storySourceLookupError(e, "missing"), &de) || de.Code != "story_method_source_changed"
}
func storySourceIdentity(p Principal, project, branch string) domain.StoryMethodSourceScopeV1 {
	return domain.StoryMethodSourceScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}
}
func storySourceAccess(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, write bool) error {
	for _, id := range []string{p.WorkspaceID, p.UserID, project, branch} {
		if !domain.ValidProjectRecipeID(id) {
			return domain.E("story_method_source_invalid", "来源范围身份无效")
		}
	}
	if p.TokenScope != "" && p.TokenScope != "read" && p.TokenScope != "write" {
		return domain.E("forbidden", "凭据范围无效")
	}
	var role, status string
	query := `SELECT m.role,p.status FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id JOIN branches b ON b.project_id=p.id WHERE p.id=$1 AND p.workspace_id=$2 AND b.id=$3 AND m.user_id=$4 AND m.disabled_at IS NULL`
	if write {
		query += " FOR SHARE OF m,b"
	}
	e := tx.QueryRow(ctx, query, project, p.WorkspaceID, branch, p.UserID).Scan(&role, &status)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("not_found", "项目分支不存在或无权读取")
	}
	if e != nil {
		return e
	}
	if role != "owner" && role != "editor" && role != "reviewer" && role != "viewer" {
		return domain.E("forbidden", "当前成员没有读取权限")
	}
	if write && (!editRole(role) || p.TokenScope == "read" || status != "active") {
		return domain.E("forbidden", "当前作品或身份不能固定新的来源")
	}
	return nil
}
func storySourceEntity(r domain.Row) domain.StoryMethodEntityV1 {
	return domain.StoryMethodEntityV1{ID: domain.String(r, "id"), Revision: int64(domain.Number(r, "revision")), Type: domain.String(r, "type"), Title: domain.String(r, "title"), Content: domain.String(r, "content"), Properties: asRow(r["properties"])}
}

// ResolveStoryMethodSourceTx never writes or invokes an old Film resolver with
// fake origin data. Its snapshot is a source pin, not a delivery approval.
func ResolveStoryMethodSourceTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, selection domain.StoryMethodSourceSelectionV1) (domain.StoryMethodSourceSnapshotV1, error) {
	out := domain.StoryMethodSourceSnapshotV1{SchemaVersion: 1, Kind: "story-method-source-snapshot", Identity: domain.FilmIdentityV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch}, Source: selection, OrderedShots: []domain.StoryMethodShotSourceV1{}, ReferencedEntities: []domain.StoryMethodEntityV1{}, ReadResources: []domain.FilmResourceVersionV1{}, MissingItems: []domain.StoryMethodSourceIssueV1{}, ReadyForShotWork: true}
	if e := selection.Validate(); e != nil {
		return out, e
	}
	if e := storySourceAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	row, e := filmRow(ctx, tx, "script_documents", selection.ScriptDocumentID, project, branch)
	if e != nil {
		return out, storySourceLookupError(e, "剧本原件不可读取")
	}
	if int64(domain.Number(row, "revision")) != selection.ScriptRevision {
		return out, storySourceChanged("剧本修订已变化，请读取当前原件")
	}
	if domain.String(row, "workspace_id") != p.WorkspaceID {
		return out, domain.E("scope_mismatch", "剧本不在当前工作区")
	}
	d, e := decodeScript(row)
	if e != nil {
		return out, e
	}
	if e = domain.ValidateScript(d); e != nil {
		return out, storySourceChanged("剧本结构不可核对")
	}
	out.Document = d
	if e = strictValue(row["original_document"], &out.Original); e != nil {
		return out, storySourceChanged("剧本原始文稿不可核对")
	}
	var historical []byte
	e = tx.QueryRow(ctx, `SELECT id::text,command_id::text,actor_id::text,snapshot FROM script_revisions WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND script_id=$4 AND revision=$5`, p.WorkspaceID, project, branch, selection.ScriptDocumentID, selection.ScriptRevision).Scan(&out.RevisionProof.RevisionID, &out.RevisionProof.CommandID, &out.RevisionProof.ActorID, &historical)
	if e != nil {
		return out, storySourceLookupError(e, "此剧本修订没有可核对的原件历史")
	}
	var historicalRow domain.Row
	if json.Unmarshal(historical, &historicalRow) != nil || !sameTextRevisionJSON(marshalJSON(filmSemanticRow(row)), marshalJSON(filmSemanticRow(historicalRow))) {
		return out, storySourceChanged("剧本当前修订与已保存历史不一致")
	}
	out.RevisionProof.SnapshotSHA256 = Hash(string(marshalJSON(filmSemanticRow(historicalRow))))
	out.RevisionProof.ProofKind = "stored-script-revision-not-command-receipt"
	reads := newFilmExecution("story-method-source")
	reads.read("scriptDocument", row)
	entityRows := map[string]domain.Row{}
	takeRows := map[string]domain.Row{}
	assetRows := map[string]domain.Row{}
	entity := func(id string) (domain.Row, error) {
		if r, ok := entityRows[id]; ok {
			return r, nil
		}
		r, e := filmRow(ctx, tx, "creative_entities", id, project, branch)
		if e != nil {
			return nil, e
		}
		if domain.String(r, "workspace_id") != p.WorkspaceID {
			return nil, domain.E("scope_mismatch", "对象不在当前工作区")
		}
		entityRows[id] = r
		reads.read("entity", r)
		return r, nil
	}
	scriptEntity, e := entity(domain.String(row, "entity_id"))
	if e != nil {
		return out, storySourceLookupError(e, "剧本对象不可核对")
	}
	if domain.String(scriptEntity, "type") != "script" {
		return out, storySourceChanged("剧本对象不可核对")
	}
	out.ScriptEntity = storySourceEntity(scriptEntity)
	if domain.String(scriptEntity, "content") != domain.ScriptText(d) {
		return out, storySourceChanged("剧本正文与结构化原件不一致")
	}
	if selection.Kind == "outline-script" {
		var raw []byte
		var undone *string
		e = tx.QueryRow(ctx, `SELECT payload,undone_by::text FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND type='script.outline.apply'`, selection.OriginOutlineCommandID, p.WorkspaceID, project, branch).Scan(&raw, &undone)
		if e != nil {
			return out, storySourceLookupError(e, "原起稿命令不可核对")
		}
		var origin domain.StoryOutlineApplyPayload
		if json.Unmarshal(raw, &origin) != nil || undone != nil || origin.Plan.ScriptDocumentID != selection.ScriptDocumentID || origin.Plan.ScriptEntityID != out.ScriptEntity.ID || origin.Plan.Scope.ProjectID != project || origin.Plan.Scope.BranchID != branch || origin.Plan.Scope.WorkspaceID != p.WorkspaceID {
			return out, storySourceChanged("起稿命令与本原件不符或已撤销")
		}
		out.OutlineProof = &domain.StoryMethodOutlineProofV1{CommandID: selection.OriginOutlineCommandID, PlanSHA256: Hash(string(marshalJSON(origin.Plan))), InputDigest: origin.Plan.InputDigest}
	}
	issue := func(code, message, entityID, requirementID, linkID string, blocking bool) {
		out.MissingItems = append(out.MissingItems, domain.StoryMethodSourceIssueV1{Code: code, Message: message, EntityID: entityID, RequirementID: requirementID, LinkID: linkID, BlocksShotWork: blocking})
		if blocking {
			out.ReadyForShotWork = false
		}
	}
	if strings.TrimSpace(domain.ScriptText(d)) == "" {
		issue("missing_script_text", "剧本尚无有效正文", "", "", "", true)
	}
	// Explicit character and scene references are read, never inferred from names.
	referred := map[string]string{}
	for _, b := range d.Blocks {
		if b.SpeakerEntityID != "" {
			referred[b.SpeakerEntityID] = "character"
		}
	}
	for _, s := range d.Scenes {
		if s.LocationEntityID != "" {
			if kind, ok := referred[s.LocationEntityID]; ok && kind != "location" {
				return out, storySourceChanged("同一对象被绑定为不同类型")
			}
			referred[s.LocationEntityID] = "location"
		}
	}
	for _, subject := range d.SubjectReferences {
		if kind, ok := referred[subject.EntityID]; ok && kind != subject.Kind {
			return out, storySourceChanged("同一主体被关联为不同真实类型")
		}
		referred[subject.EntityID] = subject.Kind
	}
	refIDs := []string{}
	for id := range referred {
		refIDs = append(refIDs, id)
	}
	sort.Strings(refIDs)
	for _, id := range refIDs {
		r, e := entity(id)
		if e != nil {
			return out, storySourceLookupError(e, "人物或场景明确引用已不可读取")
		}
		if domain.String(r, "type") != referred[id] {
			return out, storySourceChanged("人物或场景明确引用已不可读取")
		}
		out.ReferencedEntities = append(out.ReferencedEntities, storySourceEntity(r))
	}
	order := map[string]int{}
	for i, b := range d.Blocks {
		order[b.ID] = i
	}
	active := 0
	shotIndex := map[string]int{}
	for _, requirement := range d.Requirements {
		if requirement.Disposition != "active" {
			continue
		}
		active++
		current := domain.ScriptAnchorCurrent(d, requirement.Anchor)
		if !current {
			issue("stale_script_anchor", "覆盖要求对应的原文已变化", "", requirement.ID, "", true)
		}
		mapped := false
		for _, link := range d.Links {
			if link.Deleted || link.RequirementID != requirement.ID {
				continue
			}
			r, e := entity(link.TargetEntityID)
			if e != nil && errorIsTransientStorySource(e) {
				return out, e
			}
			if e != nil || domain.String(r, "type") != "shot" {
				issue("unavailable_shot", "覆盖关联没有当前分支的有效镜头", link.TargetEntityID, requirement.ID, link.ID, true)
				continue
			}
			mapped = true
			index, ok := shotIndex[link.TargetEntityID]
			if !ok {
				index = len(out.OrderedShots)
				shotIndex[link.TargetEntityID] = index
				out.OrderedShots = append(out.OrderedShots, domain.StoryMethodShotSourceV1{Entity: storySourceEntity(r), Requirements: []domain.ScriptRequirement{}, Links: []domain.ScriptLink{}, LinkedTakes: []domain.StoryMethodLinkedTakeV1{}})
			}
			shot := &out.OrderedShots[index]
			exists := false
			for _, old := range shot.Requirements {
				exists = exists || old.ID == requirement.ID
			}
			if !exists {
				shot.Requirements = append(shot.Requirements, requirement)
			}
			shot.Links = append(shot.Links, link)
			// Include selected state even when the link uses a fixed Take: original
			// coverage confirmations explicitly pin both facts.
			selected, e := rows(ctx, tx, `SELECT to_jsonb(t) FROM takes t WHERE project_id=$1 AND branch_id=$2 AND entity_id=$3 AND selected ORDER BY id`, project, branch, link.TargetEntityID)
			if e != nil {
				return out, e
			}
			for _, t := range selected {
				takeRows[domain.String(t, "id")] = t
				reads.read("take", t)
			}
			// A dynamic link consumes the adopted Take's asset. A fixed link
			// consumes only its explicit Take, never another candidate's asset.
			// Preserve link.TakeID: resolving a dynamic source does not fix it.
			usedTakes := selected
			if link.TakeID != "" {
				t, e := filmRow(ctx, tx, "takes", link.TakeID, project, branch)
				if e != nil && errorIsTransientStorySource(e) {
					return out, e
				}
				if e != nil || domain.String(t, "entity_id") != link.TargetEntityID {
					issue("linked_take_unavailable", "关联的固定候选已不可核对", link.TargetEntityID, requirement.ID, link.ID, true)
					continue
				}
				usedTakes = []domain.Row{t}
			}
			for _, t := range usedTakes {
				takeID := domain.String(t, "id")
				a, cached := assetRows[domain.String(t, "asset_id")]
				var e error
				if !cached {
					a, e = filmRow(ctx, tx, "assets", domain.String(t, "asset_id"), project, branch)
				}
				if e != nil && errorIsTransientStorySource(e) {
					return out, e
				}
				if e != nil || !domain.ValidSHA256(domain.String(a, "sha256")) || domain.Number(a, "size") < 1 {
					issue("linked_asset_unavailable", "关联候选素材资料不完整", link.TargetEntityID, requirement.ID, link.ID, true)
					continue
				}
				takeRows[takeID] = t
				assetRows[domain.String(a, "id")] = a
				reads.read("take", t)
				reads.read("asset", a)
				duplicate := false
				for _, old := range shot.LinkedTakes {
					duplicate = duplicate || old.TakeID == takeID
				}
				if !duplicate {
					shot.LinkedTakes = append(shot.LinkedTakes, domain.StoryMethodLinkedTakeV1{TakeID: takeID, TakeRevision: int64(domain.Number(t, "revision")), EntityID: link.TargetEntityID, AssetID: domain.String(a, "id"), SHA256: domain.String(a, "sha256"), MIME: domain.String(a, "mime_type"), Size: int64(domain.Number(a, "size"))})
				}
			}
		}
		if !mapped {
			issue("unmapped_requirement", "当前剧情要求尚未建立明确镜头映射", "", requirement.ID, "", true)
		}
	}
	if active == 0 {
		issue("missing_coverage_requirements", "剧本尚未建立有效的剧情覆盖要求", "", "", "", true)
	}
	if len(out.OrderedShots) == 0 {
		issue("missing_shots", "原稿尚无可制作镜头，请先明确镜头与剧情映射", "", "", "", true)
	}
	if len(out.OrderedShots) > 36 {
		issue("too_many_shots", "本方法支持1至36个镜头，请明确拆分作品", "", "", "", true)
	}
	entities, takes, assets := []domain.Row{}, []domain.Row{}, []domain.Row{}
	for _, r := range entityRows {
		entities = append(entities, API(r))
	}
	for _, r := range takeRows {
		takes = append(takes, API(r))
	}
	for _, r := range assetRows {
		assets = append(assets, API(r))
	}
	for i := range out.OrderedShots {
		shot := &out.OrderedShots[i]
		sort.SliceStable(shot.Requirements, func(i, j int) bool {
			a, b := shot.Requirements[i].Anchor, shot.Requirements[j].Anchor
			if order[a.BlockID] == order[b.BlockID] {
				return a.Start < b.Start
			}
			return order[a.BlockID] < order[b.BlockID]
		})
		for _, link := range shot.Links {
			single := d
			single.Links = []domain.ScriptLink{link}
			confirmed := false
			for _, state := range domain.ScriptCoverageStates(single, entities, takes, assets) {
				if state.RequirementID == link.RequirementID && state.Review == "confirmed" {
					confirmed = true
				}
			}
			if !confirmed {
				shot.CoverageReviewRequired = true
				out.CoverageReviewRequired = true
				issue("coverage_review_required", "镜头仍需作者核对剧情覆盖与固定候选", shot.Entity.ID, link.RequirementID, link.ID, false)
			}
		}
	}
	sort.SliceStable(out.OrderedShots, func(i, j int) bool {
		a, b := out.OrderedShots[i].Requirements[0].Anchor, out.OrderedShots[j].Requirements[0].Anchor
		if order[a.BlockID] == order[b.BlockID] {
			return a.Start < b.Start
		}
		return order[a.BlockID] < order[b.BlockID]
	})
	for _, r := range reads.reads {
		out.ReadResources = append(out.ReadResources, r)
	}
	sort.Slice(out.ReadResources, func(i, j int) bool {
		a, b := out.ReadResources[i], out.ReadResources[j]
		return a.ResourceType+":"+a.ResourceID < b.ResourceType+":"+b.ResourceID
	})
	return out, nil
}

func (s *Store) PreviewStoryMethodSource(ctx context.Context, p Principal, project string, r domain.StoryMethodSourcePreviewRequestV1) (domain.StoryMethodSourcePreviewV1, error) {
	out := domain.StoryMethodSourcePreviewV1{SchemaVersion: 1, Kind: "story-method-source-preview", Scope: storySourceIdentity(p, project, r.BranchID), Request: r}
	if e := r.Validate(); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	out.Snapshot, e = ResolveStoryMethodSourceTx(ctx, tx, p, project, r.BranchID, r.Source)
	if e != nil {
		return out, e
	}
	out.SnapshotDigest, e = domain.StoryMethodSnapshotDigest(out.Snapshot)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

func validateStorySourceReceipt(v domain.StoryMethodSourceReceiptV1, canonical, hash string) error {
	if v.SchemaVersion != 1 || v.Kind != "story-method-source-receipt" || v.Request == nil || v.RecordedAt == nil || v.SourceID != v.Request.SourceID || v.CanonicalRequest != canonical || v.RequestHash != hash {
		return domain.E("story_method_receipt_unverifiable", "原来源记录无法完整核对")
	}
	c, h, e := domain.StoryMethodSourceCanonical(v.Scope, *v.Request)
	if e != nil || c != canonical || h != hash {
		return domain.E("story_method_receipt_unverifiable", "原请求身份或内容不一致")
	}
	if v.State == "accepted" {
		if v.Code != "STORY_METHOD_SOURCE_ACCEPTED" || v.Snapshot == nil || v.Snapshot.Identity != (domain.FilmIdentityV1{WorkspaceID: v.Scope.WorkspaceID, ProjectID: v.Scope.ProjectID, BranchID: v.Scope.BranchID}) || v.Snapshot.Source != v.Request.Source {
			return domain.E("story_method_receipt_unverifiable", "固定来源内容不完整")
		}
		digest, e := domain.StoryMethodSnapshotDigest(*v.Snapshot)
		if e != nil || digest != v.SnapshotDigest || digest != v.Request.ExpectedSnapshotDigest {
			return domain.E("story_method_receipt_unverifiable", "固定来源摘要不一致")
		}
	} else if v.State != "rejected" || (v.Code != "story_method_source_changed" && v.Code != "story_method_source_invalid") || v.Snapshot != nil || v.SnapshotDigest != "" || v.Message == "" {
		return domain.E("story_method_receipt_unverifiable", "来源拒绝记录无法核对")
	}
	return nil
}
func readStorySourceReceipt(ctx context.Context, tx pgx.Tx, id string) (domain.StoryMethodSourceReceiptV1, error) {
	var v domain.StoryMethodSourceReceiptV1
	var raw []byte
	var canonical, hash, workspace, project, branch, actor, state string
	var at time.Time
	e := tx.QueryRow(ctx, `SELECT receipt,canonical_request,request_hash,workspace_id::text,project_id::text,branch_id::text,actor_id::text,state,recorded_at FROM story_method_sources WHERE source_id=$1`, id).Scan(&raw, &canonical, &hash, &workspace, &project, &branch, &actor, &state, &at)
	if e != nil {
		return v, e
	}
	if json.Unmarshal(raw, &v) != nil {
		return v, domain.E("story_method_receipt_unverifiable", "来源记录结构已损坏")
	}
	if v.Scope != (domain.StoryMethodSourceScopeV1{WorkspaceID: workspace, ProjectID: project, BranchID: branch, ActorID: actor}) || v.SourceID != id || v.State != state || v.RecordedAt == nil || !v.RecordedAt.Equal(at) {
		return v, domain.E("story_method_receipt_unverifiable", "来源记录列与原凭据不一致")
	}
	return v, validateStorySourceReceipt(v, canonical, hash)
}
func (s *Store) CaptureStoryMethodSource(ctx context.Context, p Principal, project string, r domain.StoryMethodSourceCaptureRequestV1) (domain.StoryMethodSourceReceiptV1, error) {
	out := domain.StoryMethodSourceReceiptV1{SchemaVersion: 1, Kind: "story-method-source-receipt", Scope: storySourceIdentity(p, project, r.BranchID), SourceID: r.SourceID, Request: &r}
	canonical, hash, e := domain.StoryMethodSourceCanonical(out.Scope, r)
	if e != nil {
		return out, e
	}
	out.CanonicalRequest = canonical
	out.RequestHash = hash
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	var locked string
	e = tx.QueryRow(ctx, `SELECT id::text FROM projects WHERE id=$1 AND workspace_id=$2 FOR UPDATE`, project, p.WorkspaceID).Scan(&locked)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "项目不存在或无权访问")
	}
	if e != nil {
		return out, e
	}
	if e = storySourceAccess(ctx, tx, p, project, r.BranchID, true); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "story-method-source:"+r.SourceID); e != nil {
		return out, e
	}
	existing, e := readStorySourceReceipt(ctx, tx, r.SourceID)
	if e == nil {
		if existing.Scope != out.Scope {
			return out, domain.E("not_found", "来源身份不可读取")
		}
		if existing.CanonicalRequest != canonical || existing.RequestHash != hash {
			return out, domain.E("idempotency_conflict", "此来源记录身份已用于不同内容")
		}
		return existing, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	snapshot, e := ResolveStoryMethodSourceTx(ctx, tx, p, project, r.BranchID, r.Source)
	digest := ""
	if e == nil {
		digest, e = domain.StoryMethodSnapshotDigest(snapshot)
		if e == nil && digest != r.ExpectedSnapshotDigest {
			e = storySourceChanged("预览后的剧本或明确引用已变化，请保留原记录并重新核对")
		}
	}
	if e != nil {
		var de *domain.Error
		if !errors.As(e, &de) || (de.Code != "story_method_source_changed" && de.Code != "story_method_source_invalid") {
			return out, e
		}
		out.State = "rejected"
		out.Code = de.Code
		out.Message = de.Message
	} else {
		out.State = "accepted"
		out.Code = "STORY_METHOD_SOURCE_ACCEPTED"
		out.Message = "已固定本次采用的剧本来源；制作与覆盖检查仍按实际缺项推进"
		out.Snapshot = &snapshot
		out.SnapshotDigest = digest
	}
	at := time.Now().UTC().Truncate(time.Microsecond)
	out.RecordedAt = &at
	if e = validateStorySourceReceipt(out, canonical, hash); e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO story_method_sources(source_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,receipt,state,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, r.SourceID, p.WorkspaceID, project, r.BranchID, p.UserID, canonical, hash, marshalJSON(out), out.State, at)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (s *Store) StoryMethodSourceReceipt(ctx context.Context, p Principal, project, branch, id string) (domain.StoryMethodSourceReceiptV1, error) {
	empty := domain.StoryMethodSourceReceiptV1{SchemaVersion: 1, Kind: "story-method-source-receipt", State: "not_found", Scope: storySourceIdentity(p, project, branch), SourceID: id, Code: "STORY_METHOD_SOURCE_NOT_FOUND", Message: "当前已提交快照尚无此原请求记录；不表示请求一定未到达"}
	if !domain.ValidProjectRecipeID(id) {
		return empty, domain.E("story_method_source_invalid", "来源身份无效")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	if e = storySourceAccess(ctx, tx, p, project, branch, false); e != nil {
		return empty, e
	}
	v, e := readStorySourceReceipt(ctx, tx, id)
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, tx.Commit(ctx)
	}
	if e != nil {
		return empty, e
	}
	if v.Scope != empty.Scope {
		return empty, domain.E("not_found", "原请求身份不属于当前操作者或范围")
	}
	return v, tx.Commit(ctx)
}
func (s *Store) StoryMethodSourceProjection(ctx context.Context, p Principal, project, branch, id string) (domain.StoryMethodSourceProjectionV1, error) {
	var out domain.StoryMethodSourceProjectionV1
	if !domain.ValidProjectRecipeID(id) {
		return out, domain.E("story_method_source_invalid", "来源身份无效")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storySourceAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	v, e := readStorySourceReceipt(ctx, tx, id)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "尚无可读取的固定来源")
	}
	if e != nil {
		return out, e
	}
	identity := domain.FilmIdentityV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch}
	if v.Scope.WorkspaceID != p.WorkspaceID || v.Scope.ProjectID != project || v.Scope.BranchID != branch || v.State != "accepted" || v.Snapshot == nil {
		return out, domain.E("not_found", "尚无可读取的固定来源")
	}
	out = domain.StoryMethodSourceProjectionV1{SchemaVersion: 1, Kind: "story-method-source-projection", SourceID: id, Identity: identity, Snapshot: *v.Snapshot, SnapshotDigest: v.SnapshotDigest, RecordedAt: *v.RecordedAt}
	return out, tx.Commit(ctx)
}
