package harness

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestCanvasAgentFinalReplyWholeJSONFence(t *testing.T) {
	raw := `{"reply":"只根据实际工具回执讨论。","proposal":null,"issues":[]}`
	for name, text := range map[string]string{
		"unfenced":                raw,
		"json LF":                 "```json\n" + raw + "\n```",
		"unlabelled LF":           "```\n" + raw + "\n```",
		"json CRLF":               "```json\r\n" + raw + "\r\n```",
		"outer JSON whitespace":   " \r\n\t```json\n" + raw + "\n```\t\r\n ",
		"backticks are JSON data": "```json\n" + string(marshal(canvasAgentReply{Reply: "正文中的三个反引号```属于数据。", Issues: []string{}})) + "\n```",
	} {
		t.Run(name, func(t *testing.T) {
			result := gateway.Result{Text: text}
			if err := validateCanvasAgentReply(canvasAgentUnitRun(), &result); err != nil {
				t.Fatal(err)
			}
			var reply canvasAgentReply
			if domain.StrictFilmJSON([]byte(result.Text), &reply, []string{"reply", "issues"}) != nil || reply.Proposal != nil || reply.Issues == nil {
				t.Fatal("wrapper was retained or the original final-reply contract changed")
			}
		})
	}
	for name, text := range map[string]string{
		"leading prose":             "以下是结果：\n```json\n" + raw + "\n```",
		"trailing prose":            "```json\n" + raw + "\n```\n以上是结果。",
		"two blocks":                "```json\n" + raw + "\n```\n```json\n" + raw + "\n```",
		"nested block":              "```json\n```json\n" + raw + "\n```\n```",
		"four backticks":            "````json\n" + raw + "\n````",
		"another language":          "```javascript\n" + raw + "\n```",
		"noncanonical language":     "```JSON\n" + raw + "\n```",
		"opening extra text":        "```json result\n" + raw + "\n```",
		"missing opening newline":   "```json" + raw + "\n```",
		"missing closing newline":   "```json\n" + raw + "```",
		"missing closing fence":     "```json\n" + raw,
		"closing indentation":       "```json\n" + raw + "\n  ```",
		"bare closing fence":        raw + "\n```",
		"text inside opening block": "```json\n说明\n" + raw + "\n```",
		"second JSON inside block":  "```json\n" + raw + "\n" + raw + "\n```",
	} {
		t.Run(name, func(t *testing.T) {
			result := gateway.Result{Text: text}
			before := result
			if err := validateCanvasAgentReply(canvasAgentUnitRun(), &result); err == nil || !reflect.DeepEqual(before, result) {
				t.Fatal("ambiguous wrapper was extracted or a rejected original was changed")
			}
		})
	}
}

