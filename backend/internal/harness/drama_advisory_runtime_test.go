package harness

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

func TestProfessionalDeveloperRestrictionIsDistinctFromStorageFailure(t *testing.T) {
	s := NewService(nil, nil, nil)
	r := httptest.NewRequest("GET", "/", nil)
	check := func() {
		t.Helper()
		err := s.requireProfessionalDeveloperHTTP(r)
		var denied *RuntimeError
		if !errors.As(err, &denied) || denied.Code != "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED" {
			t.Fatal("missing specific restriction", err)
		}
		w := httptest.NewRecorder()
		writeDramaError(w, err)
		if w.Code != http.StatusForbidden {
			t.Fatalf("restriction must be403, got %d", w.Code)
		}
	}
	check()
	s.SetDramaDeveloperAuthorize(func(*http.Request) error { return invocationError("AUTH_REVOKED", "revoked") })
	check()
	s.SetDramaDeveloperAuthorize(func(*http.Request) error { return domain.E("forbidden", "not developer") })
	check()
	storage := errors.New("storage unavailable")
	s.SetDramaDeveloperAuthorize(func(*http.Request) error { return storage })
	if s.requireProfessionalDeveloperHTTP(r) != storage {
		t.Fatal("storage uncertainty became known role denial")
	}
	s.SetDramaDeveloperAuthorize(func(*http.Request) error { return nil })
	if err := s.requireProfessionalDeveloperHTTP(r); err != nil {
		t.Fatal(err)
	}
}

func TestProfessionalDeveloperPreservesFineAuthCodes(t *testing.T) {
	s := NewService(nil, nil, nil)
	r := httptest.NewRequest("GET", "/", nil)
	cases := []struct {
		code string
		want int
	}{
		{"MISSING_AUTH", http.StatusUnauthorized},
		{"EXPIRED_CARD", http.StatusUnauthorized},
		{"NO_PERMISSION", http.StatusForbidden},
	}
	for _, tc := range cases {
		s.SetDramaDeveloperAuthorize(func(*http.Request) error {
			return invocationError(tc.code, "fine:"+tc.code)
		})
		err := s.requireProfessionalDeveloperHTTP(r)
		var denied *RuntimeError
		if !errors.As(err, &denied) || denied.Code != tc.code {
			t.Fatalf("%s: got %v", tc.code, err)
		}
		w := httptest.NewRecorder()
		writeError(w, err)
		if w.Code != tc.want {
			t.Fatalf("%s status: got %d want %d body=%s", tc.code, w.Code, tc.want, w.Body.String())
		}
	}
}

func TestWritingAdvisoryKeepsOriginalToolLists(t *testing.T) {
	for _, task := range []string{"episode.draft", "episode.revise", "script.audit", "script.recheck", "shot.plan"} {
		ops, err := dramaBindingOperations(DramaTaskBinding{TaskType: task})
		if err != nil {
			t.Fatal(err)
		}
		for _, op := range ops {
			if op.OperationID == drama.WritingPlanReadOperation {
				t.Fatalf("historical %s gained advisory reads", task)
			}
		}
	}
	b := DramaTaskBinding{TaskType: "episode.revise", WritingPlan: &data.DramaWritingPlanPin{SchemaVersion: 1}}
	ops, err := dramaBindingOperations(b)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, op := range ops {
		if op.OperationID == drama.WritingPlanReadOperation {
			found++
		}
	}
	if found != 1 || len(ops) != 3 {
		t.Fatalf("bridge operations: %+v", ops)
	}
	b.TaskType = "script.recheck"
	ops, err = dramaBindingOperations(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if op.OperationID == drama.WritingPlanReadOperation {
			t.Fatal("native recheck gained writer-only tool")
		}
	}
	if drama.ValidateArguments(drama.WritingPlanReadOperation, []byte(`{"inputRefId":"script-source"}`)) == nil || drama.ValidateArguments(drama.WritingPlanReadOperation, []byte(`{"inputRefId":"writing-plan","artifactId":"unbound"}`)) == nil {
		t.Fatal("reader accepted live source or injected identity")
	}
}

