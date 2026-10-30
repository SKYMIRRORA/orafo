package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func privateSeriesArchiveFiles(t *testing.T, raw []byte) map[string][]byte {
	t.Helper()
	z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		t.Fatal("actual project ZIP", e)
	}
	files := map[string][]byte{}
	for _, file := range z.File {
		r, e := file.Open()
		if e != nil {
			t.Fatal(e)
		}
		files[file.Name], e = io.ReadAll(r)
		r.Close()
		if e != nil {
			t.Fatal(e)
		}
	}
	return files
}

func TestPrivateStorySeriesHTTPZIPAndImportedHistoryNeverPublishPrivateMetadata(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "archive-private-alice", "password": "private-archive-test-only"}, nil, "")
	alice := asRow(t, setup, 201)
	aliceCookie, csrf := setup.Result().Cookies()[0], domain.String(alice, "csrfToken")
	p := data.Principal{WorkspaceID: domain.String(domain.DecodeRow(alice["workspace"]), "id"), UserID: domain.String(domain.DecodeRow(alice["user"]), "id"), Role: "owner"}
	if e := store.GrantTier(ctx, p.WorkspaceID, "yuhua"); e != nil {
		t.Fatal(e)
	}
	invite := asRow(t, request(api, "POST", "/api/v1/invitations", domain.Row{"role": "editor", "expiresInHours": 24}, aliceCookie, csrf), 201)
	accept := request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invite["token"], "name": "archive-private-bob", "password": "private-archive-member-only"}, nil, "")
	bob := asRow(t, accept, 201)
	bobCookie := accept.Result().Cookies()[0]
	bobID := domain.String(domain.DecodeRow(bob["user"]), "id")
	root := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "公开可回开工程", "kind": "blank"}, aliceCookie, csrf), 201)
	source := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "单独来源工程", "kind": "blank"}, aliceCookie, csrf), 201)
	project, branch := domain.String(root, "id"), domain.String(root, "branchId")
	command := func(pr domain.Row, kind string, payload any, expected map[string]int64, entities []string) domain.Command {
		raw, e := json.Marshal(payload)
		if e != nil {
			t.Fatal(e)
		}
		return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: domain.String(pr, "id"), BranchID: domain.String(pr, "branchId"), Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: entities}, ExpectedRevisions: expected, Payload: raw, CorrelationID: domain.ID()}
	}
	run := func(c domain.Command) {
		t.Helper()
		body := httpLeaseCommand(t, api, aliceCookie, csrf, c)
		asRow(t, request(api, "POST", "/api/v1/projects/"+c.ProjectID+"/commands", body, aliceCookie, csrf), 200)
	}
	publicEntity, entity, script, seriesID, knowledgeID := domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID()
	example := domain.Row{"type": "story.series.save", "resourceType": "storySeries", "storySeries": domain.Row{"title": "PUBLIC_TUTORIAL_EXAMPLE"}}
	// richText is the existing note JSON document property. Its node attrs are
	// creator data; no new top-level property or production allowlist is added.
	richText := domain.Row{"type": "doc", "content": []domain.Row{{"type": "paragraph", "attrs": domain.Row{"example": example}, "content": []domain.Row{{"type": "text", "text": "用户编写的 JSON 教程示例。"}}}}}
	public := command(root, "entity.create", domain.Row{"id": publicEntity, "type": "note", "title": "公共审计保留原件", "content": "公开说明保留原字节 😀", "properties": domain.Row{"richText": richText}}, nil, []string{publicEntity})
	run(public)
	run(command(source, "entity.create", domain.Row{"id": entity, "type": "script", "title": "系列源原稿", "content": "", "properties": domain.Row{}}, nil, []string{entity}))
	doc := domain.ParseScript("她读到了那封信。", false)
	run(command(source, "script.initialize", domain.Row{"id": script, "entityId": entity, "blocks": doc.Blocks, "scenes": doc.Scenes}, map[string]int64{entity: 1}, []string{entity}))
	view, e := store.StoryState(ctx, p, domain.String(source, "id"), domain.String(source, "branchId"), script)
	if e != nil {
		t.Fatal(e)
	}
	b := view.Document.Blocks[0]
	anchor := domain.ScriptAnchor{SourceScriptID: script, SourceBranchID: domain.String(source, "branchId"), BlockID: b.ID, BlockContentRevision: b.ContentRevision, BlockSHA256: domain.ScriptHash(b.Text), ScriptRevision: view.Revision, Start: 0, End: len([]rune(b.Text)), OffsetUnit: "unicode_scalar", Quote: b.Text, SHA256: domain.ScriptHash(b.Text)}
	factID := domain.ID()
	run(command(source, "script.story-state.save", domain.Row{"id": script, "state": domain.StoryState{SchemaVersion: 1, Facts: []domain.StoryFact{{ID: factID, Claim: "她已读信", Evidence: []domain.ScriptAnchor{anchor}}}, Knowledge: []domain.StoryKnowledge{}, Obligations: []domain.StoryObligation{}}}, map[string]int64{script: view.Revision}, []string{entity}))
	member := domain.StorySeriesMember{ID: domain.ID(), ProjectID: domain.String(source, "id"), BranchID: domain.String(source, "branchId"), EntityID: entity, ScriptID: script, EpisodeOrder: 1}
	fixed, e := store.StorySeriesSource(ctx, p, project, branch, member)
	if e != nil {
		t.Fatal(e)
	}
	member = fixed.Pin
	b = fixed.Document.Blocks[0]
	seriesAnchor := domain.StorySeriesAnchor{MemberID: member.ID, Anchor: domain.StorySeriesAnchorPin{SourceScriptID: script, SourceBranchID: member.BranchID, BlockID: b.ID, BlockContentRevision: b.ContentRevision, BlockSHA256: domain.ScriptHash(b.Text), ScriptRevision: member.Revision, Start: 0, End: len([]rune(b.Text)), OffsetUnit: "unicode_scalar", SHA256: domain.ScriptHash(b.Text)}}
	title := "PRIVATE_SERIES_TITLE_" + domain.ID()
	series := domain.StorySeries{SchemaVersion: 1, Title: title, Members: []domain.StorySeriesMember{member}, Subjects: []domain.StorySeriesSubject{}, Knowledge: []domain.StorySeriesKnowledge{{ID: knowledgeID, Fact: domain.StorySeriesRecordRef{MemberID: member.ID, RecordID: factID}, SubjectKind: "audience", State: "known", Acquired: seriesAnchor, Uses: []domain.StorySeriesUse{}}}, Debts: []domain.StorySeriesDebt{}}
	private := command(root, domain.StorySeriesSaveCommand, domain.Row{"id": seriesID, "document": series}, map[string]int64{seriesID: 0}, []string{})
	run(private)
	secrets := []string{title, member.ID, script, knowledgeID, factID}
	expectedEntity := publicEntity
	assertPublicFiles := func(raw []byte) {
		t.Helper()
		files := privateSeriesArchiveFiles(t, raw)
		for _, name := range []string{"project.orafo.json", "audit.json"} {
			if len(files[name]) == 0 {
				t.Fatal("missing actual ZIP member", name)
			}
			for _, secret := range secrets {
				if bytes.Contains(files[name], []byte(secret)) {
					t.Fatalf("private series escaped through %s: %s", name, secret)
				}
			}
		}
		if !bytes.Contains(files["audit.json"], []byte(public.CommandID)) || !bytes.Contains(files["audit.json"], []byte("公开说明保留原字节 😀")) || !bytes.Contains(files["project.orafo.json"], []byte(expectedEntity)) {
			t.Fatal("ordinary public audit or canonical identity changed")
		}
		for _, name := range []string{"audit.json", "project.orafo.json"} {
			if !bytes.Contains(files[name], []byte("PUBLIC_TUTORIAL_EXAMPLE")) {
				t.Fatal("structured creator-authored marker example was removed", name)
			}
		}
	}
	export := func(project, branch string, cookie *http.Cookie) []byte {
		t.Helper()
		w := request(api, "GET", "/api/v1/projects/"+project+"/export?format=zip&branchId="+branch, nil, cookie, "")
		if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "zip") {
			t.Fatal("actual ZIP export", w.Code, w.Body.String())
		}
		return append([]byte(nil), w.Body.Bytes()...)
	}
	var current []byte
	for _, role := range []string{"editor", "owner"} {
		if _, e := store.Pool.Exec(ctx, `UPDATE memberships SET role=$3 WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, bobID, role); e != nil {
			t.Fatal(e)
		}
		asRow(t, request(api, "GET", "/api/v1/projects/"+project+"/story-series/"+seriesID+"?branchId="+branch, nil, bobCookie, ""), 404)
		asRow(t, request(api, "GET", "/api/v1/projects/"+project+"/story-series/commands/"+private.CommandID+"?branchId="+branch, nil, bobCookie, ""), 404)
		current = export(project, branch, bobCookie)
		assertPublicFiles(current)
	}
	assertPublicFiles(export(project, branch, aliceCookie))
	plain := request(api, "GET", "/api/v1/projects/"+project+"/export?format=json&branchId="+branch, nil, bobCookie, "")
	if plain.Code != 200 || !bytes.Contains(plain.Body.Bytes(), []byte(publicEntity)) {
		t.Fatal("public portable JSON identity lost", plain.Code)
	}
	for _, secret := range secrets {
		if bytes.Contains(plain.Body.Bytes(), []byte(secret)) {
			t.Fatal("private series escaped portable JSON", secret)
		}
	}

	// Simulate an older already-downloaded ZIP. Keep the original import record
	// verbatim while proving that its historical nested audit cannot re-export
	// another author's private data through a new project's public download.
	var originalPrivate, originalPublic []byte
	for commandID, dest := range map[string]*[]byte{private.CommandID: &originalPrivate, public.CommandID: &originalPublic} {
		if e := store.Pool.QueryRow(ctx, `SELECT to_jsonb(c) FROM commands c WHERE id=$1`, commandID).Scan(dest); e != nil {
			t.Fatal(e)
		}
	}
	legacy := rewriteArchive(t, current, func(files map[string][]byte) {
		audit := domain.Row{}
		if e := json.Unmarshal(files["audit.json"], &audit); e != nil {
			t.Fatal(e)
		}
		single := string(mustPrivateArchiveJSON(t, domain.Row{"commands": []json.RawMessage{originalPrivate, originalPublic}}))
		double := string(mustPrivateArchiveJSON(t, single))
		audit["imports"] = []any{domain.Row{"id": domain.ID(), "source_audit": domain.Row{"commands": []json.RawMessage{originalPrivate, originalPublic}, "events": []domain.Row{{"type": domain.StorySeriesSaveCommand, "payload": domain.Row{"document": series}}}}, "sourceSnapshot": domain.Row{"history": []json.RawMessage{originalPrivate, originalPublic}}, "sourceAudit": single, "snapshot": double}}
		files["audit.json"] = mustPrivateArchiveJSON(t, audit)
		var snapshot domain.Snapshot
		if e := json.Unmarshal(files["project.orafo.json"], &snapshot); e != nil {
			t.Fatal(e)
		}
		privateRow := domain.Row{}
		if e := json.Unmarshal(originalPrivate, &privateRow); e != nil {
			t.Fatal(e)
		}
		snapshot.History = append(snapshot.History, privateRow)
		files["project.orafo.json"] = mustPrivateArchiveJSON(t, snapshot)
	})
	imported := asRow(t, importRequest(api, legacy, "旧包回开仍保私有边界", domain.ID(), aliceCookie, csrf), 201)
	newProject := domain.DecodeRow(imported["project"])
	newID, newBranch := domain.String(newProject, "id"), domain.String(newProject, "branchId")
	expectedEntity = domain.String(domain.DecodeRow(imported["idMap"]), publicEntity)
	if !domain.ValidID(expectedEntity) || expectedEntity == publicEntity {
		t.Fatal("original import failed to remap public canonical identity")
	}
	var preservedBefore, preservedAfter string
	q := `SELECT jsonb_build_object('snapshot',source_snapshot,'audit',source_audit)::text FROM project_imports WHERE project_id=$1`
	if e := store.Pool.QueryRow(ctx, q, newID).Scan(&preservedBefore); e != nil || !strings.Contains(preservedBefore, title) || !strings.Contains(preservedBefore, knowledgeID) {
		t.Fatal("original immutable import source was rewritten or absent", e)
	}
	assertPublicFiles(export(newID, newBranch, bobCookie))
	if e := store.Pool.QueryRow(ctx, q, newID).Scan(&preservedAfter); e != nil || preservedBefore != preservedAfter {
		t.Fatal("portable projection rewrote original import evidence", e)
	}
	var runs int
	if e := store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs); e != nil || runs != 0 {
		t.Fatal("archive boundary created a Runtime Run", runs, e)
	}
}

func mustPrivateArchiveJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, e := json.Marshal(value)
	if e != nil {
		t.Fatal(e)
	}
	return raw
}
