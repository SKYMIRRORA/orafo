package harness

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"orafo/internal/drama"
)

func directorCandidateFixture(t *testing.T) (DramaTaskBinding, json.RawMessage) {
	t.Helper()
	b, _, scene, _, _ := directorEvidenceFixture(t)
	b.TaskType = "shot.revise"
	report := json.RawMessage(`{"schemaVersion":1,"taskType":"shot.plan","inputDigest":"` + strings.Repeat("c", 64) + `","payload":{"kind":"shot_plan"},"unresolved":[]}`)
	candidate := DramaFrozenResource{InputRefID: "candidate-source", Kind: "production_artifact", ID: "artifact-prior-shot", Revision: 2, Data: report}
	candidate.Digest = dramaHash(json.RawMessage(candidate.Data))
	b.Resources = append(b.Resources, candidate)
	return b, scene
}

func TestDramaDirectorInputReadRequiresFrozenShotReviseCandidate(t *testing.T) {
	b, _ := directorCandidateFixture(t)
	if _, err := dramaDirectorInputRead(b, marshal(map[string]any{"inputRefId": "candidate-source"}), "ok"); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*DramaTaskBinding, *json.RawMessage){
		"shot.plan": func(b *DramaTaskBinding, _ *json.RawMessage) { b.TaskType = "shot.plan" },
		"missing candidate": func(b *DramaTaskBinding, _ *json.RawMessage) {
			filtered := b.Resources[:0]
			for _, r := range b.Resources {
				if r.InputRefID != "candidate-source" {
					filtered = append(filtered, r)
				}
			}
			b.Resources = filtered
		},
		"wrong ref": func(_ *DramaTaskBinding, args *json.RawMessage) {
			*args = marshal(map[string]any{"inputRefId": "script-source"})
		},
		"tampered digest": func(b *DramaTaskBinding, _ *json.RawMessage) {
			for i := range b.Resources {
				if b.Resources[i].InputRefID == "candidate-source" {
					b.Resources[i].Digest = strings.Repeat("0", 64)
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			bb, _ := directorCandidateFixture(t)
			args := json.RawMessage(marshal(map[string]any{"inputRefId": "candidate-source"}))
			change(&bb, &args)
			if _, err := dramaDirectorInputRead(bb, args, "denied"); err == nil {
				t.Fatal("invalid candidate read accepted")
			}
		})
	}
}

