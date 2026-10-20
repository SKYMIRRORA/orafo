package media

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"time"
)

func clonePlanV5(p domain.RenderPlanV5) domain.RenderPlanV5 {
	b, _ := json.Marshal(p)
	var out domain.RenderPlanV5
	_ = json.Unmarshal(b, &out)
	return out
}
func (s *PlanService) rememberV5(p domain.RenderPlanV5) {
	b, _ := json.Marshal(p)
	p = clonePlanV5(p)
	basis := domain.RenderPlanBasisV5(p)
	key := planCacheKey(basis)
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.plans[key]; ok {
		s.planBytes -= old.bytes
	}
	s.plans[key] = cachedPlan{plan: basis, planV5: &p, bytes: int64(len(b)), at: time.Now()}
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
func (s *PlanService) CompileV5(ctx context.Context, p data.Principal, project, branch string, opt Options) (domain.Snapshot, domain.RenderPlanV5, error) {
	ctx, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	var plan domain.RenderPlanV5
	snap, e := s.Store.SnapshotBranch(ctx, p, project, branch)
	if e != nil {
		return snap, plan, e
	}
	plan, e = s.Compiler.CompileV5(ctx, snap, opt, s.Resolver(p))
	if e != nil {
		return snap, plan, e
	}
	if e = s.Store.RecheckRenderPlan(ctx, p, plan.Scope); e != nil {
		return snap, plan, e
	}
	s.rememberV5(plan)
	return snap, plan, nil
}
func (s *PlanService) cachedV5(ctx context.Context, p data.Principal, project, branch, digest string) (domain.RenderPlanV5, error) {
	key := p.WorkspaceID + ":" + project + ":" + branch + ":" + digest
	s.mu.Lock()
	v, ok := s.plans[key]
	if ok && time.Since(v.at) > 15*time.Minute {
		s.planBytes -= v.bytes
		delete(s.plans, key)
		ok = false
	}
	s.mu.Unlock()
	if !ok || v.planV5 == nil {
		return domain.RenderPlanV5{}, domain.E("render_plan_changed", "v5 计划已过期或版本不同，请重新读取后明确准备")
	}
	if e := s.Store.RecheckRenderPlan(ctx, p, v.planV5.Scope); e != nil {
		return domain.RenderPlanV5{}, e
	}
	return clonePlanV5(*v.planV5), nil
}
