package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"orafo/skills"
	"strings"
	"testing"
	"unicode/utf8"
)

func storyStagePrompt(a Attempt) string {
	p := []string{}
	for _, m := range a.Request.Messages {
		p = append(p, m.Content)
	}
	return strings.Join(p, "\n\n")
}

func TestStoryStageVisualVersionsAndLegacyCanonical(t *testing.T) {
	for _, v := range []struct {
		s    Skill
		hash string
	}{
		{builtinStoryShortV020(), "6d5f7815b77ab8c4d6de4c16028c179680ef997178b854c93510ad6fe277f37b"},
		{builtinStoryShortV021(), "1acb957b55083bc4087cdacbbd6545f3192fad8ba787a3ecaac84efc5ca8860e"},
		{builtinStoryShortV022(), "7bdc8448784abc52c5b391b4bdb358af3c77fb90f366ac6c9039f04f6bae265b"},
		{builtinCharacterPackageV1(), "8936fd51b6cf27eabc81eeac8d974604be03412276398758b2e6317da2d84b51"},
	} {
		if methodSkillHash(v.s) != v.hash {
			t.Fatal("published canonical changed", v.s.Version, methodSkillHash(v.s))
		}
	}
	p, e := skills.StoryShortV023()
	if e != nil || p.Metadata.DomainExecution.ImageContext != domain.StoryStageVisualContextV1 {
		t.Fatal(p, e)
	}
	s := builtinStoryShortV023()
	if e = s.DomainExecution.Validate(); e != nil {
		t.Fatal(e)
	}
	var round Skill
	if e = json.Unmarshal(marshal(s), &round); e != nil || !bytes.Equal(marshal(round), marshal(s)) {
		t.Fatal("roundtrip", e)
	}
	for _, bad := range []string{`null`, `"invented"`} {
		var got Skill
		if e = json.Unmarshal(bytes.Replace(marshal(s), []byte(`"imageContext":"stage-visual-v1"`), []byte(`"imageContext":`+bad), 1), &got); e == nil {
			t.Fatal("invalid discriminator accepted", bad)
		}
	}
	c := builtinCharacterPackageV101()
	c.DomainExecution.Character.ImageContext = domain.StoryStageVisualContextV1
	if c.DomainExecution.Validate() == nil {
		t.Fatal("story policy leaked to character")
	}
	domainImageWireSave(t, "stage-version-hashes", map[string]string{"story023": methodSkillHash(s), "story022": methodSkillHash(builtinStoryShortV022())})
}

func TestStoryStageVisualPGActualDirectionAndReferencedSample(t *testing.T) {
	ctx := context.Background()
	wire := domainImageHTTP(t)
	f, in, r := storyStageFixture(t, "character", func(f *promptFixture) { wire.configure(t, f) })
	r.Generation.Prompt = domainImageAuthorText + "。纯灰背景，单角色，全身，不要建筑或招牌。"
	p := storyStageAdmit(t, f, r)
	if len(p.Selection.Source.Blocks) != 0 || len(p.Selection.Source.Subjects) != 1 {
		t.Fatal("direction selection includes narrative", p.Selection.Source)
	}
	result, attempt := storyStageExecute(t, f, in.InvocationID, p.RunID)
	domainImageCheckWire(t, wire, 0, attempt, []string{in.InvocationID, p.RunID, r.Target.EntityID}, false)
	flat := storyStagePrompt(attempt)
	if strings.Contains(flat, storyStageUnrelated) || strings.Contains(flat, "旁白：带伞归家") || !strings.Contains(flat, "不加入商标；保护项 English 😀") {
		t.Fatal("direction source boundary", flat)
	}
	if attempt.Request.Messages[len(attempt.Request.Messages)-1].Content != r.Generation.Prompt {
		t.Fatal("author exact last message changed")
	}
	if len(attempt.Render.Excluded) != 1 || attempt.Render.Excluded[0] != "story-script-blocks:direction" {
		t.Fatal("source exclusion not recorded")
	}
	original := marshal(attempt)
	accepted := domainImageAcceptStory(t, f, in.InvocationID, 1, p.RunID, result)
	storyAdoptActualResult(t, f, in.InvocationID, 1, accepted.ResultID)
	storyAcceptActualGroup(t, f, in.InvocationID, 1)
	verifyStorySampleChoice(t, f, in.InvocationID)
	view, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	shot := view.Source.OrderedShots[0].Entity
	binding := domain.ID()
	step := domain.StoryMethodStepRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), Operation: domain.StoryMethodStructureOperationV1{Kind: "reference-direction", Direction: &domain.StoryMethodFirstFrameV1{BindingID: binding, ResultID: accepted.ResultID, Name: "原实际已审图"}}}
	plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, step)
	if e != nil {
		t.Fatal(e)
	}
	if got, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan}); e != nil || got.State != "applied" {
		t.Fatal(got, e)
	}
	first := StoryMethodMediaRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: shot.ID, Revision: shot.Revision}, Generation: StoryMethodMediaGenerationV1{Kind: "image", Prompt: domainImageAuthorText, Size: "1024x1024", ImageBinding: &domain.FilmRevisionRefV1{ID: binding, Revision: 1}}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 300}}
	fp := storyStageAdmit(t, f, first)
	fr, fa := storyStageExecute(t, f, in.InvocationID, fp.RunID)
	domainImageCheckWire(t, wire, 1, fa, []string{in.InvocationID, fp.RunID, binding, fp.Selection.Source.Image.AssetID}, true)
	flat = storyStagePrompt(fa)
	if strings.Contains(flat, storyStageUnrelated) || !strings.Contains(flat, "旁白：带伞归家。字幕：回家。作者原稿 English 41c88c07-8f57-4aa6-a27f-8fca3d09efa9 😀") || !strings.Contains(flat, "不是自动绘制的字样") {
		t.Fatal("shot semantics/source selection", flat)
	}
	for _, b := range fp.Selection.Source.Blocks {
		if !strings.Contains(flat, b.Text) {
			t.Fatal("actual anchored block changed")
		}
	}
	again, e := f.a.Repo.Attempt(ctx, attempt.OperationID)
	if e != nil || !bytes.Equal(marshal(again), original) {
		t.Fatal("original attempt changed", e)
	}
	domainImageWireSave(t, "stage-direction-preview", p)
	domainImageWireSave(t, "stage-direction-attempt", attempt)
	domainImageWireSave(t, "stage-sample-preview", fp)
	domainImageWireSave(t, "stage-sample-attempt", fa)
	final := domainImageAcceptStory(t, f, in.InvocationID, 2, fp.RunID, fr)
	storyAdoptActualResult(t, f, in.InvocationID, 2, final.ResultID)
	storyAcceptActualGroup(t, f, in.InvocationID, 2)
	view, e = f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	shot = view.Source.OrderedShots[0].Entity
	coverage := first
	coverage.Action = storyItemAction(t, f, in.InvocationID, 3)
	coverage.SessionID = domain.ID()
	coverage.Target = domain.FilmEntityRefV1{EntityID: shot.ID, Revision: shot.Revision}
	coverage.Generation.Prompt += "。本镜作者明确要求牌面文字 GO；不叠加旁白字幕。"
	cp := storyStageAdmit(t, f, coverage)
	_, ca := storyStageExecute(t, f, in.InvocationID, cp.RunID)
	domainImageCheckWire(t, wire, 2, ca, []string{in.InvocationID, cp.RunID, binding}, true)
	if cp.Selection.Source.Stage != "coverage" || strings.Contains(storyStagePrompt(ca), storyStageUnrelated) || !strings.Contains(storyStagePrompt(ca), "本镜作者明确要求牌面文字 GO") {
		t.Fatal("coverage actual source/current author changed")
	}
	for _, b := range cp.Selection.Source.Blocks {
		if !strings.Contains(storyStagePrompt(ca), b.Text) {
			t.Fatal("coverage actual block omitted")
		}
	}
	domainImageWireSave(t, "stage-coverage-preview", cp)
	domainImageWireSave(t, "stage-coverage-attempt", ca)
	domainImageWireSave(t, "stage-provider-wires", wire.bodies)
}

