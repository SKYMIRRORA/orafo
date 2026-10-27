package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"orafo/internal/uploads"
)

func localTextProvenance() domain.Row {
	return domain.Row{"execution": "deterministic_local_tool", "recipe": "text.prepare", "taskId": domain.ID(), "generation": 1, "sourceObjectRevision": 1}
}

func assertLocalTextQuotaError(t *testing.T, err error) {
	t.Helper()
	var failure *domain.Error
	if !errors.As(err, &failure) || failure.Code != "storage_quota_exceeded" {
		t.Fatal("local candidate did not fail at the storage admission fence", err)
	}
}

func registerLocalText(t *testing.T, api *Server, p data.Principal, project domain.Project, operation, entity, content string, provenance domain.Row) (domain.Asset, domain.Take, error) {
	t.Helper()
	return api.Assets.RegisterOperationInBranchWithProvenance(context.Background(), p, project.ID, project.BranchID, entity, operation, "local-candidate.md", "text/markdown", bytes.NewBufferString(content), provenance)
}

func TestLocalTextQuotaRejectsBeforePublication(t *testing.T) {
	api, _, p, project, _, original, _, _ := archiveHTTPQuotaFixture(t)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(original.Size, 10))
	files, rows := archivePhysicalFiles(t, api.Assets.Root), legacyQuotaRows(t, api)
	calls := archivePublicationTrap(t, api)
	_, _, err := registerLocalText(t, api, p, project, domain.ID(), "", "new complete deterministic text candidate", localTextProvenance())
	assertLocalTextQuotaError(t, err)
	if calls.Load() != 0 || !reflect.DeepEqual(files, archivePhysicalFiles(t, api.Assets.Root)) || !reflect.DeepEqual(rows, legacyQuotaRows(t, api)) {
		t.Fatal("known quota refusal published bytes, contacted storage or committed candidate rows", calls.Load())
	}
}

func TestLocalTextInvalidTargetRejectsBeforePublication(t *testing.T) {
	api, _, p, project, _, _, _, _ := archiveHTTPQuotaFixture(t)
	files, rows := archivePhysicalFiles(t, api.Assets.Root), legacyQuotaRows(t, api)
	calls := archivePublicationTrap(t, api)
	_, _, err := registerLocalText(t, api, p, project, domain.ID(), domain.ID(), "candidate with missing original target", localTextProvenance())
	if err == nil || calls.Load() != 0 || !reflect.DeepEqual(files, archivePhysicalFiles(t, api.Assets.Root)) || !reflect.DeepEqual(rows, legacyQuotaRows(t, api)) {
		t.Fatal("missing target published local output before rejection", err, calls.Load())
	}
}

func TestLocalTextFullQuotaReplaysOriginalWithoutPublication(t *testing.T) {
	api, _, p, project, _, original, _, _ := archiveHTTPQuotaFixture(t)
	content, operation, provenance := "exact deterministic local output", domain.ID(), localTextProvenance()
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(original.Size+int64(len(content)), 10))
	asset, take, err := registerLocalText(t, api, p, project, operation, "", content, provenance)
	if err != nil {
		t.Fatal(err)
	}
	files, rows := archivePhysicalFiles(t, api.Assets.Root), legacyQuotaRows(t, api)
	calls := archivePublicationTrap(t, api)
	replayedAsset, replayedTake, err := registerLocalText(t, api, p, project, operation, "", content, provenance)
	if err != nil || replayedAsset.ID != asset.ID || replayedTake.ID != take.ID || replayedAsset.SHA256 != asset.SHA256 || calls.Load() != 0 {
		t.Fatal("full quota prevented exact original replay or republished bytes", err, calls.Load())
	}
	for key, value := range provenance {
		actual, _ := json.Marshal(take.Provenance[key])
		expected, _ := json.Marshal(value)
		if !bytes.Equal(actual, expected) {
			t.Fatal("local publication lost original provenance", key, take.Provenance)
		}
	}
	_, _, err = registerLocalText(t, api, p, project, operation, "", content+" changed", provenance)
	if err == nil || calls.Load() != 0 || !reflect.DeepEqual(files, archivePhysicalFiles(t, api.Assets.Root)) || !reflect.DeepEqual(rows, legacyQuotaRows(t, api)) {
		t.Fatal("changed bytes reused the original operation or published before its refusal", err, calls.Load())
	}
}

