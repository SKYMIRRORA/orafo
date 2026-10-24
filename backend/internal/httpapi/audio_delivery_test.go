package httpapi

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func audioDeliveryHTTPFixture(t *testing.T) (assetSearchHTTPFixture, AudioDeliveryPlanResponse, data.AudioDeliveryRequest) {
	t.Helper()
	f := newAssetSearchHTTPFixture(t)
	t.Cleanup(f.api.Media.Close)
	// Independently generated mono PCM16 source: 1002 ms at 48 kHz.
	// Keep the 1001 ms programme one millisecond inside imported source bounds.
	samples := 48096
	raw := make([]byte, 44+samples*2)
	copy(raw, "RIFF")
	binary.LittleEndian.PutUint32(raw[4:], uint32(len(raw)-8))
	copy(raw[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(raw[16:], 16)
	binary.LittleEndian.PutUint16(raw[20:], 1)
	binary.LittleEndian.PutUint16(raw[22:], 1)
	binary.LittleEndian.PutUint32(raw[24:], 48000)
	binary.LittleEndian.PutUint32(raw[28:], 96000)
	binary.LittleEndian.PutUint16(raw[32:], 2)
	binary.LittleEndian.PutUint16(raw[34:], 16)
	copy(raw[36:], "data")
	binary.LittleEndian.PutUint32(raw[40:], uint32(samples*2))
	for i := 0; i < samples; i++ {
		v := int16(math.Sin(float64(i)*2*math.Pi*440/48000) * 8000)
		binary.LittleEndian.PutUint16(raw[44+i*2:], uint16(v))
	}
	asset := f.upload(t, "独立合成 1002ms.wav", string(raw))
	snap, e := f.store.Snapshot(context.Background(), f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	var entity, take, track string
	for _, v := range snap.Takes {
		if domain.String(v, "assetId") == asset.ID {
			entity, take = domain.String(v, "entityId"), domain.String(v, "id")
		}
	}
	for _, v := range snap.Tracks {
		if domain.String(v, "kind") == "audio" {
			track = domain.String(v, "id")
		}
	}
	id := domain.ID()
	payload, _ := json.Marshal(domain.Row{"id": id, "entityId": entity, "takeId": take, "trackId": track, "kind": "media", "startTick": 0, "sourceInTick": 0, "durationTick": 1001, "timebase": 1000, "sourceTimebase": 1000, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1})
	command := domain.Command{CommandID: domain.ID(), Type: "clip.upsert", SchemaVersion: 1, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: []string{entity}, UsageIDs: []string{id}}, ExpectedRevisions: map[string]int64{id: 0}, Payload: payload, CorrelationID: domain.ID()}
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, command), f.cookie, f.csrf), 200)
	before := programHTTPState(t, f)
	w := request(f.api, "GET", "/api/v1/projects/"+f.project.ID+"/audio-render-plan?branchId="+f.project.BranchID, nil, f.cookie, "")
	asRow(t, w, 200)
	var plan AudioDeliveryPlanResponse
	if e = json.Unmarshal(w.Body.Bytes(), &plan); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(before, programHTTPState(t, f)) {
		t.Fatal("GET plan changed business data")
	}
	if plan.Plan.Output.AudioSampleCount != 48048 || plan.Plan.Output.ProgramDurationTick != 1001 || len(plan.Plan.Usages) != 1 || len(plan.Plan.Sources) != 1 || !strings.HasPrefix(plan.Plan.Sources[0].MIMEType, "audio/") || plan.Plan.Audio.Contributors[0].Envelope != nil {
		t.Fatal("audio-only exact plan", plan.Plan)
	}
	if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("plan cacheable")
	}
	p := plan.Plan
	body := data.AudioDeliveryRequest{ID: domain.ID(), ActorID: f.actor.UserID, WorkspaceID: f.actor.WorkspaceID, BranchID: p.Scope.BranchID, ExpectedPlanDigest: p.PlanDigest, ExpectedProfileDigest: p.ExecutionProfile.Digest, ProjectRevision: p.Scope.ProjectRevision, BranchHeadRevision: p.Scope.BranchHeadRevision, TimelineRevision: p.Scope.TimelineRevision}
	f.api.AudioDeliveryReady = func(context.Context) error { return nil }
	return f, plan, body
}
func audioReceipt(t *testing.T, w *httptest.ResponseRecorder, status int) data.AudioDeliveryReceipt {
	t.Helper()
	asRow(t, w, status)
	var v data.AudioDeliveryReceipt
	if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	if v.Kind != domain.AudioRenderKindV1 || v.SchemaVersion != 1 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("wrong receipt identity or cache")
	}
	return v
}
func audioExportCount(t *testing.T, f assetSearchHTTPFixture) int {
	t.Helper()
	var n int
	if e := f.store.Pool.QueryRow(context.Background(), "SELECT count(*) FROM media_exports").Scan(&n); e != nil {
		t.Fatal(e)
	}
	return n
}

