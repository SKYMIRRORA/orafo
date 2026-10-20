package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
)

// Accounting does not infer refunds or zero billing from a known provider
// error. Only a Run with no dispatch record releases its reservation. A known
// attempted operation retains the entire authorization against the parent cap;
// actual reported usage is recorded separately and is never invented.
func settleStoryMethodBudgetTx(ctx context.Context, tx pgx.Tx, operation string, run Run, unresolved bool) error {
	type usage struct {
		OperationID    string `json:"operationId"`
		Status         string `json:"status"`
		InputTokens    int    `json:"inputTokens"`
		OutputTokens   int    `json:"outputTokens"`
		UsageCertainty string `json:"usageCertainty"`
		Outcome        string `json:"outcome"`
	}
	rows, e := tx.Query(ctx, `SELECT operation_id,status,result FROM runtime_attempts WHERE run_id=$1 ORDER BY step,operation_id`, run.ID)
	if e != nil {
		return e
	}
	attempts := []usage{}
	for rows.Next() {
		var v usage
		var raw []byte
		if e = rows.Scan(&v.OperationID, &v.Status, &raw); e != nil {
			rows.Close()
			return e
		}
		var result gateway.Result
		if len(raw) > 0 && string(raw) != "null" {
			if e = json.Unmarshal(raw, &result); e != nil {
				rows.Close()
				return e
			}
		}
		v.InputTokens = result.InputTokens
		v.OutputTokens = result.OutputTokens
		v.UsageCertainty = result.UsageCertainty
		v.Outcome = result.Outcome
		attempts = append(attempts, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	state, basis := "consumed", "known-outcome-retains-authorized-cap"
	if unresolved {
		state, basis = "unknown", "original-external-outcome-unresolved"
	} else if len(attempts) == 0 && (run.State == Failed || run.State == Cancelled) {
		state, basis = "confirmed_unused", "no-dispatch-record"
	}
	actual := struct {
		RunID    string  `json:"runId"`
		State    State   `json:"runState"`
		Basis    string  `json:"basis"`
		Attempts []usage `json:"attempts"`
	}{run.ID, run.State, basis, attempts}
	_, e = tx.Exec(ctx, `UPDATE story_method_budget_allocations SET state=$2,actual=$3 WHERE operation_id=$1`, operation, state, marshal(actual))
	return e
}
