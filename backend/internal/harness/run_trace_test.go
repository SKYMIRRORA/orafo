package harness

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestRunTraceStrictScopeAndBodyFreeMetadata(t *testing.T) {
	project, branch := uuid.NewString(), uuid.NewString()
	valid := "/runs/" + uuid.NewString() + "/trace?" + url.Values{"projectId": {project}, "branchId": {branch}}.Encode()
	p, b, e := runTraceQuery(httptest.NewRequest("GET", valid, nil))
	if e != nil || p != project || b != branch {
		t.Fatal(p, b, e)
	}
	for name, path := range map[string]string{"empty": "/trace", "missing": "/trace?projectId=" + project, "extra": valid + "&actorId=" + uuid.NewString(), "duplicate": valid + "&branchId=" + branch, "empty-value": valid + "&branchId=", "bad-id": "/trace?projectId=no&branchId=" + branch, "malformed": valid + "&%=x"} {
		t.Run(name, func(t *testing.T) {
			if _, _, e := runTraceQuery(httptest.NewRequest("GET", path, nil)); e == nil {
				t.Fatal("accepted ambiguous scope")
			}
		})
	}
	if _, _, e := runTraceQuery(httptest.NewRequest("GET", valid, strings.NewReader("null"))); e == nil {
		t.Fatal("GET body accepted")
	}
	out := RunTraceV1{SchemaVersion: 1, Outputs: []RunTraceOutput{}, Omissions: []string{}, Source: RunTraceSource{Targets: []RunTraceTarget{}}}
	raw, _ := json.Marshal(out)
	for _, bad := range []string{"goal", "prompt", "request", "instruction", "provenance", "storage", "url", "sourceMap", "text"} {
		if strings.Contains(string(raw), `"`+bad+`"`) {
			t.Fatal("private or invented field", bad)
		}
	}
	if strings.Contains(string(raw), "null") {
		t.Fatal("required arrays must be explicit", string(raw))
	}
}

func TestRunTraceOutputIdentityDoesNotTrustProvenance(t *testing.T) {
	for _, op := range []string{"attempt-output-0", "attempt-output-23"} {
		if !traceActualOutput(op, []string{"attempt"}) {
			t.Fatal(op)
		}
	}
	for _, op := range []string{"attempt-output-01", "attempt-output--1", "attempt-output-0-other", "other-output-0", "attempt-output-2000", "attempt-output-"} {
		if traceActualOutput(op, []string{"attempt"}) {
			t.Fatal("unproven output accepted", op)
		}
	}
	s := Scope{WorkspaceID: uuid.NewString(), ProjectID: uuid.NewString()}
	a := traceSinkCommandID(s, "attempt-output-0")
	if a == traceSinkCommandID(s, "other-output-0") {
		t.Fatal("different original operation conflated")
	}
	s.ProjectID = uuid.NewString()
	if a == traceSinkCommandID(s, "attempt-output-0") {
		t.Fatal("registration crossed project")
	}
}

func TestRunTraceTotalRowBudgetNeverTruncates(t *testing.T) {
	n, err := traceRowBudget(4998, RunTraceOutput{Usages: make([]RunTraceUsage, 1)})
	if err != nil || n != 5000 {
		t.Fatal(n, err)
	}
	if _, err = traceRowBudget(n, RunTraceOutput{}); err == nil {
		t.Fatal("a second output reset the total budget")
	}
	if _, err = traceRowBudget(0, RunTraceOutput{Usages: make([]RunTraceUsage, 5000)}); err == nil {
		t.Fatal("oversized output accepted")
	}
}
