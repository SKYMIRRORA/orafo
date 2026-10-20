package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func comicExample() (domain.ComicRequestV1, []string) {
	book, page := domain.ID(), domain.ID()
	ids := []string{book, page}
	edits := []domain.ComicEditV1{}
	placements := []domain.ComicLayerV1{}
	order := []string{}
	for i := 0; i < 6; i++ {
		id, layer := domain.ID(), domain.ID()
		ids = append(ids, id)
		p := domain.ComicPropertiesV1{Width: 400, Height: 300, Background: "#ffffff", Elements: []domain.ComicLayerV1{{ID: layer, Type: "text", X: 10, Y: 20, Width: 300, Height: 40, Opacity: 1, Text: "第一个可编辑句子 <>&", FontFamily: "sans-serif", FontSize: 20, FontWeight: 400, LineHeight: 1.2, Color: "#000000", ComicRole: "dialogue"}}, Comic: domain.ComicDocumentV1{SchemaVersion: 1, Role: "panel", Panel: &domain.ComicPanelV1{VisualAction: "沿河行走", Anchors: []domain.ComicAnchorV1{}}, PartRevisions: map[string]int64{}}}
		edits = append(edits, domain.ComicEditV1{EntityID: id, Create: &domain.ComicCreateV1{Type: "panel", Title: "叙事格", BoardItemID: domain.ID(), X: float64(i * 400)}, Properties: p})
		placement := domain.ID()
		order = append(order, placement)
		placements = append(placements, domain.ComicLayerV1{ID: placement, Type: "panel", X: float64(i % 2 * 400), Y: float64(i / 2 * 300), Width: 400, Height: 300, Opacity: 1, Placement: &domain.ComicPlacementV1{SourceEntityID: id, Fit: "contain", ClipToFrame: true, BorderColor: "#000000", BorderWidth: 1}})
	}
	// An additional independent use of panel 1 is explicitly in readingOrder.
	repeated := placements[0]
	repeated.ID = domain.ID()
	repeated.X = 30
	repeated.Y = 30
	repeated.Width = 100
	repeated.Height = 75
	placements = append(placements, repeated)
	order = append(order, repeated.ID)
	edits = append(edits, domain.ComicEditV1{EntityID: page, Create: &domain.ComicCreateV1{Type: "design", Title: "第一页", BoardItemID: domain.ID()}, Properties: domain.ComicPropertiesV1{Width: 800, Height: 1200, Background: "#ffffff", Elements: placements, Comic: domain.ComicDocumentV1{SchemaVersion: 1, Role: "page", Page: &domain.ComicPageV1{BookEntityID: book, ReadingOrder: order}, PartRevisions: map[string]int64{}}}}, domain.ComicEditV1{EntityID: book, Create: &domain.ComicCreateV1{Type: "sequence", Title: "可编辑漫画", BoardItemID: domain.ID()}, Properties: domain.ComicPropertiesV1{Comic: domain.ComicDocumentV1{SchemaVersion: 1, Role: "book", Book: &domain.ComicBookV1{Format: "page", PageOrder: []string{page}, ReadingDirection: "ltr", MinimumFontPx: 15, SafeInsetPx: 12}, PartRevisions: map[string]int64{}}}})
	return domain.ComicRequestV1{SchemaVersion: 1, Edits: edits, Reason: "明确创建一页六格及同格独立使用"}, ids
}
func comicCommand(p Principal, project domain.Project, r domain.ComicRequestV1, ids []string, revs map[string]int64) domain.Command {
	if revs == nil {
		revs = map[string]int64{}
		for _, id := range ids {
			revs[id] = 0
		}
	}
	return envelope(p, project, domain.ComicCommand, domain.Row{"request": r, "planDigest": ""}, ids, revs)
}
func comicPreviewCommand(t *testing.T, s *Store, p Principal, c domain.Command) domain.ComicPlanV1 {
	t.Helper()
	v, e := s.PreviewComicCommand(context.Background(), p, c)
	if e != nil {
		t.Fatal("preview", e)
	}
	return v
}
func comicSnapshot(t *testing.T, s *Store, p Principal, proj domain.Project) domain.Snapshot {
	t.Helper()
	v, e := s.SnapshotBranch(context.Background(), p, proj.ID, proj.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func comicEntity(t *testing.T, v domain.Snapshot, id string) domain.Row {
	t.Helper()
	for _, e := range v.Entities {
		if domain.String(e, "id") == id {
			return e
		}
	}
	t.Fatal("missing", id)
	return nil
}
func TestComicPGSixPanelPreviewReceiptUndoAndImport(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	r, ids := comicExample()
	c := comicCommand(p, proj, r, ids, nil)
	before := comicSnapshot(t, s, p, proj)
	plan := comicPreviewCommand(t, s, p, c)
	afterPreview := comicSnapshot(t, s, p, proj)
	if !reflect.DeepEqual(before, afterPreview) {
		t.Fatal("preview wrote")
	}
	if len(plan.Changes) != 16 {
		t.Fatal(len(plan.Changes))
	}
	result, e := s.Execute(ctx, p, plan.Command)
	if e != nil {
		t.Fatal("apply", e)
	}
	receipt, e := s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, c.CommandID)
	if e != nil || receipt.State != "accepted" || receipt.Result.EventID != result.EventID {
		t.Fatal(receipt, e)
	}
	filmWire(t, "comic-create-preview", plan)
	filmWire(t, "comic-create-receipt", receipt)
	snapshot := comicSnapshot(t, s, p, proj)
	if len(domain.ComicUses(ids[2], snapshot.Entities)) != 2 {
		t.Fatal("reused panel lost")
	}
	if _, e = ValidateArchiveGraph(snapshot); e != nil {
		t.Fatal("archive", e)
	}
	imported, e := s.ImportProject(ctx, p, domain.ID(), strings.Repeat("a", 64), "重开的六格", snapshot, map[string]domain.Row{}, json.RawMessage(`{}`))
	if e != nil {
		t.Fatal("import", e)
	}
	filmWire(t, "comic-import", imported)
	imp := comicSnapshot(t, s, p, imported.Project)
	if e := domain.ValidateComicGraph(imp.Entities, imp.Assets, imp.Takes); e != nil {
		t.Fatal("import graph", e)
	}
	originalPage, _, _ := domain.ComicPropertiesFrom(comicEntity(t, snapshot, ids[1])["properties"])
	importedPage, _, _ := domain.ComicPropertiesFrom(comicEntity(t, imp, imported.IDMap[ids[1]])["properties"])
	if !reflect.DeepEqual(originalPage.Comic.Page.ReadingOrder, importedPage.Comic.Page.ReadingOrder) || importedPage.Comic.Page.BookEntityID != imported.IDMap[ids[0]] {
		t.Fatal("page/local identity mapping")
	}
	if len(domain.ComicUses(imported.IDMap[ids[2]], imp.Entities)) != 2 {
		t.Fatal("imported shared uses")
	}
	changed := comicEntity(t, imp, imported.IDMap[ids[2]])
	props, _, _ := domain.ComicPropertiesFrom(changed["properties"])
	props.Elements[0].Text = "重开后修改一句"
	change := envelope(p, imported.Project, "entity.update", domain.Row{"id": changed["id"], "properties": props.Row()}, []string{domain.String(changed, "id")}, map[string]int64{domain.String(changed, "id"): 1})
	if _, e = executeWithEditLeases(t, s, ctx, p, change); e != nil {
		t.Fatal(e)
	}
	refreshed := comicSnapshot(t, s, p, imported.Project)
	if _, e = ValidateArchiveGraph(refreshed); e != nil {
		t.Fatal("re-export", e)
	}
	for _, ent := range imp.Entities {
		if ent["id"] == changed["id"] {
			continue
		}
		if !reflect.DeepEqual(ent, comicEntity(t, refreshed, domain.String(ent, "id"))) {
			t.Fatal("unrelated imported entity changed")
		}
	}
	filmWire(t, "comic-imported-refreshed", refreshed)
	// Creation undo is exact and preserves all old generic rows.
	revs := map[string]int64{}
	for _, ch := range result.Changes {
		revs[ch.ResourceID] = int64(domain.Number(ch.After, "revision"))
	}
	u := comicCommand(p, proj, domain.ComicRequestV1{SchemaVersion: 1, UndoOriginalCommandID: c.CommandID, Reason: "撤回本次新建"}, ids, revs)
	up := comicPreviewCommand(t, s, p, u)
	if _, e = executeWithEditLeases(t, s, ctx, p, up.Command); e != nil {
		t.Fatal("undo", e)
	}
	receipt, e = s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, c.CommandID)
	if e != nil || receipt.UndoneBy == nil {
		t.Fatal("undo receipt", receipt, e)
	}
	if len(comicSnapshot(t, s, p, proj).Entities) != len(before.Entities) {
		t.Fatal("extra original entities")
	}
}
func TestComicPGGenericRevisionLeaseAndConcurrentPreview(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	r, ids := comicExample()
	plan := comicPreviewCommand(t, s, p, comicCommand(p, proj, r, ids, nil))
	if _, e := s.Execute(ctx, p, plan.Command); e != nil {
		t.Fatal(e)
	}
	ent := comicEntity(t, comicSnapshot(t, s, p, proj), ids[2])
	props, _, _ := domain.ComicPropertiesFrom(ent["properties"])
	props.Elements[0].Text = "局部更正"
	req := domain.ComicRequestV1{SchemaVersion: 1, Edits: []domain.ComicEditV1{{EntityID: ids[2], Properties: props}}, Reason: "更正一句"}
	next := comicPreviewCommand(t, s, p, comicCommand(p, proj, req, []string{ids[2]}, map[string]int64{ids[2]: 1}))
	if _, e := s.Execute(ctx, p, next.Command); errorCode(e) != "lease_required" {
		t.Fatal("lease", e)
	}
	client := newCollabClient(t, s, p, proj)
	proof := client.acquire(t, s, "document", ids[2])
	next.Command.EditLeases = []domain.EditLeaseProof{proof}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := s.Execute(ctx, p, next.Command); errs <- e }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	row := comicEntity(t, comicSnapshot(t, s, p, proj), ids[2])
	newprops, _, _ := domain.ComicPropertiesFrom(row["properties"])
	if newprops.Comic.PartRevisions["layer:"+props.Elements[0].ID] != 2 {
		t.Fatal("not once")
	}
	forged := newprops
	forged.Comic.PartRevisions = map[string]int64{"metadata": 1}
	g := envelope(p, proj, "entity.update", domain.Row{"id": ids[2], "properties": forged.Row()}, []string{ids[2]}, map[string]int64{ids[2]: 2})
	g.EditLeases = []domain.EditLeaseProof{proof}
	if _, e := s.Execute(ctx, p, g); errorCode(e) != "revision_conflict" {
		t.Fatal("forged", e)
	}
	newprops.Elements[0].Text = "generic新正文"
	g = envelope(p, proj, "entity.update", domain.Row{"id": ids[2], "properties": newprops.Row()}, []string{ids[2]}, map[string]int64{ids[2]: 2})
	if _, e := s.Execute(ctx, p, g); errorCode(e) != "lease_required" {
		t.Fatal("generic lease", e)
	}
	g.EditLeases = []domain.EditLeaseProof{proof}
	if _, e := s.Execute(ctx, p, g); e != nil {
		t.Fatal(e)
	}
	stale := next.Command
	stale.CommandID = domain.ID()
	stale.EditLeases = nil
	if _, e := s.Execute(ctx, p, stale); errorCode(e) != "command_rejected" {
		t.Fatal("stale", e)
	}
	receipt, e := s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, stale.CommandID)
	if e != nil || receipt.State != "rejected" {
		t.Fatal(receipt, e)
	}
	filmWire(t, "comic-stale-rejected", receipt)
}

