package data

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/domain"
)

type collabClient struct {
	p                 Principal
	project           domain.Project
	id, secret, token string
	sequence          int64
}

func newCollabClient(t *testing.T, s *Store, p Principal, proj domain.Project) *collabClient {
	t.Helper()
	c := &collabClient{p: p, project: proj, id: domain.ID(), secret: Hash(domain.ID()), token: Hash(domain.ID())}
	c.beat(t, s, domain.PresenceState{Surface: "canvas", Activity: "viewing", Selection: []string{}})
	return c
}
func (c *collabClient) beat(t *testing.T, s *Store, state domain.PresenceState) domain.Participant {
	t.Helper()
	c.sequence++
	v, e := s.HeartbeatPresence(context.Background(), c.p, c.project.ID, c.id, domain.PresenceHeartbeat{ClientToken: c.secret, BranchID: c.project.BranchID, Sequence: c.sequence, State: state})
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func (c *collabClient) action(action string, generation int64) domain.LeaseAction {
	return domain.LeaseAction{OperationID: domain.ID(), Action: action, ClientID: c.id, ClientToken: c.secret, Token: c.token, ExpectedGeneration: generation}
}
func (c *collabClient) acquire(t *testing.T, s *Store, kind, id string) domain.EditLeaseProof {
	t.Helper()
	l, e := s.EditLease(context.Background(), c.p, c.project.ID, kind, id)
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.ApplyLeaseAction(context.Background(), c.p, c.project.ID, kind, id, c.action("acquire", l.Generation))
	if e != nil || r.Proof == nil {
		t.Fatalf("acquire: %+v %v", r, e)
	}
	return *r.Proof
}
func collabMember(t *testing.T, s *Store, owner Principal, role string) Principal {
	t.Helper()
	ctx := context.Background()
	if e := s.GrantTier(ctx, owner.WorkspaceID, "yuhua"); e != nil {
		t.Fatal(e)
	}
	i, e := s.CreateInvitation(ctx, owner, role, 1)
	if e != nil {
		t.Fatal(e)
	}
	ss, e := s.AcceptInvitation(ctx, domain.String(i, "token"), "collab-"+domain.ID()[:8], "test-member-password-1234")
	if e != nil {
		t.Fatal(e)
	}
	return ss.Principal
}

// Existing domain fixtures explicitly exercise production preflight, heartbeat and acquisition.
// There is no test-mode or implicit lease bypass inside Store.Execute.
func executeWithEditLeases(t *testing.T, s *Store, ctx context.Context, p Principal, cmd domain.Command) (domain.Result, error) {
	t.Helper()
	v, e := s.RequiredEditLeases(ctx, p, cmd)
	if e != nil {
		return domain.Result{}, e
	}
	if !v.Replayed && len(v.Required) > 0 {
		seed := p.UserID + ":" + cmd.ProjectID + ":" + cmd.BranchID
		client := &collabClient{p: p, project: domain.Project{ID: cmd.ProjectID, BranchID: cmd.BranchID}, id: uuid.NewSHA1(uuid.NameSpaceOID, []byte(seed)).String(), secret: Hash("test-client:" + seed), token: Hash("test-lease:" + seed)}
		if e = s.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT sequence FROM collaboration_clients WHERE id=$1),0)`, client.id).Scan(&client.sequence); e != nil {
			return domain.Result{}, e
		}
		client.beat(t, s, domain.PresenceState{Surface: "canvas", Activity: "viewing", Selection: []string{}})
		cmd.EditLeases = nil
		for _, r := range v.Required {
			cmd.EditLeases = append(cmd.EditLeases, client.acquire(t, s, r.ResourceKind, r.ResourceID))
		}
	}
	return s.Execute(ctx, p, cmd)
}

func TestCollaborationPresenceIdentityFollowExpiryAndNoWorkEvents(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	editor := collabMember(t, s, p, "editor")
	viewer := collabMember(t, s, p, "viewer")
	before, _ := s.Snapshot(ctx, p, proj.ID)
	a := newCollabClient(t, s, p, proj)
	b := newCollabClient(t, s, editor, proj)
	otherTab := newCollabClient(t, s, p, proj)
	state := domain.PresenceState{Surface: "canvas", Activity: "viewing", Selection: []string{}, Camera: &domain.PresenceCamera{X: 10, Y: 20, Zoom: 1.25}, FollowingClientID: b.id}
	a.beat(t, s, state)
	bad := domain.PresenceHeartbeat{ClientToken: a.secret, BranchID: proj.BranchID, Sequence: 99, State: state}
	if _, e := s.HeartbeatPresence(ctx, editor, proj.ID, a.id, bad); errorCode(e) != "forbidden" {
		t.Fatalf("actor spoof: %v", e)
	}
	bad.ClientToken = Hash("wrong")
	if _, e := s.HeartbeatPresence(ctx, p, proj.ID, a.id, bad); errorCode(e) != "forbidden" {
		t.Fatalf("client token spoof: %v", e)
	}
	bad.ClientToken = a.secret
	bad.Sequence = 1
	if _, e := s.HeartbeatPresence(ctx, p, proj.ID, a.id, bad); errorCode(e) != "presence_conflict" {
		t.Fatal(e)
	}
	cycle := domain.PresenceHeartbeat{ClientToken: b.secret, BranchID: proj.BranchID, Sequence: 2, State: domain.PresenceState{Surface: "canvas", Activity: "viewing", Selection: []string{}, FollowingClientID: a.id}}
	if _, e := s.HeartbeatPresence(ctx, editor, proj.ID, b.id, cycle); errorCode(e) != "invalid_argument" {
		t.Fatalf("follow cycle: %v", e)
	}
	v := newCollabClient(t, s, viewer, proj)
	blocked := domain.PresenceHeartbeat{ClientToken: v.secret, BranchID: proj.BranchID, Sequence: 2, State: domain.PresenceState{Surface: "canvas", Activity: "editing", Selection: []string{}}}
	if _, e := s.HeartbeatPresence(ctx, viewer, proj.ID, v.id, blocked); errorCode(e) != "forbidden" {
		t.Fatalf("viewer editing: %v", e)
	}
	timeline := a.beat(t, s, domain.PresenceState{Surface: "timeline", Activity: "editing", Selection: []string{}})
	if timeline.State.Activity != "viewing" {
		t.Fatal("invented timeline editor without lease")
	}
	a.beat(t, s, state)
	snap, e := s.Collaboration(ctx, p, proj.ID, proj.BranchID)
	if e != nil || len(snap.Participants) != 4 {
		t.Fatalf("real clients: %+v %v", snap, e)
	}
	if otherTab.id == a.id {
		t.Fatal("tabs collapsed")
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE collaboration_clients SET expires_at=clock_timestamp()-interval '1 second' WHERE id=$1`, b.id); e != nil {
		t.Fatal(e)
	}
	snap, e = s.Collaboration(ctx, p, proj.ID, proj.BranchID)
	if e != nil || len(snap.Participants) != 3 {
		t.Fatalf("expired participant: %v %d", e, len(snap.Participants))
	}
	for _, r := range snap.Participants {
		if r.ClientID == a.id && r.State.FollowingClientID != "" {
			t.Fatal("follow did not exit")
		}
	}
	after, _ := s.Snapshot(ctx, p, proj.ID)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("presence changed creative facts/history")
	}
	audit, _ := s.LeaseAudit(ctx, p, proj.ID, 0)
	if len(audit) != 0 {
		t.Fatal("presence produced persistent work audit")
	}
	id := createEntity(t, s, p, proj)
	a.beat(t, s, domain.PresenceState{Surface: "text", Activity: "editing", ObjectID: id, Selection: []string{id}})
	if _, e = s.Execute(ctx, p, envelope(p, proj, "entity.delete", domain.Row{"id": id}, []string{id}, map[string]int64{id: 1})); e != nil {
		t.Fatal(e)
	}
	snap, e = s.Collaboration(ctx, p, proj.ID, proj.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	for _, person := range snap.Participants {
		if person.ClientID == a.id && (person.State.ObjectID != "" || len(person.State.Selection) != 0 || person.State.Activity != "viewing") {
			t.Fatal("deleted object left ghost editor", person)
		}
	}
	otherTab.beat(t, s, domain.PresenceState{Surface: "canvas", Activity: "editing", Selection: []string{}})
	current, _ := s.Snapshot(ctx, p, proj.ID)
	if _, e = s.Execute(ctx, p, envelope(p, proj, "project.archive", domain.Row{"archived": true}, nil, map[string]int64{proj.ID: current.Project.Revision})); e != nil {
		t.Fatal(e)
	}
	snap, e = s.Collaboration(ctx, p, proj.ID, proj.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	for _, person := range snap.Participants {
		if person.State.Activity != "viewing" {
			t.Fatal("archived project still advertised editing", person)
		}
	}
}

func TestCollaborationLeaseConcurrencyPreflightProofReplayAndRestart(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	q := collabMember(t, s, p, "editor")
	a := newCollabClient(t, s, p, proj)
	b := newCollabClient(t, s, q, proj)
	clients := []*collabClient{a, b}
	receipts := make([]domain.LeaseReceipt, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, c := range clients {
		wg.Add(1)
		go func(i int, c *collabClient) {
			defer wg.Done()
			receipts[i], errs[i] = s.ApplyLeaseAction(ctx, c.p, proj.ID, "timeline", proj.TimelineID, c.action("acquire", 0))
		}(i, c)
	}
	wg.Wait()
	winner := -1
	for i, e := range errs {
		if e == nil {
			if winner >= 0 {
				t.Fatal("two holders")
			}
			winner = i
		} else if errorCode(e) != "lease_conflict" {
			t.Fatal(e)
		}
	}
	if winner < 0 {
		t.Fatal("no winner")
	}
	c := clients[winner]
	proof := *receipts[winner].Proof
	before, _ := s.Snapshot(ctx, p, proj.ID)
	track := domain.String(before.Tracks[0], "id")
	cmd := envelope(c.p, proj, "track.update", domain.Row{"id": track, "muted": true}, nil, map[string]int64{track: 1})
	req, e := s.RequiredEditLeases(ctx, c.p, cmd)
	if e != nil || len(req.Required) != 1 || req.Required[0].ResourceID != proj.TimelineID {
		t.Fatalf("preflight: %+v %v", req, e)
	}
	unchanged, _ := s.Snapshot(ctx, p, proj.ID)
	if !reflect.DeepEqual(before, unchanged) {
		t.Fatal("preflight committed trial writes")
	}
	if _, e = s.Execute(ctx, c.p, cmd); errorCode(e) != "lease_required" {
		t.Fatalf("missing proof: %v", e)
	}
	cmd.EditLeases = []domain.EditLeaseProof{proof}
	result, e := s.Execute(ctx, c.p, cmd)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE edit_leases SET expires_at=clock_timestamp()-interval '1 second' WHERE project_id=$1`, proj.ID); e != nil {
		t.Fatal(e)
	}
	cmd.EditLeases = nil
	replay, e := s.Execute(ctx, c.p, cmd)
	if e != nil || !replay.Replayed || replay.EventID != result.EventID {
		t.Fatalf("completed replay gated by lease: %+v %v", replay, e)
	}
	req, e = s.RequiredEditLeases(ctx, c.p, cmd)
	if e != nil || !req.Replayed || len(req.Required) != 0 {
		t.Fatalf("preflight replay: %+v %v", req, e)
	}
	cfg := s.Pool.Config().Copy()
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	restarted := &Store{Pool: pool}
	next := envelope(c.p, proj, "track.update", domain.Row{"id": track, "muted": false}, nil, map[string]int64{track: 2})
	next.EditLeases = []domain.EditLeaseProof{proof}
	if _, e = restarted.Execute(ctx, c.p, next); errorCode(e) != "lease_lost" {
		t.Fatalf("expired lease survived restart: %v", e)
	}
	if _, e = restarted.ApplyLeaseAction(ctx, c.p, proj.ID, "timeline", proj.TimelineID, c.action("renew", proof.Generation)); errorCode(e) != "lease_lost" {
		t.Fatalf("expired renew: %v", e)
	}
	fresh := c.acquire(t, restarted, "timeline", proj.TimelineID)
	if fresh.Generation <= proof.Generation {
		t.Fatal("fencing generation did not increase")
	}
	if _, e = restarted.Execute(ctx, c.p, next); errorCode(e) != "lease_lost" {
		t.Fatal("old proof reused", e)
	}
	next.EditLeases = []domain.EditLeaseProof{fresh}
	if _, e = restarted.Execute(ctx, c.p, next); e != nil {
		t.Fatal(e)
	}
	cmd.EditLeases = []domain.EditLeaseProof{fresh}
	if _, e = restarted.Execute(ctx, c.p, cmd); e != nil {
		t.Fatalf("proof polluted semantic hash: %v", e)
	}
	cmd.Payload = json.RawMessage(`{"id":"` + track + `","locked":true}`)
	if _, e = restarted.Execute(ctx, c.p, cmd); errorCode(e) != "idempotency_conflict" {
		t.Fatal("semantic mismatch allowed", e)
	}
	var raw string
	if e = s.Pool.QueryRow(ctx, `SELECT string_agg(receipt::text,' ') FROM edit_lease_operations WHERE project_id=$1`, proj.ID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	if strings.Contains(raw, c.token) || strings.Contains(raw, c.secret) {
		t.Fatal("credentials persisted in operation receipt")
	}
}

func TestCollaborationTakeoverDeclineWithdrawOfferAndPermissionRevocation(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	q := collabMember(t, s, p, "editor")
	a := newCollabClient(t, s, p, proj)
	b := newCollabClient(t, s, q, proj)
	proof := a.acquire(t, s, "timeline", proj.TimelineID)
	act := func(c *collabClient, body domain.LeaseAction) domain.LeaseReceipt {
		t.Helper()
		r, e := s.ApplyLeaseAction(ctx, c.p, proj.ID, "timeline", proj.TimelineID, body)
		if e != nil {
			t.Fatal(body.Action, e)
		}
		return r
	}
	request := b.action("requestTakeover", proof.Generation)
	request.Reason = "请让我完成字幕"
	asked := act(b, request)
	if again := act(b, request); !again.Replayed || again.RequestID != asked.RequestID {
		t.Fatal("duplicate takeover request")
	}
	deny := a.action("deny", proof.Generation)
	deny.RequestID = asked.RequestID
	declined := act(a, deny)
	if declined.Lease.Requests[0].Status != "declined" {
		t.Fatal("denial not explicit")
	}
	request = b.action("requestTakeover", proof.Generation)
	request.Reason = "稍后处理"
	asked = act(b, request)
	withdraw := b.action("requestWithdraw", proof.Generation)
	withdraw.RequestID = asked.RequestID
	act(b, withdraw)
	request = b.action("requestTakeover", proof.Generation)
	request.Reason = "已准备好接手"
	asked = act(b, request)
	release := a.action("release", proof.Generation)
	release.RequestID = asked.RequestID
	offered := act(a, release)
	if offered.Lease.Status != "reserved" || offered.Lease.ReservedClientID != b.id {
		t.Fatal("offer not reserved for exact tab")
	}
	wrong := newCollabClient(t, s, q, proj)
	if _, e := s.ApplyLeaseAction(ctx, q, proj.ID, "timeline", proj.TimelineID, wrong.action("acquire", offered.Lease.Generation)); errorCode(e) != "lease_reserved" {
		t.Fatalf("third tab stole offer: %v", e)
	}
	claim := b.action("takeover", offered.Lease.Generation)
	claim.RequestID = asked.RequestID
	claim.Reason = "领取让出的编辑控制"
	claimed := act(b, claim)
	if claimed.Proof == nil || claimed.Lease.Holder.ID != q.UserID {
		t.Fatal("claim failed")
	}
	force := wrong.action("takeover", claimed.Lease.Generation)
	force.Reason = "不可强制"
	if _, e := s.ApplyLeaseAction(ctx, q, proj.ID, "timeline", proj.TimelineID, force); errorCode(e) != "lease_held" {
		t.Fatalf("editor force accepted: %v", e)
	}
	memberRows, _ := s.Members(ctx, p)
	var mid string
	var rev int64
	for _, m := range memberRows {
		if m["userId"] == q.UserID {
			mid = domain.String(m, "id")
			rev = int64(domain.Number(m, "revision"))
		}
	}
	disabled, e := s.UpdateMember(ctx, p, mid, domain.Row{"disabled": true, "expectedRevision": rev})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ApplyLeaseAction(ctx, q, proj.ID, "timeline", proj.TimelineID, b.action("renew", claimed.Lease.Generation)); e == nil {
		t.Fatal("stale principal renewed after revoke")
	}
	if _, e = s.UpdateMember(ctx, p, mid, domain.Row{"disabled": false, "expectedRevision": int64(domain.Number(disabled, "revision"))}); e != nil {
		t.Fatal(e)
	}
	b.beat(t, s, domain.PresenceState{Surface: "canvas", Activity: "viewing", Selection: []string{}})
	if _, e = s.ApplyLeaseAction(ctx, q, proj.ID, "timeline", proj.TimelineID, b.action("renew", claimed.Lease.Generation)); errorCode(e) != "lease_lost" {
		t.Fatal("re-enable resurrected old proof", e)
	}
	newProof := b.acquire(t, s, "timeline", proj.TimelineID)
	force = a.action("takeover", newProof.Generation)
	force.Reason = "所有者应急接管"
	forced := act(a, force)
	if forced.Proof == nil || forced.Lease.Holder.ID != p.UserID {
		t.Fatal("owner force failed")
	}
	audit, e := s.LeaseAudit(ctx, p, proj.ID, 0)
	if e != nil || len(audit) < 10 {
		t.Fatalf("missing lifecycle audit %d %v", len(audit), e)
	}
	encoded, _ := json.Marshal(audit)
	if strings.Contains(string(encoded), a.token) {
		t.Fatal("audit leaked lease secret")
	}
}

func TestCollaborationProtectedMaskUndoAndSelectiveMerge(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	entity, asset, take := domain.ID(), domain.ID(), domain.ID()
	if _, e := s.Execute(ctx, p, envelope(p, proj, "entity.create", domain.Row{"id": entity, "type": "image", "title": "原件像素编辑"}, nil, nil)); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Execute(ctx, p, envelope(p, proj, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "domain-image-fixture.png", "mime_type": "image/png", "size": 1, "sha256": strings.Repeat("0", 64), "storage_key": "domain-fixture/" + asset, "width": 100, "height": 100}, "take": domain.Row{"id": take, "entity_id": entity, "asset_id": asset, "label": "domain metadata fixture"}}, []string{entity}, nil)); e != nil {
		t.Fatal(e)
	}
	recipe := domain.Row{"schemaVersion": 1, "sourceTakeId": take, "sourceAssetId": asset, "sourceRevision": 1, "brightness": 1.1}
	cmd := envelope(p, proj, "entity.update", domain.Row{"id": entity, "properties": domain.Row{"editRecipe": recipe}}, []string{entity}, map[string]int64{entity: 1})
	required, e := s.RequiredEditLeases(ctx, p, cmd)
	if e != nil || len(required.Required) != 1 || required.Required[0].ResourceKind != "mask" {
		t.Fatalf("mask preflight %+v %v", required, e)
	}
	if _, e = s.Execute(ctx, p, cmd); errorCode(e) != "lease_required" {
		t.Fatal("mask write bypass", e)
	}
	a := newCollabClient(t, s, p, proj)
	proof := a.acquire(t, s, "mask", entity)
	cmd.EditLeases = []domain.EditLeaseProof{proof}
	if _, e = s.Execute(ctx, p, cmd); e != nil {
		t.Fatal(e)
	}
	undo := envelope(p, proj, "command.undo", domain.Row{"commandId": cmd.CommandID}, []string{entity}, nil)
	required, e = s.RequiredEditLeases(ctx, p, undo)
	if e != nil || len(required.Required) != 1 || required.Required[0].ResourceID != entity {
		t.Fatalf("mask undo preflight %+v %v", required, e)
	}
	if _, e = s.Execute(ctx, p, undo); errorCode(e) != "lease_required" {
		t.Fatal("undo bypass", e)
	}
	undo.EditLeases = []domain.EditLeaseProof{proof}
	if _, e = s.Execute(ctx, p, undo); e != nil {
		t.Fatal(e)
	}
	snap, _ := s.Snapshot(ctx, p, proj.ID)
	fork, _ := forkFixture(t, s, p, snap.Project)
	if len(fork.Entities) != 1 || len(fork.Takes) != 1 {
		t.Fatal("fork missing image facts")
	}
	copyID := domain.String(fork.Entities[0], "id")
	copyTake := domain.String(fork.Takes[0], "id")
	recipe["sourceTakeId"] = copyTake
	branchCmd := envelope(p, fork.Project, "entity.update", domain.Row{"id": copyID, "properties": domain.Row{"editRecipe": recipe}}, []string{copyID}, map[string]int64{copyID: int64(domain.Number(fork.Entities[0], "revision"))})
	b := newCollabClient(t, s, p, fork.Project)
	forkProof := b.acquire(t, s, "mask", copyID)
	branchCmd.EditLeases = []domain.EditLeaseProof{forkProof}
	if _, e = s.Execute(ctx, p, branchCmd); e != nil {
		t.Fatal(e)
	}
	merge := mergeFixture(t, s, p, proj, fork.Project.BranchID, allFields)
	required, e = s.RequiredEditLeases(ctx, p, merge)
	if e != nil || len(required.Required) != 1 || required.Required[0].ResourceID != entity || required.Required[0].BranchID != proj.BranchID {
		t.Fatalf("merge target guard %+v %v", required, e)
	}
	merge.EditLeases = []domain.EditLeaseProof{forkProof}
	if _, e = s.Execute(ctx, p, merge); errorCode(e) != "lease_required" {
		t.Fatal("source lease authorized target", e)
	}
	merge.EditLeases = []domain.EditLeaseProof{proof}
	if _, e = s.Execute(ctx, p, merge); e != nil {
		t.Fatal(e)
	}
	// A candidate registration does not adopt it or edit pixels, even when another window holds the mask.
	candidate := domain.ID()
	if _, e = s.Execute(ctx, p, envelope(p, proj, "asset.import", domain.Row{"asset": domain.Row{"id": candidate, "name": "candidate.png", "mime_type": "image/png", "size": 1, "sha256": strings.Repeat("1", 64), "storage_key": "domain-fixture/" + candidate, "width": 100, "height": 100}, "take": domain.Row{"id": domain.ID(), "entity_id": entity, "asset_id": candidate, "label": "independent candidate"}}, []string{entity}, nil)); e != nil {
		t.Fatal("immutable candidate unnecessarily blocked", e)
	}
}

func TestCollaborationRoleScopeExpiryReservationAndLeaseCAS(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	a := newCollabClient(t, s, p, proj)
	for _, role := range []string{"viewer", "reviewer"} {
		q := collabMember(t, s, p, role)
		c := newCollabClient(t, s, q, proj)
		if _, e := s.ApplyLeaseAction(ctx, q, proj.ID, "timeline", proj.TimelineID, c.action("acquire", 0)); errorCode(e) != "forbidden" {
			t.Fatal(role, e)
		}
	}
	read := p
	read.TokenScope = "read"
	if _, e := s.HeartbeatPresence(ctx, read, proj.ID, a.id, domain.PresenceHeartbeat{ClientToken: a.secret, BranchID: proj.BranchID, Sequence: 2, State: domain.PresenceState{Surface: "canvas", Activity: "viewing"}}); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	if _, e := s.ApplyLeaseAction(ctx, read, proj.ID, "timeline", proj.TimelineID, a.action("acquire", 0)); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	other, e := s.CreateProject(ctx, p, "同工作区其他项目", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.EditLease(ctx, p, proj.ID, "timeline", other.TimelineID); errorCode(e) != "not_found" {
		t.Fatal("cross-project resource", e)
	}
	fake := p
	fake.WorkspaceID = domain.ID()
	if _, e = s.Collaboration(ctx, fake, proj.ID, proj.BranchID); errorCode(e) != "not_found" {
		t.Fatal("cross workspace", e)
	}
	fork, _ := forkFixture(t, s, p, proj)
	if _, e = s.ApplyLeaseAction(ctx, p, proj.ID, "timeline", fork.Project.TimelineID, a.action("acquire", 0)); errorCode(e) != "scope_mismatch" {
		t.Fatal("cross branch window", e)
	}
	proof := a.acquire(t, s, "timeline", proj.TimelineID)
	q := collabMember(t, s, p, "editor")
	b := newCollabClient(t, s, q, proj)
	request := b.action("requestTakeover", proof.Generation)
	request.Reason = "测试超期"
	asked, e := s.ApplyLeaseAction(ctx, q, proj.ID, "timeline", proj.TimelineID, request)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE edit_takeover_requests SET expires_at=clock_timestamp()-interval '1 second' WHERE id=$1`, asked.RequestID); e != nil {
		t.Fatal(e)
	}
	release := a.action("release", proof.Generation)
	release.RequestID = asked.RequestID
	if _, e = s.ApplyLeaseAction(ctx, p, proj.ID, "timeline", proj.TimelineID, release); errorCode(e) != "lease_conflict" {
		t.Fatal("expired request offered", e)
	}
	request = b.action("requestTakeover", proof.Generation)
	request.Reason = "到期后新申请"
	asked, e = s.ApplyLeaseAction(ctx, q, proj.ID, "timeline", proj.TimelineID, request)
	if e != nil {
		t.Fatal(e)
	}
	release = a.action("release", proof.Generation)
	release.RequestID = asked.RequestID
	offered, e := s.ApplyLeaseAction(ctx, p, proj.ID, "timeline", proj.TimelineID, release)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE edit_leases SET reserved_until=clock_timestamp()-interval '1 second' WHERE project_id=$1`, proj.ID); e != nil {
		t.Fatal(e)
	}
	recovered := a.acquire(t, s, "timeline", proj.TimelineID)
	if recovered.Generation <= offered.Lease.Generation {
		t.Fatal("reservation expiry did not permit recovery")
	}
	snap, _ := s.Snapshot(ctx, p, proj.ID)
	track := domain.String(snap.Tracks[0], "id")
	stale := envelope(p, snap.Project, "track.update", domain.Row{"id": track, "muted": true}, nil, map[string]int64{track: 0})
	stale.EditLeases = []domain.EditLeaseProof{recovered}
	_, e = s.Execute(ctx, p, stale)
	refused := timelineRejection(t, e, "revision_conflict")
	if refused.Identity.CommandID != stale.CommandID {
		t.Fatal("lease/CAS refusal lost the original command identity")
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE collaboration_clients SET expires_at=clock_timestamp()-interval '1 second' WHERE id=$1`, a.id); e != nil {
		t.Fatal(e)
	}
	// A durable refusal remains the same original receipt after lease expiry.
	// Testing a new edit must use a new immutable command identity.
	_, e = s.Execute(ctx, p, stale)
	timelineRejection(t, e, "revision_conflict")
	fresh := stale
	fresh.CommandID, fresh.CorrelationID = domain.ID(), domain.ID()
	fresh.ExpectedRevisions = map[string]int64{track: 1}
	if _, e = s.Execute(ctx, p, fresh); errorCode(e) != "lease_lost" {
		t.Fatal("offline window kept writing", e)
	}
}