func TestDramaDirectorEvidenceRequiresActualCandidateSourceRead(t *testing.T) {
	b, _ := directorCandidateFixture(t)
	read, err := dramaDirectorInputRead(b, marshal(map[string]any{"inputRefId": "candidate-source"}), "read-candidate")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("receipt matches frozen candidate", func(t *testing.T) {
		resource := dramaDirectorCandidateResource(b)
		if resource == nil {
			t.Fatal("missing candidate")
		}
		var parsed professionalRead
		if json.Unmarshal(read, &parsed) != nil || parsed.InputRefID != "candidate-source" || !parsed.Coverage.Complete || parsed.SourceDigest != resource.Digest || dramaHash(parsed.Data) != resource.Digest {
			t.Fatalf("bad receipt: %s", read)
		}
	})
	t.Run("binding ops only when revise has candidate", func(t *testing.T) {
		ops, err := dramaBindingOperations(b)
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, op := range ops {
			if op.OperationID == drama.DirectorInputReadOperation {
				found++
			}
		}
		if found != 1 {
			t.Fatalf("expected director input.read once, got %d in %+v", found, ops)
		}
		plan := b
		plan.TaskType = "shot.plan"
		ops, err = dramaBindingOperations(plan)
		if err != nil {
			t.Fatal(err)
		}
		for _, op := range ops {
			if op.OperationID == drama.DirectorInputReadOperation {
				t.Fatal("shot.plan gained candidate read")
			}
		}
		bare := b
		filtered := bare.Resources[:0]
		for _, r := range bare.Resources {
			if r.InputRefID != "candidate-source" {
				filtered = append(filtered, r)
			}
		}
		bare.Resources = filtered
		ops, err = dramaBindingOperations(bare)
		if err != nil {
			t.Fatal(err)
		}
		for _, op := range ops {
			if op.OperationID == drama.DirectorInputReadOperation {
				t.Fatal("candidate-free revise gained candidate read")
			}
		}
	})
	t.Run("missing actual read rejected", func(t *testing.T) {
		tx := &directorCandidateReadTestTx{}
		if err := validateDramaDirectorCandidateReadTx(context.Background(), tx, b); err == nil {
			t.Fatal("metadata counted as candidate read")
		} else if !strings.Contains(err.Error(), "DRAMA_DIRECTOR_CANDIDATE_READ_REQUIRED") {
			t.Fatal(err)
		}
	})
	t.Run("matching tool result accepted", func(t *testing.T) {
		tx := &directorCandidateReadTestTx{results: [][]byte{[]byte(read)}}
		if err := validateDramaDirectorCandidateReadTx(context.Background(), tx, b); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("forged digest rejected", func(t *testing.T) {
		var forged professionalRead
		_ = json.Unmarshal(read, &forged)
		forged.SourceDigest = strings.Repeat("0", 64)
		tx := &directorCandidateReadTestTx{results: [][]byte{marshal(forged)}}
		if err := validateDramaDirectorCandidateReadTx(context.Background(), tx, b); err == nil {
			t.Fatal("forged candidate receipt accepted")
		}
	})
	t.Run("no candidate skips requirement", func(t *testing.T) {
		bare := b
		filtered := bare.Resources[:0]
		for _, r := range bare.Resources {
			if r.InputRefID != "candidate-source" {
				filtered = append(filtered, r)
			}
		}
		bare.Resources = filtered
		if err := validateDramaDirectorCandidateReadTx(context.Background(), &directorCandidateReadTestTx{}, bare); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("scene propose refuses without candidate read", func(t *testing.T) {
		b2, receipts, scene, _, _ := directorEvidenceFixture(t)
		b2.TaskType = "shot.revise"
		report := json.RawMessage(`{"schemaVersion":1,"taskType":"shot.plan","inputDigest":"` + strings.Repeat("c", 64) + `","payload":{"kind":"shot_plan"},"unresolved":[]}`)
		candidate := DramaFrozenResource{InputRefID: "candidate-source", Kind: "production_artifact", ID: "artifact-prior-shot", Revision: 2, Data: report}
		candidate.Digest = dramaHash(json.RawMessage(candidate.Data))
		b2.Resources = append(b2.Resources, candidate)
		tx := &directorEvidenceWithQueryTx{
			directorEvidenceTestTx: directorEvidenceTestTx{rows: []pgx.Row{directorEvidenceValues(true)}},
			queryResults:          [][]byte{},
		}
		if err := validateDramaDirectorEvidenceTx(context.Background(), tx, b2, "drama.scene.design.propose", scene, receipts); err == nil || !strings.Contains(err.Error(), "DRAMA_DIRECTOR_CANDIDATE_READ_REQUIRED") {
			t.Fatal("propose without candidate read accepted", err)
		}
	})
	t.Run("scene propose accepts after candidate read", func(t *testing.T) {
		b2, receipts, scene, _, _ := directorEvidenceFixture(t)
		b2.TaskType = "shot.revise"
		report := json.RawMessage(`{"schemaVersion":1,"taskType":"shot.plan","inputDigest":"` + strings.Repeat("c", 64) + `","payload":{"kind":"shot_plan"},"unresolved":[]}`)
		candidate := DramaFrozenResource{InputRefID: "candidate-source", Kind: "production_artifact", ID: "artifact-prior-shot", Revision: 2, Data: report}
		candidate.Digest = dramaHash(json.RawMessage(candidate.Data))
		b2.Resources = append(b2.Resources, candidate)
		okRead, err := dramaDirectorInputRead(b2, marshal(map[string]any{"inputRefId": "candidate-source"}), "read-candidate")
		if err != nil {
			t.Fatal(err)
		}
		tx := &directorEvidenceWithQueryTx{
			directorEvidenceTestTx: directorEvidenceTestTx{rows: []pgx.Row{directorEvidenceValues(true)}},
			queryResults:          [][]byte{[]byte(okRead)},
		}
		if err := validateDramaDirectorEvidenceTx(context.Background(), tx, b2, "drama.scene.design.propose", scene, receipts); err != nil {
			t.Fatal(err)
		}
	})
}

type directorCandidateReadTestTx struct {
	pgx.Tx
	results [][]byte
}

func (tx *directorCandidateReadTestTx) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	return &directorCandidateReadRows{results: tx.results}, nil
}

type directorEvidenceWithQueryTx struct {
	directorEvidenceTestTx
	queryResults [][]byte
}

func (tx *directorEvidenceWithQueryTx) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	return &directorCandidateReadRows{results: tx.queryResults}, nil
}

type directorCandidateReadRows struct {
	results [][]byte
	i       int
	err     error
}

func (r *directorCandidateReadRows) Close()                                       {}
func (r *directorCandidateReadRows) Err() error                                   { return r.err }
func (r *directorCandidateReadRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *directorCandidateReadRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *directorCandidateReadRows) Next() bool {
	if r.i >= len(r.results) {
		return false
	}
	r.i++
	return true
}
func (r *directorCandidateReadRows) Scan(dest ...any) error {
	if r.i == 0 || r.i > len(r.results) {
		return errors.New("unexpected candidate scan")
	}
	raw := r.results[r.i-1]
	*(dest[0].(*[]byte)) = append([]byte(nil), raw...)
	return nil
}
func (r *directorCandidateReadRows) Values() ([]any, error) { return nil, errors.New("unused") }
func (r *directorCandidateReadRows) RawValues() [][]byte    { return nil }
func (r *directorCandidateReadRows) Conn() *pgx.Conn        { return nil }
func (r *directorCandidateReadRows) TypeMap() *pgtype.Map   { return nil }
