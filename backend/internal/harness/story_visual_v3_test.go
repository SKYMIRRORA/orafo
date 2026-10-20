package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/skills"
	"strings"
	"testing"
)

func TestStoryVisualV3TypedSelectionAndExplicitAuthorBytes(t *testing.T) {
	s := domain.StoryMethodMediaSourceV1{Stage: "sample", Target: domain.StoryMethodEntityV1{ID: "shot", Type: "shot", Title: "DO_NOT_SEND_TITLE", Content: "DO_NOT_SEND_TARGET_NARRATION", Properties: domain.Row{"notes": "DO_NOT_SEND_NOTES"}}, Subjects: []domain.StoryMethodEntityV1{{ID: "subject", Title: "DO_NOT_SEND_SUBJECT_TITLE", Content: "DO_NOT_SEND_SUBJECT_FREE_DESCRIPTION"}}}
	for _, kind := range []string{"scene", "action", "parenthetical", "dialogue", "character", "transition", "raw"} {
		s.Blocks = append(s.Blocks, domain.ScriptBlock{ID: kind, Kind: kind, Text: kind + " exact <>&\n😀", ContentRevision: 3})
	}
	goal := "作者明确要求画内文字 GO 与‘回家’ <>&\n😀"
	var render PromptRender
	if e := compileStoryVisualV3(s, goal, &render); e != nil {
		t.Fatal(e)
	}
	if len(render.Messages) != 4 || render.Messages[3].Content != goal || render.Compiler != storyVisualCompilerV3 {
		t.Fatal("author or block selection changed", render)
	}
	for i, b := range s.Blocks[:3] {
		if render.Messages[i].Content != b.Text || render.Sources[i].Revision != 3 {
			t.Fatal("typed author bytes changed")
		}
	}
	flat := storyStagePrompt(Attempt{Request: gateway.Request{Messages: render.Messages}})
	if strings.Contains(flat, "DO_NOT_SEND") {
		t.Fatal("free description automatically injected")
	}
	for _, b := range s.Blocks[3:] {
		if strings.Contains(flat, b.Text) || !strings.Contains(strings.Join(render.Excluded, "\n"), "story-method.block:"+b.ID+":"+b.Kind) {
			t.Fatal("excluded original not explained", b.Kind)
		}
	}
	// Typing is an explicit author classification, not a keyword filter.
	s.Blocks[1].Text = "作者在 action 中明确保留旁白这两个字，不能静默删词"
	if e := compileStoryVisualV3(s, goal, &render); e != nil || render.Messages[1].Content != s.Blocks[1].Text {
		t.Fatal("silently edited typed source", e)
	}
	for _, kind := range []string{"character", "location", "prop"} {
		s.Stage = "direction"
		s.Target.Type = kind
		s.Blocks = nil
		if e := compileStoryVisualV3(s, goal, &render); e != nil || len(render.Messages) != 1 || render.Messages[0].Content != goal {
			t.Fatal("direction consumed old free source", kind, e)
		}
	}
	s.Stage = "sample"
	s.Target.Type = "shot"
	s.Blocks = []domain.ScriptBlock{{Kind: "invented"}}
	if compileStoryVisualV3(s, goal, &render) == nil {
		t.Fatal("invented type accepted")
	}
}

func TestStoryVisualV3FixedPackageAndOldVersionsUnchanged(t *testing.T) {
	if methodSkillHash(builtinStoryShortV023()) != "5ad71e136f2e5c93823dd671d95a003440bfc0f47ff205f92e6282ab7036d299" {
		t.Fatal("old v023 changed")
	}
	p, e := skills.StoryShortV024()
	if e != nil || p.Metadata.DomainExecution.ImageContext != domain.StoryStageVisualContextV2 {
		t.Fatal(p, e)
	}
	s := builtinStoryShortV024()
	if s.Version != "0.2.4" || s.DomainExecution.Validate() != nil {
		t.Fatal("new fixed definition invalid")
	}
	var round Skill
	if e = json.Unmarshal(marshal(s), &round); e != nil || !bytes.Equal(marshal(s), marshal(round)) {
		t.Fatal("fixed bytes changed", e)
	}
	c := builtinCharacterPackageV101()
	c.DomainExecution.Character.ImageContext = domain.StoryStageVisualContextV2
	if c.DomainExecution.Validate() == nil {
		t.Fatal("story policy leaked to character")
	}
	for _, bad := range []string{`null`, `"invented"`} {
		var v Skill
		if json.Unmarshal(bytes.Replace(marshal(s), []byte(`"imageContext":"stage-visual-v2"`), []byte(`"imageContext":`+bad), 1), &v) == nil {
			t.Fatal("invalid policy accepted")
		}
	}
	domainImageWireSave(t, "visual-v3-definition", s)
}

