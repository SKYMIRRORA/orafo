package harness

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

type SkillAuthoringSourcePin struct {
	Namespace        string `json:"namespace"`
	ProjectID        string `json:"projectId,omitempty"`
	ID               string `json:"id"`
	Version          string `json:"version"`
	Status           string `json:"status"`
	DefinitionSHA256 string `json:"definitionSha256"`
}
type SkillAuthoringSave struct {
	ExpectedAbsent   bool                    `json:"expectedAbsent"`
	Skill            Skill                   `json:"skill"`
	LearningEvidence *MethodLearningEvidence `json:"learningEvidence,omitempty"`
}
type SkillAuthoringStatus struct {
	ID                       string `json:"id"`
	Version                  string `json:"version"`
	ExpectedStatus           string `json:"expectedStatus"`
	ExpectedDefinitionSHA256 string `json:"expectedDefinitionSha256"`
	Status                   string `json:"status"`
}
type SkillAuthoringCopy struct {
	Source         SkillAuthoringSourcePin `json:"source"`
	ID             string                  `json:"id"`
	Version        string                  `json:"version"`
	Status         string                  `json:"status"`
	ExpectedAbsent bool                    `json:"expectedAbsent"`
}
type SkillAuthoringOperation struct {
	SchemaVersion int                   `json:"schemaVersion"`
	OperationID   string                `json:"operationId"`
	WorkspaceID   string                `json:"workspaceId"`
	ProjectID     string                `json:"projectId"`
	ActorID       string                `json:"actorId"`
	Kind          string                `json:"kind"`
	Save          *SkillAuthoringSave   `json:"save,omitempty"`
	Status        *SkillAuthoringStatus `json:"status,omitempty"`
	Copy          *SkillAuthoringCopy   `json:"copy,omitempty"`
	PreviewDigest string                `json:"previewDigest,omitempty"`
}
type SkillAuthoringVersion struct {
	ID               string `json:"id"`
	Version          string `json:"version"`
	Status           string `json:"status"`
	DefinitionSHA256 string `json:"definitionSha256"`
}
type SkillAuthoringPreview struct {
	LearningCheck    *MethodLearningCheck     `json:"learningCheck,omitempty"`
	CanonicalRequest string                   `json:"canonicalRequest"`
	SchemaVersion    int                      `json:"schemaVersion"`
	Operation        SkillAuthoringOperation  `json:"operation"`
	Skill            Skill                    `json:"skill"`
	Validation       *MethodValidation        `json:"validation"`
	Source           *SkillAuthoringSourcePin `json:"source"`
	BeforeStatus     string                   `json:"beforeStatus"`
	Ready            bool                     `json:"ready"`
	Blockers         []string                 `json:"blockers"`
	Digest           string                   `json:"digest"`
}
type SkillAuthoringResult struct {
	OperationID  string                   `json:"operationId"`
	Kind         string                   `json:"kind"`
	Version      SkillAuthoringVersion    `json:"version"`
	BeforeStatus string                   `json:"beforeStatus"`
	Source       *SkillAuthoringSourcePin `json:"source"`
	CreatedAt    time.Time                `json:"createdAt"`
}
type SkillAuthoringReceipt struct {
	SchemaVersion    int                     `json:"schemaVersion"`
	RequestHash      string                  `json:"requestHash"`
	Request          SkillAuthoringOperation `json:"request"`
	Result           SkillAuthoringResult    `json:"result"`
	CanonicalRequest string                  `json:"canonicalRequest"`
}
type SkillAuthoringSourceView struct {
	Pin   SkillAuthoringSourcePin `json:"pin"`
	Skill Skill                   `json:"skill"`
}
type SkillAuthoringReceiptPage struct {
	Items      []SkillAuthoringReceipt `json:"items"`
	NextCursor string                  `json:"nextCursor"`
}

