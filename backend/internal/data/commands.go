package data

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

var tableNames = map[string]string{"projectLifecycleEvent": "project_lifecycle_events", "paperEdit": "paper_edits", "scriptDocument": "script_documents", "deliveryDraft": "delivery_drafts", "deliveryRevision": "delivery_revisions", "deliveryPackage": "delivery_packages", "transcriptionJob": "transcription_jobs", "transcript": "transcripts", "project": "projects", "entity": "creative_entities", "boardItem": "board_items", "relation": "relations", "brief": "briefs", "briefRevision": "brief_revisions", "requirementChange": "requirement_changes", "referenceBinding": "reference_bindings", "take": "takes", "clip": "clips", "clipReplacement": "clip_replacement_plans", "caption": "captions", "constraint": "constraints", "comment": "review_comments", "checkpoint": "checkpoints", "review": "review_rounds", "reviewDecision": "review_decisions", "reviewRequirement": "reviewer_requirements", "asset": "assets", "track": "tracks", "branch": "branches", "board": "boards", "timeline": "timelines"}

type commandTx struct {
	mediaCandidateVerifier    func(context.Context, domain.Row) error
	teamReviewWrite           bool
	emotionDesignWrite        bool
	emotionChangesAuthorized  bool
	emotionProvenanceImport   bool
	interviewAdoption         *interviewAdoptionBridge
	comicBranchClone          bool
	comicDependencies         []domain.ComicDependencyV1
	referenceVideoSound       *referenceVideoSoundBridge
	referenceVideoAdoption    *referenceVideoAdoptionBridge
	storySubjectAllowed       bool
	characterPackageReference *domain.ReferenceSpec
	ctx                       context.Context
	tx                        pgx.Tx
	p                         Principal
	c                         domain.Command
	project                   domain.Row
	changes                   []domain.Change
	revisions                 map[string]int64
	undo                      bool
	film                      *filmExecution
}

func (s *Store) Execute(ctx context.Context, p Principal, c domain.Command) (result domain.Result, returned error) {
	profile, e := narrationAudioPublicationBridge(ctx)
	if e != nil {
		return result, e
	}
	return s.execute(ctx, p, c, profile)
}

