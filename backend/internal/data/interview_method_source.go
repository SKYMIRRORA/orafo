package data

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"strings"
)

type InterviewSourcePreviewRequestV1 struct {
	SchemaVersion int    `json:"schemaVersion"`
	BranchID      string `json:"branchId"`
	TranscriptID  string `json:"transcriptId"`
}
type InterviewMethodMediaVerifier func(context.Context, Principal, string, domain.InterviewMethodSourceV1) error
type interviewMethodMediaVerifierKey struct{}

func WithInterviewMethodMediaVerifier(ctx context.Context, v InterviewMethodMediaVerifier) context.Context {
	return context.WithValue(ctx, interviewMethodMediaVerifierKey{}, v)
}
func VerifyInterviewMethodMedia(ctx context.Context, p Principal, project string, source domain.InterviewMethodSourceV1) error {
	v, _ := ctx.Value(interviewMethodMediaVerifierKey{}).(InterviewMethodMediaVerifier)
	if v == nil {
		return domain.E("interview_source_unavailable", "需要核验实际原录音，不接受只有元数据的来源")
	}
	return v(ctx, p, project, source)
}
func (v *InterviewSourcePreviewRequestV1) UnmarshalJSON(b []byte) error {
	type p InterviewSourcePreviewRequestV1
	return domain.StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "branchId", "transcriptId"})
}

type InterviewSourceIssueV1 struct {
	Code        string `json:"code"`
	ResourceID  string `json:"resourceId"`
	CommandType string `json:"commandType"`
	Message     string `json:"message"`
}
type InterviewSourcePreviewV1 struct {
	SchemaVersion int                            `json:"schemaVersion"`
	Kind          string                         `json:"kind"`
	Source        domain.InterviewMethodSourceV1 `json:"source"`
	Ready         bool                           `json:"ready"`
	Issues        []InterviewSourceIssueV1       `json:"issues"`
}

