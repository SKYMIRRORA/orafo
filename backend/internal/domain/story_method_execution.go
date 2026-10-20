package domain

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Aggregate limits are not a creative Run Budget. A child keeps the existing
// single-operation budget contract; the method reserves totals across up to
// 36 shots, speech items and explicit local operations without widening it.
type StoryMethodBudgetV1 struct {
	MaxProviderOperations int   `json:"maxProviderOperations"`
	MaxImages             int   `json:"maxImages"`
	MaxVideos             int   `json:"maxVideos"`
	MaxSpeechSegments     int   `json:"maxSpeechSegments"`
	MaxOutputTokens       int64 `json:"maxOutputTokens"`
	MaxLocalOperations    int   `json:"maxLocalOperations"`
	MaxDurationSeconds    int   `json:"maxDurationSeconds"`
}

func (b StoryMethodBudgetV1) Validate() error {
	if b.MaxProviderOperations < 0 || b.MaxProviderOperations > 1024 || b.MaxImages < 0 || b.MaxImages > 256 || b.MaxVideos < 0 || b.MaxVideos > 144 || b.MaxSpeechSegments < 0 || b.MaxSpeechSegments > 512 || b.MaxOutputTokens < 0 || b.MaxOutputTokens > 4_194_304 || b.MaxLocalOperations < 1 || b.MaxLocalOperations > 4096 || b.MaxDurationSeconds < 60 || b.MaxDurationSeconds > 604800 {
		return E("story_method_budget_invalid", "请明确本次方法的制作数量、输出和时限预算")
	}
	if b.MaxImages > b.MaxProviderOperations || b.MaxVideos > b.MaxProviderOperations || b.MaxSpeechSegments > b.MaxProviderOperations {
		return E("story_method_budget_invalid", "单类制作额度不能超过总外部请求额度")
	}
	return nil
}

type StoryMethodSourceRefV1 struct {
	SourceID       string `json:"sourceId"`
	SnapshotDigest string `json:"snapshotDigest"`
}

type StoryMethodOriginalIdeaV1 struct {
	Idea          string `json:"idea"`
	BriefID       string `json:"briefId"`
	BriefRevision int64  `json:"briefRevision"`
	BriefDigest   string `json:"briefDigest"`
}

func StoryMethodOriginalDigest(v StoryMethodOriginalIdeaV1) string {
	b, _ := json.Marshal(v)
	return ScriptHash(string(b))
}

// Exactly one original or saved source. An existing source cannot smuggle an
// outline command ID: the immutable slice1 receipt resolves its actual union.
type StoryMethodInputV1 struct {
	Original *StoryMethodOriginalIdeaV1 `json:"original"`
	Saved    *StoryMethodSourceRefV1    `json:"saved"`
	Visual   string                     `json:"visual"`
	Sound    string                     `json:"sound"`
	Goal     string                     `json:"goal"`
}

func (v StoryMethodInputV1) Validate() error {
	if (v.Original == nil) == (v.Saved == nil) || strings.TrimSpace(v.Goal) == "" || len(v.Goal) > 8000 || (v.Visual != "video" && v.Visual != "still") || (v.Sound != "voice" && v.Sound != "silent") {
		return E("story_method_input_invalid", "请选择明确原话或已保存原稿，并核对画面、声音和本次目标")
	}
	if v.Saved != nil && (!ValidProjectRecipeID(v.Saved.SourceID) || !ValidSHA256(v.Saved.SnapshotDigest)) {
		return E("story_method_input_invalid", "已有原稿需要完整的原来源记录")
	}
	if v.Original != nil && (strings.TrimSpace(v.Original.Idea) == "" || len(v.Original.Idea) > 8000 || !ValidProjectRecipeID(v.Original.BriefID) || v.Original.BriefRevision < 1 || !ValidSHA256(v.Original.BriefDigest)) {
		return E("story_method_input_invalid", "原话与明确简报版本不完整")
	}
	return nil
}

func (v *StoryMethodInputV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodInputV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"visual", "sound", "goal"}); e != nil {
		return e
	}
	*v = StoryMethodInputV1(p)
	return v.Validate()
}

// An item is a real subject, never a placeholder Asset/Run. Groups with no
// available subjects have explicit blockers and cannot pass by an empty set.
type StoryMethodItemSeedV1 struct {
	ID             string   `json:"id"`
	Key            string   `json:"key"`
	Kind           string   `json:"kind"`
	EntityID       string   `json:"entityId"`
	RequirementIDs []string `json:"requirementIds"`
	State          string   `json:"state"`
}
type StoryMethodGroupSeedV1 struct {
	ID       string                  `json:"id"`
	Key      string                  `json:"key"`
	State    string                  `json:"state"`
	Items    []StoryMethodItemSeedV1 `json:"items"`
	Blockers []string                `json:"blockers"`
}
type StoryMethodExpansionV1 struct {
	SchemaVersion int                      `json:"schemaVersion"`
	InvocationID  string                   `json:"invocationId"`
	SourceDigest  string                   `json:"sourceDigest"`
	Groups        []StoryMethodGroupSeedV1 `json:"groups"`
}

// Stable IDs do not depend on list position: reordering a source or locally
// redoing a shot must not silently change its operation/subject identity.
func StoryMethodDerivedID(invocation, purpose, key string) string {
	return FilmDerivedID(invocation, "story-method-v1/"+purpose, key)
}

