package harness

import (
	"encoding/json"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"orafo/internal/drama"
	"strings"
	"unicode/utf8"
)

type DramaSpecialtyStoryPoint struct {
	BlockID string `json:"blockId"`
	Order   *int   `json:"order"`
}
type DramaSpecialtyCanonSelection struct {
	StoryPoint     DramaSpecialtyStoryPoint `json:"storyPoint"`
	FactIDs        []string                 `json:"factIds"`
	ProposedChange string                   `json:"proposedChange,omitempty"`
}
type DramaSpecialtyDeliverySelection struct {
	DeliveryRevisionID string `json:"deliveryRevisionId"`
	ReopenedProjectID  string `json:"reopenedProjectId,omitempty"`
}
type DramaSpecialtyEvaluationSelection struct {
	EvaluationIDs         []string `json:"evaluationIds"`
	DeidentifiedConfirmed bool     `json:"deidentifiedConfirmed"`
}
type DramaSpecialtySelection struct {
	ProfileRef creativeteam.SpecialtyProfileRef   `json:"profileRef"`
	Canon      *DramaSpecialtyCanonSelection      `json:"canon,omitempty"`
	Delivery   *DramaSpecialtyDeliverySelection   `json:"delivery,omitempty"`
	Evaluation *DramaSpecialtyEvaluationSelection `json:"evaluation,omitempty"`
}
type DramaSpecialtyContext struct {
	Selection DramaSpecialtySelection       `json:"selection"`
	Profile   creativeteam.SpecialtyBinding `json:"profile"`
}
type dramaSpecialtySource struct {
	SourceSchema string `json:"sourceSchema"`
	DataJSON     string `json:"dataJson"`
}

func isSpecialtyTask(taskType string) bool { _, ok := drama.SpecialtyTask(taskType); return ok }
func isPrivateCreativeTextTask(taskType string) bool {
	return isProfessionalTask(taskType) || isSpecialtyTask(taskType)
}

// Alias is a server-authored SQL identifier. The six specialties are exact
// matches; a new name or a profile field alone never grants private access.
func privateDramaTaskSQL(alias string) string {
	return "(" + alias + ".task_type LIKE 'professional.%' OR " + alias + ".task_type IN('canon.knowledge.audit','canon.change_impact','delivery.spec.compile','delivery.reopen.review','evaluation.case.design','evaluation.version.compare'))"
}

func validateDramaSpecialtySelection(taskType string, selection *DramaSpecialtySelection) error {
	task, specialty := drama.SpecialtyTask(taskType)
	if !specialty {
		if selection != nil {
			return invocationError("DRAMA_SPECIALTY_INVALID", "普通任务不能夹带专项选择")
		}
		return nil
	}
	if selection == nil {
		return invocationError("DRAMA_SPECIALTY_REQUIRED", "须明确选择固定专项和本次实际证据来源")
	}
	if selection.ProfileRef.Kind != "specialty_profile" || selection.ProfileRef.ID != task.ProfileID || selection.ProfileRef.Revision != 1 || !domain.ValidSHA256(selection.ProfileRef.Digest) {
		return invocationError("DRAMA_SPECIALTY_INVALID", "专项选择须精确匹配登记的职责、版本与完整摘要")
	}
	uuidList := func(ids []string, min, max int) bool {
		if ids == nil || len(ids) < min || len(ids) > max {
			return false
		}
		seen := map[string]bool{}
		for _, id := range ids {
			if !domain.ValidID(id) || seen[id] {
				return false
			}
			seen[id] = true
		}
		return true
	}
	switch task.SourceAdapter {
	case "canon.v1":
		c := selection.Canon
		if c == nil || selection.Delivery != nil || selection.Evaluation != nil || !domain.ValidID(c.StoryPoint.BlockID) || c.StoryPoint.Order == nil || *c.StoryPoint.Order < 0 || *c.StoryPoint.Order > 1000000 || !uuidList(c.FactIDs, 0, 200) {
			return invocationError("DRAMA_SPECIALTY_INVALID", "正史专项须明确原稿故事点与作者声明的故事时间，不从叙述顺序推断")
		}
		if taskType == "canon.change_impact" && (len(c.FactIDs) == 0 || strings.TrimSpace(c.ProposedChange) == "" || utf8.RuneCountInString(c.ProposedChange) > 2000) {
			return invocationError("DRAMA_SPECIALTY_INVALID", "影响建议须选择实际正史断言并声明本次拟议变更")
		}
		if taskType == "canon.knowledge.audit" && c.ProposedChange != "" {
			return invocationError("DRAMA_SPECIALTY_INVALID", "审阅任务不夹带未采用变更")
		}
	case "delivery.v1":
		d := selection.Delivery
		if d == nil || selection.Canon != nil || selection.Evaluation != nil || !domain.ValidID(d.DeliveryRevisionID) || taskType == "delivery.reopen.review" && !domain.ValidID(d.ReopenedProjectID) || taskType == "delivery.spec.compile" && d.ReopenedProjectID != "" {
			return invocationError("DRAMA_SPECIALTY_INVALID", "交付专项须明确正式交付版本；回开审阅还须选择真实导入工程")
		}
	case "evaluation.v1":
		e := selection.Evaluation
		if e == nil || selection.Canon != nil || selection.Delivery != nil || !e.DeidentifiedConfirmed || !uuidList(e.EvaluationIDs, 1, 16) || taskType == "evaluation.version.compare" && len(e.EvaluationIDs) != 2 {
			return invocationError("DRAMA_SPECIALTY_INVALID", "评测专项须明确本人去敏原例；版本比较需要恰好两个真实评价")
		}
	default:
		return invocationError("DRAMA_SPECIALTY_UNAVAILABLE", "专项来源适配器未注册")
	}
	return nil
}

func parseDramaSpecialtySelection(raw string) (*DramaSpecialtySelection, error) {
	if raw == "" {
		return nil, nil
	}
	var selected DramaSpecialtySelection
	if err := drama.StrictDecode(json.RawMessage(raw), &selected); err != nil {
		return nil, err
	}
	return &selected, nil
}
