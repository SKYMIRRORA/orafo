package harness

import (
	"context"
	"encoding/json"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/drama"
)

// Completion is a read-only index of original evidence, never a new task ledger
// or an adoption/quality decision. It deliberately excludes report/prompt bodies.
type DramaCompletion struct {
	SchemaVersion int                   `json:"schemaVersion"`
	PlanID        string                `json:"planId"`
	PlanRevision  int64                 `json:"planRevision"`
	Coverage      string                `json:"coverage"`
	Tasks         []DramaCompletionTask `json:"tasks"`
}
type DramaCompletionTask struct {
	TaskID     string                    `json:"taskId"`
	Generation int                       `json:"generation"`
	RunID      string                    `json:"runId"`
	TaskType   string                    `json:"taskType"`
	TaskState  string                    `json:"taskState"`
	RunState   *string                   `json:"runState"`
	Artifacts  []DramaCompletionArtifact `json:"artifacts"`
	Gaps       []string                  `json:"gaps"`
}
type DramaCompletionArtifact struct {
	ArtifactID     string                    `json:"artifactId"`
	ContractPassed bool                      `json:"contractPassed"`
	Disposition    string                    `json:"disposition"`
	Reviews        []DramaCompletionReview   `json:"reviews"`
	Adoptions      []DramaCompletionAdoption `json:"adoptions"`
	Consumers      []DramaCompletionConsumer `json:"consumers"`
}
type DramaCompletionReview struct {
	ArtifactID       string   `json:"artifactId"`
	TaskID           string   `json:"taskId"`
	Generation       int      `json:"generation"`
	RunID            string   `json:"runId"`
	TaskType         string   `json:"taskType"`
	RunState         *string  `json:"runState"`
	ContractPassed   bool     `json:"contractPassed"`
	OpenFindingIDs   []string `json:"openFindingIds"`
	ClosedFindingIDs []string `json:"closedFindingIds"`
}
type DramaCompletionAdoption struct {
	CommandID string `json:"commandId"`
	Kind      string `json:"kind"`
	State     string `json:"state"`
}
type DramaCompletionConsumer struct {
	TaskID     string `json:"taskId"`
	Generation int    `json:"generation"`
	Kind       string `json:"kind"`
	ReceiptID  string `json:"receiptId"`
}

func dramaCompletionGaps(t DramaCompletionTask) []string {
	gaps := []string{}
	if _, ok := drama.SpecialtyTask(t.TaskType); ok {
		gaps = append(gaps, "specialty_independent_review_not_recorded")
	}
	reviewRequired := t.TaskType == "episode.draft" || t.TaskType == "episode.revise" || t.TaskType == "professional.episode_writer"
	adoptionApplicable := t.TaskType == "episode.draft" || t.TaskType == "episode.revise" || t.TaskType == "shot.plan" || t.TaskType == "shot.revise"
	if t.RunState == nil {
		gaps = append(gaps, "run_not_recorded")
	} else if *t.RunState != "succeeded" {
		gaps = append(gaps, "run_not_succeeded")
	}
	if len(t.Artifacts) == 0 {
		gaps = append(gaps, "artifact_not_recorded")
	}
	for _, a := range t.Artifacts {
		if !a.ContractPassed {
			gaps = append(gaps, "artifact_contract_not_passed")
		}
		if reviewRequired && len(a.Reviews) == 0 {
			gaps = append(gaps, "independent_review_not_recorded")
		}
		for _, review := range a.Reviews {
			gaps = append(gaps, "review_eligibility_not_checked")
			if review.RunState == nil || *review.RunState != "succeeded" {
				gaps = append(gaps, "review_run_not_succeeded")
			}
			if !review.ContractPassed {
				gaps = append(gaps, "review_contract_not_passed")
			}
			if len(review.OpenFindingIDs) > 0 {
				gaps = append(gaps, "review_has_open_findings")
			}
		}
		applied := false
		for _, adoption := range a.Adoptions {
			if adoption.State == "applied" {
				applied = true
			}
		}
		if adoptionApplicable && !applied {
			gaps = append(gaps, "adoption_not_recorded")
		}
		read := false
		for _, consumer := range a.Consumers {
			if consumer.Kind == "read" {
				read = true
			}
		}
		if reviewRequired && !read {
			gaps = append(gaps, "downstream_read_not_recorded")
		}
	}
	// Stable unique codes; no percentages or inferred completion verdict.
	out := []string{}
	seen := map[string]bool{}
	for _, gap := range gaps {
		if !seen[gap] {
			out = append(out, gap)
			seen[gap] = true
		}
	}
	return out
}

