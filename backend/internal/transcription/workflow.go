// Package transcription owns durable ASR dispatch and immutable receipts. A
// Temporal retry can recover a saved response, but can never repeat a paid POST.
package transcription

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

const TaskQueue = "orafo-transcription"
const WorkflowName = "orafo.transcription.v1"

type Provider interface {
	Transcribe(context.Context, gateway.TranscriptionInput) (gateway.Transcript, error)
	ValidateTranscription(gateway.TranscriptionInput) error
}
type Activities struct {
	Store     *data.Store
	Assets    *assets.Service
	Gateway   Provider
	SpoolRoot string
	Meter     providerMeter
}
type providerMeter interface {
	AdmitProvider(ctx context.Context, workspace, action, slot string) error
	EndProvider(ctx context.Context, workspace, action, slot string) error
	ReserveProvider(ctx context.Context, workspace, operationID string, quote pricelist.Quote) error
	FinishProvider(ctx context.Context, workspace, operationID, outcome string, actual int64) error
}

var activeMeter providerMeter

func UseMeter(m providerMeter) { activeMeter = m }

func (a *Activities) releaseTranscription(ctx context.Context, j Job) {
	if a.Meter == nil {
		return
	}
	_ = a.Meter.FinishProvider(ctx, j.WorkspaceID, j.ID, "released", 0)
	_ = a.Meter.EndProvider(ctx, j.WorkspaceID, "transcription", j.ID)
}

type Job struct {
	ID          string
	WorkspaceID string
	ProjectID   string
	BranchID    string
	ActorID     string
	State       string
	Language    string
	Granularity string
	Source      domain.TranscriptSource
	Receipt     *gateway.Transcript
}

