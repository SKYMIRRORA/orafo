package council

import (
	"context"
	"encoding/json"
	"errors"
	"orafo/internal/data"
	"orafo/internal/harness"
)

type observedTurnRunner interface {
	EnsureCouncilObservedTurn(context.Context, harness.Scope, string, string, string, string, string, int) (harness.Run, error)
}
type observationExcerpt struct {
	ID          string   `json:"id"`
	ToolName    string   `json:"toolName"`
	Status      string   `json:"status"`
	ObservedAt  string   `json:"observedAt,omitempty"`
	SourceType  string   `json:"sourceType,omitempty"`
	SourceURL   string   `json:"sourceUrl,omitempty"`
	Coverage    string   `json:"coverage,omitempty"`
	Gaps        []string `json:"gaps,omitempty"`
	DataExcerpt string   `json:"dataExcerpt,omitempty"`
	ContentHash string   `json:"originalContentHash"`
}

// Whole-context budgeting happens after opinions, signals and raw failed drafts
// are frozen. Only this explicit model view shrinks; original receipts never do.
func observationContext(base []byte, r data.CouncilReport) ([]byte, string, error) {
	if len(r.Observations) == 0 {
		return base, "", nil
	}
	var payload map[string]json.RawMessage
	if e := json.Unmarshal(base, &payload); e != nil {
		return nil, "", e
	}
	for _, limit := range []int{600, 300, 100, 0} {
		view := observationMaterial(r)
		for i := range view {
			if limit == 0 {
				view[i].DataExcerpt = ""
				view[i].ObservedAt = ""
				view[i].SourceType = ""
				view[i].SourceURL = ""
				view[i].Coverage = ""
				view[i].Gaps = nil
			} else {
				view[i].DataExcerpt = excerpt(string(r.Observations[i].Data), limit)
				view[i].SourceURL = excerpt(view[i].SourceURL, 200)
				view[i].Coverage = excerpt(view[i].Coverage, 120)
				if len(view[i].Gaps) > 1 {
					view[i].Gaps = view[i].Gaps[:1]
				}
				for j := range view[i].Gaps {
					view[i].Gaps[j] = excerpt(view[i].Gaps[j], 80)
				}
			}
		}
		for included := len(view); included >= 0; included-- {
			if limit != 0 && included != len(view) {
				break
			}
			payload["observations"], _ = json.Marshal(view[:included])
			payload["observationsCoverage"], _ = json.Marshal(map[string]any{"total": len(r.Observations), "included": included, "dataExcerptLimit": limit, "fullReceiptsRetained": true, "warning": "Only explicit excerpts/references supplied to the model; absent content is not negative evidence. ID/hash alone never proves a substantive claim."})
			raw, e := json.Marshal(payload)
			if e != nil {
				return nil, "", e
			}
			if len(raw) <= 180000 && len([]rune(string(raw))) <= 60000 {
				return raw, "观测上下文按整体余量显式节选；完整原回执保存在日报，引用或未投喂内容不得被当成已经分析的全部资料。", nil
			}
		}
	}
	return nil, "", errors.New("原冻结上下文已超限，观测仅保留原记录，未补派")
}

func observationMaterial(r data.CouncilReport) []observationExcerpt {
	out := []observationExcerpt{}
	for _, v := range r.Observations {
		out = append(out, observationExcerpt{v.ID, v.ToolName, v.Status, v.ObservedAt, v.SourceType, v.SourceURL, v.Coverage, append([]string{}, v.Gaps...), excerpt(string(v.Data), 600), v.ContentHash})
	}
	return out
}
func captureObservations(r *data.CouncilReport, run harness.Run) {
	for _, v := range run.CouncilObservations {
		found := false
		for _, old := range r.Observations {
			if old.ID == v.ID {
				found = true
				break
			}
		}
		if !found {
			r.Observations = append(r.Observations, v)
		}
	}
}
