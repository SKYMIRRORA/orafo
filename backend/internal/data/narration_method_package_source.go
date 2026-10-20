package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Private server material; no source path or caller-built Snapshot is accepted.
type NarrationPackageMaterialV1 struct {
	Plan      domain.NarrationPackagePlanV1
	Snapshot  domain.Snapshot
	Audit     domain.Row
	CreatedAt string
}

func (s *Store) PreviewNarrationPackageMaterial(ctx context.Context, p Principal, project string, in domain.NarrationPackageRequestV1) (NarrationPackageMaterialV1, error) {
	return s.previewNarrationPackageMaterialWithMessage(ctx, p, project, in, domain.NarrationMethodDerivedID(in.InvocationID, "preview", "package"))
}
func narrationPackageInputForStep(step domain.NarrationStepRequestV1) (domain.NarrationPackageRequestV1, error) {
	if e := step.Validate(); e != nil {
		return domain.NarrationPackageRequestV1{}, e
	}
	if step.Operation.Kind != "package-publish" {
		return domain.NarrationPackageRequestV1{}, domain.E("narration_package_invalid", "只允许准备原成包操作")
	}
	return domain.NarrationPackageRequestV1{SchemaVersion: 1, InvocationID: step.InvocationID, BranchID: step.BranchID, ExpectedRevision: step.ExpectedRevision, SourceDigest: step.SourceDigest}, nil
}
func (s *Store) PrepareNarrationPackageMaterialForStep(ctx context.Context, p Principal, project string, step domain.NarrationStepRequestV1) (NarrationPackageMaterialV1, error) {
	in, e := narrationPackageInputForStep(step)
	if e != nil {
		return NarrationPackageMaterialV1{}, e
	}
	return s.previewNarrationPackageMaterialWithMessage(ctx, p, project, in, step.MessageID)
}
func (s *Store) previewNarrationPackageMaterialWithMessage(ctx context.Context, p Principal, project string, in domain.NarrationPackageRequestV1, message string) (NarrationPackageMaterialV1, error) {
	var out NarrationPackageMaterialV1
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
	return narrationPackageMaterialTx(ctx, tx, p, project, in, message)
}

