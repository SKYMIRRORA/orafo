package data

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"math/big"
	"orafo/internal/domain"
)

// The caller holds the original project row lock in both rollback-only preview
// and Command execution. Existing author numbers are read, never rewritten.
// Recompilation changes the exact entity changes/digest if another writer uses
// the previewed range; the original submission is then durably rejected.
func referenceAdoptionFirstShotNumber(ctx context.Context, tx pgx.Tx, project, branch string, count int) (int64, error) {
	const maxSafeInteger int64 = 9007199254740991
	if count < 1 {
		return 0, referenceReviewCorrupt()
	}
	rs, e := tx.Query(ctx, `SELECT id::text,properties FROM creative_entities WHERE project_id=$1 AND branch_id=$2 AND type='shot' ORDER BY id`, project, branch)
	if e != nil {
		return 0, e
	}
	defer rs.Close()
	var max int64
	for rs.Next() {
		var id string
		var raw []byte
		if e = rs.Scan(&id, &raw); e != nil {
			return 0, e
		}
		var props map[string]any
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		if d.Decode(&props) != nil {
			return 0, referenceReviewCorrupt()
		}
		value, present := props["shotNumber"]
		if !present {
			continue
		}
		n, ok := value.(json.Number)
		var ordinal int64
		if ok {
			if exact, valid := new(big.Rat).SetString(string(n)); valid && exact.IsInt() && exact.Num().IsInt64() {
				ordinal = exact.Num().Int64()
			}
		}
		if !ok || ordinal < 1 || ordinal > maxSafeInteger {
			return 0, &domain.Error{Code: "reference_video_conflict", Message: "现有镜头编号不是可核对的正整数，请先明确修正后再预览采用；未改动原镜头", Details: domain.Row{"entityId": id}}
		}
		if ordinal > max {
			max = ordinal
		}
	}
	if e = rs.Err(); e != nil {
		return 0, e
	}
	if int64(count) > maxSafeInteger-max {
		return 0, domain.ReferenceVideoConflict("新镜号超出精确整数范围，未改动原镜头")
	}
	return max + 1, nil
}
