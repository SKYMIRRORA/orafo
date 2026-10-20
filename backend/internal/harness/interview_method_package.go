package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

type interviewPackagePrepared struct {
	Plan     data.InterviewPackagePlanV1
	Material data.InterviewPackageMaterialV1
	Cover    InterviewCoverReviewReceiptV1
	Asset    domain.Row
}

func (s *InterviewLocal) packagePrincipal(ctx context.Context, scope Scope) (p data.Principal, e error) {
	p = data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	if s == nil || s.Store == nil {
		return p, domain.E("interview_package_unavailable", "固定包服务尚未配置")
	}
	e = s.Store.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, scope.WorkspaceID, scope.ActorID).Scan(&p.Role)
	if e != nil {
		return p, e
	}
	if !data.CanEdit(p) {
		return p, domain.E("forbidden", "当前身份不能登记固定交付包")
	}
	return
}
func normalizedInterviewAudioReview(p data.InterviewAudioReviewPlanV1) data.InterviewAudioReviewPlanV1 {
	p.MethodRevision = 0
	p.SequenceBranchRevision = 0
	p.Digest = ""
	return p
}
func (s *InterviewLocal) verifyPackageAuditions(ctx context.Context, p data.Principal, project string, in data.InterviewPackageRequestV1, compiler data.InterviewMethodAudioCompiler) ([]data.InterviewAudioReviewReceiptV1, error) {
	out := []data.InterviewAudioReviewReceiptV1{}
	for _, sel := range in.AudioReviews {
		old, e := s.Store.InterviewAudioReview(ctx, p, project, in.BranchID, in.InvocationID, sel.ReviewOperationID)
		if e != nil {
			return nil, e
		}
		if old.State != "applied" || old.Request == nil || old.Request.Plan.SequenceKey != sel.SequenceKey {
			return nil, domain.E("interview_package_incomplete", "每个原声音都需要完整独立核对")
		}
		fresh, e := s.Store.PreviewInterviewAudioReview(ctx, p, project, old.Request.Plan.Request, compiler)
		if e != nil {
			return nil, e
		}
		if !reflect.DeepEqual(normalizedInterviewAudioReview(fresh), normalizedInterviewAudioReview(old.Request.Plan)) {
			return nil, domain.E("interview_package_changed", "原声音、目标检查或原句切口已变化")
		}
		out = append(out, old)
	}
	return out, nil
}
func (s *InterviewLocal) packageCoverTx(ctx context.Context, tx pgx.Tx, scope Scope, in data.InterviewPackageRequestV1) (InterviewCoverReviewReceiptV1, error) {
	old, e := scanInterviewCoverReview(tx.QueryRow(ctx, `SELECT `+interviewCoverReviewColumns+` FROM interview_method_cover_reviews WHERE operation_id=$1`, in.CoverReviewID))
	if e != nil {
		return old, e
	}
	if old.Scope != interviewCoverScope(scope) || old.InvocationID != in.InvocationID || old.Request == nil {
		return old, domain.E("interview_package_incomplete", "固定包缺少本次实际封面的独立核对")
	}
	admitted, e := scanInterviewCover(tx.QueryRow(ctx, `SELECT `+interviewCoverColumns+` FROM interview_method_cover_jobs j WHERE j.operation_id=$1`, old.Request.Plan.Request.CoverOperationID))
	if e != nil {
		return old, e
	}
	if admitted.JobState != "delivered" || admitted.Plan == nil || admitted.Candidate == nil || !reflect.DeepEqual(old.Request.Plan.Candidate, *admitted.Candidate) {
		return old, domain.E("interview_package_changed", "已核对的原封面任务不同")
	}
	if e = interviewCoverStoredProofTx(ctx, tx, scope, admitted); e != nil {
		return old, e
	}
	if s.Renderer == nil {
		return old, domain.E("interview_cover_unavailable", "固定封面环境尚未配置")
	}
	profile, e := s.Renderer.Profile(ctx)
	if e != nil {
		return old, e
	}
	fresh, e := PreviewInterviewCoverTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, admitted.Plan.Request, profile, true)
	if e != nil {
		return old, e
	}
	if !SameInterviewCoverIntent(fresh, *admitted.Plan) || fresh.DesignDigest != old.Request.Plan.DesignDigest {
		return old, domain.E("interview_package_changed", "实际封面设计或字体环境已经变化")
	}
	if e = s.verifyCoverFile(ctx, scope, admitted); e != nil {
		return old, e
	}
	return old, nil
}
func (s *InterviewLocal) preparePackage(ctx context.Context, scope Scope, in data.InterviewPackageRequestV1, compiler data.InterviewMethodAudioCompiler) (out interviewPackagePrepared, e error) {
	if e = in.Validate(); e != nil {
		return
	}
	if in.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	if s == nil || s.Repo == nil || s.Store == nil || s.Assets == nil || s.SourceArchiveBuilder == nil {
		return out, domain.E("interview_package_unavailable", "完整源工程导出尚未配置")
	}
	p, e := s.packagePrincipal(ctx, scope)
	if e != nil {
		return out, e
	}
	// Current membership is independently checked by the Store and final command.
	auditions, e := s.verifyPackageAuditions(ctx, p, scope.ProjectID, in, compiler)
	if e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	out.Material, e = data.InterviewPackageMaterialTx(ctx, tx, p, scope.ProjectID, in)
	if e != nil {
		return out, e
	}
	if !reflect.DeepEqual(auditions, out.Material.AudioReviews) {
		return out, domain.E("interview_package_changed", "原声音核对记录已经变化")
	}
	out.Cover, e = s.packageCoverTx(ctx, tx, scope, in)
	if e != nil {
		return out, e
	}
	var pending bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM interview_method_cover_jobs WHERE invocation_id=$1 AND state IN('queued','running','unknown')) OR EXISTS(SELECT 1 FROM interview_method_audio_actions a JOIN media_exports m ON m.id=a.job_id WHERE a.invocation_id=$1 AND m.state NOT IN('succeeded','failed','cancelled'))`, in.InvocationID).Scan(&pending); e != nil {
		return out, e
	}
	if pending {
		return out, domain.E("interview_package_incomplete", "仍有原制作任务未决，请先查询原结果")
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	return s.buildPackage(ctx, p, scope, in, out)
}
func interviewPackageJSON(v any) string {
	raw, _ := json.MarshalIndent(v, "", "  ")
	return string(raw) + "\n"
}
func interviewSubtitleTime(t int64, vtt bool) string {
	sep := ","
	if vtt {
		sep = "."
	}
	return fmt.Sprintf("%02d:%02d:%02d%s%03d", t/3600000, (t/60000)%60, (t/1000)%60, sep, t%1000)
}
func interviewPackageSubtitles(s domain.Snapshot, vtt bool) string {
	caps := append([]domain.Row{}, s.Captions...)
	sort.Slice(caps, func(i, j int) bool {
		a, b := domain.Number(caps[i], "startTick"), domain.Number(caps[j], "startTick")
		if a == b {
			return domain.String(caps[i], "id") < domain.String(caps[j], "id")
		}
		return a < b
	})
	var b strings.Builder
	if vtt {
		b.WriteString("WEBVTT\n\n")
	}
	for i, c := range caps {
		start := int64(domain.Number(c, "startTick"))
		end := int64(domain.Number(c, "endTick"))
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, interviewSubtitleTime(start, vtt), interviewSubtitleTime(end, vtt), domain.String(c, "text"))
	}
	return b.String()
}
func (s *InterviewLocal) buildPackage(ctx context.Context, p data.Principal, scope Scope, in data.InterviewPackageRequestV1, out interviewPackagePrepared) (interviewPackagePrepared, error) {
	material := out.Material
	source := material.Sequences[0].Source
	manifest := data.InterviewPackageManifestV1{SchemaVersion: 1, Kind: "interview-program-fixed-package", InvocationID: in.InvocationID, Scope: interviewCoverScope(scope), Name: in.Name, SourceDigest: source.Digest, DraftDigest: material.Record.DraftDigest, CoverReviewID: out.Cover.OperationID, CoverReviewHash: out.Cover.RequestHash, Sequences: []data.InterviewPackageSequenceV1{}, Files: []data.InterviewPackageFileV1{}}
	inputs := map[string]assets.InterviewPackageInputFile{}
	text := func(path, mime, body string) {
		manifest.Files = append(manifest.Files, data.InterviewPackageFileV1{Path: path, MIMEType: mime, SHA256: data.Hash(body), Bytes: int64(len([]byte(body)))})
		copy := body
		inputs[path] = assets.InterviewPackageInputFile{Text: &copy}
	}
	js := func(path string, v any) { text(path, "application/json", interviewPackageJSON(v)) }
	file := func(name, mime, path, asset, sha string, n int64) {
		manifest.Files = append(manifest.Files, data.InterviewPackageFileV1{Path: name, MIMEType: mime, SHA256: sha, Bytes: n, AssetID: asset})
		inputs[name] = assets.InterviewPackageInputFile{Path: path}
	}
	js("transcript-original.json", source.OriginalDocument)
	js("transcript-corrected.json", source.Document)
	js("author-draft.json", material.Record.Draft)
	js("author-checks.json", domain.Row{"checks": material.Record.ReviewChecks, "checksDigest": material.Record.ReviewedChecksDigest, "draftDigest": material.Record.ReviewedDigest, "actorId": material.Record.ReviewedActor})
	js("cover/review.json", out.Cover)
	cover := out.Cover.Request.Plan.Candidate
	coverPath, e := s.Assets.Resolve(ctx, p, cover.AssetID)
	if e != nil {
		return out, e
	}
	file("cover/cover.png", "image/png", coverPath, cover.AssetID, cover.SHA256, cover.Bytes)
	var design domain.Row
	for _, entity := range material.Snapshots[0].Entities {
		if domain.String(entity, "id") == domain.InterviewMethodID(in.InvocationID, "program-cover") {
			design = entity
		}
	}
	if design == nil {
		return out, domain.E("interview_package_incomplete", "原可编辑封面设计缺失")
	}
	js("cover/editable-design.json", design)
	for i, seq := range material.Sequences {
		snap, audit, review := material.Snapshots[i], material.Audits[i], material.AudioReviews[i]
		prefix := seq.Key + "/"
		archive, e := s.SourceArchiveBuilder(ctx, p, snap, audit, material.CreatedAt)
		if e != nil {
			return out, e
		}
		defer os.Remove(archive.Name())
		defer archive.Close()
		sha, n, e := objectstore.HashFileContext(ctx, archive.Name())
		if e != nil {
			return out, e
		}
		file(prefix+"source.orafo.zip", "application/zip", archive.Name(), "", sha, n)
		ap := review.Request.Plan
		audioPath, e := s.Assets.Resolve(ctx, p, ap.AssetID)
		if e != nil {
			return out, e
		}
		file(prefix+"audio.wav", "audio/wav", audioPath, ap.AssetID, ap.SHA256, ap.Bytes)
		text(prefix+"subtitles.srt", "application/x-subrip", interviewPackageSubtitles(snap, false))
		text(prefix+"subtitles.vtt", "text/vtt", interviewPackageSubtitles(snap, true))
		js(prefix+"source-map.json", seq.Paper)
		js(prefix+"audio-review.json", review)
		js(prefix+"editable-captions.json", snap.Captions)
		manifest.Sequences = append(manifest.Sequences, data.InterviewPackageSequenceV1{Key: seq.Key, BranchID: seq.BranchID, DurationTick: ap.DurationTick, AudioReviewID: review.OperationID, AudioReviewHash: review.RequestHash, SnapshotSHA256: data.Hash(string(marshal(snap))), AuditSHA256: data.Hash(string(marshal(audit)))})
	}
	asset, e := s.Assets.PrepareInterviewPackage(ctx, p, manifest, inputs)
	if e != nil {
		return out, e
	}
	asset["id"] = domain.InterviewMethodID(in.InvocationID, "package-asset")
	out.Asset = asset
	snap := material.Snapshots[0]
	cmd := domain.Command{SchemaVersion: 1, CommandID: domain.InterviewMethodID(in.InvocationID, "package-command"), WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: material.Sequences[0].BranchID, Actor: domain.Actor{Kind: "user", ID: scope.ActorID}, Type: "asset.import", Scope: domain.Scope{EntityIDs: []string{domain.InterviewMethodID(in.InvocationID, "program-cover")}}, ExpectedRevisions: map[string]int64{scope.ProjectID: snap.Project.Revision, material.Sequences[0].BranchID: snap.Project.BranchHeadRevision}, CorrelationID: in.InvocationID}
	cmd.Payload = marshal(domain.Row{"asset": asset, "take": domain.Row{"id": domain.InterviewMethodID(in.InvocationID, "package-take"), "entity_id": cmd.Scope.EntityIDs[0], "asset_id": asset["id"], "label": in.Name, "selected": false, "provenance": domain.Row{"kind": "interview-program-fixed-package", "invocationId": in.InvocationID, "manifestSHA256": data.Hash(interviewPackageJSON(manifest))}}})
	out.Plan = data.InterviewPackagePlanV1{SchemaVersion: 1, Kind: "interview-fixed-package-preview", Request: in, Scope: manifest.Scope, Manifest: manifest, ManifestSHA256: data.Hash(interviewPackageJSON(manifest)), ArchiveSHA256: domain.String(asset, "sha256"), ArchiveBytes: int64(domain.Number(asset, "size")), Command: cmd, RequiredEditLeases: []domain.LeaseResource{}}
	out.Plan.Digest = data.InterviewPackagePlanDigest(out.Plan)
	if e = out.Plan.Validate(); e != nil {
		return out, e
	}
	return out, s.Assets.VerifyInterviewPackage(ctx, p, asset, out.Plan)
}
func (s *InterviewLocal) PreviewPackage(ctx context.Context, scope Scope, in data.InterviewPackageRequestV1, compiler data.InterviewMethodAudioCompiler) (data.InterviewPackagePlanV1, error) {
	v, e := s.preparePackage(ctx, scope, in, compiler)
	return v.Plan, e
}
func (s *InterviewLocal) PublishPackage(ctx context.Context, scope Scope, plan data.InterviewPackagePlanV1, leases []domain.EditLeaseProof, compiler data.InterviewMethodAudioCompiler) (data.InterviewPackageReceiptV1, error) {
	p, e := s.packagePrincipal(ctx, scope)
	if e != nil {
		return data.InterviewPackageReceiptV1{}, e
	}
	q := plan.Request
	if e := plan.Validate(); e != nil {
		return data.InterviewPackageReceiptV1{}, e
	}
	old, e := s.Store.InterviewPackageReceipt(ctx, p, scope.ProjectID, scope.BranchID, q.InvocationID, q.OperationID)
	if e != nil {
		return old, e
	}
	if old.State != "not_found" {
		if old.CanonicalRequest != string(marshal(plan)) {
			return old, domain.E("idempotency_conflict", "原固定包完整预览不同")
		}
		return old, nil
	}
	v, e := s.preparePackage(ctx, scope, q, compiler)
	if e != nil {
		// A concurrent identical publisher may have completed while this caller
		// was checking current revisions. Recover only its exact original plan.
		if recovered, readErr := s.Store.InterviewPackageReceipt(ctx, p, scope.ProjectID, scope.BranchID, q.InvocationID, q.OperationID); readErr == nil && recovered.State == "applied" {
			if recovered.CanonicalRequest == string(marshal(plan)) {
				return recovered, nil
			}
			return old, domain.E("idempotency_conflict", "原固定包完整预览不同")
		}
		return s.Store.RejectInterviewPackage(ctx, p, scope.ProjectID, plan, e)
	}
	if !reflect.DeepEqual(v.Plan, plan) {
		return s.Store.RejectInterviewPackage(ctx, p, scope.ProjectID, plan, domain.E("interview_package_changed", "交付包预览、原工程或完整字节已经变化"))
	}
	verify := func(ctx context.Context, tx pgx.Tx, p data.Principal, plan data.InterviewPackagePlanV1) error {
		now, e := data.InterviewPackageMaterialTx(ctx, tx, p, scope.ProjectID, q)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(now, v.Material) {
			return domain.E("interview_package_changed", "原工程或独立核对在登记前发生变化")
		}
		cover, e := s.packageCoverTx(ctx, tx, scope, q)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(cover, v.Cover) {
			return domain.E("interview_package_changed", "封面独立核对在登记前发生变化")
		}
		return s.Assets.VerifyInterviewPackage(ctx, p, v.Asset, plan)
	}
	complete := func(ctx context.Context, tx pgx.Tx, plan data.InterviewPackagePlanV1) error {
		parent, e := lockProduction(ctx, tx, q.InvocationID)
		if e != nil {
			return e
		}
		if parent.DomainProfile == nil || parent.DomainProfile.Kind != domain.InterviewMethodProfileV1 || parent.DomainProfile.InvocationID != q.InvocationID || parent.Scope.WorkspaceID != scope.WorkspaceID || parent.Scope.ProjectID != scope.ProjectID || parent.Scope.BranchID != scope.BranchID || parent.Scope.ActorID != scope.ActorID || parent.Control != "" {
			return domain.E("interview_package_changed", "原制作父任务范围或状态已经变化")
		}
		var state State
		if e = tx.QueryRow(ctx, `SELECT state FROM runtime_runs WHERE id=$1 FOR UPDATE`, parent.RunID).Scan(&state); e != nil {
			return e
		}
		if state.Terminal() {
			return domain.E("interview_package_changed", "原制作已经结束，不能再写交付包")
		}
		return productionRunState(ctx, tx, parent.RunID, Succeeded, "完整节目交付包及每条独立片段已保存，实际声音和封面均有独立核对")
	}
	receipt, e := s.Store.PublishInterviewPackage(ctx, p, scope.ProjectID, plan, leases, verify, complete)
	if e != nil {
		return s.Store.RejectInterviewPackage(ctx, p, scope.ProjectID, plan, e)
	}
	return receipt, nil
}
