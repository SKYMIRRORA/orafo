package data

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"orafo/internal/domain"
)

func TestLifecycleSummariesReuseTrackedFactsAndCurrentAccess(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	lifecycleExec(t, s, p, pr, "arrange", domain.Row{"leadUserId": p.UserID, "dueDate": "2026-12-01", "reason": "摘要应与项目总览同源"})
	lifecycleExec(t, s, p, pr, "pause", domain.Row{"reason": "摘要暂停与草稿阶段正交"})
	before := time.Now().Add(-time.Second)
	v, e := s.ProjectLifecycleSummaries(ctx, p, []string{pr.ID, domain.ID()})
	if e != nil {
		t.Fatal(e)
	}
	items := v["items"].([]domain.Row)
	issues := v["issues"].([]domain.Row)
	if len(items) != 1 || len(issues) != 1 || issues[0]["code"] != "not_found" {
		t.Fatal(v)
	}
	o := lifecycleView(t, s, p, pr)
	if items[0]["phase"] != o["phase"] || items[0]["projectRevision"] != o["projectRevision"] || items[0]["dueDate"] != "2026-12-01" {
		t.Fatal(items, o)
	}
	stamp, e := time.Parse(time.RFC3339Nano, domain.String(items[0], "checkedAt"))
	if e != nil || stamp.Before(before) {
		t.Fatal(stamp, e)
	}
	encoded, _ := json.Marshal(items)
	for _, secret := range []string{"snapshot", "history", "members", "information", "basisDigest", "files"} {
		if strings.Contains(string(encoded), `"`+secret+`"`) {
			t.Fatal("oversharing", secret)
		}
	}
	for _, ids := range [][]string{{}, {pr.ID, pr.ID}, {pr.ID, strings.ToUpper(pr.ID)}, {"bad-id"}, make([]string, 13)} {
		if _, e = s.ProjectLifecycleSummaries(ctx, p, ids); errorCode(e) != "invalid_argument" {
			t.Fatal(ids, e)
		}
	}
	other := p
	other.WorkspaceID = domain.ID()
	v, e = s.ProjectLifecycleSummaries(ctx, other, []string{pr.ID})
	if e != nil || len(v["items"].([]domain.Row)) != 0 {
		t.Fatal(v, e)
	}
	s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID)
	if v, e = s.ProjectLifecycleSummaries(ctx, p, []string{pr.ID}); e != nil || len(v["items"].([]domain.Row)) != 1 {
		t.Fatal(v, e)
	}
	s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID)
	if v, e = s.ProjectLifecycleSummaries(ctx, p, []string{pr.ID}); e != nil || len(v["items"].([]domain.Row)) != 0 {
		t.Fatal(v, e)
	}
}