func TestLocalTextPublicationFailureRetainsOriginalOperation(t *testing.T) {
	api, _, p, project, _, original, _, _ := archiveHTTPQuotaFixture(t)
	content, operation, provenance := "local output whose remote receipt is not confirmed", domain.ID(), localTextProvenance()
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(original.Size+int64(len(content)), 10))
	rows := legacyQuotaRows(t, api)
	var calls atomic.Int64
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<Error><Code>AccessDenied</Code><Message>isolated local publication failure</Message></Error>`))
	}))
	defer remote.Close()
	s3, err := objectstore.New(objectstore.Config{Endpoint: remote.URL, AccessKey: "local-test-only", SecretKey: "local-test-only-secret", Bucket: "local-text-test"})
	if err != nil {
		t.Fatal(err)
	}
	api.Assets.ObjectStore = s3
	_, _, err = registerLocalText(t, api, p, project, operation, "", content, provenance)
	if err == nil || calls.Load() == 0 || !reflect.DeepEqual(rows, legacyQuotaRows(t, api)) {
		t.Fatal("publication failure committed local candidate rows", err, calls.Load())
	}
	// CAS/remote results are separate from PostgreSQL; retain uncertain bytes and
	// recover the original operation, never manufacture another candidate ID.
	api.Assets.ObjectStore = nil
	asset, take, err := registerLocalText(t, api, p, project, operation, "", content, provenance)
	if err != nil || asset.SHA256 != uploadSum([]byte(content)) || take.ID == "" || legacyQuotaRows(t, api)[2] != rows[2]+1 {
		t.Fatal("original local publication did not recover exactly once", asset, take, err)
	}
	if _, _, err = registerLocalText(t, api, p, project, operation, "", content, provenance); err != nil || legacyQuotaRows(t, api)[2] != rows[2]+1 {
		t.Fatal("recovery duplicated the original output", err)
	}
}

func TestLocalTextsAcrossProjectsShareWorkspaceQuota(t *testing.T) {
	api, store, p, first, _, original, _, _ := archiveHTTPQuotaFixture(t)
	second, err := store.CreateProject(context.Background(), p, "second-local-text-project", "visual", "")
	if err != nil {
		t.Fatal(err)
	}
	content := "same CAS bytes still consume each new candidate row"
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(original.Size+int64(len(content)), 10))
	var wait sync.WaitGroup
	start, results := make(chan struct{}), make(chan error, 2)
	for _, project := range []domain.Project{first, second} {
		wait.Add(1)
		go func(project domain.Project) {
			defer wait.Done()
			<-start
			_, _, err := registerLocalText(t, api, p, project, domain.ID(), "", content, localTextProvenance())
			results <- err
		}(project)
	}
	close(start)
	wait.Wait()
	close(results)
	passed, refused := 0, 0
	for err := range results {
		if err == nil {
			passed++
		} else {
			assertLocalTextQuotaError(t, err)
			refused++
		}
	}
	usage, err := store.CapacityUsage(context.Background(), p.WorkspaceID)
	if err != nil || passed != 1 || refused != 1 || usage.StorageUsedBytes != original.Size+int64(len(content)) {
		t.Fatal("local workspace quota was not serialized across projects", passed, refused, usage, err)
	}
}

func TestLocalTextCountsReservedStorageWithoutDoubleChargingResumable(t *testing.T) {
	api, _, p, project, _, original, _, _ := archiveHTTPQuotaFixture(t)
	content := legacyQuotaPNG(t)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(original.Size+int64(len(content)), 10))
	in := uploads.Input{ID: domain.ID(), ProjectID: project.ID, BranchID: project.BranchID, Name: "reserved.png", Kind: "image", MIME: "image/png", Size: int64(len(content)), SHA256: uploadSum(content)}
	if _, err := api.Uploads.Create(context.Background(), p, in); err != nil {
		t.Fatal(err)
	}
	files, rows := archivePhysicalFiles(t, api.Assets.Root), legacyQuotaRows(t, api)
	_, _, err := registerLocalText(t, api, p, project, domain.ID(), "", "must not steal an original upload reservation", localTextProvenance())
	assertLocalTextQuotaError(t, err)
	if !reflect.DeepEqual(files, archivePhysicalFiles(t, api.Assets.Root)) || !reflect.DeepEqual(rows, legacyQuotaRows(t, api)) {
		t.Fatal("local output consumed reserved space before refusal")
	}
	if _, err = api.Uploads.Put(context.Background(), p, in.ID, 0, in.SHA256, bytes.NewReader(content)); err != nil {
		t.Fatal(err)
	}
	completed, err := api.Uploads.Complete(context.Background(), p, in.ID)
	if err != nil || completed.State != "completed" || completed.Result == nil || completed.Result.Asset.SHA256 != in.SHA256 {
		t.Fatal("local quota opt-in changed original resumable accounting", completed, err)
	}
}

func TestLocalTextFenceLeavesOtherRegistrationContractsUnchanged(t *testing.T) {
	api, _, p, project, _, original, _, _ := archiveHTTPQuotaFixture(t)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(original.Size, 10))
	for _, provenance := range []domain.Row{{"execution": "provider", "recipe": "provider.text"}, {"execution": "provider", "recipe": "text.prepare"}, {"execution": "deterministic_local_tool", "recipe": "other.local.recipe"}} {
		if _, _, err := registerLocalText(t, api, p, project, domain.ID(), "", "synthetic original-contract registration", provenance); err != nil {
			t.Fatal("local-only fence changed an unrelated unreserved registration contract", provenance, err)
		}
	}
}