func (s *Store) execute(ctx context.Context, p Principal, c domain.Command, profile domainCommandBridge) (result domain.Result, returned error) {
	if c.Type == "drama.director.shots.apply" {
		if _, ok := profile.(*dramaDirectorBridge); !ok {
			return result, domain.E("drama_director_adoption_required", "导演分镜只可从原候选明确采用入口提交")
		}
	}
	if e := c.Validate(); e != nil {
		return result, e
	}
	if p.WorkspaceID != c.WorkspaceID || c.Actor.ID != p.UserID || c.Actor.Kind != "user" {
		return result, domain.E("actor_mismatch", "命令主体必须与已验证身份一致")
	}
	reviewOnly := c.Type == "review.decide" || c.Type == "comment.create"
	if (!editRole(p.Role) && !(p.Role == "reviewer" && reviewOnly)) || p.TokenScope == "read" {
		return result, domain.E("forbidden", "此身份没有修改权限")
	}
	if e := s.CheckProject(ctx, p, c.ProjectID); e != nil {
		return result, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return result, e
	}
	defer tx.Rollback(ctx)
	if e = lockNovelEpisodeParent(ctx, tx, p, c); e != nil {
		return result, e
	}
	// This opt-in bridge obtains the original parent lock before the project.
	// The public Execute entry cannot construct it or borrow a reserved ID.
	if profile != nil {
		if e = profile.lockParent(ctx, tx, p, c); e != nil {
			return result, e
		}
	}
	var projectBytes []byte
	e = tx.QueryRow(ctx, `SELECT to_jsonb(p) FROM projects p WHERE id=$1 AND workspace_id=$2 FOR UPDATE`, c.ProjectID, p.WorkspaceID).Scan(&projectBytes)
	if e != nil {
		return result, e
	}
	project := domain.Row{}
	json.Unmarshal(projectBytes, &project)
	branch, e := branchRow(ctx, tx, c.ProjectID, c.BranchID)
	if e != nil {
		return result, e
	}
	project = branchContext(project, branch)
	// Recheck current membership after acquiring the aggregate lock, including revoked users.
	var role string
	e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE user_id=$1 AND workspace_id=$2 AND disabled_at IS NULL FOR SHARE`, p.UserID, p.WorkspaceID).Scan(&role)
	if e != nil || (!editRole(role) && !(role == "reviewer" && reviewOnly)) {
		return result, domain.E("forbidden", "成员权限已撤销或只读")
	}
	// Serialize the command identity across success and permanent text rejection, including other command types.
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, canonicalCommandLockID(c.CommandID)); e != nil {
		return result, e
	}
	if profile == nil {
		if e = rejectReservedDomainCommand(ctx, tx, c.CommandID); e != nil {
			return result, e
		}
	}
	// This optional profile guard runs under the ordinary project/command locks,
	// before generic replay. It prevents a different endpoint's command with the
	// same UUID being misreported as an atomic setter application.
	if guard, ok := profile.(interface {
		guardReplay(context.Context, pgx.Tx, Principal, domain.Command) error
	}); ok {
		if e = guard.guardReplay(ctx, tx, p, c); e != nil {
			return result, e
		}
	}
	semantic := c
	if c.Type == domain.MediaCandidateReviewSaveCommand {
		semantic.Payload, e = domain.CanonicalMediaCandidateReviewPayload(c.Payload)
		if e != nil {
			return result, e
		}
	}
	if c.Type == domain.StorySeriesSaveCommand {
		semantic.Payload, e = domain.CanonicalStorySeriesPayload(c.Payload)
		if e != nil {
			return result, e
		}
	}
	if isNovelEpisodeCommand(c.Type) {
		semantic.Payload, e = domain.DecodeNovelEpisodeCommand(c.Type, c.Payload)
		if e != nil {
			return result, e
		}
	}
	if c.Type == "take.reuse" {
		semantic.Payload, e = canonicalTakeReusePayload(c.Payload)
		if e != nil {
			return result, e
		}
	}
	if c.Type == domain.EmotionDesignSave {
		in, err := domain.DecodeEmotionDesignSave(c.Payload)
		if err != nil {
			return result, err
		}
		semantic.Payload, _ = json.Marshal(in)
	}
	if c.Type == domain.EmotionDesignReviewCommand {
		in, err := domain.DecodeEmotionDesignReview(c.Payload)
		if err != nil {
			return result, err
		}
		semantic.Payload, _ = json.Marshal(in)
	}
	if c.Type == domain.GraphicClipApplyCommandV1 {
		for _, id := range []string{c.CommandID, c.WorkspaceID, c.ProjectID, c.BranchID, c.Actor.ID} {
			if !domain.ValidProjectRecipeID(id) {
				return result, domain.E("invalid_argument", "包装命令需要规范 UUID 身份")
			}
		}
		in, err := domain.DecodeGraphicClipApplyV1(c.Payload)
		if err != nil {
			return result, err
		}
		semantic.Payload, e = json.Marshal(in)
		if e != nil {
			return result, e
		}
	}
	if c.Type == domain.ComicCommand {
		semantic.Payload, e = domain.CanonicalComicPayload(c.Payload)
		if e != nil {
			return result, e
		}
	}
	if c.Type == domain.LongVideoCommand {
		semantic.Payload, e = domain.CanonicalLongVideoPayload(c.Payload)
		if e != nil {
			return result, e
		}
	}
	semantic.EditLeases = nil // Authentication/fencing proofs can renew without changing command intent.
	if c.Type == domain.FilmStepApply {
		semantic.Payload, e = domain.CanonicalFilmStepPayload(c.Payload)
		if e != nil {
			return result, e
		}
	}
	if isStoryOutlineCommand(c.Type) {
		for _, id := range []string{c.CommandID, c.ProjectID, c.BranchID, c.WorkspaceID, c.Actor.ID} {
			if !domain.ValidProjectRecipeID(id) {
				return result, domain.E("invalid_argument", "起稿命令身份必须为规范 UUID")
			}
		}
		semantic.Payload, e = domain.CanonicalStoryOutlinePayload(c.Type, c.Payload)
		if e != nil {
			return result, e
		}
	}
	if isPaperExistingCommand(c.Type) {
		for _, id := range []string{c.CommandID, c.ProjectID, c.BranchID, c.WorkspaceID, c.Actor.ID} {
			if !domain.ValidProjectRecipeID(id) {
				return result, domain.E("invalid_argument", "纸剪命令身份必须为规范 UUID")
			}
		}
		semantic.Payload, e = domain.CanonicalPaperExistingPayload(c.Type, c.Payload)
		if e != nil {
			return result, e
		}
	}
	if c.Type == domain.ProjectRecipeCommand {
		for _, id := range []string{c.CommandID, c.ProjectID, c.BranchID, c.WorkspaceID, c.Actor.ID} {
			if !domain.ValidProjectRecipeID(id) {
				return result, domain.E("invalid_argument", "配方命令身份必须为规范 UUID")
			}
		}
		semantic.Payload, e = domain.CanonicalProjectRecipePayload(c.Payload)
		if e != nil {
			return result, e
		}
	}
	if isTextRevisionCommand(c.Type) {
		// New text payloads have strict typed semantics; JSON object key order must
		// not change an original command's idempotency identity. Old types stay unchanged.
		if c.Type == "content.revision.apply" {
			plan, err := domain.DecodeTextRevisionApplyPayload(c.Payload)
			if err != nil {
				return result, err
			}
			semantic.Payload, _ = json.Marshal(struct {
				Plan domain.TextRevisionPlanV1 `json:"plan"`
			}{plan})
		} else {
			payload, err := domain.DecodeTextRevisionUndoPayload(c.Payload)
			if err != nil {
				return result, err
			}
			semantic.Payload, _ = json.Marshal(payload)
		}
	}
	canonical, _ := json.Marshal(semantic)
	fingerprint := Hash(string(canonical))
	var previousHash string
	var previous []byte
	e = tx.QueryRow(ctx, `SELECT request_hash,result FROM commands WHERE id=$1`, c.CommandID).Scan(&previousHash, &previous)
	if e == nil {
		if fingerprint != previousHash {
			return result, domain.E("idempotency_conflict", "同一 commandId 不能用于不同内容")
		}
		json.Unmarshal(previous, &result)
		result.Replayed = true
		if completed, err := finishRenderPublication(ctx, tx, p, c); err != nil {
			return result, err
		} else if completed {
			if err = tx.Commit(ctx); err != nil {
				return result, err
			}
		}
		return result, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return result, e
	}
	referenceRejectReady := false
	if bridge, ok := profile.(interface {
		reject(context.Context, pgx.Tx, Principal, domain.Command, error) error
	}); ok {
		if _, e = tx.Exec(ctx, "SAVEPOINT reference_video_command"); e != nil {
			return result, e
		}
		referenceRejectReady = true
		defer func() {
			permanent := permanentReferenceAdoptionError(returned)
			if custom, ok := profile.(interface{ permanent(error) bool }); ok {
				permanent = custom.permanent(returned)
			}
			if referenceRejectReady && permanent {
				returned = bridge.reject(ctx, tx, p, c, returned)
				result = domain.Result{}
			}
		}()
	}
	if profile != nil {
		if e = profile.before(ctx, tx, p, c, project); e != nil {
			return result, e
		}
	}
	if e = priorTextRevisionRejection(ctx, tx, c, fingerprint); e != nil {
		return result, e
	}
	if c.Type == domain.FilmStepApply {
		if _, e = tx.Exec(ctx, "SAVEPOINT text_revision_attempt"); e != nil {
			return result, e
		}
		defer func() {
			if _, inspection := ctx.Value(leaseInspectionKey{}).(*leaseInspection); !inspection && permanentFilmError(returned) {
				returned = recordTextRevisionRejection(ctx, tx, semantic, fingerprint, returned)
				result = domain.Result{}
			}
		}()
	}
	if isStoryOutlineCommand(c.Type) {
		if _, e = tx.Exec(ctx, "SAVEPOINT text_revision_attempt"); e != nil {
			return result, e
		}
		defer func() {
			if _, inspection := ctx.Value(leaseInspectionKey{}).(*leaseInspection); !inspection && permanentStoryOutlineError(returned) {
				returned = recordTextRevisionRejection(ctx, tx, semantic, fingerprint, returned)
				result = domain.Result{}
			}
		}()
	}
	if isPaperExistingCommand(c.Type) {
		if _, e = tx.Exec(ctx, "SAVEPOINT text_revision_attempt"); e != nil {
			return result, e
		}
		defer func() {
			if _, inspection := ctx.Value(leaseInspectionKey{}).(*leaseInspection); !inspection && permanentPaperExistingError(returned) {
				returned = recordTextRevisionRejection(ctx, tx, semantic, fingerprint, returned)
				result = domain.Result{}
			}
		}()
	}
	if c.Type == domain.ProjectRecipeCommand {
		if _, e = tx.Exec(ctx, "SAVEPOINT text_revision_attempt"); e != nil {
			return result, e
		}
		defer func() {
			if _, inspection := ctx.Value(leaseInspectionKey{}).(*leaseInspection); !inspection && permanentProjectRecipeError(returned) {
				returned = recordTextRevisionRejection(ctx, tx, semantic, fingerprint, returned)
				result = domain.Result{}
			}
		}()
	}
	if domain.String(project, "status") == "archived" && c.Type != "project.archive" {
		return result, domain.E("project_archived", "项目已归档，恢复项目后才能继续编辑")
	}
	if isTextRevisionCommand(c.Type) {
		if _, e = tx.Exec(ctx, "SAVEPOINT text_revision_attempt"); e != nil {
			return result, e
		}
		defer func() {
			if _, inspection := ctx.Value(leaseInspectionKey{}).(*leaseInspection); !inspection && permanentTextRevisionError(returned) {
				returned = recordTextRevisionRejection(ctx, tx, semantic, fingerprint, returned)
				result = domain.Result{}
			}
		}()
	}
	completeReceipt, e := completeCommandCovered(ctx, tx, c)
	if e != nil {
		return result, e
	}
	propReceipt, e := propReceiptEligible(ctx, tx, c)
	if e != nil {
		return result, e
	}
	completeReceipt = completeReceipt || propReceipt
	// Only the explicit product entity-create path adds complete recovery.
	completeReceipt = completeReceipt || productCreateReceiptEntity(c) != ""
	completeRejectReady := completeReceipt
	if _, ok := profile.(*longVideoAdoptionBridge); ok {
		completeRejectReady = false
	}
	if _, comic := profile.(*comicAdoptionBridge); comic {
		completeRejectReady = false
	}
	if completeReceipt {
		if _, e = tx.Exec(ctx, "SAVEPOINT text_revision_attempt"); e != nil {
			return result, e
		}
		defer func() {
			if _, inspection := ctx.Value(leaseInspectionKey{}).(*leaseInspection); !inspection && completeRejectReady && permanentCompleteCommandRejection(c, returned) {
				returned = recordTextRevisionRejection(ctx, tx, semantic, fingerprint, returned)
				result = domain.Result{}
			}
		}()
	}
	x := &commandTx{ctx: ctx, tx: tx, p: p, c: c, project: project, changes: []domain.Change{}, revisions: map[string]int64{}, mediaCandidateVerifier: s.MediaCandidateVerifier}
	if propReceipt {
		if e = x.propReceiptSources(); e != nil {
			return result, e
		}
	}
	if profile != nil {
		profile.prepare(x)
	}
	if director, ok := profile.(*dramaDirectorBridge); ok {
		e = director.apply(x)
	} else {
		e = x.apply()
	}
	if e != nil {
		return result, e
	}
	if e = x.guardEmotionChanges(); e != nil {
		return result, e
	}
	if c.Type != domain.FilmStepApply {
		if e = x.guardPictureMotionChanges(); e != nil {
			return result, e
		}
		if _, e = finishRenderPublication(ctx, tx, p, c); e != nil {
			return result, e
		}
		if e = x.guardEntityDetails(); e != nil {
			return result, e
		}
		if e = x.guardScriptProjection(); e != nil {
			return result, e
		}
		if e = x.checkBriefFieldConstraints(); e != nil {
			return result, e
		}
		if e = x.captureBriefRevisions(); e != nil {
			return result, e
		}
		if e = x.captureScriptRevisions(); e != nil {
			return result, e
		}
		if e = x.captureSpeechRevisions(); e != nil {
			return result, e
		}
		if e = x.captureTranscriptRevisions(); e != nil {
			return result, e
		}
		if e = x.invalidateMovedUsageCaptions(); e != nil {
			return result, e
		}
		if e = x.resolveGraphicAnchorChanges(); e != nil {
			return result, e
		}
		if e = x.guardBrandLayers(); e != nil {
			return result, e
		}
		if e = x.guardCaptionStyles(); e != nil {
			return result, e
		}
		if e = x.guardCollections(); e != nil {
			return result, e
		}
	}
	if e = x.guardComicGraph(); e != nil {
		return result, e
	}
	if len(x.changes) == 0 {
		return result, domain.E("no_change", "命令没有产生可提交的修改")
	}
	if hasChangeSetPayload(c.Payload) {
		if e = x.verifyChangeSetProtection(); e != nil {
			return result, e
		}
	}
	if profile != nil {
		if e = profile.verifyChanges(x); e != nil {
			return result, e
		}
	}
	if c.Type == domain.ComicCommand {
		if e = x.finishComicPlan(); e != nil {
			return result, e
		}
	}
	// Renewable credential failures must never claim the semantic request was permanently rejected.
	completeRejectReady = false
	referenceRejectReady = false
	required, e := x.requiredEditLeases()
	if e != nil {
		return result, e
	}
	if inspection, ok := ctx.Value(leaseInspectionKey{}).(*leaseInspection); ok {
		inspection.Required = required
		return result, nil // Deferred rollback also discards trial revisions, undo markers and branch rows.
	}
	if e = x.checkEditLeases(required); e != nil {
		return result, e
	}
	rev := int64(domain.Number(project, "revision")) + 1
	_, e = tx.Exec(ctx, `UPDATE projects SET revision=$2,updated_at=now() WHERE id=$1`, c.ProjectID, rev)
	if e != nil {
		return result, e
	}
	branchHead := int64(domain.Number(branch, "revision")) + 1
	if _, e = tx.Exec(ctx, `UPDATE branches SET revision=$2 WHERE id=$1`, c.BranchID, branchHead); e != nil {
		return result, e
	}
	x.revisions[c.BranchID] = branchHead
	result = domain.Result{BranchID: c.BranchID, BranchHeadRevision: branchHead, CommandID: c.CommandID, ProjectRevision: rev, Changes: x.changes, Revisions: x.revisions}
	changes, _ := json.Marshal(x.changes)
	ev, _ := json.Marshal(domain.Row{"commandId": c.CommandID, "type": c.Type, "projectRevision": rev, "branchId": c.BranchID, "branchHeadRevision": branchHead, "changes": x.changes})
	e = tx.QueryRow(ctx, `INSERT INTO domain_events(id,workspace_id,project_id,command_id,type,payload) VALUES($1,$2,$3,$4,$5,$6) RETURNING seq`, domain.ID(), p.WorkspaceID, c.ProjectID, c.CommandID, c.Type, ev).Scan(&result.EventID)
	if e != nil {
		return result, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO outbox(event_seq) VALUES($1)`, result.EventID)
	if e != nil {
		return result, e
	}
	rb, _ := json.Marshal(result)
	var semanticRequest []byte
	if isTextRevisionCommand(c.Type) || c.Type == domain.ProjectRecipeCommand || isPaperExistingCommand(c.Type) || isStoryOutlineCommand(c.Type) || c.Type == domain.FilmStepApply || c.Type == domain.StorySeriesSaveCommand || c.Type == domain.MediaCandidateReviewSaveCommand {
		semanticRequest = canonical
	}
	_, e = tx.Exec(ctx, `INSERT INTO commands(id,workspace_id,project_id,branch_id,actor_id,type,request_hash,payload,result,changes,correlation_id,semantic_request) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, c.CommandID, p.WorkspaceID, c.ProjectID, c.BranchID, p.UserID, c.Type, fingerprint, c.Payload, rb, changes, c.CorrelationID, semanticRequest)
	if e != nil {
		return result, e
	}
	if completeReceipt {
		if _, e = tx.Exec(ctx, `UPDATE commands SET command_request_json=$2,prop_receipt=$3 WHERE id=$1`, c.CommandID, string(canonical), propReceipt); e != nil {
			return result, e
		}
	}
	if e = saveDeliveryCommandRequest(ctx, tx, c, canonical); e != nil {
		return result, e
	}
	if profile != nil {
		if e = profile.finish(ctx, tx, p, c, canonical, result); e != nil {
			return result, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return result, e
	}
	return result, nil
}
func payload(c domain.Command, allowed ...string) (domain.Row, error) {
	d := json.NewDecoder(bytes.NewReader(c.Payload))
	d.UseNumber()
	var r domain.Row
	if e := d.Decode(&r); e != nil || r == nil {
		return nil, domain.E("invalid_argument", "payload 必须是对象")
	}
	a := map[string]bool{}
	for _, k := range allowed {
		a[k] = true
	}
	for k := range r {
		if !a[k] {
			return nil, domain.E("invalid_argument", "未知 payload 字段 "+k)
		}
	}
	b, _ := json.Marshal(r)
	json.Unmarshal(b, &r)
	return r, nil
}
func (x *commandTx) scoped(entity string) error {
	if entity == "" {
		return nil
	}
	if x.film != nil && x.film.collect {
		if !containsFilmID(x.c.Scope.EntityIDs, entity) {
			x.c.Scope.EntityIDs = append(x.c.Scope.EntityIDs, entity)
		}
		return nil
	}
	for _, id := range x.c.Scope.EntityIDs {
		if id == entity {
			return nil
		}
	}
	return domain.E("scope_mismatch", "修改对象不在冻结的 scope.entityIds 中")
}
func (x *commandTx) load(kind, id string, expected bool) (domain.Row, error) {
	table, ok := tableNames[kind]
	if !ok {
		return nil, domain.E("invalid_argument", "未知资源类型")
	}
	if !domain.ValidID(id) {
		return nil, domain.E("invalid_argument", "资源 ID 必须为 UUID")
	}
	r, e := one(x.ctx, x.tx, table, id, x.c.ProjectID, true)
	if e != nil {
		return nil, e
	}
	if b := domain.String(r, "branch_id"); kind != "project" && b != "" && b != x.c.BranchID {
		return nil, domain.E("scope_mismatch", "资源不在命令分支")
	}
	if x.film != nil && x.film.collect {
		x.film.read(kind, r)
		if _, ok := x.c.ExpectedRevisions[id]; !ok {
			if _, has := r["revision"]; has {
				x.c.ExpectedRevisions[id] = int64(domain.Number(r, "revision"))
			}
		}
		return r, nil
	}
	if expected && !x.undo {
		base, ok := x.c.ExpectedRevisions[id]
		current := int64(domain.Number(r, "revision"))
		if !ok {
			return nil, domain.E("revision_required", "已有资源必须提供 expectedRevisions")
		}
		if base != current {
			return nil, &domain.Error{Code: "revision_conflict", Message: "作品已被修改，请查看最新版本后重试", CurrentRevision: current, Details: domain.Row{"resourceId": id, "current": API(r), "expectedRevision": base}}
		}
	}
	return r, nil
}
func (x *commandTx) insert(kind string, r domain.Row) error {
	if e := x.guardEmotionWrite(kind, nil, r); e != nil {
		return e
	}
	if kind == "entity" {
		if p, ok := r["properties"]; ok {
			if cp, has, err := domain.ComicPropertiesFrom(p); has {
				if err != nil {
					return err
				}
				if x.comicBranchClone {
					if e := cp.Validate(domain.String(r, "type")); e != nil {
						return e
					}
					r["properties"] = cp.Row()
				} else {
					v, e := domain.NormalizeComicProperties(domain.String(r, "type"), nil, p)
					if e != nil {
						return e
					}
					r["properties"] = v
				}
			}
		}
	}

	if x.film != nil {
		x.film.deterministicInsert(x.c.CommandID, kind, r)
		if _, ok := x.c.ExpectedRevisions[domain.String(r, "id")]; !ok {
			x.c.ExpectedRevisions[domain.String(r, "id")] = 0
		}
	}
	if domain.String(r, "id") == "" {
		r["id"] = domain.ID()
	}
	r["workspace_id"] = x.p.WorkspaceID
	r["project_id"] = x.c.ProjectID
	if kind != "asset" && kind != "assetMetadata" && kind != "assetUseRecord" {
		r["branch_id"] = x.c.BranchID
	}
	table := tableNames[kind]
	keys := []string{}
	for k := range r {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	cols := []string{}
	marks := []string{}
	args := []any{}
	for i, k := range keys {
		cols = append(cols, pgx.Identifier{k}.Sanitize())
		marks = append(marks, fmt.Sprintf("$%d", i+1))
		args = append(args, sqlValue(r[k]))
	}
	var b []byte
	e := x.tx.QueryRow(x.ctx, "INSERT INTO "+table+" ("+strings.Join(cols, ",")+") VALUES ("+strings.Join(marks, ",")+") RETURNING to_jsonb("+table+")", args...).Scan(&b)
	if e != nil {
		return e
	}
	after := domain.Row{}
	json.Unmarshal(b, &after)
	if e = x.record(kind, nil, after, keys); e != nil {
		return e
	}
	if kind == "asset" && x.c.Type != "project.import" {
		return x.insert("assetMetadata", domain.Row{"asset_id": after["id"], "display_name": after["name"]})
	}
	return nil
}
func sqlValue(v any) any {
	switch v.(type) {
	case map[string]any, domain.Row, []any:
		b, _ := json.Marshal(v)
		return b
	}
	return v
}
func (x *commandTx) update(kind string, before, patch domain.Row) error {
	if kind == "entity" || kind == "relation" || kind == "boardItem" {
		afterEmotion := domain.DecodeRow(before)
		for k, v := range patch {
			afterEmotion[k] = v
		}
		if e := x.guardEmotionWrite(kind, before, afterEmotion); e != nil {
			return e
		}
	}
	if kind == "entity" {
		if p, ok := patch["properties"]; ok {
			_, old, _ := domain.ComicPropertiesFrom(before["properties"])
			_, next, _ := domain.ComicPropertiesFrom(p)
			if old || next {
				v, e := domain.NormalizeComicProperties(domain.String(before, "type"), before["properties"], p)
				if e != nil {
					return e
				}
				patch["properties"] = map[string]any(v)
			}
		}
	}

	if len(patch) == 0 {
		return domain.E("invalid_argument", "没有可更新字段")
	}
	if kind == "entity" {
		rr, e := rows(x.ctx, x.tx, `SELECT to_jsonb(c) FROM constraints c WHERE entity_id=$1 AND enabled`, before["id"])
		if e != nil {
			return e
		}
		for _, c := range rr {
			field := domain.String(c, "field")
			if _, ok := patch[snake(field)]; ok && !reflect.DeepEqual(patch[snake(field)], before[snake(field)]) {
				return domain.E("constraint_violation", "字段已锁定："+field+"。"+domain.String(c, "reason"))
			}
		}
	}
	fields := []string{}
	for k, v := range patch {
		if !reflect.DeepEqual(v, before[k]) {
			fields = append(fields, k)
		}
	}
	if len(fields) == 0 {
		return nil
	}
	sort.Strings(fields)
	sets := []string{}
	args := []any{}
	for i, k := range fields {
		sets = append(sets, pgx.Identifier{k}.Sanitize()+fmt.Sprintf("=$%d", i+1))
		args = append(args, sqlValue(patch[k]))
	}
	sets = append(sets, "revision=revision+1")
	if kind == "entity" {
		if _, ok := patch["updated_at"]; !ok {
			sets = append(sets, "updated_at=now()")
		}
	}
	args = append(args, before["id"], x.c.ProjectID)
	var b []byte
	table := tableNames[kind]
	scopeColumn := "project_id"
	if kind == "project" {
		scopeColumn = "id"
	}
	e := x.tx.QueryRow(x.ctx, "UPDATE "+table+" SET "+strings.Join(sets, ",")+fmt.Sprintf(" WHERE id=$%d AND %s=$%d RETURNING to_jsonb(%s)", len(args)-1, scopeColumn, len(args), table), args...).Scan(&b)
	if e != nil {
		return e
	}
	after := domain.Row{}
	json.Unmarshal(b, &after)
	return x.record(kind, before, after, fields)
}
func (x *commandTx) remove(kind string, before domain.Row) error {
	if e := x.guardEmotionWrite(kind, before, nil); e != nil {
		return e
	}
	_, e := x.tx.Exec(x.ctx, "DELETE FROM "+tableNames[kind]+" WHERE id=$1 AND project_id=$2", before["id"], x.c.ProjectID)
	if e != nil {
		return e
	}
	return x.record(kind, before, nil, []string{"*"})
}
func (x *commandTx) record(kind string, before, after domain.Row, fields []string) error {
	if x.film != nil && x.film.collect && before != nil {
		x.film.read(kind, before)
		id := domain.String(before, "id")
		if _, ok := x.c.ExpectedRevisions[id]; !ok {
			x.c.ExpectedRevisions[id] = int64(domain.Number(before, "revision"))
		}
	}
	r := after
	if r == nil {
		r = before
	}
	id := domain.String(r, "id")
	if _, ok := branchResourceTables[kind]; ok && after != nil {
		if _, e := x.tx.Exec(x.ctx, `INSERT INTO branch_identities(branch_id,project_id,resource_type,logical_id,resource_id) VALUES($1,$2,$3,$4,$4) ON CONFLICT(resource_id) DO NOTHING`, r["branch_id"], x.c.ProjectID, kind, id); e != nil {
			return e
		}
	}
	rev := int64(domain.Number(r, "revision"))
	if after == nil {
		rev++
	}
	x.revisions[id] = rev
	x.changes = append(x.changes, domain.Change{ResourceType: kind, ResourceID: id, Before: before, After: after, Fields: fields})
	b, _ := json.Marshal(after)
	_, e := x.tx.Exec(x.ctx, `INSERT INTO entity_revisions(id,workspace_id,project_id,resource_id,resource_type,revision,command_id,snapshot) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, domain.ID(), x.p.WorkspaceID, x.c.ProjectID, id, kind, rev, x.c.CommandID, b)
	if e == nil && kind == "creativeCollection" {
		e = x.recordAssetCollectionWrites(before, after)
	}
	return e
}
func (x *commandTx) apply() error {
	if x.c.Type == domain.NovelEpisodeLinkCommand {
		return x.linkNovelEpisode()
	}
	if x.c.Type == domain.NovelEpisodePropReuseCommand {
		return x.reuseNovelEpisodeProp()
	}
	if x.c.Type == domain.EmotionDesignSave {
		return x.saveEmotionDesign()
	}
	if x.c.Type == domain.EmotionDesignReviewCommand {
		return x.reviewEmotionDesign()
	}
	if x.c.Type == domain.GraphicClipApplyCommandV1 {
		return x.applyGraphicClip()
	}
	if x.c.Type == domain.LongVideoCommand {
		return x.applyLongVideoProgram()
	}
	if x.c.Type == domain.ReferenceVideoSoundCommand {
		if x.referenceVideoSound == nil {
			return domain.E("forbidden", "声音操作仅允许已核对的原分析入口")
		}
		return x.applyReferenceVideoSound()
	}
	if x.c.Type == domain.ReferenceVideoAdoptCommand || x.c.Type == domain.ReferenceVideoUndoCommand {
		if x.referenceVideoAdoption == nil {
			return domain.E("forbidden", "参考视频采用只能经专用完整预览入口")
		}
		return x.applyReferenceVideoAdoption()
	}
	if x.c.Type == "assetUse.save" {
		return x.saveAssetUse()
	}
	if x.c.Type == "delivery.useDecision" {
		return x.recordDeliveryUseDecision()
	}
	if x.c.Type == "delivery.revokeUseDecision" {
		return x.revokeDeliveryUseDecision()
	}
	switch x.c.Type {
	case domain.CreativeToolPrepare:
		return x.prepareCreativeTool()
	case domain.InterviewProgramCommandV1:
		return x.applyInterviewProgram()
	case domain.ComicCommand:
		return x.applyComic()
	case domain.FilmStepApply:
		return x.applyFilmStep()
	case domain.StoryOutlineApply:
		return x.applyStoryOutline()
	case domain.StoryOutlineUndo:
		return x.undoStoryOutline()
	case domain.ProjectRecipeCommand:
		return x.instantiateProjectRecipe()
	case domain.PaperExistingApply:
		return x.applyPaperExisting()
	case domain.PaperExistingUndo:
		return x.undoPaperExisting()
	case "content.revision.apply":
		return x.applyTextRevision()
	case "content.revision.undo":
		return x.undoTextRevision()
	case "assetMetadata.organize":
		return x.organizeAssets()
	case "assetMetadata.undo":
		return x.undoAssetOrganization()
	case "entityDetails.save":
		return x.saveEntityDetails()
	case "entityDetails.confirm":
		return x.decideEntityDetails(false)
	case "entityDetails.withdraw":
		return x.decideEntityDetails(true)
	case "entityDetails.bindings.apply":
		return x.applyEntityDetailBindings()
	case "brandKit.create":
		return x.saveBrandKit(true)
	case "brandKit.save":
		return x.saveBrandKit(false)
	case "brandKit.publish":
		return x.publishBrandKit()
	case "brandKit.archive":
		return x.archiveBrandKit()
	case "brandKit.pin":
		return x.pinBrandKit()
	case "brandKit.place":
		return x.placeBrandLogo()
	case "pronunciation.entry.save":
		return x.savePronunciationEntry()
	case "pronunciation.entry.withdraw":
		return x.withdrawPronunciationEntry()
	case "pronunciation.confirm":
		return x.confirmPronunciation()
	case "speech.initialize":
		return x.initializeSpeech()
	case "speech.voice.create":
		return x.createSpeechVoice()
	case "speech.save":
		return x.saveSpeech()
	case "speech.lock":
		return x.lockSpeechSegment()
	case "speech.adopt":
		return x.adoptSpeechSegment()
	case "paperEdit.save":
		return x.savePaperEdit()
	case "paperEdit.apply":
		return x.applyPaperEdit()
	case "script.initialize":
		return x.initializeScript()
	case "script.import":
		return x.importScriptFile()
	case "script.save":
		return x.saveScript()
	case "script.story-state.save":
		return x.saveStoryState()
	case domain.StorySeriesSaveCommand:
		return x.saveStorySeries()
	case domain.MediaCandidateReviewSaveCommand:
		return x.saveMediaCandidateReview()
	case "coverage.requirement.upsert":
		return x.upsertScriptRequirement()
	case "coverage.link.upsert":
		return x.linkScript()
	case "coverage.confirm":
		return x.confirmScriptCoverage()
	case "script.shots.propose":
		return x.proposeScriptShot()
	case "script.shots.apply":
		return x.applyScriptShot()
	case "delivery.saveDraft":
		return x.saveDeliveryDraft()
	case "delivery.freeze":
		return x.freezeDelivery()
	case "delivery.seal":
		return x.sealDelivery()
	case "transcript.start":
		return x.startTranscription()
	case "transcript.correct":
		return x.correctTranscript()
	case "transcript.speakers":
		return x.correctTranscriptSpeakers()
	case "transcript.applyCaptions":
		return x.applyTranscriptCaptions()
	case "branch.create":
		return x.createBranch()
	case "branch.merge":
		return x.mergeBranch()
	case "timeline.edit":
		return x.timelineEdit()
	case "track.update":
		return x.updateTrack()
	case "caption.delete":
		return x.deleteCaption()
	case "project.lifecycle.arrange", "project.lifecycle.begin", "project.lifecycle.pause", "project.lifecycle.resume", "project.lifecycle.reopen", "project.lifecycle.trackBranch", "project.lifecycle.provide", "project.lifecycle.correctProvision":
		return x.manageLifecycle()
	case "project.update", "project.archive":
		return x.manageProject()
	case "review.decide":
		return x.reviewDecision()
	case "asset.import":
		return x.importAsset()
	case "asset.auxiliary":
		r, e := payload(x.c, "asset")
		if e != nil {
			return e
		}
		asset := domain.DecodeRow(r["asset"])
		meta := domain.DecodeRow(asset["metadata"])
		if meta["purpose"] != "mask" || asset["mime_type"] != "image/png" {
			return domain.E("invalid_argument", "辅助素材仅接受原件像素 PNG 蒙版")
		}
		source, e := x.load("asset", domain.String(meta, "sourceAssetId"), false)
		if e != nil {
			return e
		}
		if !strings.HasPrefix(domain.String(source, "mime_type"), "image/") || domain.DecodeRow(source["metadata"])["purpose"] == "mask" || domain.Number(asset, "width") != domain.Number(source, "width") || domain.Number(asset, "height") != domain.Number(source, "height") {
			return domain.E("invalid_argument", "蒙版与原始图片不匹配")
		}
		return x.insert("asset", asset)
	case "entity.create":
		r, e := payload(x.c, "id", "type", "title", "content", "properties", "x", "y")
		if e != nil {
			return e
		}
		if e = domain.Required(r, "type", "title"); e != nil {
			return e
		}
		if v, ok := r["properties"]; ok {
			if e = domain.ValidateEntityProperties(domain.String(r, "type"), v); e != nil {
				return e
			}
		}
		id := domain.String(r, "id")
		if id == "" {
			id = domain.ID()
		}
		if v, ok := r["properties"]; ok {
			if e = x.propertyRefs(id, v); e != nil {
				return e
			}
		}
		entity := domain.Row{"id": id, "type": r["type"], "title": r["title"]}
		for _, k := range []string{"content", "properties"} {
			if v, ok := r[k]; ok {
				entity[k] = v
			}
		}
		if e = x.insert("entity", entity); e != nil {
			return e
		}
		return x.insert("boardItem", domain.Row{"id": domain.ID(), "board_id": x.project["board_id"], "entity_id": id, "x": domain.Number(r, "x"), "y": domain.Number(r, "y")})
	case "entity.update":
		r, e := payload(x.c, "id", "title", "content", "properties")
		if e != nil {
			return e
		}
		b, e := x.load("entity", domain.String(r, "id"), true)
		if e != nil {
			return e
		}
		if v, ok := r["properties"]; ok {
			if e = domain.ValidateEntityProperties(domain.String(b, "type"), v); e != nil {
				return e
			}
			if e = x.propertyRefs(domain.String(b, "id"), v); e != nil {
				return e
			}
		}
		if e = x.scoped(domain.String(r, "id")); e != nil {
			return e
		}
		if e = x.guardScriptEntity(b, r); e != nil {
			return e
		}
		if raw, present := r["content"]; present {
			content, ok := raw.(string)
			if !ok {
				return domain.E("invalid_argument", "正文必须是字符串，不能用其它JSON值替换旧会话原文")
			}
			content, e = protectLegacyConversationProjection(domain.String(b, "content"), content, domain.String(b, "id"))
			if e != nil {
				return e
			}
			r["content"] = content
		}
		delete(r, "id")
		return x.update("entity", b, r)
	case "entity.delete":
		r, e := payload(x.c, "id")
		if e != nil {
			return e
		}
		b, e := x.load("entity", domain.String(r, "id"), true)
		if e != nil {
			return e
		}
		if e = x.scoped(domain.String(r, "id")); e != nil {
			return e
		}
		if e = x.removeEmotionAttachments(b); e != nil {
			return e
		}
		var count int
		e = x.tx.QueryRow(x.ctx, `SELECT (SELECT count(*) FROM speech_documents WHERE entity_id=$1)+(SELECT count(*) FROM script_documents WHERE entity_id=$1)+(SELECT count(*) FROM takes WHERE entity_id=$1)+(SELECT count(*) FROM clips WHERE entity_id=$1)+(SELECT count(*) FROM relations WHERE source_id=$1 OR target_id=$1)+(SELECT count(*) FROM constraints WHERE entity_id=$1)+(SELECT count(*) FROM review_comments WHERE entity_id=$1)+(SELECT count(*) FROM creative_entities WHERE project_id=$2 AND branch_id=$3 AND properties->>'dialogueSpeakerId'=$1::text)`, b["id"], x.c.ProjectID, x.c.BranchID).Scan(&count)
		if e != nil {
			return e
		}
		if count > 0 {
			return domain.E("resource_in_use", "对象仍有素材、剪辑、关系、锁定或审核引用，请先处理这些使用位置")
		}
		if e = x.tx.QueryRow(x.ctx, `SELECT count(*) FROM creative_entities WHERE project_id=$2 AND branch_id=$3 AND (properties#>>'{filmContinuity,sceneId}'=$1::text OR EXISTS(SELECT 1 FROM jsonb_array_elements(COALESCE(properties#>'{filmContinuity,startState,actors}','[]'::jsonb)) a WHERE a->>'actorId'=$1::text))`, b["id"], x.c.ProjectID, x.c.BranchID).Scan(&count); e != nil {
			return e
		}
		if count > 0 {
			return domain.E("resource_in_use", "角色或场景仍被镜头连续性引用，请先修改或删除相关镜头")
		}
		items, e := rows(x.ctx, x.tx, `SELECT to_jsonb(t) FROM board_items t WHERE entity_id=$1`, b["id"])
		if e != nil {
			return e
		}
		for _, it := range items {
			if e = x.remove("boardItem", it); e != nil {
				return e
			}
		}
		return x.remove("entity", b)
	case "board.item.create":
		r, e := payload(x.c, "id", "entityId", "x", "y", "width", "height")
		if e != nil {
			return e
		}
		if _, e = x.load("entity", domain.String(r, "entityId"), false); e != nil {
			return e
		}
		m := domain.Row{"board_id": x.project["board_id"], "entity_id": r["entityId"]}
		for _, k := range []string{"id", "x", "y", "width", "height"} {
			if v, ok := r[k]; ok {
				m[k] = v
			}
		}
		return x.insert("boardItem", m)
	case "board.move":
		r, e := payload(x.c, "items")
		if e != nil {
			return e
		}
		items, ok := r["items"].([]any)
		if !ok || len(items) == 0 || len(items) > 500 {
			return domain.E("invalid_argument", "items 需要 1–500 个位置")
		}
		for _, v := range items {
			m, ok := v.(map[string]any)
			if !ok {
				return domain.E("invalid_argument", "位置必须是对象")
			}
			for k := range m {
				if k != "id" && k != "x" && k != "y" && k != "width" && k != "height" {
					return domain.E("invalid_argument", "未知位置字段")
				}
			}
			b, e := x.load("boardItem", domain.String(m, "id"), true)
			if e != nil {
				return e
			}
			if e = x.scoped(domain.String(b, "entity_id")); e != nil {
				return e
			}
			delete(m, "id")
			if e = x.update("boardItem", b, m); e != nil {
				return e
			}
		}
		return nil
	case "board.item.delete", "relation.delete", "clip.delete":
		r, e := payload(x.c, "id")
		if e != nil {
			return e
		}
		kind := strings.TrimSuffix(x.c.Type, ".delete")
		if kind == "board.item" {
			kind = "boardItem"
		}
		b, e := x.load(kind, domain.String(r, "id"), true)
		if e != nil {
			return e
		}
		if e = x.scoped(domain.String(b, "entity_id")); e != nil {
			return e
		}
		if kind == "boardItem" {
			entityID := domain.String(b, "entity_id")
			if _, hasEntityRevision := x.c.ExpectedRevisions[entityID]; hasEntityRevision {
				// Source-record recovery may pin both the placement and its body.
				// The original project lock and receipt replay already precede this.
				if _, e = x.load("entity", entityID, true); e != nil {
					return e
				}
			}
		}
		if kind == "clip" {
			if e = x.assertTrackUnlocked(domain.String(b, "track_id")); e != nil {
				return e
			}
		}
		return x.remove(kind, b)
	case "relation.create":
		r, e := payload(x.c, "id", "sourceId", "targetId", "type", "role", "order", "versionPolicy", "sourceRevision")
		if e != nil {
			return e
		}
		if e = domain.Required(r, "sourceId", "targetId", "type"); e != nil {
			return e
		}
		for _, k := range []string{"sourceId", "targetId"} {
			if _, e = x.load("entity", domain.String(r, k), false); e != nil {
				return e
			}
			if e = x.scoped(domain.String(r, k)); e != nil {
				return e
			}
		}
		m := domain.Row{}
		for k, v := range r {
			if k == "order" {
				k = "sortOrder"
			}
			m[snake(k)] = v
		}
		return x.insert("relation", m)
	case "brief.revise":
		return x.reviseBriefLegacy()
	case "brief.updateDocument":
		return x.updateBriefDocument()
	case "brief.change.propose":
		return x.proposeBriefChange()
	case "brief.change.decide":
		return x.decideBriefChange()
	case "brief.restore":
		return x.restoreBrief()
	case "reference.bind":
		return x.bindReference(false)
	case "reference.update":
		return x.bindReference(true)
	case "reference.confirm":
		return x.referenceDecision(false)
	case "reference.delete":
		return x.referenceDecision(true)
	case "take.reuse":
		return x.reuseTake()
	case "take.select":
		r, e := payload(x.c, "id")
		if e != nil {
			return e
		}
		b, e := x.load("take", domain.String(r, "id"), true)
		if e != nil {
			return e
		}
		if e = x.scoped(domain.String(b, "entity_id")); e != nil {
			return e
		}
		entity, e := x.load("entity", domain.String(b, "entity_id"), true)
		if e != nil {
			return e
		}
		var assetProject string
		if e = x.tx.QueryRow(x.ctx, `SELECT project_id::text FROM assets WHERE id=$1 AND workspace_id=$2`, b["asset_id"], x.p.WorkspaceID).Scan(&assetProject); e != nil {
			return e
		}
		if assetProject != x.c.ProjectID {
			if _, e = VerifyPropAssetOrigin(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, domain.String(b, "entity_id"), domain.String(b, "id"), domain.String(b, "asset_id"), true); e != nil {
				return e
			}
		}
		old, e := rows(x.ctx, x.tx, `SELECT to_jsonb(t) FROM takes t WHERE entity_id=$1 AND branch_id=$2 AND selected AND id<>$3`, b["entity_id"], x.c.BranchID, b["id"])
		if e != nil {
			return e
		}
		for _, o := range old {
			if e = x.update("take", o, domain.Row{"selected": false}); e != nil {
				return e
			}
		}
		if e = x.update("take", b, domain.Row{"selected": true, "status": "accepted"}); e != nil {
			return e
		}
		return x.update("entity", entity, domain.Row{"updated_at": Now()})
	case "take.clear":
		r, e := payload(x.c, "entityId")
		if e != nil {
			return e
		}
		entity, e := x.load("entity", domain.String(r, "entityId"), true)
		if e != nil {
			return e
		}
		if e = x.scoped(domain.String(entity, "id")); e != nil {
			return e
		}
		selected, e := rows(x.ctx, x.tx, `SELECT to_jsonb(t) FROM takes t WHERE entity_id=$1 AND branch_id=$2 AND selected`, entity["id"], x.c.BranchID)
		if e != nil {
			return e
		}
		if len(selected) == 0 {
			return domain.E("invalid_argument", "这张卡片当前没有采用的画面")
		}
		for _, s := range selected {
			b, e := x.load("take", domain.String(s, "id"), true)
			if e != nil {
				return e
			}
			if e = x.update("take", b, domain.Row{"selected": false, "status": "candidate"}); e != nil {
				return e
			}
		}
		return x.update("entity", entity, domain.Row{"updated_at": Now()})
	case "clip.upsert":
		return x.clip()
	case "clip.visual.set":
		return x.setClipVisual()
	case "clip.picture-motion.set":
		return x.setClipPictureMotion()
	case "clip.rate.set":
		return x.setClipRate()
	case "clip.audio.detach":
		return x.detachClipAudio()
	case "clip.audio.fades.set":
		return x.setClipAudioFades()
	case "clip.replaceTake":
		if hasChangeSetPayload(x.c.Payload) {
			var body domain.Row
			if json.Unmarshal(x.c.Payload, &body) != nil {
				return domain.E("invalid_argument", "局部变更请求不完整")
			}
			if _, ok := body["mediaReview"]; ok {
				return domain.E("changeset_unsupported", "请分别核对局部变更与人审使用；本适配器尚未固定两者的共同保护范围")
			}
			return x.applyChangeSet()
		}
		return x.replaceTake()
	case "caption.upsert":
		return x.upsertCaption()
	case "collection.create":
		return x.saveCollection(true)
	case "collection.save":
		return x.saveCollection(false)
	case "collection.archive":
		return x.archiveCollection()
	case "collection.undo":
		return x.undoAssetCollection()
	case "collection.place":
		return x.placeCollection()
	case "constraint.set":
		r, e := payload(x.c, "id", "entityId", "field", "reason", "enabled")
		if e != nil {
			return e
		}
		if _, e = x.load("entity", domain.String(r, "entityId"), false); e != nil {
			return e
		}
		if e = x.scoped(domain.String(r, "entityId")); e != nil {
			return e
		}
		if strings.HasPrefix(domain.String(r, "field"), "entityDetails.") {
			if e = x.validateDetailConstraint(r); e != nil {
				return e
			}
		} else if r["field"] != "title" && r["field"] != "content" && r["field"] != "properties" {
			return domain.E("invalid_argument", "只支持锁定 title/content/properties")
		}
		return x.upsert("constraint", r)
	case "comment.create":
		r, e := payload(x.c, "id", "entityId", "roundId", "reviewedRevision", "text", "anchor")
		if e != nil {
			return e
		}
		if e = domain.Required(r, "text"); e != nil {
			return e
		}
		if id := domain.String(r, "entityId"); id != "" {
			if _, e = x.load("entity", id, false); e != nil {
				return e
			}
		}
		if id := domain.String(r, "roundId"); id != "" {
			if _, e = x.load("review", id, false); e != nil {
				return e
			}
		}
		r["authorId"] = x.p.UserID
		if _, ok := r["reviewedRevision"]; !ok {
			r["reviewedRevision"] = x.project["revision"]
		}
		return x.upsert("comment", r)
	case "comment.resolve":
		r, e := payload(x.c, "id", "resolved")
		if e != nil {
			return e
		}
		b, e := x.load("comment", domain.String(r, "id"), true)
		if e != nil {
			return e
		}
		v, ok := r["resolved"].(bool)
		if !ok {
			return domain.E("invalid_argument", "resolved 必须为布尔值")
		}
		return x.update("comment", b, domain.Row{"resolved": v})
	case "checkpoint.create", "review.openRound":
		r, e := payload(x.c, "name", "title", "reviewerIds")
		if e != nil {
			return e
		}
		snap, e := snapshot(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID)
		if e != nil {
			return e
		}
		snap.History = []domain.Row{}
		b, _ := json.Marshal(snap)
		var doc any
		json.Unmarshal(b, &doc)
		if x.c.Type == "checkpoint.create" {
			if e = domain.Required(r, "name"); e != nil {
				return e
			}
			return x.insert("checkpoint", domain.Row{"name": r["name"], "project_revision": x.project["revision"], "snapshot": doc, "created_by": x.p.UserID})
		}
		if e = domain.Required(r, "title"); e != nil {
			return e
		}
		roundID := domain.ID()
		if e = x.insert("review", domain.Row{"id": roundID, "title": r["title"], "reviewed_revision": x.project["revision"], "snapshot": doc, "created_by": x.p.UserID}); e != nil {
			return e
		}
		reviewers := []any{x.p.UserID}
		if vv, ok := r["reviewerIds"]; ok {
			ids, ok := vv.([]any)
			if !ok || len(ids) == 0 || len(ids) > 30 {
				return domain.E("invalid_argument", "reviewerIds 必须含 1–30 个有效成员")
			}
			reviewers = ids
		}
		seen := map[string]bool{}
		for _, vv := range reviewers {
			uid, ok := vv.(string)
			if !ok || !domain.ValidID(uid) || seen[uid] {
				return domain.E("invalid_argument", "审核人 ID 无效或重复")
			}
			seen[uid] = true
			var member bool
			if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL AND role IN ('owner','editor','reviewer'))`, x.p.WorkspaceID, uid).Scan(&member); e != nil {
				return e
			}
			if !member {
				return domain.E("forbidden", "指定审核人不是当前工作区成员")
			}
			if e = x.insert("reviewRequirement", domain.Row{"round_id": roundID, "reviewer_id": uid}); e != nil {
				return e
			}
		}
		return nil
	case "command.undo":
		if e := x.undoCommand(); e != nil {
			return e
		}
		return x.validateTimelineUndo()
	default:
		return domain.E("unsupported_command", "未支持的命令 "+x.c.Type)
	}
}
func (x *commandTx) importAsset() error {
	r, e := payload(x.c, "asset", "take", "entity")
	if e != nil {
		return e
	}
	asset := domain.DecodeRow(r["asset"])
	take := domain.DecodeRow(r["take"])
	if e = x.guardUgcLipsyncPublication(take); e != nil {
		return e
	}
	if e = x.guardLayerAnimationPublication(take); e != nil {
		return e
	}
	if e = x.guardImportBatch(asset); e != nil {
		return e
	}
	if ent, ok := r["entity"]; ok && ent != nil {
		entity := domain.DecodeRow(ent)
		if e = x.insert("entity", entity); e != nil {
			return e
		}
		if e = x.placeImportedEntity(domain.String(entity, "id")); e != nil {
			return e
		}
	} else {
		if _, e = x.load("entity", domain.String(take, "entity_id"), false); e != nil {
			return e
		}
	}
	if e = x.scoped(domain.String(take, "entity_id")); e != nil {
		return e
	}
	if e = x.insert("asset", asset); e != nil {
		return e
	}
	return x.insert("take", take)
}
func (x *commandTx) upsert(kind string, r domain.Row) error {
	m := domain.Row{}
	for k, v := range r {
		m[snake(k)] = v
	}
	id := domain.String(r, "id")
	if id != "" {
		b, e := x.load(kind, id, true)
		if e == nil {
			delete(m, "id")
			return x.update(kind, b, m)
		}
		var de *domain.Error
		if !errors.As(e, &de) || de.Code != "not_found" {
			return e
		}
		if base, ok := x.c.ExpectedRevisions[id]; ok && base != 0 {
			return domain.E("revision_conflict", "对象已删除")
		}
	}
	return x.insert(kind, m)
}
func (x *commandTx) clip() error {
	r, e := payload(x.c, "id", "timelineId", "entityId", "takeId", "kind", "trackId", "startTick", "sourceInTick", "durationTick", "sourceTimebase", "timebase", "playbackRate", "volume", "visual", "audioFades", "pictureMotion")
	if e != nil {
		return e
	}
	if id := domain.String(r, "id"); id != "" {
		if old, err := x.load("clip", id, false); err == nil && old["kind"] == "graphic" {
			return domain.E("graphic_edit_required", "请从动态包装中修改文档、时长或位置锚")
		}
	}
	if id := domain.String(r, "timelineId"); id != "" && id != domain.String(x.project, "timeline_id") {
		return domain.E("scope_mismatch", "时间线不属于当前项目")
	}
	for _, k := range []string{"timebase", "sourceTimebase"} {
		if _, ok := r[k]; ok && domain.Number(r, k) != 1000 {
			return domain.E("unsupported_timebase", "当前编辑器时间基准为 1000 ticks/s，请明确转换后再提交")
		}
	}
	if e = domain.Required(r, "entityId", "kind", "trackId", "startTick", "durationTick"); e != nil {
		return e
	}
	if _, e = x.load("entity", domain.String(r, "entityId"), false); e != nil {
		return e
	}
	if e = x.scoped(domain.String(r, "entityId")); e != nil {
		return e
	}
	var exists bool
	e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM tracks WHERE id=$1 AND project_id=$2)`, r["trackId"], x.c.ProjectID).Scan(&exists)
	if e != nil {
		return e
	}
	if !exists {
		return domain.E("scope_mismatch", "轨道不属于当前项目")
	}
	if e = x.assertTrackUnlocked(domain.String(r, "trackId")); e != nil {
		return e
	}
	if id := domain.String(r, "id"); id != "" {
		if old, err := x.load("clip", id, false); err == nil {
			if e = x.assertTrackUnlocked(domain.String(old, "track_id")); e != nil {
				return e
			}
		}
	}
	if r["kind"] == "media" {
		take, e := x.load("take", domain.String(r, "takeId"), false)
		if e != nil {
			return e
		}
		if take["entity_id"] != r["entityId"] {
			return domain.E("scope_mismatch", "Take 不属于剪辑对象")
		}
	} else if r["kind"] == "placeholder" {
		r["takeId"] = nil
	} else {
		return domain.E("invalid_argument", "片段 kind 无效")
	}
	if domain.Number(r, "durationTick") <= 0 || domain.Number(r, "startTick") < 0 {
		return domain.E("invalid_argument", "片段时间无效")
	}
	if _, ok := r["sourceInTick"]; !ok {
		r["sourceInTick"] = 0
	}
	if domain.Number(r, "sourceInTick") < 0 {
		return domain.E("invalid_argument", "素材入点必须为非负数")
	}
	for _, k := range []string{"startTick", "sourceInTick", "durationTick"} {
		if _, e = exactTick(domain.DecodeRow(r), k); e != nil {
			return e
		}
	}
	r["timebase"] = 1000
	r["sourceTimebase"] = 1000
	r["timelineId"] = x.project["timeline_id"]
	if _, ok := r["playbackRate"]; !ok {
		r["playbackRate"] = domain.Row{"numerator": 1, "denominator": 1}
	}
	rate := domain.DecodeRow(r["playbackRate"])
	if domain.Number(rate, "numerator") <= 0 || domain.Number(rate, "denominator") <= 0 {
		return domain.E("invalid_argument", "播放速率必须为正有理数")
	}
	if _, e = rateRat(rate); e != nil {
		return e
	}
	if _, ok := r["volume"]; !ok {
		r["volume"] = 1
	}
	if id := domain.String(r, "id"); id != "" {
		old, err := x.load("clip", id, true)
		if err == nil && old["kind"] == "media" && (old["take_id"] != r["takeId"] || r["kind"] != "media") {
			return domain.E("replacement_plan_required", "已有媒体片段更换 Take 必须使用 clip.replaceTake 并提供源时间映射")
		}
		if err != nil {
			var de *domain.Error
			if !errors.As(err, &de) || de.Code != "not_found" {
				return err
			}
		}
	}
	if r["kind"] == "media" {
		if e = x.sourceBounds(domain.String(r, "takeId"), int64(domain.Number(r, "sourceInTick")), int64(domain.Number(r, "durationTick")), rate); e != nil {
			return e
		}
	}
	// Old clients omit visual. Validate the merged effective row while leaving
	// the update patch absent, so their timing/volume writes preserve the field.
	effective := domain.Row{}
	var oldFadesRow domain.Row
	if id := domain.String(r, "id"); id != "" {
		if old, err := x.load("clip", id, false); err == nil {
			oldFadesRow = old
			if _, explicit := r["visual"]; explicit {
				if e = x.checkUsage(old); e != nil {
					return e
				}
			}
			for k, v := range old {
				effective[k] = v
			}
		}
	}
	for k, v := range r {
		effective[snake(k)] = v
	}
	if e = x.validateClipVisual(effective); e != nil {
		return e
	}
	_, explicitMotion := r["pictureMotion"]
	if e = x.guardPictureMotionUpsert(oldFadesRow, effective, explicitMotion); e != nil {
		return e
	}
	_, explicitFades := r["audioFades"]
	if e = x.guardAudioFadesUpsert(oldFadesRow, effective, explicitFades); e != nil {
		return e
	}
	if explicitFades {
		fades, err := domain.ClipAudioFadesFrom(r["audioFades"])
		if err != nil {
			return err
		}
		r["audioFades"] = audioFadesValue(fades)
	}
	return x.upsert("clip", r)
}
func (x *commandTx) undoCommand() error {
	if proof, ok := x.ctx.Value(researchTextUndoKey{}).(*researchTextUndoCapability); ok && proof != nil {
		return x.undoResearchMethodText(proof)
	}
	r, e := payload(x.c, "commandId")
	if e != nil {
		return e
	}
	id := domain.String(r, "commandId")
	var actor, kind string
	var changes []byte
	var undone *string
	e = x.tx.QueryRow(x.ctx, `SELECT actor_id,type,changes,undone_by FROM commands WHERE id=$1 AND project_id=$2 AND branch_id=$3 FOR UPDATE`, id, x.c.ProjectID, x.c.BranchID).Scan(&actor, &kind, &changes, &undone)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("not_found", "命令不存在")
	}
	if e != nil {
		return e
	}
	if actor != x.p.UserID {
		return domain.E("forbidden", "只能撤销当前用户自己的操作")
	}
	if kind == domain.StorySeriesSaveCommand {
		return domain.E("not_undoable", "系列资料保留本人版本，请在故事系列入口明确修订")
	}
	if kind == domain.MediaCandidateReviewSaveCommand {
		return domain.E("not_undoable", "人审记录保留原版本，请在原核对入口明确修订")
	}
	if strings.HasPrefix(kind, "emotion.design.") {
		return domain.E("not_undoable", "情绪设计保留原历史，请从创作意图入口明确修订")
	}
	if kind == domain.ComicCommand {
		return domain.E("comic_undo_required", "请在漫画原命令中核对部件撤销预览")
	}
	if kind == "assetUse.save" || kind == "delivery.useDecision" || kind == "delivery.revokeUseDecision" {
		return domain.E("not_undoable", "使用条件与专门决定保留历史；请明确修订或撤销决定")
	}
	if kind == "assetMetadata.organize" || kind == "assetMetadata.undo" {
		return domain.E("asset_metadata_undo_required", "请在素材整理批次历史中预览撤销，核对每个字段的后续变化")
	}
	if strings.HasPrefix(kind, "entityDetails.") {
		return domain.E("not_undoable", "实体资料保留固定历史；请更正新草稿、明确撤回确认或重新预览引用")
	}
	if isStoryOutlineCommand(kind) {
		return domain.E("story_outline_undo_required", "请在起稿结果中预览整组撤销")
	}
	if kind == domain.ReferenceVideoAdoptCommand || kind == domain.ReferenceVideoUndoCommand || kind == domain.ReferenceVideoSoundCommand {
		return domain.E("reference_video_undo_required", "请在参考视频原采用记录中核对整组撤回")
	}
	if kind == domain.FilmStepApply {
		return domain.E("film_undo_required", "请在短片制作中核对这一次使用替换的撤销")
	}
	if isPaperExistingCommand(kind) {
		return domain.E("paper_existing_undo_required", "请在已有节目纸剪中核对本组撤销计划")
	}
	if isNovelEpisodeCommand(kind) {
		return domain.E("not_undoable", "原著来源保留审计事实；解除本镜引用或另选候选，不回滚原工程或来源记录")
	}
	if undone != nil || strings.HasPrefix(kind, "project.team.") || strings.HasPrefix(kind, "content.revision.") || strings.HasPrefix(kind, "brandKit.") || strings.HasPrefix(kind, "project.lifecycle.") || strings.HasPrefix(kind, "speech.") || strings.HasPrefix(kind, "pronunciation.") || strings.HasPrefix(kind, "script.") || strings.HasPrefix(kind, "coverage.") || kind == "delivery.freeze" || kind == "delivery.seal" || kind == "transcript.start" || kind == "command.undo" || kind == "project.create" || kind == "project.import" || kind == "branch.create" || kind == "branch.merge" || strings.HasPrefix(kind, "asset.") || kind == "checkpoint.create" || kind == "review.openRound" || kind == "review.decide" {
		return domain.E("not_undoable", "该操作不能撤销或已经撤销")
	}
	var cc []domain.Change
	if e = json.Unmarshal(changes, &cc); e != nil {
		return e
	}
	if emotionDeletionUndo(kind, cc) {
		x.emotionChangesAuthorized = true
		x.emotionDesignWrite = true
		defer func() { x.emotionDesignWrite = false }()
	}
	for _, change := range cc {
		if comicChange(change) {
			return domain.E("comic_undo_required", "漫画部件须使用其原修订撤销，不执行通用字段覆盖")
		}
		if change.ResourceType == "assetUseRecord" || change.ResourceType == "deliveryUseDecision" {
			return domain.E("not_undoable", "不能通过通用撤销更改使用记录或专门决定")
		}
	}
	if containsAssetCollectionChange(cc) {
		return domain.E("asset_collection_undo_required", "素材集合请在管理记录中核对条件撤销；新建集合不再使用时请归档")
	}
	if e = x.guardAudioFadesTimingUndo(kind, cc); e != nil {
		return e
	}
	if e = x.guardProjectRecipeUndo(kind, cc); e != nil {
		return e
	}
	if e = x.guardPictureMotionUndo(id, kind, cc); e != nil {
		return e
	}
	if kind == "clip.rate.set" {
		if e = x.guardClipRateUndo(cc); e != nil {
			return e
		}
	}
	if kind == "clip.audio.detach" {
		if e = x.guardClipAudioDetachUndo(id, cc); e != nil {
			return e
		}
	}
	if kind == "clip.audio.fades.set" {
		if e = x.guardClipAudioFadesUndo(id, cc); e != nil {
			return e
		}
	}
	if kind == "take.select" || kind == "take.clear" {
		if e = x.guardAdoptionUndo(id, cc); e != nil {
			return e
		}
	}
	x.undo = true
	for i := len(cc) - 1; i >= 0; i-- {
		c := cc[i]
		if c.After == nil {
			if c.Before == nil {
				continue
			}
			restore := c.Before
			restore["revision"] = domain.Number(restore, "revision") + 1
			if e = x.insert(c.ResourceType, restore); e != nil {
				return e
			}
			continue
		}
		current, e := x.load(c.ResourceType, c.ResourceID, false)
		if e != nil {
			return e
		}
		if c.Before == nil {
			for k, v := range c.After {
				if k == "revision" || k == "updated_at" {
					continue
				}
				if !reflect.DeepEqual(current[k], v) {
					return domain.E("undo_conflict", "新增对象已被继续编辑，无法安全撤销")
				}
			}
			if e = x.remove(c.ResourceType, current); e != nil {
				return e
			}
			continue
		}
		patch := domain.Row{}
		for _, f := range c.Fields {
			if f == "updated_at" {
				patch[f] = Now()
				continue
			}
			if !reflect.DeepEqual(current[f], c.After[f]) {
				return &domain.Error{Code: "undo_conflict", Message: "原修改字段已有后续变化，撤销未应用", Details: domain.Row{"resourceId": c.ResourceID, "field": f, "current": current[f], "after": c.After[f], "before": c.Before[f]}}
			}
			patch[f] = c.Before[f]
		}
		if e = x.update(c.ResourceType, current, patch); e != nil {
			return e
		}
	}
	_, e = x.tx.Exec(x.ctx, `UPDATE commands SET undone_by=$2 WHERE id=$1`, id, x.c.CommandID)
	return e
}
