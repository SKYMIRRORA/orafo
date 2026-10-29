package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/domain"
)

func dramaAdoptionTestID(name string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("drama-adoption-test:"+name)).String()
}
func dramaAdoptionTestDocument() domain.ScriptDocument {
	scene, heading, action, empty, keep := dramaAdoptionTestID("scene"), dramaAdoptionTestID("heading"), dramaAdoptionTestID("action"), dramaAdoptionTestID("empty"), dramaAdoptionTestID("keep")
	return domain.ScriptDocument{SchemaVersion: 1, Blocks: []domain.ScriptBlock{
		{ID: heading, Kind: "scene", SceneID: scene, Text: "内景·旧书房", ContentRevision: 1},
		{ID: action, Kind: "action", SceneID: scene, Text: "她想到一个秘密。", ContentRevision: 3, Lineage: []string{dramaAdoptionTestID("ancestor")}},
		{ID: empty, Kind: "action", SceneID: scene, Text: "", ContentRevision: 1},
		{ID: keep, Kind: "raw", Text: "保留这句原稿。", ContentRevision: 2, Lineage: []string{dramaAdoptionTestID("keep-ancestor")}},
	}, Scenes: []domain.ScriptScene{{ID: scene, HeadingBlockID: heading, Number: "03"}}, Requirements: []domain.ScriptRequirement{{ID: dramaAdoptionTestID("requirement"), Revision: 1, Text: "保留原意", Disposition: "active", Anchor: domain.ScriptAnchor{BlockID: keep, BlockContentRevision: 2, ScriptRevision: 7, Start: 0, End: 1, OffsetUnit: "unicode_scalar", Quote: "保", SHA256: domain.ScriptHash("保")}}}, RetiredBlockIDs: []string{dramaAdoptionTestID("old-retired")}}
}

func TestDramaAdoptionCanonicalPatchPreservesFullDocument(t *testing.T) {
	base := dramaAdoptionTestDocument()
	before, _ := json.Marshal(base)
	patch := dramaAdoptionPayload{Mode: "patch", Patches: []dramaAdoptionPatch{{Op: "replace_block", BlockID: base.Blocks[1].ID, ExpectedContentRevision: 7, NewBlocks: []dramaAdoptionBlock{{BlockID: base.Blocks[1].ID, Kind: "action", SceneID: base.Scenes[0].ID, Text: "她停下手，盯住破损的信封。"}}}, {Op: "insert_after", BlockID: base.Blocks[3].ID, ExpectedContentRevision: 7, NewBlocks: []dramaAdoptionBlock{{BlockID: "inserted-reaction", Kind: "action", SceneID: "unassigned-scene", Text: "门外传来轻响。"}}}}}
	a, view, err := applyDramaAdoptionPatches(base, patch, dramaAdoptionTestID("artifact"), 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Blocks) != 5 || len(view) != 4 {
		t.Fatal("canonical empty block or projected coverage lost")
	}
	for _, i := range []int{0, 2, 3} {
		if !reflect.DeepEqual(a.Blocks[i], base.Blocks[i]) {
			t.Fatalf("unmodified canonical block changed: %d", i)
		}
	}
	if !reflect.DeepEqual(a.Scenes, base.Scenes) || !reflect.DeepEqual(a.Requirements, base.Requirements) || !reflect.DeepEqual(a.RetiredBlockIDs, base.RetiredBlockIDs) || !reflect.DeepEqual(a.Blocks[1].Lineage, base.Blocks[1].Lineage) {
		t.Fatal("canonical metadata overwritten by review projection")
	}
	if a.Blocks[1].ContentRevision != 3 {
		t.Fatal("content revision belongs to original script.save")
	}
	if !domain.ValidID(a.Blocks[4].ID) || view[3].BlockID != "inserted-reaction" {
		t.Fatal("new canonical ID must be stable UUID while original model identity remains reviewable")
	}
	again, _, err := applyDramaAdoptionPatches(base, patch, dramaAdoptionTestID("artifact"), 7)
	if err != nil || !reflect.DeepEqual(a, again) {
		t.Fatal("mapping is not deterministic", err)
	}
	after, _ := json.Marshal(base)
	if string(before) != string(after) {
		t.Fatal("compiler mutated original document")
	}
}