func TestStoryStageVisualPGUnicodeAndFixedDefinition(t *testing.T) {
	for _, test := range []string{"1500", "1501", "definition-after-admission"} {
		t.Run(test, func(t *testing.T) {
			ctx := context.Background()
			wire := domainImageHTTP(t)
			f, in, r := storyStageFixture(t, "prop", func(f *promptFixture) { wire.configure(t, f) })
			p, e := f.svc.PreviewStoryMethodMedia(ctx, f.scope, r)
			if e != nil {
				t.Fatal(e)
			}
			run, e := f.svc.prepareStoryMethodMedia(ctx, f.scope, r, p.Selection.Source)
			if e != nil {
				t.Fatal(e)
			}
			render := PromptRender{}
			if e = renderStoryStageVisual(run, &render); e != nil {
				t.Fatal(e)
			}
			parts := []string{}
			for _, m := range render.Messages {
				parts = append(parts, m.Content)
			}
			n := 1500
			if test == "1501" {
				n = 1501
			}
			padding := n - utf8.RuneCountInString(strings.Join(parts, "\n\n"))
			if padding < 0 {
				t.Fatal("fixture over bound")
			}
			r.Generation.Prompt += strings.Repeat("界", padding)
			p, e = f.svc.PreviewStoryMethodMedia(ctx, f.scope, r)
			if test == "1501" {
				if e == nil || !strings.Contains(e.Error(), "IMAGE_PROMPT_TOO_LONG") || len(wire.bodies) != 0 {
					t.Fatal("not blocked before provider", e)
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			got, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, CreateStoryMethodMediaV1{Request: r, ExpectedPreviewDigest: p.Digest})
			if e != nil || got.State != "applied" {
				t.Fatal(got, e)
			}
			if test == "definition-after-admission" {
				if _, e = f.s.Pool.Exec(ctx, `UPDATE story_method_invocations SET definition=definition-'imageContext' WHERE invocation_id=$1`, in.InvocationID); e != nil {
					t.Fatal(e)
				}
				tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
				if e != nil || len(tick.Dispatch) != 0 || len(wire.bodies) != 0 {
					t.Fatal("invalid policy dispatched", tick, e)
				}
				return
			}
			_, a := storyStageExecute(t, f, in.InvocationID, p.RunID)
			domainImageCheckWire(t, wire, 0, a, nil, false)
			if utf8.RuneCountInString(wire.bodies[0]["prompt"].(string)) != 1500 || a.Request.Messages[len(a.Request.Messages)-1].Content != r.Generation.Prompt {
				t.Fatal("Unicode/original bytes truncated")
			}
			domainImageWireSave(t, "stage-unicode1500-attempt", a)
		})
	}
}
