package data

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestApplyAdminTaskTransitionRejectsNonRunning(t *testing.T) {
	now := time.Date(2026, 10, 30, 7, 0, 0, 0, time.UTC)
	task, err := NewAdminTask("11111111-1111-4111-8111-111111111111", "修好海报导出", "22222222-2222-4222-8222-222222222222", now)
	if err != nil {
		t.Fatal(err)
	}
	needs, err := ApplyAdminTaskTransition(task, AdminTaskTransitionInput{
		Status:          AdminTaskNeedsYou,
		Summary:         "发布还是先存草稿？",
		DecisionOptions: []string{"先发布", "只存草稿"},
	}, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ApplyAdminTaskTransition(needs, AdminTaskTransitionInput{
		Status:   AdminTaskDone,
		Summary:  "已完成",
		HowToTry: "打开工作台",
	}, now.Add(2*time.Minute)); err == nil {
		t.Fatal("expected invalid transition from needs_you to done")
	}
	if _, err = ApplyAdminTaskTransition(needs, AdminTaskTransitionInput{
		Status:   AdminTaskBlocked,
		Summary:  "卡住",
		Reason:   "缺权限",
		NextStep: "去设置",
	}, now.Add(3*time.Minute)); err == nil {
		t.Fatal("expected invalid transition from needs_you to blocked")
	}
}

func TestApplyAdminTaskTransitionRequiresFields(t *testing.T) {
	now := time.Date(2026, 10, 30, 7, 0, 0, 0, time.UTC)
	task, _ := NewAdminTask("11111111-1111-4111-8111-111111111111", "修好海报导出", "22222222-2222-4222-8222-222222222222", now)
	if _, err := ApplyAdminTaskTransition(task, AdminTaskTransitionInput{Status: AdminTaskDone, Summary: "完成"}, now); err == nil {
		t.Fatal("expected howToTry required")
	}
	if _, err := ApplyAdminTaskTransition(task, AdminTaskTransitionInput{Status: AdminTaskBlocked, Summary: "卡住", Reason: "缺权限"}, now); err == nil {
		t.Fatal("expected nextStep required")
	}
	if _, err := ApplyAdminTaskTransition(task, AdminTaskTransitionInput{Status: AdminTaskNeedsYou, Summary: "拍板"}, now); err == nil {
		t.Fatal("expected decisionOptions required")
	}
}

func TestMapAdminTaskStoreErrorSchemaMissing(t *testing.T) {
	pe := &pgconn.PgError{Code: "42P01", Message: `relation "admin_tasks" does not exist`}
	mapped := mapAdminTaskStoreError(pe)
	if mapped == nil || errorCode(mapped) != "dependency_unavailable" {
		t.Fatalf("code=%v err=%v", errorCode(mapped), mapped)
	}
	msg := mapped.Error()
	if !strings.Contains(msg, "迁移") && !strings.Contains(msg, "尚未开通") {
		t.Fatalf("message should be honest migrate/schema copy, got %q", msg)
	}
	other := mapAdminTaskStoreError(errors.New("connection reset"))
	if other == nil || other.Error() != "connection reset" {
		t.Fatalf("non-schema errors should pass through: %v", other)
	}
}
