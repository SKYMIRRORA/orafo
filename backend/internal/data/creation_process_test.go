package data

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"orafo/internal/domain"
)

func TestCreationConcurrentSameOperationReturnsOriginalVersionAndShare(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	in := SaveCreationVersion{OperationID: domain.ID(), Name: "同一请求", BranchID: pr.BranchID, ExpectedRevision: creationRevision(t, s, pr.ID)}
	var wg sync.WaitGroup
	versions := make([]CreationVersion, 4)
	errs := make([]error, 4)
	start := make(chan struct{})
	for i := range versions {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			versions[i], _, errs[i] = s.SaveCreationVersion(ctx, p, pr.ID, in)
		}(i)
	}
	close(start)
	wg.Wait()
	for i, e := range errs {
		if e != nil || versions[i].ID != versions[0].ID {
			t.Fatal("parallel save not idempotent", i, e)
		}
	}
	share := PrepareCreationShare{OperationID: domain.ID(), VersionID: versions[0].ID, Mode: "process", AssetIDs: []string{}, ExpiresAt: time.Now().UTC().Add(time.Hour)}
	shares := make([]CreationShare, 4)
	start = make(chan struct{})
	for i := range shares {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			shares[i], _, errs[i] = s.PrepareCreationShare(ctx, p, pr.ID, share)
		}(i)
	}
	close(start)
	wg.Wait()
	for i, e := range errs {
		if e != nil || shares[i].ID != shares[0].ID {
			t.Fatal("parallel prepare not idempotent", i, e)
		}
	}
	var count int
	if e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM creation_versions WHERE project_id=$1`, pr.ID).Scan(&count); e != nil || count != 1 {
		t.Fatal("parallel save duplicated", count, e)
	}
}

func TestCreationProcessSequenceOrderAndMissingReceiptCoverage(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	run := creationTestRun(t, s, p, pr, p.UserID, 2)
	if _, e := s.Pool.Exec(ctx, `UPDATE runtime_events SET occurred_at=CASE seq WHEN 1 THEN now()-interval '1 hour' ELSE now()-interval '2 hour' END WHERE run_id=$1`, run); e != nil {
		t.Fatal(e)
	}
	page, e := s.CreationProcess(ctx, p, pr.ID, pr.BranchID, "", "", 100)
	if e != nil {
		t.Fatal(e)
	}
	last := int64(0)
	for _, item := range page.Items {
		if item.Kind == "event" && item.RunID == run {
			if item.Sequence <= last {
				t.Fatal("wall clock reordered original Run sequence")
			}
			last = item.Sequence
		}
	}
	if last != 2 || !page.Watermark.Complete {
		t.Fatal(page.Watermark)
	}
	if _, e = s.Pool.Exec(ctx, `DELETE FROM runtime_events WHERE run_id=$1 AND seq=1`, run); e != nil {
		t.Fatal(e)
	}
	page, e = s.CreationProcess(ctx, p, pr.ID, pr.BranchID, "", "", 100)
	if e != nil || page.Watermark.Complete || !strings.Contains(strings.Join(page.Watermark.Omissions, " "), "缺口") {
		t.Fatal("missing event reported as complete", page.Watermark, e)
	}
}

func creationTestRun(t *testing.T, s *Store, p Principal, pr domain.Project, actor string, events int) string {
	t.Helper()
	ctx := context.Background()
	id := domain.ID()
	raw, _ := json.Marshal(domain.Row{"scope": domain.Row{"workspaceId": p.WorkspaceID, "projectId": pr.ID, "branchId": pr.BranchID, "actorId": actor, "objectIds": []string{}}, "modality": "text", "goal": "SECRET-RUN-GOAL", "prompt": domain.Row{"system": "SECRET-PROMPT"}})
	if _, e := s.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data)VALUES($1,$2,$3,$4,$1,'running',$5)`, id, p.WorkspaceID, pr.ID, actor, raw); e != nil {
		t.Fatal(e)
	}
	if events > 0 {
		if _, e := s.Pool.Exec(ctx, `INSERT INTO runtime_events(event_id,run_id,seq,event_type,payload)SELECT $1||'-event-'||i,$1,i,'canvas.tool.received',jsonb_build_object('arguments','SECRET-TOOL-ARGUMENT','result','SECRET-RAW-RESULT') FROM generate_series(1,$2::int)i`, id, events); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := s.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result)VALUES($1,$2,1,'succeeded','{"prompt":"SECRET-ATTEMPT"}','{"body":"SECRET-RENDER"}','{"body":"SECRET-PROVIDER"}')`, id+"-op", id); e != nil {
		t.Fatal(e)
	}
	return id
}
func creationRevision(t *testing.T, s *Store, id string) int64 {
	t.Helper()
	var rev int64
	if e := s.Pool.QueryRow(context.Background(), `SELECT revision FROM projects WHERE id=$1`, id).Scan(&rev); e != nil {
		t.Fatal(e)
	}
	return rev
}
func TestCreationProcessFullPaginationFrozenStateAndPrivateScope(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	for i := 0; i < 65; i++ {
		createEntity(t, s, p, pr)
	}
	own := creationTestRun(t, s, p, pr, p.UserID, 620)
	other := creationTestRun(t, s, p, pr, domain.ID(), 3)
	var cursor string
	seen := map[string]bool{}
	total := 0
	for {
		page, e := s.CreationProcess(ctx, p, pr.ID, pr.BranchID, "", cursor, 100)
		if e != nil {
			t.Fatal(e)
		}
		if page.Watermark.CommandCount < 65 || page.Watermark.EventCount != 620 || page.Watermark.RunCount != 1 || page.Watermark.AttemptCount != 1 {
			t.Fatal(page.Watermark)
		}
		raw, _ := json.Marshal(page)
		if strings.Contains(string(raw), "SECRET-") || strings.Contains(string(raw), other) {
			t.Fatal("private payload or other author leaked")
		}
		for _, item := range page.Items {
			if seen[item.ID] {
				t.Fatal("duplicate", item.ID)
			}
			seen[item.ID] = true
			total++
		}
		cursor = page.NextCursor
		if cursor == "" {
			break
		}
	}
	if total < 687 {
		t.Fatal(total)
	}
	in := SaveCreationVersion{OperationID: domain.ID(), Name: "粗剪前", BranchID: pr.BranchID, ExpectedRevision: creationRevision(t, s, pr.ID)}
	v, replayed, e := s.SaveCreationVersion(ctx, p, pr.ID, in)
	if e != nil || replayed || len(v.Snapshot.Entities) < 65 || v.Coverage.RunSequences[own] != 620 {
		t.Fatal(v, e)
	}
	same, replayed, e := s.SaveCreationVersion(ctx, p, pr.ID, in)
	if e != nil || !replayed || same.ID != v.ID || same.Digest != v.Digest {
		t.Fatal("not idempotent", e)
	}
	bad := in
	bad.Name = "changed"
	if _, _, e = s.SaveCreationVersion(ctx, p, pr.ID, bad); errorCode(e) != "idempotency_conflict" {
		t.Fatal(e)
	}
	bad.OperationID = domain.ID()
	bad.ExpectedRevision--
	if _, _, e = s.SaveCreationVersion(ctx, p, pr.ID, bad); errorCode(e) != "revision_conflict" {
		t.Fatal(e)
	}
	before, e := s.CreationProcess(ctx, p, pr.ID, pr.BranchID, "", "", 100)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE runtime_runs SET state='succeeded',updated_at=now() WHERE id=$1`, own); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CreationProcess(ctx, p, pr.ID, pr.BranchID, "", before.NextCursor, 100); errorCode(e) != "revision_conflict" {
		t.Fatal("mutating live history must reject changed cursor", e)
	}
	frozen, e := s.CreationVersion(ctx, p, pr.ID, v.ID)
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, item := range frozen.Items {
		if item.ID == "run:"+own {
			found = true
			if item.State != "running" {
				t.Fatal("historical Run relabeled", item)
			}
		}
	}
	if !found {
		t.Fatal("missing original Run")
	}
	if frozen.Digest != v.Digest || frozen.Coverage.RunSequences[own] != 620 {
		t.Fatal("fixed manifest changed")
	}
	cursor = ""
	frozenCount := 0
	for {
		page, e := s.CreationProcess(ctx, p, pr.ID, pr.BranchID, v.ID, cursor, 100)
		if e != nil {
			t.Fatal(e)
		}
		frozenCount += len(page.Items)
		cursor = page.NextCursor
		if cursor == "" {
			break
		}
	}
	if frozenCount != len(v.Items) {
		t.Fatal("frozen page coverage", frozenCount)
	}
	// A commit appearing with an old timestamp must invalidate a live cursor.
	current, e := s.CreationProcess(ctx, p, pr.ID, pr.BranchID, "", "", 100)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `INSERT INTO runtime_events(event_id,run_id,seq,event_type,payload,occurred_at)VALUES($1,$2,621,'attempt.completed','{}',$3)`, domain.ID(), own, current.Watermark.AsOf.Add(-time.Second)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CreationProcess(ctx, p, pr.ID, pr.BranchID, "", current.NextCursor, 100); errorCode(e) != "revision_conflict" {
		t.Fatal("late history insertion accepted", e)
	}
	if _, e = s.CreationProcess(ctx, p, pr.ID, pr.BranchID, v.ID, "!broken", 100); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	// A current second member can read project edits, never the first author's
	// frozen private process or own Run payloads through this API.
	second := domain.ID()
	if _, e = s.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash)VALUES($1,'second','unused')`, second); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role)VALUES($1,$2,$3,'editor')`, domain.ID(), p.WorkspaceID, second); e != nil {
		t.Fatal(e)
	}
	p2 := p
	p2.UserID = second
	if _, e = s.CreationVersion(ctx, p2, pr.ID, v.ID); errorCode(e) != "not_found" {
		t.Fatal("other author opened frozen private process", e)
	}
	rows, e := s.CreationProcess(ctx, p2, pr.ID, pr.BranchID, "", "", 100)
	if e != nil {
		t.Fatal(e)
	}
	if rows.Watermark.RunCount != 0 || rows.Watermark.EventCount != 0 {
		t.Fatal("cross-author scope", rows.Watermark)
	}
}
func TestCreationVersionCompareCopyCASAndReadOnly(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	createEntity(t, s, p, pr)
	legacy, _ := json.Marshal(domain.Row{"format": "orafo-script-v1", "text": "保留的剧情正文", "messages": []domain.Row{{"role": "user", "text": "SECRET-OTHER-AUTHOR-CHAT"}}, "scriptStudio": domain.Row{"mode": "general", "section": "story", "issues": []string{}, "pendingInstruction": "SECRET-AUTO-INSTRUCTION", "paintFirst": true, "nodeSessions": domain.Row{"x": domain.Row{"messages": []domain.Row{{"text": "SECRET-SESSION"}}}}}})
	if _, e := s.Execute(ctx, p, envelope(p, pr, "entity.create", domain.Row{"id": domain.ID(), "type": "script", "title": "剧本", "content": string(legacy)}, nil, nil)); e != nil {
		t.Fatal(e)
	}
	save := func(name string) CreationVersion {
		v, _, e := s.SaveCreationVersion(ctx, p, pr.ID, SaveCreationVersion{OperationID: domain.ID(), Name: name, BranchID: pr.BranchID, ExpectedRevision: creationRevision(t, s, pr.ID)})
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	a := save("first")
	fixedRaw, _ := json.Marshal(a.Snapshot)
	if strings.Contains(string(fixedRaw), "SECRET-") || strings.Contains(string(fixedRaw), "pendingInstruction") || strings.Contains(string(fixedRaw), "paintFirst") || !strings.Contains(string(fixedRaw), "保留的剧情正文") {
		t.Fatal("fixed authoring snapshot retained chat/automatic launch or lost narrative", string(fixedRaw))
	}
	added := createEntity(t, s, p, pr)
	b := save("second")
	cmp, e := s.CompareCreationVersions(ctx, p, pr.ID, a.ID, b.ID)
	foundAdded := false
	for _, id := range cmp.Added {
		if id == added {
			foundAdded = true
		}
	}
	if e != nil || !foundAdded || cmp.ProcessAdded < 1 {
		t.Fatal(cmp, e)
	}
	copied, e := s.CopyCreationVersion(ctx, p, pr.ID, a.ID, domain.ID(), "从旧版另开")
	if e != nil {
		t.Fatal(e)
	}
	if copied.Project.ID == pr.ID {
		t.Fatal("copy reused project identity")
	}
	snap, e := s.Snapshot(ctx, p, copied.Project.ID)
	if e != nil || len(snap.Entities) != len(a.Snapshot.Entities) {
		t.Fatal("not frozen authoring graph", e)
	}
	copyRaw, _ := json.Marshal(snap.Entities)
	if strings.Contains(string(copyRaw), "pendingInstruction") || strings.Contains(string(copyRaw), "paintFirst") || strings.Contains(string(copyRaw), "SECRET-") {
		t.Fatal("opening copied project can replay private one-shot instructions")
	}
	var runs int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE project_id=$1`, copied.Project.ID).Scan(&runs); e != nil || runs != 0 {
		t.Fatal("copy dispatched", e)
	}
	rev := creationRevision(t, s, pr.ID)
	for i := 0; i < 2; i++ {
		if _, e = s.CreationVersion(ctx, p, pr.ID, a.ID); e != nil {
			t.Fatal(e)
		}
		if _, e = s.CreationVersions(ctx, p, pr.ID, pr.BranchID); e != nil {
			t.Fatal(e)
		}
	}
	if creationRevision(t, s, pr.ID) != rev {
		t.Fatal("read replay wrote project")
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.SaveCreationVersion(ctx, p, pr.ID, SaveCreationVersion{OperationID: domain.ID(), Name: "forbidden", ExpectedRevision: rev}); errorCode(e) != "forbidden" {
		t.Fatal("stale cached edit role", e)
	}
	if _, e = s.CreationVersion(ctx, p, pr.ID, a.ID); e != nil {
		t.Fatal(e)
	}
}
func TestCreationShareAllowlistIdempotencyRevocationAndSourceGeneration(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	creationTestRun(t, s, p, pr, p.UserID, 2)
	aid := domain.ID()
	if _, e := s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key)VALUES($1,$2,$3,'SECRET-ASSET-NAME','image/png',4,$4,'SECRET-STORAGE-KEY')`, aid, p.WorkspaceID, pr.ID, Hash("data")); e != nil {
		t.Fatal(e)
	}
	v, _, e := s.SaveCreationVersion(ctx, p, pr.ID, SaveCreationVersion{OperationID: domain.ID(), Name: "SECRET-VERSION-NAME", ExpectedRevision: creationRevision(t, s, pr.ID)})
	if e != nil {
		t.Fatal(e)
	}
	in := PrepareCreationShare{OperationID: domain.ID(), VersionID: v.ID, Mode: "process", AssetIDs: []string{aid}, ExpiresAt: time.Now().UTC().Add(time.Hour)}
	if _, _, e = s.PrepareCreationShare(ctx, p, pr.ID, in); errorCode(e) != "delivery_use_blocked" {
		t.Fatal("unknown rights were silently allowed", e)
	}
	policy := domain.UnknownAssetUseValues()
	policy.SourceName = "隔离测试自有原件"
	policy.Purposes = domain.AssetUsePurposes{Mode: "only", Values: []string{"public_distribution"}}
	policy.CommercialUse = "allowed"
	policy.OriginalDistribution = "allowed"
	policy.Expiry = domain.AssetUseExpiry{Mode: "none"}
	useSave(t, s, p, pr, useRead(t, s, p, pr, aid), policy)
	share, replayed, e := s.PrepareCreationShare(ctx, p, pr.ID, in)
	if e != nil || replayed || share.State != "prepared" || share.URL != "" {
		t.Fatal(share, e)
	}
	raw, _ := json.Marshal(share.Manifest)
	if strings.Contains(string(raw), "SECRET-") || strings.Contains(string(raw), "prompt") || strings.Contains(string(raw), "storageKey") {
		t.Fatal("public allowlist failed", string(raw))
	}
	if len(share.Manifest.Media) != 1 || share.Manifest.Media[0].ID != aid {
		t.Fatal(share.Manifest)
	}
	again, replayed, e := s.PrepareCreationShare(ctx, p, pr.ID, in)
	if e != nil || !replayed || again.ID != share.ID {
		t.Fatal("prepare replay", e)
	}
	bad := in
	bad.Mode = "result"
	if _, _, e = s.PrepareCreationShare(ctx, p, pr.ID, bad); errorCode(e) != "idempotency_conflict" {
		t.Fatal(e)
	}
	if _, e = s.PublicCreationShare(ctx, share.Token); errorCode(e) != "not_found" {
		t.Fatal("prepared token public", e)
	}
	if _, e = s.ChangeCreationShare(ctx, p, pr.ID, share.ID, "publish", CreationShareAction{OperationID: domain.ID(), Digest: "wrong"}); errorCode(e) != "revision_conflict" {
		t.Fatal(e)
	}
	publish := CreationShareAction{OperationID: domain.ID(), Digest: share.Digest}
	published, e := s.ChangeCreationShare(ctx, p, pr.ID, share.ID, "publish", publish)
	if e != nil || published.URL == "" {
		t.Fatal(e)
	}
	if _, e = s.ChangeCreationShare(ctx, p, pr.ID, share.ID, "publish", publish); e != nil {
		t.Fatal("publish replay", e)
	}
	if _, e = s.PublicCreationShare(ctx, share.Token); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `INSERT INTO source_publication_generations(asset_id,generation)VALUES($1,2)`, aid); e != nil {
		t.Fatal(e)
	}
	if _, e = s.PublicCreationShare(ctx, share.Token); errorCode(e) != "not_found" {
		t.Fatal("revoked source stayed public", e)
	}
	revoke := CreationShareAction{OperationID: domain.ID()}
	revoked, e := s.ChangeCreationShare(ctx, p, pr.ID, share.ID, "revoke", revoke)
	if e != nil || revoked.State != "revoked" {
		t.Fatal(e)
	}
	if _, e = s.PublicCreationShare(ctx, share.Token); errorCode(e) != "not_found" {
		t.Fatal(e)
	}
	if _, e = s.ChangeCreationShare(ctx, p, pr.ID, share.ID, "publish", publish); e != nil {
		t.Fatal("recover original receipt returns current revoked state", e)
	}
	var versions int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM creation_versions WHERE project_id=$1`, pr.ID).Scan(&versions); e != nil || versions != 1 {
		t.Fatal("share changed version", e)
	}
}
