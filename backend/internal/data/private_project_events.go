package data

import (
	"encoding/json"
	"orafo/internal/domain"
)

// Private series drafts are read through their actor-scoped endpoint. A public
// project event may advance the original cursor/revisions, but cannot publish
// the author's private references, relationships, titles or decisions.
func publicProjectEventPayload(raw []byte) ([]byte, error) {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, domain.E("event_unavailable", "原项目事件暂不可核对")
	}
	if head.Type != "story.series.save" {
		return raw, nil
	}
	var meta struct {
		CommandID          string `json:"commandId"`
		ProjectRevision    int64  `json:"projectRevision"`
		BranchID           string `json:"branchId"`
		BranchHeadRevision int64  `json:"branchHeadRevision"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil || !domain.ValidID(meta.CommandID) || !domain.ValidID(meta.BranchID) || meta.ProjectRevision < 1 || meta.BranchHeadRevision < 1 {
		return nil, domain.E("event_unavailable", "原私有资料事件暂不可核对")
	}
	return json.Marshal(domain.Row{"commandId": meta.CommandID, "type": "project.metadata.changed", "projectRevision": meta.ProjectRevision, "branchId": meta.BranchID, "branchHeadRevision": meta.BranchHeadRevision, "changes": []domain.Change{}})
}