func TestCollaborationTimelineMutationFamiliesRequireLease(t *testing.T) {
	f := newTimelineFixture(t)
	s, p, proj := f.store, f.actor, f.project
	ctx := context.Background()
	asset, take, caption := domain.ID(), domain.ID(), domain.ID()
	if _, e := s.Execute(ctx, p, envelope(p, proj, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "replacement-domain.mp4", "mime_type": "video/mp4", "size": 1, "sha256": strings.Repeat("2", 64), "storage_key": "domain-fixture/" + asset, "duration_ms": 12000}, "take": domain.Row{"id": take, "entity_id": f.entity, "asset_id": asset, "label": "replacement metadata"}}, []string{f.entity}, nil)); e != nil {
		t.Fatal(e)
	}
	if _, e := executeWithEditLeases(t, s, ctx, p, envelope(p, proj, "caption.upsert", domain.Row{"id": caption, "startTick": 0, "endTick": 1000, "text": "已有字幕"}, nil, nil)); e != nil {
		t.Fatal(e)
	}
	upsert := f.clip(f.a, 0, 1000, 4000)
	upsert["volume"] = 0.5
	cases := []domain.Command{
		envelope(p, proj, "clip.upsert", upsert, []string{f.entity}, map[string]int64{f.a: 1}),
		envelope(p, proj, "clip.delete", domain.Row{"id": f.a}, []string{f.entity}, map[string]int64{f.a: 1}),
		f.command(t, domain.Row{"operation": "move", "usageId": f.a, "startTick": 20000}),
		envelope(p, proj, "clip.replaceTake", domain.Row{"usageId": f.a, "oldTakeId": f.take, "newTakeId": take, "sourceMap": domain.Row{"oldStartTick": 0, "oldEndTick": 12000, "newStartTick": 0, "newEndTick": 12000, "evidence": "相同素材时钟映射"}}, []string{f.entity}, map[string]int64{f.a: 1}),
		envelope(p, proj, "caption.upsert", domain.Row{"startTick": 2000, "endTick": 3000, "text": "新字幕"}, nil, nil),
		envelope(p, proj, "caption.delete", domain.Row{"id": caption}, nil, map[string]int64{caption: 1}),
		envelope(p, proj, "track.update", domain.Row{"id": f.track, "muted": true}, nil, map[string]int64{f.track: 1}),
	}
	for _, cmd := range cases {
		t.Run(cmd.Type, func(t *testing.T) {
			before := f.snapshot(t)
			required, e := s.RequiredEditLeases(ctx, p, cmd)
			if e != nil || len(required.Required) != 1 || required.Required[0].ResourceID != proj.TimelineID {
				t.Fatalf("requirements %+v %v", required, e)
			}
			if _, e = s.Execute(ctx, p, cmd); errorCode(e) != "lease_required" {
				t.Fatalf("unguarded mutation: %v", e)
			}
			if !reflect.DeepEqual(before, f.snapshot(t)) {
				t.Fatal("failed lease changed facts")
			}
		})
	}
	fork, _ := forkFixture(t, s, p, proj)
	clip := fork.Clips[0]
	change := domain.Row{"id": clip["id"], "entityId": clip["entityId"], "takeId": clip["takeId"], "kind": "media", "trackId": clip["trackId"], "startTick": 20000, "sourceInTick": clip["sourceInTick"], "durationTick": clip["durationTick"], "playbackRate": clip["playbackRate"], "volume": clip["volume"]}
	if _, e := executeWithEditLeases(t, s, ctx, p, envelope(p, fork.Project, "clip.upsert", change, []string{domain.String(clip, "entityId")}, map[string]int64{domain.String(clip, "id"): 1})); e != nil {
		t.Fatal(e)
	}
	merge := mergeFixture(t, s, p, proj, fork.Project.BranchID, allFields)
	required, e := s.RequiredEditLeases(ctx, p, merge)
	if e != nil || len(required.Required) != 1 || required.Required[0].ResourceID != proj.TimelineID {
		t.Fatalf("merge requirements %+v %v", required, e)
	}
	if _, e = s.Execute(ctx, p, merge); errorCode(e) != "lease_required" {
		t.Fatal("timeline merge bypass", e)
	}
}
