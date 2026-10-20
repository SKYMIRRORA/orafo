package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func (x *commandTx) lifecycleEvent(kind string, m domain.ProjectLifecycle, digest string, detail domain.Row, previous string) error {
	var prior any
	if previous != "" {
		prior = previous
	}
	b, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	var raw []byte
	err = x.tx.QueryRow(x.ctx, `INSERT INTO project_lifecycle_events(id,workspace_id,project_id,branch_id,cycle,event_type,actor_id,command_id,project_revision,previous_event_id,basis_digest,data) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING to_jsonb(project_lifecycle_events)`, domain.ID(), x.p.WorkspaceID, x.c.ProjectID, m.TrackedBranchID, m.Cycle, kind, x.p.UserID, x.c.CommandID, m.ProjectRevision+1, prior, digest, b).Scan(&raw)
	if err != nil {
		return err
	}
	var row domain.Row
	if err = json.Unmarshal(raw, &row); err != nil {
		return err
	}
	return x.record("projectLifecycleEvent", nil, row, []string{"*"})
}

func (x *commandTx) manageLifecycle() error {
	r, err := payload(x.c, "leadUserId", "dueDate", "reason", "branchId", "targetBasisDigest", "confirmed", "baseDigest", "deliveryRevisionId", "manifestSha256", "information", "eventId", "mode")
	if err != nil {
		return err
	}
	project, err := x.load("project", x.c.ProjectID, true)
	if err != nil {
		return err
	}
	m := lifecycleManagement(project)
	kind := strings.TrimPrefix(x.c.Type, "project.lifecycle.")
	if kind != "correctProvision" && x.c.BranchID != m.TrackedBranchID {
		return domain.E("scope_mismatch", "此动作必须明确使用项目当前指定方案，不随浏览分支自动改变阶段依据")
	}
	allowed := map[string][]string{
		"arrange": {"leadUserId", "dueDate", "reason"}, "begin": {"reason"}, "pause": {"reason"}, "resume": {"reason"}, "reopen": {"reason"},
		"trackBranch":      {"branchId", "targetBasisDigest", "reason", "confirmed"},
		"provide":          {"baseDigest", "deliveryRevisionId", "manifestSha256", "information"},
		"correctProvision": {"eventId", "mode", "information", "reason"},
	}
	keys, ok := allowed[kind]
	if !ok {
		return domain.E("invalid_argument", "不支持的项目阶段动作")
	}
	for key := range r {
		found := false
		for _, k := range keys {
			if k == key {
				found = true
			}
		}
		if !found {
			return domain.E("invalid_argument", "此阶段动作不接受字段："+key)
		}
	}
	if kind == "correctProvision" {
		return x.correctProvision(project, m, r)
	}
	var snap domain.Snapshot
	if kind == "provide" {
		snap, err = snapshotLifecycleBasis(x.ctx, x.tx, x.c.ProjectID, m.TrackedBranchID)
	} else {
		snap, err = snapshot(x.ctx, x.tx, x.c.ProjectID, m.TrackedBranchID)
	}
	if err != nil {
		return err
	}
	digest := domain.ProjectWorkDigest(snap)
	patch := domain.Row{}
	detail := domain.Row{}
	eventKind := ""
	var reason string
	if kind != "provide" {
		reason, err = lifecycleReason(r["reason"])
		if err != nil {
			return err
		}
		detail["reason"] = reason
	}
	switch kind {
	case "arrange":
		if _, present := r["leadUserId"]; present {
			id, ok := r["leadUserId"].(string)
			if !ok {
				return domain.E("invalid_argument", "负责人需要成员身份；取消分配请传空字符串")
			}
			var value any
			if id != "" {
				if !domain.ValidID(id) {
					return domain.E("invalid_argument", "负责人身份无效")
				}
				var available bool
				if err = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL AND role IN ('owner','editor'))`, x.p.WorkspaceID, id).Scan(&available); err != nil {
					return err
				}
				if !available {
					return domain.E("forbidden", "负责人必须仍有本工作区项目编辑权限")
				}
				value = id
			}
			if !reflect.DeepEqual(value, project["lead_user_id"]) {
				patch["lead_user_id"] = value
			}
		}
		if raw, present := r["dueDate"]; present {
			date, ok := raw.(string)
			if !ok {
				return domain.E("invalid_argument", "截止日期需为YYYY-MM-DD或空字符串")
			}
			if err = domain.ValidateProjectDueDate(date); err != nil {
				return err
			}
			var value any
			if date != "" {
				value = date
			}
			if !reflect.DeepEqual(value, project["due_date"]) {
				patch["due_date"] = value
			}
		}
		if len(patch) == 0 {
			return domain.E("no_change", "安排没有变化")
		}
		detail["before"] = domain.Row{"leadUserId": m.LeadUserID, "dueDate": m.DueDate}
		detail["fields"] = patch
		eventKind = "arranged"
	case "begin":
		if m.Intent != "draft" {
			return domain.E("no_change", "项目已开始；需要继续修改请使用重开")
		}
		if m.LeadUserID == "" {
			return domain.E("invalid_argument", "记录开始制作前请指定负责人；既有编辑和制作入口仍可使用")
		}
		var active bool
		if err = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL AND role IN ('owner','editor'))`, x.p.WorkspaceID, m.LeadUserID).Scan(&active); err != nil {
			return err
		}
		if !active {
			return domain.E("forbidden", "当前负责人已无编辑权限，请先更新安排")
		}
		m.Intent = "production"
		patch["lifecycle"] = lifecycleStateRow(m)
		eventKind = "began"
	case "pause":
		if m.PausedAt != "" {
			return domain.E("no_change", "项目已经暂停，请先查看原暂停原因")
		}
		patch["paused_at"], patch["paused_by"], patch["pause_reason"] = Now(), x.p.UserID, reason
		eventKind = "paused"
	case "resume":
		if m.PausedAt == "" {
			return domain.E("no_change", "项目未暂停")
		}
		detail["pause"] = domain.Row{"at": m.PausedAt, "by": m.PausedBy, "reason": m.PauseReason}
		patch["paused_at"], patch["paused_by"], patch["pause_reason"] = nil, nil, ""
		eventKind = "resumed"
	case "reopen":
		m.Intent, m.Cycle, m.CycleStartedAt, m.CycleStartRevision = "revision", m.Cycle+1, Now(), m.ProjectRevision+1
		patch["lifecycle"] = lifecycleStateRow(m)
		eventKind = "reopened"
	case "trackBranch":
		id := domain.String(r, "branchId")
		if id == m.TrackedBranchID {
			return domain.E("no_change", "已经以此方案作为阶段依据")
		}
		if r["confirmed"] != true {
			return domain.E("invalid_argument", "请先核对目标方案及其未完成事项")
		}
		target, err := snapshot(x.ctx, x.tx, x.c.ProjectID, id)
		if err != nil {
			return err
		}
		if domain.ProjectWorkDigest(target) != domain.String(r, "targetBasisDigest") {
			return domain.E("revision_conflict", "目标方案已变化，请重新读取影响预览；指定方案未改变")
		}
		detail["previousBranchId"] = m.TrackedBranchID
		m.TrackedBranchID, m.Intent, m.Cycle, m.CycleStartedAt, m.CycleStartRevision = id, "revision", m.Cycle+1, Now(), m.ProjectRevision+1
		patch["lifecycle"], digest = lifecycleStateRow(m), domain.ProjectWorkDigest(target)
		eventKind = "branch_changed"
	case "provide":
		if domain.String(r, "baseDigest") != digest {
			return domain.E("revision_conflict", "作品基线已变化，请核对当前简报与固定文件；原输入保留")
		}
		var info domain.ProvisionInformation
		if err = strictValue(r["information"], &info); err != nil {
			return err
		}
		if err = domain.ValidateProvisionInformation(info, time.Now()); err != nil {
			return err
		}
		view, err := lifecycleContext(x.ctx, x.tx, x.p, project, "")
		if err != nil {
			return err
		}
		d := domain.DecodeRow(view["currentDelivery"])
		pack := domain.DecodeRow(d["package"])
		if domain.String(d, "id") != domain.String(r, "deliveryRevisionId") || domain.String(pack, "manifestSha256") == "" || domain.String(pack, "manifestSha256") != domain.String(r, "manifestSha256") {
			return domain.E("delivery_review_required", "请选择当前指定方案已成包的固定版本，不能把准备文件当作已提供")
		}
		phase := view["phase"].(domain.ProjectPhase)
		pf := view["preflight"].(domain.DeliveryPreflight)
		if phase.Stage == "revision" || !pf.TechnicalReady {
			return domain.E("delivery_incomplete", "当前作品、简报或文件绑定与固定包不一致，请先补齐新版本")
		}
		if phase.Stage == "delivered" {
			return domain.E("no_change", "此当前固定版本已有有效提供记录；需要更正请追加更正记录")
		}
		// The HTTP adapter verified actual bytes before this transaction. Repeat
		// identity checks after the project lock and membership recheck in Execute.
		proof, _ := x.ctx.Value(deliveryPreparedKey{}).(map[string]domain.Row)
		for _, f := range deliveryFiles(d["files"]) {
			v := proof["asset:"+f.AssetID]
			if domain.String(v, "sha256") != f.SHA256 || int64(domain.Number(v, "size")) != f.Size {
				return domain.E("delivery_preparation_required", "记录提供前须核验固定文件的实际完整性")
			}
			a, err := x.load("asset", f.AssetID, false)
			if err != nil {
				return err
			}
			if domain.String(a, "sha256") != f.SHA256 || int64(domain.Number(a, "size")) != f.Size {
				return domain.E("checksum_mismatch", "固定素材记录与已核验文件不一致")
			}
		}
		detail["deliveryRevisionId"], detail["manifestSha256"] = d["id"], pack["manifestSha256"]
		detail["briefId"], detail["briefRevision"], detail["information"] = d["briefId"], d["briefRevision"], deliveryJSON(info)
		// A statement about an actual past provision is not new permission to
		// distribute. Keep the current check alongside it, even when blocked.
		fixed, loadErr := x.load("deliveryRevision", domain.String(d, "id"), false)
		var check domain.DeliveryUseCheck
		if loadErr == nil {
			graph, _, graphErr := fixedDeliveryUseGraph(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, fixed)
			useContext, contextErr := deliveryUseContext(fixed["use_context"])
			if graphErr == nil && contextErr == nil {
				check, _, loadErr = evaluateDeliveryUse(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, domain.String(d, "id"), graph, useContext, "provided", true)
			} else {
				loadErr = domain.E("delivery_use_unavailable", "当前使用依赖无法核验")
			}
		}
		if loadErr != nil {
			check = deliveryUseUnavailable(loadErr)
		}
		recordedAt, clockErr := AssetUseDatabaseTime(x.ctx, x.tx)
		if clockErr != nil {
			return clockErr
		}
		detail["currentUseCheck"], detail["recordedAt"] = deliveryJSON(check), recordedAt.UTC().Format(time.RFC3339Nano)
		detail["useCheckScope"] = "current-records-at-recording; not evidence of conditions at providedAt"
		detail["assertion"] = "human-record-only; no message sent; recipient acceptance not established"
		eventKind = "provided"
	}
	if len(patch) != 0 {
		if err = x.update("project", project, patch); err != nil {
			return err
		}
	}
	return x.lifecycleEvent(eventKind, m, digest, detail, "")
}

