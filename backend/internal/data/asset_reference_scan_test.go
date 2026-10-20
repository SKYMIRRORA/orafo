package data

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/domain"
)

// These are real PostgreSQL metadata/history tests. They do not inspect or
// delete object bytes and do not claim provider/physical storage GC coverage.
func referenceScanRead(t *testing.T, s *Store, p Principal, project string, limits ...domain.AssetReferenceScanLimits) domain.AssetReferenceScanResult {
	t.Helper()
	budget := domain.DefaultAssetReferenceScanLimits()
	if len(limits) > 0 {
		budget = limits[0]
	}
	v, e := s.AssetReferenceScan(context.Background(), p, project, budget)
	if e != nil {
		t.Fatal(e)
	}
	if v.Complete || v.ReclaimableOriginalBytes != nil || v.PhysicalClosure != "not-authorized" || v.SchemaCoverage != "not-scanned" || v.Reclaimability != "not-determined" {
		t.Fatalf("scope exaggerated: %+v", v)
	}
	return v
}
func referenceScanEvidence(v domain.AssetReferenceScanResult, asset, table, record, path string) bool {
	for _, a := range v.Assets {
		if a.AssetID != asset {
			continue
		}
		for _, e := range a.Evidence {
			if e.Table == table && (record == "" || e.RecordID == record) && strings.Contains(e.Path, path) {
				return true
			}
		}
	}
	return false
}
func referenceScanPart(v domain.AssetReferenceScanResult, kind string) domain.AssetReferenceCoveragePart {
	for _, p := range v.Coverage {
		if p.Kind == kind {
			return p
		}
	}
	return domain.AssetReferenceCoveragePart{}
}
func referenceScanIssue(v domain.AssetReferenceScanResult, code string) bool {
	for _, i := range v.Issues {
		if i.Code == code {
			return true
		}
	}
	return false
}
func referenceJSON(v any) []byte { b, _ := json.Marshal(v); return b }
func referenceCheckpoint(t *testing.T, s *Store, p Principal, pr domain.Project, snapshot []byte) string {
	t.Helper()
	id := domain.ID()
	_, e := s.Pool.Exec(context.Background(), `INSERT INTO checkpoints(id,workspace_id,project_id,branch_id,name,project_revision,snapshot,created_by) VALUES($1,$2,$3,$4,'fixed history',1,$5,$6)`, id, p.WorkspaceID, pr.ID, pr.BranchID, snapshot, p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	return id
}
func referenceStoredCommand(t *testing.T, s *Store, p Principal, pr domain.Project, changes []byte) string {
	t.Helper()
	id := domain.ID()
	_, e := s.Pool.Exec(context.Background(), `INSERT INTO commands(id,workspace_id,project_id,branch_id,actor_id,type,request_hash,payload,result,changes,correlation_id) VALUES($1,$2,$3,$4,$5,'diagnostic.legacy-fixture',$6,'{}','{}',$7,'history-test')`, id, p.WorkspaceID, pr.ID, pr.BranchID, p.UserID, Hash(id), changes)
	if e != nil {
		t.Fatal(e)
	}
	return id
}
func TestAssetReferenceScanRealSnapshotsAllBranchesAndUndo(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	a, take, entity := assetSearchImport(t, s, p, pr, "", "history-original.png", "image/png")
	clip := impactClip(t, s, p, pr, entity, take, 0)
	// An original with no Take or timeline usage is still in the real project snapshot.
	unused := domain.ID()
	if _, e := s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) VALUES($1,$2,$3,'unused-owned.png','image/png',17,$4,'fixture/unused')`, unused, p.WorkspaceID, pr.ID, Hash("unused")); e != nil {
		t.Fatal(e)
	}
	for _, k := range []string{"checkpoint.create", "review.openRound"} {
		body := domain.Row{"name": "保护快照"}
		if k == "review.openRound" {
			body = domain.Row{"title": "固定评审"}
		}
		if _, e := s.Execute(ctx, p, envelope(p, pr, k, body, nil, nil)); e != nil {
			t.Fatal(e)
		}
	}
	fork, _ := forkFixture(t, s, p, pr)
	deleted := envelope(p, pr, "clip.delete", domain.Row{"id": clip}, []string{entity}, map[string]int64{clip: 1})
	if _, e := executeWithEditLeases(t, s, ctx, p, deleted); e != nil {
		t.Fatal(e)
	}
	v := referenceScanRead(t, s, p, pr.ID)
	for _, table := range []string{"assets", "takes", "branches", "checkpoints", "review_rounds", "commands"} {
		if !referenceScanEvidence(v, a, table, "", "") {
			t.Fatalf("missing %s evidence for original", table)
		}
	}
	if !referenceScanEvidence(v, unused, "checkpoints", "", "/snapshot/assets/") {
		t.Fatal("unplaced original omitted from historical inventory")
	}
	if !referenceScanEvidence(v, a, "commands", deleted.CommandID, "/before/take_id") {
		t.Fatal("deleted clip before-row lost")
	}
	otherBranch := false
	for _, item := range v.Assets {
		for _, e := range item.Evidence {
			if e.BranchID == fork.Project.BranchID {
				otherBranch = true
			}
		}
	}
	if !otherBranch {
		t.Fatal("current-branch-only scan")
	}
	if _, e := executeWithEditLeases(t, s, ctx, p, envelope(p, pr, "command.undo", domain.Row{"commandId": deleted.CommandID}, []string{entity}, nil)); e != nil {
		t.Fatal(e)
	}
	v = referenceScanRead(t, s, p, pr.ID)
	if !referenceScanEvidence(v, a, "commands", deleted.CommandID, "/before/take_id") || !referenceScanEvidence(v, a, "clips", clip, "/take_id") {
		t.Fatal("undone command or restored clip was skipped")
	}
	if referenceScanPart(v, "command_change_asset_take_clip_rows").Status != "incomplete" {
		t.Fatal("other command resource fields silently claimed complete")
	}
}
func TestAssetReferenceScanHistoricalTakeSnakeCamelAndMoreThanFiftyCommands(t *testing.T) {
	s, p, pr := fixture(t)
	a, _, _ := assetSearchImport(t, s, p, pr, "", "legacy-source.wav", "audio/wav")
	oldTake, clip := domain.ID(), domain.ID()
	for _, snake := range []bool{true, false} {
		assetKey, takeKey := "assetId", "takeId"
		if snake {
			assetKey, takeKey = "asset_id", "take_id"
		}
		changes := []domain.Change{{ResourceType: "clip", ResourceID: clip, Before: domain.Row{"id": clip, "kind": "media", takeKey: oldTake}, After: nil}, {ResourceType: "take", ResourceID: oldTake, Before: domain.Row{"id": oldTake, assetKey: a}, After: nil}}
		id := referenceStoredCommand(t, s, p, pr, referenceJSON(changes))
		// Ensure the target sits outside the application's recent-history window.
		for i := 0; i < 55; i++ {
			referenceStoredCommand(t, s, p, pr, []byte("[]"))
		}
		v := referenceScanRead(t, s, p, pr.ID)
		if !referenceScanEvidence(v, a, "commands", id, "/changes/0/before/"+takeKey) || !referenceScanEvidence(v, a, "commands", id, "/changes/1/before/"+assetKey) {
			t.Fatalf("missing historic-only %v shape", snake)
		}
	}
}
func TestAssetReferenceScanAllExportStatesSnapshotInputsAndOutput(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	a, _, _ := assetSearchImport(t, s, p, pr, "", "fixed-input.png", "image/png")
	out, _, _ := assetSearchImport(t, s, p, pr, "", "fixed-output.wav", "audio/wav")
	snap, e := s.Snapshot(ctx, p, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	ids := map[string]string{}
	for _, state := range []string{"queued", "running", "failed", "cancelled", "succeeded"} {
		id := domain.ID()
		ids[state] = id
		if _, e = s.Pool.Exec(ctx, `INSERT INTO media_exports(id,workspace_id,project_id,actor_id,request_hash,snapshot,options,state,asset_id) VALUES($1,$2,$3,$4,$5,$6,'{}',$7,$8)`, id, p.WorkspaceID, pr.ID, p.UserID, Hash(id), referenceJSON(snap), state, out); e != nil {
			t.Fatal(e)
		}
	}
	v := referenceScanRead(t, s, p, pr.ID)
	for state, id := range ids {
		if !referenceScanEvidence(v, a, "media_exports", id, "/snapshot/assets/") || !referenceScanEvidence(v, out, "media_exports", id, "/asset_id") {
			t.Fatalf("state %s lost fixed input/output", state)
		}
	}
	if referenceScanPart(v, "accepted_render_options_and_reports").Status != "not-scanned" {
		t.Fatal("plan/report coverage fabricated")
	}
}
func TestAssetReferenceScanReadOnlyScopedAndNoStorageFacts(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	a, _, _ := assetSearchImport(t, s, p, pr, "", "same-sha.png", "image/png")
	other, e := s.CreateProject(ctx, p, "另一项目", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	foreign, _, _ := assetSearchImport(t, s, p, other, "", "same-sha.png", "image/png")
	// Same bytes across project rows do not imply physical closure or expose the other owner.
	before := assetSearchReadState(t, s, p, pr)
	cfg := s.Pool.Config()
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	reader, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer reader.Close()
	v := referenceScanRead(t, &Store{Pool: reader}, p, pr.ID)
	if len(v.Assets) != 1 || v.Assets[0].AssetID != a || !bytes.Equal(before, assetSearchReadState(t, s, p, pr)) {
		t.Fatal("diagnostic mutated state or crossed project")
	}
	raw := string(referenceJSON(v))
	for _, secret := range []string{foreign, other.ID, "storage_key", "storageKey", "search-data-fixture", "request_hash", `"payload":`} {
		if strings.Contains(raw, secret) {
			t.Fatalf("extra data escaped: %s", secret)
		}
	}
	viewer := collabMember(t, s, p, "viewer")
	referenceScanRead(t, s, viewer, pr.ID)
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, viewer.UserID); e != nil {
		t.Fatal(e)
	}
	if got, e := s.AssetReferenceScan(ctx, viewer, pr.ID, domain.DefaultAssetReferenceScanLimits()); errorCode(e) != "forbidden" || !reflect.DeepEqual(got, domain.AssetReferenceScanResult{}) {
		t.Fatalf("revoked result escaped: %v %+v", e, got)
	}
}
func TestAssetReferenceScanMalformedHistoryAndEveryBudgetExplicit(t *testing.T) {
	s, p, pr := fixture(t)
	a, _, _ := assetSearchImport(t, s, p, pr, "", "bounded.png", "image/png")
	bad := referenceCheckpoint(t, s, p, pr, []byte(`{"assets":null}`))
	unknown := referenceStoredCommand(t, s, p, pr, []byte(`[ {"resourceType":"future-resource","resourceId":"00000000-0000-0000-0000-000000000001","before":null,"after":{"assetId":"00000000-0000-0000-0000-000000000002"}} ]`))
	v := referenceScanRead(t, s, p, pr.ID)
	if !referenceScanIssue(v, "invalid_snapshot_inventory") || !referenceScanIssue(v, "resource_not_scanned") {
		t.Fatal("broken/unknown history hid coverage loss")
	}
	for _, tc := range []struct {
		name, code string
		set        func(*domain.AssetReferenceScanLimits)
	}{
		{"records", "record_limit", func(v *domain.AssetReferenceScanLimits) { v.Records = 1 }},
		{"bytes", "byte_limit", func(v *domain.AssetReferenceScanLimits) { v.Bytes = 1 }},
		{"record-bytes", "record_byte_limit", func(v *domain.AssetReferenceScanLimits) { v.RecordBytes = 1 }},
		{"references", "reference_limit", func(v *domain.AssetReferenceScanLimits) { v.References = 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			limits := domain.DefaultAssetReferenceScanLimits()
			tc.set(&limits)
			v := referenceScanRead(t, s, p, pr.ID, limits)
			if !referenceScanIssue(v, tc.code) {
				t.Fatalf("budget silent: %+v", v)
			}
		})
	}
	// Damaged content identity still adds a positive keep edge; it is not dropped.
	identity := referenceCheckpoint(t, s, p, pr, referenceJSON(domain.Row{"project": domain.Row{"id": pr.ID}, "assets": []domain.Row{{"id": a, "sha256": Hash("different"), "size": 17}}}))
	v = referenceScanRead(t, s, p, pr.ID)
	if !referenceScanIssue(v, "content_identity_mismatch") || !referenceScanEvidence(v, a, "checkpoints", identity, "/assets/0/id") {
		t.Fatal("identity conflict lost positive reference")
	}
	_ = bad
	_ = unknown
}
func referenceBlockedReader(t *testing.T, s *Store, p Principal, pr domain.Project, whileBlocked func(), wantFailure bool) {
	t.Helper()
	ctx := context.Background()
	cfg := s.Pool.Config()
	cfg.MaxConns = 1
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	conn, e := pool.Acquire(ctx)
	if e != nil {
		t.Fatal(e)
	}
	pid := conn.Conn().PgConn().PID()
	conn.Release()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `LOCK TABLE clips IN ACCESS EXCLUSIVE MODE`); e != nil {
		t.Fatal(e)
	}
	type reply struct {
		v domain.AssetReferenceScanResult
		e error
	}
	done := make(chan reply, 1)
	go func() {
		v, e := (&Store{Pool: pool}).AssetReferenceScan(ctx, p, pr.ID, domain.DefaultAssetReferenceScanLimits())
		done <- reply{v, e}
	}()
	locked := false
	until := time.Now().Add(3 * time.Second)
	for time.Now().Before(until) {
		if e = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid=$1 AND wait_event_type='Lock' AND query LIKE '%FROM clips WHERE%')`, pid).Scan(&locked); e != nil {
			t.Fatal(e)
		}
		if locked {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !locked {
		t.Fatal("reader did not reach controlled post-snapshot query")
	}
	whileBlocked()
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	select {
	case r := <-done:
		if wantFailure {
			if errorCode(r.e) != "forbidden" || !reflect.DeepEqual(r.v, domain.AssetReferenceScanResult{}) {
				t.Fatalf("revoked result leaked: %v %+v", r.e, r.v)
			}
		} else {
			if r.e != nil {
				t.Fatal(r.e)
			}
			for _, a := range r.v.Assets {
				for _, proof := range a.Evidence {
					if proof.Table == "checkpoints" {
						t.Fatal("cross-transaction snapshot mixed new history")
					}
				}
			}
		}
	case <-time.After(9 * time.Second):
		t.Fatal("read did not complete")
	}
}
func TestAssetReferenceScanConcurrentRevocationAndMVCC(t *testing.T) {
	for _, revoke := range []bool{false, true} {
		t.Run(fmt.Sprint(revoke), func(t *testing.T) {
			s, p, pr := fixture(t)
			a, _, _ := assetSearchImport(t, s, p, pr, "", "race.png", "image/png")
			reader := p
			if revoke {
				reader = collabMember(t, s, p, "viewer")
			}
			checkpoint := ""
			referenceBlockedReader(t, s, reader, pr, func() {
				if revoke {
					if _, e := s.Pool.Exec(context.Background(), `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, reader.UserID); e != nil {
						t.Fatal(e)
					}
				} else {
					checkpoint = referenceCheckpoint(t, s, p, pr, referenceJSON(domain.Row{"project": domain.Row{"id": pr.ID}, "assets": []domain.Row{{"id": a}}}))
				}
			}, revoke)
			if !revoke {
				v := referenceScanRead(t, s, p, pr.ID)
				if !referenceScanEvidence(v, a, "checkpoints", checkpoint, "/assets/0/id") {
					t.Fatal("new scan did not see committed history")
				}
			}
		})
	}
}
func TestAssetReferenceScanQueryFailureDiscardsPartialResult(t *testing.T) {
	s, p, pr := fixture(t)
	assetSearchImport(t, s, p, pr, "", "failure.png", "image/png")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	v, e := s.AssetReferenceScan(ctx, p, pr.ID, domain.DefaultAssetReferenceScanLimits())
	if errorCode(e) != "asset_reference_scan_unavailable" || !reflect.DeepEqual(v, domain.AssetReferenceScanResult{}) {
		t.Fatal("cancel returned partial success")
	}
	// A real SQL error after ownership was read also discards all partial output.
	if _, e = s.Pool.Exec(context.Background(), `ALTER TABLE clips RENAME TO unavailable_clips`); e != nil {
		t.Fatal(e)
	}
	v, e = s.AssetReferenceScan(context.Background(), p, pr.ID, domain.DefaultAssetReferenceScanLimits())
	if errorCode(e) != "asset_reference_scan_unavailable" || !reflect.DeepEqual(v, domain.AssetReferenceScanResult{}) {
		t.Fatalf("SQL failure returned partial data: %v %+v", e, v)
	}
}

func TestAssetReferenceScanBranchLogicalNamespaceAndBaseScope(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	a, take, entity := assetSearchImport(t, s, p, pr, "", "first.png", "image/png")
	b, _, _ := assetSearchImport(t, s, p, pr, "", "second.png", "image/png")
	impactClip(t, s, p, pr, entity, take, 0)
	first, _ := forkFixture(t, s, p, pr)
	second, _ := forkFixture(t, s, p, pr)
	clip := domain.ID()
	state := func(asset string, includeTake bool) BranchState {
		objects := map[string]BranchObject{"clip/" + clip: {ResourceType: "clip", LogicalID: clip, ResourceID: domain.ID(), Revision: 1, Data: domain.Row{"kind": "media", "take_id": take}}}
		if includeTake {
			objects["take/"+take] = BranchObject{ResourceType: "take", LogicalID: take, ResourceID: domain.ID(), Revision: 1, Data: domain.Row{"asset_id": asset}}
		}
		return BranchState{BranchID: pr.BranchID, HeadRevision: 1, Objects: objects}
	}
	write := func(branch string, st BranchState) {
		t.Helper()
		if _, e := s.Pool.Exec(ctx, `UPDATE branches SET base_branch_id=$2,base_head_revision=1,base_snapshot=$3 WHERE id=$1`, branch, pr.BranchID, referenceJSON(st)); e != nil {
			t.Fatal(e)
		}
	}
	write(first.Project.BranchID, state(a, true))
	write(second.Project.BranchID, state(b, true))
	v := referenceScanRead(t, s, p, pr.ID)
	clipPath := "/objects/clip~1" + clip + "/data/take_id"
	if !referenceScanEvidence(v, a, "branches", first.Project.BranchID, clipPath) || !referenceScanEvidence(v, b, "branches", second.Project.BranchID, clipPath) || referenceScanEvidence(v, b, "branches", first.Project.BranchID, clipPath) || referenceScanEvidence(v, a, "branches", second.Project.BranchID, clipPath) {
		t.Fatal("branch logical identifiers crossed frozen state namespaces")
	}
	if referenceScanPart(v, "branch_snapshot_inventory").Status != "complete" {
		t.Fatal("valid take/clip-only branch state not complete")
	}
	// A missing logical take in one frozen state cannot be filled by current or
	// another branch's same-ID take, even though either points to an owned asset.
	write(first.Project.BranchID, state(a, false))
	v = referenceScanRead(t, s, p, pr.ID)
	if !referenceScanIssue(v, "take_outside_scanned_inventory") || referenceScanEvidence(v, a, "branches", first.Project.BranchID, clipPath) || referenceScanEvidence(v, b, "branches", first.Project.BranchID, clipPath) {
		t.Fatal("branch history gap silently resolved from unrelated state")
	}
	other, e := s.CreateProject(ctx, p, "foreign base", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE branches SET base_branch_id=$2 WHERE id=$1`, first.Project.BranchID, other.BranchID); e != nil {
		t.Fatal(e)
	}
	v = referenceScanRead(t, s, p, pr.ID)
	if !referenceScanIssue(v, "branch_state_scope_mismatch") || strings.Contains(string(referenceJSON(v)), other.ID) || strings.Contains(string(referenceJSON(v)), other.BranchID) {
		t.Fatal("foreign branch scope accepted or leaked")
	}
}

func TestAssetReferenceScanDamagedSnapshotInventoriesAndWorkspace(t *testing.T) {
	s, p, pr := fixture(t)
	a, _, _ := assetSearchImport(t, s, p, pr, "", "scope.png", "image/png")
	for _, field := range []string{"assets", "takes", "clips"} {
		referenceCheckpoint(t, s, p, pr, referenceJSON(domain.Row{"project": domain.Row{"id": pr.ID}, "assets": []any{}, field: []any{nil}}))
	}
	foreign := referenceCheckpoint(t, s, p, pr, referenceJSON(domain.Row{"project": domain.Row{"id": pr.ID, "workspaceId": domain.ID()}, "assets": []domain.Row{{"id": a}}}))
	v := referenceScanRead(t, s, p, pr.ID)
	if referenceScanPart(v, "checkpoint_snapshot_inventory").Status != "incomplete" || !referenceScanIssue(v, "invalid_row") || !referenceScanIssue(v, "scope_mismatch") || referenceScanEvidence(v, a, "checkpoints", foreign, "") {
		t.Fatal("damaged snapshot incorrectly complete or foreign evidence emitted")
	}
}
