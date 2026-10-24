package data

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func TestDramaMemoryGuardInvalidationAndSoftCurrentSource(t *testing.T) {
	p := Principal{UserID: domain.ID(), WorkspaceID: domain.ID()}
	project, branch, target, memory := domain.ID(), domain.ID(), domain.ID(), domain.ID()
	digest, scopeDigest := strings.Repeat("a", 64), strings.Repeat("b", 64)
	binding := domain.Row{"memorySelections": []any{domain.Row{"schemaVersion": 1, "pin": domain.Row{"id": domain.ID(), "digest": digest}, "scopeDigest": scopeDigest, "entries": []any{domain.Row{"memoryId": memory, "revision": 1, "valueSHA256": Hash("original lesson")}}}}}
	retrieval := domain.Row{"digest": digest, "scopeDigest": scopeDigest, "state": "ready", "scope": domain.Row{"branchId": branch, "entityIds": []string{target}}, "selected": []any{domain.Row{"id": memory, "revision": 1, "value": "original lesson"}}}
	c := domain.Row{"schemaVersion": 1, "role": "lesson", "branchId": branch, "entityIds": []string{target}, "sourcePins": []any{}, "storyScope": nil, "validUntil": nil}
	for name, mutate := range map[string]func(domain.Row, domain.Row, domain.Row){
		"ready":       func(_ domain.Row, _ domain.Row, _ domain.Row) {},
		"deleted":     func(b domain.Row, _ domain.Row, _ domain.Row) { b["memoryPayloadDeleted"] = true },
		"invalidated": func(b domain.Row, _ domain.Row, _ domain.Row) { b["memoryInvalidated"] = true },
		"cross branch": func(_ domain.Row, r domain.Row, _ domain.Row) {
			r["scope"] = domain.Row{"branchId": domain.ID(), "entityIds": []string{target}}
		},
		"mandatory source": func(_ domain.Row, _ domain.Row, c domain.Row) {
			c["sourcePins"] = []any{domain.Row{"kind": "brief-constraint"}}
		},
		"expired":      func(_ domain.Row, _ domain.Row, c domain.Row) { c["validUntil"] = time.Now().Add(-time.Hour) },
		"cross target": func(_ domain.Row, _ domain.Row, c domain.Row) { c["entityIds"] = []string{domain.ID()} },
	} {
		t.Run(name, func(t *testing.T) {
			clone := func(v domain.Row) domain.Row {
				var out domain.Row
				_ = json.Unmarshal(marshalJSON(v), &out)
				return out
			}
			b, r, cc := clone(binding), clone(retrieval), clone(c)
			mutate(b, r, cc)
			tx := &dramaAdoptionTestTx{rows: []pgx.Row{dramaAdoptionValues(json.RawMessage(marshalJSON(r)), false), dramaAdoptionValues(int64(1), "lesson", "confirmed", "original lesson", json.RawMessage(marshalJSON(cc)))}}
			e := validateDramaMemoryGuardTx(context.Background(), tx, p, project, branch, target, marshalJSON(b))
			if name == "ready" && e != nil || name != "ready" && e == nil {
				t.Fatal(name, e)
			}
			if (name == "deleted" || name == "invalidated") && len(tx.statements) != 0 {
				t.Fatal("tombstone read raw memory")
			}
		})
	}
}