func TestAudioDeliveryHTTPReadOnlyExactPlanAndInvalidRequests(t *testing.T) {
	f, _, body := audioDeliveryHTTPFixture(t)
	base := "/api/v1/projects/" + f.project.ID
	planURL := base + "/audio-render-plan?branchId=" + body.BranchID
	for _, suffix := range []string{"&branchId=" + body.BranchID, "&width=1920", "&projectRevision=0", "&timelineRevision=9007199254740992", "&mode=final"} {
		asRow(t, request(f.api, "GET", planURL+suffix, nil, f.cookie, ""), 400)
	}
	asRow(t, request(f.api, "GET", planURL+"&projectRevision=9007199254740991", nil, f.cookie, ""), 409)
	f.api.AudioDeliveryReady = nil
	asRow(t, request(f.api, "POST", base+"/audio-renders", body, f.cookie, f.csrf), 503)
	f.api.AudioDeliveryReady = func(context.Context) error { return nil }
	original, _ := json.Marshal(body)
	for _, key := range []string{"id", "actorId", "workspaceId", "branchId", "expectedPlanDigest", "expectedProfileDigest", "projectRevision", "branchHeadRevision", "timelineRevision", "targets"} {
		t.Run("required-"+key, func(t *testing.T) {
			var row domain.Row
			_ = json.Unmarshal(original, &row)
			delete(row, key)
			asRow(t, request(f.api, "POST", base+"/audio-renders", row, f.cookie, f.csrf), 400)
		})
	}
	for _, change := range []domain.Row{{"actorId": domain.ID()}, {"workspaceId": domain.ID()}, {"targets": domain.Row{"integratedLufs": -16, "toleranceLu": nil, "maxTruePeakDbtp": nil}}, {"targets": domain.Row{"integratedLufs": nil, "toleranceLu": nil, "maxTruePeakDbtp": 1}}, {"graph": "arbitrary-filter"}} {
		var row domain.Row
		_ = json.Unmarshal(original, &row)
		status := 400
		for k, v := range change {
			row[k] = v
			if k == "actorId" || k == "workspaceId" {
				status = 403
			}
		}
		asRow(t, request(f.api, "POST", base+"/audio-renders", row, f.cookie, f.csrf), status)
	}
	for _, raw := range []string{string(original[:len(original)-1]) + `,"id":"` + body.ID + `"}`, strings.Replace(string(original), `"targets":{`, `"targets":{"toleranceLu":null,`, 1), string(original[:len(original)-1]) + `,"ID":"` + domain.ID() + `"}`, string(original[:len(original)-1]) + `,"TargetSource":null}`, string(original) + ` {}`, "null", "[{}]", strings.Repeat(" ", 16385) + string(original)} {
		req := httptest.NewRequest("POST", base+"/audio-renders", strings.NewReader(raw))
		req.AddCookie(f.cookie)
		req.Header.Set("X-CSRF-Token", f.csrf)
		w := httptest.NewRecorder()
		f.api.ServeHTTP(w, req)
		asRow(t, w, 400)
	}
	if audioExportCount(t, f) != 0 {
		t.Fatal("invalid requests created exports")
	}
}
func TestAudioDeliveryHTTPConcurrentReplayOriginalScopeAndCancel(t *testing.T) {
	f, plan, body := audioDeliveryHTTPFixture(t)
	base := "/api/v1/projects/" + f.project.ID
	var calls atomic.Int32
	compile := f.api.AudioDeliveryCompiler
	f.api.AudioDeliveryCompiler = func(c context.Context, p data.Principal, project, branch string) (domain.Snapshot, domain.AudioRenderPlanV1, error) {
		calls.Add(1)
		return compile(c, p, project, branch)
	}
	var wg sync.WaitGroup
	responses := make(chan *httptest.ResponseRecorder, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			responses <- request(f.api, "POST", base+"/audio-renders", body, f.cookie, f.csrf)
		}()
	}
	wg.Wait()
	close(responses)
	for w := range responses {
		v := audioReceipt(t, w, 202)
		if v.ID != body.ID || v.Status != "queued" || v.PlanDigest != plan.Plan.PlanDigest || string(v.Report) != "null" || v.TargetCheck.Overall != "not-configured" {
			t.Fatal(v)
		}
	}
	if audioExportCount(t, f) != 1 {
		t.Fatal("concurrent duplicate")
	}
	// Response may be lost: GET and matching retry must read the accepted snapshot
	// even after the current project changes and the compiler becomes unavailable.
	if _, e := f.store.Pool.Exec(context.Background(), "UPDATE projects SET name='later current project',revision=revision+1 WHERE id=$1", f.project.ID); e != nil {
		t.Fatal(e)
	}
	f.api.AudioDeliveryCompiler = func(context.Context, data.Principal, string, string) (domain.Snapshot, domain.AudioRenderPlanV1, error) {
		t.Error("replay recompiled current snapshot")
		return domain.Snapshot{}, domain.AudioRenderPlanV1{}, domain.E("unexpected", "compiled")
	}
	f.api.AudioDeliveryReady = nil
	got := audioReceipt(t, request(f.api, "GET", base+"/audio-renders/"+body.ID, nil, f.cookie, ""), 200)
	again := audioReceipt(t, request(f.api, "POST", base+"/audio-renders", body, f.cookie, f.csrf), 202)
	if !reflect.DeepEqual(got, again) || got.SnapshotRevision != body.ProjectRevision || !reflect.DeepEqual(got.Request, body) {
		t.Fatal("original identity changed")
	}
	changed := body
	x := -1.
	changed.Targets.MaxTruePeakDBTP = &x
	asRow(t, request(f.api, "POST", base+"/audio-renders", changed, f.cookie, f.csrf), 409)
	for _, find := range []func(context.Context, data.Principal, string, string, data.RenderRequestIdentity) (*data.ExistingRender, error){f.store.FindRenderRequest, f.store.FindRenderRequestV3, f.store.FindRenderRequestV4} {
		if _, e := find(context.Background(), f.actor, f.project.ID, body.ID, data.RenderRequestIdentity{BranchID: body.BranchID, Mode: "final", Width: 1280, Height: 720, ExpectedPlanDigest: body.ExpectedPlanDigest}); e == nil {
			t.Fatal("audio record rebound to old video identity")
		}
	}
	cancel := data.AudioDeliveryCancelRequest{ActorID: body.ActorID, WorkspaceID: body.WorkspaceID, ExpectedPlanDigest: body.ExpectedPlanDigest}
	v := audioReceipt(t, request(f.api, "POST", base+"/audio-renders/"+body.ID+"/cancel", cancel, f.cookie, f.csrf), 200)
	if v.Status != "cancelled" {
		t.Fatal(v)
	}
	retry := audioReceipt(t, request(f.api, "POST", base+"/audio-renders/"+body.ID+"/cancel", cancel, f.cookie, f.csrf), 200)
	if !reflect.DeepEqual(v, retry) {
		t.Fatal("repeat cancel changed terminal receipt")
	}
	if audioExportCount(t, f) != 1 {
		t.Fatal("replay or cancel created export")
	}
}
func TestAudioDeliveryHTTPStaleScopeProfileAndForgedIntentNeverAdmitted(t *testing.T) {
	f, _, body := audioDeliveryHTTPFixture(t)
	base := "/api/v1/projects/" + f.project.ID + "/audio-renders"
	for _, field := range []string{"revision", "branch", "timeline", "profile", "plan"} {
		bad := body
		bad.ID = domain.ID()
		switch field {
		case "revision":
			bad.ProjectRevision++
		case "branch":
			bad.BranchHeadRevision++
		case "timeline":
			bad.TimelineRevision++
		case "profile":
			bad.ExpectedProfileDigest = strings.Repeat("a", 64)
		case "plan":
			bad.ExpectedPlanDigest = strings.Repeat("b", 64)
		}
		asRow(t, request(f.api, "POST", base, bad, f.cookie, f.csrf), 409)
	}
	compile := f.api.AudioDeliveryCompiler
	f.api.AudioDeliveryCompiler = func(ctx context.Context, p data.Principal, project, branch string) (domain.Snapshot, domain.AudioRenderPlanV1, error) {
		snap, plan, e := compile(ctx, p, project, branch)
		plan.Usages[0].GainLinear = .5
		plan.Audio.Contributors[0].GainLinear = .5
		plan.PlanDigest = domain.AudioRenderPlanDigestV1(plan)
		return snap, plan, e
	}
	w := request(f.api, "POST", base, body, f.cookie, f.csrf)
	asRow(t, w, 409)
	body.ID = domain.ID()
	f.api.AudioDeliveryCompiler = compile
	// A final compare-and-swap observes changes made after compilation.
	f.api.AudioDeliveryCompiler = func(ctx context.Context, p data.Principal, project, branch string) (domain.Snapshot, domain.AudioRenderPlanV1, error) {
		snap, plan, e := compile(ctx, p, project, branch)
		if e == nil {
			_, e = f.store.Pool.Exec(ctx, "UPDATE timelines SET revision=revision+1 WHERE id=$1", plan.Scope.TimelineID)
		}
		return snap, plan, e
	}
	asRow(t, request(f.api, "POST", base, body, f.cookie, f.csrf), 409)
	if audioExportCount(t, f) != 0 {
		t.Fatal("stale/forged plan accepted")
	}
}
func TestAudioDeliveryHTTPMembershipActorTokenAndLegacyIsolation(t *testing.T) {
	f, _, body := audioDeliveryHTTPFixture(t)
	base := "/api/v1/projects/" + f.project.ID + "/audio-renders"
	audioReceipt(t, request(f.api, "POST", base, body, f.cookie, f.csrf), 202)
	// This authorization case needs the lowest tier with an editor seat.
	if err := f.store.GrantTier(context.Background(), f.actor.WorkspaceID, "yufeng"); err != nil {
		t.Fatal(err)
	}
	invite := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "editor", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invite["token"], "name": "other-audio-editor", "password": "test-other-editor-password"}, nil, "")
	ss := asRow(t, joined, 201)
	other := joined.Result().Cookies()[0]
	otherCSRF := domain.String(ss, "csrfToken")
	otherActor := domain.String(domain.DecodeRow(ss["user"]), "id")
	asRow(t, request(f.api, "GET", base+"/"+body.ID, nil, other, ""), 404)
	foreign := body
	foreign.ActorID = otherActor
	asRow(t, request(f.api, "POST", base, foreign, other, otherCSRF), 409)
	asRow(t, request(f.api, "POST", base+"/"+body.ID+"/cancel", data.AudioDeliveryCancelRequest{ActorID: otherActor, WorkspaceID: body.WorkspaceID, ExpectedPlanDigest: body.ExpectedPlanDigest}, other, otherCSRF), 404)
	if _, e := f.store.Pool.Exec(context.Background(), "UPDATE memberships SET role='viewer' WHERE user_id=$1", body.ActorID); e != nil {
		t.Fatal(e)
	}
	audioReceipt(t, request(f.api, "GET", base+"/"+body.ID, nil, f.cookie, ""), 200)
	asRow(t, request(f.api, "POST", base, body, f.cookie, f.csrf), 403)
	asRow(t, request(f.api, "POST", base+"/"+body.ID+"/cancel", data.AudioDeliveryCancelRequest{ActorID: body.ActorID, WorkspaceID: body.WorkspaceID, ExpectedPlanDigest: body.ExpectedPlanDigest}, f.cookie, f.csrf), 403)
	if _, e := f.store.Pool.Exec(context.Background(), "UPDATE memberships SET role='owner' WHERE user_id=$1", body.ActorID); e != nil {
		t.Fatal(e)
	}
	// Same UUID already assigned to an old render must remain an old render.
	oldID := domain.ID()
	if _, e := f.store.Pool.Exec(context.Background(), `INSERT INTO media_exports(id,workspace_id,project_id,actor_id,request_hash,snapshot,options,state) SELECT $1,workspace_id,project_id,actor_id,'legacy',snapshot,'{"schemaVersion":4}'::jsonb,'queued' FROM media_exports WHERE id=$2`, oldID, body.ID); e != nil {
		t.Fatal(e)
	}
	legacy := body
	legacy.ID = oldID
	asRow(t, request(f.api, "POST", base, legacy, f.cookie, f.csrf), 409)
	asRow(t, request(f.api, "GET", base+"/"+oldID, nil, f.cookie, ""), 404)
	token := asRow(t, request(f.api, "POST", "/api/v1/auth/tokens", domain.Row{"name": "audio read token", "scope": "read"}, f.cookie, f.csrf), 201)
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", base, bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+domain.String(token, "token"))
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, req)
	asRow(t, w, 403)
	if _, e := f.store.Pool.Exec(context.Background(), "UPDATE memberships SET disabled_at=now() WHERE user_id=$1", body.ActorID); e != nil {
		t.Fatal(e)
	}
	w = request(f.api, "GET", base+"/"+body.ID, nil, f.cookie, "")
	if w.Code != 401 && w.Code != 403 {
		t.Fatal("revoked actor still reads", w.Code)
	}
}

