package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type NarrationPreparedPackageV1 struct {
	Source *NarrationPackageMaterialV1
	Plan   domain.NarrationPackagePlanV1
	Asset  domain.Row
}
type NarrationPackageArchiveVerifier func(context.Context, Principal, domain.Row, domain.NarrationPackagePlanV1) error
type narrationPreparedPackageKey struct{}
type narrationArchiveVerifierKey struct{}

func WithNarrationPreparedPackage(ctx context.Context, p NarrationPreparedPackageV1, verify NarrationPackageArchiveVerifier) context.Context {
	var cp NarrationPreparedPackageV1
	_ = json.Unmarshal(marshalJSON(p), &cp)
	return context.WithValue(context.WithValue(ctx, narrationPreparedPackageKey{}, cp), narrationArchiveVerifierKey{}, verify)
}

func narrationPackagePlanTx(ctx context.Context, tx pgx.Tx, p Principal, project string, in domain.NarrationPackageRequestV1, message string) (domain.NarrationPackagePlanV1, error) {
	var out domain.NarrationPackagePlanV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	request := domain.NarrationStepRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: message, BranchID: in.BranchID, ExpectedRevision: in.ExpectedRevision, SourceDigest: in.SourceDigest}
	s, e := narrationStepStateTx(ctx, tx, p, project, request)
	if e != nil {
		return out, e
	}
	accepted := s.Draft.AcceptedMix
	if accepted == nil {
		return out, narrationStepConflict("完整混音尚未明确采用")
	}
	receipt, e := scanNarrationStepReceipt(tx.QueryRow(ctx, `SELECT `+narrationStepColumns+` FROM narration_method_actions WHERE message_id=$1`, accepted.MessageID))
	if e != nil {
		return out, e
	}
	if receipt.State != "applied" || receipt.Request.Request.Operation.Kind != "mix-adopt" || receipt.Result.CommandID != accepted.CommandID || receipt.Request.Request.Operation.Mix.TakeID != accepted.TakeID || receipt.Request.Request.Operation.Mix.OperationID != accepted.OperationID || receipt.Request.Request.Operation.Mix.PlanDigest != accepted.PlanDigest {
		return out, narrationStepConflict("原混音缺少完整人工采用回执")
	}
	request.Operation = domain.NarrationStepOperationV1{Kind: "mix-adopt", Mix: receipt.Request.Request.Operation.Mix}
	x := &commandTx{ctx: ctx, tx: tx, p: p, c: domain.Command{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: in.BranchID, Scope: domain.Scope{EntityIDs: []string{s.Plan.OutputEntityID}}, ExpectedRevisions: map[string]int64{}}, changes: []domain.Change{}, revisions: map[string]int64{}, film: newFilmExecution("narration-package-check")}
	if e = x.narrationMixAdoption(request, s); e != nil {
		return out, e
	}
	take, e := x.load("take", accepted.TakeID, false)
	if e != nil {
		return out, e
	}
	if take["selected"] != true {
		return out, narrationStepConflict("当前采用已改变，请核对原混音")
	}
	var undone bool
	if e = tx.QueryRow(ctx, `SELECT undone_by IS NOT NULL FROM commands WHERE id=$1`, accepted.CommandID).Scan(&undone); e != nil {
		return out, e
	}
	if undone {
		return out, narrationStepConflict("原混音采用已撤销")
	}
	var proofRaw, pin []byte
	var assetID string
	e = tx.QueryRow(ctx, `SELECT a.proof,a.asset_id::text,g.pin FROM narration_method_audio_publications a JOIN narration_method_generations g ON g.operation_id=a.operation_id WHERE a.operation_id=$1 AND a.invocation_id=$2`, accepted.OperationID, in.InvocationID).Scan(&proofRaw, &assetID, &pin)
	if e != nil {
		return out, e
	}
	var proof NarrationAudioPublicationV1
	var f struct {
		Source struct {
			Subtitles domain.NarrationSubtitlePlanV1 `json:"subtitles"`
		} `json:"source"`
	}
	if json.Unmarshal(proofRaw, &proof) != nil || json.Unmarshal(pin, &f) != nil || ValidateNarrationAudioPublicationV1(proof) != nil {
		return out, narrationStepConflict("原混音与字幕证明不完整")
	}
	var speech *domain.SpeechDocument
	if s.Plan.Input.OutputMode == "dub" {
		row, e := x.load("speechDocument", s.Plan.SpeechDocumentID, false)
		if e != nil {
			return out, e
		}
		doc, e := decodeSpeech(row)
		if e != nil {
			return out, e
		}
		speech = &doc
	}
	files := []domain.NarrationPackageFileV1{{Path: "mix.wav", MIMEType: "audio/wav", SHA256: proof.SHA256, Size: proof.Size, AssetID: assetID}}
	textFile := func(name, mime, text string) {
		files = append(files, domain.NarrationPackageFileV1{Path: name, MIMEType: mime, SHA256: Hash(text), Size: int64(len([]byte(text))), Text: &text})
	}
	jsonFile := func(name string, v any) {
		raw, _ := json.MarshalIndent(v, "", "  ")
		textFile(name, "application/json", string(raw)+"\n")
	}
	textFile("subtitles.srt", "application/x-subrip", NarrationSubtitleSRT(f.Source.Subtitles))
	jsonFile("source.json", s.Plan.Source)
	if s.Plan.Source.Selection.Manuscript != nil {
		textFile("source.md", "text/markdown", s.Plan.Source.Selection.Manuscript.Text)
	} else {
		jsonFile("transcript-original.json", s.Draft.OriginalTranscript)
	}
	jsonFile("alignment.json", f.Source.Subtitles)
	jsonFile("subtitle-style.json", struct {
		Format string              `json:"format"`
		Notice string              `json:"notice"`
		Style  domain.CaptionStyle `json:"style"`
	}{"orafo-caption-style-v1", "SRT只含文字与时间，字体、位置与安全区在此独立清单中", f.Source.Subtitles.Style})
	readings := []domain.Row{}
	if speech != nil {
		for _, part := range speech.Segments {
			readings = append(readings, domain.Row{"sentenceId": part.ID, "displayText": part.Text, "reading": part.Reading, "voiceVersionId": part.VoiceVersionID})
		}
	}
	jsonFile("pronunciation.json", readings)
	jsonFile("editable.json", struct {
		Text   *domain.NarrationTextDraftV1 `json:"text"`
		Speech *domain.SpeechDocument       `json:"speech"`
	}{s.Draft.Text, speech})
	jsonFile("mix-plan.json", proof.Plan)
	jsonFile("audio-report.json", json.RawMessage(proof.Report))
	manifest := domain.NarrationPackageManifestV1{SchemaVersion: 1, Kind: "narration-audio-subtitle-package", InvocationID: in.InvocationID, Scope: s.Plan.Source.Scope, OutputKind: "audio-subtitle", SourceDigest: in.SourceDigest, AdoptedMix: *accepted, SubtitleDigest: f.Source.Subtitles.Digest, Files: []domain.NarrationPackageFileV1{}}
	for _, file := range files {
		file.Text = nil
		manifest.Files = append(manifest.Files, file)
	}
	jsonFile("manifest.json", manifest)
	out = domain.NarrationPackagePlanV1{SchemaVersion: 1, Kind: "narration-package-check", Request: in, Manifest: manifest, Files: files, ManifestSHA256: files[len(files)-1].SHA256, Ready: true}
	out.Digest = Hash(string(marshalJSON(out)))
	return out, domain.ValidateNarrationPackagePlanV1(out)
}
func (s *Store) PreviewNarrationPackage(ctx context.Context, p Principal, project string, in domain.NarrationPackageRequestV1) (domain.NarrationPackagePlanV1, error) {
	return s.previewNarrationPackageWithMessage(ctx, p, project, in, domain.NarrationMethodDerivedID(in.InvocationID, "preview", "package"))
}