func Register(w worker.Worker, s *data.Store, a *assets.Service, g Provider) {
	v := &Activities{Store: s, Assets: a, Gateway: g, SpoolRoot: filepath.Join(a.Root, "transcription-spool"), Meter: activeMeter}
	w.RegisterWorkflowWithOptions(Workflow, workflow.RegisterOptions{Name: WorkflowName})
	w.RegisterActivityWithOptions(v.Execute, activity.RegisterOptions{Name: "TranscriptionExecute"})
}
func Workflow(ctx workflow.Context, id string) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 12 * time.Minute, HeartbeatTimeout: 30 * time.Second, WaitForCancellation: true, RetryPolicy: &temporal.RetryPolicy{InitialInterval: time.Second, MaximumInterval: 30 * time.Second, MaximumAttempts: 5}})
	for {
		err := workflow.ExecuteActivity(ctx, "TranscriptionExecute", id).Get(ctx, nil)
		var paused *temporal.ApplicationError
		if !errors.As(err, &paused) || (paused.Type() != "NarrationMethodPaused" && paused.Type() != "SeriesMethodPaused") {
			return err
		}
		// Only a server-verified domain parent can pause this original job.
		// Its claim has not committed and no ASR request has been sent. Resume
		// repeats the same job's authorization and frozen-source checks.
		if err = workflow.Sleep(ctx, 2*time.Second); err != nil {
			return err
		}
	}
}
func (a *Activities) job(ctx context.Context, id string) (Job, error) {
	var j Job
	var source, receipt []byte
	e := a.Store.Pool.QueryRow(ctx, `SELECT id,workspace_id,project_id,branch_id,actor_id,state,language,granularity,source,receipt FROM transcription_jobs WHERE id=$1`, id).Scan(&j.ID, &j.WorkspaceID, &j.ProjectID, &j.BranchID, &j.ActorID, &j.State, &j.Language, &j.Granularity, &source, &receipt)
	if e != nil {
		return j, e
	}
	if e = json.Unmarshal(source, &j.Source); e != nil {
		return j, e
	}
	if len(receipt) > 0 && string(receipt) != "null" {
		var r gateway.Transcript
		if e = json.Unmarshal(receipt, &r); e != nil {
			return j, e
		}
		j.Receipt = &r
	}
	return j, nil
}
func (a *Activities) authorize(ctx context.Context, j Job) (data.Principal, error) {
	p := data.Principal{WorkspaceID: j.WorkspaceID, UserID: j.ActorID}
	e := a.Store.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, j.WorkspaceID, j.ActorID).Scan(&p.Role)
	if e != nil || !(p.Role == "owner" || p.Role == "editor") {
		return p, domain.E("forbidden", "转录发起人的编辑权限已撤销")
	}
	return p, a.Store.CheckProject(ctx, p, j.ProjectID)
}
func (a *Activities) setFailure(ctx context.Context, id, state, code, message string) error {
	_, e := a.Store.Pool.Exec(ctx, `UPDATE transcription_jobs SET state=$2,error_code=$3,error_message=$4,updated_at=now() WHERE id=$1 AND state NOT IN ('ready','receipt_saved')`, id, state, code, message)
	return e
}
func (a *Activities) Execute(ctx context.Context, id string) error {
	if !domain.ValidID(id) {
		return temporal.NewNonRetryableApplicationError("invalid job id", "TranscriptionInvalid", nil)
	}
	// Test code may invoke Execute outside Temporal; only production execution heartbeats.
	done := make(chan struct{})
	defer close(done)
	if activity.IsActivity(ctx) {
		go func() {
			t := time.NewTicker(5 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-done:
					return
				case <-ctx.Done():
					return
				case <-t.C:
					activity.RecordHeartbeat(ctx, "transcription receipt tracking")
				}
			}
		}()
	}
	j, e := a.job(ctx, id)
	if e != nil {
		return e
	}
	if j.State == "ready" || j.State == "failed" || j.State == "cancelled" {
		return nil
	}
	if e = os.MkdirAll(a.SpoolRoot, 0700); e != nil {
		return e
	}
	receiptPath := filepath.Join(a.SpoolRoot, id+".json")
	if j.Receipt == nil {
		if b, err := os.ReadFile(receiptPath); err == nil {
			var receipt gateway.Transcript
			if json.Unmarshal(b, &receipt) == nil && receipt.ProviderRequestID != "" {
				j.Receipt = &receipt
			}
		}
	}
	if j.Receipt != nil {
		return a.publish(ctx, j, *j.Receipt)
	}
	if j.State == "dispatching" || j.State == "unknown_outcome" {
		return a.setFailure(ctx, id, "unknown_outcome", "PROVIDER_OUTCOME_UNKNOWN", "未找到完整回执；不会重新发送音频。请保留任务并核验原回执。")
	}
	p, e := a.authorize(ctx, j)
	if e != nil {
		return a.setFailure(ctx, id, "failed", "AUTH_REVOKED", e.Error())
	}
	input, e := a.prepare(ctx, p, j)
	if e != nil {
		return a.setFailure(ctx, id, "failed", "SOURCE_PREPARATION_FAILED", e.Error())
	}
	if e = a.Gateway.ValidateTranscription(input); e != nil {
		return a.setFailure(ctx, id, "failed", "CAPABILITY_UNAVAILABLE", e.Error())
	}
	if e = a.checkModelAdmission(ctx); e != nil {
		return a.setFailure(ctx, id, "failed", "MODEL_NOT_ADMITTED", e.Error())
	}
	var quoted pricelist.Quote
	if a.Meter != nil {
		if err := a.Meter.AdmitProvider(ctx, j.WorkspaceID, "transcription", j.ID); err != nil {
			return a.setFailure(ctx, id, "failed", "RATE_LIMITED", err.Error())
		}
		_, model := a.transcriptionModelIdentity()
		var err error
		quoted, err = pricelist.QuoteCall(pricelist.Call{Modality: "asr", Model: model, DurationSeconds: int((input.DurationMillis + 999) / 1000)})
		if err != nil {
			_ = a.Meter.EndProvider(ctx, j.WorkspaceID, "transcription", j.ID)
			return a.setFailure(ctx, id, "failed", "PRICE_UNAVAILABLE", "识别还没有公开单价，这次不会发给供应商")
		}
		if err = a.Meter.ReserveProvider(ctx, j.WorkspaceID, j.ID, quoted); err != nil {
			_ = a.Meter.EndProvider(ctx, j.WorkspaceID, "transcription", j.ID)
			return a.setFailure(ctx, id, "failed", "CREDITS_INSUFFICIENT", err.Error())
		}
	}
	if e = a.checkModelAdmission(ctx); e != nil {
		a.releaseTranscription(ctx, j)
		return a.setFailure(ctx, id, "failed", "MODEL_NOT_ADMITTED", e.Error())
	}
	// The claim and source recheck happen while holding the project and membership
	// locks. A restart after this commit is uncertain even if no POST was sent.
	if e = a.claim(ctx, j); e != nil {
		if errors.Is(e, errAlreadyClaimed) {
			return a.Execute(ctx, id)
		}
		var de *domain.Error
		if errors.As(e, &de) && de.Code == "narration_method_paused" {
			a.releaseTranscription(ctx, j)
			return temporal.NewNonRetryableApplicationError(de.Message, "NarrationMethodPaused", e)
		}
		if errors.As(e, &de) && de.Code == "series_method_paused" {
			a.releaseTranscription(ctx, j)
			return temporal.NewNonRetryableApplicationError(de.Message, "SeriesMethodPaused", e)
		}
		if errors.As(e, &de) && de.Code == "project_production_paused" {
			a.releaseTranscription(ctx, j)
			return a.setFailure(ctx, id, "failed", "PROJECT_PRODUCTION_PAUSED", "项目已暂停，此任务尚未派发；恢复后请核对源范围并明确建立新任务。")
		}
		a.releaseTranscription(ctx, j)
		return a.setFailure(ctx, id, "failed", "SOURCE_CHANGED", e.Error())
	}
	var receipt gateway.Transcript
	callErr := a.checkModelAdmission(ctx)
	if callErr == nil {
		receipt, callErr = a.Gateway.Transcribe(ctx, input)
	}
	if a.Meter != nil && quoted.Credits > 0 {
		outcome := "settled"
		if callErr != nil {
			outcome = "held"
			var priced *gateway.Error
			if errors.As(callErr, &priced) && (priced.Certainty == "not_dispatched" || priced.Certainty == "confirmed_failed") {
				outcome = "released"
			}
		}
		_ = a.Meter.FinishProvider(ctx, j.WorkspaceID, j.ID, outcome, quoted.Credits)
		_ = a.Meter.EndProvider(ctx, j.WorkspaceID, "transcription", j.ID)
	}
	finalCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if callErr != nil {
		state := "unknown_outcome"
		code := "PROVIDER_OUTCOME_UNKNOWN"
		var ge *gateway.Error
		if errors.As(callErr, &ge) {
			code = ge.Code
			if ge.Certainty == "not_dispatched" || ge.Certainty == "confirmed_failed" {
				state = "failed"
			}
		}
		return a.setFailure(finalCtx, id, state, code, callErr.Error())
	}
	// Atomic durable spool survives database outages after a complete paid receipt.
	raw, e := json.Marshal(receipt)
	if e != nil {
		return e
	}
	tmp := receiptPath + ".partial"
	f, e := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(raw)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if e = os.Rename(tmp, receiptPath); e != nil {
		return e
	}
	return a.publish(finalCtx, j, receipt)
}