func TestDramaAdoptionPatchRejectsConflictsAndUnboundReferences(t *testing.T) {
	base := dramaAdoptionTestDocument()
	target := base.Blocks[1].ID
	one := dramaAdoptionPatch{Op: "replace_block", BlockID: target, ExpectedContentRevision: 7, NewBlocks: []dramaAdoptionBlock{{BlockID: target, Kind: "action", SceneID: base.Scenes[0].ID, Text: "只改这一句。"}}}
	for name, mutate := range map[string]func(*dramaAdoptionPayload){
		"stale revision":            func(p *dramaAdoptionPayload) { p.Patches[0].ExpectedContentRevision = 6 },
		"unknown target":            func(p *dramaAdoptionPayload) { p.Patches[0].BlockID = "missing" },
		"empty canonical target":    func(p *dramaAdoptionPayload) { p.Patches[0].BlockID = base.Blocks[2].ID },
		"duplicate target":          func(p *dramaAdoptionPayload) { p.Patches = append(p.Patches, p.Patches[0]) },
		"overwrite unrelated block": func(p *dramaAdoptionPayload) { p.Patches[0].NewBlocks[0].BlockID = base.Blocks[3].ID },
		"unknown scene":             func(p *dramaAdoptionPayload) { p.Patches[0].NewBlocks[0].SceneID = "new-scene" },
		"unknown speaker":           func(p *dramaAdoptionPayload) { v := "invented-speaker"; p.Patches[0].NewBlocks[0].SpeakerID = &v },
		"retire with replacement":   func(p *dramaAdoptionPayload) { p.Patches[0].Op = "retire_block" },
		"unsupported operation":     func(p *dramaAdoptionPayload) { p.Patches[0].Op = "rewrite_everything" },
	} {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(dramaAdoptionPayload{Mode: "patch", Patches: []dramaAdoptionPatch{one}})
			var p dramaAdoptionPayload
			_ = json.Unmarshal(raw, &p)
			mutate(&p)
			if _, _, err := applyDramaAdoptionPatches(base, p, dramaAdoptionTestID("artifact"), 7); err == nil {
				t.Fatal("conflicting patch accepted")
			}
		})
	}
}

func TestDramaAdoptionRetireAndRawKindKeepCanonicalSemantics(t *testing.T) {
	base := dramaAdoptionTestDocument()
	patch := dramaAdoptionPayload{Mode: "patch", Patches: []dramaAdoptionPatch{{Op: "retire_block", BlockID: base.Blocks[1].ID, ExpectedContentRevision: 7}, {Op: "replace_block", BlockID: base.Blocks[3].ID, ExpectedContentRevision: 7, NewBlocks: []dramaAdoptionBlock{{BlockID: base.Blocks[3].ID, Kind: "note", SceneID: "unassigned-scene", Text: "保留原稿并明确改字。"}}}}}
	next, view, err := applyDramaAdoptionPatches(base, patch, dramaAdoptionTestID("artifact"), 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Blocks) != 3 || len(view) != 2 || next.Blocks[2].Kind != "raw" || next.Blocks[1].Text != "" {
		t.Fatal("lossy read projection replaced full canonical state")
	}
	if !reflect.DeepEqual(next.RetiredBlockIDs, base.RetiredBlockIDs) {
		t.Fatal("retirement assignment belongs to original script.save")
	}
}

func TestDramaAdoptionOriginalDocumentDigestUsesAdmissionAlgorithm(t *testing.T) {
	raw := json.RawMessage(`{"z":2,"a":1}`)
	encoded, _ := json.Marshal(raw)
	if dramaAdoptionDocumentDigest(raw) != Hash(string(encoded)) {
		t.Fatal("original admission hash differs")
	}
	if dramaAdoptionDocumentDigest(raw) == dramaAdoptionDigest(raw) {
		t.Fatal("canonical drama digest was substituted for original document identity")
	}
}

func TestDramaAdoptionReservedCommandNormalizesJSONBPayload(t *testing.T) {
	doc := dramaAdoptionTestDocument()
	c := domain.Command{Type: "script.save", Payload: marshalJSON(domain.Row{"id": dramaAdoptionTestID("document"), "blocks": doc.Blocks, "scenes": doc.Scenes})}
	// Generic decoding/re-encoding changes every nested object's key order,
	// matching the relevant effect of PostgreSQL JSONB command persistence.
	var unordered any
	if err := json.Unmarshal(marshalJSON(c), &unordered); err != nil {
		t.Fatal(err)
	}
	var loaded domain.Command
	if err := json.Unmarshal(marshalJSON(unordered), &loaded); err != nil {
		t.Fatal(err)
	}
	if err := normalizeDramaAdoptionCommand(&loaded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c, loaded) {
		t.Fatal("reserved command identity changed after JSONB roundtrip")
	}
}

