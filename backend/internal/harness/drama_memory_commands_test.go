package harness

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"orafo/internal/domain"
)

func dramaMemoryTestRequest() DramaMemoryCommandRequest {
	return DramaMemoryCommandRequest{CommandID: domain.ID(), ProjectID: domain.ID(), BranchID: domain.ID(), TargetObjectID: domain.ID(), MemoryID: domain.ID(), Action: "create", Entry: &DramaMemoryCreateEntry{Kind: "lesson", Predicate: "交接镜头", Value: "先给观众看清递交物再反打", Source: "作者明确填写的制作教训", Status: "candidate"}}
}
func TestDramaMemoryCommandsValidateNarrowScopeAndBodyFreeReceipt(t *testing.T) {
	valid := dramaMemoryTestRequest()
	if e := validateDramaMemoryCommand(valid); e != nil {
		t.Fatal(e)
	}
	for name, change := range map[string]func(*DramaMemoryCommandRequest){
		"fake fact":            func(v *DramaMemoryCommandRequest) { v.Entry.Kind = "reference" },
		"oversized body":       func(v *DramaMemoryCommandRequest) { v.Entry.Value = strings.Repeat("字", 4001) },
		"null byte":            func(v *DramaMemoryCommandRequest) { v.Entry.Source = "author\x00source" },
		"implicit status":      func(v *DramaMemoryCommandRequest) { v.Entry.Status = "" },
		"past expiry":          func(v *DramaMemoryCommandRequest) { x := time.Now().Add(-time.Hour); v.Entry.ValidUntil = &x },
		"create with revision": func(v *DramaMemoryCommandRequest) { v.ExpectedRevision = 1 },
		"forget with body":     func(v *DramaMemoryCommandRequest) { v.Action = "forget"; v.ExpectedRevision = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			v := dramaMemoryTestRequest()
			change(&v)
			if validateDramaMemoryCommand(v) == nil {
				t.Fatal("unsafe memory command accepted")
			}
		})
	}
	raw := marshal(DramaMemoryCommandReceipt{CommandID: valid.CommandID, MemoryID: valid.MemoryID, Action: "create", Status: "candidate", Revision: 1})
	for _, field := range []string{"value", "source", "predicate", "entry"} {
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		if _, ok := m[field]; ok {
			t.Fatal("receipt stored a second body", field)
		}
	}
}

func TestDramaMemoryCommandsPGOriginalJournalCASAndForget(t *testing.T) {
	a, _, p, pr, create := productionFixture(t)
	ctx := context.Background()
	target := create("制作目标")
	scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, ActorID: p.UserID, ObjectIDs: []string{target}}
	in := dramaMemoryTestRequest()
	in.ProjectID = pr.ID
	in.BranchID = pr.BranchID
	in.TargetObjectID = target
	var wg sync.WaitGroup
	receipts := make(chan DramaMemoryCommandReceipt, 3)
	errs := make(chan error, 3)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := a.Repo.ExecuteDramaMemoryCommand(ctx, scope, in)
			receipts <- v
			errs <- e
		}()
	}
	wg.Wait()
	close(receipts)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	for v := range receipts {
		if v.CommandID != in.CommandID || v.MemoryID != in.MemoryID || v.Revision != 1 || v.Status != "candidate" {
			t.Fatal(v)
		}
	}
	var n int
	if e := a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_memories WHERE id=$1`, in.MemoryID).Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	read, e := a.Repo.DramaMemoryCommand(ctx, scope, target, in.CommandID)
	if e != nil || read.CommandID != in.CommandID {
		t.Fatal(read, e)
	}
	changed := in
	copyEntry := *in.Entry
	copyEntry.Value = "不同正文"
	changed.Entry = &copyEntry
	if _, e = a.Repo.ExecuteDramaMemoryCommand(ctx, scope, changed); e == nil {
		t.Fatal("same command changed body")
	}
	page, e := a.Repo.DramaMemories(ctx, scope, target, "", 1)
	if e != nil || len(page.Items) != 1 || page.Items[0].Context.Role != "lesson" || page.Items[0].Value != in.Entry.Value {
		t.Fatal(page, e)
	}
	status := DramaMemoryCommandRequest{CommandID: domain.ID(), ProjectID: pr.ID, BranchID: pr.BranchID, TargetObjectID: target, MemoryID: in.MemoryID, Action: "confirm", ExpectedRevision: 1}
	confirmed, e := a.Repo.ExecuteDramaMemoryCommand(ctx, scope, status)
	if e != nil || confirmed.Revision != 2 || confirmed.Status != "confirmed" {
		t.Fatal(confirmed, e)
	}
	status.CommandID = domain.ID()
	status.Action = "disable"
	if _, e = a.Repo.ExecuteDramaMemoryCommand(ctx, scope, status); e == nil {
		t.Fatal("stale CAS accepted")
	}
	status.CommandID = domain.ID()
	status.ExpectedRevision = 2
	status.Action = "forget"
	forgot, e := a.Repo.ExecuteDramaMemoryCommand(ctx, scope, status)
	if e != nil || forgot.Status != "deleted" || forgot.Revision != 3 {
		t.Fatal(forgot, e)
	}
	page, e = a.Repo.DramaMemories(ctx, scope, target, "", 1)
	if e != nil || len(page.Items) != 1 || page.Items[0].Value != "" || page.Items[0].Source != "[deleted]" {
		t.Fatal("forgotten body leaked", e)
	}
	var all string
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT string_agg(result_meta::text,'') FROM drama_memory_commands`).Scan(&all); e != nil || strings.Contains(all, in.Entry.Value) || strings.Contains(all, in.Entry.Source) {
		t.Fatal("command journal retained body", e)
	}
	if _, e = a.Repo.DramaMemoryCommand(ctx, scope, create("另一个目标"), in.CommandID); e == nil {
		t.Fatal("receipt crossed target")
	}
	foreign := scope
	foreign.ActorID = domain.ID()
	if _, e = a.Repo.DramaMemoryCommand(ctx, foreign, target, in.CommandID); e == nil {
		t.Fatal("receipt crossed actor")
	}
}
