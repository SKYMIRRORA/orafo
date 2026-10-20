package data

import (
	"orafo/internal/domain"
)

// ImportBriefDocument keeps requirements while requiring the receiving project
// to confirm imported interpretations and actual member assignments.
func ImportBriefDocument(r domain.Row, ids map[string]string) (domain.Row, error) {
	d := briefDocument(fromAPI(r))
	m := domain.DecodeRow(remapArchive(asRow(d), ids))
	if e := strictValue(m, &d); e != nil {
		return nil, e
	}
	for i := range d.Facts {
		f := &d.Facts[i]
		if f.Status == "confirmed" {
			f.Status = "assumed"
			f.Source.Label += "（导入来源，待本项目确认）"
		}
		f.ConfirmedBy = ""
		if f.Source.Kind == "entity" {
			f.Source.Revision = 1
		}
	}
	for i := range d.Constraints {
		if d.Constraints[i].Source.Kind == "entity" {
			d.Constraints[i].Source.Revision = 1
		}
	}
	for i := range d.Questions {
		d.Questions[i].AssigneeID = ""
	}
	for i := range d.Deliverables {
		d.Deliverables[i].ApproverID = ""
	}
	if e := validateBrief(&d); e != nil {
		return nil, e
	}
	return asRow(d), nil
}
func (x *commandTx) importBriefReferences(references []domain.Row, ids map[string]string) error {
	for _, row := range references {
		mapped := domain.DecodeRow(remapArchive(row, ids))
		var spec domain.ReferenceSpec
		if e := strictValue(mapped["spec"], &spec); e != nil {
			return e
		}
		spec.SourceRevision = 1
		if spec.Status == "confirmed" {
			spec.Status = "proposed"
			spec.Origin = "suggestion"
		}
		if e := validReference(spec); e != nil {
			return e
		}
		source := domain.DecodeRow(mapped["sourceSnapshot"])
		source["entityRevision"] = float64(1)
		var target any
		if spec.TargetEntityID != "" {
			target = spec.TargetEntityID
		}
		if e := x.insert("referenceBinding", domain.Row{"id": mapped["id"], "source_entity_id": spec.SourceEntityID, "target_entity_id": target, "spec": asRow(spec), "source_snapshot": source, "confirmed_by": nil}); e != nil {
			return e
		}
	}
	return nil
}
func ValidateBriefArchive(brief domain.Row, references []domain.Row, kinds map[string]string) error {
	if brief["document"] != nil {
		d := briefDocument(fromAPI(brief))
		if e := validateBrief(&d); e != nil {
			return e
		}
		for _, f := range d.Facts {
			if f.SubjectEntityID != "" && kinds[f.SubjectEntityID] != "entity" {
				return domain.E("invalid_archive", "简报事实作用对象缺失")
			}
			if f.Source.Kind == "binding" && kinds[f.Source.BindingID] != "referenceBinding" {
				return domain.E("invalid_archive", "简报引用证据缺失")
			}
		}
	}
	for _, r := range references {
		var spec domain.ReferenceSpec
		if e := strictValue(r["spec"], &spec); e != nil {
			return e
		}
		if e := validReference(spec); e != nil {
			return e
		}
		if spec.TargetEntityID != "" && kinds[spec.TargetEntityID] != "entity" {
			return domain.E("invalid_archive", "参考目标对象缺失")
		}
		if spec.TakeID != "" && kinds[spec.TakeID] != "take" {
			return domain.E("invalid_archive", "参考固定素材缺失")
		}
		if domain.String(r, "sourceEntityId") != spec.SourceEntityID {
			return domain.E("invalid_archive", "参考源身份不一致")
		}
	}
	return nil
}
