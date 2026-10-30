package harness

import (
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func validateDramaSpecialtyPayloadSource(b DramaTaskBinding, payload json.RawMessage) error {
	invalid := func() error {
		return invocationError("DRAMA_SPECIALTY_SOURCE_MISMATCH", "专项结果包含未选来源、改写原数值、未知锚点或超出实证范围的完成结论")
	}
	if b.Specialty == nil || len(b.Resources) != 1 {
		return invalid()
	}
	var source dramaSpecialtySource
	if json.Unmarshal(b.Resources[0].Data, &source) != nil {
		return invalid()
	}
	var out struct {
		StoryPoint DramaSpecialtyStoryPoint `json:"storyPoint"`
		Findings   []struct {
			RecordIDs []string `json:"recordIds"`
			BlockIDs  []string `json:"blockIds"`
			State     string   `json:"state"`
		} `json:"findings"`
		AffectedRecordIDs      []string `json:"affectedRecordIds"`
		DeliveryRevisionID     string   `json:"deliveryRevisionId"`
		SourceCoverageComplete bool     `json:"sourceCoverageComplete"`
		ApprovalState          string   `json:"approvalState"`
		ManifestEntries        []struct {
			RequirementID string `json:"requirementId"`
			Kind          string `json:"kind"`
			AssetID       string `json:"assetId"`
			SHA256        string `json:"sha256"`
			Size          int64  `json:"size"`
		} `json:"manifestEntries"`
		ReopenedProjectID string   `json:"reopenedProjectId"`
		ImportRecordID    string   `json:"importRecordId"`
		ArchiveSHA256     string   `json:"archiveSHA256"`
		ReopenConclusion  string   `json:"reopenConclusion"`
		EvaluationIDs     []string `json:"evaluationIds"`
		Cases             []struct {
			CaseID             string `json:"caseId"`
			SourceEvaluationID string `json:"sourceEvaluationId"`
		} `json:"cases"`
		LeftEvaluationID  string `json:"leftEvaluationId"`
		RightEvaluationID string `json:"rightEvaluationId"`
		Ratings           []struct {
			EvaluationID string `json:"evaluationId"`
			Score        int    `json:"score"`
		} `json:"ratings"`
	}
	if json.Unmarshal(payload, &out) != nil {
		return invalid()
	}
	switch b.TaskType {
	case "canon.knowledge.audit", "canon.change_impact":
		var v dramaSpecialtyCanonEvidence
		if json.Unmarshal([]byte(source.DataJSON), &v) != nil || !dramaJSONEqual(marshal(v.StoryPoint), marshal(out.StoryPoint)) {
			return invalid()
		}
		records, blocks, review := map[string]bool{}, map[string]bool{}, map[string]bool{}
		for _, block := range v.Document.Blocks {
			blocks[block.ID] = true
		}
		for _, fact := range v.Document.StoryState.Facts {
			records[fact.ID] = true
		}
		for _, k := range v.Document.StoryState.Knowledge {
			records[k.ID] = true
		}
		for _, o := range v.Document.StoryState.Obligations {
			records[o.ID] = true
		}
		if v.EditorialChecks != nil {
			for _, issue := range v.EditorialChecks.Checks.Issues {
				review[issue.RecordID] = true
			}
		}
		for _, f := range out.Findings {
			for _, id := range f.RecordIDs {
				if !records[id] || f.State == "supported_editorial_record" && review[id] {
					return invalid()
				}
			}
			for _, id := range f.BlockIDs {
				if !blocks[id] {
					return invalid()
				}
			}
		}
		if b.TaskType == "canon.change_impact" {
			affected := map[string]bool{}
			for _, id := range out.AffectedRecordIDs {
				if !records[id] {
					return invalid()
				}
				affected[id] = true
			}
			for _, id := range v.SelectedFactIDs {
				if !affected[id] {
					return invalid()
				}
			}
		}
	case "delivery.spec.compile", "delivery.reopen.review":
		var v data.SpecialtyDeliveryEvidence
		if json.Unmarshal([]byte(source.DataJSON), &v) != nil || out.DeliveryRevisionID != v.DeliveryRevisionID || out.SourceCoverageComplete != v.SourceCoverage.Complete || out.ApprovalState != v.Review.ApprovalState {
			return invalid()
		}
		if b.TaskType == "delivery.spec.compile" {
			if len(out.ManifestEntries) != len(v.Files) {
				return invalid()
			}
			files := map[string]domain.DeliveryFile{}
			for _, f := range v.Files {
				files[f.RequirementID] = f
			}
			seen := map[string]bool{}
			for _, f := range out.ManifestEntries {
				original, ok := files[f.RequirementID]
				if !ok || seen[f.RequirementID] || f.Kind != original.Kind || f.AssetID != original.AssetID || f.SHA256 != original.SHA256 || f.Size != original.Size {
					return invalid()
				}
				seen[f.RequirementID] = true
			}
		} else {
			if v.Reopen == nil || out.ReopenedProjectID != v.Reopen.ProjectID || out.ImportRecordID != v.Reopen.ImportRecordID || out.ArchiveSHA256 != v.Reopen.ArchiveSHA256 {
				return invalid()
			}
			var warnings []any
			if json.Unmarshal(v.Reopen.Warnings, &warnings) != nil || len(warnings) > 0 && out.ReopenConclusion != "needs_review" {
				return invalid()
			}
		}
	case "evaluation.case.design", "evaluation.version.compare":
		var v struct {
			Evaluations []data.SpecialtyEvaluationEvidence `json:"evaluations"`
		}
		if json.Unmarshal([]byte(source.DataJSON), &v) != nil {
			return invalid()
		}
		records := map[string]data.SpecialtyEvaluationEvidence{}
		for _, e := range v.Evaluations {
			records[e.EvaluationID] = e
		}
		if b.TaskType == "evaluation.case.design" {
			if !dramaJSONEqual(marshal(out.EvaluationIDs), marshal(b.Specialty.Selection.Evaluation.EvaluationIDs)) {
				return invalid()
			}
			seen := map[string]bool{}
			for _, c := range out.Cases {
				if _, ok := records[c.SourceEvaluationID]; !ok || seen[c.CaseID] {
					return invalid()
				}
				seen[c.CaseID] = true
			}
		} else {
			ids := b.Specialty.Selection.Evaluation.EvaluationIDs
			if len(ids) != 2 || out.LeftEvaluationID != ids[0] || out.RightEvaluationID != ids[1] || len(out.Ratings) != 2 {
				return invalid()
			}
			seen := map[string]bool{}
			for _, rating := range out.Ratings {
				original, ok := records[rating.EvaluationID]
				if !ok || seen[rating.EvaluationID] || rating.Score != original.Score {
					return invalid()
				}
				seen[rating.EvaluationID] = true
			}
		}
	default:
		return invalid()
	}
	return nil
}