func TestComicPGPartialUndoABAAndOriginalTextRevision(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	r, ids := comicExample()
	initial := comicPreviewCommand(t, s, p, comicCommand(p, proj, r, ids, nil))
	if _, e := s.Execute(ctx, p, initial.Command); e != nil {
		t.Fatal(e)
	}
	id := ids[2]
	client := newCollabClient(t, s, p, proj)
	proof := client.acquire(t, s, "document", id)
	get := func() domain.Row { return comicEntity(t, comicSnapshot(t, s, p, proj), id) }
	apply := func(next domain.ComicPropertiesV1) domain.Command {
		t.Helper()
		row := get()
		request := domain.ComicRequestV1{SchemaVersion: 1, Reason: "局部编辑", Edits: []domain.ComicEditV1{{EntityID: id, Properties: next}}}
		plan := comicPreviewCommand(t, s, p, comicCommand(p, proj, request, []string{id}, map[string]int64{id: int64(domain.Number(row, "revision"))}))
		plan.Command.EditLeases = []domain.EditLeaseProof{proof}
		if _, e := s.Execute(ctx, p, plan.Command); e != nil {
			t.Fatal(e)
		}
		return plan.Command
	}
	props, _, _ := domain.ComicPropertiesFrom(get()["properties"])
	originalText := props.Elements[0].Text
	props.Elements[0].Text = "第一次更正"
	first := apply(props)
	props, _, _ = domain.ComicPropertiesFrom(get()["properties"])
	props.Elements = append(props.Elements, domain.ComicLayerV1{ID: domain.ID(), Type: "rect", Width: 10, Height: 10, Opacity: 1, Color: "#00ff00"})
	apply(props)
	u := comicCommand(p, proj, domain.ComicRequestV1{SchemaVersion: 1, UndoOriginalCommandID: first.CommandID, Reason: "只撤回一句"}, []string{id}, map[string]int64{id: 3})
	up := comicPreviewCommand(t, s, p, u)
	up.Command.EditLeases = []domain.EditLeaseProof{proof}
	if _, e := s.Execute(ctx, p, up.Command); e != nil {
		t.Fatal(e)
	}
	props, _, _ = domain.ComicPropertiesFrom(get()["properties"])
	if props.Elements[0].Text != originalText || len(props.Elements) != 2 || props.Elements[1].Color != "#00ff00" {
		t.Fatal("partial undo overwrote unrelated layer")
	}
	// Existing TextRevision writes the same original text layer and uses document lease.
	row := get()
	target := domain.TextRevisionTarget{Kind: "design-layer", ResourceID: id, PartID: props.Elements[0].ID}
	textReq := domain.TextRevisionRequestV1{ProposalID: domain.ID(), BranchID: proj.BranchID, Changes: []domain.TextRevisionEdit{{Target: target, ExpectedRevision: int64(domain.Number(row, "revision")), BeforeSHA256: Hash(props.Elements[0].Text), After: "原文字修订路径"}}, SpeechMarks: []domain.SpeechRevisionMark{}}
	tp, e := s.PreviewTextRevision(ctx, p, proj.ID, textReq)
	if e != nil {
		t.Fatal(e)
	}
	tc := envelope(p, proj, "content.revision.apply", domain.Row{"plan": tp.Plan}, tp.CommandScope.EntityIDs, tp.ExpectedRevisions)
	tc.Scope = tp.CommandScope
	if _, e = s.Execute(ctx, p, tc); errorCode(e) != "lease_required" {
		t.Fatal("text lease", e)
	}
	tc.EditLeases = []domain.EditLeaseProof{proof}
	if _, e = s.Execute(ctx, p, tc); e != nil {
		t.Fatal("text", e)
	}
	props, _, _ = domain.ComicPropertiesFrom(get()["properties"])
	if props.Comic.PartRevisions["layer:"+target.PartID] != 4 {
		t.Fatal("text bypassed part revision", props.Comic.PartRevisions)
	}
	// Same-value restoration is still a newer part version and cannot be overwritten.
	props.Elements[0].Text = "B"
	b := apply(props)
	props, _, _ = domain.ComicPropertiesFrom(get()["properties"])
	props.Elements[0].Text = "C"
	apply(props)
	props, _, _ = domain.ComicPropertiesFrom(get()["properties"])
	props.Elements[0].Text = "B"
	apply(props)
	row = get()
	bad := comicCommand(p, proj, domain.ComicRequestV1{SchemaVersion: 1, UndoOriginalCommandID: b.CommandID, Reason: "不能覆盖后续同值决定"}, []string{id}, map[string]int64{id: int64(domain.Number(row, "revision"))})
	if _, e = s.PreviewComicCommand(ctx, p, bad); errorCode(e) != "undo_conflict" {
		t.Fatal("ABA undo", e)
	}
	var n int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM text_revision_admissions WHERE id=$1`, bad.CommandID).Scan(&n); e != nil || n != 0 {
		t.Fatal("preview recorded rejection", e, n)
	}
}
func TestComicPGLeaseOldClientAndRevokedMembership(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	r, ids := comicExample()
	initial := comicPreviewCommand(t, s, p, comicCommand(p, proj, r, ids, nil))
	if _, e := s.Execute(ctx, p, initial.Command); e != nil {
		t.Fatal(e)
	}
	id := ids[2]
	old := newCollabClient(t, s, p, proj)
	proof := old.acquire(t, s, "document", id)
	row := comicEntity(t, comicSnapshot(t, s, p, proj), id)
	props, _, _ := domain.ComicPropertiesFrom(row["properties"])
	props.Elements[0].Text = "待提交"
	plan := comicPreviewCommand(t, s, p, comicCommand(p, proj, domain.ComicRequestV1{SchemaVersion: 1, Reason: "编辑", Edits: []domain.ComicEditV1{{EntityID: id, Properties: props}}}, []string{id}, map[string]int64{id: 1}))
	plan.Command.EditLeases = []domain.EditLeaseProof{proof}
	if _, e := s.Pool.Exec(ctx, `UPDATE edit_leases SET expires_at=clock_timestamp()-interval '1 second' WHERE resource_id=$1`, id); e != nil {
		t.Fatal(e)
	}
	next := newCollabClient(t, s, p, proj)
	newProof := next.acquire(t, s, "document", id)
	if _, e := s.Execute(ctx, p, plan.Command); errorCode(e) != "lease_lost" {
		t.Fatal("old lease", e)
	}
	receipt, e := s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, plan.Command.CommandID)
	if e != nil || receipt.State != "not_found" {
		t.Fatal("temporary lease poisoned request", receipt, e)
	}
	plan.Command.EditLeases = []domain.EditLeaseProof{newProof}
	if _, e = s.Execute(ctx, p, plan.Command); e != nil {
		t.Fatal("correct proof same ID", e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now(),revision=revision+1 WHERE user_id=$1 AND workspace_id=$2`, p.UserID, p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, plan.Command.CommandID); errorCode(e) != "not_found" {
		t.Fatal("revoked read", e)
	}
}

