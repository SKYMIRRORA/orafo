package httpapi

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestClipRateHTTPReceiptStrictIdentityAndExistingPlanRouting(t *testing.T) {
	f := planHTTPFixture(t)
	old := getPlanHTTP(t, f).Plan
	snap, e := f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	clip := snap.Clips[0]
	usage := domain.String(clip, "id")
	payload, _ := json.Marshal(domain.Row{"usageId": usage, "playbackRate": domain.Row{"numerator": 200, "denominator": 100}})
	c := domain.Command{CommandID: domain.ID(), Type: "clip.rate.set", SchemaVersion: 1, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: []string{domain.String(clip, "entityId")}, UsageIDs: []string{usage}}, ExpectedRevisions: map[string]int64{usage: int64(domain.Number(clip, "revision"))}, Payload: payload, CorrelationID: domain.ID()}
	base := "/api/v1/projects/" + f.project.ID
	route := base + "/clips/" + usage + "/rate/commands/" + c.CommandID + "?branchId=" + f.project.BranchID
	asRow(t, request(f.api, "GET", route, nil, f.cookie, ""), 404)
	asRow(t, request(f.api, "POST", base+"/commands", c, f.cookie, "bad csrf"), 403)
	asRow(t, request(f.api, "POST", base+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, c), f.cookie, f.csrf), 200)
	state := programHTTPState(t, f)
	w := request(f.api, "GET", route, nil, f.cookie, "")
	got := asRow(t, w, 200)
	if domain.Number(got, "durationTick") != 500 || domain.String(got, "usageId") != usage || domain.Number(domain.DecodeRow(got["playbackRate"]), "numerator") != 2 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal(got, w.Header())
	}
	for _, bad := range []string{route + "&branchId=" + f.project.BranchID, route + "&width=160", strings.Replace(route, "?branchId="+f.project.BranchID, "", 1)} {
		asRow(t, request(f.api, "GET", bad, nil, f.cookie, ""), 400)
	}
	asRow(t, request(f.api, "GET", strings.Replace(route, usage, domain.ID(), 1), nil, f.cookie, ""), 404)
	asRow(t, request(f.api, "GET", route, nil, nil, ""), 401)
	p := getPlanHTTP(t, f).Plan
	if p.SchemaVersion != 2 || p.PlanDigest == old.PlanDigest || p.Usages[0].PlaybackRate != (domain.RenderRational{Numerator: 2, Denominator: 1}) || p.Usages[0].Source != old.Usages[0].Source {
		t.Fatal("rate changed source interval or protocol", p.Usages)
	}
	asRow(t, request(f.api, "GET", base+"/render-plan/v3?branchId="+f.project.BranchID, nil, f.cookie, ""), 422)
	if string(state) != string(programHTTPState(t, f)) {
		t.Fatal("receipt or plan GET mutated state")
	}
	// Another member cannot recover this actor's command identity.
	inv := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": inv["token"], "name": "rate-reader", "password": "rate-reader-password"}, nil, "")
	asRow(t, joined, 201)
	asRow(t, request(f.api, "GET", route, nil, joined.Result().Cookies()[0], ""), 404)
}
