package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type ProductionDomainProfileV1 struct {
	SchemaVersion int    `json:"schemaVersion"`
	Kind          string `json:"kind"`
	InvocationID  string `json:"invocationId"`
}
type ProductionDomainDispatchV1 struct {
	SchemaVersion int    `json:"schemaVersion"`
	Kind          string `json:"kind"`
	InvocationID  string `json:"invocationId"`
	OperationID   string `json:"operationId"`
	ItemID        string `json:"itemId"`
}
type ProductionDomainRunV1 struct {
	SchemaVersion int    `json:"schemaVersion"`
	Kind          string `json:"kind"`
	InvocationID  string `json:"invocationId"`
	OperationID   string `json:"operationId"`
	ItemID        string `json:"itemId"`
	Generation    int    `json:"generation"`
	SourceDigest  string `json:"sourceDigest"`
}

// Registered implementations share the existing Production workflow. Profiles
// never create placeholder legacy tasks or a second coordinator.
type productionDomainAdapter interface {
	reconcile(context.Context, pgx.Tx, ProductionPlan, ProductionTickInput) (ProductionTick, error)
	finish(context.Context, ProductionDispatch) (ProductionTick, error)
	childFailed(context.Context, ProductionDispatch) error
}

func (a *Activities) productionDomain(kind string) (productionDomainAdapter, error) {
	switch kind {
	case CollaborationProfile:
		return collaborationProductionAdapter{a}, nil
	case "drama-agents-v1":
		return dramaProductionAdapter{a}, nil
	case domain.InterviewMethodProfileV1:
		return interviewProductionAdapter{a}, nil
	case domain.LongVideoMethodProfileV1:
		return longVideoProductionAdapter{a}, nil
	case domain.ComicMethodProfileV1:
		return comicProductionAdapter{a}, nil
	case domain.ResearchMethodProfileV1:
		return researchProductionAdapter{a}, nil
	case domain.SeriesAdaptationProfileV1:
		return seriesProductionAdapter{a}, nil
	case domain.ProductVisualMethodProfileV1:
		return productVisualProductionAdapter{a}, nil
	case domain.NarrationMethodProfileV1:
		return narrationProductionAdapter{a}, nil
	case domain.CharacterMethodProfileV1:
		return characterProductionAdapter{a}, nil
	case "story-short-v1":
		return storyProductionAdapter{a}, nil
	default:
		return nil, &RuntimeError{"PRODUCTION_DOMAIN_UNAVAILABLE", "此领域执行器尚未注册，未继续派发"}
	}
}
func validateProductionDomainDispatch(in ProductionDispatch) error {
	d := in.Domain
	if d == nil || d.SchemaVersion != 1 || d.Kind == "" || (in.ExecutionKind != "creative-run" && !(in.ExecutionKind == "local-recipe" && (d.Kind == domain.SeriesAdaptationProfileV1 || d.Kind == domain.InterviewMethodProfileV1 || d.Kind == domain.LongVideoMethodProfileV1))) || in.Provider || in.TaskID != d.ItemID || in.Generation < 1 {
		return &RuntimeError{"PRODUCTION_DOMAIN_DISPATCH_INVALID", "领域派发身份不完整"}
	}
	for _, id := range []string{d.InvocationID, d.OperationID, d.ItemID, in.RunID} {
		if !domain.ValidProjectRecipeID(id) {
			return &RuntimeError{"PRODUCTION_DOMAIN_DISPATCH_INVALID", "领域派发身份无效"}
		}
	}
	return nil
}

type storyProductionAdapter struct{ a *Activities }

func (s storyProductionAdapter) reconcile(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	if p.DomainProfile == nil || p.DomainProfile.SchemaVersion != 1 || p.DomainProfile.Kind != "story-short-v1" || p.DomainProfile.InvocationID != p.ID {
		return ProductionTick{}, invocationError("STORY_METHOD_UNVERIFIABLE", "领域计划身份不一致")
	}
	bound, e := storyMethodPlanTx(ctx, tx, p.ID)
	if e != nil {
		return ProductionTick{}, e
	}
	if !bound {
		return ProductionTick{}, invocationError("STORY_METHOD_UNVERIFIABLE", "原方法记录不存在")
	}
	return s.a.reconcileStoryMethodTx(ctx, tx, p, in)
}
func (s storyProductionAdapter) finish(ctx context.Context, in ProductionDispatch) (ProductionTick, error) {
	return s.a.finishStoryMethodRun(ctx, in, false)
}
func (s storyProductionAdapter) childFailed(ctx context.Context, in ProductionDispatch) error {
	_, e := s.a.finishStoryMethodRun(ctx, in, true)
	return e
}
