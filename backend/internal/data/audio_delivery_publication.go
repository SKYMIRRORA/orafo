package data

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"orafo/internal/domain"

	"github.com/jackc/pgx/v5"
)

// This capability is process internal; no HTTP command can construct it.
// The accepted row remains the authority even if a caller alters this proof.
type AudioDeliveryPublication struct {
	ExportID, AttemptID, SHA256 string
	Size                        int64
	Plan                        domain.AudioRenderPlanV1
	Report                      json.RawMessage
}
type audioDeliveryPublicationKey struct{}

func WithAudioDeliveryPublication(ctx context.Context, p AudioDeliveryPublication) context.Context {
	b, _ := json.Marshal(p)
	var copy AudioDeliveryPublication
	_ = json.Unmarshal(b, &copy)
	return context.WithValue(ctx, audioDeliveryPublicationKey{}, copy)
}

func AudioDeliveryPublicationFromContext(ctx context.Context) (AudioDeliveryPublication, bool) {
	p, ok := ctx.Value(audioDeliveryPublicationKey{}).(AudioDeliveryPublication)
	return p, ok
}

// For delivery bindings: the same strict report check, without manufacturing
// an execution capability. Callers must separately verify accepted DB identity.
func ValidateAudioDeliveryReportV1(plan domain.AudioRenderPlanV1, raw json.RawMessage, sha string, size int64) error {
	return ValidateAudioDeliveryPublication(AudioDeliveryPublication{ExportID: "00000000-0000-4000-8000-000000000001", AttemptID: "00000000-0000-4000-8000-000000000002", Plan: plan, Report: raw, SHA256: sha, Size: size})
}

type audioPublicationReport struct {
	Kind           string                    `json:"kind"`
	SchemaVersion  int                       `json:"schemaVersion"`
	PlanDigest     string                    `json:"planDigest"`
	SnapshotDigest string                    `json:"snapshotDigest"`
	Profile        domain.AudioRenderProfile `json:"profile"`
	Output         struct {
		SHA256    string `json:"sha256"`
		Size      int64  `json:"size"`
		Codec     string `json:"codec"`
		Container string `json:"container"`
	} `json:"output"`
	SampleRate          int          `json:"sampleRate"`
	Channels            int          `json:"channels"`
	ChannelLayout       string       `json:"channelLayout"`
	BitsPerSample       int          `json:"bitsPerSample"`
	IntendedSamples     int64        `json:"intendedSamples"`
	DecodedSamples      int64        `json:"decodedSamples"`
	EncoderDelaySamples int64        `json:"encoderDelaySamples"`
	PaddingSamples      int64        `json:"paddingSamples"`
	DurationTick        int64        `json:"durationTick"`
	Timebase            int64        `json:"timebase"`
	SourceStreams       []domain.Row `json:"sourceStreams"`
	Loudness            struct {
		Version          string   `json:"version"`
		State            string   `json:"state"`
		Integrated       *float64 `json:"integratedLufs"`
		Range            *float64 `json:"loudnessRangeLu"`
		SamplePeak       *float64 `json:"samplePeakDbfs"`
		TruePeak         *float64 `json:"truePeakDbtp"`
		IntegratedStatus string   `json:"integratedStatus"`
		RangeStatus      string   `json:"rangeStatus"`
		PeakStatus       string   `json:"peakStatus"`
	} `json:"loudness"`
}

