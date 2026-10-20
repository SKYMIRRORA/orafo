package data

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"math/big"
	"orafo/internal/domain"
)

type researchShotNumberKey struct{}
type researchShotNumberCapability struct {
	scope                                            domain.ResearchMethodScopeV1
	invocation, workingDigest, command, script, shot string
	number                                           int64
}

// The original parent/project locks serialize this append-only assignment.
// Existing unnumbered or duplicate author numbers are preserved exactly.
func researchNextShotNumber(ctx context.Context, tx pgx.Tx, project, branch string) (int64, error) {
	const maxSafe int64 = 9007199254740991
	rows, e := tx.Query(ctx, `SELECT id::text,properties FROM creative_entities WHERE project_id=$1 AND branch_id=$2 AND type='shot' ORDER BY id`, project, branch)
	if e != nil {
		return 0, e
	}
	defer rows.Close()
	var maximum int64
	for rows.Next() {
		var id string
		var raw []byte
		if e = rows.Scan(&id, &raw); e != nil {
			return 0, e
		}
		var props map[string]any
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		if d.Decode(&props) != nil {
			return 0, domain.E("research_record_unverifiable", "原镜头属性不能核对")
		}
		v, has := props["shotNumber"]
		if !has {
			continue
		}
		n, ok := v.(json.Number)
		var value int64
		if ok {
			if exact, valid := new(big.Rat).SetString(string(n)); valid && exact.IsInt() && exact.Num().IsInt64() {
				value = exact.Num().Int64()
			}
		}
		if !ok || value < 1 || value > maxSafe {
			return 0, &domain.Error{Code: "research_shot_number_conflict", Message: "现有镜头编号不是可核对的正整数，请先明确修正再预览登记；原镜头未改动", Details: domain.Row{"entityId": id}}
		}
		if value > maximum {
			maximum = value
		}
	}
	if e = rows.Err(); e != nil {
		return 0, e
	}
	if maximum == maxSafe {
		return 0, domain.E("research_shot_number_conflict", "新增镜号超过精确整数范围，未登记或改动原镜头")
	}
	return maximum + 1, nil
}
func researchShotNumberProof(ctx context.Context, tx pgx.Tx, p Principal, project string, r ResearchMethodRecordV1, plan domain.ResearchMethodShotPlanV1, command string) (*researchShotNumberCapability, error) {
	if plan.Request.Kind != "apply" {
		return nil, nil
	}
	number, e := researchNextShotNumber(ctx, tx, project, plan.Request.Action.BranchID)
	if e != nil {
		return nil, e
	}
	return &researchShotNumberCapability{scope: domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: plan.Request.Action.BranchID, ActorID: p.UserID}, invocation: r.InvocationID, workingDigest: r.WorkingDigest, command: command, script: plan.ScriptID, shot: plan.ShotID, number: number}, nil
}

// Ordinary script.shots.apply never supplies this private capability. Only an
// admitted G05 preparation or original private Command bridge can construct it.
func (x *commandTx) researchShotProperties(script string, p domain.ScriptProposal) (domain.Row, error) {
	props := domain.Row{"durationSeconds": p.DurationSeconds}
	proof, _ := x.ctx.Value(researchShotNumberKey{}).(*researchShotNumberCapability)
	if proof == nil {
		return props, nil
	}
	if proof.command != x.c.CommandID || proof.script != script || proof.shot != p.TargetEntityID || proof.number < 1 || proof.scope != (domain.ResearchMethodScopeV1{WorkspaceID: x.p.WorkspaceID, ProjectID: x.c.ProjectID, BranchID: x.c.BranchID, ActorID: x.p.UserID}) || x.c.Type != "script.shots.apply" {
		return nil, domain.E("research_record_unverifiable", "原镜头编号内部授权不完整")
	}
	var admitted bool
	e := x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM research_method_invocations i JOIN research_method_admissions a ON a.invocation_id=i.admission_id JOIN production_plans p ON p.id=i.invocation_id WHERE i.invocation_id=$1 AND i.working_digest=$2 AND a.state='accepted' AND p.workspace_id=$3 AND p.project_id=$4 AND p.branch_id=$5 AND p.actor_id=$6 AND p.spec->'domainProfile'->>'kind'=$7)`, proof.invocation, proof.workingDigest, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID, x.p.UserID, domain.ResearchMethodProfileV1).Scan(&admitted)
	if e != nil {
		return nil, e
	}
	if !admitted {
		return nil, domain.E("research_record_unverifiable", "没有当前已准入的资料写作镜头登记证明")
	}
	props["shotNumber"] = proof.number
	return props, nil
}
