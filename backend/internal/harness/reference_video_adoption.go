package harness

import (
	"bytes"
	"context"
	"github.com/jackc/pgx/v5"
	"image"
	_ "image/png"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func referenceAdoptionFrameTx(ctx context.Context, q branchQuery, scope Scope, pin domain.ReferenceVideoFramePinV1) ([]byte, error) {
	b, e := readReferenceVideoBinding(ctx, q, scope, pin.OperationID)
	if e != nil {
		return nil, e
	}
	if b.Admission.Boundary != nil {
		v, _, e := readReferenceVideoBoundaryResult(ctx, q, b, true)
		if e != nil {
			return nil, e
		}
		if v == nil || pin.SegmentIndex >= len(v.Segments) {
			return nil, pgx.ErrNoRows
		}
		f := v.Segments[pin.SegmentIndex].Evidence
		if f.PNGSHA256 != pin.PNGSHA256 || f.RGBSHA256 != pin.RGBSHA256 || f.PNGBytes != pin.PNGBytes || f.FrameIndex != pin.FrameIndex || f.ActualFramePTS != pin.ActualFramePTS || f.RequestedBoundaryPTS != pin.RequestedBoundaryPTS {
			return nil, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "固定原帧来源不一致")
		}
		return f.PNG, nil
	}
	v, _, e := readReferenceVideoResult(ctx, q, pin.OperationID, b.RunID, true)
	if e != nil {
		return nil, e
	}
	if v == nil || pin.SegmentIndex >= len(v.Segments) {
		return nil, pgx.ErrNoRows
	}
	f := v.Segments[pin.SegmentIndex].Evidence
	if f.PNGSHA256 != pin.PNGSHA256 || f.RGBSHA256 != pin.RGBSHA256 || f.PNGBytes != pin.PNGBytes || f.FrameIndex != pin.FrameIndex || f.ActualFramePTS != pin.ActualFramePTS || f.RequestedBoundaryPTS != pin.RequestedBoundaryPTS {
		return nil, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "固定原帧来源不一致")
	}
	return f.PNG, nil
}
func (s *ReferenceVideoLocal) adoptionMedia(ctx context.Context, p data.Principal, scope Scope, id string, r domain.ReferenceVideoAdoptionRequestV1, stage bool) (data.ReferenceVideoAdoptionMediaV1, error) {
	out := data.ReferenceVideoAdoptionMediaV1{Assets: map[string]domain.Row{}}
	view, e := s.Review(ctx, scope, id)
	if e != nil {
		return out, e
	}
	if r.Kind == "adopt" {
		for _, pick := range r.Shots {
			for _, seg := range view.Document.Segments {
				if seg.ID != pick.SegmentID {
					continue
				}
				raw, e := referenceAdoptionFrameTx(ctx, s.Repo.Pool, scope, seg.Evidence)
				if e != nil {
					return out, e
				}
				config, _, e := image.DecodeConfig(bytes.NewReader(raw))
				if e != nil {
					return out, e
				}
				name := "参考视频原帧-" + seg.ID + ".png"
				row := domain.Row{"name": name, "mime_type": "image/png", "sha256": seg.Evidence.PNGSHA256, "size": len(raw), "width": config.Width, "height": config.Height, "duration_ms": 0, "metadata": domain.Row{"format": "png"}, "storage_key": "reference-preview-only"}
				if stage {
					row, e = s.Assets.PrepareArchive(ctx, p, name, seg.Evidence.PNGSHA256, int64(len(raw)), bytes.NewReader(raw))
					if e != nil {
						return out, e
					}
				}
				out.Assets[seg.ID] = row
			}
		}
	}
	out.Verify = func(ctx context.Context, tx pgx.Tx, doc domain.ReferenceVideoReviewDocumentV1) error {
		b, e := readReferenceVideoBinding(ctx, tx, scope, id)
		if e != nil {
			return e
		}
		if b.Admission.Boundary != nil || b.Admission.Request.Source != doc.Source {
			return referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原分析来源不一致")
		}
		for _, seg := range doc.Segments {
			selected := r.Kind == "undo"
			for _, pick := range r.Shots {
				if pick.SegmentID == seg.ID {
					selected = true
				}
			}
			if !selected {
				continue
			}
			raw, e := referenceAdoptionFrameTx(ctx, tx, scope, seg.Evidence)
			if e != nil {
				return e
			}
			if imageHash(raw) != seg.Evidence.PNGSHA256 {
				return referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原帧字节已变化")
			}
		}
		return nil
	}
	return out, s.readAuthority(ctx, scope)
}
func (s *ReferenceVideoLocal) PreviewAdoption(ctx context.Context, p data.Principal, scope Scope, id string, r domain.ReferenceVideoAdoptionRequestV1) (domain.ReferenceVideoAdoptionPlanV1, error) {
	var out domain.ReferenceVideoAdoptionPlanV1
	if e := r.Validate(); e != nil {
		return out, e
	}
	media, e := s.adoptionMedia(ctx, p, scope, id, r, false)
	if e != nil {
		return out, e
	}
	return s.Store.PreviewReferenceVideoAdoption(ctx, p, scope.ProjectID, id, r, media)
}
func (s *ReferenceVideoLocal) ApplyAdoption(ctx context.Context, p data.Principal, scope Scope, id string, v domain.ReferenceVideoAdoptionSubmitV1) (data.ReferenceVideoAdoptionReceiptV1, error) {
	var out data.ReferenceVideoAdoptionReceiptV1
	if e := v.Validate(); e != nil {
		return out, e
	}
	// Recovery checks original scope and current read permission, but not whether
	// the historical review is still the current writable version.
	out, e := s.AdoptionReceipt(ctx, p, scope, id, v.Request.CommandID)
	if e != nil {
		return out, e
	}
	if out.State != "not_found" {
		copy := v
		copy.EditLeases = nil
		if out.Request == nil || string(marshal(copy)) != string(marshal(out.Request)) {
			return out, domain.E("idempotency_conflict", "同一命令不能换成其他采用内容")
		}
		return out, nil
	}
	media, e := s.adoptionMedia(ctx, p, scope, id, v.Request, true)
	if e != nil {
		return out, e
	}
	return s.Store.ApplyReferenceVideoAdoption(ctx, p, scope.ProjectID, id, v, media)
}
func (s *ReferenceVideoLocal) AdoptionReceipt(ctx context.Context, p data.Principal, scope Scope, id, command string) (data.ReferenceVideoAdoptionReceiptV1, error) {
	var out data.ReferenceVideoAdoptionReceiptV1
	if _, e := s.Review(ctx, scope, id); e != nil {
		return out, e
	}
	out, e := s.Store.ReferenceVideoAdoptionReceipt(ctx, p, scope.ProjectID, scope.BranchID, id, command)
	if e != nil {
		return out, e
	}
	return out, s.readAuthority(ctx, scope)
}
