package data

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"orafo/internal/domain"
)

func TestCreativeToolInterruptedIntentReadAndExplicitResume(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	in, e := domain.NormalizeCreativeToolRequest(domain.CreativeToolRequest{OperationID: domain.ID(), Profile: "script-to-animation", Script: "  原剧本\r\n\r\n尾行 \r\n", DurationSeconds: 60})
	if e != nil {
		t.Fatal(e)
	}
	// Simulate an interruption immediately after the atomically committed project
	// and input intent, before preparation has inserted any creative objects.
	pr, e := s.CreateProjectOperation(context.WithValue(ctx, creativeToolCreationIntentKey{}, in), p, in.Title, "blank", domain.CreativeToolDescription(in), in.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	partial, e := s.CreativeToolReceipt(ctx, p, in.OperationID)
	if e != nil || partial.State != "requires_input" || partial.ProjectID != pr.ID || partial.TargetEntityID != domain.CreativeToolDerivedID(in.OperationID, "script") || !reflect.DeepEqual(partial.Request, in) {
		t.Fatal("incomplete recovery intent", partial, e)
	}
	var commands, entities int
	if e = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM commands WHERE project_id=$1),(SELECT count(*) FROM creative_entities WHERE project_id=$1)`, pr.ID).Scan(&commands, &entities); e != nil || commands != 2 || entities != 0 {
		t.Fatal(commands, entities, e)
	}
	if _, e = s.CreativeToolReceipt(ctx, Principal{WorkspaceID: p.WorkspaceID, UserID: domain.ID(), Role: "owner"}, in.OperationID); errorCode(e) != "not_found" {
		t.Fatal("other actor read intent", e)
	}
	changed := in
	changed.Script += "篡改"
	if _, e = s.PrepareCreativeTool(ctx, p, changed); errorCode(e) != "idempotency_conflict" {
		t.Fatal("changed interrupted intent reused", e)
	}
	for i := 0; i < 2; i++ {
		if _, e = s.CreativeToolReceipt(ctx, p, in.OperationID); e != nil {
			t.Fatal(e)
		}
	}
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE project_id=$1`, pr.ID).Scan(&commands); e != nil || commands != 2 {
		t.Fatal("GET resumed a write", commands, e)
	}
	snapBefore, e := s.SnapshotBranch(ctx, p, pr.ID, pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	payload, _ := json.Marshal(in)
	direct := domain.Command{CommandID: domain.CreativeToolDerivedID(in.OperationID, "command:"+p.WorkspaceID+":"+p.UserID), Type: domain.CreativeToolPrepare, SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: creativeEntityIDs(in)}, ExpectedRevisions: map[string]int64{pr.ID: 1, pr.BranchID: 1, domain.String(snapBefore.Brief, "id"): 1}, Payload: payload, CorrelationID: in.OperationID}
	if _, e = s.Execute(ctx, p, direct); errorCode(e) != "lease_required" {
		t.Fatal("generic command bypassed timeline lease", e)
	}
	var afterDirect int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM creative_entities WHERE project_id=$1`, pr.ID).Scan(&afterDirect); e != nil || afterDirect != 0 {
		t.Fatal("rejected command left partial graph", afterDirect, e)
	}
	ready, e := s.PrepareCreativeTool(ctx, p, in)
	if e != nil || ready.State != "prepared" || ready.ProjectID != pr.ID {
		t.Fatal("explicit original-ID resume failed", ready, e)
	}
	snap, e := s.SnapshotBranch(ctx, p, pr.ID, pr.BranchID)
	if e != nil || len(snap.Clips) != 12 || len(snap.Scripts) != 1 {
		t.Fatal(len(snap.Clips), len(snap.Scripts), e)
	}
	var leases, clients, runs int
	if e = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM edit_leases WHERE project_id=$1 AND holder_user_id IS NOT NULL AND expires_at>clock_timestamp()),(SELECT count(*) FROM collaboration_clients WHERE project_id=$1),(SELECT count(*) FROM runtime_runs WHERE project_id=$1::text)`, pr.ID).Scan(&leases, &clients, &runs); e != nil || leases != 0 || clients != 0 || runs != 0 {
		t.Fatal("preparation left active editor or started model", leases, clients, runs, e)
	}
	// Ordinary creation does not receive the opt-in metadata hook.
	plain, e := s.CreateProject(ctx, p, "普通工程", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE project_id=$1`, plain.ID).Scan(&commands); e != nil || commands != 1 {
		t.Fatal("ordinary creation changed", commands, e)
	}
}
