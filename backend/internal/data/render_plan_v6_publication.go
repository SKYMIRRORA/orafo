package data

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type RenderPublicationV6 struct {
	ExportID, AttemptID, SHA256 string
	Size                        int64
	Plan                        domain.RenderPlanV6
	Report                      json.RawMessage
}
type renderPublicationKeyV6 struct{}

func WithRenderPublicationV6(ctx context.Context, p RenderPublicationV6) context.Context {
	b, _ := json.Marshal(p)
	var copy RenderPublicationV6
	_ = json.Unmarshal(b, &copy)
	return context.WithValue(ctx, renderPublicationKeyV6{}, copy)
}

type renderPublicationReportV6 struct {
	DurationSeconds  float64                         `json:"durationSeconds"`
	Width            int                             `json:"width"`
	Height           int                             `json:"height"`
	Frames           int64                           `json:"frames"`
	PlaceholderCount int                             `json:"placeholderCount"`
	ClipIDs          []string                        `json:"clipIds"`
	AssetIDs         []string                        `json:"assetIds"`
	SnapshotRevision int64                           `json:"snapshotRevision"`
	Format           string                          `json:"format"`
	RenderPlan       domain.AudioPreviewPlan         `json:"renderPlan"`
	Toolchain        domain.RenderExecutionProfileV6 `json:"toolchain"`
	Output           struct {
		SHA256    string `json:"sha256"`
		Size      int64  `json:"size"`
		Codec     string `json:"codec"`
		Container string `json:"container"`
	} `json:"output"`
	Audio struct {
		PolicyVersion             string       `json:"policyVersion"`
		PolicyDigest              string       `json:"policyDigest"`
		SampleRate                int          `json:"sampleRate"`
		Channels                  int          `json:"channels"`
		IntendedSamples           int64        `json:"intendedSamples"`
		DecodedSamples            int64        `json:"decodedSamples"`
		EncoderDelaySamples       int64        `json:"encoderDelaySamples"`
		PaddingSamples            int64        `json:"paddingSamples"`
		ContributorUsageIDs       []string     `json:"contributorUsageIds"`
		SourceStreams             []domain.Row `json:"sourceStreams"`
		LimiterLatencyCompensated bool         `json:"limiterLatencyCompensated"`
	} `json:"audio"`
}

