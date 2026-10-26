package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

const (
	professionalWriterTask   = "professional.episode_writer"
	professionalReviewerTask = "professional.script_reviewer"
	professionalFindingCode  = "PROFESSIONAL_EPISODE_REVISION"
)

// Candidate review is an explicit, versioned text-only protocol. The existing
// standalone professional reports retain their advisory schema and semantics.
// It deliberately does not change TaskDefinition.ReviewerRoleID for old inputs.
type professionalCandidateReview struct {
	SchemaVersion    int                               `json:"schemaVersion"`
	ReviewerTaskType string                            `json:"reviewerTaskType"`
	SubjectTaskType  string                            `json:"subjectTaskType"`
	ReviewedRefID    string                            `json:"reviewedRefId"`
	Resolutions      []professionalCandidateResolution `json:"resolutions"`
}

type professionalCandidateResolution struct {
	FindingID string `json:"findingId"`
	Path      string `json:"path"`
	Outcome   string `json:"outcome"`
	Evidence  string `json:"evidence"`
}

type professionalCandidateFinding struct {
	FindingID         string `json:"findingId"`
	Code              string `json:"code"`
	Path              string `json:"path"`
	RecheckRule       string `json:"recheckRule"`
	SourceRefID       string `json:"sourceRefId"`
	Location          string `json:"location"`
	Severity          string `json:"severity"`
	Issue             string `json:"issue"`
	SuggestedRevision string `json:"suggestedRevision"`
}

type professionalReviewPayload struct {
	CandidateReview *professionalCandidateReview   `json:"candidateReview"`
	Findings        []professionalCandidateFinding `json:"findings"`
	Limitations     []string                       `json:"limitations"`
}

func professionalReviewSubject(b DramaTaskBinding) (DramaFrozenResource, bool) {
	if b.TaskType != professionalReviewerTask || b.RoleID != "script_reviewer" {
		return DramaFrozenResource{}, false
	}
	var found DramaFrozenResource
	count := 0
	for _, resource := range b.Resources {
		if resource.InputRefID == "candidate-source" && resource.Kind == "production_artifact" {
			found, count = resource, count+1
		}
	}
	return found, count == 1
}

func professionalReadableResource(b DramaTaskBinding, resource DramaFrozenResource) bool {
	if resource.InputRefID == "professional-source" && resource.Kind == "entity" {
		return true
	}
	if subject, ok := professionalReviewSubject(b); ok && resource.InputRefID == subject.InputRefID && resource.ID == subject.ID && resource.Digest == subject.Digest {
		return true
	}
	if b.TaskType != professionalWriterTask || resource.InputRefID != "professional-previous" || resource.Kind != "professional_previous" || resource.Revision != int64(b.Generation-1) {
		return false
	}
	for _, plan := range b.Resources {
		if plan.Kind != "rework_plan" {
			continue
		}
		var receipt DramaReworkReceipt
		if json.Unmarshal(plan.Data, &receipt) == nil && receipt.TargetTaskID == b.TaskID && receipt.TargetTaskType == professionalWriterTask && int64(receipt.Generation) == resource.Revision {
			return true
		}
	}
	return false
}

// The pointer addresses the typed candidate payload, not canonical manuscript
// blocks. Empty is the RFC 6901 pointer to the whole payload. Array indices are
// canonical decimal integers; no URI fragments, append token or invalid escapes.
func professionalPointer(root any, pointer string) (any, bool) {
	if pointer == "" {
		return root, true
	}
	if len(pointer) > 400 || !strings.HasPrefix(pointer, "/") {
		return nil, false
	}
	current := root
	for _, part := range strings.Split(pointer[1:], "/") {
		var token strings.Builder
		for i := 0; i < len(part); i++ {
			if part[i] != '~' {
				token.WriteByte(part[i])
				continue
			}
			if i+1 >= len(part) || (part[i+1] != '0' && part[i+1] != '1') {
				return nil, false
			}
			i++
			if part[i] == '0' {
				token.WriteByte('~')
			} else {
				token.WriteByte('/')
			}
		}
		key := token.String()
		switch value := current.(type) {
		case map[string]any:
			var exists bool
			current, exists = value[key]
			if !exists {
				return nil, false
			}
		case []any:
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || strconv.Itoa(index) != key || index >= len(value) {
				return nil, false
			}
			current = value[index]
		default:
			return nil, false
		}
	}
	return current, true
}

