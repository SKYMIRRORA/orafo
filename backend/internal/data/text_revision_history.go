package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
)

func textRevisionLayerValue(row domain.Row, id string) (any, bool) {
	p := asRow(row["properties"])
	els, _ := p["elements"].([]any)
	var found any
	count := 0
	for _, raw := range els {
		el := asRow(raw)
		if domain.String(el, "id") == id {
			count++
			if el["type"] != "text" {
				return nil, false
			}
			found = el["text"]
		}
	}
	return found, count == 1
}
func textRevisionBlockValue(row domain.Row, id string) (any, bool) {
	d, e := decodeScript(row)
	if e != nil {
		return nil, false
	}
	var value any
	count := 0
	for _, b := range d.Blocks {
		if b.ID == id {
			value = b
			count++
		}
	}
	return value, count == 1
}
func textRevisionSpeechValue(row domain.Row, id string) (any, bool) {
	d, e := decodeSpeech(row)
	if e != nil {
		return nil, false
	}
	var value any
	count := 0
	for _, b := range d.Segments {
		if b.ID == id {
			value = b
			count++
		}
	}
	return value, count == 1
}
func targetChangedByCommand(target domain.TextRevisionTarget, c domain.Change) bool {
	if c.ResourceID != target.ResourceID {
		return false
	}
	kind := "entity"
	if target.Kind == "script-block" {
		kind = "scriptDocument"
	}
	if target.Kind == "caption-text" {
		kind = "caption"
	}
	if c.ResourceType != kind {
		return false
	}
	if c.Before == nil || c.After == nil {
		return true
	}
	for _, f := range []string{"type", "project_id", "branch_id", "workspace_id", "entity_id"} {
		if !reflect.DeepEqual(c.Before[f], c.After[f]) {
			return true
		}
	}
	switch target.Kind {
	case "entity-content":
		return !reflect.DeepEqual(c.Before["content"], c.After["content"])
	case "caption-text":
		return !reflect.DeepEqual(c.Before["text"], c.After["text"])
	case "design-layer":
		a, aok := textRevisionLayerValue(c.Before, target.PartID)
		b, bok := textRevisionLayerValue(c.After, target.PartID)
		return !aok || !bok || !reflect.DeepEqual(a, b)
	case "script-block":
		a, aok := textRevisionBlockValue(c.Before, target.PartID)
		b, bok := textRevisionBlockValue(c.After, target.PartID)
		return !aok || !bok || !reflect.DeepEqual(a, b)
	}
	return true
}
func textRevisionUndoHistory(ctx context.Context, q querier, p Principal, project, branch, id string, plan domain.TextRevisionPlanV1) error {
	var originalSeq int64
	if e := q.QueryRow(ctx, `SELECT seq FROM domain_events WHERE command_id=$1 AND project_id=$2 AND workspace_id=$3`, id, project, p.WorkspaceID).Scan(&originalSeq); e != nil {
		return e
	}
	rows, e := q.Query(ctx, `SELECT c.changes FROM commands c JOIN domain_events e ON e.command_id=c.id WHERE c.workspace_id=$1 AND c.project_id=$2 AND c.branch_id=$3 AND e.seq>$4 ORDER BY e.seq`, p.WorkspaceID, project, branch, originalSeq)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		var changes []domain.Change
		if e = json.Unmarshal(raw, &changes); e != nil {
			return e
		}
		for _, change := range changes {
			for _, text := range plan.Changes {
				if targetChangedByCommand(text.Target, change) {
					return &domain.Error{Code: "undo_conflict", Message: "原文字在采纳后被继续编辑，即使改回相同文字也不会覆盖该人工修改", Details: domain.Row{"target": text.Target}}
				}
			}
			for _, speech := range plan.SpeechUpdates {
				if speech.BeforeNeedsReview || change.ResourceType != "speechDocument" || change.ResourceID != speech.Target.DocumentID {
					continue
				}
				a, aok := textRevisionSpeechValue(change.Before, speech.Target.SegmentID)
				b, bok := textRevisionSpeechValue(change.After, speech.Target.SegmentID)
				if !aok || !bok || !reflect.DeepEqual(a, b) {
					return domain.E("undo_conflict", "原配音句段在标记后继续编辑或采用，整组未撤销")
				}
			}
		}
	}
	return rows.Err()
}