var errAlreadyClaimed = errors.New("transcription dispatch already claimed")

func (a *Activities) claim(ctx context.Context, j Job) error {
	tx, e := a.Store.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	fixedNarration, e := data.LockNarrationTranscriptionTx(ctx, tx, j.ID)
	if e != nil {
		return e
	}
	fixedSeries, e := data.LockSeriesTranscriptionTx(ctx, tx, j.ID)
	if e != nil {
		return e
	}
	var role string
	if e = data.CheckProjectProductionAllowedTx(ctx, tx, j.WorkspaceID, j.ProjectID); e != nil {
		return e
	}
	e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, j.WorkspaceID, j.ActorID).Scan(&role)
	if e != nil || !(role == "owner" || role == "editor") {
		return domain.E("forbidden", "转录权限已撤销")
	}
	var entityRev, takeRev int64
	var assetID, hash string
	e = tx.QueryRow(ctx, `SELECT e.revision,t.revision,t.asset_id,a.sha256 FROM creative_entities e JOIN takes t ON t.entity_id=e.id JOIN assets a ON a.id=t.asset_id WHERE e.id=$1 AND t.id=$2 AND e.project_id=$3 AND e.branch_id=$4`, j.Source.EntityID, j.Source.TakeID, j.ProjectID, j.BranchID).Scan(&entityRev, &takeRev, &assetID, &hash)
	if e != nil {
		return domain.E("source_unavailable", "转录源已删除或不可访问")
	}
	if (!fixedNarration && !fixedSeries && (entityRev != j.Source.EntityRevision || takeRev != j.Source.TakeRevision)) || assetID != j.Source.AssetID || hash != j.Source.SHA256 {
		return domain.E("source_changed", "转录源在派发前发生修改，请检查后创建新任务")
	}
	tag, e := tx.Exec(ctx, `UPDATE transcription_jobs SET state='dispatching',request_started_at=now(),updated_at=now() WHERE id=$1 AND request_started_at IS NULL AND state IN ('queued','preparing')`, j.ID)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return errAlreadyClaimed
	}
	return tx.Commit(ctx)
}
func (a *Activities) prepare(ctx context.Context, p data.Principal, j Job) (gateway.TranscriptionInput, error) {
	input := gateway.TranscriptionInput{OperationID: j.ID, FileName: "source-range.wav", MIME: "audio/wav", DurationMillis: j.Source.EndTick - j.Source.StartTick, Language: j.Language, Granularity: j.Granularity}
	path, e := a.Assets.Resolve(ctx, p, j.Source.AssetID)
	if e != nil {
		return input, e
	}
	file, e := os.Open(path)
	if e != nil {
		return input, e
	}
	h := sha256.New()
	_, e = io.Copy(h, file)
	file.Close()
	if e != nil {
		return input, e
	}
	if hex.EncodeToString(h.Sum(nil)) != j.Source.SHA256 {
		return input, domain.E("source_changed", "原件校验和与固定来源不一致")
	}
	output := filepath.Join(a.SpoolRoot, j.ID+".wav")
	filter := fmt.Sprintf("atrim=start=%.3f:end=%.3f,asetpts=PTS-STARTPTS", float64(j.Source.StartTick)/1000, float64(j.Source.EndTick)/1000)
	command := os.Getenv("ORAFO_FFMPEG")
	if command == "" {
		command = "ffmpeg"
	}
	cmd := exec.CommandContext(ctx, command, "-nostdin", "-y", "-v", "error", "-i", path, "-map", "0:a:0", "-af", filter, "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", output)
	if e = cmd.Run(); e != nil {
		return input, domain.E("source_unavailable", "原件没有可解码音轨，或音轨提取失败")
	}
	input.Data, e = os.ReadFile(output)
	if e != nil {
		return input, e
	}
	if len(input.Data) > 50<<20 {
		return input, domain.E("source_too_large", "处理后的音轨超过转录上限")
	}
	return input, nil
}