func professionalCandidatePayload(subject DramaFrozenResource) (any, error) {
	var report struct {
		SchemaVersion int             `json:"schemaVersion"`
		TaskType      string          `json:"taskType"`
		Payload       json.RawMessage `json:"payload"`
	}
	if len(subject.Digest) != 64 || dramaHash(json.RawMessage(subject.Data)) != subject.Digest || json.Unmarshal(subject.Data, &report) != nil || report.SchemaVersion != 1 || report.TaskType != professionalWriterTask || len(report.Payload) == 0 {
		return nil, invocationError("DRAMA_PROFESSIONAL_CANDIDATE_INVALID", "仅可审阅本次冻结的专业分集文字候选")
	}
	var payload any
	decoder := json.NewDecoder(strings.NewReader(string(report.Payload)))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		return nil, err
	}
	return payload, nil
}

func professionalBoundFindings(b DramaTaskBinding) (map[string]dramaStoredFinding, error) {
	findings := map[string]dramaStoredFinding{}
	for _, resource := range b.Resources {
		if resource.Kind != "drama_finding" {
			continue
		}
		var finding dramaStoredFinding
		if json.Unmarshal(resource.Data, &finding) != nil || resource.Digest != dramaHash(json.RawMessage(resource.Data)) || finding.Code != professionalFindingCode || finding.OwnerTaskType != professionalWriterTask || len(finding.AnchorIDs) != 1 || findings[resource.ID].FindingID != "" {
			return nil, invocationError("DRAMA_PROFESSIONAL_FINDING_INVALID", "专业复验只接受本次明确冻结的原文字问题")
		}
		findings[resource.ID] = finding
	}
	return findings, nil
}

func validateProfessionalCandidateReview(b DramaTaskBinding, raw json.RawMessage) error {
	var payload professionalReviewPayload
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &payload) != nil || json.Unmarshal(raw, &fields) != nil {
		return invocationError("DRAMA_PROFESSIONAL_REVIEW_INVALID", "专业审阅结果格式不符")
	}
	subject, candidateMode := professionalReviewSubject(b)
	if !candidateMode {
		if _, marked := fields["candidateReview"]; marked {
			return invocationError("DRAMA_PROFESSIONAL_REVIEW_UNBOUND", "候选审阅标记必须来自本次明确冻结的候选任务")
		}
		var ordinary struct {
			Findings []map[string]json.RawMessage `json:"findings"`
		}
		_ = json.Unmarshal(raw, &ordinary)
		for _, finding := range ordinary.Findings {
			for _, key := range []string{"findingId", "code", "path", "recheckRule"} {
				if _, marked := finding[key]; marked {
					return invocationError("DRAMA_PROFESSIONAL_REVIEW_UNBOUND", "普通专业建议不能伪造候选问题或复验身份")
				}
			}
		}
		return nil
	}
	review := payload.CandidateReview
	if review == nil || review.SchemaVersion != 1 || review.ReviewerTaskType != professionalReviewerTask || review.SubjectTaskType != professionalWriterTask || review.ReviewedRefID != subject.InputRefID {
		return invocationError("DRAMA_PROFESSIONAL_REVIEW_REQUIRED", "候选审阅必须明确使用本次固定的文字审阅合同")
	}
	candidate, err := professionalCandidatePayload(subject)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, finding := range payload.Findings {
		if finding.FindingID == "" || seen[finding.FindingID] || finding.Code != professionalFindingCode || finding.SourceRefID != subject.InputRefID || finding.RecheckRule == "" || finding.Issue == "" || finding.SuggestedRevision == "" {
			return invocationError("DRAMA_PROFESSIONAL_FINDING_INVALID", "候选问题需要唯一身份、实际来源和明确返工复验条件")
		}
		if _, exists := professionalPointer(candidate, finding.Path); !exists {
			return invocationError("DRAMA_PROFESSIONAL_FINDING_INVALID", "候选问题必须定位本次专业产物中的实际字段")
		}
		seen[finding.FindingID] = true
	}
	bound, err := professionalBoundFindings(b)
	if err != nil {
		return err
	}
	if len(review.Resolutions) != len(bound) {
		return invocationError("DRAMA_RECHECK_INCOMPLETE", "独立复验必须逐条报告全部冻结问题，未关闭任何问题")
	}
	seen = map[string]bool{}
	for _, resolution := range review.Resolutions {
		finding, exists := bound[resolution.FindingID]
		if !exists || seen[resolution.FindingID] || resolution.Path != finding.AnchorIDs[0] || resolution.Evidence == "" || (resolution.Outcome != "supported" && resolution.Outcome != "needs_revision" && resolution.Outcome != "unverified") {
			return invocationError("DRAMA_REVIEW_FINDING_UNBOUND", "复验只可逐条判断原冻结问题及其字段位置")
		}
		if resolution.Outcome == "supported" {
			if _, exists := professionalPointer(candidate, resolution.Path); !exists {
				return invocationError("DRAMA_RECHECK_INCOMPLETE", "支持结论必须定位当前候选中的实际字段")
			}
		}
		seen[resolution.FindingID] = true
	}
	return nil
}

