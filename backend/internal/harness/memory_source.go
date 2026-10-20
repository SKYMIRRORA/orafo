package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"strings"
)

func decodeMemoryValue(raw []byte, v any) error {
	if e := json.Unmarshal(raw, v); e != nil {
		return memoryUnavailable("固定来源结构暂不可核对")
	}
	return nil
}
func resolveMemorySource(ctx context.Context, tx pgx.Tx, workspace, project, branch string, pin MemorySourcePinV1, verify bool) (MemorySourceResolutionV1, error) {
	out := MemorySourceResolutionV1{Pin: pin, EntityIDs: []string{}}
	if !domain.ValidProjectRecipeID(pin.ID) || pin.Revision < 1 || len(pin.PartID) > 200 {
		return out, memoryInvalid("领域来源需要固定身份、修订与字段")
	}
	var evidence any
	switch pin.Kind {
	case "entity-detail-field":
		var raw []byte
		var entity, kind, hash, decisionID, action string
		var rev int64
		e := tx.QueryRow(ctx, `SELECT v.body,v.entity_id::text,v.kind,v.content_hash,v.revision,d.id::text,d.action FROM entity_detail_versions v JOIN LATERAL (SELECT id,action FROM entity_detail_decisions WHERE version_id=v.id ORDER BY decision_number DESC LIMIT 1) d ON true WHERE v.id::text=$1 AND v.workspace_id::text=$2 AND v.project_id::text=$3 AND v.branch_id::text=$4`, pin.ID, workspace, project, branch).Scan(&raw, &entity, &kind, &hash, &rev, &decisionID, &action)
		if errors.Is(e, pgx.ErrNoRows) {
			return out, memoryUnavailable("固定实体资料原件不存在或未明确确认")
		}
		if e != nil {
			return out, e
		}
		if rev != pin.Revision || action != "confirmed" {
			return out, memoryUnavailable("固定实体资料已变化或撤回确认")
		}
		var body domain.DetailBody
		if e = decodeMemoryValue(raw, &body); e != nil {
			return out, e
		}
		if body.SchemaVersion != 1 {
			return out, memoryUnavailable("实体资料结构版本不可核对")
		}
		field, ok := body.Fields[pin.PartID]
		if !ok || field.Knowledge != "known" || strings.TrimSpace(field.Value) == "" {
			return out, memoryUnavailable("该字段没有可引用的已知事实")
		}
		out.Value = field.Value
		out.EntityIDs = []string{entity}
		out.Role = "fact-index"
		evidence = domain.Row{"kind": pin.Kind, "id": pin.ID, "revision": rev, "field": pin.PartID, "value": field, "contentHash": hash, "decisionId": decisionID, "entityId": entity, "detailKind": kind}
	case "brief-fact", "brief-constraint":
		var rev int64
		var raw []byte
		e := tx.QueryRow(ctx, `SELECT revision,document FROM briefs WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4`, pin.ID, workspace, project, branch).Scan(&rev, &raw)
		if errors.Is(e, pgx.ErrNoRows) {
			return out, memoryUnavailable("简报来源不存在")
		}
		if e != nil {
			return out, e
		}
		if rev != pin.Revision {
			return out, memoryUnavailable("固定简报版本已变化")
		}
		var doc domain.BriefDocument
		if e = decodeMemoryValue(raw, &doc); e != nil {
			return out, e
		}
		if doc.SchemaVersion != 1 {
			return out, memoryUnavailable("简报结构版本不可核对")
		}
		found := false
		if pin.Kind == "brief-fact" {
			for _, f := range doc.Facts {
				if f.ID == pin.PartID {
					if f.Status != "confirmed" || f.ConfirmedBy == "" {
						return out, memoryUnavailable("简报事实没有当前明确确认")
					}
					out.Value = f.Value
					out.Role = "fact-index"
					if f.SubjectEntityID != "" {
						out.EntityIDs = []string{f.SubjectEntityID}
					}
					evidence = domain.Row{"kind": pin.Kind, "id": pin.ID, "revision": rev, "fact": f}
					found = true
					break
				}
			}
		} else {
			for _, c := range doc.Constraints {
				if c.ID == pin.PartID {
					if c.Status != "active" || c.Level != "hard" {
						return out, memoryUnavailable("固定约束不是当前有效硬性要求")
					}
					out.Value = c.Field + ": " + c.Value + "；" + c.Reason
					out.Role = "hard-constraint"
					out.EntityIDs = append([]string{}, c.EntityIDs...)
					evidence = domain.Row{"kind": pin.Kind, "id": pin.ID, "revision": rev, "constraint": c}
					found = true
					break
				}
			}
		}
		if !found {
			return out, memoryUnavailable("指定简报字段已不存在")
		}
	case "rejected-reference":
		if pin.PartID != "" {
			return out, memoryInvalid("参考否决来源不接受任意字段路径")
		}
		var rev int64
		var raw []byte
		e := tx.QueryRow(ctx, `SELECT revision,spec FROM reference_bindings WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4`, pin.ID, workspace, project, branch).Scan(&rev, &raw)
		if errors.Is(e, pgx.ErrNoRows) {
			return out, memoryUnavailable("参考否决来源不存在")
		}
		if e != nil {
			return out, e
		}
		var spec domain.ReferenceSpec
		if e = decodeMemoryValue(raw, &spec); e != nil {
			return out, e
		}
		if rev != pin.Revision || spec.Status != "rejected" {
			return out, memoryUnavailable("该参考没有固定的当前否决决定")
		}
		if spec.TargetEntityID == "" {
			return out, memoryInvalid("否决方向必须明确其目标对象")
		}
		out.EntityIDs = []string{spec.TargetEntityID}
		out.Role = "rejected-direction"
		out.Value = "本次目标明确否决参考方向：" + spec.Name + "；" + spec.Explanation
		evidence = domain.Row{"kind": pin.Kind, "id": pin.ID, "revision": rev, "spec": spec}
	default:
		return out, memoryInvalid("未实现的领域来源类型，不能把自由记忆提升为正史")
	}
	actual := imageHash(marshal(evidence))
	if verify && pin.SHA256 != actual {
		return out, memoryUnavailable("固定事实或约束hash已变化")
	}
	out.Pin.SHA256 = actual
	return out, nil
}
