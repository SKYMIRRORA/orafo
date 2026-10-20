package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"sort"
	"strings"
)

type LongVideoMethodMediaVerifier func(context.Context, Principal, domain.TranscriptSource, int64) (domain.LongVideoMethodMediaProofV1, error)
type longVideoMethodVerifierKey struct{}

func WithLongVideoMethodMediaVerifier(ctx context.Context, v LongVideoMethodMediaVerifier) context.Context {
	return context.WithValue(ctx, longVideoMethodVerifierKey{}, v)
}
func longVideoMethodAccess(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, write bool) error {
	for _, id := range []string{p.UserID, p.WorkspaceID, project, branch} {
		if !domain.ValidID(id) {
			return domain.E("long_video_source_invalid", "原片范围无效")
		}
	}
	if _, e := collaborationAccess(ctx, tx, p, project, write, write); e != nil {
		return e
	}
	_, e := branchRow(ctx, tx, project, branch)
	return e
}
func ResolveLongVideoMethodSourceTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, in domain.LongVideoMethodSourceSelectionV1) (domain.LongVideoMethodSourceV1, error) {
	out := domain.LongVideoMethodSourceV1{Selection: in}
	if e := in.Validate(); e != nil {
		return out, e
	}
	if e := longVideoMethodAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	parts := []domain.LongVideoMethodTranscriptPartV1{}
	var size int64
	for _, ref := range in.Transcripts {
		c, e := loadPaperContext(ctx, tx, project, branch, ref.TranscriptID)
		if e != nil {
			return out, e
		}
		raw, _ := json.Marshal(c.document)
		if int64(domain.Number(c.transcript, "revision")) != ref.Revision || domain.ScriptHash(string(raw)) != ref.ContentSHA256 || c.source.EntityRevision != int64(domain.Number(c.entity, "revision")) || c.source.TakeRevision != int64(domain.Number(c.take, "revision")) {
			return out, domain.E("long_video_source_changed", "原片或校正转录的修订、完整内容已变化")
		}
		if e = validateTranscript(c.document, c.source); e != nil {
			return out, e
		}
		var original domain.TranscriptDocument
		if e = strictValue(c.transcript["original_document"], &original); e != nil {
			return out, e
		}
		originalBytes, _ := json.Marshal(original)
		parts = append(parts, domain.LongVideoMethodTranscriptPartV1{Selection: ref, Media: c.source, Document: c.document, OriginalDocument: original, OriginalSHA256: domain.ScriptHash(string(originalBytes))})
		size = int64(domain.Number(c.asset, "size"))
	}
	var e error
	out, e = BuildLongVideoMethodSourceV1(in, parts)
	if e != nil {
		return out, e
	}
	verify, _ := ctx.Value(longVideoMethodVerifierKey{}).(LongVideoMethodMediaVerifier)
	if verify == nil {
		return out, domain.E("long_video_source_unavailable", "实际视频服务尚不可用")
	}
	out.Proof, e = verify(ctx, p, out.Media, size)
	if e != nil {
		return out, e
	}
	q := out.Proof
	if q.SHA256 != out.Media.SHA256 || q.Size != size || q.Size < 1 || q.Width < 1 || q.Height < 1 || q.DurationTick != out.Media.DurationTick || q.VideoCodec == "" || q.AudioCodec == "" || !domain.ValidSHA256(q.ProbeSHA256) {
		return out, domain.E("long_video_source_unverifiable", "原视频和原声实际探测证明不完整，完整原片时长必须与来源一致")
	}
	out.Digest = domain.LongVideoMethodHash(out)
	return out, nil
}
func (s *Store) PreviewLongVideoMethodSource(ctx context.Context, p Principal, project string, in domain.LongVideoMethodSourcePreviewRequestV1) (domain.LongVideoMethodSourceV1, error) {
	var out domain.LongVideoMethodSourceV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = longVideoMethodAccess(ctx, tx, p, project, in.BranchID, false); e != nil {
		return out, e
	}
	sel := domain.LongVideoMethodSourceSelectionV1{Transcripts: []domain.LongVideoMethodTranscriptRefV1{}}
	for _, id := range in.TranscriptIDs {
		c, e := loadPaperContext(ctx, tx, project, in.BranchID, id)
		if e != nil {
			return out, e
		}
		raw, _ := json.Marshal(c.document)
		sel.Transcripts = append(sel.Transcripts, domain.LongVideoMethodTranscriptRefV1{TranscriptID: id, Revision: int64(domain.Number(c.transcript, "revision")), ContentSHA256: domain.ScriptHash(string(raw))})
	}
	out, e = ResolveLongVideoMethodSourceTx(ctx, tx, p, project, in.BranchID, sel)
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return domain.LongVideoMethodSourceV1{}, e
	}
	return out, nil
}

