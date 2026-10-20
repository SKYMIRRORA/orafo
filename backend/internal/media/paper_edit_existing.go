package media

import (
	"context"
	"orafo/internal/data"
	"orafo/internal/domain"
	"time"
)

type PaperExistingProgram struct {
	Version int
	Kind    string
	Plan    any
	Scope   domain.RenderScope
	Sources []domain.RenderSource
}

// Select the minimum existing executor that represents every candidate usage.
// No fallback after a compiler error: an unsupported feature stays unsupported.
func paperExistingRenderVersion(snap domain.Snapshot) int {
	v := 2
	for _, clip := range snap.Clips {
		if clip["pictureMotion"] != nil {
			return 5
		}
		if clip["audioFades"] != nil {
			v = 4
		} else if clip["visual"] != nil && v < 3 {
			v = 3
		}
	}
	return v
}

func (s *PlanService) CompilePaperExistingCandidate(ctx context.Context, p data.Principal, project string, plan domain.PaperExistingPlan, opt Options) (PaperExistingProgram, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	snap, e := s.Store.PaperExistingCandidate(ctx, p, project, plan)
	if e != nil {
		return PaperExistingProgram{}, e
	}
	out := PaperExistingProgram{Version: paperExistingRenderVersion(snap)}
	var remember func()
	switch out.Version {
	case 2:
		v, err := s.Compiler.Compile(ctx, snap, opt, s.Resolver(p))
		if err != nil {
			return out, err
		}
		out.Kind, out.Plan, out.Scope, out.Sources = domain.ProgramPreviewKind, v, v.Scope, v.Sources
		remember = func() { s.remember(v) }
	case 3:
		v, err := s.Compiler.CompileV3(ctx, snap, opt, s.Resolver(p))
		if err != nil {
			return out, err
		}
		out.Kind, out.Plan, out.Scope, out.Sources = domain.ProgramPreviewKindV3, v, v.Scope, v.Sources
		remember = func() { s.rememberV3(v) }
	case 4:
		v, err := s.Compiler.CompileV4(ctx, snap, opt, s.Resolver(p))
		if err != nil {
			return out, err
		}
		out.Kind, out.Plan, out.Scope, out.Sources = domain.ProgramPreviewKindV4, v, v.Scope, v.Sources
		remember = func() { s.rememberV4(v) }
	case 5:
		v, err := s.Compiler.CompileV5(ctx, snap, opt, s.Resolver(p))
		if err != nil {
			return out, err
		}
		out.Kind, out.Plan, out.Scope, out.Sources = domain.ProgramPreviewKindV5, v, v.Scope, v.Sources
		remember = func() { s.rememberV5(v) }
	default:
		return out, domain.E("render_plan_unsupported", "候选节目版本不受支持")
	}
	if e = s.Store.RecheckRenderPlan(ctx, p, out.Scope); e != nil {
		return PaperExistingProgram{}, e
	}
	remember()
	return out, nil
}