func TestComicPGBranchForkRemapsOriginalGraphAndMergeIsExplicitlyUnavailable(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	r, ids := comicExample()
	plan := comicPreviewCommand(t, s, p, comicCommand(p, proj, r, ids, nil))
	if _, e := s.Execute(ctx, p, plan.Command); e != nil {
		t.Fatal(e)
	}
	before := comicSnapshot(t, s, p, proj)
	fork, _ := forkFixture(t, s, p, proj)
	if e := domain.ValidateComicGraph(fork.Entities, fork.Assets, fork.Takes); e != nil {
		t.Fatal("fork graph", e)
	}
	var original, cloned domain.ComicPropertiesV1
	original, _, _ = domain.ComicPropertiesFrom(comicEntity(t, before, ids[1])["properties"])
	for _, ent := range fork.Entities {
		cp, ok, _ := domain.ComicPropertiesFrom(ent["properties"])
		if ok && cp.Comic.Page != nil {
			cloned = cp
		}
	}
	if cloned.Comic.Page == nil || cloned.Comic.Page.BookEntityID == original.Comic.Page.BookEntityID || !reflect.DeepEqual(cloned.Comic.Page.ReadingOrder, original.Comic.Page.ReadingOrder) || cloned.Elements[0].Placement.SourceEntityID == original.Elements[0].Placement.SourceEntityID || cloned.Elements[0].Placement.SourceEntityID != cloned.Elements[6].Placement.SourceEntityID {
		t.Fatal("fork refs or local uses", cloned)
	}
	if !reflect.DeepEqual(original.Comic.PartRevisions, cloned.Comic.PartRevisions) {
		t.Fatal("fork reset server parts")
	}
	if _, e := s.BranchDiff(ctx, p, proj.ID, fork.Project.BranchID, proj.BranchID); errorCode(e) != "unsupported_schema" {
		t.Fatal("merge advertised unsupported comic authority", e)
	}
	after := comicSnapshot(t, s, p, proj)
	if !reflect.DeepEqual(before.Entities, after.Entities) {
		t.Fatal("fork mutated original graph")
	}
	filmWire(t, "comic-fork", fork)
}