func interviewMethodAccess(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, write bool) error {
	for _, id := range []string{p.UserID, p.WorkspaceID, project, branch} {
		if !domain.ValidProjectRecipeID(id) {
			return domain.E("interview_source_invalid", "原录音范围无效")
		}
	}
	if _, e := collaborationAccess(ctx, tx, p, project, write, write); e != nil {
		return e
	}
	_, e := branchRow(ctx, tx, project, branch)
	return e
}
func interviewSourceTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, transcript string) (InterviewSourcePreviewV1, error) {
	out := InterviewSourcePreviewV1{SchemaVersion: 1, Kind: "interview-source-preview", Issues: []InterviewSourceIssueV1{}, Ready: true}
	if e := interviewMethodAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	c, e := loadPaperContext(ctx, tx, project, branch, transcript)
	if e != nil {
		return out, e
	}
	if e = validateTranscript(c.document, c.source); e != nil {
		return out, e
	}
	var original domain.TranscriptDocument
	if e = strictValue(c.transcript["original_document"], &original); e != nil || len(original.Segments) < 1 || validateTranscript(original, c.source) != nil {
		return out, domain.E("interview_source_invalid", "原始转录缺失或不完整；不能把修改后的文稿伪作原始识别结果")
	}
	var originalText int
	for _, segment := range original.Segments {
		originalText += len([]rune(segment.Text))
	}
	if originalText > 80000 {
		return out, domain.E("interview_source_invalid", "完整原始转录超过80000字符，需明确分集范围；未截断原件")
	}
	for _, r := range []domain.Row{c.transcript, c.entity, c.take, c.asset} {
		if domain.String(r, "workspace_id") != p.WorkspaceID || domain.String(r, "project_id") != project {
			return out, domain.E("scope_mismatch", "原录音或转录不在当前项目")
		}
	}
	if domain.String(c.entity, "type") != "audio" && domain.String(c.entity, "type") != "video" || !strings.HasPrefix(c.source.MIME, "audio/") && !strings.HasPrefix(c.source.MIME, "video/") || c.source.Timebase != 1000 || c.source.EndTick-c.source.StartTick > 3600000 || len(c.document.Segments) < 1 || len(c.document.Segments) > 120 || domain.Number(c.asset, "size") < 1 || domain.String(c.asset, "mime_type") != c.source.MIME {
		return out, domain.E("interview_source_invalid", "需要可核验录音和1至120句原转录，源范围最长1小时；未截断原件")
	}
	s := domain.InterviewMethodSourceV1{Selection: domain.InterviewMethodSourceSelectionV1{TranscriptID: transcript, Revision: int64(domain.Number(c.transcript, "revision")), DocumentSHA256: domain.InterviewMethodHash(c.document), MediaSHA256: c.source.SHA256}, EntityRevision: int64(domain.Number(c.entity, "revision")), TakeRevision: int64(domain.Number(c.take, "revision")), Title: domain.String(c.entity, "title"), Media: c.source, Document: c.document, OriginalDocument: original}
	s.Digest = domain.InterviewMethodHash(s)
	if len(marshalJSON(s)) > 2<<20 {
		return out, domain.E("interview_source_invalid", "完整原始与校正转录超过2MiB固定材料限额，需明确分集；未截断原件")
	}
	out.Source = s
	if e = VerifyInterviewMethodMedia(ctx, p, project, s); e != nil {
		return out, e
	}
	speakers := map[string]domain.TranscriptSpeaker{}
	for _, speaker := range s.Document.Speakers {
		speakers[speaker.ID] = speaker
	}
	var count int
	for _, seg := range s.Document.Segments {
		count += len([]rune(seg.Text))
		if seg.Alignment != "human_checked" {
			out.Issues = append(out.Issues, InterviewSourceIssueV1{"timing-unconfirmed", seg.ID, "transcript.correct", "请在原转录核对字音及时间并保存；模型时间不算人工核对"})
		}
		if !speakers[seg.SpeakerID].Confirmed {
			out.Issues = append(out.Issues, InterviewSourceIssueV1{"speaker-unconfirmed", seg.ID, "transcript.speakers", "请核对原录音中的说话人，自动标签没有作者身份确认权"})
		}
	}
	if count > 80000 {
		return out, domain.E("interview_source_invalid", "完整转录超过80000字符，需明确分集范围；未截断文稿")
	}
	out.Ready = len(out.Issues) == 0
	return out, nil
}
func ResolveInterviewMethodSourceTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, in domain.InterviewMethodSourceSelectionV1) (domain.InterviewMethodSourceV1, error) {
	if e := in.Validate(); e != nil {
		return domain.InterviewMethodSourceV1{}, e
	}
	out, e := interviewSourceTx(ctx, tx, p, project, branch, in.TranscriptID)
	if e != nil {
		return out.Source, e
	}
	if !reflect.DeepEqual(out.Source.Selection, in) {
		return out.Source, domain.E("interview_source_changed", "原转录修订、完整文稿或媒体字节已经变化")
	}
	if !out.Ready {
		e := domain.E("interview_source_unconfirmed", "请先校正原转录时间与说话人，现有材料仍保存")
		e.Details = out.Issues
		return out.Source, e
	}
	return out.Source, nil
}
func (s *Store) PreviewInterviewMethodSource(ctx context.Context, p Principal, project string, in InterviewSourcePreviewRequestV1) (InterviewSourcePreviewV1, error) {
	if in.SchemaVersion != 1 || !domain.ValidProjectRecipeID(in.BranchID) || !domain.ValidProjectRecipeID(in.TranscriptID) {
		return InterviewSourcePreviewV1{}, domain.E("interview_source_invalid", "需要当前分支及原转录身份")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return InterviewSourcePreviewV1{}, e
	}
	defer tx.Rollback(ctx)
	out, e := interviewSourceTx(ctx, tx, p, project, in.BranchID, in.TranscriptID)
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return InterviewSourcePreviewV1{}, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return InterviewSourcePreviewV1{}, e
	}
	return out, nil
}