func skillAuthorError(code, message string) error { return &RuntimeError{code, message} }
func validAuthorSkillIdentity(id, version string) bool {
	return id != "" && len(id) <= 300 && len(version) <= 100 && !strings.HasPrefix(id, "orafo.") && !strings.Contains(id, "@") && semver.MatchString(version)
}
func (c SkillAuthoringOperation) Validate(commit bool) error {
	for _, id := range []string{c.OperationID, c.WorkspaceID, c.ProjectID, c.ActorID} {
		if !domain.ValidProjectRecipeID(id) {
			return skillAuthorError("SKILL_AUTHOR_INVALID", "作者操作必须使用完整规范原身份")
		}
	}
	if c.SchemaVersion != 1 || len(marshal(c)) > 256<<10 || commit && !domain.ValidSHA256(c.PreviewDigest) || !commit && c.PreviewDigest != "" {
		return skillAuthorError("SKILL_AUTHOR_INVALID", "作者操作版本、预览摘要或256KiB内容上限无效")
	}
	switch c.Kind {
	case "version.save":
		if c.Save == nil || c.Status != nil || c.Copy != nil || !c.Save.ExpectedAbsent || c.Save.Skill.LearningEvidenceRef != nil || !validAuthorSkillIdentity(c.Save.Skill.ID, c.Save.Skill.Version) || c.Save.Skill.Status != "draft" && c.Save.Skill.Status != "published" {
			return skillAuthorError("SKILL_AUTHOR_INVALID", "新版本须显式ID、版本、保存状态与空槽预期")
		}
	case "version.status":
		if c.Status == nil || c.Save != nil || c.Copy != nil || !validAuthorSkillIdentity(c.Status.ID, c.Status.Version) || !domain.ValidSHA256(c.Status.ExpectedDefinitionSHA256) || !((c.Status.ExpectedStatus == "published" && c.Status.Status == "deprecated") || ((c.Status.ExpectedStatus == "published" || c.Status.ExpectedStatus == "deprecated") && c.Status.Status == "revoked")) {
			return skillAuthorError("SKILL_AUTHOR_INVALID", "状态变更须固定原版本/摘要与合法前向原状态，不复活撤销版本")
		}
	case "version.copy":
		if c.Copy == nil || c.Save != nil || c.Status != nil || !c.Copy.ExpectedAbsent || !validAuthorSkillIdentity(c.Copy.ID, c.Copy.Version) || c.Copy.Status != "draft" && c.Copy.Status != "published" {
			return skillAuthorError("SKILL_AUTHOR_INVALID", "复用须新显式身份、版本、状态与空槽预期")
		}
		s := c.Copy.Source
		if s.ID == "" || len(s.ID) > 300 || len(s.Version) > 100 || strings.Contains(s.ID, "@") || !semver.MatchString(s.Version) || !domain.ValidSHA256(s.DefinitionSHA256) || s.Status != "published" && s.Status != "deprecated" || s.Namespace != "builtin" && s.Namespace != "project" || s.Namespace == "builtin" && (!strings.HasPrefix(s.ID, "orafo.") || s.ProjectID != "") || s.Namespace == "project" && (!domain.ValidProjectRecipeID(s.ProjectID) || strings.HasPrefix(s.ID, "orafo.")) {
			return skillAuthorError("SKILL_AUTHOR_INVALID", "复用必须明确原命名空间、项目、固定版本、状态与真实定义摘要")
		}
	default:
		return skillAuthorError("SKILL_AUTHOR_INVALID", "不支持此作者操作")
	}
	return nil
}
func skillAuthoringSQL(e error) error {
	var p *pgconn.PgError
	if errors.As(e, &p) {
		if p.Code == "55P03" {
			return skillAuthorError("SKILL_AUTHOR_SOURCE_BUSY", "原方法或项目正在变更，本次没有沿旧源继续")
		}
		if p.Code == "23505" {
			return skillAuthorError("SKILL_AUTHOR_VERSION_CONFLICT", "该固定方法身份或版本已存在，原版本保留")
		}
	}
	return e
}
func skillAuthoringAuthorityTx(ctx context.Context, tx pgx.Tx, scope Scope, c SkillAuthoringOperation, write bool) error {
	if c.WorkspaceID != scope.WorkspaceID || c.ProjectID != scope.ProjectID || c.ActorID != scope.ActorID {
		return skillAuthorError("SKILL_AUTHOR_SCOPE_CONFLICT", "原作者操作不属于当前工作室、项目或账号")
	}
	ids := []string{scope.ProjectID}
	if c.Copy != nil && c.Copy.Source.Namespace == "project" && c.Copy.Source.ProjectID != scope.ProjectID {
		ids = append(ids, c.Copy.Source.ProjectID)
	}
	sort.Strings(ids)
	for _, id := range ids {
		var status string
		if e := tx.QueryRow(ctx, `SELECT status FROM projects WHERE id::text=$1 AND workspace_id::text=$2 FOR SHARE NOWAIT`, id, scope.WorkspaceID).Scan(&status); e != nil {
			return skillAuthoringSQL(e)
		}
		if write && status != "active" {
			return skillAuthorError("PROJECT_ARCHIVED", "原方法来源或目标项目已归档，未沿历史来源继续写入")
		}
	}
	var role string
	if e := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id::text=$1 AND user_id::text=$2 AND disabled_at IS NULL FOR SHARE NOWAIT`, scope.WorkspaceID, scope.ActorID).Scan(&role); e != nil {
		return skillAuthoringSQL(e)
	}
	if write && role != "owner" && role != "editor" {
		return skillAuthorError("AUTH_REVOKED", "当前身份不能新增或变更方法版本")
	}
	return nil
}
func authorSkillVersionTx(ctx context.Context, tx pgx.Tx, scope Scope, project, id, version string, lock, exclusive bool) (Skill, error) {
	suffix := ""
	if lock {
		suffix = " FOR SHARE NOWAIT"
		if exclusive {
			suffix = " FOR UPDATE NOWAIT"
		}
	}
	var raw []byte
	var status string
	e := tx.QueryRow(ctx, `SELECT definition,status FROM runtime_skill_versions WHERE workspace_id=$1 AND project_id=$2 AND id=$3 AND version=$4`+suffix, scope.WorkspaceID, project, id, version).Scan(&raw, &status)
	if e != nil {
		return Skill{}, skillAuthoringSQL(e)
	}
	var s Skill
	if e = json.Unmarshal(raw, &s); e != nil {
		return s, e
	}
	if s.ID != id || s.Version != version {
		return s, skillAuthorError("SKILL_AUTHOR_SOURCE_CONFLICT", "原方法身份与定义不一致")
	}
	s.Status = status
	return s, nil
}
func normalizeAuthorSkill(s Skill, g *gateway.Gateway) (Skill, MethodValidation, error) {
	if !validAuthorSkillIdentity(s.ID, s.Version) {
		return s, MethodValidation{}, skillAuthorError("SKILL_AUTHOR_INVALID", "新版本必须显式使用本项目可写方法身份与版本")
	}
	if g == nil {
		return s, MethodValidation{}, skillAuthorError("SKILL_AUTHOR_VALIDATION_UNAVAILABLE", "确定性方法校验服务不可用")
	}
	validation := ValidateMethod(s, g.Capabilities())
	if s.Status == "published" && !validation.Valid {
		return s, validation, skillAuthorError("METHOD_VALIDATION_FAILED", "发布前须通过确定性输入、步骤、交付与样例校验；这不代表商业品质验收")
	}
	s.Verification = "deterministic_validation_only_live_unverified"
	if s.DomainExecution == nil {
		s.RequiredInputs = []string{"goal"}
		for _, v := range s.Inputs {
			if v.Required {
				s.RequiredInputs = append(s.RequiredInputs, v.Name)
			}
		}
	}
	return s, validation, nil
}
func (r *Repository) skillAuthoringPreviewTx(ctx context.Context, tx pgx.Tx, scope Scope, c SkillAuthoringOperation, g *gateway.Gateway, lock bool) (SkillAuthoringPreview, error) {
	out := SkillAuthoringPreview{SchemaVersion: 1, Operation: c, Blockers: []string{}}
	if e := c.Validate(false); e != nil {
		return out, e
	}
	if e := skillAuthoringAuthorityTx(ctx, tx, scope, c, true); e != nil {
		return out, e
	}
	var target Skill
	if c.Status != nil {
		s, e := authorSkillVersionTx(ctx, tx, scope, scope.ProjectID, c.Status.ID, c.Status.Version, lock, true)
		if e != nil {
			return out, e
		}
		if s.Status != c.Status.ExpectedStatus || methodSkillHash(s) != c.Status.ExpectedDefinitionSHA256 {
			return out, skillAuthorError("SKILL_AUTHOR_SOURCE_CONFLICT", "原方法状态或固定定义已变化，未改变状态")
		}
		out.BeforeStatus = s.Status
		s.Status = c.Status.Status
		target = s
	} else {
		if c.Save != nil {
			target = c.Save.Skill
		} else {
			pin := c.Copy.Source
			var source Skill
			var e error
			if pin.Namespace == "builtin" {
				source, e = ResolveSkill(pin.ID + "@" + pin.Version)
			} else {
				source, e = authorSkillVersionTx(ctx, tx, scope, pin.ProjectID, pin.ID, pin.Version, lock, false)
			}
			if e != nil {
				return out, e
			}
			if source.Status != pin.Status || methodSkillHash(source) != pin.DefinitionSHA256 {
				return out, skillAuthorError("SKILL_AUTHOR_SOURCE_CONFLICT", "原复用方法已换状态或定义摘要不匹配")
			}
			if source.DomainExecution != nil || source.Execution != nil || source.LearningEvidenceRef != nil {
				return out, skillAuthorError("SKILL_AUTHOR_NONPORTABLE", "此方法含领域执行或固定对象引用，未验证可移植性，不能丢掉字段伪装复制")
			}
			target = source
			target.ID = c.Copy.ID
			target.Version = c.Copy.Version
			target.Status = c.Copy.Status
			out.Source = &pin
		}
		var foreign, occupied bool
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_skill_versions WHERE id=$1 AND (workspace_id<>$2 OR project_id<>$3)),EXISTS(SELECT 1 FROM runtime_skill_versions WHERE id=$1 AND version=$4)`, target.ID, scope.WorkspaceID, scope.ProjectID, target.Version).Scan(&foreign, &occupied); e != nil {
			return out, e
		}
		if foreign {
			return out, skillAuthorError("SKILL_AUTHOR_ID_CONFLICT", "该方法身份已属于其他来源项目，请明确使用新的项目方法ID")
		}
		if occupied {
			return out, skillAuthorError("SKILL_AUTHOR_VERSION_CONFLICT", "该固定版本已存在；请保留原版并明确新版本号")
		}
		normalized, validation, e := normalizeAuthorSkill(target, g)
		if e != nil {
			return out, e
		}
		target = normalized
		out.Validation = &validation
		if c.Save != nil {
			ref, check, e := PrepareMethodLearningEvidenceTx(ctx, tx, scope, c.OperationID, c.Save.LearningEvidence, target, validation)
			if e != nil {
				return out, e
			}
			target.LearningEvidenceRef = ref
			out.LearningCheck = check
		}
	}
	out.Skill = target
	out.Ready = true
	out.Digest = imageHash(marshal(out))
	commit := c
	commit.PreviewDigest = out.Digest
	out.CanonicalRequest = string(marshal(commit))
	return out, nil
}
func (r *Repository) PreviewSkillAuthoringOperation(ctx context.Context, scope Scope, c SkillAuthoringOperation, g *gateway.Gateway) (SkillAuthoringPreview, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return SkillAuthoringPreview{}, e
	}
	defer tx.Rollback(ctx)
	return r.skillAuthoringPreviewTx(ctx, tx, scope, c, g, false)
}
func skillAuthoringReceiptProof(scope Scope, c SkillAuthoringOperation, hash string, result SkillAuthoringResult) (SkillAuthoringReceipt, error) {
	out := SkillAuthoringReceipt{}
	if c.Validate(true) != nil || c.WorkspaceID != scope.WorkspaceID || c.ProjectID != scope.ProjectID || c.ActorID != scope.ActorID || imageHash(marshal(c)) != hash || result.OperationID != c.OperationID || result.Kind != c.Kind {
		return out, skillAuthorError("SKILL_AUTHOR_RECEIPT_UNAVAILABLE", "原方法作者请求或原scope指纹无法核对，原编号保留")
	}
	id, version, status := "", "", ""
	if c.Save != nil {
		id, version, status = c.Save.Skill.ID, c.Save.Skill.Version, c.Save.Skill.Status
		saved := c.Save.Skill
		saved.Verification = "deterministic_validation_only_live_unverified"
		if saved.DomainExecution == nil {
			saved.RequiredInputs = []string{"goal"}
			for _, v := range saved.Inputs {
				if v.Required {
					saved.RequiredInputs = append(saved.RequiredInputs, v.Name)
				}
			}
		}
		ref, e := MethodLearningEvidenceReference(c.OperationID, c.Save.LearningEvidence)
		if e != nil {
			return out, e
		}
		saved.LearningEvidenceRef = ref
		if methodSkillHash(saved) != result.Version.DefinitionSHA256 {
			return out, skillAuthorError("SKILL_AUTHOR_RECEIPT_UNAVAILABLE", "原新版本请求与实际定义摘要不一致")
		}
	}
	if c.Copy != nil {
		id, version, status = c.Copy.ID, c.Copy.Version, c.Copy.Status
		if result.Source == nil || *result.Source != c.Copy.Source {
			return out, skillAuthorError("SKILL_AUTHOR_RECEIPT_UNAVAILABLE", "原复用来源证明无法核对")
		}
	}
	if c.Status != nil {
		id, version, status = c.Status.ID, c.Status.Version, c.Status.Status
		if result.BeforeStatus != c.Status.ExpectedStatus || result.Version.DefinitionSHA256 != c.Status.ExpectedDefinitionSHA256 {
			return out, skillAuthorError("SKILL_AUTHOR_RECEIPT_UNAVAILABLE", "原状态变更证明无法核对")
		}
	}
	if result.Version.ID != id || result.Version.Version != version || result.Version.Status != status || !domain.ValidSHA256(result.Version.DefinitionSHA256) || result.CreatedAt.IsZero() {
		return out, skillAuthorError("SKILL_AUTHOR_RECEIPT_UNAVAILABLE", "原固定版本结果无法核对")
	}
	return SkillAuthoringReceipt{SchemaVersion: 1, RequestHash: hash, Request: c, Result: result, CanonicalRequest: string(marshal(c))}, nil
}

