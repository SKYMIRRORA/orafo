package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"io"
	"net/http"
	"orafo/internal/gateway"
	"regexp"
	"strings"
)

type MethodStep struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Title     string   `json:"title"`
	DependsOn []string `json:"dependsOn"`
	Required  bool     `json:"required"`
}
type MethodExample struct {
	Name        string             `json:"name"`
	Goal        string             `json:"goal"`
	Bindings    map[string]Binding `json:"bindings"`
	ExpectValid bool               `json:"expectValid"`
}
type ValidationCheck struct {
	Name    string `json:"name"`
	Passed  bool   `json:"passed"`
	Message string `json:"message"`
}
type MethodValidation struct {
	Valid               bool              `json:"valid"`
	Checks              []ValidationCheck `json:"checks"`
	MissingCapabilities []string          `json:"missingCapabilities"`
	ProviderCalls       int               `json:"providerCalls"`
	Verification        string            `json:"verification"`
}

var semver = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

func ValidateMethod(skill Skill, capabilities []gateway.Capability) MethodValidation {
	if skill.DomainExecution != nil {
		if skill.DomainExecution.Kind == "interview-program" {
			return validateInterviewDomainMethod(skill, capabilities)
		}
		if skill.DomainExecution.Kind == "long-video-recut" {
			return validateLongVideoDomainMethod(skill, capabilities)
		}
		if skill.DomainExecution.Kind == "comic-structure" {
			return validateComicDomainMethod(skill, capabilities)
		}
		if skill.DomainExecution.Kind == "reference-video" {
			return validateReferenceVideoDomainMethod(skill, capabilities)
		}
		if skill.DomainExecution.Kind == "research-writing" {
			return validateResearchDomainMethod(skill, capabilities)
		}
		if skill.DomainExecution.Kind == "series-adaptation" {
			return validateSeriesAdaptationMethod(skill, capabilities)
		}
		if skill.DomainExecution.Kind == "product-visual" {
			return validateProductVisualDomainMethod(skill, capabilities)
		}
		if skill.DomainExecution.Kind == "narration-caption" {
			return validateNarrationDomainMethod(skill, capabilities)
		}
		if skill.DomainExecution.Kind == "story-short" {
			return validateStoryDomainMethod(skill, capabilities)
		}
		return validateCharacterDomainMethod(skill, capabilities)
	}
	if skill.Execution != nil {
		return validatePipelineMethod(skill, capabilities)
	}
	result := MethodValidation{Valid: true, Checks: []ValidationCheck{}, MissingCapabilities: []string{}, Verification: "deterministic_validation_only"}
	check := func(name string, pass bool, message string) {
		result.Checks = append(result.Checks, ValidationCheck{name, pass, message})
		if !pass {
			result.Valid = false
		}
	}
	check("identity", skill.Title != "" && semver.MatchString(skill.Version), "填写标题和 major.minor.patch 版本号")
	check("applicability", skill.Description != "" && len(skill.WhenNotToUse) > 0, "说明用途和至少一类不适用任务")
	check("instructions", strings.TrimSpace(skill.Instructions) != "", "提供实际方法说明")
	modality := ""
	for _, c := range skill.Capabilities {
		if c == "text.generate" {
			modality = "text"
		}
		if c == "image.generate" {
			modality = "image"
		}
	}
	check("capability-contract", len(skill.Capabilities) == 1 && modality != "", "当前方法执行器支持每次制作一个文本或图像候选")
	outputs := map[string]bool{}
	if modality == "text" {
		outputs["draft_text"] = true
	} else if modality == "image" {
		outputs["image_asset"] = true
		outputs["candidate_take"] = true
	}
	outputOK := len(skill.Outputs) == len(outputs)
	seenOutputs := map[string]bool{}
	for _, out := range skill.Outputs {
		if !outputs[out] || seenOutputs[out] {
			outputOK = false
		}
		seenOutputs[out] = true
	}
	check("output-contract", outputOK, "文本交付 draft_text；图像交付 image_asset 和 candidate_take")
	toolsOK := true
	for _, tool := range skill.Tools {
		if tool != "memory.search" && tool != "skill.load" {
			toolsOK = false
		}
	}
	check("tool-scope", toolsOK, "只可申请已登记的项目范围读取工具")
	variableOK := true
	variableNames := map[string]bool{}
	for _, v := range skill.Inputs {
		if v.Name == "" || variableNames[v.Name] {
			variableOK = false
		}
		variableNames[v.Name] = true
	}
	check("input-identities", variableOK, "输入变量名称必须唯一且非空")
	checksOK := true
	requiredChecks := map[string]bool{"candidate_registered": false}
	if modality == "image" {
		requiredChecks["image_decode"] = false
	} else {
		requiredChecks["nonempty_output"] = false
	}
	for _, name := range skill.Checks {
		if _, ok := requiredChecks[name]; !ok {
			checksOK = false
		} else {
			requiredChecks[name] = true
		}
	}
	for _, found := range requiredChecks {
		checksOK = checksOK && found
	}
	check("required-output-checks", checksOK, "登记候选及对应文本/图像有效性检查必须保留；其他检查器尚未接入")
	expected := []string{"prompt.compile", "model.generate", "output.validate"}
	stepsOK := len(skill.Steps) == 3
	ids := map[string]bool{}
	for i, step := range skill.Steps {
		if i >= len(expected) || step.ID == "" || ids[step.ID] || step.Kind != expected[i] || !step.Required {
			stepsOK = false
		}
		ids[step.ID] = true
		if i == 0 && len(step.DependsOn) > 0 {
			stepsOK = false
		}
		if i > 0 && (len(step.DependsOn) != 1 || step.DependsOn[0] != skill.Steps[i-1].ID) {
			stepsOK = false
		}
	}
	check("executable-step-order", stepsOK, "必需步骤依次为编译、制作、验证；不能跳过交付检查")
	hasNormal, hasNegative := false, false
	for _, ex := range skill.Examples {
		if ex.ExpectValid {
			hasNormal = true
		} else {
			hasNegative = true
		}
		p := PromptDefinition{ID: skill.ID, Version: 1, Variables: skill.Inputs, Bindings: ex.Bindings, Sections: []Section{{ID: "method", Role: "user", Content: skill.Instructions}}}
		_, err := Compile(p, ex.Goal, nil, 24000)
		if strings.TrimSpace(ex.Goal) == "" {
			err = &RuntimeError{"GOAL_REQUIRED", "制作目标必填"}
		}
		check("example:"+ex.Name, (err == nil) == ex.ExpectValid, "样例应得到其声明的编译通过或拒绝结果")
	}
	check("regression-cases", hasNormal && hasNegative, "至少包含一个正常样例和一个错误输入样例")
	for _, required := range skill.Capabilities {
		available := false
		for _, cap := range capabilities {
			if cap.ID == required && cap.Available {
				available = true
			}
		}
		if !available {
			result.MissingCapabilities = append(result.MissingCapabilities, required)
		}
	}
	return result
}
func (r *Repository) Skill(ctx context.Context, workspace, project, ref string) (Skill, error) {
	if builtin, e := ResolveSkill(ref); e == nil {
		return builtin, nil
	}
	parts := strings.Split(ref, "@")
	if len(parts) != 2 {
		return Skill{}, &RuntimeError{"SKILL_VERSION_MISSING", "需要固定 id@version"}
	}
	var raw []byte
	var status string
	var skill Skill
	e := r.Pool.QueryRow(ctx, `SELECT definition,status FROM runtime_skill_versions WHERE workspace_id=$1 AND project_id=$2 AND id=$3 AND version=$4`, workspace, project, parts[0], parts[1]).Scan(&raw, &status)
	if errors.Is(e, pgx.ErrNoRows) {
		return skill, &RuntimeError{"SKILL_VERSION_MISSING", "该方法版本不可访问"}
	}
	if e != nil {
		return skill, e
	}
	if e = json.Unmarshal(raw, &skill); e != nil {
		return skill, e
	}
	skill.Status = status
	if status != "published" && status != "deprecated" {
		return skill, &RuntimeError{"SKILL_NOT_PUBLISHED", "草稿或已撤销的方法不能派发制作"}
	}
	return skill, nil
}
func (r *Repository) Skills(ctx context.Context, workspace, project string) ([]Skill, error) {
	out := BuiltinSkills()
	rows, e := r.Pool.Query(ctx, `SELECT definition,status FROM runtime_skill_versions WHERE workspace_id=$1 AND project_id=$2 ORDER BY created_at DESC LIMIT 100`, workspace, project)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var status string
		if e = rows.Scan(&raw, &status); e != nil {
			return nil, e
		}
		var skill Skill
		if e = json.Unmarshal(raw, &skill); e != nil {
			return nil, e
		}
		skill.Status = status
		out = append(out, skill)
	}
	return out, rows.Err()
}
func (r *Repository) SaveSkill(ctx context.Context, workspace, project, actor string, skill Skill, g *gateway.Gateway) (Skill, error) {
	if skill.LearningEvidenceRef != nil {
		return skill, &RuntimeError{"SKILL_AUTHOR_INVALID", "学习来源须通过原方法创作操作明确核对，不能从旧保存入口伪造引用"}
	}
	if skill.ID == "" {
		skill.ID = "project." + uuid.NewString()
	}
	if strings.HasPrefix(skill.ID, "orafo.") {
		return skill, &RuntimeError{"NAMESPACE_RESERVED", "请将内置方法另存到项目空间"}
	}
	if skill.Status != "draft" && skill.Status != "published" {
		return skill, &RuntimeError{"SKILL_STATUS_INVALID", "保存草稿或发布已验证的方法"}
	}
	validation := ValidateMethod(skill, g.Capabilities())
	if skill.Status == "published" && !validation.Valid {
		return skill, &RuntimeError{"METHOD_VALIDATION_FAILED", "发布前需要通过输入、步骤、交付和样例校验"}
	}
	skill.Verification = "deterministic_validation_only_live_unverified"
	// Domain inputs are a closed typed request, not ordinary prompt variables.
	// Preserve the legacy normalization only for ordinary and G01 methods.
	if skill.DomainExecution == nil {
		skill.RequiredInputs = []string{"goal"}
		for _, variable := range skill.Inputs {
			if variable.Required {
				skill.RequiredInputs = append(skill.RequiredInputs, variable.Name)
			}
		}
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return skill, e
	}
	defer tx.Rollback(ctx)
	if e = projectAuthoringAuthority(ctx, tx, Scope{WorkspaceID: workspace, ProjectID: project, ActorID: actor}); e != nil {
		return skill, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO runtime_skill_versions(id,version,workspace_id,project_id,actor_id,status,definition,validation) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, skill.ID, skill.Version, workspace, project, actor, skill.Status, marshal(skill), marshal(validation)); e != nil {
		return skill, e
	}
	return skill, tx.Commit(ctx)
}

