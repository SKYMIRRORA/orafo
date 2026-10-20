package data

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func resolveSeriesMediaTextTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, m domain.SeriesMediaSelectionV1) (*domain.SeriesTranscriptSnapshotV1, error) {
	if m.Text == nil {
		return nil, nil
	}
	if e := m.Text.Validate(); e != nil {
		return nil, e
	}
	if m.Text.Kind == "manuscript" {
		if pin := m.Text.Manuscript.Document; pin != nil {
			row, e := filmRow(ctx, tx, "creative_entities", pin.EntityID, project, branch)
			if e != nil {
				return nil, seriesSourceUnavailable(e, "所选原文稿不可读取")
			}
			if domain.String(row, "workspace_id") != p.WorkspaceID || !in(domain.String(row, "type"), "note", "script") || int64(domain.Number(row, "revision")) != pin.Revision || domain.String(row, "content") != m.Text.Manuscript.Text {
				return nil, seriesChanged("所选原文稿与已核对的完整内容不同")
			}
		}
		_, e := domain.SeriesMediaTextUnitsV1(m, nil)
		return nil, e
	}
	pin := m.Text.Transcript
	row, e := filmRow(ctx, tx, "transcripts", pin.ID, project, branch)
	if e != nil {
		return nil, seriesSourceUnavailable(e, "所选原转录不可读取")
	}
	if domain.String(row, "workspace_id") != p.WorkspaceID || int64(domain.Number(row, "revision")) != pin.Revision {
		return nil, seriesChanged("所选原转录修订已经变化")
	}
	doc, source, e := decodeTranscript(row)
	if e != nil {
		return nil, e
	}
	if e = validateTranscript(doc, source); e != nil {
		return nil, e
	}
	out := &domain.SeriesTranscriptSnapshotV1{ID: pin.ID, Revision: pin.Revision, Source: source, Document: doc}
	_, e = domain.SeriesMediaTextUnitsV1(m, out)
	return out, e
}

// Later work consumes the immutable admission snapshot. A new text head does
// not erase it, while a deleted, inaccessible or rebound original must block.
func verifyFrozenSeriesMediaTextTx(ctx context.Context, tx pgx.Tx, p Principal, scope domain.SeriesScopeV1, m domain.SeriesMediaSelectionV1, frozen *domain.SeriesTranscriptSnapshotV1) error {
	if _, e := domain.SeriesMediaTextUnitsV1(m, frozen); e != nil {
		return e
	}
	if m.Text == nil {
		return nil
	}
	if m.Text.Kind == "manuscript" {
		pin := m.Text.Manuscript.Document
		if pin == nil {
			return nil
		} // Explicit author input is stored in the admission itself.
		row, e := filmRow(ctx, tx, "creative_entities", pin.EntityID, scope.ProjectID, scope.BranchID)
		if e != nil {
			return seriesSourceUnavailable(e, "固定原文稿的原对象不可读取")
		}
		if domain.String(row, "workspace_id") != p.WorkspaceID || !in(domain.String(row, "type"), "note", "script") {
			return domain.E("series_source_unavailable", "固定原文稿的原对象范围不同")
		}
		return nil
	}
	row, e := filmRow(ctx, tx, "transcripts", frozen.ID, scope.ProjectID, scope.BranchID)
	if e != nil {
		return seriesSourceUnavailable(e, "固定原转录当前不可读取")
	}
	_, source, e := decodeTranscript(row)
	if e != nil {
		return e
	}
	if domain.String(row, "workspace_id") != p.WorkspaceID || source.EntityID != m.EntityID || source.TakeID != m.TakeID || source.AssetID != m.AssetID || source.SHA256 != m.SHA256 {
		return domain.E("series_source_unavailable", "固定原转录已不再对应原媒体")
	}
	return nil
}
