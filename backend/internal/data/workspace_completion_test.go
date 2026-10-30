package data

import (
	"context"
	"orafo/internal/domain"
	"testing"
	"time"
)

func TestWorkspaceCompletionSupportPG(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	channels, e := s.SupportChannels(ctx, p)
	if e != nil || channels.Revision != 0 {
		t.Fatal(channels, e)
	}
	channels, e = s.SaveSupportChannels(ctx, p, SupportChannels{Email: "support@example.test", BusinessEmail: "business@example.test"})
	if e != nil || channels.Revision != 1 {
		t.Fatal(channels, e)
	}
	if _, e = s.SaveSupportChannels(ctx, p, SupportChannels{Email: "other@example.test"}); errorCode(e) != "revision_conflict" {
		t.Fatal("lost contact CAS", e)
	}
	if _, e = s.SaveSupportChannels(ctx, p, SupportChannels{Email: "Name <support@example.test>", Revision: 1}); errorCode(e) != "invalid_argument" {
		t.Fatal("accepted non-address", e)
	}
	input := SupportFeedbackInput{RequestID: domain.ID(), Category: "bug", Title: "原反馈", Body: "原文\r\n仍保留", ProjectID: project.ID}
	receipt, _, e := s.CreateSupportFeedback(ctx, p, input, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	change := SupportProgressInput{OperationID: domain.ID(), FeedbackID: receipt.ID, State: "needs_information", Reply: "请补充重现步骤。"}
	saved, e := s.SaveSupportProgress(ctx, p, change)
	if e != nil || saved.Revision != 1 {
		t.Fatal(saved, e)
	}
	recovered, e := s.ReadSupportProgress(ctx, p, change.OperationID)
	if e != nil || recovered != saved {
		t.Fatal("original processing receipt", recovered, e)
	}
	replay, e := s.SaveSupportProgress(ctx, p, change)
	if e != nil || replay != saved {
		t.Fatal("processing replay", replay, e)
	}
	changed := change
	changed.Reply = "不同回复"
	if _, e = s.SaveSupportProgress(ctx, p, changed); errorCode(e) != "conflict" {
		t.Fatal("operation reused", e)
	}
	stale := change
	stale.OperationID = domain.ID()
	if _, e = s.SaveSupportProgress(ctx, p, stale); errorCode(e) != "revision_conflict" {
		t.Fatal("stale reply overwrote", e)
	}
	list, e := s.ListSupportFeedback(ctx, p, false)
	if e != nil || len(list.Items) != 1 || list.Items[0].Processing == nil || list.Items[0].Processing.Reply != change.Reply {
		t.Fatal(list, e)
	}
	added, e := s.AddSupportFollowup(ctx, p, SupportFollowup{OperationID: domain.ID(), FeedbackID: receipt.ID, Body: "补充原工程与重现步骤\r\n保留原文"})
	if e != nil {
		t.Fatal(e)
	}
	again, e := s.AddSupportFollowup(ctx, p, added)
	if e != nil || again != added {
		t.Fatal("followup replay", again, e)
	}
	thread, e := s.SupportFollowups(ctx, p, receipt.ID, added.OperationID)
	if e != nil || len(thread) != 1 || thread[0] != added {
		t.Fatal("original followup read", thread, e)
	}
	changedFollowup := added
	changedFollowup.Body = "different"
	if _, e = s.AddSupportFollowup(ctx, p, changedFollowup); errorCode(e) != "conflict" {
		t.Fatal("followup ID reused", e)
	}
	original, e := s.RecoverSupportFeedback(ctx, p, input.RequestID)
	if e != nil || original.SupportFeedbackInput != input || original.Status != "received" {
		t.Fatal("original receipt changed", original, e)
	}
	readOnly := p
	readOnly.TokenScope = "read"
	if _, e = s.SaveSupportChannels(ctx, readOnly, channels); errorCode(e) != "forbidden" {
		t.Fatal("read token wrote", e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.SaveSupportProgress(ctx, p, change); errorCode(e) != "forbidden" {
		t.Fatal("stale owner role wrote", e)
	}
	if _, e = s.SupportChannels(ctx, p); e != nil {
		t.Fatal("member cannot read configured channel", e)
	}
}

func TestWorkspaceCompletionHistoryPG(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	_, e := s.Pool.Exec(ctx, `INSERT INTO support_feedback(id,workspace_id,user_id,request_id,category,title,body,created_at) SELECT gen_random_uuid(),$1,$2,gen_random_uuid(),'bug','older-'||n,'original',now()-n*interval '1 minute' FROM generate_series(1,105)n`, p.WorkspaceID, p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	first, e := s.ListSupportFeedback(ctx, p, false)
	if e != nil || len(first.Items) != 100 || !first.Truncated || first.NextCursor == "" {
		t.Fatal(first, e)
	}
	position, e := ParseSupportFeedbackCursor(first.NextCursor)
	if e != nil {
		t.Fatal(e)
	}
	next, e := s.ListSupportFeedback(ctx, p, false, position)
	if e != nil || len(next.Items) != 5 || next.Truncated {
		t.Fatal(next, e)
	}
	found, e := s.ListSupportFeedback(ctx, p, false, SupportFeedbackCursor{Query: "older-105"})
	if e != nil || len(found.Items) != 1 {
		t.Fatal("server search missed old row", found, e)
	}
	_, e = s.Pool.Exec(ctx, `INSERT INTO platform_messages(id,workspace_id,author_id,kind,title,summary,body,status,starts_at,published_at,updated_at) SELECT gen_random_uuid(),$1,$2,'notice','older-'||n,'summary','body','published',now()-n*interval '1 minute',now()-n*interval '1 minute',now()-n*interval '1 minute' FROM generate_series(1,105)n`, p.WorkspaceID, p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	inbox, e := s.PlatformInbox(ctx, p)
	if e != nil || len(inbox.Items) != 100 || inbox.NextCursor == "" {
		t.Fatal(inbox, e)
	}
	older, e := s.PlatformInbox(ctx, p, PlatformMessagePageQuery{Cursor: inbox.NextCursor})
	if e != nil || len(older.Items) != 5 {
		t.Fatal(older, e)
	}
	managed, e := s.PlatformManaged(ctx, p, PlatformMessagePageQuery{Query: "older-105"})
	if e != nil || len(managed.Items) != 1 {
		t.Fatal("old managed search", managed, e)
	}
	_, e = s.Pool.Exec(ctx, `INSERT INTO billing_orders(id,workspace_id,actor_id,request_key,kind,credits,amount_fen,created_at) SELECT gen_random_uuid(),$1,$2,gen_random_uuid(),'topup',10000,1200,now()-n*interval '1 minute' FROM generate_series(1,55)n`, p.WorkspaceID, p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	orders, e := s.BillingOrdersPage(ctx, p, ReadListQuery{})
	if e != nil || len(orders["items"].([]domain.Row)) != 50 || orders["nextCursor"] == "" {
		t.Fatal(orders, e)
	}
	more, e := s.BillingOrdersPage(ctx, p, ReadListQuery{BeforeID: orders["nextCursor"].(string)})
	if e != nil || len(more["items"].([]domain.Row)) != 5 {
		t.Fatal(more, e)
	}
	for _, item := range more["items"].([]domain.Row) {
		for _, prior := range orders["items"].([]domain.Row) {
			if item["id"] == prior["id"] {
				t.Fatal("duplicate order page")
			}
		}
	}
}

func TestWorkspaceCompletionBillingSchedulePG(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	end := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Microsecond)
	_, e := s.Pool.Exec(ctx, `INSERT INTO billing_subscriptions(workspace_id,tier,cycle,monthly_credits,starts_at,ends_at) VALUES($1,'chenghuai','month',100000,now(),$2)`, p.WorkspaceID, end)
	if e != nil {
		t.Fatal(e)
	}
	intent := BillingChangeSchedule{ExpectedSubscriptionEndsAt: end.Format(time.RFC3339Nano), TargetTier: "yufeng", TargetCycle: "year"}
	saved, e := s.SaveBillingChangeSchedule(ctx, p, intent, false)
	if e != nil || saved.Revision != 1 || !saved.Active {
		t.Fatal(saved, e)
	}
	if _, e = s.SaveBillingChangeSchedule(ctx, p, intent, false); errorCode(e) != "revision_conflict" {
		t.Fatal("stale schedule wrote", e)
	}
	read, e := s.BillingChangeSchedule(ctx, p)
	if e != nil || read == nil || read.State != "scheduled" || read.TargetTier != "yufeng" {
		t.Fatal(read, e)
	}
	var orders, grants int
	if e = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM billing_orders WHERE workspace_id=$1),(SELECT count(*) FROM billing_grants WHERE workspace_id=$1)`, p.WorkspaceID).Scan(&orders, &grants); e != nil || orders != 0 || grants != 0 {
		t.Fatal("reservation caused billing", orders, grants, e)
	}
	_, e = s.Pool.Exec(ctx, `UPDATE billing_subscriptions SET ends_at=ends_at+interval '1 day' WHERE workspace_id=$1`, p.WorkspaceID)
	if e != nil {
		t.Fatal(e)
	}
	read, e = s.BillingChangeSchedule(ctx, p)
	if e != nil || read.State != "needs_review" {
		t.Fatal(read, e)
	}
	intent.Revision = 1
	if _, e = s.SaveBillingChangeSchedule(ctx, p, intent, false); errorCode(e) != "revision_conflict" {
		t.Fatal("changed subscription accepted", e)
	}
	cancelled, e := s.SaveBillingChangeSchedule(ctx, p, BillingChangeSchedule{Revision: 1}, true)
	if e != nil || cancelled.Active || cancelled.Revision != 2 {
		t.Fatal(cancelled, e)
	}
	readOnly := p
	readOnly.TokenScope = "read"
	if _, e = s.SaveBillingChangeSchedule(ctx, readOnly, intent, false); errorCode(e) != "forbidden" {
		t.Fatal("read token scheduled", e)
	}
}

func TestWorkspaceCompletionMessageRecoveryPG(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := t.Context()
	requestID := domain.ID()
	original, e := s.CreatePlatformMessage(ctx, p, PlatformMessageInput{ClientRequestID: requestID, Kind: "notice", Title: "Original draft", Summary: "Keep original identity", Body: "Original body"}, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	// These two due rows would be reconciled by the ordinary management read.
	_, e = s.Pool.Exec(ctx, `INSERT INTO platform_messages(id,workspace_id,author_id,kind,title,summary,body,status,subject,model_id,starts_at,published_at) SELECT gen_random_uuid(),$1,$2,'model_update','Due '||n,'summary','body','published','model','same-model',now()-n*interval '1 hour',now()-n*interval '1 hour' FROM generate_series(1,2)n`, p.WorkspaceID, p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	snapshot := func() string {
		var out string
		if e := s.Pool.QueryRow(ctx, `SELECT jsonb_build_object('messages',(SELECT jsonb_agg(to_jsonb(m) ORDER BY m.id) FROM platform_messages m WHERE m.workspace_id=$1),'requests',(SELECT jsonb_agg(to_jsonb(q) ORDER BY q.client_request_id) FROM platform_message_requests q WHERE q.workspace_id=$1),'audit',(SELECT jsonb_agg(to_jsonb(a) ORDER BY a.id) FROM workspace_audit a WHERE a.workspace_id=$1))::text`, p.WorkspaceID).Scan(&out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	before := snapshot()
	for i := 0; i < 3; i++ {
		recovered, e := s.PlatformMessageRequest(ctx, p, requestID)
		if e != nil || recovered != original {
			t.Fatal(recovered, e)
		}
		exact, e := s.PlatformMessageOriginal(ctx, p, original.ID)
		if e != nil || exact != original {
			t.Fatal(exact, e)
		}
	}
	if after := snapshot(); after != before {
		t.Fatal("recovery changed persisted messages, request journal or audit")
	}
	if _, e = s.PlatformMessageRequest(ctx, p, domain.ID()); errorCode(e) != "not_found" {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.PlatformMessageRequest(ctx, p, requestID); errorCode(e) != "forbidden" {
		t.Fatal("stale owner request access", e)
	}
	if _, e = s.PlatformMessageOriginal(ctx, p, original.ID); errorCode(e) != "forbidden" {
		t.Fatal("stale owner exact access", e)
	}
}
