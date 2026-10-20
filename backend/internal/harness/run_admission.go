package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"strings"
	"time"
)

// ProtectedImageRunRequest is an opt-in, closed profile of the existing Run POST.
// Its exact original canonical bytes are retained, including the original budget.
type ProtectedImageRunRequest struct {
	AdmissionVersion int              `json:"admissionVersion"`
	ID               string           `json:"id"`
	SessionID        string           `json:"sessionId"`
	ProjectID        string           `json:"projectId"`
	BranchID         string           `json:"branchId"`
	TargetObjectID   string           `json:"targetObjectId"`
	Goal             string           `json:"goal"`
	Modality         string           `json:"modality"`
	Mode             string           `json:"mode"`
	Budget           Budget           `json:"budget"`
	Size             string           `json:"size"`
	ImageEdit        ImageEditRequest `json:"imageEdit"`
}

func (in *ProtectedImageRunRequest) UnmarshalJSON(raw []byte) error {
	type plain ProtectedImageRunRequest
	*in = ProtectedImageRunRequest{}
	if err := domain.DecodeTextRevisionObjectStrict(raw, (*plain)(in), []string{"admissionVersion", "id", "sessionId", "projectId", "branchId", "targetObjectId", "goal", "modality", "mode", "budget", "size", "imageEdit"}, nil); err != nil {
		return err
	}
	var m map[string]json.RawMessage
	_ = json.Unmarshal(raw, &m)
	if err := domain.DecodeTextRevisionObjectStrict(m["budget"], &in.Budget, []string{"maxSteps", "maxImages", "maxAudio", "maxVideos", "maxOutputTokens", "maxDurationSeconds"}, nil); err != nil {
		return err
	}
	return domain.DecodeTextRevisionObjectStrict(m["imageEdit"], &in.ImageEdit, []string{"sourceAssetId", "sourceTakeId", "maskAssetId"}, nil)
}

type RunAdmission struct {
	Kind                 string                      `json:"kind"`
	SchemaVersion        int                         `json:"schemaVersion"`
	Profile              string                      `json:"profile"`
	State                string                      `json:"state"`
	Scope                domain.TextRevisionIdentity `json:"scope"`
	RunID                string                      `json:"runId"`
	Request              *ProtectedImageRunRequest   `json:"request"`
	CanonicalRequest     string                      `json:"canonicalRequest"`
	RequestHash          string                      `json:"requestHash"`
	FrozenImageEdit      *ImageEditSpec              `json:"frozenImageEdit"`
	ImageEditInputDigest string                      `json:"imageEditInputDigest"`
	Code                 string                      `json:"code"`
	Message              string                      `json:"message"`
	RecordedAt           *time.Time                  `json:"recordedAt"`
}
type ProtectedImageRunResponse struct {
	Run       Run          `json:"run"`
	Admission RunAdmission `json:"admission"`
}
type runAdmissionEnvelope struct {
	Scope   domain.TextRevisionIdentity `json:"scope"`
	Request ProtectedImageRunRequest    `json:"request"`
}
type runAdmissionError struct{ Admission RunAdmission }

