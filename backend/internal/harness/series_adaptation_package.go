package harness

import (
	"context"
	"encoding/json"
	"os"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

type seriesPackageVariantMaterial struct {
	Entry      domain.SeriesPackageVariantV1
	Snapshot   domain.Snapshot
	Audit      domain.Row
	FrameBytes map[string][]byte          `json:"-"`
	Dubbing    *SeriesAssemblyCandidateV1 `json:"dubbing,omitempty"`
}
type seriesPackageMaterial struct {
	Scope        domain.SeriesScopeV1
	Request      domain.SeriesPackageRequestV1
	MasterDigest string
	MatrixDigest string
	CreatedAt    string
	Variants     []seriesPackageVariantMaterial
	Master       domain.SeriesFrozenMasterV1
	Protections  []domain.SeriesProtectionV1
}

// This is only a checked, physical package. It has no Asset/Take registration,
// adoption or parent completion until the original publication command commits.
type PreparedSeriesPackageV1 struct {
	Plan          domain.SeriesPackagePlanV1 `json:"plan"`
	ArchiveSHA256 string                     `json:"archiveSHA256"`
	ArchiveSize   int64                      `json:"archiveSize"`
	Asset         domain.Row                 `json:"-"`
}

func (s *SeriesLocal) seriesPackageMaterialTx(ctx context.Context, tx pgx.Tx, scope Scope, in domain.SeriesPackageRequestV1, ownOperation string) (out seriesPackageMaterial, e error) {
	if e = in.Validate(); e != nil {
		return out, e
	}
	if in.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	v, e := seriesInvocationTx(ctx, tx, in.InvocationID)
	if e != nil {
		return out, e
	}
	if v.Scope != invocationIdentity(scope) {
		return out, pgx.ErrNoRows
	}
	bad := func() (seriesPackageMaterial, error) {
		return out, invocationError("SERIES_PACKAGE_INCOMPLETE", "本次完整版本、原操作或人工采用仍需核对，尚未形成固定多版包")
	}
	if v.Revision != in.ExpectedRevision || v.Control != "" || v.Stage != "adaptation" || v.Plan.MasterDigest != in.MasterDigest || v.Workspace.SourceConfirmedDigest != in.MasterDigest || v.Workspace.MatrixConfirmedDigest != v.Plan.MatrixDigest {
		return bad()
	}
	var pending, enabled, within bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM series_adaptation_actions a WHERE a.invocation_id=n.invocation_id AND a.state='received' AND a.operation_id::text<>$2) OR EXISTS(SELECT 1 FROM series_adaptation_generations g WHERE g.invocation_id=n.invocation_id AND g.state IN('queued','running','unknown')),
 EXISTS(SELECT 1 FROM runtime_skill_installs i WHERE i.id=n.dependency_lock->>'installId' AND i.workspace_id=n.workspace_id::text AND i.project_id=n.project_id::text AND i.status='enabled' AND i.dependency_lock_id=n.dependency_lock->>'id'),
 now()<n.created_at+make_interval(secs=>(n.plan->'input'->'budget'->>'wallTimeSeconds')::integer),to_char(n.created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"') FROM series_adaptation_invocations n WHERE n.invocation_id=$1`, in.InvocationID, ownOperation).Scan(&pending, &enabled, &within, &out.CreatedAt); e != nil {
		return out, e
	}
	if pending || !enabled || !within {
		return bad()
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	ctx = s.Repo.seriesSourceContext(ctx)
	if e = data.VerifyFrozenSeriesMasterTx(ctx, tx, p, v.Plan.Master); e != nil {
		return out, e
	}
	variants, e := seriesVariantsTx(ctx, tx, v)
	if e != nil {
		return out, e
	}
	out.Scope = domain.SeriesScopeV1{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, ActorID: scope.ActorID}
	out.Request = in
	out.MasterDigest = v.Plan.MasterDigest
	out.MatrixDigest = v.Plan.MatrixDigest
	out.Master = v.Plan.Master
	out.Protections = v.Workspace.Protections
	out.Variants = []seriesPackageVariantMaterial{}
	for i, variant := range variants {
		a := variant.Adopted
		if a == nil || variant.Candidate == nil || variant.Review == nil || variant.Draft == nil || variant.Check == nil || !variant.Check.ReadyForSample || variant.AcceptedPlanDigest == "" || a.PlanDigest != variant.AcceptedPlanDigest || variant.Check.PlanDigest != a.PlanDigest || !reflect.DeepEqual(a.Candidate, *variant.Candidate) || !reflect.DeepEqual(a.Review, *variant.Review) {
			return bad()
		}
		target := v.Plan.Variants[i].OutputEntityID
		if e = data.VerifySeriesBoardCandidateTx(ctx, tx, p, scope.ProjectID, scope.BranchID, in.InvocationID, variant.Key, target, a.PlanDigest, a.Candidate); e != nil {
			return out, e
		}
		var selected bool
		var receiptRaw []byte
		var canonical, hash string
		if e = tx.QueryRow(ctx, `SELECT t.selected,a.receipt,a.canonical_request,a.request_hash FROM takes t JOIN commands c ON c.id=$2 AND c.undone_by IS NULL JOIN series_adaptation_actions a ON a.operation_id=$3 AND a.invocation_id=$4 AND a.state='applied' WHERE t.id=$1 AND t.entity_id=$5 AND c.project_id=$6 AND c.branch_id=$7`, a.Candidate.TakeID, a.CommandID, a.OperationID, in.InvocationID, target, scope.ProjectID, scope.BranchID).Scan(&selected, &receiptRaw, &canonical, &hash); e != nil {
			return out, e
		}
		var receipt domain.SeriesStepReceiptV1
		if !selected || json.Unmarshal(receiptRaw, &receipt) != nil || receipt.Request == nil || receipt.Result == nil || receipt.State != "applied" || receipt.Scope != out.Scope || receipt.Result.CommandID != a.CommandID || receipt.Request.Request.Kind != "candidate-adopt" || receipt.Request.Request.VariantKey != variant.Key || receipt.Request.Request.ExpectedPlanDigest != a.PlanDigest || !reflect.DeepEqual(receipt.Request.Request.Candidate, &a.Candidate) || receipt.CanonicalRequest != canonical || receipt.RequestHash != hash || imageHash([]byte(canonical)) != hash {
			return bad()
		}
		var snap domain.Snapshot
		var audit domain.Row
		var frameBytes map[string][]byte
		var dubbing *SeriesAssemblyCandidateV1
		if variant.Spec.Kind == "video" {
			var fixed *domain.SeriesDubbingSourceV1
			if variant.Spec.AudioPolicy == "dub" {
				var raw []byte
				if e = tx.QueryRow(ctx, `SELECT pin FROM series_adaptation_generations WHERE invocation_id=$1 AND variant_key=$2 AND run_id=$3 AND kind='video' AND state='delivered'`, in.InvocationID, variant.Key, a.Candidate.RunID).Scan(&raw); e != nil {
					return out, e
				}
				var original SeriesVideoRenderPreviewV1
				if json.Unmarshal(raw, &original) != nil || validateSeriesVideoRenderPreview(original) != nil || original.Dubbing == nil || original.Scope != v.Scope || original.SourceProjectSHA256 != a.Candidate.SourceProjectSHA256 {
					return bad()
				}
				dubbing = original.Dubbing
				current, err := data.ResolveSeriesAssemblySourceUseTx(ctx, tx, p, scope.ProjectID, dubbing.Plan.Source.Request, true, ownOperation)
				if err != nil {
					return out, err
				}
				if !reflect.DeepEqual(current, dubbing.Plan.Source) {
					return bad()
				}
				if _, e = s.loadSeriesAssemblyCandidate(ctx, scope, *dubbing); e != nil {
					return out, e
				}
				fixed = &domain.SeriesDubbingSourceV1{Candidate: dubbing.Candidate, Plan: dubbing.Plan}
			}
			snap, audit, e = data.BuildSeriesVideoSourceProjectWithDubbingV1(v.Plan, v.Workspace.Protections, *variant.Draft, fixed)
		} else {
			var originals []domain.SeriesFrozenAssetV1
			_, originals, frameBytes, _, e = s.seriesBoardMaterials(ctx, scope, v.Plan, *variant.Draft, variant.Spec)
			if e == nil {
				snap, audit, e = data.BuildSeriesBoardSourceProjectV1(v.Plan, v.Workspace.Protections, *variant.Draft, originals)
			}
		}
		if e != nil {
			return out, e
		}
		if imageHash(marshal(snap)) != a.Candidate.SourceProjectSHA256 {
			return bad()
		}
		if _, e = data.ValidateArchiveGraph(snap); e != nil {
			return out, e
		}
		out.Variants = append(out.Variants, seriesPackageVariantMaterial{Entry: domain.SeriesPackageVariantV1{Spec: variant.Spec, Adoption: *a, Draft: *variant.Draft, SourceProjectSHA256: a.Candidate.SourceProjectSHA256}, Snapshot: snap, Audit: audit, FrameBytes: frameBytes, Dubbing: dubbing})
	}
	return out, nil
}

// Source ZIPs are written by the original project archive writer. They contain
// the real editable graph and all original assets, not only a recipe JSON.
func (s *SeriesLocal) PrepareSeriesPackage(ctx context.Context, scope Scope, in domain.SeriesPackageRequestV1) (out PreparedSeriesPackageV1, e error) {
	return s.prepareSeriesPackage(ctx, scope, in, "")
}
func (s *SeriesLocal) prepareSeriesPackage(ctx context.Context, scope Scope, in domain.SeriesPackageRequestV1, ownOperation string) (out PreparedSeriesPackageV1, e error) {
	if s == nil || s.Repo == nil || s.SourceArchiveBuilder == nil || s.Assets == nil {
		return out, invocationError("SERIES_PACKAGE_UNAVAILABLE", "固定可编辑源工程服务尚未就绪")
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, in.InvocationID); e != nil {
		return out, e
	}
	material, e := s.seriesPackageMaterialTx(ctx, tx, scope, in, ownOperation)
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "editor"}
	manifest := domain.SeriesPackageManifestV1{SchemaVersion: 1, Kind: "series-editable-multiversion-package", Scope: material.Scope, Request: in, MasterDigest: material.MasterDigest, MatrixDigest: material.MatrixDigest, MaterialDigest: imageHash(marshal(material)), Variants: []domain.SeriesPackageVariantV1{}, Files: []domain.SeriesPackageFileV1{}}
	contents := map[string][]byte{}
	assets := map[string]string{}
	archives := map[string]string{}
	defer func() {
		for _, file := range archives {
			os.Remove(file)
		}
	}()
	addText := func(file, role, key, mime string, value any) error {
		raw, e := json.MarshalIndent(value, "", "  ")
		if e != nil {
			return e
		}
		raw = append(raw, '\n')
		contents[file] = raw
		manifest.Files = append(manifest.Files, domain.SeriesPackageFileV1{Path: file, Role: role, VariantKey: key, MIMEType: mime, SHA256: imageHash(raw), Size: int64(len(raw))})
		return nil
	}
	matrix := []domain.SeriesVariantSpecV1{}
	differences := []domain.Row{}
	alignment := []domain.Row{}
	for _, v := range material.Variants {
		matrix = append(matrix, v.Entry.Spec)
		differences = append(differences, domain.Row{"variantKey": v.Entry.Spec.Key, "fixedMasterDigest": material.MasterDigest, "draft": v.Entry.Draft, "protections": material.Protections, "adoption": v.Entry.Adoption})
		alignment = append(alignment, domain.Row{"variantKey": v.Entry.Spec.Key, "text": v.Entry.Draft.Alignment, "timePieces": v.Entry.Draft.Pieces, "omitted": v.Entry.Draft.Omitted})
	}
	for _, f := range []struct {
		name, role string
		value      any
	}{{"matrix.json", "matrix", matrix}, {"master-source.json", "master-source", material.Master}, {"adaptation-diffs.json", "adaptation-diffs", differences}, {"alignment-links.json", "alignment-links", alignment}} {
		if e = addText(f.name, f.role, "", "application/json", f.value); e != nil {
			return out, e
		}
	}
	for _, v := range material.Variants {
		prefix := "versions/" + v.Entry.Spec.Key + "/"
		c := v.Entry.Adoption.Candidate
		ext, mime := "png", "image/png"
		if c.Video != nil {
			ext, mime = "mp4", "video/mp4"
		}
		manifest.Variants = append(manifest.Variants, v.Entry)
		add := func(role, name, mime, sha string, size int64) {
			manifest.Files = append(manifest.Files, domain.SeriesPackageFileV1{Path: prefix + name, Role: role, VariantKey: v.Entry.Spec.Key, MIMEType: mime, SHA256: sha, Size: size})
		}
		add("output", "output."+ext, mime, c.SHA256, c.Bytes)
		assets[prefix+"output."+ext] = c.AssetID
		if v.Dubbing != nil {
			audio := v.Dubbing.Candidate
			add("dub-audio", "dubbing.wav", "audio/wav", audio.SHA256, audio.Bytes)
			assets[prefix+"dubbing.wav"] = audio.AssetID
			if e = addText(prefix+"audio-alignment.json", "audio-alignment", v.Entry.Spec.Key, "application/json", v.Dubbing.Plan); e != nil {
				return out, e
			}
		}
		var file *os.File
		if len(v.FrameBytes) > 0 {
			if s.FrameSourceArchiveBuilder == nil {
				return out, invocationError("SERIES_PACKAGE_UNAVAILABLE", "实际取帧编辑源打包未配置")
			}
			file, e = s.FrameSourceArchiveBuilder(ctx, p, v.Snapshot, v.Audit, material.CreatedAt, v.FrameBytes)
		} else {
			file, e = s.SourceArchiveBuilder(ctx, p, v.Snapshot, v.Audit, material.CreatedAt)
		}
		if e != nil {
			return out, e
		}
		file.Close()
		archives[prefix+"source.orafo.zip"] = file.Name()
		hash, size, e := objectstore.HashFileContext(ctx, file.Name())
		if e != nil {
			return out, e
		}
		add("editable-project", "source.orafo.zip", "application/zip", hash, size)
		raw, e := json.MarshalIndent(v.Entry, "", "  ")
		if e != nil {
			return out, e
		}
		raw = append(raw, '\n')
		contents[prefix+"decisions.json"] = raw
		add("decisions", "decisions.json", "application/json", imageHash(raw), int64(len(raw)))
		if v.Entry.Spec.Kind == "video" {
			if domain.SeriesVariantCaptionLanguageV1(v.Entry.Spec, v.Entry.Draft) != "" && len(v.Snapshot.Captions) == 0 {
				return out, domain.E("series_package_incomplete", "本版要求字幕，但没有已核对的实际字幕可交付")
			}
			if len(v.Snapshot.Captions) > 0 {
				srt := []byte(data.DeliverySRT(v.Snapshot.Captions))
				contents[prefix+"subtitles.srt"] = srt
				add("subtitles", "subtitles.srt", "application/x-subrip", imageHash(srt), int64(len(srt)))
				if e = addText(prefix+"subtitle-style.json", "subtitle-style", v.Entry.Spec.Key, "application/json", domain.Row{"schemaVersion": 1, "kind": "series-subtitle-style", "srtContains": "text-and-time-only", "captions": v.Snapshot.Captions}); e != nil {
					return out, e
				}
			}
		}
	}
	raw, e := json.MarshalIndent(manifest, "", "  ")
	if e != nil {
		return out, e
	}
	raw = append(raw, '\n')
	contents["manifest.json"] = raw
	plan := domain.SeriesPackagePlanV1{SchemaVersion: 1, Kind: "series-package-check", Manifest: manifest, ManifestSHA256: imageHash(raw), Files: append([]domain.SeriesPackageFileV1{}, manifest.Files...)}
	plan.Files = append(plan.Files, domain.SeriesPackageFileV1{Path: "manifest.json", Role: "manifest", VariantKey: "", MIMEType: "application/json", SHA256: plan.ManifestSHA256, Size: int64(len(raw))})
	plan.Digest = imageHash(marshal(plan))
	if e = domain.ValidateSeriesPackagePlanV1(plan); e != nil {
		return out, e
	}
	asset, e := s.Assets.PrepareSeriesPackage(ctx, p, plan, contents, assets, archives)
	if e != nil {
		return out, e
	}
	out = PreparedSeriesPackageV1{Plan: plan, ArchiveSHA256: domain.String(asset, "sha256"), ArchiveSize: int64(domain.Number(asset, "size")), Asset: asset}
	return out, nil
}

