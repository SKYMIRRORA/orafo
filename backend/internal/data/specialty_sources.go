package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"strings"
)

type SpecialtyReopenEvidence struct {
	ProjectID       string          `json:"projectId"`
	ImportRecordID  string          `json:"importRecordId"`
	ArchiveSHA256   string          `json:"archiveSha256"`
	SourceProjectID string          `json:"sourceProjectId"`
	SourceRevision  int64           `json:"sourceRevision"`
	Warnings        json.RawMessage `json:"warnings"`
}
type SpecialtyDeliveryEvidence struct {
	DeliveryRevisionID string                         `json:"deliveryRevisionId"`
	Revision           int64                          `json:"revision"`
	Ordinal            int                            `json:"ordinal"`
	ProjectRevision    int64                          `json:"projectRevision"`
	Specification      json.RawMessage                `json:"specification"`
	Files              []domain.DeliveryFile          `json:"files"`
	SourceMappings     []domain.DeliveryUseDependency `json:"sourceMappings"`
	SourceCoverage     domain.DeliveryUseCoverage     `json:"sourceCoverage"`
	Review             SpecialtyDeliveryReview        `json:"review"`
	CurrentUseCheck    domain.Row                     `json:"currentUseCheck"`
	Reopen             *SpecialtyReopenEvidence       `json:"reopen,omitempty"`
	EvidenceScope      string                         `json:"evidenceScope"`
}

// Safe review metadata describes the original round. It never discloses its
// snapshot, comments, reviewer identities or storage locations.
type SpecialtyDeliveryReview struct {
	RoundID                  string `json:"roundId"`
	Revision                 int64  `json:"revision"`
	Status                   string `json:"status"`
	Purpose                  string `json:"purpose"`
	Assigned                 int    `json:"assigned"`
	Required                 int    `json:"required"`
	Decisions                int    `json:"decisions"`
	ApprovedRequired         int    `json:"approvedRequired"`
	ActiveRequired           int    `json:"activeRequired"`
	DecisionCoverageComplete bool   `json:"decisionCoverageComplete"`
	ApprovalState            string `json:"approvalState"`
}

// Known scope notes are evidence to retain, not blanket permission to call a
// partial source complete. Unknown or blocking gaps still fail closed.
func specialtyDeliveryCoverage(files []domain.DeliveryFile, graph deliveryUseGraph) error {
	bad := func() error {
		return domain.E("specialty_source_required", "正式交付缺固定源映射或包含未支持的来源缺口")
	}
	if len(graph.Dependencies) == 0 || !graph.Coverage.Complete && len(graph.Coverage.Notes) == 0 || graph.Coverage.Complete && len(graph.Coverage.Notes) != 0 {
		return bad()
	}
	byID, mapped, textSource := map[string]domain.DeliveryFile{}, map[string]bool{}, map[string]bool{}
	for _, f := range files {
		byID[f.RequirementID] = f
	}
	for _, note := range graph.Coverage.Notes {
		f, ok := byID[note.RequirementID]
		if !ok || note.Blocking {
			return bad()
		}
		allowed := false
		switch note.Code {
		case "human_text":
			allowed = f.Kind == "notes" && strings.TrimSpace(f.Text) != ""
			textSource[f.RequirementID] = allowed
		case "handwritten_caption":
			allowed = f.Kind == "video" || f.Kind == "subtitles"
			if f.Kind == "subtitles" && len(f.Captions) != 0 {
				textSource[f.RequirementID] = true
			}
		case "font_scope":
			allowed = f.Kind == "video" || f.Kind == "subtitles"
		case "flattened_composition_unverified":
			allowed = f.Kind == "cover"
		case "source_project_scope":
			allowed = f.Kind == "source-project"
		case "legacy_render_report", "producer_lineage_scope":
			allowed = f.Kind == "video"
		case "audio_producer_lineage_scope":
			allowed = f.Kind == "audio"
		}
		if !allowed {
			return bad()
		}
	}
	for _, d := range graph.Dependencies {
		f, ok := byID[d.RequirementID]
		if !ok || d.FileKind != f.Kind {
			return bad()
		}
		mapped[d.RequirementID] = true
	}
	for _, f := range files {
		if !mapped[f.RequirementID] && !textSource[f.RequirementID] {
			return bad()
		}
	}
	return nil
}

func specialtyDeliveryReviewTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, delivery string) (SpecialtyDeliveryReview, error) {
	v := SpecialtyDeliveryReview{ApprovalState: "not_checked"}
	err := tx.QueryRow(ctx, `SELECT r.id::text,r.revision,r.status,r.purpose FROM delivery_revisions d JOIN review_rounds r ON r.id=d.round_id AND r.project_id=d.project_id AND r.branch_id=d.branch_id WHERE d.id::text=$1 AND d.workspace_id::text=$2 AND d.project_id::text=$3 AND d.branch_id::text=$4 AND r.purpose='project' AND r.snapshot#>>'{deliveryTarget,id}'=$1 FOR SHARE OF r`, delivery, p.WorkspaceID, project, branch).Scan(&v.RoundID, &v.Revision, &v.Status, &v.Purpose)
	if err != nil {
		return v, err
	}
	err = tx.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE q.required),count(d.id),count(*) FILTER(WHERE q.required AND d.decision='approved' AND d.reviewed_revision=r.reviewed_revision),count(*) FILTER(WHERE q.required AND m.disabled_at IS NULL AND m.role IN ('owner','editor','reviewer')) FROM reviewer_requirements q JOIN review_rounds r ON r.id=q.round_id LEFT JOIN review_decisions d ON d.round_id=q.round_id AND d.reviewer_id=q.reviewer_id LEFT JOIN memberships m ON m.workspace_id=q.workspace_id AND m.user_id=q.reviewer_id WHERE q.round_id::text=$1`, v.RoundID).Scan(&v.Assigned, &v.Required, &v.Decisions, &v.ApprovedRequired, &v.ActiveRequired)
	if err != nil {
		return v, err
	}
	v.DecisionCoverageComplete = v.Required > 0 && v.ApprovedRequired == v.Required && v.ActiveRequired == v.Required
	if v.Status == "approved" && v.DecisionCoverageComplete {
		v.ApprovalState = "recorded_approved"
	} else if v.Status == "open" || v.Status == "changes_requested" {
		v.ApprovalState = "not_approved"
	}
	return v, nil
}

// This adapter reads formal recorded files, source mappings and an optional
// real import receipt. It never asserts a player/physical-byte/external test.
func SpecialtyDeliveryEvidenceTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, delivery, reopened string) (SpecialtyDeliveryEvidence, error) {
	var out SpecialtyDeliveryEvidence
	if err := CheckProjectTx(ctx, tx, p, project); err != nil {
		return out, err
	}
	var rawFiles, rawSpec, rawRow []byte
	var purpose string
	err := tx.QueryRow(ctx, `SELECT d.id::text,d.revision,d.ordinal,d.project_revision,d.brief_document,d.files,to_jsonb(d),r.purpose FROM delivery_revisions d JOIN review_rounds r ON r.id=d.round_id AND r.project_id=d.project_id AND r.branch_id=d.branch_id WHERE d.id::text=$1 AND d.workspace_id::text=$2 AND d.project_id::text=$3 AND d.branch_id::text=$4 FOR SHARE OF d,r`, delivery, p.WorkspaceID, project, branch).Scan(&out.DeliveryRevisionID, &out.Revision, &out.Ordinal, &out.ProjectRevision, &rawSpec, &rawFiles, &rawRow, &purpose)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, domain.E("specialty_source_required", "缺少当前工程分支的正式交付版本")
	}
	if err != nil {
		return out, err
	}
	var row domain.Row
	if purpose != "project" || json.Unmarshal(rawFiles, &out.Files) != nil || json.Unmarshal(rawRow, &row) != nil || len(out.Files) < 1 || len(out.Files) > 64 || !json.Valid(rawSpec) {
		return out, domain.E("specialty_source_invalid", "正式交付规格、文件或原审核身份无法核对")
	}
	var specification domain.BriefDocument
	if strictValue(json.RawMessage(rawSpec), &specification) != nil || validateBrief(&specification) != nil || len(specification.Deliverables) == 0 {
		return out, domain.E("specialty_source_required", "正式交付缺有效输出规格与交付项")
	}
	requirements := map[string]bool{}
	for _, requirement := range specification.Deliverables {
		requirements[requirement.ID] = true
	}
	seenFiles := map[string]bool{}
	out.Specification = json.RawMessage(rawSpec)
	out.EvidenceScope = "formal_records_only_no_physical_playback_or_external_roundtrip"
	for _, file := range out.Files {
		if !domain.ValidID(file.AssetID) || !domain.ValidSHA256(file.SHA256) || file.Size < 1 || !requirements[file.RequirementID] || seenFiles[file.RequirementID] {
			return out, domain.E("specialty_source_required", "交付文件尚无实际固定原件身份、摘要或字节数；准备清单不当文件")
		}
		seenFiles[file.RequirementID] = true
		var sha string
		var size int64
		if err = tx.QueryRow(ctx, `SELECT sha256,size FROM assets WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 FOR SHARE`, file.AssetID, p.WorkspaceID, project).Scan(&sha, &size); err != nil {
			return out, err
		}
		if sha != file.SHA256 || size != file.Size {
			return out, domain.E("specialty_source_invalid", "正式交付与原件登记的摘要或字节数不同")
		}
	}
	graph, legacy, err := fixedDeliveryUseGraph(ctx, tx, project, branch, row)
	if err != nil {
		return out, err
	}
	if legacy {
		return out, domain.E("specialty_source_required", "旧交付缺完整固定源映射，不能作为本专项的当前证据")
	}
	useContext, err := deliveryUseContext(row["use_context"])
	if err != nil {
		return out, err
	}
	check, _, err := evaluateDeliveryUse(ctx, tx, p, project, branch, delivery, graph, useContext, "download", false)
	if err != nil {
		return out, err
	}
	if err = specialtyDeliveryCoverage(out.Files, graph); err != nil {
		return out, err
	}
	out.SourceMappings = graph.Dependencies
	out.SourceCoverage = graph.Coverage
	if out.Review, err = specialtyDeliveryReviewTx(ctx, tx, p, project, branch, delivery); err != nil {
		return out, err
	}
	// Clock sampling is not part of source identity. The policy/finding state
	// is freshly recomputed on each admission and each future provider send.
	out.CurrentUseCheck = domain.Row{"checkDigest": check.CheckDigest, "ready": check.Ready, "coverage": check.Coverage, "findings": check.Findings, "decisions": check.Decisions}
	if reopened != "" {
		if err = CheckProjectTx(ctx, tx, p, reopened); err != nil {
			return out, err
		}
		v := SpecialtyReopenEvidence{ProjectID: reopened}
		var audit, source []byte
		err = tx.QueryRow(ctx, `SELECT id::text,archive_sha256,source_project_id::text,source_revision,warnings,source_audit,source_snapshot FROM project_imports WHERE workspace_id::text=$1 AND project_id::text=$2 FOR SHARE`, p.WorkspaceID, reopened).Scan(&v.ImportRecordID, &v.ArchiveSHA256, &v.SourceProjectID, &v.SourceRevision, &v.Warnings, &audit, &source)
		if errors.Is(err, pgx.ErrNoRows) {
			return out, domain.E("specialty_source_required", "所选工程没有完整工程包的真实导入记录")
		}
		if err != nil {
			return out, err
		}
		var original domain.Snapshot
		var history struct {
			DeliveryRevisions []domain.Row `json:"deliveryRevisions"`
		}
		if v.SourceProjectID != project || !domain.ValidSHA256(v.ArchiveSHA256) || json.Unmarshal(source, &original) != nil || original.Project.ID != project || original.Project.BranchID != branch || json.Unmarshal(audit, &history) != nil {
			return out, domain.E("specialty_source_invalid", "回开记录不属于所选原工程或没有完整来源")
		}
		found := false
		for _, historic := range history.DeliveryRevisions {
			if domain.String(historic, "id") == delivery && int64(domain.Number(historic, "revision")) == out.Revision {
				found = true
			}
		}
		if !found {
			return out, domain.E("specialty_source_required", "回开包未携带所选正式交付版本的原历史")
		}
		out.Reopen = &v
	}
	return out, nil
}

type SpecialtyEvaluationEvidence struct {
	EvaluationID  string           `json:"evaluationId"`
	TaskID        string           `json:"taskId"`
	Generation    int              `json:"generation"`
	RunID         string           `json:"runId"`
	TaskType      string           `json:"taskType"`
	DefinitionRef creativeteam.Ref `json:"definitionRef"`
	SourceDigest  string           `json:"sourceDigest"`
	InputDigest   string           `json:"inputDigest"`
	Score         int              `json:"score"`
	Verdict       string           `json:"verdict"`
	Comment       string           `json:"comment"`
	Budget        json.RawMessage  `json:"budget"`
	RunState      string           `json:"runState"`
	OriginalRefs  json.RawMessage  `json:"originalRefs"`
}

func SpecialtyEvaluationEvidenceTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, ids []string, compare bool) ([]SpecialtyEvaluationEvidence, error) {
	if err := CheckProjectTx(ctx, tx, p, project); err != nil {
		return nil, err
	}
	out := []SpecialtyEvaluationEvidence{}
	for _, id := range ids {
		var v SpecialtyEvaluationEvidence
		var ref []byte
		err := tx.QueryRow(ctx, `SELECT e.id::text,e.task_id::text,e.generation,e.run_id::text,b.task_type,e.definition_ref,e.source_digest,e.input_digest,e.score,e.verdict,e.comment,r.data->'budget',r.state,e.original_refs FROM creative_team_evaluations e JOIN production_task_runs g ON g.task_id=e.task_id::text AND g.generation=e.generation AND g.run_id=e.run_id::text JOIN production_tasks t ON t.id=g.task_id JOIN production_plans p ON p.id=t.plan_id JOIN runtime_runs r ON r.id=g.run_id AND r.actor_id=p.actor_id AND r.workspace_id=p.workspace_id AND r.project_id=p.project_id JOIN drama_agent_task_bindings b ON b.task_id=g.task_id AND b.generation=g.generation WHERE e.id::text=$1 AND e.workspace_id::text=$2 AND e.user_id::text=$3 AND e.project_id::text=$4 AND e.branch_id::text=$5 AND p.actor_id=$3 AND p.workspace_id=$2 AND p.project_id=$4 AND p.branch_id=$5 AND b.binding#>'{creativeTeam,definitionRef}'=e.definition_ref AND b.input_digest=e.input_digest AND b.binding->>'definitionSourceDigest'=e.source_digest FOR SHARE OF e,g,t,p,r,b`, id, p.WorkspaceID, p.UserID, project, branch).Scan(&v.EvaluationID, &v.TaskID, &v.Generation, &v.RunID, &v.TaskType, &ref, &v.SourceDigest, &v.InputDigest, &v.Score, &v.Verdict, &v.Comment, &v.Budget, &v.RunState, &v.OriginalRefs)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.E("specialty_source_required", "所选评价缺本人同工程分支的原任务、固定定义和真实回执")
		}
		if err != nil {
			return nil, err
		}
		if json.Unmarshal(ref, &v.DefinitionRef) != nil || !creativeteam.ValidRef(v.DefinitionRef) || v.DefinitionRef.Kind != creativeteam.DefinitionKind || !domain.ValidSHA256(v.SourceDigest) || !domain.ValidSHA256(v.InputDigest) || !json.Valid(v.Budget) || v.Score < 0 || v.Score > 5 {
			return nil, domain.E("specialty_source_invalid", "原评价的固定版本、预算或评分记录无效")
		}
		out = append(out, v)
	}
	if compare && (len(out) != 2 || out[0].TaskType != out[1].TaskType || out[0].DefinitionRef.ID != out[1].DefinitionRef.ID || out[0].DefinitionRef.Revision == out[1].DefinitionRef.Revision || out[0].SourceDigest != out[1].SourceDigest || (out[0].RunState != "succeeded" && out[0].RunState != "failed") || (out[1].RunState != "succeeded" && out[1].RunState != "failed")) {
		return nil, domain.E("specialty_source_required", "版本比较需要同输入摘要、同任务及两个不同固定定义版本的真实评价对")
	}
	return out, nil
}
