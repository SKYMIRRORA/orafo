package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func TestResearchMethodShotNumberPGExactStoredNumbersAndNoRewrite(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	id := domain.ID()
	if _, e := s.Execute(ctx, p, envelope(p, pr, "entity.create", domain.Row{"id": id, "type": "shot", "title": "旧镜头", "properties": domain.Row{"durationSeconds": 4}}, nil, nil)); e != nil {
		t.Fatal(e)
	}
	check := func(raw string, want int64, refuse bool) {
		t.Helper()
		if _, e := s.Pool.Exec(ctx, `UPDATE creative_entities SET properties=$2 WHERE id=$1`, id, []byte(raw)); e != nil {
			t.Fatal(e)
		}
		tx, e := s.Pool.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(ctx)
		if e = researchMethodProjectLock(ctx, tx, p, pr.ID, pr.BranchID); e != nil {
			t.Fatal(e)
		}
		got, e := researchNextShotNumber(ctx, tx, pr.ID, pr.BranchID)
		if refuse {
			if errorCode(e) != "research_shot_number_conflict" {
				t.Fatal(raw, got, e)
			}
		} else if e != nil || got != want {
			t.Fatal(raw, got, e)
		}
		var actual []byte
		if e = tx.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1`, id).Scan(&actual); e != nil {
			t.Fatal(e)
		}
		var a, b any
		json.Unmarshal([]byte(raw), &a)
		json.Unmarshal(actual, &b)
		if !reflect.DeepEqual(a, b) {
			t.Fatal("old property rewritten")
		}
	}
	check(`{"durationSeconds":4}`, 1, false)
	check(`{"shotNumber":8.0}`, 9, false)
	check(`{"shotNumber":1e2}`, 101, false)
	for _, raw := range []string{`{"shotNumber":null}`, `{"shotNumber":"8"}`, `{"shotNumber":0}`, `{"shotNumber":1.5}`, `{"shotNumber":9007199254740991}`, `{"shotNumber":9007199254740992}`} {
		check(raw, 0, true)
	}
}
func TestResearchMethodShotNumberAbsentCapabilityLeavesOrdinaryPropertiesExact(t *testing.T) {
	x := &commandTx{ctx: context.Background()}
	p := domain.ScriptProposal{TargetEntityID: domain.ID(), DurationSeconds: 4}
	props, e := x.researchShotProperties(domain.ID(), p)
	if e != nil || !reflect.DeepEqual(props, domain.Row{"durationSeconds": float64(4)}) {
		t.Fatal(props, e)
	}
	x.ctx = context.WithValue(x.ctx, researchShotNumberKey{}, &researchShotNumberCapability{number: 1})
	if _, e = x.researchShotProperties(domain.ID(), p); errorCode(e) != "research_record_unverifiable" {
		t.Fatal("kind-only capability accepted", e)
	}
}