func TestAudioDeliveryHTTPAtomicArchiveFenceAndCorruptReceipt(t *testing.T) {
	f, _, body := audioDeliveryHTTPFixture(t)
	base := "/api/v1/projects/" + f.project.ID + "/audio-renders"
	compile := f.api.AudioDeliveryCompiler
	f.api.AudioDeliveryCompiler = func(ctx context.Context, p data.Principal, project, branch string) (domain.Snapshot, domain.AudioRenderPlanV1, error) {
		snap, plan, e := compile(ctx, p, project, branch)
		if e == nil {
			_, e = f.store.Pool.Exec(ctx, "UPDATE projects SET status='archived' WHERE id=$1", project)
		}
		return snap, plan, e
	}
	asRow(t, request(f.api, "POST", base, body, f.cookie, f.csrf), 409)
	if audioExportCount(t, f) != 0 {
		t.Fatal("archive admitted new work")
	}
	if _, e := f.store.Pool.Exec(context.Background(), "UPDATE projects SET status='active' WHERE id=$1", f.project.ID); e != nil {
		t.Fatal(e)
	}
	f.api.AudioDeliveryCompiler = compile
	audioReceipt(t, request(f.api, "POST", base, body, f.cookie, f.csrf), 202)
	if _, e := f.store.Pool.Exec(context.Background(), `UPDATE media_exports SET request_hash='corrupt' WHERE id=$1`, body.ID); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(f.api, "GET", base+"/"+body.ID, nil, f.cookie, ""), 503)
	asRow(t, request(f.api, "POST", base, body, f.cookie, f.csrf), 503)
	if audioExportCount(t, f) != 1 {
		t.Fatal("corrupt receipt silently replaced")
	}
}