// This exercises original canonical adoption on PG, not model generation. The
// Runtime purge is independently exercised by the harness PG tests; here its
// persisted tombstone is the input to the data read/adopt boundary.
func TestDramaMemoryGuardPGOriginalAdoptionAndForgottenHistory(t *testing.T) {
	f := newDirectorPGFixture(t)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := f.s.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	memory, pin := domain.ID(), domain.ID()
	digest, scopeDigest := Hash("retrieval identity"), Hash("original memory set")
	value := "MEMORY_PRIVATE_MARKER"
	contextValue := domain.Row{"schemaVersion": 1, "role": "lesson", "branchId": f.project.BranchID, "entityIds": []string{f.entity}, "sourcePins": []any{}, "storyScope": nil}
	selection := []any{domain.Row{"schemaVersion": 1, "pin": domain.Row{"id": pin, "digest": digest}, "scopeDigest": scopeDigest, "entries": []any{domain.Row{"memoryId": memory, "revision": 1, "valueSHA256": Hash(value)}}}}
	retrieval := domain.Row{"digest": digest, "scopeDigest": scopeDigest, "state": "ready", "scope": domain.Row{"branchId": f.project.BranchID, "entityIds": []string{f.entity}}, "selected": []any{domain.Row{"id": memory, "revision": 1, "value": value}}}
	exec(`INSERT INTO runtime_memories(id,workspace_id,project_id,actor_id,kind,predicate,value,source,status,context) VALUES($1,$2,$3,$4,'lesson','tone',$5,'author','confirmed',$6)`, memory, f.p.WorkspaceID, f.project.ID, f.p.UserID, value, marshalJSON(contextValue))
	exec(`INSERT INTO runtime_memory_retrievals(id,workspace_id,project_id,actor_id,branch_id,request_hash,payload,memory_ids) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, pin, f.p.WorkspaceID, f.project.ID, f.p.UserID, f.project.BranchID, digest, marshalJSON(retrieval), marshalJSON([]string{memory}))
	exec(`UPDATE drama_agent_task_bindings SET binding=jsonb_set(binding,'{memorySelections}',$2) WHERE task_id=$1`, f.task, marshalJSON(selection))
	reset := func() {
		exec(`UPDATE runtime_memories SET revision=1,status='confirmed',context=$2 WHERE id=$1`, memory, marshalJSON(contextValue))
		exec(`UPDATE drama_agent_task_bindings SET binding=binding-'memoryInvalidated' WHERE task_id=$1`, f.task)
	}
	for _, test := range []struct {
		name   string
		mutate func()
	}{
		{"invalidated", func() {
			exec(`UPDATE drama_agent_task_bindings SET binding=jsonb_set(binding,'{memoryInvalidated}','true') WHERE task_id=$1`, f.task)
		}},
		{"disabled", func() { exec(`UPDATE runtime_memories SET status='disabled' WHERE id=$1`, memory) }},
		{"revision", func() { exec(`UPDATE runtime_memories SET revision=2 WHERE id=$1`, memory) }},
		{"expired", func() {
			c := domain.Row{}
			for k, v := range contextValue {
				c[k] = v
			}
			c["validUntil"] = time.Now().Add(-time.Hour)
			exec(`UPDATE runtime_memories SET context=$2 WHERE id=$1`, memory, marshalJSON(c))
		}},
		{"soft_scope", func() {
			c := domain.Row{}
			for k, v := range contextValue {
				c[k] = v
			}
			c["entityIds"] = []string{domain.ID()}
			exec(`UPDATE runtime_memories SET context=$2 WHERE id=$1`, memory, marshalJSON(c))
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			reset()
			test.mutate()
			before := f.state(t)
			if _, err := f.s.AdoptDramaDirectorCandidate(ctx, f.p, f.project.ID, f.plan, f.artifact, f.request); err == nil || !strings.HasPrefix(errorCode(err), "drama_memory_") {
				t.Fatal("stale memory adopted", err)
			}
			if after := f.state(t); after != before {
				t.Fatal("rejected adoption wrote canonical or command")
			}
		})
	}
	reset()
	result, err := f.s.AdoptDramaDirectorCandidate(ctx, f.p, f.project.ID, f.plan, f.artifact, f.request)
	if err != nil || len(result.Changes) == 0 {
		t.Fatal("valid original adoption", result, err)
	}
	before, err := f.s.SnapshotBranch(ctx, f.p, f.project.ID, f.project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	var storedBefore string
	if err = f.s.Pool.QueryRow(ctx, `SELECT jsonb_build_array(a.request,a.command,a.result,c.payload,c.result,c.changes)::text FROM drama_director_adoptions a JOIN commands c ON c.id=a.command_id WHERE a.command_id=$1`, f.request.CommandID).Scan(&storedBefore); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE drama_agent_task_bindings SET binding=(binding||'{"memoryInvalidated":true,"memoryPayloadDeleted":true}') WHERE task_id=$1`, f.task)
	exec(`UPDATE production_artifacts SET report='{"payloadDeleted":true,"memoryPayloadDeleted":true}' WHERE id=$1`, f.artifact)
	exec(`UPDATE runtime_memories SET status='deleted',value='',source='[deleted]',revision=revision+1 WHERE id=$1`, memory)
	history, err := f.s.ReadDramaDirectorCandidate(ctx, f.p, f.project.ID, f.plan, f.artifact)
	if err != nil || !history.MemoryPayloadDeleted || history.Adoption == nil || history.Adoption.CommandID != result.CommandID || history.TaskID != f.task || history.RunID != f.run || history.SourceEntityID != f.entity || len(history.Adoption.Result.Changes) != 0 || len(history.Shots) != 0 {
		t.Fatal("forgotten origin metadata", history, err)
	}
	recovered, err := f.s.ReadDramaDirectorAdoption(ctx, f.p, f.project.ID, f.plan, f.artifact, f.request.CommandID)
	if err != nil || recovered.CommandID != result.CommandID || recovered.EventID != result.EventID || len(recovered.Changes) != 0 {
		t.Fatal("forgotten original receipt projection", recovered, err)
	}
	after, err := f.s.SnapshotBranch(ctx, f.p, f.project.ID, f.project.BranchID)
	if err != nil || string(marshalJSON(after)) != string(marshalJSON(before)) {
		t.Fatal("forget changed adopted canonical", err)
	}
	var storedAfter string
	if err = f.s.Pool.QueryRow(ctx, `SELECT jsonb_build_array(a.request,a.command,a.result,c.payload,c.result,c.changes)::text FROM drama_director_adoptions a JOIN commands c ON c.id=a.command_id WHERE a.command_id=$1`, f.request.CommandID).Scan(&storedAfter); err != nil || storedAfter != storedBefore {
		t.Fatal("forget rewrote stored original adoption receipt", err)
	}
}