func ValidateAudioDeliveryPublication(p AudioDeliveryPublication) error {
	bad := func() error {
		return domain.E("audio_publication_invalid", "音频成品与固定计划或完整测量报告不一致")
	}
	if !domain.ValidID(p.ExportID) || !domain.ValidID(p.AttemptID) || !domain.ValidSHA256(p.SHA256) || p.Size <= 0 || p.Size > 1<<30 || len(p.Report) == 0 || len(p.Report) > 4<<20 || domain.ValidateAudioRenderPlanV1(p.Plan) != nil {
		return bad()
	}
	var r audioPublicationReport
	decoder := json.NewDecoder(bytes.NewReader(p.Report))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&r) != nil || !json.Valid(p.Report) {
		return bad()
	}
	var shape map[string]json.RawMessage
	_ = json.Unmarshal(p.Report, &shape)
	for _, key := range []string{"kind", "schemaVersion", "planDigest", "snapshotDigest", "profile", "output", "sampleRate", "channels", "channelLayout", "bitsPerSample", "intendedSamples", "decodedSamples", "encoderDelaySamples", "paddingSamples", "durationTick", "timebase", "sourceStreams", "loudness"} {
		if _, ok := shape[key]; !ok {
			return bad()
		}
	}
	var meterShape map[string]json.RawMessage
	_ = json.Unmarshal(shape["loudness"], &meterShape)
	for _, key := range []string{"version", "state", "integratedLufs", "loudnessRangeLu", "samplePeakDbfs", "truePeakDbtp", "integratedStatus", "rangeStatus", "peakStatus"} {
		if _, ok := meterShape[key]; !ok {
			return bad()
		}
	}
	o := p.Plan.Output
	if r.Kind != "audio-delivery-report" || r.SchemaVersion != 1 || r.PlanDigest != p.Plan.PlanDigest || r.SnapshotDigest != p.Plan.Scope.SnapshotDigest || r.Profile != p.Plan.ExecutionProfile || r.Output.SHA256 != p.SHA256 || r.Output.Size != p.Size || r.Output.Codec != "pcm_s24le" || r.Output.Container != "wav" || r.SampleRate != 48000 || r.Channels != 2 || r.ChannelLayout != "stereo" || r.BitsPerSample != 24 || r.IntendedSamples != o.AudioSampleCount || r.DecodedSamples != o.AudioSampleCount || r.EncoderDelaySamples != 0 || r.PaddingSamples != 0 || r.DurationTick != o.ProgramDurationTick || r.Timebase != 1000 || p.Size < o.AudioSampleCount*6+44 {
		return bad()
	}
	expected := []domain.Row{}
	for _, c := range p.Plan.Audio.Contributors {
		expected = append(expected, domain.Row{"usageId": c.UsageID, "assetId": c.SourceAssetID, "streamIndex": c.StreamIndex, "muted": c.Muted, "gainLinear": c.GainLinear})
	}
	if domain.RenderDigest(r.SourceStreams) != domain.RenderDigest(expected) {
		return bad()
	}
	l := r.Loudness
	if l.Version != p.Plan.ExecutionProfile.MeasurementVersion {
		return bad()
	}
	for _, v := range []*float64{l.Integrated, l.Range, l.SamplePeak, l.TruePeak} {
		if v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0)) {
			return bad()
		}
	}
	if l.State == "silent" {
		if l.Integrated != nil || l.Range != nil || l.SamplePeak != nil || l.TruePeak != nil || l.IntegratedStatus != "silent" || l.RangeStatus != "silent" || l.PeakStatus != "silent" {
			return bad()
		}
		return nil
	}
	if l.State != l.IntegratedStatus || l.PeakStatus != "measured" || l.SamplePeak == nil || l.TruePeak == nil || *l.SamplePeak > 0 || *l.TruePeak < -200 || *l.TruePeak > 20 || *l.TruePeak < *l.SamplePeak-.15 {
		return bad()
	}
	switch l.IntegratedStatus {
	case "measured":
		if l.Integrated == nil || o.AudioSampleCount < 19200 || *l.Integrated <= -69.95 {
			return bad()
		}
	case "too-short":
		if l.Integrated != nil || o.AudioSampleCount >= 19200 {
			return bad()
		}
	case "below-gate":
		if l.Integrated != nil || o.AudioSampleCount < 19200 {
			return bad()
		}
	default:
		return bad()
	}
	switch l.RangeStatus {
	case "measured":
		if l.Range == nil || *l.Range < 0 || *l.Range > 200 || l.Integrated == nil || o.AudioSampleCount < 144000 {
			return bad()
		}
	case "too-short":
		if l.Range != nil || o.AudioSampleCount >= 144000 {
			return bad()
		}
	case "below-gate":
		if l.Range != nil || l.Integrated != nil || o.AudioSampleCount < 144000 {
			return bad()
		}
	default:
		return bad()
	}
	return nil
}

func (s *Store) ClaimAudioDeliveryAttempt(ctx context.Context, id, attempt string) (bool, error) {
	if !domain.ValidID(id) || !domain.ValidID(attempt) {
		return false, domain.E("invalid_argument", "音频导出尝试身份无效")
	}
	tag, e := s.Pool.Exec(ctx, `UPDATE media_exports SET state='running',report=jsonb_build_object('executionAttempt',$2::text),error='',updated_at=now() WHERE id=$1 AND state IN ('queued','running') AND options->>'kind'='audio-render' AND options->>'schemaVersion'='1' AND options->>'mode'='final'`, id, attempt)
	return e == nil && tag.RowsAffected() == 1, e
}

func (s *Store) LoadAudioDeliveryExecution(ctx context.Context, id string) (domain.Snapshot, StoredAudioRenderOptionsV1, Principal, string, error) {
	var snap domain.Snapshot
	var opt StoredAudioRenderOptionsV1
	var p Principal
	var project, state, hash string
	var sb, ob []byte
	if !domain.ValidID(id) {
		return snap, opt, p, state, domain.E("invalid_argument", "音频任务身份无效")
	}
	e := s.Pool.QueryRow(ctx, `SELECT workspace_id,project_id,actor_id,state,request_hash,snapshot,options FROM media_exports WHERE id=$1`, id).Scan(&p.WorkspaceID, &project, &p.UserID, &state, &hash, &sb, &ob)
	if e != nil {
		return snap, opt, p, state, e
	}
	snap, e = domain.DecodeRenderSnapshot(sb)
	if e != nil || json.Unmarshal(ob, &opt) != nil || validateStoredAudioDelivery(snap, opt) != nil || opt.RequestIdentity.ID != id || opt.RequestIdentity.ActorID != p.UserID || opt.RenderPlan.Scope.WorkspaceID != p.WorkspaceID || opt.RenderPlan.Scope.ProjectID != project || hash != audioDeliveryRequestHash(opt.RequestIdentity) {
		return snap, opt, p, state, domain.E("audio_render_unavailable", "持久音频任务固定身份无效")
	}
	return snap, opt, p, state, nil
}

