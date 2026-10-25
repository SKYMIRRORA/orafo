package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

// Fixed bindings keep their original snapshot. A later unrelated selection on
// that source is not a request to replace the explicitly fixed Take. Current
// bindings and any required facts remain protected by the full snapshot digest.
func ReferenceBriefDigest(snapshot domain.BriefInputSnapshot) string {
	var normalized domain.BriefInputSnapshot
	_ = json.Unmarshal(marshal(snapshot), &normalized)
	if normalized.Revisions == nil {
		normalized.Revisions = map[string]int64{}
	}
	currentSources := map[string]bool{}
	for _, row := range normalized.References {
		var spec domain.ReferenceSpec
		_ = json.Unmarshal(marshal(row["spec"]), &spec)
		if spec.VersionPolicy != "fixed" {
			currentSources[spec.SourceEntityID] = true
		}
	}
	for _, row := range normalized.References {
		var spec domain.ReferenceSpec
		_ = json.Unmarshal(marshal(row["spec"]), &spec)
		if spec.VersionPolicy == "fixed" && row["source"] != nil {
			if !currentSources[spec.SourceEntityID] {
				normalized.Revisions[spec.SourceEntityID] = spec.SourceRevision
			}
			if row["status"] == "valid" || row["status"] == "fixed_older" {
				row["status"] = "fixed"
			}
		}
	}
	return imageHash(marshal(normalized))
}
func referenceSelections(refs []FrozenReferenceInput) []ReferenceInputSelection {
	if len(refs) == 0 {
		return nil
	}
	out := make([]ReferenceInputSelection, len(refs))
	for i, r := range refs {
		out[i] = ReferenceInputSelection{r.BindingID, r.BindingRevision}
	}
	return out
}
func sameReferenceRequest(old Run, in CreateRunRequest) bool {
	if len(old.ReferenceInputs) == 0 && len(in.ReferenceInputs) == 0 {
		return in.ExpectedBriefDigest == "" && in.ExpectedReferenceModel == ""
	}
	return old.ReferenceModel == in.ExpectedReferenceModel && old.ExpectedBriefDigest == in.ExpectedBriefDigest && string(marshal(referenceSelections(old.ReferenceInputs))) == string(marshal(in.ReferenceInputs))
}
func referenceConsumed(run Run, row domain.Row) bool {
	var spec domain.ReferenceSpec
	if json.Unmarshal(marshal(row["spec"]), &spec) != nil || spec.Status != "confirmed" || spec.Polarity != "include" || spec.Range.Kind != "whole" {
		return false
	}
	if shotPropReferenceConsumed(run, row, spec) {
		return true
	}
	if projectReferenceConsumed(run, row, spec) {
		return true
	}
	for _, ref := range run.ReferenceInputs {
		if ref.BindingID == domain.String(row, "bindingId") && ref.BindingRevision == int64(domain.Number(row, "revision")) && ref.Role == spec.Role && referenceContract(run.Modality, run.ReferenceModel, ref) == nil {
			return true
		}
	}
	return false
}
func (r *Repository) checkPinnedReferences(ctx context.Context, run Run) error {
	return r.checkPinnedReferencesUsing(ctx, run, r.PinReferenceInputs)
}
func (r *Repository) checkPinnedReferencesTx(ctx context.Context, tx pgx.Tx, run Run) error {
	return r.checkPinnedReferencesUsing(ctx, run, func(c context.Context, s Scope, choices []ReferenceInputSelection, modality, model string) ([]FrozenReferenceInput, error) {
		return r.pinReferenceInputsTx(c, tx, s, choices, modality, model)
	})
}
func (r *Repository) checkPinnedReferencesUsing(ctx context.Context, run Run, pin func(context.Context, Scope, []ReferenceInputSelection, string, string) ([]FrozenReferenceInput, error)) error {
	if run.CharacterMethodMedia != nil {
		return r.checkCharacterMethodMedia(ctx, run)
	}
	if run.StoryMethodMedia != nil {
		return r.checkStoryMethodMedia(ctx, run)
	}
	if run.FilmSelection != nil {
		return r.checkFilmSource(ctx, run)
	}
	if len(run.ReferenceInputs) == 0 {
		return nil
	}
	current, e := pin(ctx, run.Scope, referenceSelections(run.ReferenceInputs), run.Modality, run.ReferenceModel)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(current, run.ReferenceInputs) {
		return &RuntimeError{"REFERENCE_SOURCE_CONFLICT", "原件或当前采用版本已变化，草稿保留；重新核对后创建新的制作输入"}
	}
	return nil
}
func (r *Repository) lockReferenceAdmission(ctx context.Context, tx pgx.Tx, run Run) error {
	var project string
	if e := tx.QueryRow(ctx, `SELECT id FROM projects WHERE id::text=$1 AND workspace_id::text=$2 AND status='active' FOR SHARE`, run.Scope.ProjectID, run.Scope.WorkspaceID).Scan(&project); e != nil {
		return e
	}
	var role string
	if e := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id::text=$1 AND user_id::text=$2 AND disabled_at IS NULL FOR SHARE`, run.Scope.WorkspaceID, run.Scope.ActorID).Scan(&role); e != nil || role != "owner" && role != "editor" {
		return &RuntimeError{"AUTH_REVOKED", "当前成员权限不允许新的参考制作"}
	}
	if e := r.checkBriefTx(ctx, tx, run); e != nil {
		return e
	}
	return r.checkPinnedReferencesTx(ctx, tx, run)
}
func (s *Service) freezeReferenceRun(ctx context.Context, run *Run, in CreateRunRequest) error {
	if len(in.ReferenceInputs) == 0 {
		if in.ExpectedBriefDigest != "" || in.ExpectedReferenceModel != "" {
			return &RuntimeError{"REFERENCE_REQUIRED", "核对凭据必须对应明确参考"}
		}
		return nil
	}
	if len(in.ReferenceInputs) != 1 || len(run.Scope.ObjectIDs) != 1 || run.Mode != "delegate" || run.Budget.MaxSteps != 1 || in.ImageEdit != nil || in.SkillRef != "" || len(in.Prompt.Sections) > 0 || len(in.Prompt.Variables) > 0 {
		return &RuntimeError{"CONTROL_UNSUPPORTED", "参考制作需要一个目标、一张整体参考、一次明确委派，不混合蒙版或方法控制"}
	}
	model, configuration, e := s.Gateway.ReferenceConfiguration(run.Modality)
	if e != nil {
		return e
	}
	if model != in.ExpectedReferenceModel {
		return &RuntimeError{"REFERENCE_MODEL_CONFLICT", "所选模型与刚核对的模型不一致，请重新核对参数"}
	}
	if run.Brief == nil || len(in.ExpectedBriefDigest) != 64 || ReferenceBriefDigest(*run.Brief) != in.ExpectedBriefDigest {
		return &RuntimeError{"REFERENCE_REVIEW_CONFLICT", "需求或参考与刚核对的输入不一致，请保留草稿并重新核对"}
	}
	run.ReferenceModel, run.ReferenceConfigurationID, run.ExpectedBriefDigest = model, configuration, in.ExpectedBriefDigest
	run.ReferenceInputs, e = s.Repo.PinReferenceInputs(ctx, run.Scope, in.ReferenceInputs, run.Modality, model)
	if e != nil {
		return e
	}
	if e = s.Repo.previewFilmReferenceContext(ctx, run); e != nil {
		return e
	}
	if e = s.Repo.checkBrief(ctx, *run); e != nil {
		return e
	}
	activities := Activities{Repo: s.Repo, LoadAsset: s.loadAsset, Authorize: s.projectAccess}
	prepared, e := activities.PreparePinnedReferenceInputs(ctx, *run, run.ReferenceInputs, model)
	if e != nil {
		return e
	}
	return s.Gateway.Validate(gateway.Request{Modality: run.Modality, Count: 1, Size: run.Size, MaxOutputTokens: run.Budget.MaxOutputTokens, Messages: []gateway.Message{{Role: "user", Content: run.Goal}}, Video: run.Video, Reference: prepared.Input, Checkpoint: func(context.Context, gateway.ProviderJob) error { return nil }})
}
func (s *Service) referenceRoutes(router chi.Router) {
	router.Get("/reference-inputs", func(w http.ResponseWriter, r *http.Request) {
		project, branch, target, modality := r.URL.Query().Get("projectId"), r.URL.Query().Get("branchId"), r.URL.Query().Get("targetObjectId"), r.URL.Query().Get("modality")
		ws, actor, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		if _, e = uuid.Parse(target); e != nil {
			writeError(w, &RuntimeError{"TARGET_ID_INVALID", "选择一个制作目标"})
			return
		}
		branch, e = s.Repo.ResolveBranch(r.Context(), ws, project, branch)
		if e != nil {
			writeError(w, e)
			return
		}
		scope := Scope{WorkspaceID: ws, ProjectID: project, BranchID: branch, ActorID: actor, ObjectIDs: []string{target}}
		if e = validateBranch(r.Context(), s.Repo.Pool, scope, false); e != nil {
			writeError(w, e)
			return
		}
		model, _, e := s.Gateway.ReferenceConfiguration(modality)
		if e != nil {
			writeError(w, e)
			return
		}
		brief, e := s.Repo.freezeBrief(r.Context(), scope)
		if e != nil {
			writeError(w, e)
			return
		}
		if brief == nil {
			writeError(w, &RuntimeError{"BRIEF_LOADER_UNAVAILABLE", "参考读取不可用"})
			return
		}
		items := []domain.Row{}
		issues := []domain.Row{}
		var propContext *Run
		var propContextError error
		if modality == "video" {
			propContext, propContextError = s.Repo.previewVideoPropContext(r.Context(), scope, brief, model)
		}
		for _, row := range brief.References {
			var spec domain.ReferenceSpec
			_ = json.Unmarshal(marshal(row["spec"]), &spec)
			if spec.Role == "text" {
				continue
			}
			if spec.Role == "object" && propContext != nil && referenceConsumed(*propContext, row) {
				continue
			}
			if propContextError != nil && fixedWholeFirstFrame(spec) && spec.SourceEntityID == target {
				issues = append(issues, domain.Row{"bindingId": row["bindingId"], "name": row["name"], "reason": propContextError.Error()})
				continue
			}
			selection := ReferenceInputSelection{domain.String(row, "bindingId"), int64(domain.Number(row, "revision"))}
			pinned, err := s.Repo.PinReferenceInputs(r.Context(), scope, []ReferenceInputSelection{selection}, modality, model)
			if err == nil {
				if s.loadAsset == nil {
					err = &RuntimeError{"REFERENCE_RESOLVER_UNAVAILABLE", "授权素材读取不可用"}
				} else {
					var raw []byte
					raw, err = s.loadAsset(r.Context(), scope, pinned[0].AssetID)
					if err == nil {
						_, err = BuildReferenceFragments(modality, model, pinned, raw)
					}
				}
			}
			if err != nil {
				issues = append(issues, domain.Row{"bindingId": selection.BindingID, "name": row["name"], "reason": err.Error()})
				continue
			}
			items = append(items, domain.Row{"selection": selection, "sourceMap": pinned[0], "source": row["source"], "name": row["name"], "status": row["status"]})
		}
		var capability gateway.Capability
		for _, cap := range s.Gateway.Capabilities() {
			if modality == "image" && cap.ID == "image.reference" || modality == "video" && cap.ID == "video.first_frame" {
				capability = cap
			}
		}
		latest, e := s.Repo.freezeBrief(r.Context(), scope)
		if e != nil {
			writeError(w, e)
			return
		}
		if latest == nil || ReferenceBriefDigest(*latest) != ReferenceBriefDigest(*brief) {
			writeError(w, &RuntimeError{"REFERENCE_REVIEW_CONFLICT", "预检期间需求或参考已变化，请保留草稿并重新核对"})
			return
		}
		writeJSON(w, 200, domain.Row{"projectId": project, "branchId": branch, "targetObjectId": target, "briefDigest": ReferenceBriefDigest(*brief), "briefRevision": brief.Revision, "ready": brief.Ready && len(items) == 1 && len(issues) == 0, "diagnostics": brief.Diagnostics, "references": items, "unsupported": issues, "capability": capability})
	})
}
func (a *Activities) referenceProvenance(ctx context.Context, run Run) map[string]any {
	stale, reason := false, ""
	if e := a.Repo.checkBrief(ctx, run); e != nil {
		stale, reason = true, e.Error()
	}
	if e := a.Repo.checkPinnedReferences(ctx, run); e != nil {
		stale, reason = true, e.Error()
	}
	return map[string]any{"kind": "reference_generation", "sourceMap": run.ReferenceInputs, "referenceModel": run.ReferenceModel, "inputDigest": run.ExpectedBriefDigest, "adoption": "candidate_only", "quality": "requires_human_review", "stale": stale, "staleReason": reason}
}
