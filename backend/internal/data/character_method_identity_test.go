package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

// This fixture seeds only the parent/admission layer for focused command-bridge
// tests. It is not evidence of HTTP admission or a running Production workflow.
func characterIdentityFixture(t *testing.T) (*Store, Principal, domain.Project, domain.CharacterMethodInitialPlanV1) {
	t.Helper()
	s, p, project := fixture(t)
	ctx := context.Background()
	entity := domain.ID()
	if _, e := s.Execute(ctx, p, envelope(p, project, "entity.create", domain.Row{"id": entity, "type": "character", "title": "明确合成角色", "content": "左眉疤痕；背景未知"}, nil, nil)); e != nil {
		t.Fatal(e)
	}
	r := domain.CharacterMethodSourceRequestV1{SchemaVersion: 1, BranchID: project.BranchID, EntityID: entity, ExpectedRevision: 1, Description: "左眉疤痕；背景未知", SourceNature: "creative"}
	source, e := s.PreviewCharacterMethodSource(ctx, p, project.ID, r)
	if e != nil {
		t.Fatal(e)
	}
	input := domain.CharacterMethodInputV1{SchemaVersion: 1, Source: r, SourceDigest: source.SourceDigest, Directions: []domain.CharacterMethodDirectionV1{{ID: domain.ID(), Title: "实际写实方向", Instructions: "清晰自然光与固定人物识别特征"}}, IdentityProposalTokens: 0, MaxRedoImages: 1, Size: "1024x1024", Budget: domain.CharacterMethodBudgetV1{MaxProviderOperations: 7, MaxImages: 7, MaxOutputTokens: 0, MaxLocalOperations: 30, MaxDurationSeconds: 3600}, MaxConcurrent: 1}
	for _, v := range []struct{ key, kind, view string }{{"front", "turnaround", "front"}, {"side", "turnaround", "side"}, {"back", "turnaround", "back"}, {"smile", "expression", ""}, {"walking", "pose", ""}} {
		input.Slots = append(input.Slots, domain.CharacterMethodViewSlotV1{Key: v.key, Kind: v.kind, View: v.view, Title: v.key, Intent: "对应视角或动作", ProtectedTraits: "左眉疤痕与身份体貌"})
	}
	initial, e := domain.CompileCharacterMethodInitialPlanV1(domain.ID(), source.Source, input)
	if e != nil {
		t.Fatal(e)
	}
	id, run, install, lock := initial.InvocationID, domain.ID(), domain.ID(), domain.ID()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if e = characterMethodParentLock(ctx, tx, id); e != nil {
		t.Fatal(e)
	}
	queries := []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,plan_revision,data) VALUES($1,$2,$3,$4,$5,'queued',1,'{}')`, []any{run, p.WorkspaceID, project.ID, p.UserID, domain.ID()}},
		{`INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec) VALUES($1,$2,$3,$4,$5,$6,$7)`, []any{id, run, p.WorkspaceID, project.ID, project.BranchID, p.UserID, marshalJSON(domain.Row{"domainProfile": domain.Row{"schemaVersion": 1, "kind": "character-package-v1", "invocationId": id}})}},
		{`INSERT INTO character_method_admissions(invocation_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,state,receipt) VALUES($1,$2,$3,$4,$5,'fixture','fixture','accepted','{}')`, []any{id, p.WorkspaceID, project.ID, project.BranchID, p.UserID}},
		{`INSERT INTO runtime_skill_installs(id,workspace_id,project_id,source_namespace,skill_id,selected_version,status,dependency_lock_id,created_by,updated_by) VALUES($1,$2,$3,'project','synthetic-character','1.0.0','enabled',$4,$5,$5)`, []any{install, p.WorkspaceID, project.ID, lock, p.UserID}},
	}
	for _, q := range queries {
		if _, e = tx.Exec(ctx, q.sql, q.args...); e != nil {
			t.Fatal(e)
		}
	}
	definition := domain.CharacterMethodExecutionV1{SchemaVersion: 1, Kind: "character-package", Adapter: "character-package-v1", PackageSHA256: domain.ScriptHash("synthetic-character-package"), MaxDirections: 3, MinViews: 5, MaxViews: 12, ImageSize: "1024x1024", Stages: domain.CharacterMethodStageDefinitionsV1()}
	if e = CreateCharacterMethodStateTx(ctx, tx, p, initial, definition, json.RawMessage(marshalJSON(domain.Row{"id": lock, "installId": install}))); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	return s, p, project, initial
}
func characterIdentityRequest(p domain.CharacterMethodInitialPlanV1) domain.CharacterMethodIdentityRequestV1 {
	body := domain.DetailBody{SchemaVersion: 1, Name: "人工确认前的保存稿", SourceNature: "creative", SourceNote: "人工明确虚构角色描述", Fields: map[string]domain.DetailValue{"distinctiveTraits": {Value: "左眉疤痕", Knowledge: "known"}, "bodyDescription": {Knowledge: "unknown"}, "identityDescription": {Knowledge: "unknown"}}}
	return domain.CharacterMethodIdentityRequestV1{Action: domain.CharacterMethodActionV1{SchemaVersion: 1, InvocationID: p.InvocationID, MessageID: domain.ID(), BranchID: p.Source.Scope.BranchID, ExpectedRevision: 1, SourceDigest: p.Input.SourceDigest}, Kind: "identity.save", DocumentID: domain.ID(), ExpectedDocumentRevision: 0, Body: &body, Reason: "保存人工填写的识别特征，未知保持未知"}
}
func TestCharacterMethodIdentityOriginalCommandsAtomicReceiptAndSeparateConfirmation(t *testing.T) {
	s, p, project, plan := characterIdentityFixture(t)
	ctx := context.Background()
	input := characterIdentityRequest(plan)
	received, e := s.ReserveCharacterMethodIdentity(ctx, p, project.ID, input)
	if e != nil || received.State != "received" {
		t.Fatal(received, e)
	}
	var command domain.Command
	var raw []byte
	if e = s.Pool.QueryRow(ctx, `SELECT command FROM character_method_actions WHERE message_id=$1`, input.Action.MessageID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	json.Unmarshal(raw, &command)
	if _, e = s.Execute(ctx, p, command); errorCode(e) != "character_method_action_conflict" {
		t.Fatal("public command borrowed reserved identity", e)
	}
	read, e := s.CharacterMethodIdentityReceipt(ctx, p, project.ID, project.BranchID, plan.InvocationID, input.Action.MessageID)
	if e != nil || read.State != "received" {
		t.Fatal(read, e)
	}
	var docs int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM entity_detail_documents WHERE entity_id=$1`, plan.Source.Character.ID).Scan(&docs); e != nil || docs != 0 {
		t.Fatal("receipt GET executed original command", e, docs)
	}
	var wg sync.WaitGroup
	results := make([]CharacterMethodIdentityReceiptV1, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = s.ExecuteCharacterMethodIdentity(ctx, p, project.ID, input, nil)
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || results[i].State != "applied" {
			t.Fatal("concurrent original action", i, e, results[i])
		}
	}
	if !reflect.DeepEqual(results[0], results[1]) {
		t.Fatal("replay changed durable receipt")
	}
	saved := results[0]
	var versions, commands, actions int
	var used []byte
	var stage string
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM entity_detail_versions WHERE document_id=$1`, input.DocumentID).Scan(&versions); e != nil {
		t.Fatal(e)
	}
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, saved.CommandID).Scan(&commands); e != nil {
		t.Fatal(e)
	}
	if e = s.Pool.QueryRow(ctx, `SELECT used_budget,stage FROM character_method_invocations WHERE invocation_id=$1`, plan.InvocationID).Scan(&used, &stage); e != nil {
		t.Fatal(e)
	}
	var budget domain.CharacterMethodBudgetUsageV1
	json.Unmarshal(used, &budget)
	if versions != 1 || commands != 1 || stage != "identity" || budget.LocalOperations != 1 {
		t.Fatal("save confirmed identity or duplicate consumed budget", versions, commands, stage, budget)
	}
	confirm := domain.CharacterMethodIdentityRequestV1{Action: input.Action, Kind: "identity.confirm", DocumentID: input.DocumentID, ExpectedDocumentRevision: saved.DocumentRevision, VersionID: saved.VersionID, Reason: "人工单独确认当前保存的三字段身份"}
	confirm.Action.MessageID = domain.ID()
	confirm.Action.ExpectedRevision = saved.Revision
	confirm.Action.SourceDigest = saved.SourceDigest
	accepted, e := s.ExecuteCharacterMethodIdentity(ctx, p, project.ID, confirm, nil)
	if e != nil || accepted.State != "applied" || accepted.VersionID != saved.VersionID {
		t.Fatal(accepted, e)
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	record, e := CharacterMethodRecordTx(ctx, tx, p, project.ID, project.BranchID, plan.InvocationID, false)
	tx.Rollback(ctx)
	if e != nil || record.Stage != "direction" || record.Source.Identity == nil || record.Source.Identity.VersionID != saved.VersionID || record.UsedBudget.LocalOperations != 2 {
		t.Fatal("actual confirmed version/ledger missing", record, e)
	}
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM character_method_source_lineage WHERE invocation_id=$1`, plan.InvocationID).Scan(&actions); e != nil || actions != 3 {
		t.Fatal("source history lost", e, actions)
	}
	changed := input
	changed.Reason = "different request with same identity"
	if _, e = s.ReserveCharacterMethodIdentity(ctx, p, project.ID, changed); errorCode(e) != "idempotency_conflict" {
		t.Fatal("same id changed content", e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CharacterMethodIdentityReceipt(ctx, p, project.ID, project.BranchID, plan.InvocationID, input.Action.MessageID); e == nil {
		t.Fatal("revoked actor read durable receipt")
	}
}

func TestCharacterMethodIdentityPublicationFailureRollsBackDomainAndBudget(t *testing.T) {
	s, p, project, plan := characterIdentityFixture(t)
	ctx := context.Background()
	in := characterIdentityRequest(plan)
	if _, e := s.ReserveCharacterMethodIdentity(ctx, p, project.ID, in); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Pool.Exec(ctx, `CREATE FUNCTION character_test_fail_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.state='applied' THEN RAISE EXCEPTION 'synthetic receipt boundary failure'; END IF; RETURN NEW; END $$; CREATE TRIGGER character_test_fail_receipt BEFORE UPDATE ON character_method_actions FOR EACH ROW EXECUTE FUNCTION character_test_fail_receipt()`); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ExecuteCharacterMethodIdentity(ctx, p, project.ID, in, nil); e == nil {
		t.Fatal("injected final publication failure ignored")
	}
	var versions, commands int
	var usage []byte
	if e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM entity_detail_versions WHERE document_id=$1`, in.DocumentID).Scan(&versions); e != nil {
		t.Fatal(e)
	}
	if e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, domain.CharacterMethodDerivedID(in.Action.MessageID, "command", in.Kind)).Scan(&commands); e != nil {
		t.Fatal(e)
	}
	if e := s.Pool.QueryRow(ctx, `SELECT used_budget FROM character_method_invocations WHERE invocation_id=$1`, plan.InvocationID).Scan(&usage); e != nil {
		t.Fatal(e)
	}
	var budget domain.CharacterMethodBudgetUsageV1
	json.Unmarshal(usage, &budget)
	read, e := s.CharacterMethodIdentityReceipt(ctx, p, project.ID, project.BranchID, plan.InvocationID, in.Action.MessageID)
	if e != nil || read.State != "received" || versions != 0 || commands != 0 || budget.LocalOperations != 0 {
		t.Fatal("partial original domain commit or guessed rejection", read, e, versions, commands, budget)
	}
	if _, e = s.Pool.Exec(ctx, `DROP TRIGGER character_test_fail_receipt ON character_method_actions; DROP FUNCTION character_test_fail_receipt()`); e != nil {
		t.Fatal(e)
	}
	final, e := s.ExecuteCharacterMethodIdentity(ctx, p, project.ID, in, nil)
	if e != nil || final.State != "applied" {
		t.Fatal("same original action did not resume after infrastructure repair", final, e)
	}
}

func TestCharacterMethodIdentityStaleSourceRejectsDurablyWithoutReplacement(t *testing.T) {
	s, p, project, plan := characterIdentityFixture(t)
	ctx := context.Background()
	in := characterIdentityRequest(plan)
	if _, e := s.ReserveCharacterMethodIdentity(ctx, p, project.ID, in); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Execute(ctx, p, envelope(p, project, "entity.update", domain.Row{"id": plan.Source.Character.ID, "content": "外部明确修改了原角色描述"}, []string{plan.Source.Character.ID}, map[string]int64{plan.Source.Character.ID: 1})); e != nil {
		t.Fatal(e)
	}
	_, e := s.ExecuteCharacterMethodIdentity(ctx, p, project.ID, in, nil)
	if errorCode(e) != "character_method_source_changed" {
		t.Fatal("changed source accepted", e)
	}
	read, e := s.CharacterMethodIdentityReceipt(ctx, p, project.ID, project.BranchID, plan.InvocationID, in.Action.MessageID)
	if e != nil || read.State != "rejected" || read.Code != "character_method_source_changed" {
		t.Fatal("known rejection left ambiguous", read, e)
	}
	replayed, e := s.ExecuteCharacterMethodIdentity(ctx, p, project.ID, in, nil)
	if e != nil || !reflect.DeepEqual(read, replayed) {
		t.Fatal("rejected action was reposted/replaced", e)
	}
	var count int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM entity_detail_versions WHERE document_id=$1`, in.DocumentID).Scan(&count); e != nil || count != 0 {
		t.Fatal("stale source wrote identity", e, count)
	}
}
