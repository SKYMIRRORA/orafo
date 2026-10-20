package data

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type NarrationMethodAudioVerifier func(context.Context, Principal, domain.NarrationMethodMediaPinV1) (domain.NarrationMethodAudioProofV1, error)
type narrationMethodVerifierKey struct{}

func WithNarrationMethodAudioVerifier(ctx context.Context, v NarrationMethodAudioVerifier) context.Context {
	return context.WithValue(ctx, narrationMethodVerifierKey{}, v)
}
func narrationSourceError(e error, message string) error {
	var de *domain.Error
	if errors.Is(e, pgx.ErrNoRows) || errors.As(e, &de) && (de.Code == "not_found" || de.Code == "scope_mismatch") {
		return domain.E("narration_source_unavailable", message)
	}
	return e
}
func narrationMediaPin(ctx context.Context, tx pgx.Tx, p Principal, project, branch, entity, take string) (domain.NarrationMethodMediaPinV1, error) {
	var m domain.NarrationMethodMediaPinV1
	e := tx.QueryRow(ctx, `SELECT e.id::text,e.revision,e.title,t.id::text,t.revision,a.id::text,a.sha256,a.size,a.mime_type,a.name,a.duration_ms FROM takes t JOIN creative_entities e ON e.id=t.entity_id JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND e.id=$2 AND t.project_id=$3 AND t.branch_id=$4 AND e.project_id=$3 AND e.branch_id=$4 AND a.project_id=$3 AND e.workspace_id=$5 AND t.workspace_id=$5 AND a.workspace_id=$5`, take, entity, project, branch, p.WorkspaceID).Scan(&m.EntityID, &m.EntityRevision, &m.EntityTitle, &m.TakeID, &m.TakeRevision, &m.AssetID, &m.SHA256, &m.Size, &m.MIMEType, &m.Name, &m.DurationMS)
	if e != nil {
		return m, narrationSourceError(e, "固定音视频原件当前不可读取")
	}
	if (!strings.HasPrefix(m.MIMEType, "audio/") && !strings.HasPrefix(m.MIMEType, "video/")) || m.Size < 1 || m.DurationMS < 1 || !domain.ValidSHA256(m.SHA256) {
		return m, domain.E("narration_source_unavailable", "原件没有可核验的音频范围")
	}
	return m, nil
}
func narrationVerifyAudio(ctx context.Context, p Principal, m domain.NarrationMethodMediaPinV1) (domain.NarrationMethodAudioProofV1, error) {
	verify, _ := ctx.Value(narrationMethodVerifierKey{}).(NarrationMethodAudioVerifier)
	if verify == nil {
		return domain.NarrationMethodAudioProofV1{}, domain.E("narration_source_unavailable", "实际音频核验器尚不可用")
	}
	return verify(ctx, p, m)
}