func narrationPackageMaterialTx(ctx context.Context, tx pgx.Tx, p Principal, project string, in domain.NarrationPackageRequestV1, message string) (NarrationPackageMaterialV1, error) {
	var out NarrationPackageMaterialV1
	var e error
	out.Plan, e = narrationPackagePlanTx(ctx, tx, p, project, in, message)
	if e != nil {
		return out, e
	}
	request := domain.NarrationStepRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: message, BranchID: in.BranchID, ExpectedRevision: in.ExpectedRevision, SourceDigest: in.SourceDigest}
	state, e := narrationStepStateTx(ctx, tx, p, project, request)
	if e != nil {
		return out, e
	}
	var proofRaw, pinRaw []byte
	e = tx.QueryRow(ctx, `SELECT a.proof,g.pin FROM narration_method_audio_publications a JOIN narration_method_generations g ON g.operation_id=a.operation_id WHERE a.operation_id=$1 AND a.invocation_id=$2`, state.Draft.AcceptedMix.OperationID, in.InvocationID).Scan(&proofRaw, &pinRaw)
	if e != nil {
		return out, e
	}
	var proof NarrationAudioPublicationV1
	var frozen struct {
		Source struct {
			Subtitles domain.NarrationSubtitlePlanV1 `json:"subtitles"`
		} `json:"source"`
	}
	if json.Unmarshal(proofRaw, &proof) != nil || json.Unmarshal(pinRaw, &frozen) != nil || ValidateNarrationAudioPublicationV1(proof) != nil {
		return out, narrationStepConflict("固定声音和字幕原件不可核对")
	}
	all, e := snapshotWithUseRecords(ctx, tx, project, false, in.BranchID)
	if e != nil {
		return out, e
	}
	// Start from the *rendered* layer projection. Current project timeline is never used.
	raw, e := json.Marshal(proof.Plan.Projection)
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(raw, &out.Snapshot); e != nil {
		return out, e
	}
	snap := &out.Snapshot
	snap.Project.Kind = "audio"
	snap.Project.Description = ""
	snap.Project.Tags = []string{}
	snap.Timeline["frameRate"] = all.Timeline["frameRate"]
	snap.Timeline["name"] = "固定混音可编辑时间线"
	// Render projections deliberately have no editor names/sortOrder. Derive
	// those presentation fields from the original frozen layer ordering only.
	if len(snap.Tracks) != len(proof.Plan.Choices.Layers) {
		return out, narrationStepConflict("固定混音轨道与原分层不一致")
	}
	for i, layer := range proof.Plan.Choices.Layers {
		track := snap.Tracks[i]
		if domain.String(track, "id") != domain.NarrationMethodDerivedID(in.InvocationID, "audio-projection-track", layer.Role) {
			return out, narrationStepConflict("固定混音轨道身份不一致")
		}
		track["name"] = map[string]string{"primary": "主声音", "original": "原声", "music": "背景音乐"}[layer.Role]
		track["sortOrder"] = i
	}
	snap.Brief = domain.DecodeRow(all.Brief)
	snap.Brief["document"] = domain.BriefDocument{SchemaVersion: 1, Facts: []domain.BriefFact{}, Constraints: []domain.GoalConstraint{}, Questions: []domain.OpenQuestion{}, Deliverables: []domain.DeliverableRequirement{}}
	for _, key := range []string{"goal", "audience", "channel", "aspectRatio", "style"} {
		snap.Brief[key] = ""
	}
	snap.Brief["durationSeconds"] = 0
	snap.Brief["deliverables"] = []any{}
	snap.BoardItems = []domain.Row{}
	snap.Relations = []domain.Row{}
	snap.Constraints = []domain.Row{}
	snap.History = []domain.Row{}
	snap.Reviews = []domain.Row{}
	snap.Comments = []domain.Row{}
	snap.Checkpoints = []domain.Row{}
	keepTakes := map[string]bool{state.Draft.AcceptedMix.TakeID: true}
	for _, layer := range proof.Plan.Choices.Layers {
		keepTakes[layer.Source.TakeID] = true
	}
	if src := state.Plan.Source.Media; src != nil {
		keepTakes[src.TakeID] = true
	}
	keepTranscripts := map[string]int64{}
	for _, track := range frozen.Source.Subtitles.Tracks {
		keepTakes[track.TakeID] = true
		keepTranscripts[track.Transcript.ID] = track.Transcript.Revision
	}
	if original := state.Draft.OriginalTranscript; original != nil {
		keepTakes[original.Source.TakeID] = true
		if _, ok := keepTranscripts[original.ID]; !ok {
			keepTranscripts[original.ID] = 0
		}
	}
	snap.Transcripts = []domain.Row{}
	for _, tr := range all.Transcripts {
		if revision, ok := keepTranscripts[domain.String(tr, "id")]; ok {
			if revision != 0 && int64(domain.Number(tr, "revision")) != revision {
				return out, narrationStepConflict("原字幕修订已变化")
			}
			snap.Transcripts = append(snap.Transcripts, tr)
		}
	}
	if len(snap.Transcripts) != len(keepTranscripts) {
		return out, narrationStepConflict("源工程转录原件缺失")
	}
	snap.Takes = []domain.Row{}
	keepEntities := map[string]bool{}
	for _, take := range all.Takes {
		if keepTakes[domain.String(take, "id")] {
			snap.Takes = append(snap.Takes, take)
			keepEntities[domain.String(take, "entityId")] = true
		}
	}
	if len(snap.Takes) != len(keepTakes) {
		return out, narrationStepConflict("源工程原始声音版本缺失")
	}
	snap.Entities = []domain.Row{}
	for _, entity := range all.Entities {
		if keepEntities[domain.String(entity, "id")] {
			snap.Entities = append(snap.Entities, entity)
		}
	}
	if len(snap.Entities) != len(keepEntities) {
		return out, narrationStepConflict("源工程原始声音对象缺失")
	}
	// The chosen subtitle plan is already human-checked. Captions are independent,
	// editable rows: source ASR/acceptance remains in audit, not a new approval.
	snap.Captions = []domain.Row{}
	for _, cue := range frozen.Source.Subtitles.Cues {
		id := domain.NarrationMethodDerivedID(in.InvocationID, "source-caption", cue.TranscriptID+":"+cue.SegmentID+":"+cue.SentenceID)
		snap.Captions = append(snap.Captions, domain.Row{"id": id, "workspaceId": p.WorkspaceID, "projectId": project, "branchId": in.BranchID, "revision": in.ExpectedRevision, "timelineId": snap.Project.TimelineID, "startTick": cue.StartTick, "endTick": cue.EndTick, "timebase": 1000, "text": cue.Text, "style": frozen.Source.Subtitles.Style})
	}
	snap.Assets = all.Assets
	var summary domain.DeliverySourceSummary
	*snap, summary, e = DeliverySourceProject(*snap)
	if e != nil {
		return out, e
	}
	ids := []domain.AssetUseIdentity{}
	keepAssets := map[string]bool{}
	for _, asset := range snap.Assets {
		id := domain.String(asset, "id")
		keepAssets[id] = true
		ids = append(ids, domain.AssetUseIdentity{AssetID: id, SHA256: domain.String(asset, "sha256"), Size: int64(domain.Number(asset, "size"))})
	}
	snap.AssetMetadata = []domain.Row{}
	for _, metadata := range all.AssetMetadata {
		if keepAssets[domain.String(metadata, "assetId")] {
			snap.AssetMetadata = append(snap.AssetMetadata, metadata)
		}
	}
	snap.AssetUseRecords, e = LoadAssetUseRecords(ctx, tx, p, project, ids, false)
	if e != nil {
		return out, e
	}
	if _, e = ValidateArchiveGraph(*snap); e != nil {
		return out, e
	}
	var revisions, actions json.RawMessage
	e = tx.QueryRow(ctx, `SELECT coalesce(jsonb_agg(snapshot ORDER BY revision),'[]'::jsonb) FROM narration_method_revisions WHERE invocation_id=$1 AND revision<=$2`, in.InvocationID, in.ExpectedRevision).Scan(&revisions)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT coalesce(jsonb_agg(receipt ORDER BY recorded_at,message_id),'[]'::jsonb) FROM narration_method_actions WHERE invocation_id=$1 AND state IN('applied','rejected') AND message_id<>$2`, in.InvocationID, message).Scan(&actions)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"') FROM narration_method_invocations WHERE invocation_id=$1`, in.InvocationID).Scan(&out.CreatedAt)
	if e != nil {
		return out, e
	}
	out.Audit = domain.Row{"kind": "orafo-narration-fixed-mix-source", "schemaVersion": 1, "invocationId": in.InvocationID, "source": state.Plan.Source, "originalTranscript": state.Draft.OriginalTranscript, "workspace": json.RawMessage(state.DraftRaw), "mix": proof, "subtitles": frozen.Source.Subtitles, "methodRevisions": revisions, "methodActions": actions, "assetSummary": summary, "projection": "Only fixed audio layers, original assets, associated transcription and separately editable subtitles. Original project is unchanged.", "approvalPolicy": "Source human checks are historical evidence. Import creates a new lineage and no new approval."}
	return out, nil
}

func NarrationPackageSourceHashes(v NarrationPackageMaterialV1) (string, string, error) {
	a, e := json.Marshal(v.Snapshot)
	if e != nil {
		return "", "", e
	}
	b, e := json.Marshal(v.Audit)
	if e != nil {
		return "", "", e
	}
	return Hash(string(a)), Hash(string(b)), nil
}
