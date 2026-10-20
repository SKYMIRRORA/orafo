package data

import (
	"orafo/internal/domain"
)

// Only the concrete original-method bridge may authorize this composite use
// of the two original primitives; ordinary script.save remains non-creating.
type storySubjectMutation = domain.StoryMethodSubjectCommandV1

func (x *commandTx) applyStoryScriptSubject(d *domain.ScriptDocument, raw any) error {
	if !x.storySubjectAllowed || x.film == nil || x.film.kind != "story-subject-associate" {
		return domain.E("story_method_action_invalid", "主体创建与关联须从原方法明确预览并确认")
	}
	var v storySubjectMutation
	if e := strictValue(raw, &v); e != nil {
		return e
	}
	if e := v.Request.Validate(); e != nil {
		return e
	}
	if !domain.ValidID(v.EntityID) || !domain.ValidID(v.ReferenceID) {
		return domain.E("story_method_subject_invalid", "主体操作身份不可核对")
	}
	if v.EntityID != domain.StoryMethodDerivedID(x.c.CorrelationID, "subject", "entity") || v.ReferenceID != domain.StoryMethodDerivedID(x.c.CorrelationID, "subject", "reference") {
		return domain.E("story_method_subject_invalid", "主体身份须属于原方法动作")
	}
	for _, id := range v.Request.RequirementIDs {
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
	entityID := v.EntityID
	if v.Request.Existing != nil {
		entityID = v.Request.Existing.EntityID
		r, e := x.load("entity", entityID, false)
		if e != nil {
			return e
		}
		if r["type"] != v.Request.Kind || int64(domain.Number(r, "revision")) != v.Request.Existing.Revision {
			return domain.E("story_method_source_changed", "已有主体类型或版本已变化")
		}
	} else {
		original := x.c
		c := v.Request.Create
		x.c.Type = "entity.create"
		x.c.Payload = marshalJSON(domain.Row{"id": entityID, "type": v.Request.Kind, "title": c.Title, "content": c.Description, "properties": domain.Row{"notes": c.Protection}})
		e := x.apply()
		// Preview's original primitive may discover scope and revision guards.
		original.Scope, original.ExpectedRevisions = x.c.Scope, x.c.ExpectedRevisions
		x.c = original
		if e != nil {
			return e
		}
	}
	for _, existing := range d.SubjectReferences {
		if existing.EntityID == entityID {
			return domain.E("story_method_subject_invalid", "本稿已关联这个主体，请保留原关联核对")
		}
	}
	d.SubjectReferences = append(d.SubjectReferences, domain.ScriptSubjectReferenceV1{ID: v.ReferenceID, EntityID: entityID, Kind: v.Request.Kind, RequirementIDs: append([]string{}, v.Request.RequirementIDs...)})
	return domain.ValidateScript(*d)
}
