package harness

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Time-based permission/source expiry need not have mutated the stored flags.
// Candidate reads therefore check the original references without rewriting
// history or manufacturing a new preparation. Authority/storage failures remain
// errors; only an unavailable fixed knowledge source becomes a review blocker.
func dramaKnowledgeCandidateBlockerTx(ctx context.Context, tx pgx.Tx, meta map[string]any) (bool, error) {
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, meta["taskId"], meta["generation"]).Scan(&raw); err != nil {
		return false, err
	}
	var b DramaTaskBinding
	if err := json.Unmarshal(raw, &b); err != nil {
		return false, err
	}
	if len(b.KnowledgeSelections) == 0 {
		return false, nil
	}
	run, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, meta["runId"]))
	if err != nil {
		return false, err
	}
	if len(run.Scope.ObjectIDs) != 1 {
		return false, invocationError("DRAMA_SCOPE_DENIED", "原知识任务目标不可核对")
	}
	err = ValidateDramaKnowledgeSelectionsTx(ctx, tx, run.Scope, run.Scope.ObjectIDs[0], b.TaskType, run.Goal, b.KnowledgeSelections, b.CreativeTeam)
	if err == nil {
		return false, nil
	}
	var de *domain.Error
	var re *RuntimeError
	if errors.As(err, &de) && strings.HasPrefix(de.Code, "knowledge_") || errors.As(err, &re) && strings.HasPrefix(re.Code, "DRAMA_KNOWLEDGE_") {
		return true, nil
	}
	return false, err
}