func TestCanvasAgentFencedReplyKeepsOriginalValidationAndAuthority(t *testing.T) {
	for name, raw := range map[string]string{
		"missing proposal":     `{"reply":"结果","issues":[]}`,
		"duplicate key":        `{"reply":"甲","reply":"乙","proposal":null,"issues":[]}`,
		"nested duplicate":     `{"reply":"待审","proposal":{"title":"甲","title":"乙","prompt":"正文"},"issues":[]}`,
		"foreign target":       `{"reply":"待审","proposal":{"title":"甲","prompt":"正文","targetObjectId":"other"},"issues":[]}`,
		"hidden generation":    `{"reply":"结果","proposal":null,"issues":[],"generationStarted":true}`,
		"size override":        `{"reply":"结果","proposal":null,"issues":[],"size":"1536x864"}`,
		"null issues":          `{"reply":"结果","proposal":null,"issues":null}`,
		"reply rune limit":     string(marshal(canvasAgentReply{Reply: strings.Repeat("字", 4001), Issues: []string{}})),
		"title rune limit":     string(marshal(canvasAgentReply{Reply: "待审", Proposal: &canvasTextProposal{Title: strings.Repeat("字", 121), Prompt: "原文"}, Issues: []string{}})),
		"prompt rune limit":    string(marshal(canvasAgentReply{Reply: "待审", Proposal: &canvasTextProposal{Title: "标题", Prompt: strings.Repeat("字", 24001)}, Issues: []string{}})),
		"issue rune limit":     string(marshal(canvasAgentReply{Reply: "结果", Issues: []string{strings.Repeat("字", 501)}})),
		"whole response bytes": strings.Repeat(" ", 128000) + `{"reply":"结果","proposal":null,"issues":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			for _, text := range []string{raw, "```json\n" + raw + "\n```"} {
				result := gateway.Result{Text: text}
				if err := validateCanvasAgentReply(canvasAgentUnitRun(), &result); err == nil {
					t.Fatal("a wrapper bypassed the original structure or length validation")
				}
			}
		})
	}
	for _, field := range []string{"artifacts", "artifactRefs"} {
		t.Run(field, func(t *testing.T) {
			result := gateway.Result{Text: "```json\n" + `{"reply":"结果","proposal":null,"issues":[]}` + "\n```"}
			if field == "artifacts" {
				result.Artifacts = []gateway.Artifact{{Name: "unrequested.png", MIME: "image/png", Data: []byte("unrequested")}}
			} else {
				result.ArtifactRefs = []string{"take:unrequested"}
			}
			if err := validateCanvasAgentReply(canvasAgentUnitRun(), &result); err == nil {
				t.Fatal("a wrapper enabled generated media in a final text reply")
			}
		})
	}
	for _, test := range []struct {
		name    string
		version int
		goal    string
		want    bool
	}{
		{"v1 explicit current edit stays reviewable", 1, "请修改当前节点描述", true},
		{"v1 discussion never becomes a write", 1, "不要修改，先讨论", false},
		{"v2 final prose cannot replace tool receipt", 2, "请修改当前节点描述", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			run := canvasAgentUnitRun()
			run.CanvasAgent.SchemaVersion, run.Goal = test.version, test.goal
			before := string(marshal(run))
			result := gateway.Result{Text: "```json\n" + `{"reply":"请审阅。","proposal":{"title":"夜景","prompt":"原完整描述。"},"issues":[]}` + "\n```"}
			if err := validateCanvasAgentReply(run, &result); err != nil {
				t.Fatal(err)
			}
			var reply canvasAgentReply
			if json.Unmarshal([]byte(result.Text), &reply) != nil || (reply.Proposal != nil) != test.want || string(marshal(run)) != before {
				t.Fatal("wrapper changed the existing proposal permission or immutable Run")
			}
		})
	}
}

func TestCanvasAgentCapturedFinalReplyFenceReplay(t *testing.T) {
	file := filepath.Join("testdata", "canvas_final_reply_fence_20261020.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		RunID                    string         `json:"runId"`
		OriginalState            string         `json:"originalState"`
		OriginalAttemptStatus    string         `json:"originalAttemptStatus"`
		OriginalErrorCode        string         `json:"originalErrorCode"`
		TextSHA256               string         `json:"textSHA256"`
		CanvasAgentSchemaVersion int            `json:"canvasAgentSchemaVersion"`
		Goal                     string         `json:"goal"`
		Result                   gateway.Result `json:"result"`
	}
	if err = json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(fixture.Result.Text))
	if fixture.RunID != "87a987a5-ddc7-470f-a02d-12a7619aa048" || fixture.OriginalState != "failed" || fixture.OriginalAttemptStatus != "failed" || fixture.OriginalErrorCode != "CANVAS_AGENT_REPLY_INVALID" || fixture.TextSHA256 != "5345980b8841f50962a672062ac020fc260b779019a866fd9f240fd5c52854ea" || hex.EncodeToString(sum[:]) != fixture.TextSHA256 || fixture.CanvasAgentSchemaVersion != 2 {
		t.Fatal("captured original failed response identity or bytes changed")
	}
	var strict canvasAgentReply
	if domain.StrictFilmJSON([]byte(fixture.Result.Text), &strict, []string{"reply", "issues"}) == nil {
		t.Fatal("fixture does not reproduce the original strict-JSON format failure")
	}
	run := Run{ID: fixture.RunID, State: Failed, Goal: fixture.Goal, CanvasAgent: &CanvasAgentBindingV1{SchemaVersion: 2}}
	result := fixture.Result
	if err = validateCanvasAgentReply(run, &result); err != nil {
		t.Fatal("exact captured reply failed pure local replay", err)
	}
	var reply canvasAgentReply
	if domain.StrictFilmJSON([]byte(result.Text), &reply, []string{"reply", "issues"}) != nil || reply.Proposal != nil || len(reply.Issues) != 0 || fixture.Result.Text == result.Text {
		t.Fatal("captured final reply was not canonicalized under the same V2 authority")
	}
	result.Text = fixture.Result.Text
	if !reflect.DeepEqual(result, fixture.Result) || run.State != Failed {
		t.Fatal("replay changed original result metadata or pretended the failed Run recovered")
	}
	after, err := os.ReadFile(file)
	if err != nil || !reflect.DeepEqual(raw, after) {
		t.Fatal("pure replay changed the captured original evidence", err)
	}
	t.Log("Exact captured final reply accepted in pure local replay; original failed Run unchanged; no Repository, Gateway call, provider request or billing operation")
}
