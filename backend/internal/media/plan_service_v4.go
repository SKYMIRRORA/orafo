package media

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"time"
)

func clonePlanV4(p domain.RenderPlanV4) domain.RenderPlanV4 {
	b, _ := json.Marshal(p)
	var out domain.RenderPlanV4
	_ = json.Unmarshal(b, &out)
	return out
}
func (s *PlanService) rememberV4(p domain.RenderPlanV4) {
	b, _ := json.Marshal(p)
	p = clonePlanV4(p)
	basis := domain.RenderPlanBasisV4(p)
	key := planCacheKey(basis)
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.plans[key]; ok {
		s.planBytes -= old.bytes
	}
	s.plans[key] = cachedPlan{plan: basis, planV4: &p, bytes: int64(len(b)), at: time.Now()}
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
func (s *PlanService) CompileV4(ctx context.Context, p data.Principal, project, branch string, opt Options) (domain.Snapshot, domain.RenderPlanV4, error) {
	ctx, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	var plan domain.RenderPlanV4
	snap, e := s.Store.SnapshotBranch(ctx, p, project, branch)
	if e != nil {
		return snap, plan, e
	}
	plan, e = s.Compiler.CompileV4(ctx, snap, opt, s.Resolver(p))
	if e != nil {
		return snap, plan, e
	}
	if e = s.Store.RecheckRenderPlan(ctx, p, plan.Scope); e != nil {
		return snap, plan, e
	}
	s.rememberV4(plan)
	return snap, plan, nil
}
func (s *PlanService) cachedV4(ctx context.Context, p data.Principal, project, branch, digest string) (domain.RenderPlanV4, error) {
	key := p.WorkspaceID + ":" + project + ":" + branch + ":" + digest
	s.mu.Lock()
	v, ok := s.plans[key]
	if ok && time.Since(v.at) > 15*time.Minute {
		s.planBytes -= v.bytes
		delete(s.plans, key)
		ok = false
	}
	s.mu.Unlock()
	if !ok || v.planV4 == nil {
		return domain.RenderPlanV4{}, domain.E("render_plan_changed", "v4 计划已过期或版本不同，请重新读取后明确准备")
	}
	if e := s.Store.RecheckRenderPlan(ctx, p, v.planV4.Scope); e != nil {
		return domain.RenderPlanV4{}, e
	}
	return clonePlanV4(*v.planV4), nil
}