func (r *Repository) SkillAuthoringSource(ctx context.Context, scope Scope, namespace, project, id, version string) (SkillAuthoringSourceView, error) {
	out := SkillAuthoringSourceView{}
	if id == "" || len(id) > 300 || len(version) > 100 || !semver.MatchString(version) || namespace != "builtin" && namespace != "project" || namespace == "builtin" && (!strings.HasPrefix(id, "orafo.") || project != "") || namespace == "project" && (!domain.ValidProjectRecipeID(project) || strings.HasPrefix(id, "orafo.")) {
		return out, skillAuthorError("SKILL_AUTHOR_INVALID", "请明确原方法命名空间、来源项目、ID与版本")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	c := SkillAuthoringOperation{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, ActorID: scope.ActorID, Copy: &SkillAuthoringCopy{Source: SkillAuthoringSourcePin{Namespace: namespace, ProjectID: project}}}
	if e = skillAuthoringAuthorityTx(ctx, tx, scope, c, false); e != nil {
		return out, e
	}
	var skill Skill
	if namespace == "builtin" {
		skill, e = ResolveSkill(id + "@" + version)
	} else {
		skill, e = authorSkillVersionTx(ctx, tx, scope, project, id, version, false, false)
	}
	if e != nil {
		return out, e
	}
	out.Skill = skill
	out.Pin = SkillAuthoringSourcePin{Namespace: namespace, ProjectID: project, ID: skill.ID, Version: skill.Version, Status: skill.Status, DefinitionSHA256: methodSkillHash(skill)}
	return out, nil
}
func skillAuthoringVerifiedReceiptTx(ctx context.Context, tx pgx.Tx, scope Scope, c SkillAuthoringOperation, hash string, result SkillAuthoringResult) (SkillAuthoringReceipt, error) {
	value, e := skillAuthoringReceiptProof(scope, c, hash, result)
	if e != nil {
		return value, e
	}
	target, e := authorSkillVersionTx(ctx, tx, scope, scope.ProjectID, result.Version.ID, result.Version.Version, false, false)
	if e != nil {
		return SkillAuthoringReceipt{}, skillAuthorError("SKILL_AUTHOR_RECEIPT_UNAVAILABLE", "原目标固定方法定义不可核对，原操作记录保留")
	}
	if methodSkillHash(target) != result.Version.DefinitionSHA256 {
		return SkillAuthoringReceipt{}, skillAuthorError("SKILL_AUTHOR_RECEIPT_UNAVAILABLE", "原目标定义与原结果摘要不一致")
	}
	return value, nil
}
func (r *Repository) ExecuteSkillAuthoringOperation(ctx context.Context, scope Scope, c SkillAuthoringOperation, g *gateway.Gateway) (SkillAuthoringReceipt, error) {
	if e := c.Validate(true); e != nil {
		return SkillAuthoringReceipt{}, e
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return SkillAuthoringReceipt{}, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "skill-authoring-operation:"+c.OperationID); e != nil {
		return SkillAuthoringReceipt{}, e
	}
	hash := imageHash(marshal(c))
	var request, result []byte
	var ws, project, actor, oldHash string
	e = tx.QueryRow(ctx, `SELECT workspace_id::text,project_id::text,actor_id::text,request_hash,request,result FROM runtime_skill_authoring_operations WHERE id=$1`, c.OperationID).Scan(&ws, &project, &actor, &oldHash, &request, &result)
	if e == nil {
		if ws != scope.WorkspaceID || project != scope.ProjectID || actor != scope.ActorID || oldHash != hash {
			return SkillAuthoringReceipt{}, skillAuthorError("SKILL_AUTHOR_ID_CONFLICT", "原操作身份不能换成另一作者、项目或请求")
		}
		history := c
		history.Copy = nil
		if e = skillAuthoringAuthorityTx(ctx, tx, scope, history, false); e != nil {
			return SkillAuthoringReceipt{}, e
		}
		var original SkillAuthoringOperation
		var stored SkillAuthoringResult
		if domain.StrictFilmJSON(request, &original, nil) != nil || json.Unmarshal(result, &stored) != nil {
			return SkillAuthoringReceipt{}, skillAuthorError("SKILL_AUTHOR_RECEIPT_UNAVAILABLE", "原方法作者请求不可读")
		}
		return skillAuthoringVerifiedReceiptTx(ctx, tx, scope, original, oldHash, stored)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return SkillAuthoringReceipt{}, e
	}
	targetID := ""
	if c.Save != nil {
		targetID = c.Save.Skill.ID
	}
	if c.Copy != nil {
		targetID = c.Copy.ID
	}
	if c.Status != nil {
		targetID = c.Status.ID
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "skill-authoring-id:"+targetID); e != nil {
		return SkillAuthoringReceipt{}, e
	}
	rawPreview := c
	rawPreview.PreviewDigest = ""
	preview, e := r.skillAuthoringPreviewTx(ctx, tx, scope, rawPreview, g, true)
	if e != nil {
		return SkillAuthoringReceipt{}, e
	}
	if preview.Digest != c.PreviewDigest {
		return SkillAuthoringReceipt{}, skillAuthorError("SKILL_AUTHOR_PREVIEW_CONFLICT", "原方法、来源、依赖或权限已变化，请保留原输入重新核对")
	}
	target := preview.Skill
	if c.Status == nil {
		if _, e = tx.Exec(ctx, `INSERT INTO runtime_skill_versions(id,version,workspace_id,project_id,actor_id,status,definition,validation) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, target.ID, target.Version, scope.WorkspaceID, scope.ProjectID, scope.ActorID, target.Status, marshal(target), marshal(preview.Validation)); e != nil {
			return SkillAuthoringReceipt{}, skillAuthoringSQL(e)
		}
	} else {
		changed, e := tx.Exec(ctx, `UPDATE runtime_skill_versions SET status=$5 WHERE id=$1 AND version=$2 AND workspace_id=$3 AND project_id=$4 AND status=$6`, target.ID, target.Version, scope.WorkspaceID, scope.ProjectID, target.Status, c.Status.ExpectedStatus)
		if e != nil {
			return SkillAuthoringReceipt{}, e
		}
		if changed.RowsAffected() != 1 {
			return SkillAuthoringReceipt{}, skillAuthorError("SKILL_AUTHOR_SOURCE_CONFLICT", "原方法状态已变化，未写入")
		}
	}
	saved := SkillAuthoringResult{OperationID: c.OperationID, Kind: c.Kind, Version: SkillAuthoringVersion{target.ID, target.Version, target.Status, methodSkillHash(target)}, BeforeStatus: preview.BeforeStatus, Source: preview.Source, CreatedAt: time.Now().UTC()}
	receipt, e := skillAuthoringVerifiedReceiptTx(ctx, tx, scope, c, hash, saved)
	if e != nil {
		return receipt, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO runtime_skill_authoring_operations(id,workspace_id,project_id,actor_id,kind,request_hash,request,result) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, c.OperationID, scope.WorkspaceID, scope.ProjectID, scope.ActorID, c.Kind, hash, marshal(c), marshal(saved)); e != nil {
		return SkillAuthoringReceipt{}, e
	}
	return receipt, tx.Commit(ctx)
}

func (r *Repository) SkillAuthoringOperationPage(ctx context.Context, scope Scope, cursor string) (SkillAuthoringReceiptPage, error) {
	out := SkillAuthoringReceiptPage{Items: []SkillAuthoringReceipt{}}
	if cursor != "" && !domain.ValidProjectRecipeID(cursor) {
		return out, skillAuthorError("SKILL_AUTHOR_INVALID", "作者回执分页位置无效")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	history := SkillAuthoringOperation{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, ActorID: scope.ActorID}
	if e = skillAuthoringAuthorityTx(ctx, tx, scope, history, false); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT id::text,request_hash,request,result FROM runtime_skill_authoring_operations WHERE workspace_id::text=$1 AND project_id::text=$2 AND actor_id::text=$3 AND ($4='' OR id>NULLIF($4,'')::uuid) ORDER BY id LIMIT 51`, scope.WorkspaceID, scope.ProjectID, scope.ActorID, cursor)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var id, hash string
		var raw, result []byte
		if e = rows.Scan(&id, &hash, &raw, &result); e != nil {
			return out, e
		}
		var c SkillAuthoringOperation
		var r SkillAuthoringResult
		if domain.StrictFilmJSON(raw, &c, nil) != nil || json.Unmarshal(result, &r) != nil || id != c.OperationID {
			return out, skillAuthorError("SKILL_AUTHOR_RECEIPT_UNAVAILABLE", "原作者回执不可核对")
		}
		v, e := skillAuthoringReceiptProof(scope, c, hash, r)
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	rows.Close()
	for i, v := range out.Items {
		checked, e := skillAuthoringVerifiedReceiptTx(ctx, tx, scope, v.Request, v.RequestHash, v.Result)
		if e != nil {
			return out, e
		}
		out.Items[i] = checked
	}
	if len(out.Items) > 50 {
		out.Items = out.Items[:50]
		out.NextCursor = out.Items[49].Request.OperationID
	}
	return out, nil
}
func (r *Repository) SkillAuthoringOperationReceipt(ctx context.Context, scope Scope, id string) (SkillAuthoringReceipt, error) {
	if !domain.ValidProjectRecipeID(id) {
		return SkillAuthoringReceipt{}, skillAuthorError("SKILL_AUTHOR_INVALID", "请查询规范原操作ID")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return SkillAuthoringReceipt{}, e
	}
	defer tx.Rollback(ctx)
	history := SkillAuthoringOperation{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, ActorID: scope.ActorID}
	if e = skillAuthoringAuthorityTx(ctx, tx, scope, history, false); e != nil {
		return SkillAuthoringReceipt{}, e
	}
	var raw, result []byte
	var hash string
	if e = tx.QueryRow(ctx, `SELECT request_hash,request,result FROM runtime_skill_authoring_operations WHERE id=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND actor_id::text=$4`, id, scope.WorkspaceID, scope.ProjectID, scope.ActorID).Scan(&hash, &raw, &result); e != nil {
		return SkillAuthoringReceipt{}, e
	}
	var c SkillAuthoringOperation
	var out SkillAuthoringResult
	if domain.StrictFilmJSON(raw, &c, nil) != nil || json.Unmarshal(result, &out) != nil || c.OperationID != id {
		return SkillAuthoringReceipt{}, skillAuthorError("SKILL_AUTHOR_RECEIPT_UNAVAILABLE", "原方法作者回执无法核对")
	}
	return skillAuthoringVerifiedReceiptTx(ctx, tx, scope, c, hash, out)
}
