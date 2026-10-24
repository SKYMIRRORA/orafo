package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type creativeTeamInsightFake struct {
	reads, writes int
	last          data.Principal
	q             creativeteam.TraceQuery
	in            creativeteam.EvaluationRequest
}

func (f *creativeTeamInsightFake) CreativeTeamTraces(_ context.Context, p data.Principal, q creativeteam.TraceQuery) (creativeteam.TraceList, error) {
	f.reads++
	f.last = p
	f.q = q
	return creativeteam.TraceList{Traces: []creativeteam.TraceSummary{}}, nil
}
func (f *creativeTeamInsightFake) CreativeTeamTrace(_ context.Context, p data.Principal, q creativeteam.TraceQuery, _ string, _ int) (creativeteam.TraceDetail, error) {
	f.reads++
	f.last = p
	f.q = q
	return creativeteam.TraceDetail{Entries: []creativeteam.TraceEntry{}}, nil
}
func (f *creativeTeamInsightFake) CreativeTeamComparison(_ context.Context, p data.Principal, q creativeteam.ComparisonQuery) (creativeteam.ConfigurationComparison, error) {
	f.reads++
	f.last = p
	f.q = q.TraceQuery
	return creativeteam.ConfigurationComparison{}, nil
}
func (f *creativeTeamInsightFake) CreativeTeamEvaluations(_ context.Context, p data.Principal, q creativeteam.TraceQuery) (creativeteam.EvaluationList, error) {
	f.reads++
	f.last = p
	f.q = q
	return creativeteam.EvaluationList{Evaluations: []creativeteam.Evaluation{}}, nil
}
func (f *creativeTeamInsightFake) RecordCreativeTeamEvaluation(_ context.Context, p data.Principal, in creativeteam.EvaluationRequest) (creativeteam.EvaluationReceipt, error) {
	f.writes++
	f.last = p
	f.in = in
	return creativeteam.EvaluationReceipt{CommandID: in.CommandID, Kind: "evaluation.create", Status: "recorded"}, nil
}
func creativeTeamInsightRequest(router http.Handler, method, path, body string, ss *data.Session) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if ss != nil {
		r = r.WithContext(context.WithValue(r.Context(), sessionKey, *ss))
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	return w
}
func creativeTeamInsightSession() data.Session {
	return data.Session{Developer: true, Principal: data.Principal{UserID: domain.ID(), WorkspaceID: domain.ID(), Role: "editor"}}
}

func TestCreativeTeamInsightHTTPGateBeforeDecodeOrStore(t *testing.T) {
	f := &creativeTeamInsightFake{}
	r := chi.NewRouter()
	registerCreativeTeamInsightHandlers(r, f)
	for _, ss := range []*data.Session{nil, {Principal: data.Principal{Role: "owner"}}, {Developer: true, Principal: data.Principal{TokenScope: "write"}}} {
		for _, route := range []struct{ method, path string }{{"GET", "/traces"}, {"GET", "/traces/bad/generations/1"}, {"GET", "/comparison"}, {"GET", "/evaluations"}, {"POST", "/evaluations"}} {
			w := creativeTeamInsightRequest(r, route.method, route.path, "{bad", ss)
			if w.Code != 403 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
				t.Fatal(w.Code, w.Body.String())
			}
		}
	}
	if f.reads != 0 || f.writes != 0 {
		t.Fatal("permission checked after private read or mutation")
	}
}
func TestCreativeTeamInsightHTTPStrictScopeAndReadOnlyRouting(t *testing.T) {
	f := &creativeTeamInsightFake{}
	r := chi.NewRouter()
	registerCreativeTeamInsightHandlers(r, f)
	ss := creativeTeamInsightSession()
	project, branch, task := domain.ID(), domain.ID(), domain.ID()
	q := "?projectId=" + project + "&branchId=" + branch
	for _, suffix := range []string{"/traces", "/traces/" + task + "/generations/2", "/evaluations", "/comparison"} {
		path := suffix + q
		if suffix == "/comparison" {
			path += "&kind=definition&key=episode_writer&leftRevision=1&rightRevision=2"
		}
		w := creativeTeamInsightRequest(r, "GET", path, "", &ss)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if f.reads != 4 || f.writes != 0 || f.last != ss.Principal || f.q.ProjectID != project || f.q.BranchID != branch {
		t.Fatal("read scope or side effects changed", f)
	}
	for _, tail := range []string{"", "?projectId=" + project, "?projectId=" + project + "&branchId=bad", q + "&branchId=" + branch, q + "&actorId=" + domain.ID(), q + "&limit=51", q + "&limit=0", q + "&limit=", q + "&cursor=%ZZ"} {
		w := creativeTeamInsightRequest(r, "GET", "/traces"+tail, "", &ss)
		if w.Code != 400 {
			t.Fatal(tail, w.Code, w.Body.String())
		}
	}
	w := creativeTeamInsightRequest(r, "GET", "/traces"+q, `{"goal":"private"}`, &ss)
	if w.Code != 400 || f.reads != 4 {
		t.Fatal("invalid query reached store", w.Code, f.reads)
	}
}
func TestCreativeTeamInsightHTTPEvaluationStrictOriginalIntent(t *testing.T) {
	f := &creativeTeamInsightFake{}
	r := chi.NewRouter()
	registerCreativeTeamInsightHandlers(r, f)
	ss := creativeTeamInsightSession()
	score := 0
	in := creativeteam.EvaluationRequest{CommandID: domain.ID(), ProjectID: domain.ID(), BranchID: domain.ID(), TaskID: domain.ID(), Generation: 1, DefinitionRef: creativeteam.InsightRef{Kind: "definition", ID: "episode_writer", Revision: 1, Digest: strings.Repeat("a", 64)}, Score: &score, Verdict: "needs_revision", Comment: "动作缺少承接"}
	raw, _ := json.Marshal(in)
	w := creativeTeamInsightRequest(r, "POST", "/evaluations", string(raw), &ss)
	if w.Code != 200 || f.writes != 1 || f.in.Score == nil || *f.in.Score != 0 || f.last != ss.Principal {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, bad := range []string{`null`, strings.Replace(string(raw), `"score":0`, `"score":null`, 1), strings.Replace(string(raw), `"score":0`, `"score":0,"score":5`, 1), strings.TrimSuffix(string(raw), "}") + `,"actorId":"` + domain.ID() + `"}`, strings.TrimSuffix(string(raw), "}") + `,"sourceDigest":"fake"}`, string(raw) + `{}`, strings.Replace(string(raw), `"verdict":"needs_revision"`, `"verdict":"adopt"`, 1)} {
		w = creativeTeamInsightRequest(r, "POST", "/evaluations", bad, &ss)
		if w.Code != 400 {
			t.Fatal(bad, w.Code, w.Body.String())
		}
	}
	if f.writes != 1 || f.reads != 0 {
		t.Fatal("invalid or authoritative fields reached store")
	}
}
