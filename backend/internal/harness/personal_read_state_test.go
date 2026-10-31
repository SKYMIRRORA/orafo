package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestPersonalConversationReadStateCAS(t *testing.T) {
	a, _, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	c, _, err := a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), "读位对话")
	if err != nil {
		t.Fatal(err)
	}
	deviceA, deviceB := uuid.NewString(), uuid.NewString()
	anchor := uuid.NewString()
	s := personalTestService(t, a, p)

	// First put requires expectedRevision=0.
	w := personalHTTP(t, s, http.MethodPut, "/personal/conversations/"+c.ID+"/read-state", map[string]any{
		"expectedRevision": 1,
		"deviceId":         deviceA,
		"anchorItemId":     anchor,
		"lastReadSeq":      3,
	}, "")
	if w.Code != 409 || !strings.Contains(w.Body.String(), "PERSONAL_READ_STATE_REVISION_CONFLICT") {
		t.Fatalf("create with bad rev %d %s", w.Code, w.Body.String())
	}
	w = personalHTTP(t, s, http.MethodPut, "/personal/conversations/"+c.ID+"/read-state", map[string]any{
		"expectedRevision": 0,
		"deviceId":         deviceA,
		"anchorItemId":     anchor,
		"lastReadSeq":      3,
		"relativeOffset":   0.25,
	}, "")
	if w.Code != 200 {
		t.Fatalf("create %d %s", w.Code, w.Body.String())
	}
	var created struct {
		ReadState PersonalConversationReadState `json:"readState"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.ReadState.Revision != 1 || created.ReadState.LastReadSeq != 3 {
		t.Fatalf("create body %+v %v", created, err)
	}

	// Stale update.
	w = personalHTTP(t, s, http.MethodPut, "/personal/conversations/"+c.ID+"/read-state", map[string]any{
		"expectedRevision": 0,
		"deviceId":         deviceA,
		"anchorItemId":     anchor,
		"lastReadSeq":      4,
	}, "")
	if w.Code != 409 {
		t.Fatalf("stale update %d %s", w.Code, w.Body.String())
	}

	w = personalHTTP(t, s, http.MethodPut, "/personal/conversations/"+c.ID+"/read-state", map[string]any{
		"expectedRevision": 1,
		"deviceId":         deviceA,
		"anchorItemId":     anchor,
		"lastReadSeq":      5,
	}, "")
	if w.Code != 200 {
		t.Fatalf("update %d %s", w.Code, w.Body.String())
	}

	// Peer device ahead for tip.
	w = personalHTTP(t, s, http.MethodPut, "/personal/conversations/"+c.ID+"/read-state", map[string]any{
		"expectedRevision": 0,
		"deviceId":         deviceB,
		"anchorItemId":     "",
		"lastReadSeq":      9,
	}, "")
	if w.Code != 200 {
		t.Fatalf("peer create %d %s", w.Code, w.Body.String())
	}

	w = personalHTTP(t, s, http.MethodGet, "/personal/conversations/"+c.ID+"/read-state?deviceId="+deviceA, nil, "")
	if w.Code != 200 {
		t.Fatalf("get %d %s", w.Code, w.Body.String())
	}
	var got struct {
		ReadState *PersonalConversationReadState    `json:"readState"`
		Tip       *PersonalConversationReadStateTip `json:"tip"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ReadState == nil || got.ReadState.LastReadSeq != 5 || got.ReadState.Revision != 2 {
		t.Fatalf("device state %+v", got.ReadState)
	}
	if got.Tip == nil || got.Tip.LastReadSeq != 9 || got.Tip.DeviceID != deviceB {
		t.Fatalf("tip %+v", got.Tip)
	}

	// Read-state must not bump conversation updated_at.
	before, err := a.Repo.PersonalConversation(ctx, scope, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	w = personalHTTP(t, s, http.MethodPut, "/personal/conversations/"+c.ID+"/read-state", map[string]any{
		"expectedRevision": 2,
		"deviceId":         deviceA,
		"anchorItemId":     anchor,
		"lastReadSeq":      6,
	}, "")
	if w.Code != 200 {
		t.Fatalf("bump-check put %d %s", w.Code, w.Body.String())
	}
	after, err := a.Repo.PersonalConversation(ctx, scope, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !after.UpdatedAt.Equal(before.UpdatedAt) || after.Revision != before.Revision {
		t.Fatalf("conversation mutated by read-state: before=%+v after=%+v", before, after)
	}

	// Deleted conversation rejects further read-state writes.
	del, err := a.Repo.DeletePersonalConversation(ctx, scope, c.ID, after.Revision)
	if err != nil || !del.Deleted {
		t.Fatal(err, del)
	}
	w = personalHTTP(t, s, http.MethodPut, "/personal/conversations/"+c.ID+"/read-state", map[string]any{
		"expectedRevision": 3,
		"deviceId":         deviceA,
		"anchorItemId":     anchor,
		"lastReadSeq":      7,
	}, "")
	// authorize sees deleted as missing → 404; or PUT path may surface DELETED if it got past auth.
	if w.Code != 404 && !(w.Code == 409 && strings.Contains(w.Body.String(), "PERSONAL_CONVERSATION_DELETED")) {
		t.Fatalf("deleted put %d %s", w.Code, w.Body.String())
	}
}