// PrepareNarrationPackagePlanForStep retains the original local operation ID
// while rebuilding immutable bytes; it does not reserve or execute the command.
func (s *Store) PrepareNarrationPackagePlanForStep(ctx context.Context, p Principal, project string, step domain.NarrationStepRequestV1) (domain.NarrationPackagePlanV1, error) {
	in, e := narrationPackageInputForStep(step)
	if e != nil {
		return domain.NarrationPackagePlanV1{}, e
	}
	return s.previewNarrationPackageWithMessage(ctx, p, project, in, step.MessageID)
}
func (s *Store) previewNarrationPackageWithMessage(ctx context.Context, p Principal, project string, in domain.NarrationPackageRequestV1, message string) (domain.NarrationPackagePlanV1, error) {
	var out domain.NarrationPackagePlanV1
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockNarrationStep(ctx, tx, in.InvocationID); e != nil {
		return out, e
	}
	if _, e = storyStepProject(ctx, tx, p, project, in.BranchID); e != nil {
		return out, e
	}
	return narrationPackagePlanTx(ctx, tx, p, project, in, message)
}
func (x *commandTx) narrationPackageCommand(r domain.NarrationStepRequestV1, s narrationStepState) (domain.Command, error) {
	c := x.c
	a := r.Operation.Package
	staged, ok := x.ctx.Value(narrationPreparedPackageKey{}).(NarrationPreparedPackageV1)
	verify, _ := x.ctx.Value(narrationArchiveVerifierKey{}).(NarrationPackageArchiveVerifier)
	if !ok || verify == nil || a == nil || a.Validate() != nil {
		return c, domain.E("narration_package_unavailable", "固定包实际字节核验尚未连接")
	}
	current, e := narrationPackagePlanTx(x.ctx, x.tx, x.p, x.c.ProjectID, domain.NarrationPackageRequestV1{SchemaVersion: 1, InvocationID: r.InvocationID, BranchID: r.BranchID, ExpectedRevision: r.ExpectedRevision, SourceDigest: r.SourceDigest}, r.MessageID)
	if e != nil {
		return c, e
	}
	if src := staged.Plan.Manifest.SourceProject; src != nil {
		if staged.Source == nil {
			return c, narrationStepConflict("源工程缺少服务器原件投影")
		}
		material, err := narrationPackageMaterialTx(x.ctx, x.tx, x.p, x.c.ProjectID, current.Request, r.MessageID)
		if err != nil {
			return c, err
		}
		snapshotSHA, auditSHA, err := NarrationPackageSourceHashes(material)
		if err != nil {
			return c, err
		}
		if snapshotSHA != src.SnapshotSHA256 || auditSHA != src.AuditSHA256 || !sameTextRevisionJSON(marshalJSON(material), marshalJSON(staged.Source)) {
			return c, narrationStepConflict("源工程、原件或历史已变化，请重新核对原包")
		}
		current, err = domain.AttachNarrationPackageSourceProject(current, *src)
		if err != nil {
			return c, err
		}
	}
	if current.Digest != a.PlanDigest || !sameTextRevisionJSON(marshalJSON(current), marshalJSON(staged.Plan)) || domain.String(staged.Asset, "sha256") != a.ArchiveSHA256 || int64(domain.Number(staged.Asset, "size")) != a.ArchiveSize || domain.String(staged.Asset, "mime_type") != "application/zip" {
		return c, narrationStepConflict("原包内容或清单已改变")
	}
	if e = verify(x.ctx, x.p, staged.Asset, current); e != nil {
		return c, e
	}
	asset := domain.DecodeRow(staged.Asset)
	asset["id"] = domain.NarrationMethodDerivedID(c.CommandID, "asset", "package")
	c.Type = "asset.import"
	c.Scope = domain.Scope{EntityIDs: []string{s.Plan.OutputEntityID}}
	c.Payload = marshalJSON(domain.Row{"asset": asset, "take": domain.Row{"id": domain.NarrationMethodDerivedID(c.CommandID, "take", "package"), "entity_id": s.Plan.OutputEntityID, "asset_id": asset["id"], "label": "旁白与字幕固定结果包", "provenance": domain.Row{"kind": "narration-audio-subtitle-package", "invocationId": r.InvocationID, "planDigest": current.Digest, "manifestSHA256": current.ManifestSHA256}}})
	return c, nil
}
