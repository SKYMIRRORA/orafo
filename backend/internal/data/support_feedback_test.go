package data

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"orafo/internal/domain"
)

func TestSupportFeedbackValidation(t *testing.T) {
	valid := SupportFeedbackInput{RequestID: domain.ID(), Category: "bug", Title: "  页面打不开  ", Body: "具体情况", Contact: ""}
	normalized, err := normalizeSupportFeedback(valid)
	if err != nil || normalized.Title != "页面打不开" {
		t.Fatal(normalized, err)
	}
	for _, change := range []func(*SupportFeedbackInput){func(v *SupportFeedbackInput) { v.RequestID = "bad" }, func(v *SupportFeedbackInput) { v.Category = "unsupported" }, func(v *SupportFeedbackInput) { v.Title = " " }, func(v *SupportFeedbackInput) { v.Body = strings.Repeat("字", 6001) }, func(v *SupportFeedbackInput) { v.Contact = strings.Repeat("字", 201) }, func(v *SupportFeedbackInput) { v.ProjectID = "bad" }, func(v *SupportFeedbackInput) { v.Title = "bad\x00title" }} {
		next := valid
		change(&next)
		if _, err := normalizeSupportFeedback(next); errorCode(err) != "invalid_argument" {
			t.Fatal("accepted invalid input", next, err)
		}
	}
}

func TestSupportFeedbackPGIdempotencyIsolationAndRevocation(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	input := SupportFeedbackInput{RequestID: domain.ID(), Category: "bug", Title: "打不开画布", Body: "进入工程后一直加载", ProjectID: project.ID}
	original, created, err := s.CreateSupportFeedback(ctx, p, input, now)
	if err != nil || !created || original.Status != "received" {
		t.Fatal(original, created, err)
	}
	replay, created, err := s.CreateSupportFeedback(ctx, p, input, now.Add(time.Hour))
	if err != nil || created || replay != original {
		t.Fatal(replay, created, err)
	}
	changed := input
	changed.Body = "不同内容"
	if _, _, err = s.CreateSupportFeedback(ctx, p, changed, now); errorCode(err) != "conflict" {
		t.Fatal("request reused", err)
	}
	recovered, err := s.RecoverSupportFeedback(ctx, p, input.RequestID)
	if err != nil || recovered != original {
		t.Fatal(recovered, err)
	}
	list, err := s.ListSupportFeedback(ctx, p, false)
	if err != nil || len(list.Items) != 1 || list.Truncated {
		t.Fatal(list, err)
	}
	// Same account in a different workspace cannot retrieve the old receipt.
	otherWorkspace := domain.ID()
	_, err = s.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'other')`, otherWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), otherWorkspace, p.UserID)
	if err != nil {
		t.Fatal(err)
	}
	otherPrincipal := p
	otherPrincipal.WorkspaceID = otherWorkspace
	if _, err = s.RecoverSupportFeedback(ctx, otherPrincipal, input.RequestID); errorCode(err) != "not_found" {
		t.Fatal("cross-workspace leak", err)
	}
	strangerID := domain.ID()
	_, err = s.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'another','unused')`, strangerID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'viewer')`, domain.ID(), p.WorkspaceID, strangerID)
	if err != nil {
		t.Fatal(err)
	}
	stranger := Principal{UserID: strangerID, WorkspaceID: p.WorkspaceID, Role: "owner"}
	if _, err = s.RecoverSupportFeedback(ctx, stranger, input.RequestID); errorCode(err) != "not_found" {
		t.Fatal("cross-member leak", err)
	}
	if _, err = s.ListSupportFeedback(ctx, stranger, true); errorCode(err) != "forbidden" {
		t.Fatal("spoofed owner", err)
	}
	strangerList, err := s.ListSupportFeedback(ctx, stranger, false)
	if err != nil || len(strangerList.Items) != 0 {
		t.Fatal("cross-member list", strangerList, err)
	}
	strangerReceipt, created, err := s.CreateSupportFeedback(ctx, stranger, input, now)
	if err != nil || !created || strangerReceipt.ID == original.ID {
		t.Fatal("requestId must be member scoped", strangerReceipt, err)
	}
	ownerList, err := s.ListSupportFeedback(ctx, p, true)
	if err != nil || len(ownerList.Items) != 2 {
		t.Fatal("owner list", ownerList, err)
	}
	foreign := input
	foreign.RequestID = domain.ID()
	if _, _, err = s.CreateSupportFeedback(ctx, otherPrincipal, foreign, now); errorCode(err) != "not_found" {
		t.Fatal("foreign project accepted", err)
	}
	readOnly := p
	readOnly.TokenScope = "read"
	if _, _, err = s.CreateSupportFeedback(ctx, readOnly, input, now); errorCode(err) != "forbidden" {
		t.Fatal("read token wrote", err)
	}
	// Concurrent identical POSTs both return the same original id; only one new row is created.
	concurrent := input
	concurrent.RequestID = domain.ID()
	var wg sync.WaitGroup
	ids := make(chan string, 2)
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			item, _, err := s.CreateSupportFeedback(ctx, p, concurrent, now)
			ids <- item.ID
			errs <- err
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	first := ""
	for id := range ids {
		if first != "" && id != first {
			t.Fatal("duplicate receipt", first, id)
		}
		first = id
	}
	var count int
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM support_feedback WHERE request_id=$1`, concurrent.RequestID).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	_, err = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.RecoverSupportFeedback(ctx, p, input.RequestID); errorCode(err) != "forbidden" {
		t.Fatal("revoked member read", err)
	}
}