func (x *commandTx) correctProvision(project domain.Row, management domain.ProjectLifecycle, r domain.Row) error {
	id := domain.String(r, "eventId")
	if !domain.ValidID(id) {
		return domain.E("invalid_argument", "需要明确原提供记录")
	}
	old, err := one(x.ctx, x.tx, "project_lifecycle_events", id, x.c.ProjectID, true)
	if err != nil {
		return err
	}
	if domain.String(old, "branch_id") != x.c.BranchID {
		return domain.E("scope_mismatch", "提供记录不属于命令中的方案")
	}
	kind := domain.String(old, "event_type")
	if kind != "provided" && kind != "provision_corrected" {
		return domain.E("invalid_argument", "只能更正有效提供记录；被撤销的记录仍保留")
	}
	var child bool
	if err = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM project_lifecycle_events WHERE previous_event_id=$1)`, id).Scan(&child); err != nil {
		return err
	}
	if child {
		return domain.E("revision_conflict", "此记录已有后续更正，请查看最新记录链")
	}
	reason, err := lifecycleReason(r["reason"])
	if err != nil {
		return err
	}
	data := domain.DecodeRow(old["data"])
	detail := domain.Row{"deliveryRevisionId": data["deliveryRevisionId"], "manifestSha256": data["manifestSha256"], "briefId": data["briefId"], "briefRevision": data["briefRevision"], "previousInformation": data["information"], "reason": reason}
	eventKind := "provision_corrected"
	switch domain.String(r, "mode") {
	case "correct":
		var info domain.ProvisionInformation
		if err = strictValue(r["information"], &info); err != nil {
			return err
		}
		if err = domain.ValidateProvisionInformation(info, time.Now()); err != nil {
			return err
		}
		detail["information"] = deliveryJSON(info)
	case "void":
		if _, ok := r["information"]; ok {
			return domain.E("invalid_argument", "撤销事实仅填写原因，不修改原提供字段")
		}
		eventKind, detail["information"] = "provision_voided", data["information"]
	default:
		return domain.E("invalid_argument", "更正类型需为correct或void")
	}
	management.TrackedBranchID, management.Cycle = domain.String(old, "branch_id"), int64(domain.Number(old, "cycle"))
	return x.lifecycleEvent(eventKind, management, domain.String(old, "basis_digest"), detail, id)
}

func (s *Store) ProjectLifecycleCommandReceipt(ctx context.Context, p Principal, projectID, branchID, commandID string) (domain.Row, error) {
	if err := s.CheckProject(ctx, p, projectID); err != nil {
		return nil, err
	}
	if !domain.ValidID(commandID) || !domain.ValidID(branchID) {
		return nil, domain.E("invalid_argument", "需要原命令及方案身份")
	}
	var raw []byte
	var kind, actor string
	err := s.Pool.QueryRow(ctx, `SELECT result,type,actor_id FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND (type LIKE 'project.lifecycle.%' OR type='project.archive')`, commandID, p.WorkspaceID, projectID, branchID).Scan(&raw, &kind, &actor)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "暂未查到原提交回执；这不表示原请求未到达，本次没有重新提交")
	}
	if err != nil {
		return nil, err
	}
	var result domain.Result
	if err = json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return domain.Row{"commandId": commandID, "type": kind, "actorId": actor, "result": result}, nil
}