// This composite is derived from immutable typed originals. No source document
// is replaced; preview context never becomes selected media implicitly.
func BuildLongVideoMethodSourceV1(in domain.LongVideoMethodSourceSelectionV1, parts []domain.LongVideoMethodTranscriptPartV1) (domain.LongVideoMethodSourceV1, error) {
	out := domain.LongVideoMethodSourceV1{Selection: in, Parts: parts}
	if e := in.Validate(); e != nil {
		return out, e
	}
	if len(parts) != len(in.Transcripts) {
		return out, domain.E("long_video_source_invalid", "转录来源清单不完整")
	}
	ordered := append([]domain.LongVideoMethodTranscriptPartV1{}, parts...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Media.StartTick < ordered[j].Media.StartTick })
	m := ordered[0].Media
	if !strings.HasPrefix(m.MIME, "video/") || m.DurationTick < 1 || m.DurationTick > 3600000 || m.StartTick != 0 || m.Timebase != 1000 {
		return out, domain.E("long_video_source_invalid", "需要一小时以内、从原片起点开始的完整视频转录")
	}
	out.Media = m
	out.Media.StartTick = 0
	out.Media.EndTick = m.DurationTick
	out.Document = domain.TranscriptDocument{SchemaVersion: 1, Language: ordered[0].Document.Language, Granularity: ordered[0].Document.Granularity, Segments: []domain.TranscriptSegment{}, Speakers: []domain.TranscriptSpeaker{}}
	speakers := map[string]domain.TranscriptSpeaker{}
	ids := map[string]bool{}
	used := map[string]bool{}
	at := int64(0)
	chars := 0
	for _, p := range ordered {
		fixed := p.Media
		fixed.StartTick, fixed.EndTick = m.StartTick, m.EndTick
		if !reflect.DeepEqual(fixed, m) || p.Media.StartTick != at || p.Media.EndTick <= at || p.Media.EndTick > m.DurationTick || p.Media.EndTick-p.Media.StartTick > 500000 || p.Document.Language != out.Document.Language || p.Document.Granularity != out.Document.Granularity {
			return out, domain.E("long_video_source_incomplete", "转录须连续覆盖同一原片；不能跳过、重叠或混入另一素材")
		}
		found := false
		for _, r := range in.Transcripts {
			if r == p.Selection {
				found = true
			}
		}
		raw, _ := json.Marshal(p.Document)
		original, _ := json.Marshal(p.OriginalDocument)
		if !found || used[p.Selection.TranscriptID] || domain.ScriptHash(string(raw)) != p.Selection.ContentSHA256 || domain.ScriptHash(string(original)) != p.OriginalSHA256 {
			return out, domain.E("long_video_source_changed", "原typed转录及原始稿摘要不能核对")
		}
		used[p.Selection.TranscriptID] = true
		if e := validateTranscript(p.Document, p.Media); e != nil {
			return out, e
		}
		if e := validateTranscript(p.OriginalDocument, p.Media); e != nil {
			return out, e
		}
		for _, sp := range p.Document.Speakers {
			if !sp.Confirmed {
				return out, domain.E("long_video_source_invalid", "每份原转录的说话人需先由作者核对")
			}
			if old, ok := speakers[sp.ID]; ok {
				if !reflect.DeepEqual(old, sp) {
					return out, domain.E("long_video_source_invalid", "跨转录说话人身份冲突，请先校正")
				}
			} else {
				speakers[sp.ID] = sp
				out.Document.Speakers = append(out.Document.Speakers, sp)
			}
		}
		for _, s := range p.Document.Segments {
			if ids[s.ID] || s.Alignment != "human_checked" {
				return out, domain.E("long_video_source_invalid", "句段身份不能重复，全部源时点需先人工校正")
			}
			ids[s.ID] = true
			chars += len([]rune(s.Text))
			out.Document.Segments = append(out.Document.Segments, s)
		}
		at = p.Media.EndTick
	}
	if at != m.DurationTick || len(out.Document.Segments) < 1 || len(out.Document.Segments) > 2000 || chars < 1 || chars > 60000 {
		return out, domain.E("long_video_source_incomplete", "原片完整转录未齐，或超过本次材料预算；不截断原件")
	}
	sort.SliceStable(out.Document.Segments, func(i, j int) bool { return out.Document.Segments[i].StartTick < out.Document.Segments[j].StartTick })
	return out, nil
}