// Selection is current-head CAS once. Runtime later consumes the persisted
// snapshot and checks the immutable media, not this selection resolver again.
func ResolveNarrationMethodSourceTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, s domain.NarrationMethodSourceV1) (domain.NarrationMethodSourceSnapshotV1, error) {
	out := domain.NarrationMethodSourceSnapshotV1{SchemaVersion: 1, Kind: "narration-method-source", Scope: domain.NarrationMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}, Selection: s}
	if e := s.Validate(); e != nil {
		return out, e
	}
	if e := storySourceAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	if s.Kind == "manuscript" {
		if pin := s.Manuscript.Document; pin != nil {
			row, e := filmRow(ctx, tx, "creative_entities", pin.EntityID, project, branch)
			if e != nil {
				return out, narrationSourceError(e, "所选文稿不可读取")
			}
			if domain.String(row, "workspace_id") != p.WorkspaceID || !in(domain.String(row, "type"), "note", "script") || int64(domain.Number(row, "revision")) != pin.Revision || domain.String(row, "content") != s.Manuscript.Text {
				return out, domain.E("narration_source_changed", "所选文稿已经变化，请读取你要固定的完整原文")
			}
		}
		return out, nil
	}
	x := s.Media
	m, e := narrationMediaPin(ctx, tx, p, project, branch, x.EntityID, x.TakeID)
	if e != nil {
		return out, e
	}
	if m.EntityRevision != x.EntityRevision || m.TakeRevision != x.TakeRevision || m.AssetID != x.AssetID || m.SHA256 != x.SHA256 || x.EndTick > m.DurationMS {
		return out, domain.E("narration_source_changed", "所选音视频版本或范围已经变化，请重新核对")
	}
	m.StartMS, m.EndMS = x.StartTick, x.EndTick
	out.Media = &m
	proof, e := narrationVerifyAudio(ctx, p, m)
	if e != nil {
		return out, e
	}
	out.AudioProof = &proof
	if pin := x.Transcript; pin != nil {
		row, e := filmRow(ctx, tx, "transcripts", pin.ID, project, branch)
		if e != nil {
			return out, narrationSourceError(e, "所选原转录不可读取")
		}
		if domain.String(row, "workspace_id") != p.WorkspaceID || int64(domain.Number(row, "revision")) != pin.Revision {
			return out, domain.E("narration_source_changed", "所选转录修订已经变化")
		}
		doc, source, e := decodeTranscript(row)
		if e != nil {
			return out, e
		}
		if e = validateTranscript(doc, source); e != nil {
			return out, e
		}
		out.Transcript = &domain.NarrationMethodTranscriptSnapshotV1{ID: pin.ID, Revision: pin.Revision, Source: source, Document: doc}
	}
	_, e = domain.NarrationSourceSnapshotDigestV1(out)
	return out, e
}

// Does not reject a new entity head, a newly selected candidate, or mutable
// take status/revision. It verifies the originally fixed asset and bytes.
func VerifyFrozenNarrationMethodSourceTx(ctx context.Context, tx pgx.Tx, p Principal, frozen domain.NarrationMethodSourceSnapshotV1) error {
	if _, e := domain.NarrationSourceSnapshotDigestV1(frozen); e != nil {
		return e
	}
	scope := frozen.Scope
	if scope.WorkspaceID != p.WorkspaceID {
		return domain.E("not_found", "原制作不属于当前工作区")
	}
	if e := storySourceAccess(ctx, tx, p, scope.ProjectID, scope.BranchID, false); e != nil {
		return e
	}
	if frozen.Media == nil {
		return nil
	}
	old := *frozen.Media
	var assetID, sha string
	var size int64
	// Current descriptive metadata and the entity/Take head are not the frozen
	// version. Only the original scoped Take-to-asset binding and content identity
	// must remain readable; the original byte proof is then verified again.
	e := tx.QueryRow(ctx, `SELECT a.id::text,a.sha256,a.size FROM takes t JOIN creative_entities e ON e.id=t.entity_id JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND e.id=$2 AND t.project_id=$3 AND t.branch_id=$4 AND e.project_id=$3 AND e.branch_id=$4 AND a.project_id=$3 AND e.workspace_id=$5 AND t.workspace_id=$5 AND a.workspace_id=$5`, old.TakeID, old.EntityID, scope.ProjectID, scope.BranchID, p.WorkspaceID).Scan(&assetID, &sha, &size)
	if e != nil {
		return narrationSourceError(e, "固定音视频原件当前不可读取")
	}
	if assetID != old.AssetID || sha != old.SHA256 || size != old.Size {
		return domain.E("narration_source_unavailable", "冻结原件与原字节证明不一致，请保留原记录核对")
	}
	proof, e := narrationVerifyAudio(ctx, p, old)
	if e != nil {
		return e
	}
	if proof != *frozen.AudioProof {
		return domain.E("narration_source_unavailable", "冻结音轨的实际解码结果已不匹配")
	}
	return nil
}
