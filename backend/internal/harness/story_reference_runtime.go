package harness

import (
	"context"
	"fmt"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"unicode/utf8"
)

const storyReferenceCompilerV1 = "orafo-story-seedream-image-v1"

func storyReferenceEnabled(run Run) bool {
	return run.StoryMethodMedia != nil && run.Modality == "image" && run.StoryMethodMedia.Source.ImageContext == domain.StorySeedreamVisualContextV1
}

// Optional fields are absent for all earlier fixed versions. They cannot be
// added to a video or to a legacy Run to change its provider after admission.
func validateStoryReferenceSelection(run Run) error {
	f := run.StoryMethodMedia
	bad := func() error {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "参考集合、固定通道与原方法版本无法核对")
	}
	if !storyReferenceEnabled(run) {
		if f.ReferenceProviderPlan != nil || f.Source.ReferenceSet != nil || f.Request.Generation.ReferenceSet != nil {
			return bad()
		}
		return nil
	}
	p, s, q := f.ReferenceProviderPlan, f.Source.ReferenceSet, f.Request.Generation.ReferenceSet
	if !p.Valid() || p.ConfigurationDigest != f.ConfigurationID || s == nil || q == nil || q.Validate() != nil || s.SchemaVersion != 1 || s.Images == nil || len(s.Images) != len(q.Bindings) || len(s.Images) > 3 || f.Source.Image != nil || f.Request.Generation.ImageBinding != nil || len(run.ReferenceInputs) != 0 || run.ReferenceModel != "" || run.ReferenceConfigurationID != "" {
		return bad()
	}
	copy := *s
	copy.Digest = ""
	if textRevisionHash(copy) != s.Digest {
		return bad()
	}
	seen := map[string]bool{}
	for i, x := range s.Images {
		v := x.Image
		if x.Index != i+1 || v.BindingID != q.Bindings[i].ID || v.BindingRevision != q.Bindings[i].Revision || !domain.ValidProjectRecipeID(v.SourceEntityID) || !domain.ValidProjectRecipeID(v.TakeID) || !domain.ValidProjectRecipeID(v.AssetID) || v.SourceEntityRevision < 1 || v.TakeRevision < 1 || v.VersionPolicy != "fixed" || map[string]string{"character": "identity", "location": "scene", "prop": "object"}[v.SourceEntityType] != v.Role || (v.Role != "identity" && v.Role != "scene" && v.Role != "object") || len(v.SHA256) != 64 || x.SubmittedSHA256 != v.SHA256 || v.Size < 1 || v.Size > 10_000_000 || v.Width <= 14 || v.Height <= 14 || seen[v.SourceEntityID] {
			return bad()
		}
		seen[v.SourceEntityID] = true
	}
	return nil
}

func renderStoryReference(run Run, render *PromptRender) error {
	if e := validateStoryMethodMediaRun(run); e != nil {
		return e
	}
	if !storyReferenceEnabled(run) || run.Goal != run.StoryMethodMedia.Request.Generation.Prompt {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "本次画面要求不是原固定请求")
	}
	if e := compileStoryVisualV3(run.StoryMethodMedia.Source, run.Goal, render); e != nil {
		return e
	}
	render.Compiler = storyReferenceCompilerV1
	for _, x := range run.StoryMethodMedia.Source.ReferenceSet.Images {
		label := map[string]string{"identity": "人物身份与外观", "scene": "场景结构与环境", "object": "道具形状与外观"}[x.Image.Role]
		render.Messages = append(render.Messages, gateway.Message{Role: "user", Content: fmt.Sprintf("参考图%d用于%s。保持对应主体的可见特征，按本次画面要求安排构图。", x.Index, label)})
		render.Sources = append(render.Sources, SourceMap{MessageIndex: len(render.Messages) - 1, Source: "story-reference:" + x.Image.BindingID + ":" + x.SubmittedSHA256, Revision: x.Image.BindingRevision})
	}
	render.EstimatedTokens = (utf8.RuneCount(marshal(render.Messages)) + 2) / 3
	RefreshRenderHash(render)
	return nil
}

