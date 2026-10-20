package data

import (
	"fmt"
	"orafo/internal/domain"
	"reflect"
	"strings"
)

// Exact editable fields can be enforced before commit. Free-form creative
// requirements still require the production capability's explicit checks.
func (x *commandTx) checkBriefFieldConstraints() error {
	rr, e := rows(x.ctx, x.tx, `SELECT to_jsonb(b) FROM briefs b WHERE project_id=$1 AND branch_id=$2`, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return e
	}
	if len(rr) == 0 {
		return nil
	}
	d := briefDocument(rr[0])
	for _, change := range x.changes {
		if change.ResourceType != "entity" || change.Before == nil || change.After == nil {
			continue
		}
		for _, c := range d.Constraints {
			if c.Status != "active" || c.Level != "hard" || !relevant(c.EntityIDs, []string{change.ResourceID}) {
				continue
			}
			field := c.Field
			var before, after any
			if field == "title" || field == "content" {
				before, after = change.Before[field], change.After[field]
			} else if strings.HasPrefix(field, "properties.") {
				key := strings.TrimPrefix(field, "properties.")
				if key == "" || strings.Contains(key, ".") {
					continue
				}
				bp := domain.DecodeRow(change.Before["properties"])
				ap := domain.DecodeRow(change.After["properties"])
				before, after = bp[key], ap[key]
			} else {
				continue
			}
			if !reflect.DeepEqual(before, after) && fmt.Sprint(after) != c.Value {
				return &domain.Error{Code: "constraint_violation", Message: "字段受简报硬约束保护，请先明确修订约束来源", Details: domain.Row{"constraintId": c.ID, "field": c.Field, "requiredValue": c.Value, "entityId": change.ResourceID, "source": c.Source}}
			}
		}
	}
	return nil
}
