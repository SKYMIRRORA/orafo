package harness

import (
	"context"
	"testing"

	"orafo/internal/data"
	"orafo/internal/gateway"
)

var sandboxControlOrNegativeRequests = []string{
	"停止刚才的素材检查", "暂停当前素材检查", "继续刚才的素材检查", "恢复原视频检查",
	"取消当前音频检查", "刚才的素材检查停止一下", "不要检查素材，只讨论视频",
	"不需要你现在对这些素材做任何检查", "don't inspect the media", "Don’t inspect the media",
	"do not inspect current media", "I don't want you to inspect the media", "no media inspection",
	"stop the previous media inspection", "pause media inspection", "continue the media inspection",
	"resume the previous media inspection", "restore the original media inspection", "cancel media inspection",
	"不要\n检查当前素材", "don't\ninspect the media", "do not\ninspect current media", "not inspect the media",
	"Please inspect the immediate schedule", "inspect the median frame", "please reinspect the multimedia",
}

func TestSandboxInspectIntentConservativeNewRunGate(t *testing.T) {
	for _, text := range sandboxControlOrNegativeRequests {
		t.Run(text, func(t *testing.T) {
			if sandboxInspectIntent(text) {
				t.Fatal("control or negative request grants a fresh inspection", text)
			}
		})
	}
	for _, text := range []string{"检查当前项目素材的视频和配音", "请检验当前视频素材", "核验音频素材", "Please inspect the current project media", "inspect media, do not edit the project", "检查素材，不要修改作品", "inspection of the project media"} {
		t.Run(text, func(t *testing.T) {
			if !sandboxInspectIntent(text) {
				t.Fatal("explicit new inspection was denied", text)
			}
		})
	}
}

func TestSandboxPGControlIntentCannotAdmitFreshInspection(t *testing.T) {
	a, fixture, input, scope := sandboxDBFixture(t)
	ctx := context.Background()
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "owner"}
	for _, text := range sandboxControlOrNegativeRequests {
		t.Run(text, func(t *testing.T) {
			_, parent := personalTestTurn(t, a, p, text, input.ProjectID, input.BranchID, "")
			if parent.Scope.AllowsTool("sandbox_inspect") || !parent.Scope.AllowsTool("sandbox_report_read") {
				t.Fatal("control/negative turn acquired new-inspection permission or lost existing report reads", parent.Scope.AllowedTools)
			}
			parent, e := a.Repo.Transition(ctx, parent.ID, Running, "")
			if e != nil {
				t.Fatal(e)
			}
			call := gateway.ToolCall{ID: "must-not-start-original", Type: "function"}
			call.Function.Name, call.Function.Arguments = "sandbox_inspect", string(marshal(map[string]any{"assetIds": input.AssetIDs}))
			if _, e = a.executePersonalTool(ctx, parent, call); e == nil {
				t.Fatal("unlisted fresh-inspection tool was accepted")
			}
			// Recheck semantic authority inside the effectful helper too: an old
			// frozen scope or an attempted stale tool call cannot bypass the gate.
			if _, e = a.personalSandboxInspect(ctx, parent, call); e == nil {
				t.Fatal("control/negative intent passed the execution-side gate")
			}
		})
	}
	var inspections int
	if e := a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_inspections`).Scan(&inspections); e != nil || inspections != 0 || fixture.starts != 0 {
		t.Fatal("control/negative turn created or dispatched another inspection", inspections, fixture.starts, e)
	}
}
