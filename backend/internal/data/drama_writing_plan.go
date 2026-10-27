package data

import (
	"context"
	"encoding/json"
	"reflect"

	"github.com/jackc/pgx/v5"
)

// Immutable provenance, not approval or a second manuscript. Shared with the
// final canonical adopter so Runtime cannot be bypassed by a stale candidate.
type DramaWritingPlanArtifactPin struct {
	TaskID       string `json:"taskId"`
	Generation   int    `json:"generation"`
	RunID        string `json:"runId"`
	InputDigest  string `json:"inputDigest"`
	ReportDigest string `json:"reportDigest"`
}
type DramaWritingPlanPin struct {
	SchemaVersion    int                         `json:"schemaVersion"`
	ArtifactID       string                      `json:"artifactId"`
	ReviewArtifactID string                      `json:"reviewArtifactId"`
	Writer           DramaWritingPlanArtifactPin `json:"writer"`
	Reviewer         DramaWritingPlanArtifactPin `json:"reviewer"`
	SourceDigest     string                      `json:"sourceDigest"`
}

// LoadDramaWritingPlanTx validates the original two completed professional Runs,
// all actual source reads, exact final/submission identity and the whole finding
// closure set. The returned reports remain advisory and cannot be adopted.
func LoadDramaWritingPlanTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, plan, target, artifact, reviewID string) (DramaWritingPlanPin, json.RawMessage, json.RawMessage, error) {
	var pin DramaWritingPlanPin
	fail := func() (DramaWritingPlanPin, json.RawMessage, json.RawMessage, error) {
		return pin, nil, nil, dramaAdoptionError("DRAMA_WRITING_PLAN_INVALID", "需要同作者、计划、目标的当前完整写作方案及独立复验，原问题须全部闭合")
	}
	var owner, ws, actualProject, actualBranch, control, kind, invocation string
	if err := tx.QueryRow(ctx, `SELECT actor_id,workspace_id,project_id,branch_id,control,COALESCE(spec#>>'{domainProfile,kind}',''),COALESCE(spec#>>'{domainProfile,invocationId}','') FROM production_plans WHERE id=$1`, plan).Scan(&owner, &ws, &actualProject, &actualBranch, &control, &kind, &invocation); err != nil {
		return pin, nil, nil, err
	}
	if owner != p.UserID || ws != p.WorkspaceID || project != actualProject || branch != actualBranch || control != "" || kind != "drama-agents-v1" || invocation != plan {
		return fail()
	}
	// The enclosing Runtime/adoption transaction holds knowledge then project/plan
	// locks. This helper never takes the locks in the reverse order.
	writer, err := loadDramaAdoptionArtifactTx(ctx, tx, plan, artifact)
	if err != nil {
		return pin, nil, nil, err
	}
	reviewer, err := loadDramaAdoptionArtifactTx(ctx, tx, plan, reviewID)
	if err != nil {
		return pin, nil, nil, err
	}
	if writer.Target != target || reviewer.Target != target || writer.TaskID == reviewer.TaskID || writer.Binding.TaskType != "professional.episode_writer" || writer.Binding.RoleID != "episode_writer" || reviewer.Binding.TaskType != "professional.script_reviewer" || reviewer.Binding.RoleID != "script_reviewer" {
		return fail()
	}
	var source dramaAdoptionResource
	for _, r := range writer.Binding.Resources {
		if r.InputRefID == "professional-source" && r.Kind == "entity" {
			source = r
		}
	}
	if source.Digest == "" || source.Digest != dramaAdoptionDigest(source.Data) {
		return fail()
	}
	var original struct {
		EntityID                  string `json:"entityId"`
		Revision                  int64  `json:"revision"`
		ScriptDocumentJSON        string `json:"scriptDocumentJson"`
		RegisteredPropertiesJSON  string `json:"registeredPropertiesJson"`
		RegisteredConstraintsJSON string `json:"registeredConstraintsJson"`
	}
	if json.Unmarshal(source.Data, &original) != nil || original.EntityID != target || original.ScriptDocumentJSON == "" {
		return fail()
	}
	var revision int64
	var doc, properties, constraints []byte
	if err = tx.QueryRow(ctx, `SELECT e.revision,e.properties,d.document FROM creative_entities e JOIN script_documents d ON d.entity_id=e.id AND d.workspace_id=e.workspace_id AND d.project_id=e.project_id AND d.branch_id=e.branch_id WHERE e.id::text=$1 AND e.workspace_id=$2 AND e.project_id=$3 AND e.branch_id=$4 AND e.type='script' FOR SHARE OF e,d`, target, p.WorkspaceID, project, branch).Scan(&revision, &properties, &doc); err != nil {
		return pin, nil, nil, err
	}
	if err = tx.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(c) ORDER BY c.id),'[]') FROM constraints c WHERE workspace_id::text=$1 AND project_id::text=$2 AND branch_id::text=$3 AND entity_id::text=$4 AND enabled`, p.WorkspaceID, project, branch, target).Scan(&constraints); err != nil {
		return pin, nil, nil, err
	}
	// These three fields deliberately retain PostgreSQL's complete JSON text.
	// The safe-integer proposal digest cannot represent arbitrary registered
	// decimals/large numbers: two failed digests must never compare as equal.
	if revision != original.Revision || string(doc) != original.ScriptDocumentJSON || string(properties) != original.RegisteredPropertiesJSON || string(constraints) != original.RegisteredConstraintsJSON {
		return fail()
	}
	for _, a := range []dramaAdoptionArtifact{writer, reviewer} {
		var completed bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_tasks t JOIN runtime_runs r ON r.id=t.run_id WHERE t.id=$1 AND t.generation=$2 AND t.run_id=$3 AND t.state IN('delivered','accepted') AND t.control='' AND r.state='succeeded' AND r.workspace_id=$4 AND r.project_id=$5 AND r.actor_id=$6)`, a.TaskID, a.Generation, a.RunID, p.WorkspaceID, project, p.UserID).Scan(&completed); err != nil {
			return pin, nil, nil, err
		}
		if !completed {
			return fail()
		}
		if err = validateDramaAdoptionMemoryTx(ctx, tx, p, project, branch, target, a.TaskID, a.Generation); err != nil {
			return pin, nil, nil, err
		}
		if err = verifyWritingPlanReadsTx(ctx, tx, a); err != nil {
			return pin, nil, nil, err
		}
		var submitted, final bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_proposals WHERE task_id=$1 AND generation=$2 AND input_digest=$3 AND operation_id=$4 AND payload=$5::jsonb),EXISTS(SELECT 1 FROM drama_agent_proposals WHERE task_id=$1 AND generation=$2 AND input_digest=$3 AND operation_id='drama.role.result' AND payload=$6::jsonb)`, a.TaskID, a.Generation, a.Binding.InputDigest, "drama.professional."+a.Binding.RoleID+".submit", a.Envelope.Payload, a.Report).Scan(&submitted, &final); err != nil {
			return pin, nil, nil, err
		}
		if !submitted || !final {
			return fail()
		}
	}
	var review struct {
		Limitations     []string          `json:"limitations"`
		Findings        []json.RawMessage `json:"findings"`
		CandidateReview *struct {
			SchemaVersion    int    `json:"schemaVersion"`
			ReviewerTaskType string `json:"reviewerTaskType"`
			SubjectTaskType  string `json:"subjectTaskType"`
			ReviewedRefID    string `json:"reviewedRefId"`
			Resolutions      []struct {
				FindingID string `json:"findingId"`
				Path      string `json:"path"`
				Outcome   string `json:"outcome"`
				Evidence  string `json:"evidence"`
			} `json:"resolutions"`
		} `json:"candidateReview"`
	}
	var writing struct {
		Limitations []string `json:"limitations"`
	}
	if json.Unmarshal(reviewer.Envelope.Payload, &review) != nil || json.Unmarshal(writer.Envelope.Payload, &writing) != nil || len(writing.Limitations) > 0 || len(review.Limitations) > 0 || len(review.Findings) > 0 || review.CandidateReview == nil {
		return fail()
	}
	cr := review.CandidateReview
	if cr.SchemaVersion != 1 || cr.ReviewerTaskType != reviewer.Binding.TaskType || cr.SubjectTaskType != writer.Binding.TaskType || cr.ReviewedRefID != "candidate-source" {
		return fail()
	}
	matchedSource, matchedSubject := false, false
	for _, r := range reviewer.Binding.Resources {
		if r.InputRefID == "professional-source" && r.Digest == source.Digest && r.Kind == source.Kind && dramaAdoptionDigest(r.Data) == source.Digest {
			matchedSource = true
		}
		if r.InputRefID == cr.ReviewedRefID && r.Kind == "production_artifact" && r.ID == artifact && r.Revision == int64(writer.Generation) && r.Digest == dramaAdoptionDigest(writer.Report) && dramaAdoptionDigest(r.Data) == r.Digest {
			matchedSubject = true
		}
	}
	if !matchedSource || !matchedSubject {
		return fail()
	}
	// Complete frozen problems from this writer generation must be inherited by
	// the review and closed by THIS review's immutable server receipt.
	expected := map[string]dramaAdoptionResource{}
	for _, r := range writer.Binding.Resources {
		if r.Kind == "drama_finding" {
			expected[r.ID] = r
		}
	}
	if len(cr.Resolutions) != len(expected) {
		return fail()
	}
	seen := map[string]bool{}
	for _, resolution := range cr.Resolutions {
		original, ok := expected[resolution.FindingID]
		if !ok || seen[resolution.FindingID] || resolution.Outcome != "supported" || resolution.Evidence == "" {
			return fail()
		}
		seen[resolution.FindingID] = true
		var finding struct {
			AnchorIDs []string `json:"anchorIds"`
		}
		if json.Unmarshal(original.Data, &finding) != nil || len(finding.AnchorIDs) != 1 || finding.AnchorIDs[0] != resolution.Path {
			return fail()
		}
		matched := false
		for _, r := range reviewer.Binding.Resources {
			if r.Kind == "drama_finding" && r.ID == original.ID && r.Digest == original.Digest {
				matched = true
			}
		}
		if !matched {
			return fail()
		}
		var closed bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_finding_reviews v JOIN drama_agent_findings f ON f.id=v.finding_id WHERE v.finding_id=$1 AND v.reviewer_task_id=$2 AND v.reviewer_generation=$3 AND v.artifact_id=$4 AND f.finding=$5::jsonb)`, resolution.FindingID, reviewer.TaskID, reviewer.Generation, reviewID, original.Data).Scan(&closed); err != nil {
			return pin, nil, nil, err
		}
		if !closed {
			return fail()
		}
	}
	for _, r := range reviewer.Binding.Resources {
		if r.Kind == "drama_finding" {
			if _, ok := expected[r.ID]; !ok {
				return fail()
			}
		}
	}
	// A later independent review may have found another problem with this
	// writer. Consult the authoritative target bindings across the task's
	// generations, not only the selected review's frozen subset.
	var outstanding bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(
	 SELECT 1 FROM drama_agent_findings f
	 JOIN drama_agent_task_bindings b ON b.task_id=f.task_id AND b.generation=f.generation
	 JOIN production_tasks reviewer ON reviewer.id=f.task_id
	 CROSS JOIN LATERAL jsonb_array_elements(b.binding->'resources') resource
	 JOIN production_artifacts subject ON subject.id=resource->>'id'
	 WHERE reviewer.plan_id=$1 AND subject.task_id=$2 AND b.task_type='professional.script_reviewer'
	 AND resource->>'inputRefId'='candidate-source' AND resource->>'kind'='production_artifact'
	 AND f.finding->>'code'='PROFESSIONAL_EPISODE_REVISION'
	 AND (NOT EXISTS(SELECT 1 FROM drama_agent_finding_reviews v WHERE v.finding_id=f.id)
	 OR (subject.generation=$3 AND NOT EXISTS(SELECT 1 FROM drama_agent_finding_reviews v WHERE v.finding_id=f.id AND v.reviewer_task_id=$4 AND v.reviewer_generation=$5 AND v.artifact_id=$6)))
	)`, plan, writer.TaskID, writer.Generation, reviewer.TaskID, reviewer.Generation, reviewID).Scan(&outstanding); err != nil {
		return pin, nil, nil, err
	}
	if outstanding {
		return fail()
	}
	pin = DramaWritingPlanPin{SchemaVersion: 1, ArtifactID: artifact, ReviewArtifactID: reviewID, Writer: writingPlanArtifactPin(writer), Reviewer: writingPlanArtifactPin(reviewer), SourceDigest: source.Digest}
	return pin, writer.Report, reviewer.Report, nil
}

func writingPlanArtifactPin(a dramaAdoptionArtifact) DramaWritingPlanArtifactPin {
	return DramaWritingPlanArtifactPin{TaskID: a.TaskID, Generation: a.Generation, RunID: a.RunID, InputDigest: a.Binding.InputDigest, ReportDigest: dramaAdoptionDigest(a.Report)}
}

func verifyWritingPlanReadsTx(ctx context.Context, tx pgx.Tx, a dramaAdoptionArtifact) error {
	refs := map[string]dramaAdoptionResource{}
	for _, r := range a.Binding.Resources {
		if r.InputRefID == "professional-source" || r.InputRefID == "candidate-source" || r.InputRefID == "professional-previous" {
			refs[r.InputRefID] = r
		}
	}
	var payload struct {
		Evidence struct {
			SourceRefIDs   []string `json:"sourceRefIds"`
			ReadReceiptIDs []string `json:"readReceiptIds"`
		} `json:"evidence"`
	}
	if json.Unmarshal(a.Envelope.Payload, &payload) != nil || len(payload.Evidence.SourceRefIDs) != len(refs) {
		return dramaAdoptionError("DRAMA_WRITING_PLAN_READ_REQUIRED", "专业产物缺完整原来源证据")
	}
	readByID := map[string]string{}
	rows, err := tx.Query(ctx, `SELECT result FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2 AND operation_id='drama.professional.input.read' AND status='succeeded' AND input_digest=$3`, a.TaskID, a.Generation, a.Binding.InputDigest)
	if err != nil {
		return err
	}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			rows.Close()
			return err
		}
		var read struct {
			InputRefID   string          `json:"inputRefId"`
			SourceDigest string          `json:"sourceDigest"`
			Data         json.RawMessage `json:"data"`
			Coverage     struct {
				ReadReceiptID string `json:"readReceiptId"`
				Complete      bool   `json:"complete"`
			} `json:"coverage"`
		}
		if json.Unmarshal(raw, &read) == nil {
			r, ok := refs[read.InputRefID]
			if ok && read.Coverage.Complete && read.Coverage.ReadReceiptID != "" && r.Digest == read.SourceDigest && dramaAdoptionDigest(read.Data) == r.Digest {
				readByID[read.Coverage.ReadReceiptID] = read.InputRefID
			}
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	seenRefs, seenReads, covered := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, id := range payload.Evidence.SourceRefIDs {
		if refs[id].Digest == "" || seenRefs[id] {
			return dramaAdoptionError("DRAMA_WRITING_PLAN_READ_REQUIRED", "专业来源证据无效")
		}
		seenRefs[id] = true
	}
	for _, id := range payload.Evidence.ReadReceiptIDs {
		ref := readByID[id]
		if ref == "" || seenReads[id] {
			return dramaAdoptionError("DRAMA_WRITING_PLAN_READ_REQUIRED", "专业方案须引用本代实际完整读取回执")
		}
		seenReads[id] = true
		covered[ref] = true
	}
	if len(covered) != len(refs) {
		return dramaAdoptionError("DRAMA_WRITING_PLAN_READ_REQUIRED", "专业方案缺实际完整读取")
	}
	return nil
}

func validateAdoptionWritingPlanTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, plan string, writer dramaAdoptionArtifact) error {
	pin := writer.Binding.WritingPlan
	found := false
	for _, r := range writer.Binding.Resources {
		if r.InputRefID == "writing-plan" || r.InputRefID == "writing-plan-review" {
			found = true
		}
	}
	if pin == nil {
		if found {
			return dramaAdoptionError("DRAMA_WRITING_PLAN_INVALID", "专业方案来源缺少原固定证明")
		}
		return nil
	}
	fresh, _, _, err := LoadDramaWritingPlanTx(ctx, tx, p, project, branch, plan, writer.Target, pin.ArtifactID, pin.ReviewArtifactID)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(fresh, *pin) {
		return dramaAdoptionError("DRAMA_WRITING_PLAN_STALE", "专业方案或独审已经变化")
	}
	return verifyNativeWritingPlanReadsTx(ctx, tx, writer, *pin)
}

func verifyNativeWritingPlanReadsTx(ctx context.Context, tx pgx.Tx, writer dramaAdoptionArtifact, pin DramaWritingPlanPin) error {
	wanted := map[string]string{"writing-plan": pin.Writer.ReportDigest, "writing-plan-review": pin.Reviewer.ReportDigest}
	refs := map[string]bool{}
	for _, r := range writer.Binding.Resources {
		if digest, ok := wanted[r.InputRefID]; ok {
			expectedID, expectedGeneration := pin.ArtifactID, pin.Writer.Generation
			if r.InputRefID == "writing-plan-review" {
				expectedID, expectedGeneration = pin.ReviewArtifactID, pin.Reviewer.Generation
			}
			if refs[r.InputRefID] || r.Kind != "production_artifact" || r.ID != expectedID || r.Revision != int64(expectedGeneration) || r.Digest != digest || dramaAdoptionDigest(r.Data) != digest {
				return dramaAdoptionError("DRAMA_WRITING_PLAN_INVALID", "原生修稿的方案来源与固定证明不符")
			}
			refs[r.InputRefID] = true
		}
	}
	if len(refs) != 2 {
		return dramaAdoptionError("DRAMA_WRITING_PLAN_INVALID", "原生修稿缺少完整方案与复验来源")
	}
	rows, err := tx.Query(ctx, `SELECT result FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2 AND operation_id='drama.writing_plan.read' AND status='succeeded' AND input_digest=$3`, writer.TaskID, writer.Generation, writer.Binding.InputDigest)
	if err != nil {
		return err
	}
	defer rows.Close()
	covered := map[string]bool{}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return err
		}
		var read struct {
			InputRefID   string          `json:"inputRefId"`
			SourceDigest string          `json:"sourceDigest"`
			Data         json.RawMessage `json:"data"`
			Coverage     struct {
				ReadReceiptID string `json:"readReceiptId"`
				Complete      bool   `json:"complete"`
			} `json:"coverage"`
		}
		if json.Unmarshal(raw, &read) == nil && wanted[read.InputRefID] != "" && read.SourceDigest == wanted[read.InputRefID] && dramaAdoptionDigest(read.Data) == read.SourceDigest && read.Coverage.ReadReceiptID != "" && read.Coverage.Complete {
			covered[read.InputRefID] = true
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(covered) != 2 {
		return dramaAdoptionError("DRAMA_WRITING_PLAN_READ_REQUIRED", "采用须核原生修稿本代实际完整读取方案与独立复验的回执")
	}
	return nil
}