type dramaAdoptionTestRow func(...any) error

func (r dramaAdoptionTestRow) Scan(dest ...any) error { return r(dest...) }

func dramaAdoptionValues(values ...any) pgx.Row {
	return dramaAdoptionTestRow(func(dest ...any) error {
		if len(values) != len(dest) {
			return errors.New("unexpected adoption scan")
		}
		for i, value := range values {
			target := reflect.ValueOf(dest[i]).Elem()
			if value == nil {
				target.SetZero()
			} else {
				target.Set(reflect.ValueOf(value))
			}
		}
		return nil
	})
}

// Embedding a nil pgx.Tx makes an unexpected Begin/Commit/Rollback fail the
// test. These helpers must use only the caller's original execute transaction.
type dramaAdoptionTestTx struct {
	pgx.Tx
	rows       []pgx.Row
	statements []string
	execError  error
}

func (tx *dramaAdoptionTestTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	tx.statements = append(tx.statements, sql)
	if len(tx.rows) == 0 {
		return dramaAdoptionTestRow(func(...any) error { return errors.New("unexpected adoption query") })
	}
	row := tx.rows[0]
	tx.rows = tx.rows[1:]
	return row
}
func (tx *dramaAdoptionTestTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	tx.statements = append(tx.statements, sql)
	return pgconn.NewCommandTag("INSERT 0 1"), tx.execError
}
func dramaAdoptionNoRow() pgx.Row {
	return dramaAdoptionTestRow(func(...any) error { return pgx.ErrNoRows })
}
func dramaAdoptionTestReservation() dramaAdoptionReservation {
	doc := dramaAdoptionTestDocument()
	r := dramaAdoptionReservation{PlanID: dramaAdoptionTestID("plan"), ArtifactID: dramaAdoptionTestID("artifact"), ReviewArtifactID: dramaAdoptionTestID("review"), WorkspaceID: dramaAdoptionTestID("workspace"), ProjectID: dramaAdoptionTestID("project"), BranchID: dramaAdoptionTestID("branch"), ActorID: dramaAdoptionTestID("author"), RequestHash: Hash("original intent")}
	r.Request = DramaScriptAdoptionRequest{CommandID: dramaAdoptionTestID("command"), ReviewArtifactID: r.ReviewArtifactID, ExpectedEntityRevision: 2, ExpectedDocumentRevision: 7, ExpectedDocumentDigest: Hash("original document")}
	r.Command = domain.Command{SchemaVersion: 1, CommandID: r.Request.CommandID, CorrelationID: r.PlanID, Type: "script.save", WorkspaceID: r.WorkspaceID, ProjectID: r.ProjectID, BranchID: r.BranchID, Actor: domain.Actor{Kind: "user", ID: r.ActorID}, Scope: domain.Scope{EntityIDs: []string{dramaAdoptionTestID("script")}}, ExpectedRevisions: map[string]int64{dramaAdoptionTestID("document"): 7}, Payload: marshalJSON(domain.Row{"id": dramaAdoptionTestID("document"), "blocks": doc.Blocks, "scenes": doc.Scenes})}
	return r
}
func dramaAdoptionReservationRow(r dramaAdoptionReservation) pgx.Row {
	return dramaAdoptionValues(r.PlanID, r.ArtifactID, r.ReviewArtifactID, r.WorkspaceID, r.ProjectID, r.BranchID, r.ActorID, r.RequestHash, []byte(marshalJSON(r.Request)), []byte(marshalJSON(r.Command)), nil)
}