func ValidateRenderReportV6(p domain.RenderPlanV6, raw json.RawMessage, sha string, size int64) error {
	bad := func() error {
		return domain.E("render_publication_invalid", "V6产物与固定计划和完整测量报告不一致")
	}
	if domain.ValidateRenderPlanIdentityV6(p) != nil || !domain.ValidSHA256(sha) || size <= 0 || len(raw) == 0 || len(raw) > 4<<20 || !json.Valid(raw) {
		return bad()
	}
	var r renderPublicationReportV6
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil {
		return bad()
	}
	var shape map[string]json.RawMessage
	_ = json.Unmarshal(raw, &shape)
	for _, key := range []string{"durationSeconds", "width", "height", "frames", "placeholderCount", "clipIds", "assetIds", "snapshotRevision", "format", "renderPlan", "toolchain", "output", "audio"} {
		if _, ok := shape[key]; !ok {
			return bad()
		}
	}
	o := p.Output
	if r.RenderPlan != domain.RenderPlanSummaryV6(p) || domain.RenderDigest(r.Toolchain) != domain.RenderDigest(p.ExecutionProfile) || r.Output.SHA256 != sha || r.Output.Size != size || r.Output.Codec != "h264/aac" || r.Output.Container != "mp4" || r.Format != "mp4/h264/aac" || r.Width != o.Width || r.Height != o.Height || r.Frames != o.FrameCount || r.DurationSeconds != float64(o.OutputDurationTick)/1000 || r.SnapshotRevision != p.Scope.ProjectRevision || r.PlaceholderCount != len(p.Placeholders) {
		return bad()
	}
	clips, assets, contributors := []string{}, []string{}, []string{}
	streams := []domain.Row{}
	for _, u := range p.Usages {
		clips = append(clips, u.UsageID)
		assets = append(assets, u.AssetID)
	}
	for _, g := range p.Graphics {
		clips = append(clips, g.UsageID)
		assets = append(assets, domain.GraphicImageAssetIDsV1(g.Graphic)...)
	}
	for _, v := range p.Placeholders {
		clips = append(clips, v.UsageID)
	}
	for _, a := range p.Audio.Contributors {
		if !a.Muted {
			contributors = append(contributors, a.UsageID)
			streams = append(streams, domain.Row{"usageId": a.UsageID, "assetId": a.SourceAssetID, "streamIndex": a.StreamIndex})
		}
	}
	a := r.Audio
	if domain.RenderDigest(r.ClipIDs) != domain.RenderDigest(clips) || domain.RenderDigest(r.AssetIDs) != domain.RenderDigest(assets) || domain.RenderDigest(a.ContributorUsageIDs) != domain.RenderDigest(contributors) || domain.RenderDigest(a.SourceStreams) != domain.RenderDigest(streams) || a.PolicyVersion != p.Audio.PolicyVersion || a.PolicyDigest != p.Audio.PolicyDigest || a.SampleRate != 48000 || a.Channels != 2 || a.IntendedSamples != o.AudioSampleCount || a.DecodedSamples < a.IntendedSamples || a.DecodedSamples-a.IntendedSamples > 2048 || a.PaddingSamples != a.DecodedSamples-a.IntendedSamples || a.EncoderDelaySamples != 1024 || !a.LimiterLatencyCompensated {
		return bad()
	}
	return nil
}
func (s *Store) LoadRenderPlanExecutionV6(ctx context.Context, id string) (domain.Snapshot, StoredRenderOptionsV6, Principal, string, error) {
	var snap domain.Snapshot
	var opt StoredRenderOptionsV6
	var p Principal
	var project, state, hash string
	var sb, ob []byte
	if !ValidRenderIDV6(id) {
		return snap, opt, p, state, domain.E("invalid_argument", "V6导出身份无效")
	}
	e := s.Pool.QueryRow(ctx, `SELECT workspace_id,project_id,actor_id,state,request_hash,snapshot,options FROM media_exports WHERE id=$1`, id).Scan(&p.WorkspaceID, &project, &p.UserID, &state, &hash, &sb, &ob)
	if e != nil {
		return snap, opt, p, state, e
	}
	snap, e = domain.DecodeRenderSnapshot(sb)
	if e != nil || json.Unmarshal(ob, &opt) != nil || validateStoredRenderV6(snap, opt) != nil || opt.RenderPlan.Scope.WorkspaceID != p.WorkspaceID || opt.RenderPlan.Scope.ProjectID != project || hash != renderRequestHashV6(p.UserID, opt.RequestIdentity) {
		return snap, opt, p, state, domain.E("render_plan_unavailable", "持久V6任务固定身份无效")
	}
	return snap, opt, p, state, nil
}
func (s *Store) ClaimRenderAttemptV6(ctx context.Context, id, attempt string) (bool, error) {
	if !ValidRenderIDV6(id) || !ValidRenderIDV6(attempt) {
		return false, domain.E("invalid_argument", "V6尝试身份无效")
	}
	tag, e := s.Pool.Exec(ctx, `UPDATE media_exports SET state='running',report=jsonb_build_object('executionAttempt',$2::text),error='',updated_at=now() WHERE id=$1 AND state IN ('queued','running') AND options->>'kind'='render-plan-v6' AND options->>'schemaVersion'='6' AND options->>'mode' IN ('final','animatic')`, id, attempt)
	return e == nil && tag.RowsAffected() == 1, e
}
func (s *Store) RenderAttemptActiveV6(ctx context.Context, id, attempt string) (bool, error) {
	if !ValidRenderIDV6(id) || !ValidRenderIDV6(attempt) {
		return false, domain.E("invalid_argument", "V6尝试身份无效")
	}
	var active bool
	e := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_exports e JOIN projects p ON p.id=e.project_id JOIN memberships m ON m.workspace_id=e.workspace_id AND m.user_id=e.actor_id WHERE e.id=$1 AND e.state='running' AND e.report->>'executionAttempt'=$2 AND e.options->>'kind'='render-plan-v6' AND e.options->>'schemaVersion'='6' AND p.status<>'archived' AND m.disabled_at IS NULL AND m.role IN ('owner','editor'))`, id, attempt).Scan(&active)
	return active, e
}
func (s *Store) FinalizeRenderAttemptV6(ctx context.Context, id, attempt, state, message string) error {
	if !ValidRenderIDV6(id) || !ValidRenderIDV6(attempt) || (state != "failed" && state != "cancelled") {
		return domain.E("invalid_argument", "V6终态参数无效")
	}
	if len(message) > 1800 {
		message = message[:1800]
	}
	_, e := s.Pool.Exec(ctx, `UPDATE media_exports SET state=$3,error=$4,updated_at=now() WHERE id=$1 AND options->>'kind'='render-plan-v6' AND options->>'schemaVersion'='6' AND ((state='running' AND report->>'executionAttempt'=$2) OR (state='queued' AND COALESCE(report->>'executionAttempt','')=''))`, id, attempt, state, message)
	return e
}
func finishRenderPublicationV6(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) (bool, error) {
	proof, ok := ctx.Value(renderPublicationKeyV6{}).(RenderPublicationV6)
	if !ok {
		return finishAudioDeliveryPublication(ctx, tx, p, c)
	}
	bad := func() (bool, error) {
		return false, domain.E("render_attempt_superseded", "V6尝试或固定身份失效，不能发布产物")
	}
	if !ValidRenderIDV6(proof.ExportID) || !ValidRenderIDV6(proof.AttemptID) || ValidateRenderReportV6(proof.Plan, proof.Report, proof.SHA256, proof.Size) != nil || c.Type != "asset.import" || c.CorrelationID != "media-export:"+proof.ExportID {
		return bad()
	}
	var workspace, project, actor, state, attempt, hash string
	var sb, ob []byte
	e := tx.QueryRow(ctx, `SELECT workspace_id,project_id,actor_id,state,COALESCE(report->>'executionAttempt',''),request_hash,snapshot,options FROM media_exports WHERE id=$1 FOR UPDATE`, proof.ExportID).Scan(&workspace, &project, &actor, &state, &attempt, &hash, &sb, &ob)
	if e != nil {
		return false, e
	}
	var opt StoredRenderOptionsV6
	snap, e := domain.DecodeRenderSnapshot(sb)
	if e != nil || json.Unmarshal(ob, &opt) != nil || validateStoredRenderV6(snap, opt) != nil || state != "running" || attempt != proof.AttemptID || opt.RenderPlan.PlanDigest != proof.Plan.PlanDigest || hash != renderRequestHashV6(actor, opt.RequestIdentity) || workspace != p.WorkspaceID || actor != p.UserID || project != c.ProjectID || opt.RenderPlan.Scope.BranchID != c.BranchID {
		return bad()
	}
	for _, source := range opt.RenderPlan.Sources {
		var valid bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM assets a JOIN projects p ON p.id=a.project_id WHERE a.id=$1 AND a.project_id=$2 AND a.workspace_id=$3 AND a.sha256=$4 AND a.size=$5 AND a.mime_type=$6 AND p.status<>'archived')`, source.AssetID, source.ProjectID, workspace, source.SHA256, source.Size, source.MIMEType).Scan(&valid)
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
	asset := domain.String(body.Asset, "id")
	var valid bool
	o := proof.Plan.Output
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM assets a JOIN projects p ON p.id=a.project_id WHERE a.id=$1 AND a.project_id=$2 AND a.workspace_id=$3 AND a.sha256=$4 AND a.size=$5 AND a.mime_type='video/mp4' AND a.duration_ms=$6 AND a.width=$7 AND a.height=$8 AND p.status<>'archived')`, asset, project, workspace, proof.SHA256, proof.Size, o.OutputDurationTick, o.Width, o.Height).Scan(&valid)
	if e != nil {
		return false, e
	}
	if !valid {
		return bad()
	}
	_, e = tx.Exec(ctx, `UPDATE media_exports SET state='succeeded',asset_id=$2,report=$3,error='',updated_at=now() WHERE id=$1`, proof.ExportID, asset, proof.Report)
	return e == nil, e
}