func TestAudioDeliveryHTTPBriefTargetSourceIsFixedAndFenced(t *testing.T) {
	f, _, body := audioDeliveryHTTPFixture(t)
	ctx := context.Background()
	base := "/api/v1/projects/" + f.project.ID
	snap, e := f.store.Snapshot(ctx, f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	briefID, requirementID := domain.String(snap.Brief, "id"), domain.ID()
	value, tolerance, peak := -16., 1., -1.
	doc := domain.BriefDocument{SchemaVersion: 1, Goal: "声音成品", Facts: []domain.BriefFact{}, Constraints: []domain.GoalConstraint{}, Questions: []domain.OpenQuestion{}, Deliverables: []domain.DeliverableRequirement{{ID: requirementID, Title: "音频母版", Format: "wav", Role: "audio", Required: true, Quantity: 1, ApproverID: f.actor.UserID, AudioTargets: &domain.AudioDeliveryTargets{IntegratedLUFS: &value, ToleranceLU: &tolerance, MaxTruePeakDBTP: &peak}}}}
	payload, _ := json.Marshal(domain.Row{"id": briefID, "document": doc, "source": "音频目标验收"})
	c := domain.Command{CommandID: domain.ID(), Type: "brief.updateDocument", SchemaVersion: 1, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, ExpectedRevisions: map[string]int64{briefID: int64(domain.Number(snap.Brief, "revision"))}, Payload: payload, CorrelationID: domain.ID()}
	asRow(t, request(f.api, "POST", base+"/commands", c, f.cookie, f.csrf), 200)
	snap, e = f.store.Snapshot(ctx, f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	w := request(f.api, "GET", base+"/audio-render-plan?branchId="+body.BranchID, nil, f.cookie, "")
	asRow(t, w, 200)
	var plan AudioDeliveryPlanResponse
	if e = json.Unmarshal(w.Body.Bytes(), &plan); e != nil {
		t.Fatal(e)
	}
	body.ExpectedPlanDigest = plan.Plan.PlanDigest
	body.ExpectedProfileDigest = plan.Plan.ExecutionProfile.Digest
	body.ProjectRevision = plan.Plan.Scope.ProjectRevision
	body.BranchHeadRevision = plan.Plan.Scope.BranchHeadRevision
	body.TimelineRevision = plan.Plan.Scope.TimelineRevision
	body.Targets = data.AudioDeliveryTargets{IntegratedLUFS: &value, ToleranceLU: &tolerance, MaxTruePeakDBTP: &peak}
	body.TargetSource = &domain.AudioDeliveryTargetSource{Kind: "brief", BriefID: briefID, BriefRevision: int64(domain.Number(snap.Brief, "revision")), RequirementID: requirementID}
	for _, field := range []string{"null", "incomplete", "revision", "requirement", "targets"} {
		var row domain.Row
		b, _ := json.Marshal(body)
		_ = json.Unmarshal(b, &row)
		row["id"] = domain.ID()
		status := 409
		switch field {
		case "null":
			row["targetSource"] = nil
			status = 400
		case "incomplete":
			row["targetSource"] = domain.Row{"kind": "brief"}
			status = 400
		case "revision":
			row["targetSource"].(map[string]any)["briefRevision"] = body.TargetSource.BriefRevision + 1
		case "requirement":
			row["targetSource"].(map[string]any)["requirementId"] = domain.ID()
		case "targets":
			row["targets"].(map[string]any)["maxTruePeakDbtp"] = -2.
		}
		asRow(t, request(f.api, "POST", base+"/audio-renders", row, f.cookie, f.csrf), status)
	}
	accepted := audioReceipt(t, request(f.api, "POST", base+"/audio-renders", body, f.cookie, f.csrf), 202)
	if accepted.TargetCheck.Overall != "pending" || !reflect.DeepEqual(accepted.Request.TargetSource, body.TargetSource) {
		t.Fatal("fixed brief targets missing")
	}
	if _, e = f.store.Pool.Exec(ctx, "UPDATE briefs SET revision=revision+1 WHERE id=$1", briefID); e != nil {
		t.Fatal(e)
	}
	again := audioReceipt(t, request(f.api, "POST", base+"/audio-renders", body, f.cookie, f.csrf), 202)
	if !reflect.DeepEqual(accepted, again) || audioExportCount(t, f) != 1 {
		t.Fatal("brief change replaced original request")
	}
	changed := body
	changed.TargetSource = nil
	asRow(t, request(f.api, "POST", base+"/audio-renders", changed, f.cookie, f.csrf), 409)
}

func TestAudioDeliveryHTTPDurableRejectionFencesEarlierInFlightPost(t *testing.T) {
	f, _, body := audioDeliveryHTTPFixture(t)
	base := "/api/v1/projects/" + f.project.ID + "/audio-renders"
	snap, plan, err := f.api.AudioDeliveryCompiler(context.Background(), f.actor, f.project.ID, body.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	f.api.AudioDeliveryCompiler = func(context.Context, data.Principal, string, string) (domain.Snapshot, domain.AudioRenderPlanV1, error) {
		return domain.Snapshot{}, domain.AudioRenderPlanV1{}, domain.E("audio_render_unavailable", "temporary tool failure")
	}
	asRow(t, request(f.api, "POST", base, body, f.cookie, f.csrf), 503)
	var noRejections int
	if e := f.store.Pool.QueryRow(context.Background(), "SELECT count(*) FROM audio_delivery_admissions").Scan(&noRejections); e != nil || noRejections != 0 {
		t.Fatal("dependency failure became definitive rejection", e)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	var count atomic.Int32
	f.api.AudioDeliveryCompiler = func(context.Context, data.Principal, string, string) (domain.Snapshot, domain.AudioRenderPlanV1, error) {
		if count.Add(1) == 1 {
			close(entered)
			<-release
			return snap, plan, nil
		}
		return domain.Snapshot{}, domain.AudioRenderPlanV1{}, domain.E("audio_render_changed", "固定作品已改变")
	}
	first := make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- request(f.api, "POST", base, body, f.cookie, f.csrf) }()
	<-entered
	second := request(f.api, "POST", base, body, f.cookie, f.csrf)
	close(release)
	old := <-first
	proof := func(w *httptest.ResponseRecorder) data.AudioDeliveryAdmissionRejection {
		row := asRow(t, w, 409)
		if domain.String(row, "code") != "audio_render_rejected" {
			t.Fatalf("not definitive rejection: %s", w.Body.String())
		}
		raw, _ := json.Marshal(domain.DecodeRow(row["details"])["audioAdmission"])
		var rejected data.AudioDeliveryAdmissionRejection
		if json.Unmarshal(raw, &rejected) != nil || rejected.Kind != "audio-render" || rejected.SchemaVersion != 1 || rejected.State != "rejected" || rejected.ProjectID != f.project.ID || !reflect.DeepEqual(rejected.Request, body) || rejected.Code != "audio_render_changed" || rejected.RecordedAt == "" {
			t.Fatal("rejection lost fixed request")
		}
		return rejected
	}
	want := proof(second)
	if got := proof(old); !reflect.DeepEqual(got, want) {
		t.Fatal("in-flight accepted after rejection")
	}
	f.api.AudioDeliveryCompiler = func(context.Context, data.Principal, string, string) (domain.Snapshot, domain.AudioRenderPlanV1, error) {
		t.Error("rejected retry recompiled")
		return snap, plan, nil
	}
	for _, w := range []*httptest.ResponseRecorder{request(f.api, "GET", base+"/"+body.ID, nil, f.cookie, ""), request(f.api, "POST", base, body, f.cookie, f.csrf)} {
		if got := proof(w); !reflect.DeepEqual(got, want) {
			t.Fatal("stored rejection changed")
		}
	}
	var n int
	if err = f.store.Pool.QueryRow(context.Background(), "SELECT count(*) FROM audio_delivery_admissions").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 || audioExportCount(t, f) != 0 {
		t.Fatal("rejection created duplicate or export")
	}
	other := body
	other.ExpectedPlanDigest = strings.Repeat("e", 64)
	row := asRow(t, request(f.api, "POST", base, other, f.cookie, f.csrf), 409)
	if domain.String(row, "code") != "idempotency_conflict" {
		t.Fatal("rejection id rebound")
	}
	if _, e := f.store.Pool.Exec(context.Background(), "UPDATE memberships SET role='viewer' WHERE user_id=$1", body.ActorID); e != nil {
		t.Fatal(e)
	}
	proof(request(f.api, "GET", base+"/"+body.ID, nil, f.cookie, ""))
	asRow(t, request(f.api, "POST", base, body, f.cookie, f.csrf), 403)
	if _, e := f.store.Pool.Exec(context.Background(), "UPDATE memberships SET role='owner' WHERE user_id=$1", body.ActorID); e != nil {
		t.Fatal(e)
	}
	// Accepted identity always wins; a late compile failure cannot rewrite it.
	body.ID = domain.ID()
	f.api.AudioDeliveryCompiler = func(context.Context, data.Principal, string, string) (domain.Snapshot, domain.AudioRenderPlanV1, error) {
		return snap, plan, nil
	}
	accepted := audioReceipt(t, request(f.api, "POST", base, body, f.cookie, f.csrf), 202)
	prior, e := f.store.RejectAudioDelivery(context.Background(), f.actor, f.project.ID, body, domain.E("audio_render_unsupported", "late failure"))
	if e != nil || prior == nil || prior.ID != accepted.ID || prior.Status != "queued" {
		t.Fatal("late rejection replaced committed receipt", e)
	}
}

func TestAudioDeliveryHTTPAndStoreRejectPostgresUUIDAliases(t *testing.T) {
	f, _, body := audioDeliveryHTTPFixture(t)
	body.ID = "abcde123-1234-4567-89ab-abcdef012345"
	ctx := context.Background()
	base := "/api/v1/projects/" + f.project.ID
	snap, plan, e := f.api.AudioDeliveryCompiler(ctx, f.actor, f.project.ID, body.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	for _, alias := range []string{strings.ToUpper(body.ID), strings.ReplaceAll(body.ID, "-", ""), "urn:uuid:" + body.ID, "{" + body.ID + "}"} {
		// PostgreSQL normalizes these spellings to the same stored identity.
		var equal bool
		if e = f.store.Pool.QueryRow(ctx, `SELECT $1::uuid=$2::uuid`, body.ID, alias).Scan(&equal); e != nil {
			// PostgreSQL rejects URN form although uuid.Parse accepts it.
			if !strings.HasPrefix(alias, "urn:uuid:") {
				t.Fatal(e)
			}
		} else if !equal {
			t.Fatal("not an equivalent database UUID")
		}
		other := body
		other.ID = alias
		asRow(t, request(f.api, "POST", base+"/audio-renders", other, f.cookie, f.csrf), 400)
		if _, e = f.store.AcceptAudioDelivery(ctx, f.actor, snap, plan, other); e == nil {
			t.Fatal("store accepted aliased UUID")
		}
		if _, e = f.store.RejectAudioDelivery(ctx, f.actor, f.project.ID, other, domain.E("audio_render_changed", "changed")); e == nil {
			t.Fatal("store persisted aliased rejection")
		}
	}
	for _, key := range []string{"actorId", "workspaceId", "branchId"} {
		var row domain.Row
		raw, _ := json.Marshal(body)
		_ = json.Unmarshal(raw, &row)
		row[key] = strings.ToUpper(domain.String(row, key))
		asRow(t, request(f.api, "POST", base+"/audio-renders", row, f.cookie, f.csrf), 400)
	}
	asRow(t, request(f.api, "GET", base+"/audio-render-plan?branchId="+strings.ToUpper(body.BranchID), nil, f.cookie, ""), 400)
	asRow(t, request(f.api, "GET", "/api/v1/projects/"+strings.ToUpper(f.project.ID)+"/audio-render-plan?branchId="+body.BranchID, nil, f.cookie, ""), 400)
	asRow(t, request(f.api, "GET", base+"/audio-renders/"+strings.ToUpper(body.ID), nil, f.cookie, ""), 400)
	if _, e = f.store.AudioDelivery(ctx, f.actor, strings.ToUpper(f.project.ID), body.ID); e == nil {
		t.Fatal("store read noncanonical scope")
	}
	other := body
	other.TargetSource = &domain.AudioDeliveryTargetSource{Kind: "brief", BriefID: strings.ToUpper(domain.ID()), BriefRevision: 1, RequirementID: domain.ID()}
	asRow(t, request(f.api, "POST", base+"/audio-renders", other, f.cookie, f.csrf), 400)
	other.TargetSource.BriefID = domain.ID()
	other.TargetSource.RequirementID = strings.ToUpper(domain.ID())
	asRow(t, request(f.api, "POST", base+"/audio-renders", other, f.cookie, f.csrf), 400)
	var count int
	if e = f.store.Pool.QueryRow(ctx, "SELECT count(*) FROM audio_delivery_admissions").Scan(&count); e != nil || count != 0 || audioExportCount(t, f) != 0 {
		t.Fatal("aliased input mutated admission", e)
	}
}

func TestAudioDeliveryOpenAPIIndependentContract(t *testing.T) {
	doc := OpenAPI()
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	paths := doc["paths"].(domain.Row)
	for _, route := range []string{"/projects/{projectID}/audio-render-plan", "/projects/{projectID}/audio-renders", "/projects/{projectID}/audio-renders/{exportID}", "/projects/{projectID}/audio-renders/{exportID}/cancel"} {
		if paths[route] == nil {
			t.Fatal("missing route", route)
		}
	}
	plan := schemas["AudioRenderPlanV1"].(domain.Row)["properties"].(domain.Row)
	for _, field := range []string{"visuals", "fonts", "captions", "width", "height"} {
		if plan[field] != nil {
			t.Fatal("audio inherited video field", field)
		}
	}
	if plan["kind"].(domain.Row)["const"] != "audio-render" || plan["schemaVersion"].(domain.Row)["const"] != 1 {
		t.Fatal("audio version identity")
	}
	request := schemas["AudioDeliveryRequest"].(domain.Row)
	if len(request["required"].([]string)) != 10 || request["additionalProperties"] != false {
		t.Fatal("incomplete required request")
	}
	targets := schemas["AudioDeliveryTargets"].(domain.Row)
	if len(targets["required"].([]string)) != 3 || len(targets["oneOf"].([]domain.Row)) != 2 {
		t.Fatal("targets null pair schema")
	}
	receipt := schemas["AudioDeliveryReceipt"].(domain.Row)["properties"].(domain.Row)
	if receipt["report"].(domain.Row)["anyOf"] == nil || receipt["targetCheck"] == nil {
		t.Fatal("report null or targets missing")
	}
}
