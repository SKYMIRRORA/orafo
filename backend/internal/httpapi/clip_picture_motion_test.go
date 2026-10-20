package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"testing"
)

func motionHTTPFixture(t *testing.T) (assetSearchHTTPFixture, domain.Command) {
	t.Helper()
	f := newAssetSearchHTTPFixture(t)
	t.Cleanup(f.api.Media.Close)
	var raw bytes.Buffer
	if e := png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 160, 160))); e != nil {
		t.Fatal(e)
	}
	a := f.upload(t, "真实PNG图片运动测试.png", raw.String())
	f = planHTTPAsset(t, f, a)
	snap, e := f.store.Snapshot(context.Background(), f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	c := httpDetachCommand(t, f, snap.Clips[0])
	c.Type = "clip.picture-motion.set"
	m := domain.Row{"version": 1, "timebase": 1000, "interpolation": "linear-bp-v1", "basisDurationTick": 1000, "offsetTick": 0, "end": domain.Row{"position": domain.Row{"xBP": 1200, "yBP": -400}, "scaleBP": 12500}}
	c.Payload, _ = json.Marshal(domain.Row{"usageId": c.Scope.UsageIDs[0], "visual": domain.DefaultClipVisual(), "pictureMotion": m})
	return f, c
}

func TestPictureMotionHTTPRealPNGAtomicReceiptAndFreshMembership(t *testing.T) {
	f, c := motionHTTPFixture(t)
	ctx := context.Background()
	base := "/api/v1/projects/" + f.project.ID
	receipt := base + "/clips/" + c.Scope.UsageIDs[0] + "/picture-motion/commands/" + c.CommandID + "?branchId=" + f.project.BranchID
	asRow(t, request(f.api, "GET", receipt, nil, f.cookie, ""), 404)
	asRow(t, request(f.api, "POST", base+"/commands", c, f.cookie, "wrong"), 403)
	leased := httpLeaseCommand(t, f.api, f.cookie, f.csrf, c)
	saved := asRow(t, request(f.api, "POST", base+"/commands", leased, f.cookie, f.csrf), 200)
	state := programHTTPState(t, f)
	r := asRow(t, request(f.api, "GET", receipt, nil, f.cookie, ""), 200)
	var p domain.Row
	_ = json.Unmarshal(c.Payload, &p)
	if r["commandId"] != c.CommandID || r["actorId"] != f.actor.UserID || r["workspaceId"] != f.actor.WorkspaceID || r["projectId"] != f.project.ID || r["branchId"] != f.project.BranchID || r["usageRevision"] != float64(2) || r["durationTick"] != float64(1000) || !reflect.DeepEqual(r["pictureMotion"], p["pictureMotion"]) || !reflect.DeepEqual(r["visual"], p["visual"]) || domain.DecodeRow(r["result"])["projectRevision"] != saved["projectRevision"] {
		t.Fatal(r)
	}
	if !reflect.DeepEqual(state, programHTTPState(t, f)) {
		t.Fatal("receipt GET changed business data")
	}
	if asRow(t, request(f.api, "POST", base+"/commands", leased, f.cookie, f.csrf), 200)["replayed"] != true {
		t.Fatal("lost original command identity")
	}
	changed := domain.DecodeRow(leased)
	p["pictureMotion"] = nil
	changed["payload"] = p
	asRow(t, request(f.api, "POST", base+"/commands", changed, f.cookie, f.csrf), 409)
	asRow(t, request(f.api, "GET", receipt+"&branchId="+f.project.BranchID, nil, f.cookie, ""), 400)
	asRow(t, request(f.api, "GET", strings.Replace(receipt, c.Scope.UsageIDs[0], domain.ID(), 1), nil, f.cookie, ""), 404)
	invite := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invite["token"], "name": "motion-reader", "password": "motion-reader-password"}, nil, "")
	asRow(t, joined, 201)
	asRow(t, request(f.api, "GET", receipt, nil, joined.Result().Cookies()[0], ""), 404)
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(f.api, "GET", receipt, nil, f.cookie, ""), 200)
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	denied := request(f.api, "GET", receipt, nil, f.cookie, "")
	if denied.Code < 400 || denied.Code >= 500 {
		t.Fatal(denied.Code, denied.Body.String())
	}
}