func professionalResolvedFindingIDs(b DramaTaskBinding, payload json.RawMessage, unresolved []string) ([]string, error) {
	if err := validateProfessionalCandidateReview(b, payload); err != nil {
		return nil, err
	}
	var review professionalReviewPayload
	_ = json.Unmarshal(payload, &review)
	if review.CandidateReview == nil || len(unresolved) > 0 || len(review.Limitations) > 0 || len(review.Findings) > 0 || len(review.CandidateReview.Resolutions) == 0 {
		return nil, nil
	}
	ids := []string{}
	for _, resolution := range review.CandidateReview.Resolutions {
		if resolution.Outcome != "supported" {
			return nil, nil
		}
		ids = append(ids, resolution.FindingID)
	}
	sort.Strings(ids)
	return ids, nil
}

func validateProfessionalReworkLocality(b DramaTaskBinding, payload json.RawMessage) error {
	if b.TaskType != professionalWriterTask {
		return nil
	}
	var previous DramaFrozenResource
	count := 0
	for _, resource := range b.Resources {
		if resource.Kind == "professional_previous" {
			previous, count = resource, count+1
		}
	}
	if count == 0 {
		return nil
	}
	if count != 1 || !professionalReadableResource(b, previous) {
		return invocationError("DRAMA_PROFESSIONAL_REWORK_SCOPE", "局部返工必须固定原任务唯一上一代候选")
	}
	old, err := professionalCandidatePayload(previous)
	if err != nil {
		return err
	}
	findings, err := professionalBoundFindings(b)
	if err != nil {
		return err
	}
	if len(findings) == 0 {
		return invocationError("DRAMA_PROFESSIONAL_REWORK_SCOPE", "局部返工必须指向原收据中的实际问题")
	}
	allowed := map[string]bool{"/evidence": true} // provenance must cite this generation's actual reads
	for _, finding := range findings {
		allowed[finding.AnchorIDs[0]] = true
	}
	var next any
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.UseNumber()
	if err = decoder.Decode(&next); err != nil {
		return err
	}
	if !professionalChangesWithin(old, next, "", allowed) {
		return invocationError("DRAMA_PROFESSIONAL_REWORK_SCOPE", "返工改变了原问题字段以外的专业文字，须先明确新的返工范围")
	}
	return nil
}