func ExpandStoryMethodV1(invocation string, input StoryMethodInputV1, source *StoryMethodSourceSnapshotV1) (StoryMethodExpansionV1, error) {
	out := StoryMethodExpansionV1{SchemaVersion: 1, InvocationID: invocation, Groups: []StoryMethodGroupSeedV1{}}
	if !ValidProjectRecipeID(invocation) {
		return out, E("story_method_input_invalid", "方法执行身份无效")
	}
	if e := input.Validate(); e != nil {
		return out, e
	}
	if input.Saved != nil {
		if source == nil {
			return out, E("story_method_source_changed", "原稿记录不可核对")
		}
		digest, e := StoryMethodSnapshotDigest(*source)
		if e != nil || digest != input.Saved.SnapshotDigest {
			return out, E("story_method_source_changed", "原稿摘要不一致")
		}
		out.SourceDigest = digest
	} else if source != nil {
		return out, E("story_method_input_invalid", "原话入口不能夹带另一份原稿")
	} else {
		out.SourceDigest = StoryMethodOriginalDigest(*input.Original)
	}
	return expandStoryMethodGroupsV1(invocation, input, source, out.SourceDigest)
}

// The repository calls this only after proving the current immutable lineage.
// It does not manufacture a capture receipt or alter the original input union.
func ExpandStoryMethodCurrentSourceV1(invocation string, input StoryMethodInputV1, source StoryMethodSourceSnapshotV1) (StoryMethodExpansionV1, error) {
	if !ValidProjectRecipeID(invocation) {
		return StoryMethodExpansionV1{}, E("story_method_input_invalid", "方法执行身份无效")
	}
	if e := input.Validate(); e != nil {
		return StoryMethodExpansionV1{}, e
	}
	if e := source.Source.Validate(); e != nil {
		return StoryMethodExpansionV1{}, e
	}
	if source.SchemaVersion != 1 || source.Kind != "story-method-source-snapshot" {
		return StoryMethodExpansionV1{}, E("story_method_source_invalid", "原稿类型无法核对")
	}
	digest, e := StoryMethodSnapshotDigest(source)
	if e != nil {
		return StoryMethodExpansionV1{}, e
	}
	return expandStoryMethodGroupsV1(invocation, input, &source, digest)
}

func expandStoryMethodGroupsV1(invocation string, input StoryMethodInputV1, source *StoryMethodSourceSnapshotV1, digest string) (StoryMethodExpansionV1, error) {
	out := StoryMethodExpansionV1{SchemaVersion: 1, InvocationID: invocation, SourceDigest: digest, Groups: []StoryMethodGroupSeedV1{}}
	add := func(group *StoryMethodGroupSeedV1, kind, key, entity string, requirements []string) {
		group.Items = append(group.Items, StoryMethodItemSeedV1{ID: StoryMethodDerivedID(invocation, "item/"+group.Key, key), Key: key, Kind: kind, EntityID: entity, RequirementIDs: requirements, State: "waiting_input"})
	}
	for _, stage := range storyMethodStages {
		g := StoryMethodGroupSeedV1{ID: StoryMethodDerivedID(invocation, "group", stage.id), Key: stage.id, State: "blocked", Items: []StoryMethodItemSeedV1{}, Blockers: []string{}}
		switch stage.id {
		case "structure":
			g.State = "waiting_input"
			entity := ""
			if source != nil {
				entity = source.ScriptEntity.ID
			}
			add(&g, "script", "structure", entity, []string{})
			if source != nil {
				for _, issue := range source.MissingItems {
					if issue.BlocksShotWork {
						g.Blockers = append(g.Blockers, issue.Code)
					}
				}
			}
		case "direction":
			if source != nil {
				for _, entity := range source.ReferencedEntities {
					add(&g, entity.Type, entity.ID, entity.ID, []string{})
				}
			}
			if len(g.Items) == 0 {
				g.Blockers = append(g.Blockers, "explicit_direction_subjects_or_no_subject_review_required")
			}
		case "sample":
			g.Blockers = append(g.Blockers, "explicit_sample_shot_required")
		case "coverage":
			if source != nil {
				if len(source.OrderedShots) > 36 {
					return out, E("story_method_source_invalid", "本方法最多支持36镜，请明确拆分作品")
				}
				seen := map[string]bool{}
				for _, shot := range source.OrderedShots {
					if !ValidProjectRecipeID(shot.Entity.ID) || seen[shot.Entity.ID] {
						return out, E("story_method_source_invalid", "镜头身份重复或无效")
					}
					seen[shot.Entity.ID] = true
					requirements := []string{}
					for _, r := range shot.Requirements {
						requirements = append(requirements, r.ID)
					}
					add(&g, "shot", shot.Entity.ID, shot.Entity.ID, requirements)
				}
			}
			if len(g.Items) == 0 {
				g.Blockers = append(g.Blockers, "shot_mapping_required")
			}
		case "sound-edit":
			add(&g, "edit", "edit", "", []string{})
			if input.Sound == "voice" {
				g.Blockers = append(g.Blockers, "explicit_speech_document_and_usage_required")
			} else {
				g.Blockers = append(g.Blockers, "silent_route_brief_and_author_review_required")
			}
		case "package":
			g.Blockers = append(g.Blockers, "fixed_render_and_delivery_requirements_required")
		default:
			return out, fmt.Errorf("unhandled story method group %q", stage.id)
		}
		out.Groups = append(out.Groups, g)
	}
	return out, nil
}
