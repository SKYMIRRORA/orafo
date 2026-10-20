package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"os"
	"path/filepath"
	"testing"
)

func TestCharacterMethodHTTPActualAdmissionIdentityControlAndOriginalRecovery(t *testing.T) {
	characterMethodHTTPExercise(t, false)
}
func TestCharacterMethodLiveTemporalFullHTTPPackageRestart(t *testing.T) {
	if os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS") == "" {
		t.Skip("requires isolated actual Temporal")
	}
	characterMethodHTTPExercise(t, true)
}
func characterMethodHTTPExercise(t *testing.T, live bool) {
	s, store := testAPI(t)
	ctx := context.Background()
	provider := newCharacterHTTPProvider(t, live)
	transport := httptest.NewServer(http.HandlerFunc(provider.serve))
	defer transport.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: transport.URL, Model: "synthetic-text", APIKey: "synthetic-only", AllowHTTP: true}, Image: gateway.Channel{Endpoint: transport.URL, Model: "image-01", APIKey: "synthetic-only", AllowHTTP: true}, ImageProtocol: "minimax", Client: transport.Client()}
	s.DomainMethods = harness.NewService(store.Pool, nil, g)
	s.DomainMethods.Repo.CharacterImageVerifier = s.Assets.VerifyCharacterMethodImage
	setup := request(s, "POST", "/api/v1/auth/setup", domain.Row{"name": "character-http-synthetic", "password": "local-character-test-only"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	p := data.Principal{WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), UserID: domain.String(domain.DecodeRow(session["user"]), "id"), Role: "owner"}
	project := asRow(t, request(s, "POST", "/api/v1/projects", domain.Row{"name": "explicit synthetic character HTTP", "kind": "blank"}, cookie, csrf), 201)
	projectID, branch := domain.String(project, "id"), domain.String(project, "branchId")
	scope := harness.Scope{WorkspaceID: p.WorkspaceID, ProjectID: projectID, BranchID: branch, ActorID: p.UserID}
	base := "/api/v1/projects/" + projectID + "/character-methods"
	saved, e := harness.ResolveSkill("orafo.character-package@1.0.0")
	if e != nil {
		t.Fatal(e)
	}
	ref := saved.ID + "@" + saved.Version
	install := domain.ID()
	var installed harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		pr, e := s.DomainMethods.Repo.MethodInstallPreview(ctx, scope, kind, install, ref, g)
		if e != nil || !pr.Ready {
			t.Fatal(pr, e)
		}
		installed, e = s.DomainMethods.Repo.ExecuteMethodInstall(ctx, scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: projectID, InstallID: install, Kind: kind, TargetRef: ref, ExpectedRevision: pr.ExpectedRevision, PreviewDigest: pr.Digest}, g)
		if e != nil {
			t.Fatal(e)
		}
	}
	entity := domain.ID()
	body, _ := json.Marshal(domain.Row{"id": entity, "type": "character", "title": "明确虚构角色", "content": "左眉浅疤"})
	asRow(t, request(s, "POST", "/api/v1/projects/"+projectID+"/commands", domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), Type: "entity.create", WorkspaceID: p.WorkspaceID, ProjectID: projectID, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Payload: body}, cookie, csrf), 200)
	sourceRequest := domain.CharacterMethodSourceRequestV1{SchemaVersion: 1, BranchID: branch, EntityID: entity, ExpectedRevision: 1, Description: "左眉浅疤，其他身份未知", SourceNature: "creative"}
	var source domain.CharacterMethodSourcePreviewV1
	sourceResponse := request(s, "POST", base+"/source-preview", sourceRequest, cookie, csrf)
	asRow(t, sourceResponse, 200)
	if e = json.Unmarshal(sourceResponse.Body.Bytes(), &source); e != nil {
		t.Fatal(e)
	}
	input := domain.CharacterMethodInputV1{SchemaVersion: 1, Source: sourceRequest, SourceDigest: source.SourceDigest, Directions: []domain.CharacterMethodDirectionV1{{ID: domain.ID(), Title: "自然", Instructions: "保持识别特征"}}, Size: "1024x1024", MaxRedoImages: 1, MaxConcurrent: 1, Budget: domain.CharacterMethodBudgetV1{MaxProviderOperations: 7, MaxImages: 7, MaxLocalOperations: 30, MaxDurationSeconds: 3600}}
	for _, slot := range []struct{ key, kind, view string }{{"front", "turnaround", "front"}, {"side", "turnaround", "side"}, {"back", "turnaround", "back"}, {"smile", "expression", ""}, {"walk", "pose", ""}} {
		input.Slots = append(input.Slots, domain.CharacterMethodViewSlotV1{Key: slot.key, Kind: slot.kind, View: slot.view, Title: slot.key, Intent: "明确对应画面意图", ProtectedTraits: "保留识别特征"})
	}
	in := harness.CharacterMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: branch, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}, Input: input}
	previewResponse := request(s, "POST", base+"/preview", in, cookie, csrf)
	asRow(t, previewResponse, 200)
	var preview harness.CharacterMethodPreviewV1
	if e = json.Unmarshal(previewResponse.Body.Bytes(), &preview); e != nil {
		t.Fatal(e)
	}
	create := harness.CreateCharacterMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}
	created := request(s, "POST", base+"/invocations", create, cookie, csrf)
	got := asRow(t, created, 200)
	if domain.String(got, "state") != "accepted" {
		t.Fatal(got)
	}
	path := base + "/invocations/" + in.InvocationID
	query := "?branchId=" + branch
	original := request(s, "GET", path+"/admission"+query, nil, cookie, "")
	asRow(t, original, 200)
	if string(created.Body.Bytes()) != string(original.Body.Bytes()) {
		t.Fatal("original GET did not recover exact admission")
	}
	for _, bad := range []struct {
		path   string
		cookie *http.Cookie
		csrf   string
	}{{base + "/invocations", nil, ""}, {base + "/invocations", cookie, ""}} {
		if r := request(s, "POST", bad.path, create, bad.cookie, bad.csrf); r.Code < 400 {
			t.Fatal("auth/CSRF accepted", r.Code)
		}
	}
	read := func() harness.CharacterMethodViewV1 {
		t.Helper()
		r := request(s, "GET", path+query, nil, cookie, "")
		asRow(t, r, 200)
		if r.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("view cached")
		}
		var v harness.CharacterMethodViewV1
		if e = json.Unmarshal(r.Body.Bytes(), &v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	action := func() domain.CharacterMethodActionV1 {
		v := read()
		return domain.CharacterMethodActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: branch, ExpectedRevision: v.Revision, SourceDigest: v.SourceDigest}
	}
	identity := domain.CharacterMethodIdentityRequestV1{Action: action(), Kind: "identity.save", DocumentID: domain.ID(), Reason: "explicit synthetic identity save", Body: &domain.DetailBody{SchemaVersion: 1, Name: "角色", SourceNature: "creative", SourceNote: "合成验收声明", Fields: map[string]domain.DetailValue{"distinctiveTraits": {Value: "左眉浅疤", Knowledge: "known"}, "bodyDescription": {Knowledge: "unknown"}, "identityDescription": {Knowledge: "unknown"}}}}
	posted := request(s, "POST", path+"/identity", CharacterMethodIdentityHTTPV1{Request: identity}, cookie, csrf)
	savedIdentity := asRow(t, posted, 200)
	if domain.String(savedIdentity, "state") != "applied" {
		t.Fatal(savedIdentity)
	}
	if read().Stage != "identity" {
		t.Fatal("save silently confirmed identity")
	}
	identity.Action = action()
	identity.Kind = "identity.confirm"
	identity.Body = nil
	identity.VersionID = domain.String(savedIdentity, "versionId")
	identity.ExpectedDocumentRevision = int64(domain.Number(savedIdentity, "documentRevision"))
	confirmed := asRow(t, request(s, "POST", path+"/identity", CharacterMethodIdentityHTTPV1{Request: identity}, cookie, csrf), 200)
	if domain.String(confirmed, "state") != "applied" || read().Stage != "direction" {
		t.Fatal(confirmed)
	}
	view := read()
	directionID := ""
	for _, item := range view.Items {
		if item.Kind == "direction" && item.Key == in.Input.Directions[0].ID {
			directionID = item.ID
		}
	}
	if directionID == "" {
		t.Fatal("original direction item missing")
	}
	media := harness.CharacterMethodMediaRequestV1{Action: action(), SessionID: domain.ID(), ItemID: directionID, Generation: 1}
	mediaPreview := request(s, "POST", path+"/media-preview", media, cookie, csrf)
	asRow(t, mediaPreview, 200)
	var mp harness.CharacterMethodMediaPreviewV1
	if e = json.Unmarshal(mediaPreview.Body.Bytes(), &mp); e != nil {
		t.Fatal(e)
	}
	mediaCreated := request(s, "POST", path+"/media", harness.CreateCharacterMethodMediaV1{Request: media, ExpectedPreviewDigest: mp.Digest}, cookie, csrf)
	if domain.String(asRow(t, mediaCreated, 200), "state") != "applied" {
		t.Fatal(mediaCreated.Body.String())
	}
	mediaGet := request(s, "GET", path+"/receipts/media/"+media.Action.MessageID+query, nil, cookie, "")
	asRow(t, mediaGet, 200)
	if mediaCreated.Body.String() != mediaGet.Body.String() {
		t.Fatal("media original receipt changed")
	}
	control := harness.CharacterMethodControlV1{Action: action(), Kind: "pause", Reason: "explicit synthetic pause"}
	paused := request(s, "POST", path+"/control", control, cookie, csrf)
	if domain.String(asRow(t, paused, 200), "state") != "applied" {
		t.Fatal(paused.Body.String())
	}
	prior := request(s, "GET", path+"/receipts/control/"+control.Action.MessageID+query, nil, cookie, "")
	asRow(t, prior, 200)
	if paused.Body.String() != prior.Body.String() {
		t.Fatal("control original receipt changed")
	}
	if read().Control != "pause" {
		t.Fatal("pause not visible")
	}
	// Read token can view the project projection, but cannot act as the owner.
	if e := store.GrantTier(ctx, p.WorkspaceID, "yuhua"); e != nil {
		t.Fatal(e)
	}
	token, e := store.IssueToken(ctx, p, "character-reader", "read")
	if e != nil {
		t.Fatal(e)
	}
	rawToken := domain.String(token, "token")
	req := httptest.NewRequest("GET", path+query, nil)
	req.Header.Set("Authorization", "Bearer "+rawToken)
	rr := httptest.NewRecorder()
	s.Router.ServeHTTP(rr, req)
	vr := asRow(t, rr, 200)
	if vr["canAct"] != false {
		t.Fatal("read token canAct")
	}
	invite, e := store.CreateInvitation(ctx, p, "viewer", 1)
	if e != nil {
		t.Fatal(e)
	}
	joined := request(s, "POST", "/api/v1/invitations/accept", domain.Row{"token": domain.String(invite, "token"), "name": "synthetic-character-viewer", "password": "local-character-viewer-password"}, nil, "")
	viewerSession := asRow(t, joined, 201)
	viewerCookie := joined.Result().Cookies()[0]
	reader := request(s, "GET", path+query, nil, viewerCookie, "")
	readRow := asRow(t, reader, 200)
	if readRow["canAct"] != false {
		t.Fatal("collaborator action proof exposed")
	}
	if receipt := request(s, "GET", path+"/admission"+query, nil, viewerCookie, ""); receipt.Code < 400 {
		t.Fatal("collaborator read author-only canonical admission")
	}
	if mutation := request(s, "POST", path+"/control", control, viewerCookie, domain.String(viewerSession, "csrfToken")); mutation.Code != 403 {
		t.Fatal("viewer mutated control", mutation.Code)
	}
	if _, e = store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, domain.String(domain.DecodeRow(viewerSession["user"]), "id")); e != nil {
		t.Fatal(e)
	}
	if revoked := request(s, "GET", path+query, nil, viewerCookie, ""); revoked.Code < 400 {
		t.Fatal("revoked collaborator retained view")
	}
	if dir := os.Getenv("ORAFO_CHARACTER_WIRE_DIR"); dir != "" {
		dir = filepath.Join(dir, t.Name())
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		for name, response := range map[string]*httptest.ResponseRecorder{"invocation-preview": previewResponse, "admission-post": created, "admission-get": original, "identity-save": posted, "media-preview": mediaPreview, "media-post": mediaCreated, "media-get": mediaGet, "control-post": paused, "control-get": prior, "collaborator-view": rr} {
			if e = os.WriteFile(filepath.Join(dir, name+".json"), response.Body.Bytes(), 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	if live {
		completeCharacterHTTPLive(t, s, store, g, p, scope, in, base, cookie, csrf, provider)
	}

}
