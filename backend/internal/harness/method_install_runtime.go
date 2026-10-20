package harness

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
)

type MethodSelection struct {
	InstallID        string `json:"installId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	DependencyLockID string `json:"dependencyLockId"`
}

// PinMethodSelection makes no Run and grants no authority. Create repeats all
// row checks in the transaction that persists the original Run and its outbox.
func (r *Repository) PinMethodSelection(ctx context.Context, run Run, selection *MethodSelection, g *gateway.Gateway) (*MethodRunBinding, error) {
	if run.SkillRef == "" {
		if selection != nil {
			return nil, &RuntimeError{"METHOD_SELECTION_INVALID", "方法选择需要明确固定版本"}
		}
		return nil, nil
	}
	if selection == nil || selection.InstallID == "" || selection.ExpectedRevision < 1 || selection.DependencyLockID == "" {
		return nil, &RuntimeError{"METHOD_SELECTION_REQUIRED", "请先在本项目启用方法，并核对明确的固定版本与依赖"}
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if e = projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
		return nil, e
	}
	install, e := scanMethodInstall(tx.QueryRow(ctx, `SELECT `+methodInstallColumns+` FROM runtime_skill_installs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, selection.InstallID, run.Scope.WorkspaceID, run.Scope.ProjectID))
	if e != nil {
		return nil, e
	}
	if install.Status != "enabled" {
		return nil, &RuntimeError{"METHOD_NOT_ENABLED", "此方法当前未在本项目启用，不能派发新的制作"}
	}
	if install.Revision != selection.ExpectedRevision || install.DependencyLockID != selection.DependencyLockID || run.SkillRef != install.SkillID+"@"+install.SelectedVersion {
		return nil, &RuntimeError{"METHOD_SELECTION_CONFLICT", "项目方法选择已变化，请核对原固定版与当前依赖"}
	}
	lock, e := methodLockTx(ctx, tx, run.Scope, selection.DependencyLockID)
	if e != nil {
		return nil, e
	}
	if lock.InstallID != install.ID || lock.SkillRef != run.SkillRef {
		return nil, &RuntimeError{"METHOD_LOCK_INVALID", "方法快照不属于当前安装与固定版本"}
	}
	current, e := methodSkillTx(ctx, tx, run.Scope, run.SkillRef, true)
	if e != nil {
		return nil, e
	}
	if current.Execution != nil || current.DomainExecution != nil {
		return nil, invocationError("METHOD_INVOCATION_REQUIRED", "这个固定方法需要多阶段制作入口")
	}
	live, problems := methodDependencies(current, g)
	if len(problems) > 0 || live.Digest != lock.Digest {
		return nil, &RuntimeError{"METHOD_CONFIGURATION_CONFLICT", "当前依赖与已核对记录不一致，请重新核对原固定版本"}
	}
	return &MethodRunBinding{Schema: 1, RunID: run.ID, InstallID: install.ID, InstallRevision: install.Revision, DependencyLockID: lock.ID, SkillRef: run.SkillRef, SkillHash: lock.SkillHash, Kind: "new_run", CreatedAt: time.Now().UTC(), DependencyLock: lock}, nil
}
func (r *Repository) lockMethodCreate(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.SkillRef == "" {
		if run.Method != nil {
			return &RuntimeError{"METHOD_SELECTION_INVALID", "制作不能携带无来源的方法快照"}
		}
		return nil
	}
	if run.Method == nil || run.Method.Kind != "new_run" || run.Method.RunID != run.ID {
		return &RuntimeError{"METHOD_SELECTION_REQUIRED", "新方法制作必须核对项目启用记录"}
	}
	if e := projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
		return e
	}
	install, e := scanMethodInstall(tx.QueryRow(ctx, `SELECT `+methodInstallColumns+` FROM runtime_skill_installs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, run.Method.InstallID, run.Scope.WorkspaceID, run.Scope.ProjectID))
	if e != nil {
		return e
	}
	if install.Status != "enabled" {
		return &RuntimeError{"METHOD_NOT_ENABLED", "方法已停用或移除，新制作未被接纳"}
	}
	if install.Revision != run.Method.InstallRevision || install.DependencyLockID != run.Method.DependencyLockID || install.SkillID+"@"+install.SelectedVersion != run.SkillRef {
		return &RuntimeError{"METHOD_SELECTION_CONFLICT", "原核对后项目方法已变化，请保留输入重新核对"}
	}
	return r.checkMethodSnapshotTx(ctx, tx, run, install, "")
}
func (r *Repository) persistMethodBinding(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.Method == nil {
		return nil
	}
	m := run.Method
	_, e := tx.Exec(ctx, `INSERT INTO runtime_method_run_bindings(run_id,workspace_id,project_id,actor_id,install_id,install_revision,dependency_lock_id,skill_ref,binding_kind,command_id,payload) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.ActorID, m.InstallID, m.InstallRevision, m.DependencyLockID, m.SkillRef, m.Kind, m.CommandID, marshal(m))
	return e
}
func (r *Repository) checkMethodSnapshotTx(ctx context.Context, tx pgx.Tx, run Run, install SkillInstall, configuration string) error {
	m := run.Method
	if m == nil || m.RunID != run.ID || m.SkillRef != run.SkillRef || m.InstallID != install.ID {
		return &RuntimeError{"METHOD_SNAPSHOT_CONFLICT", "原方法快照与制作身份不一致"}
	}
	if pieces := strings.Split(run.SkillRef, "@"); len(pieces) != 2 || pieces[0] != install.SkillID {
		return &RuntimeError{"METHOD_SOURCE_CONFLICT", "原方法来源不属于此项目安装"}
	}
	locked, e := methodLockTx(ctx, tx, run.Scope, m.DependencyLockID)
	if e != nil {
		return e
	}
	if locked.InstallID != m.InstallID || locked.SkillRef != m.SkillRef || locked.SkillHash != m.SkillHash || string(marshal(locked)) != string(marshal(m.DependencyLock)) {
		return &RuntimeError{"METHOD_SNAPSHOT_CONFLICT", "原方法依赖快照未通过完整性核对"}
	}
	source, e := methodSkillTx(ctx, tx, run.Scope, run.SkillRef, true)
	if e != nil {
		return e
	}
	if source.Execution != nil || source.DomainExecution != nil {
		return invocationError("METHOD_INVOCATION_REQUIRED", "这个固定方法需要多阶段制作入口")
	}
	if methodSkillHash(source) != m.SkillHash {
		return &RuntimeError{"METHOD_SOURCE_CONFLICT", "原固定方法内容已变化，不能冒用原版本派发"}
	}
	if source.DomainExecution != nil {
		return invocationError("METHOD_DOMAIN_INVOCATION_REQUIRED", "领域方法必须使用原多阶段入口")
	}
	if len(source.Capabilities) != 1 || source.Capabilities[0] != run.Modality+".generate" {
		return &RuntimeError{"METHOD_INAPPLICABLE", "原方法不支持这次制作类型"}
	}
	for _, tool := range run.Scope.AllowedTools {
		found := false
		for _, allowed := range source.Tools {
			if tool == allowed {
				found = true
			}
		}
		if !found {
			return &RuntimeError{"METHOD_TOOL_SCOPE_INVALID", "制作不能扩大原方法的项目范围读取工具"}
		}
	}
	if configuration != "" {
		found := false
		for _, d := range locked.Dependencies {
			if d.Kind == "capability" && d.ID == source.Capabilities[0] && d.Available && d.ConfigurationID == configuration {
				found = true
			}
		}
		if !found {
			return &RuntimeError{"METHOD_CONFIGURATION_CONFLICT", "当前服务与原固定依赖不一致，请恢复原配置后核对同一制作"}
		}
	}
	return nil
}
func (r *Repository) admitMethodAttempt(ctx context.Context, tx pgx.Tx, run Run, a Attempt) error {
	if run.SkillRef == "" {
		return nil
	}
	if run.Method == nil {
		return &RuntimeError{"METHOD_LEGACY_CONFIRM_REQUIRED", "旧制作待核对方法：保留原固定版、原预算和原时限，尚未派发新的请求"}
	}
	if a.MethodConfigurationID == "" {
		return &RuntimeError{"METHOD_CONFIGURATION_REQUIRED", "尚未核对原方法实际服务，新请求没有派发"}
	}
	if r.Expired(run) {
		return &RuntimeError{"METHOD_DEADLINE_REACHED", "原制作时限已经到期；保留原回执，不派发新请求"}
	}
	if e := projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
		return e
	}
	install, e := scanMethodInstall(tx.QueryRow(ctx, `SELECT `+methodInstallColumns+` FROM runtime_skill_installs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, run.Method.InstallID, run.Scope.WorkspaceID, run.Scope.ProjectID))
	if e != nil {
		return e
	}
	if install.Status != "enabled" {
		return &RuntimeError{"METHOD_NOT_ENABLED", "原方法在本项目已停用或移除；原回执可查，新请求没有派发"}
	}
	var raw []byte
	if e = tx.QueryRow(ctx, `SELECT payload FROM runtime_method_run_bindings WHERE run_id=$1 AND workspace_id=$2 AND project_id=$3`, run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID).Scan(&raw); e != nil {
		return e
	}
	var stored MethodRunBinding
	if e = json.Unmarshal(raw, &stored); e != nil {
		return e
	}
	if string(marshal(stored)) != string(marshal(run.Method)) {
		return &RuntimeError{"METHOD_SNAPSHOT_CONFLICT", "制作中的方法与原接纳快照不一致"}
	}
	return r.checkMethodSnapshotTx(ctx, tx, run, install, a.MethodConfigurationID)
}
func (r *Repository) methodForReadTool(ctx context.Context, run Run, ref string) (Skill, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return Skill{}, e
	}
	defer tx.Rollback(ctx)
	if e = projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
		return Skill{}, e
	}
	pieces := strings.Split(ref, "@")
	if len(pieces) != 2 {
		return Skill{}, &RuntimeError{"METHOD_VERSION_REQUIRED", "读取方法需要明确固定版本"}
	}
	install, e := scanMethodInstall(tx.QueryRow(ctx, `SELECT `+methodInstallColumns+` FROM runtime_skill_installs WHERE workspace_id=$1 AND project_id=$2 AND source_namespace=$3 AND skill_id=$4 FOR SHARE`, run.Scope.WorkspaceID, run.Scope.ProjectID, methodNamespace(pieces[0]), pieces[0]))
	if errors.Is(e, pgx.ErrNoRows) {
		return Skill{}, &RuntimeError{"METHOD_NOT_ENABLED", "此方法尚未添加并启用到当前项目"}
	}
	if e != nil {
		return Skill{}, e
	}
	if install.Status != "enabled" {
		return Skill{}, &RuntimeError{"METHOD_NOT_ENABLED", "此项目方法已停用或移除"}
	}
	lockID := install.DependencyLockID
	if run.Method != nil && run.SkillRef == ref && run.Method.InstallID == install.ID {
		lockID = run.Method.DependencyLockID
	} else if install.SelectedVersion != pieces[1] {
		return Skill{}, &RuntimeError{"METHOD_SELECTION_CONFLICT", "这不是项目当前固定选择；旧制作只可读取自己的原快照"}
	}
	lock, e := methodLockTx(ctx, tx, run.Scope, lockID)
	if e != nil {
		return Skill{}, e
	}
	s, e := methodSkillTx(ctx, tx, run.Scope, ref, true)
	if e != nil {
		return Skill{}, e
	}
	if lock.InstallID != install.ID || lock.SkillRef != ref || lock.SkillHash != methodSkillHash(s) {
		return Skill{}, &RuntimeError{"METHOD_SOURCE_CONFLICT", "固定方法来源不一致"}
	}
	return lock.Skill, nil
}