// Rebuild from server-held sources, then verify again within the original
// command transaction. A client-provided hash never supplies the trusted bytes.
func (s *SeriesLocal) SeriesPackageStepContext(ctx context.Context, scope Scope, r domain.SeriesStepRequestV1) (context.Context, error) {
	if r.Kind != "package-publish" {
		return ctx, nil
	}
	if e := r.Validate(); e != nil {
		return ctx, e
	}
	prepared, e := s.prepareSeriesPackage(ctx, scope, r.Package.Plan.Manifest.Request, r.OperationID)
	if e != nil {
		return ctx, e
	}
	if !reflect.DeepEqual(prepared.Plan, r.Package.Plan) || prepared.ArchiveSHA256 != r.Package.ArchiveSHA256 || prepared.ArchiveSize != r.Package.ArchiveSize {
		return ctx, domain.E("series_action_conflict", "原多版包与这次发布核对结果不同")
	}
	verify := func(c context.Context, tx pgx.Tx, p data.Principal, project string, request domain.SeriesStepRequestV1) error {
		if p.WorkspaceID != scope.WorkspaceID || p.UserID != scope.ActorID || project != scope.ProjectID || request.BranchID != scope.BranchID {
			return domain.E("forbidden", "原多版包范围不一致")
		}
		material, e := s.seriesPackageMaterialTx(c, tx, scope, request.Package.Plan.Manifest.Request, request.OperationID)
		if e != nil {
			return e
		}
		if imageHash(marshal(material)) != request.Package.Plan.Manifest.MaterialDigest {
			return domain.E("series_action_conflict", "原多版包采用内容已变化")
		}
		return nil
	}
	return data.WithSeriesPreparedPackage(ctx, data.SeriesPreparedPackageV1{Plan: prepared.Plan, Asset: prepared.Asset}, verify, s.Assets.VerifySeriesPackageArchive), nil
}