func (e *runAdmissionError) Error() string { return e.Admission.Code + ": " + e.Admission.Message }
func (e *runAdmissionError) Unwrap() error {
	return &RuntimeError{e.Admission.Code, e.Admission.Message}
}
func newRunAdmission(scope Scope, id string) RunAdmission {
	return RunAdmission{Kind: "harness-run-admission", SchemaVersion: 1, Profile: "protected-image-edit", Scope: filmIdentity(scope), RunID: id}
}
func runAdmissionUnavailable() error {
	return &RuntimeError{"RUN_ADMISSION_UNAVAILABLE", "原请求暂不可完整核验；保留原身份"}
}
func protectedRequestIdentity(in ProtectedImageRunRequest) error {
	for _, id := range []string{in.ID, in.SessionID, in.ProjectID, in.BranchID, in.TargetObjectID, in.ImageEdit.SourceAssetID, in.ImageEdit.SourceTakeID, in.ImageEdit.MaskAssetID} {
		if !domain.ValidProjectRecipeID(id) {
			return &RuntimeError{"INVALID_JSON", "完整请求必须使用规范 UUID"}
		}
	}
	if in.AdmissionVersion != 1 {
		return &RuntimeError{"INVALID_JSON", "不支持的准入版本"}
	}
	return nil
}
func protectedRequestValid(in ProtectedImageRunRequest) error {
	if in.Modality != "image" || in.Mode != "delegate" || strings.TrimSpace(in.Goal) == "" || len(in.Goal) > 32000 || in.Budget.Validate() != nil || in.Budget.MaxSteps != 1 || in.Budget.MaxImages != 1 || in.Budget.MaxAudio != 0 || in.Budget.MaxVideos != 0 {
		return &RuntimeError{"IMAGE_EDIT_INVALID", "局部修图仅授权一张图片和一个执行步骤，请保留完整原请求"}
	}
	return nil
}
func imageEditAdmissionDigest(canonical string, spec *ImageEditSpec) string {
	return imageHash(marshal(struct {
		CanonicalRequest string         `json:"canonicalRequest"`
		FrozenImageEdit  *ImageEditSpec `json:"frozenImageEdit"`
	}{canonical, spec}))
}

const runAdmissionColumns = `run_id,profile,workspace_id::text,project_id::text,branch_id::text,actor_id::text,request_json,request_hash,state,frozen_image_edit,input_digest,code,message,recorded_at`

