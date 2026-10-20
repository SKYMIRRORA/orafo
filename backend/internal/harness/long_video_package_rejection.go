package harness

import (
	"context"
	"errors"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *LongVideoLocal) PublishPackage(ctx context.Context, scope Scope, plan data.LongVideoPackagePlanV1, leases []domain.EditLeaseProof) (data.LongVideoPackageReceiptV1, error) {
	out, e := s.publishPackage(ctx, scope, plan, leases)
	if e == nil {
		return out, nil
	}
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	// A changed cover is an editorial package conflict, not a renderer failure.
	var combined interface{ Unwrap() []error }
	if errors.As(e, &combined) {
		return out, e
	}
	var re *RuntimeError
	if !errors.Is(e, context.Canceled) && !errors.Is(e, context.DeadlineExceeded) && errors.As(e, &re) && re.Code == "LONG_VIDEO_COVER_CHANGED" {
		e = domain.E("long_video_package_changed", re.Message)
	}
	if s == nil || s.Store == nil {
		return out, e
	}
	return s.Store.RejectLongVideoPackage(ctx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, plan, e)
}
