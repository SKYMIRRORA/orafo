package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"strings"
)

func SaveReferenceVideoMethodPinTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, id string, pin domain.ReferenceVideoMethodPinV1) error {
	if e := pin.Validate(); e != nil {
		return e
	}
	raw := string(marshalJSON(pin))
	_, e := tx.Exec(ctx, `INSERT INTO reference_video_method_bindings(plan_id,workspace_id,project_id,branch_id,actor_id,canonical_pin,pin_hash) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, p.WorkspaceID, project, branch, p.UserID, raw, Hash(raw))
	return e
}
func ReadReferenceVideoMethodPinTx(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, p Principal, project, branch, id string) (*domain.ReferenceVideoMethodPinV1, error) {
	var raw, hash, w, pr, b, a string
	e := q.QueryRow(ctx, `SELECT canonical_pin,pin_hash,workspace_id::text,project_id::text,branch_id::text,actor_id::text FROM reference_video_method_bindings WHERE plan_id=$1`, id).Scan(&raw, &hash, &w, &pr, &b, &a)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var v domain.ReferenceVideoMethodPinV1
	if Hash(raw) != hash || json.Unmarshal([]byte(raw), &v) != nil || v.Validate() != nil || string(marshalJSON(v)) != raw || w != p.WorkspaceID || pr != project || b != branch || a != p.UserID {
		return nil, referenceReviewCorrupt()
	}
	return &v, nil
}

// Parent Production and current project/member locks have already been taken.
// Historical read paths deliberately do not call this write-authority check.
func ValidateReferenceVideoMethodPinTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, id string) error {
	pin, e := ReadReferenceVideoMethodPinTx(ctx, tx, p, project, branch, id)
	if e != nil || pin == nil {
		return e
	}
	var status, skill, version, dep string
	var rev int64
	e = tx.QueryRow(ctx, `SELECT status,skill_id,selected_version,revision,dependency_lock_id::text FROM runtime_skill_installs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, pin.InstallID, p.WorkspaceID, project).Scan(&status, &skill, &version, &rev, &dep)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("reference_video_method_changed", "原固定方法安装已不可读取")
	}
	if e != nil {
		return e
	}
	if status != "enabled" || skill+"@"+version != pin.SkillRef || rev != pin.InstallRevision || dep != pin.DependencyLockID {
		return domain.E("reference_video_method_changed", "原固定方法已停用或换版，请保留原记录并重新选择方法")
	}
	var payload []byte
	var digest string
	e = tx.QueryRow(ctx, `SELECT payload,digest FROM runtime_method_dependency_locks WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, dep, p.WorkspaceID, project).Scan(&payload, &digest)
	if e != nil {
		return e
	}
	var lock struct {
		ID        string `json:"id"`
		InstallID string `json:"installId"`
		SkillRef  string `json:"skillRef"`
		SkillHash string `json:"skillHash"`
		Digest    string `json:"digest"`
	}
	if json.Unmarshal(payload, &lock) != nil || lock.ID != dep || lock.InstallID != pin.InstallID || lock.SkillRef != pin.SkillRef || lock.SkillHash != pin.SkillHash || lock.Digest != pin.DependencyDigest || digest != pin.DependencyDigest {
		return referenceReviewCorrupt()
	}
	if !strings.HasPrefix(skill, "orafo.") {
		var versionStatus string
		if e = tx.QueryRow(ctx, `SELECT status FROM runtime_skill_versions WHERE workspace_id=$1 AND project_id=$2 AND id=$3 AND version=$4 FOR SHARE`, p.WorkspaceID, project, skill, version).Scan(&versionStatus); e != nil {
			return e
		}
		if versionStatus != "published" && versionStatus != "deprecated" {
			return domain.E("reference_video_method_changed", "原固定方法版本已撤回")
		}
	}
	return nil
}