func scanRunAdmission(row rowScanner) (RunAdmission, error) {
	a := newRunAdmission(Scope{}, "")
	var frozen []byte
	var at time.Time
	err := row.Scan(&a.RunID, &a.Profile, &a.Scope.WorkspaceID, &a.Scope.ProjectID, &a.Scope.BranchID, &a.Scope.ActorID, &a.CanonicalRequest, &a.RequestHash, &a.State, &frozen, &a.ImageEditInputDigest, &a.Code, &a.Message, &at)
	if err != nil {
		return a, err
	}
	a.RecordedAt = &at
	var envelope runAdmissionEnvelope
	if json.Unmarshal([]byte(a.CanonicalRequest), &envelope) != nil || a.RequestHash != imageHash([]byte(a.CanonicalRequest)) || envelope.Scope != a.Scope || envelope.Request.ID != a.RunID || envelope.Request.ProjectID != a.Scope.ProjectID || envelope.Request.BranchID != a.Scope.BranchID || a.Profile != "protected-image-edit" || protectedRequestIdentity(envelope.Request) != nil {
		return a, runAdmissionUnavailable()
	}
	a.Request = &envelope.Request
	if string(marshal(envelope)) != a.CanonicalRequest {
		return a, runAdmissionUnavailable()
	}
	if a.State == "accepted" {
		if json.Unmarshal(frozen, &a.FrozenImageEdit) != nil || a.FrozenImageEdit == nil || a.FrozenImageEdit.ImageEditRequest != a.Request.ImageEdit || !a.FrozenImageEdit.ProviderPlan.Valid() || a.FrozenImageEdit.MaskMeaning != gateway.MaskMeaning || a.FrozenImageEdit.Width < 1 || a.FrozenImageEdit.Height < 1 || a.FrozenImageEdit.SourceTakeRevision < 1 || len(a.FrozenImageEdit.SourceSHA256) != 64 || len(a.FrozenImageEdit.MaskSHA256) != 64 || a.Request.Size != editImageSize(a.FrozenImageEdit) || protectedRequestValid(*a.Request) != nil || a.Code != "RUN_ACCEPTED" || a.ImageEditInputDigest != imageEditAdmissionDigest(a.CanonicalRequest, a.FrozenImageEdit) {
			return a, runAdmissionUnavailable()
		}
	} else if a.State != "rejected" || len(frozen) > 0 && string(frozen) != "null" || a.ImageEditInputDigest != "" || (a.Code != "IMAGE_EDIT_SOURCE_CHANGED" && a.Code != "IMAGE_EDIT_INVALID") {
		return a, runAdmissionUnavailable()
	}
	return a, nil
}
func verifyAdmittedRun(a RunAdmission, run Run) error {
	if a.Request == nil {
		return runAdmissionUnavailable()
	}
	in := a.Request
	if run.ProtectedImageAdmissionVersion != 1 || run.Budget != in.Budget || run.ID != a.RunID || filmIdentity(run.Scope) != a.Scope || run.SessionID != in.SessionID || run.Goal != in.Goal || run.Modality != in.Modality || run.Mode != in.Mode || run.Size != in.Size || !reflect.DeepEqual(run.ImageEdit, a.FrozenImageEdit) || len(run.Scope.ObjectIDs) != 1 || run.Scope.ObjectIDs[0] != in.TargetObjectID || !run.Scope.AllowGeneration || run.FilmSelection != nil || run.TextRevisionSelection != nil || run.StoryOutlineSelection != nil || run.Experiment != nil {
		return runAdmissionUnavailable()
	}
	return nil
}
func (r *Repository) RunAdmission(ctx context.Context, scope Scope, id string) (RunAdmission, error) {
	out := newRunAdmission(scope, id)
	if !domain.ValidProjectRecipeID(id) {
		return out, pgx.ErrNoRows
	}
	tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = readStoryOutlineAuthority(ctx, tx, scope, false); err != nil {
		return out, err
	}
	a, err := scanRunAdmission(tx.QueryRow(ctx, `SELECT `+runAdmissionColumns+` FROM runtime_run_admissions WHERE run_id=$1`, id))
	if err == nil {
		if a.Scope != filmIdentity(scope) {
			return out, &RuntimeError{"IDEMPOTENCY_CONFLICT", "原身份属于另一份请求"}
		}
		run, re := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, id))
		if a.State == "accepted" {
			if re != nil {
				return out, runAdmissionUnavailable()
			}
			if err = verifyAdmittedRun(a, run); err != nil {
				return out, err
			}
		} else if !errors.Is(re, pgx.ErrNoRows) {
			if re != nil {
				return out, re
			}
			return out, runAdmissionUnavailable()
		}
		return a, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	run, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, id))
	if err == nil {
		if filmIdentity(run.Scope) != filmIdentity(scope) {
			return out, &RuntimeError{"IDEMPOTENCY_CONFLICT", "原身份属于另一份请求"}
		}
		out.State = "legacy_unverifiable"
		out.Code = "RUN_LEGACY_UNVERIFIABLE"
		out.Message = "旧任务没有原完整准入记录，不能据此恢复或重发"
		return out, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	var occupied bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_text_revision_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_story_outline_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_film_run_admissions WHERE run_id=$1)`, id).Scan(&occupied); err != nil {
		return out, err
	}
	if occupied {
		return out, &RuntimeError{"IDEMPOTENCY_CONFLICT", "原身份已有另一份准入记录"}
	}
	out.State = "not_found"
	out.Code = "RUN_ADMISSION_NOT_FOUND"
	out.Message = "当前已提交快照中无原准入记录；在途请求仍可能提交，仅显式同原身份重试可继续"
	return out, tx.Commit(ctx)
}

// Classify only explicit, deterministic input/source errors. Storage, authority,
// capability availability and unknown commit errors never become durable rejects.
func protectedRejection(err error) *RuntimeError {
	var e *RuntimeError
	if !errors.As(err, &e) {
		return nil
	}
	switch e.Code {
	case "IMAGE_EDIT_INVALID", "IMAGE_EDIT_SOURCE_CHANGED":
		return e
	case "EDIT_SOURCE_UNAVAILABLE", "EDIT_MASK_UNAVAILABLE", "EDIT_TARGET_MISMATCH", "EDIT_TAKE_MISMATCH", "EDIT_SOURCE_SUPERSEDED", "TARGET_BRANCH_MISMATCH":
		return &RuntimeError{"IMAGE_EDIT_SOURCE_CHANGED", e.Message}
	case "EDIT_FORMAT_UNSUPPORTED", "MASK_SIZE_MISMATCH", "EDIT_MASK_INVALID", "MASK_SOURCE_MISMATCH", "EDIT_SIZE_INVALID", "EDIT_SOURCE_CORRUPT":
		return &RuntimeError{"IMAGE_EDIT_INVALID", e.Message}
	}
	return nil
}
func saveRunAdmission(ctx context.Context, tx pgx.Tx, scope Scope, in ProtectedImageRunRequest, spec *ImageEditSpec, rejection *RuntimeError) (RunAdmission, error) {
	canonical := string(marshal(runAdmissionEnvelope{filmIdentity(scope), in}))
	state, code, message, digest := "accepted", "RUN_ACCEPTED", "原局部修图请求已受理；生成状态继续读取原任务", imageEditAdmissionDigest(canonical, spec)
	var frozen any
	if spec != nil {
		frozen = marshal(spec)
	}
	if rejection != nil {
		state, code, message, digest = "rejected", rejection.Code, rejection.Message, ""
		frozen = nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO runtime_run_admissions(run_id,profile,workspace_id,project_id,branch_id,actor_id,request_json,request_hash,state,frozen_image_edit,input_digest,code,message) VALUES($1,'protected-image-edit',$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, in.ID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, canonical, imageHash([]byte(canonical)), state, frozen, digest, code, message)
	if err != nil {
		return RunAdmission{}, err
	}
	return scanRunAdmission(tx.QueryRow(ctx, `SELECT `+runAdmissionColumns+` FROM runtime_run_admissions WHERE run_id=$1`, in.ID))
}
func (s *Service) createProtectedImageRun(ctx context.Context, scope Scope, in ProtectedImageRunRequest) (response ProtectedImageRunResponse, resultErr error) {
	if err := protectedRequestIdentity(in); err != nil {
		return response, err
	}
	if scope.ProjectID != in.ProjectID || scope.BranchID != in.BranchID {
		return response, &RuntimeError{"IDEMPOTENCY_CONFLICT", "请求范围不符"}
	}
	tx, err := s.Repo.Pool.Begin(ctx)
	if err != nil {
		return response, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "runtime-text-run:"+in.ID); err != nil {
		return response, err
	}
	if err = rejectCharacterMethodRunID(ctx, tx, in.ID); err != nil {
		return response, err
	}
	if err = rejectStoryMethodRunReuse(ctx, tx, in.ID); err != nil {
		return response, err
	}

	if err = lockTextRevisionAuthority(ctx, tx, scope); err != nil {
		return response, err
	}
	a, err := scanRunAdmission(tx.QueryRow(ctx, `SELECT `+runAdmissionColumns+` FROM runtime_run_admissions WHERE run_id=$1`, in.ID))
	if err == nil {
		if a.Scope != filmIdentity(scope) || a.Request == nil || !reflect.DeepEqual(*a.Request, in) {
			return response, &RuntimeError{"IDEMPOTENCY_CONFLICT", "原身份已绑定另一份完整请求"}
		}
		if a.State == "rejected" {
			return response, &runAdmissionError{a}
		}
		run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, in.ID))
		if e != nil {
			return response, runAdmissionUnavailable()
		}
		if e = verifyAdmittedRun(a, run); e != nil {
			return response, e
		}
		return ProtectedImageRunResponse{run, a}, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return response, err
	}
	var occupied bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs WHERE id=$1 UNION ALL SELECT 1 FROM runtime_text_revision_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_story_outline_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_film_run_admissions WHERE run_id=$1)`, in.ID).Scan(&occupied); err != nil {
		return response, err
	}
	if occupied {
		return response, &RuntimeError{"IDEMPOTENCY_CONFLICT", "原身份已被旧任务或另一份准入记录占用"}
	}
	if err = checkProjectProduction(ctx, tx, scope); err != nil {
		return response, err
	}
	if _, err = tx.Exec(ctx, "SAVEPOINT protected_image_attempt"); err != nil {
		return response, err
	}
	defer func() {
		if rejection := protectedRejection(resultErr); rejection != nil {
			if _, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT protected_image_attempt"); e != nil {
				resultErr = e
				return
			}
			a, e := saveRunAdmission(ctx, tx, scope, in, nil, rejection)
			if e != nil {
				resultErr = e
				return
			}
			if e = tx.Commit(ctx); e != nil {
				resultErr = e
				return
			}
			resultErr = &runAdmissionError{a}
		}
	}()
	if err = protectedRequestValid(in); err != nil {
		return response, err
	}
	scope.ObjectIDs = []string{in.TargetObjectID}
	scope.AllowedTools = []string{"memory.search", "skill.load"}
	scope.AllowGeneration = true
	spec, err := pinImageEdit(ctx, tx, scope, in.ImageEdit, true)
	if err != nil {
		return response, err
	}
	if in.Size != editImageSize(spec) {
		return response, &RuntimeError{"EDIT_SIZE_INVALID", "输出必须保留原图完整尺寸"}
	}
	if s.loadAsset == nil || !protectedImageAvailable(s.Gateway) {
		return response, &RuntimeError{"RUN_ADMISSION_UNAVAILABLE", "图像能力或素材读取暂不可用"}
	}
	source, err := s.loadAsset(ctx, scope, spec.SourceAssetID)
	if err != nil {
		return response, err
	}
	mask, err := s.loadAsset(ctx, scope, spec.MaskAssetID)
	if err != nil {
		return response, err
	}
	if imageHash(source) != spec.SourceSHA256 || imageHash(mask) != spec.MaskSHA256 {
		return response, &RuntimeError{"EDIT_SOURCE_CORRUPT", "读取的图像与固定SHA不符"}
	}
	prepared, err := gateway.PrepareImageEdit(source, mask)
	if err != nil {
		return response, &RuntimeError{"IMAGE_EDIT_INVALID", "源图或蒙版不能按局部修图规则解码"}
	}
	if prepared.Width != spec.Width || prepared.Height != spec.Height {
		return response, &RuntimeError{"EDIT_SOURCE_CORRUPT", "解码尺寸与原素材声明不符"}
	}
	prepared.SourceSHA256, prepared.MaskSHA256 = spec.SourceSHA256, spec.MaskSHA256
	if err = s.Gateway.BindImageEditProvider(prepared); err != nil {
		return response, err
	}
	spec.ProviderPlan = prepared.ProviderPlan
	if spec.ProviderPlan != nil {
		if err = s.Gateway.Validate(gateway.Request{Modality: "image", Count: 1, Size: in.Size, MaxOutputTokens: in.Budget.MaxOutputTokens, Messages: []gateway.Message{{Role: "user", Content: in.Goal}}, ImageEdit: prepared}); err != nil {
			var invalid *gateway.Error
			if errors.As(err, &invalid) && invalid.Certainty == "not_dispatched" {
				switch invalid.Code {
				case "IMAGE_EDIT_SIZE_UNSUPPORTED", "IMAGE_EDIT_PROMPT_INVALID", "IMAGE_EDIT_INPUT_INVALID":
					return response, &RuntimeError{"IMAGE_EDIT_INVALID", invalid.Error()}
				}
			}
			return response, err
		}
	}
	run := Run{ProtectedImageAdmissionVersion: 1, ID: in.ID, SessionID: in.SessionID, Scope: scope, Goal: in.Goal, Modality: in.Modality, Mode: in.Mode, Budget: in.Budget, State: Queued, Revision: 1, PlanRevision: 1, Size: in.Size, ImageEdit: spec}
	if err = s.Repo.insertRun(ctx, tx, run); err != nil {
		return response, err
	}
	a, err = saveRunAdmission(ctx, tx, scope, in, spec, nil)
	if err != nil {
		return response, err
	}
	run, err = scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, in.ID))
	if err != nil {
		return response, err
	}
	if err = tx.Commit(ctx); err != nil {
		return response, err
	}
	return ProtectedImageRunResponse{run, a}, nil
}

func protectedImageAvailable(g *gateway.Gateway) bool {
	if g == nil {
		return false
	}
	for _, cap := range g.Capabilities() {
		if cap.ID == "image.edit" {
			return cap.Available
		}
	}
	return false
}