func TestWritingAdvisorySelectorIsNarrow(t *testing.T) {
	base := DramaPrepareRequest{PlanID: uuid.NewString(), TaskType: "episode.revise", WritingPlanContext: &DramaWritingPlanContext{SchemaVersion: 1, ArtifactID: uuid.NewString(), ReviewArtifactID: uuid.NewString()}}
	if err := validateWritingPlanSelection(base); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*DramaPrepareRequest){
		"draft":           func(r *DramaPrepareRequest) { r.TaskType = "episode.draft" },
		"review":          func(r *DramaPrepareRequest) { r.TaskType = "script.recheck" },
		"no plan":         func(r *DramaPrepareRequest) { r.PlanID = "" },
		"candidate":       func(r *DramaPrepareRequest) { r.CandidateArtifactID = uuid.NewString() },
		"replacement":     func(r *DramaPrepareRequest) { r.ReplaceTaskID = uuid.NewString() },
		"rework":          func(r *DramaPrepareRequest) { r.ReworkReceiptID = uuid.NewString() },
		"findings":        func(r *DramaPrepareRequest) { r.RecheckFindingIDs = []string{uuid.NewString()} },
		"plan selection":  func(r *DramaPrepareRequest) { r.PlanSelection = &DramaTaskPlanSelection{} },
		"unknown version": func(r *DramaPrepareRequest) { r.WritingPlanContext.SchemaVersion = 2 },
		"same report":     func(r *DramaPrepareRequest) { r.WritingPlanContext.ReviewArtifactID = r.WritingPlanContext.ArtifactID },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			r := base
			selection := *base.WritingPlanContext
			r.WritingPlanContext = &selection
			mutate(&r)
			if validateWritingPlanSelection(r) == nil {
				t.Fatal("invalid selector accepted")
			}
		})
	}
}

func TestOrdinaryWritingIsVersionedAndSourceBound(t *testing.T) {
	source := DramaFrozenResource{InputRefID: "professional-source", Kind: "entity", Data: json.RawMessage(`{"type":"script","scriptDocumentJson":"{\"blocks\":[]}"}`)}
	b := DramaTaskBinding{TaskType: professionalWriterTask, Resources: []DramaFrozenResource{source}}
	if ordinaryProfessionalBinding(b) {
		t.Fatal("legacy binding lost developer gate")
	}
	b.OrdinaryWritingWorkflow = 1
	if !ordinaryProfessionalBinding(b) {
		t.Fatal("new structured writing route unavailable")
	}
	b.OrdinaryWritingWorkflow = 2
	if ordinaryProfessionalBinding(b) {
		t.Fatal("unknown route version accepted")
	}
	b.OrdinaryWritingWorkflow = 1
	b.TaskType = professionalReviewerTask
	if ordinaryProfessionalBinding(b) {
		t.Fatal("standalone review gained ordinary dispatch")
	}
	b.Resources = append(b.Resources, DramaFrozenResource{InputRefID: "candidate-source", Kind: "production_artifact", ID: uuid.NewString()})
	if !ordinaryProfessionalBinding(b) {
		t.Fatal("explicit candidate reviewer unavailable")
	}
	b.TaskType = "professional.colorist"
	if ordinaryProfessionalBinding(b) {
		t.Fatal("another professional role gained authority")
	}
	b.TaskType = professionalWriterTask
	b.Resources[0].Data = json.RawMessage(`{"type":"asset","scriptDocumentJson":"{}"}`)
	if ordinaryProfessionalBinding(b) {
		t.Fatal("media metadata became ordinary writing input")
	}
}

func TestWritingAdvisoryReaderOnlyReturnsFixedReports(t *testing.T) {
	raw := json.RawMessage(`{"schemaVersion":1,"payload":{"summary":"固定方案"}}`)
	resource := DramaFrozenResource{InputRefID: "writing-plan", Kind: "production_artifact", ID: uuid.NewString(), Revision: 1, Digest: dramaHash(raw), Data: raw}
	b := DramaTaskBinding{TaskType: "episode.revise", WritingPlan: &data.DramaWritingPlanPin{SchemaVersion: 1}, Resources: []DramaFrozenResource{resource}}
	result, err := dramaWritingPlanRead(b, []byte(`{"inputRefId":"writing-plan"}`), "read-original")
	if err != nil {
		t.Fatal(err)
	}
	var read professionalRead
	if json.Unmarshal(result, &read) != nil || !read.Coverage.Complete || read.Coverage.ReadReceiptID != "read-original" || read.SourceDigest != resource.Digest || string(read.Data) != string(raw) {
		t.Fatalf("unexpected fixed read: %s", result)
	}
	if _, err = dramaWritingPlanRead(b, []byte(`{"inputRefId":"writing-plan-review"}`), "read-missing"); err == nil {
		t.Fatal("reader fetched missing review")
	}
	b.WritingPlan = nil
	if _, err = dramaWritingPlanRead(b, []byte(`{"inputRefId":"writing-plan"}`), "read-forged"); err == nil {
		t.Fatal("old Run read advisory resource")
	}
}
