package httpapi

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestCouncilActionHistoryOriginalGETPreservesCompleteEventsAndAuthority(t *testing.T) {
	api, store := testAPI(t)
	ctx := t.Context()
	owner, err := store.Setup(ctx, "history-owner", "history-owner-test-password")
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.Register(ctx, "history-other-workspace", "history-other-test-password")
	if err != nil {
		t.Fatal(err)
	}
	// The handler reads the original report then overview in separate short
	// transactions; a single connection must suffice for this read-only path.
	cfg := store.Pool.Config()
	cfg.MaxConns = 1
	single, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(single.Close)
	store.Pool = single
	api.developerUserIDs = map[string]bool{owner.Principal.UserID: true, other.Principal.UserID: true}
	stamp := time.Date(2026, 10, 25, 4, 0, 0, 0, time.FixedZone("fixture", 8*3600)).Format(time.RFC3339Nano)
	action := data.CouncilAction{ID: domain.ID(), Title: "owner-private original action", Rationale: "original rationale", Priority: "P1", Status: "accepted", Revision: 71, Verification: "latest saved verification"}
	for i := 0; i < 70; i++ {
		action.History = append(action.History, data.CouncilActionEvent{From: "accepted", To: "accepted", ActorID: owner.Principal.UserID, ChangedAt: stamp, Verification: strings.Repeat("原", i+1) + "\r\n完整事件🙂"})
	}
	old := data.CouncilReport{ID: domain.ID(), Day: "2026-10-24", Engine: "rules", State: "succeeded", CreatedAt: stamp, UpdatedAt: stamp, Revision: 9, Summary: "original report", Actions: []data.CouncilAction{}, RepairReviews: []data.CouncilRepairReview{{RequestID: domain.ID(), TargetRunID: domain.ID(), ActorID: owner.Principal.UserID, ReviewedAt: stamp, ReviewNotes: []string{"original review"}, PreviousActions: []data.CouncilAction{action}}}}
	current := data.CouncilReport{ID: domain.ID(), Day: "2026-10-25", Engine: "rules", State: "succeeded", CreatedAt: stamp, UpdatedAt: stamp, Revision: 1, Summary: "current report", Actions: []data.CouncilAction{{ID: domain.ID(), Title: "new action without recorded history", Status: "proposed", Revision: 1}}, CarryoverActions: []data.CouncilCarryoverAction{{ReportID: old.ID, Day: old.Day, Action: action}}}
	for _, report := range []data.CouncilReport{old, current} {
		raw, e := json.Marshal(report)
		if e != nil {
			t.Fatal(e)
		}
		_, e = store.Pool.Exec(ctx, `INSERT INTO council_reports(id,workspace_id,actor_id,report_day,engine,revision,document) VALUES($1,$2,$3,$4,'rules',$5,$6)`, report.ID, owner.Principal.WorkspaceID, owner.Principal.UserID, report.Day, report.Revision, raw)
		if e != nil {
			t.Fatal(e)
		}
	}
	evidence := func() string {
		t.Helper()
		var result string
		err := store.Pool.QueryRow(ctx, `SELECT (SELECT string_agg(document::text,'|' ORDER BY id) FROM council_reports)||':'||(SELECT count(*) FROM runtime_runs)||':'||(SELECT count(*) FROM runtime_attempts)||':'||(SELECT count(*) FROM runtime_outbox)||':'||(SELECT count(*) FROM commands)`).Scan(&result)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	before := evidence()
	cookie := &http.Cookie{Name: "orafo_session", Value: owner.Token}
	get := func(id string) data.CouncilReport {
		t.Helper()
		w := request(api, "GET", "/api/v1/council/reports/"+id, nil, cookie, "")
		if w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal(w.Code, w.Body.String())
		}
		var out data.CouncilReport
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	for i := 0; i < 3; i++ {
		got := get(current.ID)
		if !reflect.DeepEqual(got.CarryoverActions[0].Action.History, action.History) {
			t.Fatal("frozen carryover events changed")
		}
		if len(got.Actions[0].History) != 0 {
			t.Fatal("missing history was synthesized")
		}
		original := get(old.ID)
		if original.ID != old.ID || !reflect.DeepEqual(original.RepairReviews[0].PreviousActions[0].History, action.History) {
			t.Fatal("original repaired action history missing")
		}
	}
	if after := evidence(); after != before {
		t.Fatal("GET changed original journal or production rows")
	}
	foreign := request(api, "GET", "/api/v1/council/reports/"+old.ID, nil, &http.Cookie{Name: "orafo_session", Value: other.Token}, "")
	if foreign.Code != 404 || strings.Contains(foreign.Body.String(), action.Title) {
		t.Fatal("foreign workspace read original action", foreign.Code, foreign.Body.String())
	}
	anonymous := request(api, "GET", "/api/v1/council/reports/"+old.ID, nil, nil, "")
	if anonymous.Code != 401 || strings.Contains(anonymous.Body.String(), action.Title) {
		t.Fatal(anonymous.Code, anonymous.Body.String())
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE memberships SET role='editor' WHERE workspace_id=$1 AND user_id=$2`, owner.Principal.WorkspaceID, owner.Principal.UserID); err != nil {
		t.Fatal(err)
	}
	revoked := request(api, "GET", "/api/v1/council/reports/"+old.ID, nil, cookie, "")
	if revoked.Code != 403 || strings.Contains(revoked.Body.String(), action.Title) {
		t.Fatal("revoked owner saw original action", revoked.Code, revoked.Body.String())
	}
	if _, err := store.CouncilReport(ctx, owner.Principal, old.ID); err == nil {
		t.Fatal("cached owner role bypassed current membership")
	}
	if after := evidence(); after != before {
		t.Fatal("denied reads changed original journal or production rows")
	}
}