func DocumentFromReceipt(j Job, r gateway.Transcript) (domain.TranscriptDocument, error) {
	d := domain.TranscriptDocument{SchemaVersion: 1, Language: j.Language, Granularity: j.Granularity, Segments: []domain.TranscriptSegment{}, Speakers: []domain.TranscriptSpeaker{}}
	speakers := map[string]bool{}
	ids := map[int]bool{}
	ns, e := uuid.Parse(j.ID)
	if e != nil {
		return d, e
	}
	for _, v := range r.Segments {
		if ids[v.ID] || math.IsNaN(v.Start) || math.IsNaN(v.End) || math.IsInf(v.Start, 0) || math.IsInf(v.End, 0) {
			return d, domain.E("alignment_invalid", "供应商句段身份或时间无效")
		}
		ids[v.ID] = true
		start, end := j.Source.StartTick+int64(math.Round(v.Start*1000)), j.Source.StartTick+int64(math.Round(v.End*1000))
		if start < j.Source.StartTick || end > j.Source.EndTick || end <= start {
			return d, domain.E("range_invalid", "供应商时间超出固定源范围，未自动截断")
		}
		speaker := v.Speaker
		if speaker == "" {
			speaker = "unknown"
		}
		speakers[speaker] = true
		d.Segments = append(d.Segments, domain.TranscriptSegment{ID: uuid.NewSHA1(ns, []byte("segment:"+strconv.Itoa(v.ID))).String(), StartTick: start, EndTick: end, Text: v.Text, SpeakerID: speaker, Confidence: nil, Alignment: "provider"})
	}
	sort.SliceStable(d.Segments, func(i, j int) bool { return d.Segments[i].StartTick < d.Segments[j].StartTick })
	keys := []string{}
	for key := range speakers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for i, key := range keys {
		d.Speakers = append(d.Speakers, domain.TranscriptSpeaker{ID: key, Label: fmt.Sprintf("说话人 %d", i+1), Confirmed: false})
	}
	return d, nil
}
func (a *Activities) publish(ctx context.Context, j Job, r gateway.Transcript) error {
	raw, e := json.Marshal(r)
	if e != nil {
		return e
	}
	// Receipt is retained regardless of current edit permissions; it is not adoption.
	_, e = a.Store.Pool.Exec(ctx, `UPDATE transcription_jobs SET receipt=$2,provider_request_id=$3,state='receipt_saved',updated_at=now() WHERE id=$1 AND state<>'ready'`, j.ID, raw, r.ProviderRequestID)
	if e != nil {
		return e
	}
	d, e := DocumentFromReceipt(j, r)
	if e != nil {
		_, saveErr := a.Store.Pool.Exec(ctx, `UPDATE transcription_jobs SET error_code='ALIGNMENT_INVALID',error_message=$2 WHERE id=$1`, j.ID, e.Error())
		return saveErr
	}
	if _, e = a.authorize(ctx, j); e != nil {
		_, saveErr := a.Store.Pool.Exec(ctx, `UPDATE transcription_jobs SET error_code='AUTH_REVOKED',error_message=$2 WHERE id=$1`, j.ID, e.Error())
		return saveErr
	}
	tx, e := a.Store.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	// Recheck under locks so a concurrent membership revocation cannot slip
	// between authorization and publication of the editable transcript.
	var projectID, role string
	if e = tx.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1 AND workspace_id=$2 FOR SHARE`, j.ProjectID, j.WorkspaceID).Scan(&projectID); e != nil {
		return e
	}
	if e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, j.WorkspaceID, j.ActorID).Scan(&role); e != nil || !(role == "owner" || role == "editor") {
		return domain.E("forbidden", "归档前编辑权限已撤销，原回执保留")
	}
	var state string
	if e = tx.QueryRow(ctx, `SELECT state FROM transcription_jobs WHERE id=$1 FOR UPDATE`, j.ID).Scan(&state); e != nil {
		return e
	}
	if state == "ready" {
		return nil
	}
	document, _ := json.Marshal(d)
	source, _ := json.Marshal(j.Source)
	_, e = tx.Exec(ctx, `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document,original_document) VALUES($1,$2,$3,$4,$5,$6,$6) ON CONFLICT(id) DO NOTHING`, j.ID, j.WorkspaceID, j.ProjectID, j.BranchID, source, document)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO transcript_revisions(id,transcript_id,workspace_id,project_id,branch_id,transcript_revision,document,actor_id,reason) VALUES($1,$2,$3,$4,$5,1,$6,$7,'原始供应商转录（待校正）') ON CONFLICT(transcript_id,transcript_revision) DO NOTHING`, domain.ID(), j.ID, j.WorkspaceID, j.ProjectID, j.BranchID, document, j.ActorID)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE transcription_jobs SET state='ready',error_code='',error_message='',updated_at=now() WHERE id=$1`, j.ID)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func Dispatch(ctx context.Context, s *data.Store, tc client.Client) error {
	if tc == nil {
		return nil
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var id string
	e = tx.QueryRow(ctx, `SELECT id FROM transcription_jobs WHERE dispatched_at IS NULL AND state='queued' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&id)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	_, e = tc.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "orafo-transcription-" + id, TaskQueue: TaskQueue}, WorkflowName, id)
	var started *serviceerror.WorkflowExecutionAlreadyStarted
	if errors.As(e, &started) {
		e = nil
	}
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE transcription_jobs SET dispatched_at=now() WHERE id=$1`, id); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func DispatchLoop(ctx context.Context, s *data.Store, tc client.Client) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		call, cancel := context.WithTimeout(ctx, 5*time.Second)
		_ = Dispatch(call, s, tc)
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Reconcile reads the same durable receipt and never invokes Transcribe.
func (a *Activities) Reconcile(ctx context.Context, p data.Principal, project, id string) error {
	if e := a.Store.CheckProject(ctx, p, project); e != nil {
		return e
	}
	j, e := a.job(ctx, id)
	if e != nil {
		return e
	}
	if j.ProjectID != project || j.WorkspaceID != p.WorkspaceID {
		return domain.E("not_found", "任务不存在")
	}
	var role string
	if e = a.Store.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, p.WorkspaceID, p.UserID).Scan(&role); e != nil || !(role == "owner" || role == "editor") {
		return domain.E("forbidden", "只读成员不可恢复转录归档")
	}
	if j.Receipt == nil {
		if b, err := os.ReadFile(filepath.Join(a.SpoolRoot, j.ID+".json")); err == nil {
			var receipt gateway.Transcript
			if json.Unmarshal(b, &receipt) == nil {
				j.Receipt = &receipt
			}
		}
	}
	if j.Receipt == nil {
		return domain.E("outcome_unknown", "尚无完整回执；此次核验没有重新发送音频")
	}
	j.ActorID = p.UserID
	return a.publish(ctx, j, *j.Receipt)
}