func TestStoryVisualV3PGDirectionSampleReferenceAndOriginalSource(t *testing.T) {
	ctx := context.Background()
	wire := domainImageHTTP(t)
	f, in, r := storyVisualV3Fixture(t, "character", func(f *promptFixture) { wire.configure(t, f) })
	r.Generation.Prompt = "灰背景，单人物全身，无文字。作者明确要求 <>& 😀"
	p := storyVisualV3Admit(t, f, r)
	result, attempt := storyVisualV3Execute(t, f, in.InvocationID, p.RunID)
	storyVisualV3CheckWire(t, wire, 0, attempt, []string{in.InvocationID, p.RunID}, false)
	if len(attempt.Request.Messages) != 1 || attempt.Request.Messages[0].Content != r.Generation.Prompt || strings.Contains(storyStagePrompt(attempt), domainImageAuthorText) {
		t.Fatal("direction injected free subject")
	}
	accepted := domainImageAcceptStory(t, f, in.InvocationID, 1, p.RunID, result)
	storyAdoptActualResult(t, f, in.InvocationID, 1, accepted.ResultID)
	storyAcceptActualGroup(t, f, in.InvocationID, 1)
	verifyStorySampleChoice(t, f, in.InvocationID)
	v, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	shot := v.Source.OrderedShots[0].Entity
	binding := domain.ID()
	step := domain.StoryMethodStepRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), Operation: domain.StoryMethodStructureOperationV1{Kind: "reference-direction", Direction: &domain.StoryMethodFirstFrameV1{BindingID: binding, ResultID: accepted.ResultID, Name: "原实际人物参考"}}}
	plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, step)
	if e != nil {
		t.Fatal(e)
	}
	if got, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan}); e != nil || got.State != "applied" {
		t.Fatal(got, e)
	}
	r = StoryMethodMediaRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: shot.ID, Revision: shot.Revision}, Generation: StoryMethodMediaGenerationV1{Kind: "image", Prompt: "中景，她举伞。仅作者明确要求的画内文字 GO。", Size: "1024x1024", ImageBinding: &domain.FilmRevisionRefV1{ID: binding, Revision: 1}}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 300}}
	p2 := storyVisualV3Admit(t, f, r)
	_, a2 := storyVisualV3Execute(t, f, in.InvocationID, p2.RunID)
	storyVisualV3CheckWire(t, wire, 1, a2, []string{in.InvocationID, p2.RunID, binding}, true)
	if p2.Selection.Source.Target.Content == "" || len(p2.Selection.Source.Subjects) == 0 || p2.Selection.Source.Subjects[0].Content == "" {
		t.Fatal("original source erased")
	}
	if strings.Contains(storyStagePrompt(a2), p2.Selection.Source.Target.Content) || strings.Contains(storyStagePrompt(a2), domainImageAuthorText) || strings.Contains(storyStagePrompt(a2), r.Generation.Prompt+r.Generation.Prompt) {
		t.Fatal("free target or old direction became picture text")
	}
	if len(p2.Selection.Source.Blocks) != 1 || p2.Selection.Source.Blocks[0].Kind != "action" || len(a2.Request.Messages) != 2 {
		t.Fatal("actual typed source path missing")
	}
	for _, b := range p2.Selection.Source.Blocks {
		if b.Kind == "action" && !strings.Contains(storyStagePrompt(a2), b.Text) {
			t.Fatal("typed action changed")
		}
	}
	domainImageWireSave(t, "visual-v3-direction-preview", p)
	domainImageWireSave(t, "visual-v3-direction-attempt", attempt)
	domainImageWireSave(t, "visual-v3-sample-preview", p2)
	domainImageWireSave(t, "visual-v3-sample-attempt", a2)
	domainImageWireSave(t, "visual-v3-provider-wires", wire.bodies)
	domainImageWireSave(t, "visual-v3-invocation", v)
}