func TestDramaAdoptionParentLocksBeforeReplayAndNeverPrecommitsReservation(t *testing.T) {
	r := dramaAdoptionTestReservation()
	principal := Principal{UserID: r.ActorID, WorkspaceID: r.WorkspaceID, Role: "owner"}
	spec := json.RawMessage(marshalJSON(domain.Row{"domainProfile": domain.Row{"kind": "drama-agents-v1", "invocationId": r.PlanID}}))
	for _, foreign := range []bool{false, true} {
		t.Run(map[bool]string{false: "new original command", true: "foreign command cannot replay as adoption"}[foreign], func(t *testing.T) {
			// The current membership and workspace knowledge fence now precede
			// plan/project locks. Exec(advisory) consumes no mocked QueryRow.
			tx := &dramaAdoptionTestTx{rows: []pgx.Row{dramaAdoptionValues("owner"), dramaAdoptionValues(r.WorkspaceID, r.ProjectID, r.BranchID, r.ActorID, "", spec), dramaAdoptionValues("active"), dramaAdoptionValues("owner"), dramaAdoptionNoRow(), dramaAdoptionValues(foreign)}}
			err := (&dramaScriptAdoptionBridge{reservation: r}).lockParent(context.Background(), tx, principal, r.Command)
			if foreign && errorCode(err) != "idempotency_conflict" || !foreign && err != nil {
				t.Fatal("foreign replay guard", err)
			}
			wantOrder := []string{"FROM memberships", "hashtextextended($1,87711)", "FROM production_plans", "FROM projects", "FROM memberships", "hashtextextended($1,0)", "FROM drama_script_adoptions", "FROM commands"}
			if len(tx.statements) != len(wantOrder) || len(tx.rows) != 0 {
				t.Fatalf("parent guard must finish all and only the original lock/replay reads: %#v; unread rows: %d", tx.statements, len(tx.rows))
			}
			for i, part := range wantOrder {
				if len(tx.statements) <= i || !strings.Contains(tx.statements[i], part) {
					t.Fatalf("member/knowledge/parent/project/command locks out of order: %#v", tx.statements)
				}
			}
			for _, i := range []int{0, 4} {
				if !strings.Contains(tx.statements[i], "FOR SHARE") {
					t.Fatal("current membership is not held through replay validation", tx.statements)
				}
			}
			for _, i := range []int{2, 3, 6} {
				if !strings.Contains(tx.statements[i], "FOR UPDATE") {
					t.Fatal("parent or original reservation read lost its exclusive lock", tx.statements)
				}
			}
			for _, sql := range tx.statements {
				if strings.HasPrefix(sql, "INSERT") || strings.HasPrefix(sql, "UPDATE") {
					t.Fatal("lockParent persisted a reservation before original command validation")
				}
			}
		})
	}
}

func TestDramaAdoptionReservationUsesOnlyOriginalCommandTransaction(t *testing.T) {
	r := dramaAdoptionTestReservation()
	t.Run("new reservation stays in supplied transaction", func(t *testing.T) {
		tx := &dramaAdoptionTestTx{rows: []pgx.Row{dramaAdoptionNoRow(), dramaAdoptionValues(false)}}
		if err := reserveDramaAdoptionTx(context.Background(), tx, r, r.Command); err != nil {
			t.Fatal(err)
		}
		if len(tx.statements) != 3 || !strings.HasPrefix(tx.statements[2], "INSERT INTO drama_script_adoptions") {
			t.Fatal("reservation was not inserted in the supplied command transaction", tx.statements)
		}
	})
	t.Run("original pending identity resumes without inserting again", func(t *testing.T) {
		tx := &dramaAdoptionTestTx{rows: []pgx.Row{dramaAdoptionReservationRow(r)}}
		c := r.Command
		c.EditLeases = []domain.EditLeaseProof{{ResourceID: dramaAdoptionTestID("renewable-lease")}}
		if err := reserveDramaAdoptionTx(context.Background(), tx, r, c); err != nil || len(tx.statements) != 1 {
			t.Fatal("same original command was not preserved", err, tx.statements)
		}
	})
	t.Run("different intent cannot resume original reservation", func(t *testing.T) {
		tx := &dramaAdoptionTestTx{rows: []pgx.Row{dramaAdoptionReservationRow(r)}}
		changed := r
		changed.RequestHash = Hash("different review")
		if err := reserveDramaAdoptionTx(context.Background(), tx, changed, r.Command); errorCode(err) != "idempotency_conflict" || len(tx.statements) != 1 {
			t.Fatal("different intent reused original reservation", err)
		}
	})
	t.Run("candidate cannot reserve a second command", func(t *testing.T) {
		tx := &dramaAdoptionTestTx{rows: []pgx.Row{dramaAdoptionNoRow(), dramaAdoptionValues(true)}}
		if err := reserveDramaAdoptionTx(context.Background(), tx, r, r.Command); errorCode(err) != "idempotency_conflict" || len(tx.statements) != 2 {
			t.Fatal("candidate acquired a second adoption identity", err)
		}
	})
	t.Run("reservation failure remains an original transaction failure", func(t *testing.T) {
		failed := errors.New("isolated reservation insert failure")
		tx := &dramaAdoptionTestTx{rows: []pgx.Row{dramaAdoptionNoRow(), dramaAdoptionValues(false)}, execError: failed}
		if err := reserveDramaAdoptionTx(context.Background(), tx, r, r.Command); !errors.Is(err, failed) {
			t.Fatal("failed reservation was hidden from original command rollback", err)
		}
	})
}
