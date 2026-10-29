package harness

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
)

const methodInstallColumns = `id,workspace_id,project_id,source_namespace,skill_id,selected_version,status,revision,dependency_lock_id,created_by,updated_by,created_at,updated_at`

func scanMethodInstall(row rowScanner) (SkillInstall, error) {
	var s SkillInstall
	e := row.Scan(&s.ID, &s.WorkspaceID, &s.ProjectID, &s.SourceNamespace, &s.SkillID, &s.SelectedVersion, &s.Status, &s.Revision, &s.DependencyLockID, &s.CreatedBy, &s.UpdatedBy, &s.CreatedAt, &s.UpdatedAt)
	return s, e
}
func methodNamespace(id string) string {
	if strings.HasPrefix(id, "orafo.") {
		return "builtin"
	}
	return "project"
}
func methodRef(s Skill) string       { return s.ID + "@" + s.Version }
func methodSkillHash(s Skill) string { s.Status = ""; return imageHash(marshal(s)) }
func methodAction(kind string) bool {
	switch kind {
	case "install.add", "install.enable", "install.disable", "install.remove", "install.select_version":
		return true
	}
	return false
}

func methodSkillTx(ctx context.Context, tx pgx.Tx, scope Scope, ref string, lock bool) (Skill, error) {
	if s, e := ResolveSkill(ref); e == nil {
		if e = CheckMethodLearningUseTx(ctx, tx, scope, s, s.LearningEvidenceRef); e != nil {
			return Skill{}, e
		}
		return s, nil
	}
	pieces := strings.Split(ref, "@")
	if len(pieces) != 2 || pieces[0] == "" || !semver.MatchString(pieces[1]) {
		return Skill{}, &RuntimeError{"METHOD_VERSION_REQUIRED", "请选择明确的已发布方法版本"}
	}
	query := `SELECT definition,status FROM runtime_skill_versions WHERE workspace_id=$1 AND project_id=$2 AND id=$3 AND version=$4`
	if lock {
		query += " FOR SHARE"
	}
	var raw []byte
	var status string
	e := tx.QueryRow(ctx, query, scope.WorkspaceID, scope.ProjectID, pieces[0], pieces[1]).Scan(&raw, &status)
	if errors.Is(e, pgx.ErrNoRows) {
		return Skill{}, &RuntimeError{"METHOD_VERSION_MISSING", "原方法版本不可访问，请保留原身份并核对来源"}
	}
	if e != nil {
		return Skill{}, e
	}
	var s Skill
	if e = json.Unmarshal(raw, &s); e != nil {
		return s, e
	}
	if s.ID != pieces[0] || s.Version != pieces[1] {
		return s, &RuntimeError{"METHOD_SOURCE_CONFLICT", "方法版本记录与内容不一致"}
	}
	s.Status = status
	if status != "published" && status != "deprecated" {
		return s, &RuntimeError{"METHOD_VERSION_REVOKED", "方法版本为草稿或已撤销，不能启用或派发"}
	}
	if e = CheckMethodLearningUseTx(ctx, tx, scope, s, s.LearningEvidenceRef); e != nil {
		return Skill{}, e
	}
	return s, nil
}
func methodDependencies(s Skill, g *gateway.Gateway) (MethodDependencyLock, []string) {
	lock := MethodDependencyLock{Schema: 1, SkillRef: methodRef(s), SkillHash: methodSkillHash(s), Skill: s, Dependencies: []MethodDependency{}}
	problems := []string{}
	validation := ValidateMethod(s, g.Capabilities())
	for _, c := range validation.Checks {
		if !c.Passed {
			problems = append(problems, c.Message)
		}
	}
	if s.Execution != nil {
		for _, stage := range s.Execution.Stages {
			if stage.Size != "" {
				if e := g.Validate(gateway.Request{Modality: "image", Count: 1, Size: stage.Size, MaxOutputTokens: stage.Budget.MaxOutputTokens}); e != nil {
					problems = append(problems, "阶段「"+stage.Title+"」声明的图像尺寸尚未获当前服务支持："+e.Error())
				}
			}
		}
	}
	for _, id := range s.Capabilities {
		label := map[string]string{"text.generate": "文字生成", "image.generate": "图片生成"}[id]
		if label == "" {
			label = "未支持的制作能力"
		}
		cap, configuration, e := g.MethodConfiguration(id)
		if s.DomainExecution != nil {
			cap, configuration, e = g.DomainMethodConfiguration(id)
			label = map[string]string{"text.generate": "文字生成", "image.generate": "图片生成", "image.reference": "固定人物图像引用", "video.first_frame": "固定首帧视频", "audio.tts": "逐句声音", "audio.asr": "原声音转录"}[id]
		}
		d := MethodDependency{Kind: "capability", ID: id, Label: label, Available: e == nil, Model: cap.Model, ConfigurationID: configuration, Capability: &cap}
		if e != nil {
			d.Reason = label + "服务尚未完整配置；需核对实际接口、模型及凭据。"
			problems = append(problems, d.Reason)
		}
		lock.Dependencies = append(lock.Dependencies, d)
	}
	for _, name := range s.Tools {
		found := false
		for _, tool := range ToolDefinitions() {
			if tool.Name == name {
				found = true
			}
		}
		label := map[string]string{"memory.search": "读取本项目已确认记忆", "skill.load": "读取本项目已启用的固定方法"}[name]
		if label == "" {
			label = name
		}
		d := MethodDependency{Kind: "tool", ID: name, Label: label, Available: found}
		if !found {
			d.Reason = "此读取工具尚未登记：" + name
			problems = append(problems, d.Reason)
		}
		lock.Dependencies = append(lock.Dependencies, d)
	}
	for _, v := range s.Inputs {
		if strings.HasSuffix(v.Type, "-ref") || v.Type == "time-range" {
			problems = append(problems, "方法输入「"+v.Name+"」需要尚未接入此执行器的来源解析，不能将引用当作文字派发。")
		}
	}
	lock.Digest = imageHash(marshal(struct {
		Schema       int
		Ref, Source  string
		Dependencies []MethodDependency
	}{1, lock.SkillRef, lock.SkillHash, lock.Dependencies}))
	return lock, problems
}
func methodDifferences(before, after Skill, oldDeps, newDeps []MethodDependency) []MethodDifference {
	result := []MethodDifference{}
	previous := map[string]Variable{}
	for _, v := range before.Inputs {
		previous[v.Name] = v
	}
	for _, v := range after.Inputs {
		old, ok := previous[v.Name]
		if !ok {
			result = append(result, MethodDifference{Kind: "input.added", Name: v.Name, After: v})
		} else if string(marshal(old)) != string(marshal(v)) {
			result = append(result, MethodDifference{Kind: "input.changed", Name: v.Name, Before: old, After: v})
		}
		delete(previous, v.Name)
	}
	for _, v := range before.Inputs {
		if _, ok := previous[v.Name]; ok {
			result = append(result, MethodDifference{Kind: "input.removed", Name: v.Name, Before: v})
		}
	}
	if string(marshal(before.Outputs)) != string(marshal(after.Outputs)) {
		result = append(result, MethodDifference{Kind: "outputs.changed", Name: "交付类型", Before: before.Outputs, After: after.Outputs})
	}
	if string(marshal(before.Tools)) != string(marshal(after.Tools)) {
		result = append(result, MethodDifference{Kind: "permissions.changed", Name: "项目范围读取需求", Before: before.Tools, After: after.Tools})
	}
	if before.Instructions != after.Instructions {
		result = append(result, MethodDifference{Kind: "instructions.changed", Name: "实际方法说明", Before: before.Instructions, After: after.Instructions})
	}
	if string(marshal(before.Checks)) != string(marshal(after.Checks)) {
		result = append(result, MethodDifference{Kind: "checks.changed", Name: "交付检查", Before: before.Checks, After: after.Checks})
	}
	result = append(result, methodExecutionDifferences(before.Execution, after.Execution)...)
	if string(marshal(before.DomainExecution)) != string(marshal(after.DomainExecution)) {
		result = append(result, MethodDifference{Kind: "domainExecution.changed", Name: "领域执行合同", Before: before.DomainExecution, After: after.DomainExecution})
	}
	if string(marshal(oldDeps)) != string(marshal(newDeps)) {
		result = append(result, MethodDifference{Kind: "dependencies.changed", Name: "实际服务与依赖", Before: oldDeps, After: newDeps})
	}
	return result
}
func methodLockTx(ctx context.Context, tx pgx.Tx, scope Scope, id string) (MethodDependencyLock, error) {
	var raw []byte
	var digest string
	var lock MethodDependencyLock
	e := tx.QueryRow(ctx, `SELECT payload,digest FROM runtime_method_dependency_locks WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, id, scope.WorkspaceID, scope.ProjectID).Scan(&raw, &digest)
	if e != nil {
		return lock, e
	}
	if e = json.Unmarshal(raw, &lock); e != nil {
		return lock, e
	}
	if lock.ID != id || lock.Digest != digest || methodSkillHash(lock.Skill) != lock.SkillHash {
		return lock, &RuntimeError{"METHOD_LOCK_INVALID", "固定方法依赖记录未通过完整性核对"}
	}
	actual := imageHash(marshal(struct {
		Schema       int
		Ref, Source  string
		Dependencies []MethodDependency
	}{1, lock.SkillRef, lock.SkillHash, lock.Dependencies}))
	if actual != digest {
		return lock, &RuntimeError{"METHOD_LOCK_INVALID", "固定方法依赖记录未通过完整性核对"}
	}
	return lock, nil
}
func (r *Repository) MethodInstallPreview(ctx context.Context, scope Scope, kind, id, ref string, g *gateway.Gateway) (MethodInstallPreview, error) {
	// No writes; rollback also releases the learned source dependency locks.
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return MethodInstallPreview{}, e
	}
	defer tx.Rollback(ctx)
	return r.methodInstallPreviewTx(ctx, tx, scope, kind, id, ref, g, false)
}
func (r *Repository) methodInstallPreviewTx(ctx context.Context, tx pgx.Tx, scope Scope, kind, id, ref string, g *gateway.Gateway, lockRows bool) (MethodInstallPreview, error) {
	p := MethodInstallPreview{InstallID: id, Schema: 1, ProjectID: scope.ProjectID, ActorID: scope.ActorID, Kind: kind, TargetRef: ref, Dependencies: []MethodDependency{}, Differences: []MethodDifference{}, Blockers: []string{}, Warnings: []string{}}
	if !methodAction(kind) {
		return p, &RuntimeError{"METHOD_ACTION_INVALID", "方法操作类型不受支持"}
	}
	var projectStatus, role string
	e := tx.QueryRow(ctx, `SELECT p.status,m.role FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id WHERE p.id::text=$1 AND p.workspace_id::text=$2 AND m.user_id::text=$3 AND m.disabled_at IS NULL`, scope.ProjectID, scope.WorkspaceID, scope.ActorID).Scan(&projectStatus, &role)
	if e != nil {
		return p, e
	}
	p.Writable = projectStatus == "active" && (role == "owner" || role == "editor")
	if !p.Writable {
		if projectStatus != "active" {
			p.Blockers = append(p.Blockers, "项目已归档，恢复项目后才能更改方法。")
		} else {
			p.Blockers = append(p.Blockers, "当前为只读权限，可查看版本与历史回执。")
		}
	}
	query := `SELECT ` + methodInstallColumns + ` FROM runtime_skill_installs WHERE id=$1 AND workspace_id=$2 AND project_id=$3`
	if lockRows {
		query += " FOR UPDATE"
	}
	install, e := scanMethodInstall(tx.QueryRow(ctx, query, id, scope.WorkspaceID, scope.ProjectID))
	if e == nil {
		p.Install = &install
		p.ExpectedRevision = install.Revision
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return p, e
	} else if kind != "install.add" {
		return p, pgx.ErrNoRows
	}
	if kind == "install.add" && p.Install != nil && install.Status != "removed" {
		return p, &RuntimeError{"METHOD_INSTALL_CONFLICT", "此方法已添加到项目，请读取原安装记录"}
	}
	if kind != "install.add" && install.Status == "removed" {
		p.Blockers = append(p.Blockers, "方法已从项目移除，需明确重新添加。")
	}
	if kind == "install.disable" || kind == "install.remove" {
		p.TargetRef = install.SkillID + "@" + install.SelectedVersion
		if kind == "install.disable" && install.Status != "enabled" {
			p.Blockers = append(p.Blockers, "此方法当前未启用。")
		}
	} else {
		if ref == "" && p.Install != nil {
			ref = install.SkillID + "@" + install.SelectedVersion
			p.TargetRef = ref
		}
		target, e := methodSkillTx(ctx, tx, scope, ref, lockRows)
		if e != nil {
			return p, e
		}
		p.Target = &target
		if p.Install != nil && target.ID != install.SkillID {
			return p, &RuntimeError{"METHOD_SOURCE_CONFLICT", "不能用另一个方法替换原安装身份"}
		}
		if kind == "install.enable" && target.Version != install.SelectedVersion {
			return p, &RuntimeError{"METHOD_VERSION_CONFLICT", "启用必须核对项目当前固定版本"}
		}
		if kind == "install.enable" && install.Status == "enabled" {
			p.Blockers = append(p.Blockers, "此方法已启用；更改依赖请重新核对固定版本。")
		}
		lock, missing := methodDependencies(target, g)
		p.Lock = &lock
		p.Dependencies = lock.Dependencies
		if target.Status == "deprecated" {
			p.Warnings = append(p.Warnings, "目标版本已被作者标记为弃用；固定版本与原历史仍保留。")
		}
		if kind == "install.add" {
			p.Warnings = append(p.Warnings, missing...)
		} else {
			p.Blockers = append(p.Blockers, missing...)
		}
		if p.Install != nil {
			var old MethodDependencyLock
			if install.DependencyLockID != "" {
				old, e = methodLockTx(ctx, tx, scope, install.DependencyLockID)
				if e != nil {
					return p, e
				}
			} else {
				old.Skill, e = methodSkillTx(ctx, tx, scope, install.SkillID+"@"+install.SelectedVersion, false)
				if e != nil {
					p.Warnings = append(p.Warnings, "原选择的版本已不可用，请核对新来源。")
				}
			}
			p.Differences = methodDifferences(old.Skill, target, old.Dependencies, lock.Dependencies)
		}
	}
	p.Ready = p.Writable && len(p.Blockers) == 0
	p.Digest = imageHash(marshal(p))
	return p, nil
}
func (r *Repository) MethodInstallReceipt(ctx context.Context, scope Scope, id string) (MethodInstallReceipt, error) {
	var raw, request []byte
	var out MethodInstallReceipt
	var hash string
	e := r.Pool.QueryRow(ctx, `SELECT c.result,c.payload_hash,c.request FROM runtime_method_commands c JOIN projects p ON p.id::text=c.project_id AND p.workspace_id::text=c.workspace_id JOIN memberships m ON m.workspace_id=p.workspace_id AND m.user_id::text=c.actor_id AND m.disabled_at IS NULL WHERE c.id=$1 AND c.workspace_id=$2 AND c.project_id=$3 AND c.actor_id=$4`, id, scope.WorkspaceID, scope.ProjectID, scope.ActorID).Scan(&raw, &hash, &request)
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	e = attachMethodInstallRequestProof(scope, request, hash, &out)
	return out, e
}
func (r *Repository) ExecuteMethodInstall(ctx context.Context, scope Scope, c MethodInstallCommand, g *gateway.Gateway) (MethodInstallReceipt, error) {
	out := MethodInstallReceipt{}
	if !methodAction(c.Kind) || c.ProjectID != scope.ProjectID || c.ExpectedRevision < 0 {
		return out, &RuntimeError{"METHOD_COMMAND_INVALID", "方法操作缺少合法项目范围、动作或修订号"}
	}
	if _, e := uuid.Parse(c.ID); e != nil {
		return out, &RuntimeError{"METHOD_COMMAND_ID_REQUIRED", "方法变更必须保留调用方的原命令身份"}
	}
	if _, e := uuid.Parse(c.InstallID); e != nil {
		return out, &RuntimeError{"METHOD_INSTALL_ID_REQUIRED", "方法安装身份必须明确且稳定"}
	}
	hash := imageHash(marshal(c))
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	// Command identity precedes project/actor/install/source row locks. Only this
	// short transaction holds the advisory key; no network work happens here.
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "method-command:"+c.ID); e != nil {
		return out, e
	}
	var raw, request []byte
	var actor, ws, project, oldHash string
	e = tx.QueryRow(ctx, `SELECT workspace_id,project_id,actor_id,payload_hash,result,request FROM runtime_method_commands WHERE id=$1`, c.ID).Scan(&ws, &project, &actor, &oldHash, &raw, &request)
	if e == nil {
		if ws != scope.WorkspaceID || project != scope.ProjectID || actor != scope.ActorID || oldHash != hash {
			return out, &RuntimeError{"METHOD_COMMAND_CONFLICT", "原命令身份不能改成其他操作"}
		}
		var readable bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id WHERE p.id::text=$1 AND p.workspace_id::text=$2 AND m.user_id::text=$3 AND m.disabled_at IS NULL)`, scope.ProjectID, scope.WorkspaceID, scope.ActorID).Scan(&readable); e != nil {
			return out, e
		}
		if !readable {
			return out, &RuntimeError{"METHOD_ACCESS_DENIED", "当前无权读取原方法操作；原编号保留"}
		}
		if e = json.Unmarshal(raw, &out); e != nil {
			return out, e
		}
		e = attachMethodInstallRequestProof(scope, request, oldHash, &out)
		return out, e
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	p, e := r.methodInstallPreviewTx(ctx, tx, scope, c.Kind, c.InstallID, c.TargetRef, g, true)
	if e != nil {
		return out, e
	}
	if p.ExpectedRevision != c.ExpectedRevision {
		return out, &RuntimeError{"METHOD_REVISION_CONFLICT", "项目方法已被其他操作修改；原选择保留，请重新读取并核对"}
	}
	if c.PreviewDigest == "" || p.Digest != c.PreviewDigest {
		return out, &RuntimeError{"METHOD_PREVIEW_CONFLICT", "方法版本、权限或实际依赖已变化，请重新核对原选择"}
	}
	if !p.Ready {
		return out, &RuntimeError{"METHOD_DEPENDENCY_BLOCKED", strings.Join(p.Blockers, "；")}
	}
	var current SkillInstall
	if p.Install != nil {
		current = *p.Install
	} else {
		current = SkillInstall{ID: c.InstallID, WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, SourceNamespace: methodNamespace(p.Target.ID), SkillID: p.Target.ID, SelectedVersion: p.Target.Version, Status: "disabled", CreatedBy: scope.ActorID}
	}
	switch c.Kind {
	case "install.add":
		current.SelectedVersion = p.Target.Version
		current.Status = "disabled"
		current.DependencyLockID = ""
	case "install.enable":
		current.Status = "enabled"
	case "install.disable":
		current.Status = "disabled"
	case "install.remove":
		current.Status = "removed"
	case "install.select_version":
		current.SelectedVersion = p.Target.Version
	}
	current.Revision = c.ExpectedRevision + 1
	current.UpdatedBy = scope.ActorID
	if p.Install == nil {
		var duplicate bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_skill_installs WHERE workspace_id=$1 AND project_id=$2 AND source_namespace=$3 AND skill_id=$4)`, scope.WorkspaceID, scope.ProjectID, current.SourceNamespace, current.SkillID).Scan(&duplicate); e != nil {
			return out, e
		}
		if duplicate {
			return out, &RuntimeError{"METHOD_INSTALL_CONFLICT", "此方法已有项目安装身份，请读取原记录后继续"}
		}
		// Serialize add by the unique source, including competing new install IDs.
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "method-source:"+scope.WorkspaceID+":"+scope.ProjectID+":"+current.SourceNamespace+":"+current.SkillID); e != nil {
			return out, e
		}
		inserted, insertErr := tx.Exec(ctx, `INSERT INTO runtime_skill_installs(id,workspace_id,project_id,source_namespace,skill_id,selected_version,status,revision,created_by,updated_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$9) ON CONFLICT DO NOTHING`, current.ID, scope.WorkspaceID, scope.ProjectID, current.SourceNamespace, current.SkillID, current.SelectedVersion, current.Status, current.Revision, scope.ActorID)
		if insertErr != nil {
			return out, insertErr
		}
		if inserted.RowsAffected() != 1 {
			return out, &RuntimeError{"METHOD_INSTALL_CONFLICT", "此安装身份已由另一项操作建立；请读取原记录后继续"}
		}
		var found string
		if e = tx.QueryRow(ctx, `SELECT id FROM runtime_skill_installs WHERE workspace_id=$1 AND project_id=$2 AND source_namespace=$3 AND skill_id=$4`, scope.WorkspaceID, scope.ProjectID, current.SourceNamespace, current.SkillID).Scan(&found); e != nil {
			return out, e
		}
		if found != current.ID {
			return out, &RuntimeError{"METHOD_INSTALL_CONFLICT", "此方法已由另一项操作添加；请保留输入并读取原安装身份"}
		}
	}
	if c.Kind == "install.enable" || c.Kind == "install.select_version" {
		lock := *p.Lock
		lock.ID = uuid.NewString()
		lock.InstallID = current.ID
		lock.CreatedAt = time.Now().UTC()
		current.DependencyLockID = lock.ID
		if _, e = tx.Exec(ctx, `INSERT INTO runtime_method_dependency_locks(id,install_id,workspace_id,project_id,digest,payload) VALUES($1,$2,$3,$4,$5,$6)`, lock.ID, current.ID, scope.WorkspaceID, scope.ProjectID, lock.Digest, marshal(lock)); e != nil {
			return out, e
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE runtime_skill_installs SET selected_version=$2,status=$3,revision=$4,dependency_lock_id=$5,updated_by=$6,updated_at=now() WHERE id=$1`, current.ID, current.SelectedVersion, current.Status, current.Revision, current.DependencyLockID, scope.ActorID); e != nil {
		return out, e
	}
	out = MethodInstallReceipt{ID: c.ID, ActorID: scope.ActorID, ProjectID: scope.ProjectID, Kind: c.Kind, InstallID: current.ID, Revision: current.Revision, Status: current.Status, SelectedVersion: current.SelectedVersion, DependencyLockID: current.DependencyLockID, PayloadHash: hash, CreatedAt: time.Now().UTC()}
	if _, e = tx.Exec(ctx, `INSERT INTO runtime_method_commands(id,workspace_id,project_id,actor_id,install_id,kind,payload_hash,result,request) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, c.ID, scope.WorkspaceID, scope.ProjectID, scope.ActorID, current.ID, c.Kind, hash, marshal(out), marshal(c)); e != nil {
		return out, e
	}
	if e = attachMethodInstallRequestProof(scope, marshal(c), hash, &out); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (r *Repository) MethodInstallPage(ctx context.Context, scope Scope, g *gateway.Gateway, after, skillID string) ([]MethodInstallView, string, error) {
	rows, e := r.Pool.Query(ctx, `SELECT `+methodInstallColumns+` FROM runtime_skill_installs WHERE workspace_id=$1 AND project_id=$2 AND ($3='' OR id>$3) AND ($4='' OR skill_id=$4) ORDER BY id LIMIT 51`, scope.WorkspaceID, scope.ProjectID, after, skillID)
	if e != nil {
		return nil, "", e
	}
	installs := []SkillInstall{}
	for rows.Next() {
		v, e := scanMethodInstall(rows)
		if e != nil {
			rows.Close()
			return nil, "", e
		}
		installs = append(installs, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, "", e
	}
	next := ""
	if len(installs) > 50 {
		installs = installs[:50]
		next = installs[49].ID
	}
	result := []MethodInstallView{}
	var writable bool
	if e = r.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id WHERE p.id::text=$1 AND p.workspace_id::text=$2 AND p.status='active' AND m.user_id::text=$3 AND m.disabled_at IS NULL AND m.role IN ('owner','editor'))`, scope.ProjectID, scope.WorkspaceID, scope.ActorID).Scan(&writable); e != nil {
		return nil, "", e
	}
	for _, v := range installs {
		item := MethodInstallView{Install: v, Dependencies: []MethodDependency{}, Blockers: []string{}}
		if v.DependencyLockID != "" {
			tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
			if e != nil {
				return nil, "", e
			}
			frozen, e := methodLockTx(ctx, tx, scope, v.DependencyLockID)
			tx.Rollback(ctx)
			if e != nil {
				item.Blockers = append(item.Blockers, "原依赖记录暂不可核对，历史身份保留。")
			} else {
				item.Lock = &frozen
			}
		}
		skill, e := r.Skill(ctx, scope.WorkspaceID, scope.ProjectID, v.SkillID+"@"+v.SelectedVersion)
		if e != nil {
			item.Blockers = append(item.Blockers, "原选择的方法版本不可用，历史身份仍保留。")
		} else {
			item.Selected = &skill
			if skill.LearningEvidenceRef != nil {
				tx, err := r.Pool.Begin(ctx)
				if err != nil {
					return nil, "", err
				}
				err = CheckMethodLearningUseTx(ctx, tx, scope, skill, skill.LearningEvidenceRef)
				tx.Rollback(ctx)
				if err != nil {
					item.Blockers = append(item.Blockers, "原学习来源或本项目复用条件暂不可用；原方法及历史仍保留。")
				}
			}
			lock, problems := methodDependencies(skill, g)
			item.Dependencies = lock.Dependencies
			item.Blockers = append(item.Blockers, problems...)
			if v.Status == "enabled" && v.DependencyLockID != "" {
				tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
				if e != nil {
					return nil, "", e
				}
				old, e := methodLockTx(ctx, tx, scope, v.DependencyLockID)
				tx.Rollback(ctx)
				if e != nil || old.Digest != lock.Digest {
					item.Blockers = append(item.Blockers, "固定依赖与当前服务不一致，请重新核对原版本。")
				}
			}
		}
		item.Usable = writable && v.Status == "enabled" && v.DependencyLockID != "" && len(item.Blockers) == 0
		if item.HistoricalRuns, e = r.methodHistoricalRuns(ctx, scope, v.SkillID); e != nil {
			return nil, "", e
		}
		result = append(result, item)
	}
	return result, next, nil
}

func (r *Repository) MethodInstalls(ctx context.Context, scope Scope, g *gateway.Gateway) ([]MethodInstallView, error) {
	items, _, e := r.MethodInstallPage(ctx, scope, g, "", "")
	return items, e
}