func TestComicLegacyPropertiesNoChangeRemainsNoChange(t *testing.T) {
	s, p, proj := fixture(t)
	id := createEntity(t, s, p, proj)
	ctx := context.Background()
	snap := comicSnapshot(t, s, p, proj)
	ent := comicEntity(t, snap, id)
	c := envelope(p, proj, "entity.update", domain.Row{"id": id, "properties": ent["properties"]}, []string{id}, map[string]int64{id: 1})
	if _, e := s.Execute(ctx, p, c); errorCode(e) != "no_change" {
		t.Fatal("legacy semantic no-change altered", e)
	}
	after := comicSnapshot(t, s, p, proj)
	if !reflect.DeepEqual(snap, after) {
		t.Fatal("legacy snapshot changed")
	}
	r, ids := comicExample()
	initial := comicPreviewCommand(t, s, p, comicCommand(p, proj, r, ids, nil))
	if _, e := s.Execute(ctx, p, initial.Command); e != nil {
		t.Fatal(e)
	}
	ent = comicEntity(t, comicSnapshot(t, s, p, proj), ids[2])
	props, _, _ := domain.ComicPropertiesFrom(ent["properties"])
	request := domain.ComicRequestV1{SchemaVersion: 1, Reason: "原样未变", Edits: []domain.ComicEditV1{{EntityID: ids[2], Properties: props}}}
	if _, e := s.PreviewComicCommand(ctx, p, comicCommand(p, proj, request, []string{ids[2]}, map[string]int64{ids[2]: 1})); errorCode(e) != "no_change" {
		t.Fatal("comic no-change altered", e)
	}
}
