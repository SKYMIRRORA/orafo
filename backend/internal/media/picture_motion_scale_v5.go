package media

import (
	"context"
	"encoding/json"
	"fmt"

	"orafo/internal/domain"
)

// Only immutable still-image motion enters this path. Video, audio and static
// legacy layers keep their existing input/decode rules.
func motionImageUsagesV5(p domain.RenderPlanV5) map[string]bool {
	result := make(map[string]bool)
	for _, v := range p.Visuals {
		if v.LayerMode == domain.RenderMotionLayerV5 {
			result[v.UsageID] = true
		}
	}
	return result
}

type motionScaleNodeV5 struct {
	line                      int
	usage, input, scale, tail string
	stream                    int
	frameStart                int64
	dynamicSize               bool
}

const stillFrameLoopV5 = "loop=loop=-1:size=1:start=0,setpts=N/(25*TB),"

// Share only the pure crop/scale computation, never opacity or compositing.
// The exact key includes immutable decode facts, crop, the complete existing
// integer width/height lookup, frame count and global start frame. Different
// start frames deliberately do not share: split must not buffer a future usage.
// Equality uses full bytes, not a hash with a collision-dependent fallback.
func shareMotionScaleV5(ctx context.Context, p domain.RenderPlanV5, graph []string, nodes []motionScaleNodeV5) ([]string, error) {
	if len(nodes) == 0 {
		return graph, ctx.Err()
	}
	sources := make(map[string]domain.RenderSource)
	for _, s := range p.Sources {
		sources[s.AssetID] = s
	}
	usages := make(map[string]domain.RenderUsage)
	for _, u := range p.Usages {
		usages[u.UsageID] = u
	}
	type group struct{ members []motionScaleNodeV5 }
	groups := []group{}
	byKey, byLine, branch := map[string]int{}, map[int]int{}, map[int]int{}
	for _, n := range nodes {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		u, ok := usages[n.usage]
		s, has := sources[u.AssetID]
		if !ok || !has || s.Image == nil || !s.Image.Static || (s.MIMEType != "image/png" && s.MIMEType != "image/jpeg") {
			return nil, planError(n.usage, "图片运动只允许已认证静态原件")
		}
		if n.line < 0 || n.line >= len(graph) || graph[n.line] != n.input+n.scale+","+n.tail {
			return nil, planError(n.usage, "图片运动缩放节点不一致")
		}
		if _, exists := byLine[n.line]; exists {
			return nil, planError(n.usage, "图片运动缩放节点重复")
		}
		// Authorization and source verification still cover every original asset.
		// IDs alone do not distinguish identical authenticated source pixels.
		s.AssetID, s.ProjectID = "", ""
		key, e := json.Marshal(struct {
			Source     domain.RenderSource
			Stream     int
			FrameStart int64
			Scale      string
		}{s, n.stream, n.frameStart, n.scale})
		if e != nil {
			return nil, e
		}
		gi, exists := byKey[string(key)]
		if !exists {
			gi = len(groups)
			byKey[string(key)] = gi
			groups = append(groups, group{})
		}
		byLine[n.line], branch[n.line] = gi, len(groups[gi].members)
		groups[gi].members = append(groups[gi].members, n)
	}
	out := make([]string, 0, len(graph)+len(groups))
	var size int64
	appendLine := func(line string) error {
		next := size + int64(len(line))
		if len(out) > 0 {
			next += 2
		}
		if e := domain.ValidatePictureMotionBudget(0, next); e != nil {
			return e
		}
		out = append(out, line)
		size = next
		return nil
	}
	for li, line := range graph {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		gi, grouped := byLine[li]
		if !grouped {
			if e := appendLine(line); e != nil {
				return nil, e
			}
			continue
		}
		g, bi := groups[gi], branch[li]
		n := g.members[bi]
		// FFmpeg's copy path can reuse an aligned buffer pool with an earlier
		// frame's dimensions, making a changed frame fail copying. Removing copy
		// leaves opacity's shared-buffer fallback using stale link dimensions and
		// changes pixels. Keep each dynamic usage's original writable scale path.
		// Accepted integer samples (not a float estimate) decide this.
		// Constant-size groups retain the safe shared-scale optimization.
		if len(g.members) == 1 || n.dynamicSize {
			if e := appendLine(n.input + stillFrameLoopV5 + n.scale + "," + n.tail); e != nil {
				return nil, e
			}
			continue
		}
		if bi == 0 {
			leader := n.input + stillFrameLoopV5 + n.scale + fmt.Sprintf(",split=%d", len(g.members))
			for j := range g.members {
				leader += fmt.Sprintf("[cse_scale_%d_%d]", gi, j)
			}
			if e := appendLine(leader); e != nil {
				return nil, e
			}
		}
		// Only constant-size frames reach split/copy. copy supplies independent
		// writable bytes to each opacity branch without another resampling step.
		if e := appendLine(fmt.Sprintf("[cse_scale_%d_%d]copy,", gi, bi) + n.tail); e != nil {
			return nil, e
		}
	}
	return out, ctx.Err()
}