// A missed cancellation signal cannot defeat the transaction fence. This read
// only shortens the lifetime of FFmpeg when cancellation or revocation occurs.
func (s *Store) AudioDeliveryAttemptActive(ctx context.Context, id, attempt string) (bool, error) {
	var active bool
	e := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_exports e JOIN projects p ON p.id=e.project_id JOIN memberships m ON m.workspace_id=e.workspace_id AND m.user_id=e.actor_id WHERE e.id=$1 AND e.state='running' AND e.report->>'executionAttempt'=$2 AND e.options->>'kind'='audio-render' AND p.status<>'archived' AND m.disabled_at IS NULL AND m.role IN ('owner','editor'))`, id, attempt).Scan(&active)
	return active, e
}

// Exact attempt matching prevents a delayed failure from replacing a newer
// retry, cancellation or successful output. Pre-claim failures only affect queued rows.
func (s *Store) FinalizeAudioDeliveryAttempt(ctx context.Context, id, attempt, state, message string) error {
	if !domain.ValidID(id) || !domain.ValidID(attempt) || (state != "failed" && state != "cancelled") {
		return domain.E("invalid_argument", "音频导出终态参数无效")
	}
	if len(message) > 1800 {
		message = message[:1800]
	}
	_, e := s.Pool.Exec(ctx, `UPDATE media_exports SET state=$3,error=$4,updated_at=now() WHERE id=$1 AND options->>'kind'='audio-render' AND options->>'schemaVersion'='1' AND ((state='running' AND report->>'executionAttempt'=$2) OR (state='queued' AND COALESCE(report->>'executionAttempt','')=''))`, id, attempt, state, message)
	return e
}

func finishAudioDeliveryPublication(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) (bool, error) {
	proof, ok := ctx.Value(audioDeliveryPublicationKey{}).(AudioDeliveryPublication)
	if !ok {
		return false, nil
	}
	bad := func() (bool, error) {
		return false, domain.E("audio_attempt_superseded", "音频导出尝试或输入身份已失效，不能发布产物")
	}
	if ValidateAudioDeliveryPublication(proof) != nil || c.Type != "asset.import" || c.CorrelationID != "audio-delivery:"+proof.ExportID {
		return bad()
	}
	var workspace, project, actor, state, attempt, requestHash string
	var sb, ob []byte
	e := tx.QueryRow(ctx, `SELECT workspace_id,project_id,actor_id,state,COALESCE(report->>'executionAttempt',''),request_hash,snapshot,options FROM media_exports WHERE id=$1 FOR UPDATE`, proof.ExportID).Scan(&workspace, &project, &actor, &state, &attempt, &requestHash, &sb, &ob)
	if e != nil {
		return false, e
	}
	var opt StoredAudioRenderOptionsV1
	snap, e := domain.DecodeRenderSnapshot(sb)
	if e != nil || json.Unmarshal(ob, &opt) != nil || validateStoredAudioDelivery(snap, opt) != nil || state != "running" || attempt != proof.AttemptID || opt.RenderPlan.PlanDigest != proof.Plan.PlanDigest || opt.RequestIdentity.ID != proof.ExportID || opt.RequestIdentity.ActorID != actor || requestHash != audioDeliveryRequestHash(opt.RequestIdentity) || workspace != p.WorkspaceID || actor != p.UserID || project != c.ProjectID || opt.RenderPlan.Scope.BranchID != c.BranchID {
		return bad()
	}
	for _, source := range opt.RenderPlan.Sources {
		var valid bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM assets a JOIN projects p ON p.id=a.project_id WHERE a.id=$1 AND a.project_id=$2 AND a.workspace_id=$3 AND a.sha256=$4 AND a.size=$5 AND p.status<>'archived')`, source.AssetID, source.ProjectID, workspace, source.SHA256, source.Size).Scan(&valid)
		if e != nil {
			return false, e
		}
		if !valid {
			return bad()
		}
	}
	var body struct {
		Asset domain.Row `json:"asset"`
	}
	if json.Unmarshal(c.Payload, &body) != nil {
		return bad()
	}
	assetID := domain.String(body.Asset, "id")
	var valid bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM assets a JOIN projects p ON p.id=a.project_id WHERE a.id=$1 AND a.project_id=$2 AND a.workspace_id=$3 AND a.sha256=$4 AND a.size=$5 AND a.mime_type='audio/wav' AND COALESCE(a.width,0)=0 AND COALESCE(a.height,0)=0 AND a.duration_ms=$6 AND p.status<>'archived')`, assetID, project, workspace, proof.SHA256, proof.Size, proof.Plan.Output.ProgramDurationTick).Scan(&valid)
	if e != nil {
		return false, e
	}
	if !valid {
		return bad()
	}
	_, e = tx.Exec(ctx, `UPDATE media_exports SET state='succeeded',asset_id=$2,report=$3,error='',updated_at=now() WHERE id=$1`, proof.ExportID, assetID, proof.Report)
	return e == nil, e
}
