package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func TestHarnessTextProposalCreationRejectionIsDurableAndOriginal(t *testing.T) {
	a, store, _, run, in := textProposalFixture(t)
	ctx := context.Background()
	in.RunID = uuid.NewString()
	in.SessionID = uuid.NewString()
	in.Selection.Targets[0].ExpectedRevision++
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := a.Repo.CreateTextRevisionRun(ctx, run.Scope, in); errs <- e }()
	}
	wg.Wait()
	close(errs)
	var original TextRevisionRunAdmission
	for err := range errs {
		var admitted *textRevisionAdmissionError
		if !errors.As(err, &admitted) || admitted.Admission.Code != "TEXT_REVISION_SOURCE_CONFLICT" {
			t.Fatal(err)
		}
		if original.RequestHash != "" && !reflect.DeepEqual(original, admitted.Admission) {
			t.Fatal("two rejection facts")
		}
		original = admitted.Admission
	}
	got, err := a.Repo.TextRevisionRunAdmission(ctx, run.Scope, in.RunID)
	if err != nil || !reflect.DeepEqual(got, original) {
		t.Fatal(got, err)
	}
	if _, err = a.Repo.Get(ctx, in.RunID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("rejected request created Run", err)
	}
	changed := in
	changed.Goal = "changed intent"
	_, err = a.Repo.CreateTextRevisionRun(ctx, run.Scope, changed)
	textProposalError(t, err, "IDEMPOTENCY_CONFLICT")
	generic := run
	generic.TextRevisionSelection = nil
	generic.ID = in.RunID
	textProposalError(t, a.Repo.Create(ctx, generic), "IDEMPOTENCY_CONFLICT")
	// A fresh explicit identity with a refreshed selection may proceed, the old
	// rejected identity cannot be revived by restoring the formerly wanted source.
	in.RunID = uuid.NewString()
	in.Selection.Targets[0].ExpectedRevision--
	created, err := a.Repo.CreateTextRevisionRun(ctx, run.Scope, in)
	if err != nil || created.ID != in.RunID {
		t.Fatal(created, err)
	}
	if _, err = a.Repo.TextRevisionRunAdmission(ctx, run.Scope, created.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("accepted Run was falsely rejected", err)
	}
	var count int
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_text_revision_run_admissions`).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}

func TestHarnessTextProposalCreationTransientIsNotRejected(t *testing.T) {
	a, _, _, run, in := textProposalFixture(t)
	ctx := context.Background()
	in.RunID = uuid.NewString()
	load := a.Repo.LoadTextRevisionSources
	a.Repo.LoadTextRevisionSources = func(context.Context, pgx.Tx, domain.TextRevisionScope) ([]domain.TextRevisionSource, []domain.TextRevisionSpeechSource, []domain.TextRevisionSpeechOwner, error) {
		return nil, nil, nil, context.DeadlineExceeded
	}
	_, err := a.Repo.CreateTextRevisionRun(ctx, run.Scope, in)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if _, err = a.Repo.TextRevisionRunAdmission(ctx, run.Scope, in.RunID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("transient became permanent rejection", err)
	}
	a.Repo.LoadTextRevisionSources = load
	if _, err = a.Repo.CreateTextRevisionRun(ctx, run.Scope, in); err != nil {
		t.Fatal(err)
	}
}

func TestHarnessTextProposalCreationDeletedSourceIsDurablyRejected(t *testing.T) {
	a, _, _, run, in := textProposalFixture(t)
	ctx := context.Background()
	in.RunID = uuid.NewString()
	in.Selection.Targets[0].Target.ResourceID = uuid.NewString()
	_, err := a.Repo.CreateTextRevisionRun(ctx, run.Scope, in)
	var rejected *textRevisionAdmissionError
	if !errors.As(err, &rejected) || rejected.Admission.Code != "TEXT_REVISION_SOURCE_CONFLICT" {
		t.Fatal(err)
	}
	if _, err = a.Repo.TextRevisionRunAdmission(ctx, run.Scope, in.RunID); err != nil {
		t.Fatal(err)
	}
}

func TestHarnessTextProposalCancelBindConcurrentLinearization(t *testing.T) {
	a, store, _, run, p := textHandoffFixture(t)
	ctx := context.Background()
	before := textProposalCount(t, store, "commands")
	start := make(chan struct{})
	bindDone := make(chan error, 1)
	cancelDone := make(chan error, 1)
	go func() {
		<-start
		_, err := a.Repo.BindTextRevisionProposal(ctx, run.ID, p.ID, textBindRequest(p))
		bindDone <- err
	}()
	go func() {
		<-start
		_, err := a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "cancel", ExpectedPlanRevision: 1})
		cancelDone <- err
	}()
	close(start)
	bindErr := <-bindDone
	if err := <-cancelDone; err != nil {
		t.Fatal(err)
	}
	current, err := a.Repo.Get(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.Repo.TextRevisionProposal(ctx, current, p.ID)
	if err != nil || got.Status != "cancelled" {
		t.Fatal(got, err)
	}
	if bindErr == nil {
		if got.Binding.State != "bound" {
			t.Fatal("confirmed approval lost")
		}
	} else {
		textProposalError(t, bindErr, "CONTROL_PENDING")
		if got.Binding.State != "unbound" {
			t.Fatal("denied binding persisted")
		}
	}
	if textProposalCount(t, store, "commands") != before {
		t.Fatal("race performed business write")
	}
}

func TestHarnessTextProposalHandoffHTTPUsesOriginalAndFreshAuth(t *testing.T) {
	a, store, actor, run, p := textHandoffFixture(t)
	ctx := context.Background()
	svc := NewService(store.Pool, nil, a.Gateway)
	svc.Repo = a.Repo
	checks, revokeAt := 0, 0
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return actor.WorkspaceID, actor.UserID, nil })
	svc.SetProjectAccess(func(c context.Context, w, u, project string) error { return store.CheckProject(c, actor, project) })
	svc.SetTextRevisionReauthenticate(func(*http.Request) (string, string, error) {
		checks++
		if revokeAt > 0 && checks >= revokeAt {
			return "", "", &RuntimeError{"AUTH_REVOKED", "revoked"}
		}
		return actor.WorkspaceID, actor.UserID, nil
	})
	request := func(method, path string, body []byte) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		svc.Handler().ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewReader(body)))
		return w
	}
	base := "/runs/" + run.ID + "/text-revision-proposals/" + p.ID
	w := request("PUT", base+"/binding", []byte(`{`))
	if w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = request("PUT", base+"/binding", marshal(textBindRequest(p)))
	var bound TextRevisionProposal
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &bound) != nil || bound.Binding.State != "bound" || !sameTextRevisionSemantic(bound.ProposedCommand, p.ProposedCommand) {
		t.Fatal(w.Code, w.Body.String())
	}
	in := textResultRequest(p)
	w = request("POST", base+"/result", marshal(in))
	if w.Code != 409 || !strings.Contains(w.Body.String(), "TEXT_REVISION_RESULT_UNKNOWN") {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := store.Execute(ctx, actor, p.ProposedCommand); err != nil {
		t.Fatal(err)
	}
	checks = 0
	revokeAt = 2
	w = request("POST", base+"/result", marshal(in))
	if w.Code != 403 || strings.Contains(w.Body.String(), "改写后") {
		t.Fatal("late auth exposed receipt", w.Code)
	}
	revokeAt = 0
	w = request("POST", base+"/result", marshal(in))
	var result TextRevisionResultReceipt
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Decision != "accepted" || result.CommandID != p.ProposedCommand.CommandID {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestHarnessTextProposalCreationHTTPAdmissionAndExact404(t *testing.T) {
	a, store, p, run, in := textProposalFixture(t)
	svc := NewService(store.Pool, nil, a.Gateway)
	svc.Repo = a.Repo
	actor := p.UserID
	checks, revokeAt := 0, 0
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, actor, nil })
	svc.SetProjectAccess(func(c context.Context, w, u, project string) error { return store.CheckProject(c, p, project) })
	svc.SetTextRevisionReauthenticate(func(*http.Request) (string, string, error) {
		checks++
		if revokeAt > 0 && checks >= revokeAt {
			return "", "", &RuntimeError{"AUTH_REVOKED", "revoked"}
		}
		return p.WorkspaceID, actor, nil
	})
	request := func(method, path string, body []byte) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		svc.Handler().ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewReader(body)))
		return w
	}
	id := uuid.NewString()
	path := "/projects/" + run.Scope.ProjectID + "/text-revision-run-admissions/" + id
	for _, route := range []string{path, "/runs/" + id} {
		w := request("GET", route, nil)
		if w.Code != 404 || strings.TrimSpace(w.Body.String()) != `{"error":{"code":"NOT_FOUND","message":"no rows in result set"}}` {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	in.RunID = id
	in.Selection.Targets[0].ExpectedRevision++
	w := request("POST", "/projects/"+run.Scope.ProjectID+"/text-revision-runs", marshal(in))
	if w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	var response struct {
		Error struct {
			Code      string                   `json:"code"`
			Admission TextRevisionRunAdmission `json:"admission"`
		} `json:"error"`
	}
	if json.Unmarshal(w.Body.Bytes(), &response) != nil || response.Error.Code != "TEXT_REVISION_CREATE_REJECTED" || !reflect.DeepEqual(response.Error.Admission.Request, in) {
		t.Fatal(w.Body.String())
	}
	w = request("GET", path, nil)
	var admission TextRevisionRunAdmission
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &admission) != nil || !reflect.DeepEqual(admission, response.Error.Admission) || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal(w.Code, w.Body.String())
	}
	actor = uuid.NewString()
	w = request("GET", path, nil)
	if w.Code != 404 || strings.Contains(w.Body.String(), in.Goal) {
		t.Fatal("cross actor leak", w.Code)
	}
	actor = p.UserID
	checks = 0
	revokeAt = 2
	w = request("GET", path, nil)
	if w.Code != 403 || strings.Contains(w.Body.String(), in.Goal) {
		t.Fatal("late auth leak", w.Code)
	}
	revokeAt = 0
	w = request("POST", "/projects/"+run.Scope.ProjectID+"/text-revision-runs", []byte(`{"runId":`))
	if w.Code != 400 {
		t.Fatal("malformed JSON", w.Code, w.Body.String())
	}
}

func TestHarnessTextProposalCancelledUnboundCannotReopen(t *testing.T) {
	a, _, _, run, p := textHandoffFixture(t)
	ctx := context.Background()
	if p.ID != p.Preview.Plan.ProposalID || p.ID != p.ProposedCommand.CausationID {
		t.Fatal("proposal identity split")
	}
	_, err := a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "cancel", ExpectedPlanRevision: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"resume", "steer", "material"} {
		if _, err = a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: kind, Text: "new intent", ExpectedPlanRevision: 1}); err == nil {
			t.Fatal("reopened", kind)
		}
	}
	for _, terminal := range []bool{false, true} {
		if terminal {
			if _, err = a.Repo.Transition(ctx, run.ID, CancelRequested, ""); err != nil {
				t.Fatal(err)
			}
			if _, err = a.Repo.Transition(ctx, run.ID, Cancelled, ""); err != nil {
				t.Fatal(err)
			}
		}
		current, e := a.Repo.Get(ctx, run.ID)
		if e != nil {
			t.Fatal(e)
		}
		got, e := a.Repo.TextRevisionProposal(ctx, current, p.ID)
		if e != nil || got.Status != "cancelled" || got.Binding.State != "unbound" {
			t.Fatal(got, e)
		}
		_, e = a.Repo.BindTextRevisionProposal(ctx, run.ID, p.ID, textBindRequest(p))
		textProposalError(t, e, "CONTROL_PENDING")
	}
}
