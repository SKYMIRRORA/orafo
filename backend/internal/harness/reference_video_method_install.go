package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
)

type ReferenceVideoMethodSelectionV1 struct {
	SkillRef        string          `json:"skillRef"`
	MethodSelection MethodSelection `json:"methodSelection"`
}

func (v ReferenceVideoMethodSelectionV1) Validate() error {
	if v.SkillRef == "" || !domain.ValidID(v.MethodSelection.InstallID) || v.MethodSelection.ExpectedRevision < 1 || !domain.ValidID(v.MethodSelection.DependencyLockID) {
		return referenceVideoError("REFERENCE_VIDEO_INVALID", "需固定安装与方法版本")
	}
	return nil
}
func (v *ReferenceVideoMethodSelectionV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoMethodSelectionV1
	var p plain
	if e := domain.StrictFilmJSON(b, &p, []string{"skillRef", "methodSelection"}); e != nil {
		return e
	}
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(b, &raw)
	var nested MethodSelection
	if e := domain.StrictFilmJSON(raw["methodSelection"], &nested, []string{"installId", "expectedRevision", "dependencyLockId"}); e != nil {
		return e
	}
	*v = ReferenceVideoMethodSelectionV1(p)
	return v.Validate()
}

func validateReferenceMethodSelectionTx(ctx context.Context, tx pgx.Tx, scope Scope, in CreateReferenceVideoAnalysisV1) (*domain.ReferenceVideoMethodPinV1, error) {
	if in.Boundary != nil {
		parent, e := readReferenceVideoBinding(ctx, tx, scope, in.Boundary.AnalysisID)
		if e != nil {
			return nil, e
		}
		if !reflect.DeepEqual(parent.Admission.Method, in.Method) {
			return nil, referenceVideoError("REFERENCE_VIDEO_METHOD_CHANGED", "重新取帧不能去掉或更换原方法")
		}
	}
	if in.Method == nil {
		return nil, nil
	}
	if in.Purpose == nil {
		return nil, referenceVideoError("REFERENCE_VIDEO_INVALID", "完整方法需明确目标与维度")
	}
	m := in.Method
	sel := m.MethodSelection
	install, e := scanMethodInstall(tx.QueryRow(ctx, `SELECT `+methodInstallColumns+` FROM runtime_skill_installs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, sel.InstallID, scope.WorkspaceID, scope.ProjectID))
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, referenceVideoError("REFERENCE_VIDEO_METHOD_CHANGED", "固定安装不可读取")
	}
	if e != nil {
		return nil, e
	}
	if install.Status != "enabled" || install.Revision != sel.ExpectedRevision || install.DependencyLockID != sel.DependencyLockID || install.SkillID+"@"+install.SelectedVersion != m.SkillRef {
		return nil, referenceVideoError("REFERENCE_VIDEO_METHOD_CHANGED", "原安装已停用或换版")
	}
	lock, e := methodLockTx(ctx, tx, scope, sel.DependencyLockID)
	if e != nil {
		return nil, e
	}
	skill, e := methodSkillTx(ctx, tx, scope, m.SkillRef, true)
	if e != nil {
		return nil, e
	}
	if skill.DomainExecution == nil || skill.DomainExecution.Kind != "reference-video" || !validateReferenceVideoDomainMethod(skill, nil).Valid {
		return nil, referenceVideoError("REFERENCE_VIDEO_METHOD_CHANGED", "所选方法不具有实际参考视频合同")
	}
	if lock.InstallID != install.ID || lock.SkillRef != m.SkillRef || lock.SkillHash != methodSkillHash(skill) || !reflect.DeepEqual(lock.Skill.DomainExecution, skill.DomainExecution) {
		return nil, referenceVideoError("REFERENCE_VIDEO_METHOD_CHANGED", "固定方法内容不一致")
	}
	live, problems := methodDependencies(skill, &gateway.Gateway{})
	if len(problems) > 0 || live.Digest != lock.Digest {
		return nil, referenceVideoError("REFERENCE_VIDEO_METHOD_CHANGED", "固定本地方法依赖不一致")
	}
	pin := &domain.ReferenceVideoMethodPinV1{SchemaVersion: 1, SkillRef: m.SkillRef, InstallID: install.ID, InstallRevision: install.Revision, DependencyLockID: lock.ID, SkillHash: lock.SkillHash, DependencyDigest: lock.Digest}
	if in.Boundary != nil {
		parent, e := readReferenceVideoBinding(ctx, tx, scope, in.Boundary.AnalysisID)
		if e != nil {
			return nil, e
		}
		if !reflect.DeepEqual(parent.Admission.Method, in.Method) {
			return nil, referenceVideoError("REFERENCE_VIDEO_METHOD_CHANGED", "重新取帧必须沿用原方法选择")
		}
		stored, e := data.ReadReferenceVideoMethodPinTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, in.Boundary.AnalysisID)
		if e != nil {
			return nil, e
		}
		if stored == nil || !reflect.DeepEqual(*stored, *pin) {
			return nil, referenceVideoError("REFERENCE_VIDEO_METHOD_CHANGED", "原根分析方法固定记录不一致")
		}
	}
	return pin, nil
}
