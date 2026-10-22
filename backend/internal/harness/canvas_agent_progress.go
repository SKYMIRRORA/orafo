package harness

import (
	"context"
	"encoding/json"
	"strings"

	"orafo/internal/gateway"
)

type CanvasAgentToolReceiptV1 struct {
	Step    int    `json:"step"`
	Name    string `json:"name"`
	Label   string `json:"label"`
	Outcome string `json:"outcome"`
}

type CanvasAgentProgressV1 struct {
	Calls           []CanvasAgentToolReceiptV1 `json:"calls"`
	CompletedSteps  int                        `json:"completedSteps"`
	VisionAvailable bool                       `json:"visionAvailable"`
}

var canvasToolLabels = map[string]string{
	"canvas.project.read":       "读取项目要求",
	"canvas.objects.list":       "查找画布节点",
	"canvas.object.read":        "读取节点原文",
	"canvas.relations.list":     "核对节点关联",
	"canvas.assets.list":        "查询项目素材",
	"canvas.asset.uses":         "查询素材使用位置",
	"canvas.runs.list":          "查找原任务",
	"canvas.run.read":           "核对原任务结果",
	"canvas.tools.read":         "查看本轮工具",
	"canvas.capabilities.read":  "查询模型能力",
	"canvas.image.inspect":      "准备真实图片输入",
	"canvas.media.probe":        "查询原件技术信息",
	"canvas.object.propose":     "准备当前节点修改",
	"canvas.generation.quote":   "核对单张图片报价",
	"canvas.generation.propose": "准备待确认图片提案",
}

// A safe display projection over every settled step. A fast multi-step Run
// can finish between browser polls; the latest result alone loses its tools.
// Arguments, source text, error strings and provider tickets stay out of this
// projection. The authorized original actor reads it through the Run route.
func (r *Repository) CanvasAgentProgress(ctx context.Context, run Run) (*CanvasAgentProgressV1, error) {
	if e := validateCanvasAgentRun(run); e != nil {
		return nil, e
	}
	scope := run.Scope
	scope.ObjectIDs = nil // An ended task remains readable after its target was deleted.
	if e := productionAuthority(ctx, r.Pool, scope, run.Scope.ActorID, false); e != nil {
		return nil, e
	}
	rows, e := r.Pool.Query(ctx, `SELECT step,status,result FROM runtime_attempts WHERE run_id=$1 AND step BETWEEN 1 AND $2 ORDER BY step`, run.ID, run.Budget.MaxSteps)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	progress := &CanvasAgentProgressV1{Calls: []CanvasAgentToolReceiptV1{}, CompletedSteps: run.Step}
	for rows.Next() {
		var step int
		var status string
		var raw []byte
		if e = rows.Scan(&step, &status, &raw); e != nil {
			return nil, e
		}
		var result gateway.Result
		if json.Unmarshal(raw, &result) != nil {
			continue
		}
		for i, call := range result.ToolCalls {
			if i >= 8 {
				break
			}
			name := strings.ReplaceAll(call.Function.Name, "_", ".")
			label, known := canvasToolLabels[name]
			if !known || !run.Scope.AllowsTool(name) {
				continue
			}
			outcome := "pending"
			if status == "failed" {
				outcome = "denied"
			}
			for _, receipt := range result.ToolMessages {
				if receipt.Role != "tool" || receipt.ToolCallID != call.ID {
					continue
				}
				outcome = "succeeded"
				var failure struct {
					Outcome string `json:"outcome"`
				}
				if json.Unmarshal([]byte(receipt.Content), &failure) == nil && failure.Outcome == "denied" {
					outcome = "denied"
				}
				break
			}
			progress.Calls = append(progress.Calls, CanvasAgentToolReceiptV1{Step: step, Name: name, Label: label, Outcome: outcome})
		}
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	rows.Close()
	if e = productionAuthority(ctx, r.Pool, scope, run.Scope.ActorID, false); e != nil {
		return nil, e
	}
	return progress, nil
}