func prepareStoryReferenceBytes(ctx context.Context, run Run, load func(context.Context, Scope, string) ([]byte, error)) (*gateway.ImageReferenceInputV1, error) {
	if e := validateStoryMethodMediaRun(run); e != nil {
		return nil, e
	}
	if !storyReferenceEnabled(run) {
		return nil, invocationError("STORY_METHOD_UNVERIFIABLE", "本任务未授权多参考通道")
	}
	out := &gateway.ImageReferenceInputV1{Images: []gateway.ImageReferenceBytesV1{}}
	for _, x := range run.StoryMethodMedia.Source.ReferenceSet.Images {
		if load == nil {
			return nil, invocationError("STORY_METHOD_MEDIA_UNAVAILABLE", "原图读取未配置")
		}
		v := x.Image
		raw, e := load(ctx, run.Scope, v.AssetID)
		if e != nil {
			return nil, e
		}
		if int64(len(raw)) != v.Size {
			return nil, invocationError("STORY_METHOD_SOURCE_CHANGED", "原图字节长度与固定来源不同")
		}
		out.Images = append(out.Images, gateway.ImageReferenceBytesV1{Index: x.Index, Role: v.Role, SHA256: v.SHA256, MIME: v.MIME, Width: v.Width, Height: v.Height, Orientation: 1, Data: raw})
	}
	return out, gateway.ValidateImageReferenceBytes(out)
}

func validateStoryReferenceAttempt(run Run, a Attempt) error {
	if !storyReferenceEnabled(run) {
		hasPlan := a.Request.ImageReferencePlan != nil || a.Request.ImageReferences != nil
		// Ordinary explicit multireference admission also authorizes a frozen
		// empty set. The stronger project/byte fence runs in PrepareAttempt.
		if run.ImageCapabilityID == gateway.SeedreamReferenceCapability && run.ImageReferencePlan.Valid() && reflect.DeepEqual(a.Request.ImageReferencePlan, run.ImageReferencePlan) && a.MethodConfigurationID == run.ImageCapabilityConfigurationID && a.Request.ImageReferences != nil && a.Request.ImageReferences.Images != nil && len(a.Request.ImageReferences.Images) == len(run.ReferenceAssetIDs) {
			return nil
		}
		if len(run.ReferenceAssetIDs) == 0 {
			if hasPlan {
				return invocationError("STORY_METHOD_MEDIA_INVALID", "本任务未授权多参考通道")
			}
			return nil
		}
		if a.Request.ImageReferencePlan == nil || a.Request.ImageReferences == nil || !reflect.DeepEqual(a.Request.ReferenceAssetIDs, run.ReferenceAssetIDs) {
			return &RuntimeError{"IMAGE_REFERENCE_INPUT_INVALID", "参考图不可用：派发的参考图与提交时不一致"}
		}
		return nil
	}
	if e := validateStoryReferenceSelection(run); e != nil {
		return e
	}
	if !reflect.DeepEqual(a.Request.ImageReferencePlan, run.StoryMethodMedia.ReferenceProviderPlan) || a.MethodConfigurationID != run.StoryMethodMedia.ConfigurationID {
		return invocationError("STORY_METHOD_CONFIGURATION_CONFLICT", "派发不能替换原参考服务")
	}
	var expected PromptRender
	if e := renderStoryReference(run, &expected); e != nil {
		return e
	}
	if !reflect.DeepEqual(expected, a.Render) || !reflect.DeepEqual(expected.Messages, a.Request.Messages) {
		return invocationError("STORY_METHOD_MEDIA_INVALID", "派发画面材料与原预览不同")
	}
	in := a.Request.ImageReferences
	if e := gateway.ValidateImageReferenceBytes(in); e != nil {
		return e
	}
	if len(in.Images) != len(run.StoryMethodMedia.Source.ReferenceSet.Images) {
		return invocationError("STORY_METHOD_MEDIA_INVALID", "派发不能删去或增加固定参考")
	}
	for i, x := range run.StoryMethodMedia.Source.ReferenceSet.Images {
		v := in.Images[i]
		r := x.Image
		if v.Index != x.Index || v.Role != r.Role || v.SHA256 != x.SubmittedSHA256 || v.MIME != r.MIME || int64(len(v.Data)) != r.Size || v.Width != r.Width || v.Height != r.Height {
			return invocationError("STORY_METHOD_MEDIA_INVALID", "派发参考顺序、用途或原件不同")
		}
	}
	return nil
}