func (r *Repository) UpdateSkillStatus(ctx context.Context, scope Scope, id, version, status string) error {
	if status != "revoked" && status != "deprecated" {
		return &RuntimeError{"SKILL_STATUS_INVALID", "已发布版本可弃用或撤销"}
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return e
	}
	tag, e := tx.Exec(ctx, `UPDATE runtime_skill_versions SET status=$5 WHERE workspace_id=$1 AND project_id=$2 AND id=$3 AND version=$4 AND status IN ('published','deprecated')`, scope.WorkspaceID, scope.ProjectID, id, version, status)
	if e != nil {
		return e
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return tx.Commit(ctx)
}

type skillBody struct {
	ProjectID string `json:"projectId"`
	Skill     Skill  `json:"skill"`
}

func (s *Service) authoringRoutes(router chi.Router) {
	s.skillAuthoringOperationRoutes(router)
	s.authorSkillCatalogRoutes(router)
	router.Post("/skills/validate", func(w http.ResponseWriter, r *http.Request) {
		var in skillBody
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		if _, _, e := s.access(r, in.ProjectID); e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, ValidateMethod(in.Skill, s.Gateway.Capabilities()))
	})
	router.Post("/skills", func(w http.ResponseWriter, r *http.Request) {
		var in skillBody
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		workspace, actor, e := s.access(r, in.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		skill, e := s.Repo.SaveSkill(r.Context(), workspace, in.ProjectID, actor, in.Skill, s.Gateway)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 201, skill)
	})
	router.Post("/skills/{skillID}/status", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ProjectID string `json:"projectId"`
			Version   string `json:"version"`
			Status    string `json:"status"`
		}
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		workspace, actor, e := s.access(r, in.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		if e = s.Repo.UpdateSkillStatus(r.Context(), Scope{WorkspaceID: workspace, ProjectID: in.ProjectID, ActorID: actor}, chi.URLParam(r, "skillID"), in.Version, in.Status); e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{"status": in.Status})
	})
	router.Post("/skills/invoke", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID              string             `json:"id"`
			SessionID       string             `json:"sessionId"`
			MethodSelection *MethodSelection   `json:"methodSelection"`
			ProjectID       string             `json:"projectId"`
			BranchID        string             `json:"branchId,omitempty"`
			TargetObjectID  string             `json:"targetObjectId"`
			Ref             string             `json:"ref"`
			Goal            string             `json:"goal"`
			Bindings        map[string]Binding `json:"bindings"`
			Budget          Budget             `json:"budget"`
		}
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		if _, e := uuid.Parse(in.ID); e != nil {
			writeError(w, &RuntimeError{"METHOD_RUN_ID_REQUIRED", "方法制作必须提供并保留原Run身份"})
			return
		}
		workspace, _, e := s.access(r, in.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		skill, e := s.Repo.Skill(r.Context(), workspace, in.ProjectID, in.Ref)
		if e != nil {
			writeError(w, e)
			return
		}
		if skill.Execution != nil || skill.DomainExecution != nil {
			writeError(w, invocationError("METHOD_INVOCATION_REQUIRED", "这个固定方法需要多阶段制作入口"))
			return
		}
		p := PromptDefinition{ID: skill.ID + ".invocation", Version: 1, Variables: skill.Inputs, Bindings: in.Bindings, Sections: []Section{}}
		preview := p
		preview.Sections = []Section{{ID: "method", Role: "user", Content: skill.Instructions}}
		if _, e = Compile(preview, in.Goal, nil, 24000); e != nil {
			writeError(w, e)
			return
		}
		modality := "text"
		if len(skill.Capabilities) == 1 && skill.Capabilities[0] == "image.generate" {
			modality = "image"
		}
		body := CreateRunRequest{ID: in.ID, SessionID: in.SessionID, MethodSelection: in.MethodSelection, ProjectID: in.ProjectID, BranchID: in.BranchID, TargetObjectID: in.TargetObjectID, Goal: in.Goal, Modality: modality, Mode: "delegate", Budget: in.Budget, Prompt: p, SkillRef: in.Ref}
		clone := r.Clone(r.Context())
		clone.Body = io.NopCloser(bytes.NewReader(marshal(body)))
		s.createRun(w, clone)
	})
	router.Get("/memories/{memoryID}/usage", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		workspace, _, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		rows, e := s.Repo.Pool.Query(r.Context(), `SELECT a.run_id,a.operation_id,a.step FROM runtime_attempts a JOIN runtime_runs r ON r.id=a.run_id WHERE r.workspace_id=$1 AND r.project_id=$2 AND a.render->'memoryIds' ? $3 ORDER BY a.created_at DESC`, workspace, project, chi.URLParam(r, "memoryID"))
		if e != nil {
			writeError(w, e)
			return
		}
		defer rows.Close()
		uses := []map[string]any{}
		for rows.Next() {
			var run, op string
			var step int
			if e = rows.Scan(&run, &op, &step); e != nil {
				writeError(w, e)
				return
			}
			uses = append(uses, map[string]any{"runId": run, "operationId": op, "step": step})
		}
		writeJSON(w, 200, map[string]any{"uses": uses, "deletionScope": "条目及其编译运行副本；已采纳作品和外部已提交请求分别处理"})
	})
}