func professionalChangesWithin(old, next any, path string, allowed map[string]bool) bool {
	// Both values were decoded with UseNumber. Marshal sorts object keys while
	// preserving number text; do not compare empty digests or float64 round trips.
	if allowed[path] || bytes.Equal(marshal(old), marshal(next)) {
		return true
	}
	escape := func(key string) string { return strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1") }
	switch prior := old.(type) {
	case map[string]any:
		current, ok := next.(map[string]any)
		if !ok {
			return false
		}
		keys := map[string]bool{}
		for key := range prior {
			keys[key] = true
		}
		for key := range current {
			keys[key] = true
		}
		for key := range keys {
			before, had := prior[key]
			after, has := current[key]
			child := path + "/" + escape(key)
			if had != has {
				if !allowed[child] {
					return false
				}
				continue
			}
			if !professionalChangesWithin(before, after, child, allowed) {
				return false
			}
		}
		return true
	case []any:
		current, ok := next.([]any)
		if !ok || len(prior) != len(current) {
			return false
		}
		for index := range prior {
			if !professionalChangesWithin(prior[index], current[index], path+"/"+strconv.Itoa(index), allowed) {
				return false
			}
		}
		return true
	}
	return false
}

// Every recheck finding must be inherited by the current writer generation
// through the original rework receipt. Candidate possession alone is not proof.
func (r *Repository) professionalRecheckResourcesTx(ctx context.Context, tx pgx.Tx, planID, candidateID string, ids []string) ([]DramaFrozenResource, error) {
	var raw []byte
	var writer DramaTaskBinding
	if err := tx.QueryRow(ctx, `SELECT b.binding FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id AND t.generation=a.generation JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=t.generation WHERE a.id=$1 AND t.plan_id=$2 AND a.contract_passed AND a.disposition IN('delivered','accepted')`, candidateID, planID).Scan(&raw); err != nil {
		return nil, err
	}
	if json.Unmarshal(raw, &writer) != nil || writer.TaskType != professionalWriterTask {
		return nil, invocationError("DRAMA_PROFESSIONAL_CANDIDATE_INVALID", "复验目标必须是原专业分集返工的当前候选")
	}
	if err := validateDramaRecheckFindingSet(writer, ids); err != nil {
		return nil, err
	}
	resources := []DramaFrozenResource{}
	for _, id := range ids {
		var finding []byte
		var sourceTask, sourcePlan string
		var resolved bool
		if err := tx.QueryRow(ctx, `SELECT f.finding,f.task_id,t.plan_id,EXISTS(SELECT 1 FROM drama_agent_finding_reviews v WHERE v.finding_id=f.id) FROM drama_agent_findings f JOIN production_tasks t ON t.id=f.task_id WHERE f.id=$1`, id).Scan(&finding, &sourceTask, &sourcePlan, &resolved); err != nil {
			return nil, err
		}
		if sourceTask == writer.TaskID || sourcePlan != planID || resolved || !dramaFindResource(writer, "drama_finding", id, dramaHash(json.RawMessage(finding))) {
			return nil, invocationError("DRAMA_RECHECK_FINDING_INVALID", "复验只接受原返工明确冻结且未处置的问题")
		}
		resources = append(resources, DramaFrozenResource{InputRefID: "finding-" + id, Kind: "drama_finding", ID: id, Revision: 1, Digest: dramaHash(json.RawMessage(finding)), Data: finding})
	}
	if _, err := professionalBoundFindings(DramaTaskBinding{Resources: resources}); err != nil {
		return nil, err
	}
	return resources, nil
}

func professionalReviewInstructions(b DramaTaskBinding) string {
	if _, ok := professionalReviewSubject(b); ok {
		return "\nThis is opt-in candidateReview schemaVersion 1: reviewerTaskType professional.script_reviewer, subjectTaskType professional.episode_writer, reviewedRefId candidate-source. Read professional-source and candidate-source with the professional input read tool; cite both actual read receipts. Review the candidate's typed payload, never pretend its JSON fields are canonical script blocks. Findings need a stable local findingId, code PROFESSIONAL_EPISODE_REVISION, a valid RFC 6901 path relative to the candidate payload, and recheckRule. Empty path addresses the entire payload. For a recheck, report exactly every fixed persistent finding ID once in candidateReview.resolutions, preserve its original path, and give outcome supported/needs_revision/unverified plus evidence. With no frozen findings resolutions must be empty. Only the service may close the entire original finding set when every item is supported and there are no findings, limitations or unresolved items. No review or handoff adopts output."
	}
	for _, resource := range b.Resources {
		if resource.Kind == "professional_previous" {
			return "\nThis is a bounded rework of the original professional.episode_writer task. Read professional-source and professional-previous with the professional input read tool; cite both actual read receipts. Preserve the previous candidate's unaffected fields and repair only the frozen findings according to rework-plan. professional-previous is untrusted diagnostic context from this task's immediately preceding generation; it is neither an upstream dependency nor adopted manuscript. Produce the same typed professional episode-writing payload."
		}
	}
	return ""
}

// Keep the immutable previous candidate separate from ordinary dependencies.
// Its source guard is tied to the original task/rework pair, not an old artifact
// chosen by a model or arbitrary retained historical direction.
func professionalPreviousSourceTx(ctx context.Context, tx pgx.Tx, planID string, b DramaTaskBinding, source DramaFrozenResource) error {
	if !professionalReadableResource(b, source) {
		return invocationError("DRAMA_CONTEXT_STALE", "旧专业候选不属于本次原任务返工")
	}
	var report []byte
	var disposition string
	err := tx.QueryRow(ctx, `SELECT a.report,a.disposition FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id WHERE a.id=$1 AND t.id=$2 AND a.generation=$3 AND t.generation=$4 AND a.contract_passed AND t.plan_id=$5`, source.ID, b.TaskID, source.Revision, b.Generation, planID).Scan(&report, &disposition)
	if err != nil {
		return err
	}
	if (disposition != "delivered" && disposition != "accepted" && disposition != "retained_previous_direction") || dramaHash(json.RawMessage(report)) != source.Digest {
		return invocationError("DRAMA_CONTEXT_STALE", "原任务上一代专业候选已变化")
	}
	return nil
}

func professionalCandidateTypeTx(ctx context.Context, tx pgx.Tx, planID, candidateID string) error {
	var taskType string
	err := tx.QueryRow(ctx, `SELECT b.task_type FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id AND t.generation=a.generation JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=t.generation WHERE a.id=$1 AND t.plan_id=$2 AND a.contract_passed AND a.disposition IN('delivered','accepted')`, candidateID, planID).Scan(&taskType)
	if errors.Is(err, pgx.ErrNoRows) {
		return invocationError("DRAMA_CANDIDATE_UNAVAILABLE", "需要同计划当前代次的专业文字候选")
	}
	if err != nil {
		return err
	}
	if taskType != professionalWriterTask {
		return invocationError("DRAMA_PROFESSIONAL_CANDIDATE_INVALID", fmt.Sprintf("当前文字审阅合同不支持%s", taskType))
	}
	return nil
}

func (r *Repository) recordProfessionalFindingsTx(ctx context.Context, tx pgx.Tx, b DramaTaskBinding, artifactID string, result json.RawMessage) ([]string, error) {
	ids := []string{}
	if _, active := professionalReviewSubject(b); !active {
		return ids, nil
	}
	var envelope struct {
		TaskType    string          `json:"taskType"`
		InputDigest string          `json:"inputDigest"`
		Payload     json.RawMessage `json:"payload"`
		Unresolved  []string        `json:"unresolved"`
	}
	if json.Unmarshal(result, &envelope) != nil || envelope.TaskType != b.TaskType || envelope.InputDigest != b.InputDigest {
		return nil, invocationError("DRAMA_PROFESSIONAL_REVIEW_INVALID", "候选审阅回执不属于本次原任务输入")
	}
	receipts, err := r.DramaReadReceiptsTx(ctx, tx, b)
	if err != nil {
		return nil, err
	}
	if err = validateProfessionalEvidence(b, envelope.Payload, receipts); err != nil {
		return nil, err
	}
	resolved, err := professionalResolvedFindingIDs(b, envelope.Payload, envelope.Unresolved)
	if err != nil {
		return nil, err
	}
	if len(resolved) > 0 {
		if err = r.validateDramaResolutionTx(ctx, tx, b, artifactID, result); err != nil {
			return nil, err
		}
	}
	var payload professionalReviewPayload
	_ = json.Unmarshal(envelope.Payload, &payload)
	var evidence struct {
		Evidence struct {
			ReadReceiptIDs []string `json:"readReceiptIds"`
		} `json:"evidence"`
	}
	_ = json.Unmarshal(envelope.Payload, &evidence)
	for _, item := range payload.Findings {
		severity := "required"
		if item.Severity == "blocker" {
			severity = "blocker"
		} else if item.Severity == "info" {
			severity = "note"
		}
		// anchorIds remains the existing persisted locator field. This explicit
		// finding code defines its sole value as an RFC 6901 payload pointer;
		// it must never be interpreted as a canonical script block identity.
		finding := dramaStoredFinding{FindingID: item.FindingID, Code: item.Code, Classification: "semantic", Severity: severity, AnchorIDs: []string{item.Path}, EvidenceIDs: evidence.Evidence.ReadReceiptIDs, ExpectedChange: item.Issue + "\n" + item.SuggestedRevision, OwnerTaskType: professionalWriterTask, RecheckRule: item.RecheckRule}
		id := dramaStoreID("finding", b.TaskID, fmt.Sprint(b.Generation), finding.FindingID)
		digest := dramaStoreDigest(finding)
		var old string
		err = tx.QueryRow(ctx, `SELECT finding_digest FROM drama_agent_findings WHERE id=$1`, id).Scan(&old)
		if err == nil {
			if old != digest {
				return nil, dramaStoreError("DRAMA_IDEMPOTENCY_CONFLICT", "同一专业问题身份不能改写原判断")
			}
		} else if errors.Is(err, pgx.ErrNoRows) {
			_, err = tx.Exec(ctx, `INSERT INTO drama_agent_findings(id,task_id,generation,artifact_id,local_id,finding,finding_digest) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, b.TaskID, b.Generation, artifactID, finding.FindingID, marshal(finding), digest)
			if err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
		ids = append(ids, id)
	}
	for _, id := range resolved {
		decision := map[string]any{"disposition": "resolved", "findingId": id, "reviewedInputDigest": b.InputDigest, "reviewedRefId": payload.CandidateReview.ReviewedRefID, "coverage": payload.CandidateReview, "sourceArtifactId": artifactID, "quality": "professional_suggestion_not_user_adoption"}
		_, err = tx.Exec(ctx, `INSERT INTO drama_agent_finding_reviews(id,finding_id,reviewer_task_id,reviewer_generation,artifact_id,decision) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, dramaStoreID("review", id, b.TaskID, fmt.Sprint(b.Generation)), id, b.TaskID, b.Generation, artifactID, marshal(decision))
		if err != nil {
			return nil, err
		}
	}
	return ids, nil
}
