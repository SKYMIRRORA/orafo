package media

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type cachedPlan struct {
	plan   domain.RenderPlan
	planV3 *domain.RenderPlanV3
	planV4 *domain.RenderPlanV4
	planV5 *domain.RenderPlanV5
	planV6 *domain.RenderPlanV6
	bytes  int64
	at     time.Time
}
type PlanService struct {
	Store     *data.Store
	Assets    *assets.Service
	Compiler  *PlanCompiler
	Preview   *PreviewManager
	mu        sync.Mutex
	plans     map[string]cachedPlan
	planBytes int64
}

func NewPlanService(store *data.Store, assets *assets.Service) *PlanService {
	s := &PlanService{Store: store, Assets: assets, Compiler: NewPlanCompiler(), plans: map[string]cachedPlan{}}
	s.Preview = NewPreviewManager(s)
	return s
}
func (s *PlanService) Close() { s.Preview.Close() }
func (s *PlanService) Resolver(p data.Principal) PlanResolver {
	return func(ctx context.Context, want domain.RenderSource) (string, error) {
		a, e := s.Store.Asset(ctx, p, want.AssetID)
		if e != nil {
			return "", e
		}
		if domain.String(a, "workspace_id") != p.WorkspaceID || domain.String(a, "project_id") != want.ProjectID || domain.String(a, "sha256") != want.SHA256 || int64(domain.Number(a, "size")) != want.Size {
			return "", domain.E("source_changed", "实际原件与固定计划不同")
		}
		return s.Assets.Resolve(ctx, p, want.AssetID)
	}
}
func planCacheKey(p domain.RenderPlan) string {
	return p.Scope.WorkspaceID + ":" + p.Scope.ProjectID + ":" + p.Scope.BranchID + ":" + p.PlanDigest
}
func clonePlan(p domain.RenderPlan) domain.RenderPlan {
	b, _ := json.Marshal(p)
	var v domain.RenderPlan
	json.Unmarshal(b, &v)
	return v
}
func (s *PlanService) remember(p domain.RenderPlan) {
	b, _ := json.Marshal(p)
	key := planCacheKey(p)
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.plans[key]; ok {
		s.planBytes -= old.bytes
	}
	s.plans[key] = cachedPlan{plan: clonePlan(p), bytes: int64(len(b)), at: time.Now()}
	s.planBytes += int64(len(b))
	for len(s.plans) > 128 || s.planBytes > 128<<20 {
		var oldest string
		var at time.Time
		for k, v := range s.plans {
			if oldest == "" || v.at.Before(at) {
				oldest = k
				at = v.at
			}
		}
		s.planBytes -= s.plans[oldest].bytes
		delete(s.plans, oldest)
	}
}
func (s *PlanService) Compile(ctx context.Context, p data.Principal, project, branch string, opt Options) (domain.Snapshot, domain.RenderPlan, error) {
	ctx, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	var plan domain.RenderPlan
	snap, e := s.Store.SnapshotBranch(ctx, p, project, branch)
	if e != nil {
		return snap, plan, e
	}
	plan, e = s.Compiler.Compile(ctx, snap, opt, s.Resolver(p))
	if e != nil {
		return snap, plan, e
	}
	if e = s.Store.RecheckRenderPlan(ctx, p, plan.Scope); e != nil {
		return snap, plan, e
	}
	s.remember(plan)
	return snap, plan, nil
}
func (s *PlanService) Cached(ctx context.Context, p data.Principal, project, branch, digest string) (domain.RenderPlan, error) {
	key := p.WorkspaceID + ":" + project + ":" + branch + ":" + digest
	s.mu.Lock()
	v, ok := s.plans[key]
	if ok && time.Since(v.at) > 15*time.Minute {
		s.planBytes -= v.bytes
		delete(s.plans, key)
		ok = false
	}
	s.mu.Unlock()
	if !ok || v.planV3 != nil || v.planV4 != nil || v.planV5 != nil || v.planV6 != nil {
		return domain.RenderPlan{}, domain.E("render_plan_changed", "计划已过期或服务已重启，请重新读取后明确准备")
	}
	if e := s.Store.RecheckRenderPlan(ctx, p, v.plan.Scope); e != nil {
		return domain.RenderPlan{}, e
	}
	return clonePlan(v.plan), nil
}
