package media

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"time"
)

func clonePlanV3(p domain.RenderPlanV3) domain.RenderPlanV3 {
	b, _ := json.Marshal(p)
	var out domain.RenderPlanV3
	_ = json.Unmarshal(b, &out)
	return out
}
func (s *PlanService) rememberV3(p domain.RenderPlanV3) {
	b, _ := json.Marshal(p)
	p = clonePlanV3(p)
	basis := domain.RenderPlanBasisV3(p)
	key := planCacheKey(basis)
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.plans[key]; ok {
		s.planBytes -= old.bytes
	}
	s.plans[key] = cachedPlan{plan: basis, planV3: &p, bytes: int64(len(b)), at: time.Now()}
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
func (s *PlanService) CompileV3(ctx context.Context, p data.Principal, project, branch string, opt Options) (domain.Snapshot, domain.RenderPlanV3, error) {
	ctx, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	var plan domain.RenderPlanV3
	snap, e := s.Store.SnapshotBranch(ctx, p, project, branch)
	if e != nil {
		return snap, plan, e
	}
	plan, e = s.Compiler.CompileV3(ctx, snap, opt, s.Resolver(p))
	if e != nil {
		return snap, plan, e
	}
	if e = s.Store.RecheckRenderPlan(ctx, p, plan.Scope); e != nil {
		return snap, plan, e
	}
	s.rememberV3(plan)
	return snap, plan, nil
}
func (s *PlanService) cachedV3(ctx context.Context, p data.Principal, project, branch, digest string) (domain.RenderPlanV3, error) {
	key := p.WorkspaceID + ":" + project + ":" + branch + ":" + digest
	s.mu.Lock()
	v, ok := s.plans[key]
	if ok && time.Since(v.at) > 15*time.Minute {
		s.planBytes -= v.bytes
		delete(s.plans, key)
		ok = false
	}
	s.mu.Unlock()
	if !ok || v.planV3 == nil {
		return domain.RenderPlanV3{}, domain.E("render_plan_changed", "v3 计划已过期或版本不同，请重新读取后明确准备")
	}
	if e := s.Store.RecheckRenderPlan(ctx, p, v.planV3.Scope); e != nil {
		return domain.RenderPlanV3{}, e
	}
	return clonePlanV3(*v.planV3), nil
}
func (s *PlanService) cachedPreview(ctx context.Context, p data.Principal, kind, project, branch, digest string) (domain.RenderPlan, *domain.RenderPlanV3, *domain.RenderPlanV4, *domain.RenderPlanV5, *domain.RenderPlanV6, error) {
	if kind == domain.ProgramPreviewKindV6 {
		v, e := s.cachedV6(ctx, p, project, branch, digest)
		if e != nil {
			return domain.RenderPlan{}, nil, nil, nil, nil, e
		}
		return domain.RenderPlanBasisV6(v), nil, nil, nil, &v, nil
	}
	if kind == domain.ProgramPreviewKindV5 {
		v, e := s.cachedV5(ctx, p, project, branch, digest)
		if e != nil {
			return domain.RenderPlan{}, nil, nil, nil, nil, e
		}
		return domain.RenderPlanBasisV5(v), nil, nil, &v, nil, nil
	}
	if kind == domain.ProgramPreviewKindV4 {
		v, e := s.cachedV4(ctx, p, project, branch, digest)
		if e != nil {
			return domain.RenderPlan{}, nil, nil, nil, nil, e
		}
		return domain.RenderPlanBasisV4(v), nil, &v, nil, nil, nil
	}
	if kind == domain.ProgramPreviewKindV3 {
		v, e := s.cachedV3(ctx, p, project, branch, digest)
		if e != nil {
			return domain.RenderPlan{}, nil, nil, nil, nil, e
		}
		return domain.RenderPlanBasisV3(v), &v, nil, nil, nil, nil
	}
	v, e := s.Cached(ctx, p, project, branch, digest)
	return v, nil, nil, nil, nil, e
}
