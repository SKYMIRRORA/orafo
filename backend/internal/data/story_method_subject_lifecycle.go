package data

import "orafo/internal/domain"

func (x *commandTx) applyStoryScriptSubjectLifecycle(d *domain.ScriptDocument, scriptRevision int64, field string, raw any) error {
	kind := "story-subject-update"
	if field == "storySubjectRemove" {
		kind = "story-subject-remove"
	}
	if !x.storySubjectAllowed || x.film == nil || x.film.kind != kind {
		return domain.E("story_method_action_invalid", "主体关联修改须从原方法明确预览并确认")
	}
	var ref string
	var entity domain.FilmEntityRefV1
	var revision int64
	var requirements []string
	if field == "storySubjectUpdate" {
		var v domain.StoryMethodSubjectUpdateV1
		if e := strictValue(raw, &v); e != nil {
			return e
		}
		if e := v.Validate(); e != nil {
			return e
		}
		ref, entity, revision, requirements = v.ReferenceID, v.Entity, v.ScriptRevision, v.RequirementIDs
	} else {
		var v domain.StoryMethodSubjectRemoveV1
		if e := strictValue(raw, &v); e != nil {
			return e
		}
		if e := v.Validate(); e != nil {
			return e
		}
		ref, entity, revision = v.ReferenceID, v.Entity, v.ScriptRevision
	}
	if revision != scriptRevision {
		return domain.E("story_method_source_changed", "原剧本版本已变化，请重新核对完整关联")
	}
	index := -1
	for i, v := range d.SubjectReferences {
		if v.ID == ref {
			index = i
			break
		}
	}
	if index < 0 || d.SubjectReferences[index].EntityID != entity.EntityID {
		return domain.E("story_method_subject_invalid", "原关联不存在或不属于这个主体")
	}
	original := d.SubjectReferences[index]
	r, e := x.load("entity", entity.EntityID, false)
	if e != nil {
		return e
	}
	if r["type"] != original.Kind || int64(domain.Number(r, "revision")) != entity.Revision {
		return domain.E("story_method_source_changed", "原主体类型或版本已变化")
	}
	if field == "storySubjectRemove" {
		d.SubjectReferences = append(d.SubjectReferences[:index], d.SubjectReferences[index+1:]...)
		return domain.ValidateScript(*d)
	}
	oldSet := map[string]bool{}
	for _, id := range original.RequirementIDs {
		oldSet[id] = true
	}
	same := len(oldSet) == len(requirements)
	for _, id := range requirements {
		same = same && oldSet[id]
		valid := false
		for _, r := range d.Requirements {
			if r.ID == id && r.Disposition == "active" && domain.ScriptAnchorCurrent(*d, r.Anchor) {
				for _, link := range d.Links {
					if !link.Deleted && link.RequirementID == id {
						shot, e := x.load("entity", link.TargetEntityID, false)
						if e != nil {
							return e
						}
						valid = valid || shot["type"] == "shot"
					}
				}
			}
		}
		if !valid {
			return domain.E("story_method_subject_invalid", "主体只能关联当前有效原文要求及其真实镜头")
		}
	}
	if same {
		return domain.E("no_change", "主体出现位置没有变化")
	}
	d.SubjectReferences[index].RequirementIDs = append([]string{}, requirements...)
	return domain.ValidateScript(*d)
}
