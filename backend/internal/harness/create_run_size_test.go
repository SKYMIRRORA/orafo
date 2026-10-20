package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"orafo/internal/gateway"
	"strings"
	"testing"
)

func TestCreateRunRejectsUnsupportedImageSize(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	target := create("雨夜街角")
	g := &gateway.Gateway{ImageProtocol: "minimax"}
	svc := NewService(store.Pool, nil, g)
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetProjectAccess(a.Authorize)
	send := func(size string) *httptest.ResponseRecorder {
		in := CreateRunRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, Goal: "雨夜街角", Modality: "image", Mode: "delegate", Size: size, Budget: Budget{MaxSteps: 1, MaxImages: 1}}
		rec := httptest.NewRecorder()
		svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/runs", bytes.NewReader(marshal(in))))
		return rec
	}
	refused := func(rec *httptest.ResponseRecorder) bool {
		var body struct {
			Error struct{ Code, Message string }
		}
		return rec.Code == 400 && json.Unmarshal(rec.Body.Bytes(), &body) == nil && body.Error.Code == "CONTROL_UNSUPPORTED" && strings.Contains(body.Error.Message, "这个画幅暂不支持出图")
	}
	runs := func() int {
		var n int
		if e := store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM runtime_runs WHERE project_id=$1`, project.ID).Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	if rec := send("999x999"); !refused(rec) {
		t.Fatalf("999x999 was not refused: %d %s", rec.Code, rec.Body.String())
	}
	g.ImageProtocol = ""
	if rec := send("864x1536"); !refused(rec) {
		t.Fatalf("9:16 was admitted for a channel that cannot draw it: %d %s", rec.Code, rec.Body.String())
	}
	if n := runs(); n != 0 {
		t.Fatalf("refused sizes still created %d runs", n)
	}
	g.ImageProtocol = "minimax"
	if rec := send("864x1536"); rec.Code != 202 {
		t.Fatalf("9:16 was refused for minimax: %d %s", rec.Code, rec.Body.String())
	}
	if n := runs(); n != 1 {
		t.Fatalf("accepted size created %d runs", n)
	}
}