func (r *Repository) DramaCompletion(ctx context.Context, scope Scope, planID string) (DramaCompletion, error) {
	out := DramaCompletion{SchemaVersion: 1, PlanID: planID, Coverage: "current_generations", Tasks: []DramaCompletionTask{}}
	tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	// Read authority in the same snapshot. FOR SHARE in the ordinary write-capable
	// helper is intentionally not used in a READ ONLY transaction.
	var owner, workspace, project, branch, profile, role string
	err = tx.QueryRow(ctx, `SELECT p.actor_id,p.workspace_id,p.project_id,p.branch_id,p.revision,COALESCE(p.spec#>>'{domainProfile,kind}',''),m.role FROM production_plans p JOIN memberships m ON m.workspace_id::text=p.workspace_id AND m.user_id::text=$2 AND m.disabled_at IS NULL WHERE p.id=$1`, planID, scope.ActorID).Scan(&owner, &workspace, &project, &branch, &out.PlanRevision, &profile, &role)
	if err != nil {
		return out, err
	}
	if owner != scope.ActorID || workspace != scope.WorkspaceID || project != scope.ProjectID || branch != scope.BranchID || profile != "drama-agents-v1" || (role != "owner" && role != "editor") {
		return out, pgx.ErrNoRows
	}
	rows, err := tx.Query(ctx, `SELECT t.id,t.generation,t.run_id,b.task_type,t.state,r.state FROM production_tasks t JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=t.generation LEFT JOIN runtime_runs r ON r.id=t.run_id WHERE t.plan_id=$1 ORDER BY t.created_at,t.id`, planID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		t := DramaCompletionTask{Artifacts: []DramaCompletionArtifact{}, Gaps: []string{}}
		if err = rows.Scan(&t.TaskID, &t.Generation, &t.RunID, &t.TaskType, &t.TaskState, &t.RunState); err != nil {
			rows.Close()
			return out, err
		}
		out.Tasks = append(out.Tasks, t)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	for i := range out.Tasks {
		t := &out.Tasks[i]
		rows, err = tx.Query(ctx, `SELECT id,contract_passed,disposition FROM production_artifacts WHERE task_id=$1 AND generation=$2 AND run_id=$3 AND kind='drama.role.result' ORDER BY created_at,id`, t.TaskID, t.Generation, t.RunID)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			a := DramaCompletionArtifact{Reviews: []DramaCompletionReview{}, Adoptions: []DramaCompletionAdoption{}, Consumers: []DramaCompletionConsumer{}}
			if err = rows.Scan(&a.ArtifactID, &a.ContractPassed, &a.Disposition); err != nil {
				rows.Close()
				return out, err
			}
			t.Artifacts = append(t.Artifacts, a)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
		for j := range t.Artifacts {
			a := &t.Artifacts[j]
			if err = dramaCompletionEvidenceTx(ctx, tx, planID, a); err != nil {
				return out, err
			}
		}
		t.Gaps = dramaCompletionGaps(*t)
	}
	return out, tx.Commit(ctx)
}

func dramaCompletionEvidenceTx(ctx context.Context, tx pgx.Tx, planID string, a *DramaCompletionArtifact) error {
	rows, err := tx.Query(ctx, `SELECT DISTINCT a.id,a.task_id,a.generation,a.run_id,b.task_type,r.state,a.contract_passed FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id AND t.generation=a.generation AND t.run_id=a.run_id JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=t.generation LEFT JOIN runtime_runs r ON r.id=t.run_id CROSS JOIN LATERAL jsonb_array_elements(b.binding->'resources') resource WHERE t.plan_id=$1 AND a.kind='drama.role.result' AND b.task_type IN('script.audit','script.recheck','professional.script_reviewer') AND resource->>'id'=$2 AND resource->>'kind' IN('candidate_script','production_artifact') AND resource->>'inputRefId'=COALESCE(a.report#>>'{payload,candidateReview,reviewedRefId}',a.report#>>'{payload,reviewedRefId}') ORDER BY a.id`, planID, a.ArtifactID)
	if err != nil {
		return err
	}
	for rows.Next() {
		v := DramaCompletionReview{OpenFindingIDs: []string{}, ClosedFindingIDs: []string{}}
		if err = rows.Scan(&v.ArtifactID, &v.TaskID, &v.Generation, &v.RunID, &v.TaskType, &v.RunState, &v.ContractPassed); err != nil {
			rows.Close()
			return err
		}
		a.Reviews = append(a.Reviews, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for i := range a.Reviews {
		v := &a.Reviews[i]
		rows, err = tx.Query(ctx, `SELECT f.id,EXISTS(SELECT 1 FROM drama_agent_finding_reviews v WHERE v.finding_id=f.id) FROM drama_agent_findings f WHERE f.artifact_id=$1 ORDER BY f.id`, v.ArtifactID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			var closed bool
			if err = rows.Scan(&id, &closed); err != nil {
				rows.Close()
				return err
			}
			if closed {
				v.ClosedFindingIDs = append(v.ClosedFindingIDs, id)
			} else {
				v.OpenFindingIDs = append(v.OpenFindingIDs, id)
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	}
	rows, err = tx.Query(ctx, `SELECT command_id::text,'script',CASE WHEN result IS NOT NULL AND result->>'commandId'=command_id::text AND applied_at IS NOT NULL THEN 'applied' ELSE 'pending' END FROM drama_script_adoptions WHERE plan_id=$1 AND artifact_id=$2 UNION ALL SELECT command_id::text,'shots',CASE WHEN result IS NOT NULL AND result->>'commandId'=command_id::text AND applied_at IS NOT NULL THEN 'applied' ELSE 'pending' END FROM drama_director_adoptions WHERE plan_id=$1 AND artifact_id=$2 ORDER BY 1`, planID, a.ArtifactID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var v DramaCompletionAdoption
		if err = rows.Scan(&v.CommandID, &v.Kind, &v.State); err != nil {
			rows.Close()
			return err
		}
		a.Adoptions = append(a.Adoptions, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	rows, err = tx.Query(ctx, `SELECT h.recipient_task_id,h.recipient_generation,'context_accepted',h.id FROM drama_agent_handoff_events h JOIN production_tasks t ON t.id=h.recipient_task_id AND t.generation=h.recipient_generation WHERE h.plan_id=$1 AND h.artifact_id=$2 AND h.action='accept_for_context' AND NOT EXISTS(SELECT 1 FROM drama_agent_handoff_events rejected WHERE rejected.offer_id=h.offer_id AND rejected.action='reject') UNION ALL SELECT c.task_id,c.generation,'read',c.call_id FROM drama_agent_tool_calls c JOIN production_tasks t ON t.id=c.task_id AND t.generation=c.generation JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=t.generation CROSS JOIN LATERAL jsonb_array_elements(b.binding->'resources') resource WHERE t.plan_id=$1 AND resource->>'id'=$2 AND resource->>'kind' IN('production_artifact','candidate_script') AND c.status='succeeded' AND c.input_digest=b.binding->>'inputDigest' AND c.operation_id IN('drama.professional.input.read','drama.writing_plan.read') AND c.result->>'inputRefId'=resource->>'inputRefId' AND c.result->>'sourceDigest'=resource->>'digest' AND c.result#>>'{coverage,complete}'='true' AND c.result#>>'{coverage,readReceiptId}'=c.call_id AND c.result->'data'=resource->'data' ORDER BY 1,2,3,4`, planID, a.ArtifactID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var v DramaCompletionConsumer
		if err = rows.Scan(&v.TaskID, &v.Generation, &v.Kind, &v.ReceiptID); err != nil {
			rows.Close()
			return err
		}
		a.Consumers = append(a.Consumers, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	native, err := dramaCompletionNativeConsumersTx(ctx, tx, planID, a.ArtifactID)
	if err != nil {
		return err
	}
	a.Consumers = append(a.Consumers, native...)
	director, err := dramaCompletionDirectorConsumersTx(ctx, tx, planID, a.ArtifactID)
	if err != nil {
		return err
	}
	a.Consumers = append(a.Consumers, director...)
	return nil
}

// Director input.read has an atomic, full-data receipt rather than the native
// script reader's paginated block contract. Keep its narrower adapter separate.
func dramaCompletionDirectorReceipt(binding DramaTaskBinding, callID string, raw json.RawMessage) bool {
	if callID == "" || !dramaDirectorTask(binding) || binding.TaskType != "shot.revise" {
		return false
	}
	resource := dramaDirectorCandidateResource(binding)
	if resource == nil {
		return false
	}
	var read professionalRead
	return json.Unmarshal(raw, &read) == nil && read.InputRefID == resource.InputRefID &&
		read.SourceDigest == resource.Digest && dramaHash(read.Data) == resource.Digest &&
		read.Coverage.Complete && read.Coverage.ReadReceiptID == callID
}

func dramaCompletionDirectorConsumersTx(ctx context.Context, tx pgx.Tx, planID, artifactID string) ([]DramaCompletionConsumer, error) {
	out := []DramaCompletionConsumer{}
	// The producer report/revision must also match the actual frozen resource;
	// matching an arbitrary JSON payload to an arbitrary declared hash is not proof.
	rows, err := tx.Query(ctx, `SELECT DISTINCT b.binding FROM drama_agent_task_bindings b JOIN production_tasks t ON t.id=b.task_id AND t.generation=b.generation CROSS JOIN LATERAL jsonb_array_elements(b.binding->'resources') resource JOIN production_artifacts producer ON producer.id=resource->>'id' AND producer.generation::text=resource->>'revision' AND producer.report=resource->'data' JOIN production_tasks source ON source.id=producer.task_id WHERE source.plan_id=t.plan_id AND t.plan_id=$1 AND resource->>'id'=$2 AND resource->>'inputRefId'='candidate-source' AND resource->>'kind'='production_artifact' AND producer.kind='drama.role.result' AND producer.contract_passed AND producer.disposition IN('delivered','accepted') AND b.task_type='shot.revise' AND b.role_id='director' AND b.input_digest=b.binding->>'inputDigest' AND b.task_id=b.binding->>'taskId' AND b.generation::text=b.binding->>'generation' ORDER BY b.binding`, planID, artifactID)
	if err != nil {
		return out, err
	}
	bindings := []DramaTaskBinding{}
	for rows.Next() {
		var raw []byte
		var binding DramaTaskBinding
		if err = rows.Scan(&raw); err != nil {
			rows.Close()
			return out, err
		}
		if err = json.Unmarshal(raw, &binding); err != nil {
			rows.Close()
			return out, err
		}
		bindings = append(bindings, binding)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	for _, binding := range bindings {
		rows, err = tx.Query(ctx, `SELECT call_id,result FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2 AND input_digest=$3 AND operation_id=$4 AND status='succeeded' ORDER BY created_at,call_id`, binding.TaskID, binding.Generation, binding.InputDigest, drama.DirectorInputReadOperation)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var callID string
			var raw []byte
			if err = rows.Scan(&callID, &raw); err != nil {
				rows.Close()
				return out, err
			}
			if dramaCompletionDirectorReceipt(binding, callID, raw) {
				out = append(out, DramaCompletionConsumer{TaskID: binding.TaskID, Generation: binding.Generation, Kind: "read", ReceiptID: callID})
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

// A selected subset can have complete=true. Only the union of actual returned
// blocks from matching original-version receipts proves full candidate reading.
func dramaCompletionNativeCoverage(resource DramaFrozenResource, pages []json.RawMessage) []string {
	var view dramaBlockRead
	if resource.Kind != "candidate_script" || resource.Digest == "" || dramaHash(resource.Data) != resource.Digest || json.Unmarshal(resource.Data, &view) != nil || view.ScriptRefID == "" || view.ScriptRevision < 1 || view.DocumentDigest == "" || len(view.Blocks) == 0 {
		return nil
	}
	expected := map[string]dramaScriptBlock{}
	for _, block := range view.Blocks {
		if block.BlockID == "" {
			return nil
		}
		if _, duplicate := expected[block.BlockID]; duplicate {
			return nil
		}
		expected[block.BlockID] = block
	}
	covered := map[string]bool{}
	receipts := []string{}
	seenReceipts := map[string]bool{}
	for _, raw := range pages {
		var page dramaBlockRead
		if json.Unmarshal(raw, &page) != nil || page.ScriptRefID != view.ScriptRefID || page.ScriptRevision != view.ScriptRevision || page.DocumentDigest != view.DocumentDigest || page.Coverage.ReadReceiptID == "" || len(page.Blocks) == 0 || len(page.Blocks) != len(page.Coverage.CoveredIDs) {
			continue
		}
		blocks := map[string]bool{}
		valid := true
		for _, block := range page.Blocks {
			original, ok := expected[block.BlockID]
			if !ok || blocks[block.BlockID] || !reflect.DeepEqual(block, original) {
				valid = false
				break
			}
			blocks[block.BlockID] = true
		}
		seen := map[string]bool{}
		for _, id := range page.Coverage.CoveredIDs {
			if !blocks[id] || seen[id] {
				valid = false
				break
			}
			seen[id] = true
		}
		if !valid {
			continue
		}
		for id := range blocks {
			covered[id] = true
		}
		if !seenReceipts[page.Coverage.ReadReceiptID] {
			seenReceipts[page.Coverage.ReadReceiptID] = true
			receipts = append(receipts, page.Coverage.ReadReceiptID)
		}
	}
	if len(covered) != len(expected) {
		return nil
	}
	return receipts
}

func dramaCompletionNativeConsumersTx(ctx context.Context, tx pgx.Tx, planID, artifactID string) ([]DramaCompletionConsumer, error) {
	out := []DramaCompletionConsumer{}
	rows, err := tx.Query(ctx, `SELECT DISTINCT b.binding FROM drama_agent_task_bindings b JOIN production_tasks t ON t.id=b.task_id AND t.generation=b.generation CROSS JOIN LATERAL jsonb_array_elements(b.binding->'resources') resource WHERE t.plan_id=$1 AND resource->>'id'=$2 AND resource->>'kind'='candidate_script' AND b.task_type NOT LIKE 'professional.%' AND b.input_digest=b.binding->>'inputDigest' AND b.task_id=b.binding->>'taskId' AND b.generation::text=b.binding->>'generation' ORDER BY b.binding`, planID, artifactID)
	if err != nil {
		return out, err
	}
	bindings := []DramaTaskBinding{}
	for rows.Next() {
		var raw []byte
		var binding DramaTaskBinding
		if err = rows.Scan(&raw); err != nil {
			rows.Close()
			return out, err
		}
		if err = json.Unmarshal(raw, &binding); err != nil {
			rows.Close()
			return out, err
		}
		bindings = append(bindings, binding)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	for _, binding := range bindings {
		rows, err = tx.Query(ctx, `SELECT call_id,result FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2 AND input_digest=$3 AND operation_id='drama.script.revision.read' AND status='succeeded' ORDER BY created_at,call_id`, binding.TaskID, binding.Generation, binding.InputDigest)
		if err != nil {
			return out, err
		}
		pages := []json.RawMessage{}
		for rows.Next() {
			var callID string
			var raw []byte
			if err = rows.Scan(&callID, &raw); err != nil {
				rows.Close()
				return out, err
			}
			var page dramaBlockRead
			if json.Unmarshal(raw, &page) != nil || page.Coverage.ReadReceiptID != "read-"+dramaRuntimeHash([]any{binding.TaskID, binding.Generation, callID})[:40] {
				continue
			}
			pages = append(pages, json.RawMessage(raw))
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
		for _, resource := range binding.Resources {
			if resource.ID != artifactID {
				continue
			}
			for _, receipt := range dramaCompletionNativeCoverage(resource, pages) {
				out = append(out, DramaCompletionConsumer{TaskID: binding.TaskID, Generation: binding.Generation, Kind: "read", ReceiptID: receipt})
			}
		}
	}
	return out, nil
}
