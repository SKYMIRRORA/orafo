package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

type assetSearchHTTPFixture struct {
	api     *Server
	store   *data.Store
	cookie  *http.Cookie
	csrf    string
	actor   data.Principal
	project domain.Project
}

func newAssetSearchHTTPFixture(t *testing.T) assetSearchHTTPFixture {
	t.Helper()
	t.Setenv("ORAFO_S3_ENDPOINT", "")
	api, store := testAPI(t)
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "检索HTTP测试用户", "password": "search-http-password-1234"}, nil, "")
	session := asRow(t, setup, 201)
	cookie, csrf := setup.Result().Cookies()[0], domain.String(session, "csrfToken")
	w := request(api, "POST", "/api/v1/projects", domain.Row{"name": "检索HTTP隔离夹具", "kind": "blank"}, cookie, csrf)
	asRow(t, w, 201)
	var project domain.Project
	if err := json.Unmarshal(w.Body.Bytes(), &project); err != nil {
		t.Fatal(err)
	}
	p := data.Principal{UserID: domain.String(domain.DecodeRow(session["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), Role: "owner"}
	// Sharing cases need one viewer seat; editor cases upgrade explicitly.
	if err := store.GrantTier(context.Background(), p.WorkspaceID, "yishi"); err != nil {
		t.Fatal(err)
	}
	return assetSearchHTTPFixture{api, store, cookie, csrf, p, project}
}

func (f assetSearchHTTPFixture) upload(t *testing.T, name, content string) domain.Asset {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err = form.WriteField("branchId", f.project.BranchID); err != nil {
		t.Fatal(err)
	}
	if err = form.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/api/v1/projects/"+f.project.ID+"/assets", &body)
	r.AddCookie(f.cookie)
	r.Header.Set("X-CSRF-Token", f.csrf)
	r.Header.Set("Idempotency-Key", domain.ID())
	r.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, r)
	v := asRow(t, w, 201)
	b, err := json.Marshal(v["asset"])
	if err != nil {
		t.Fatal(err)
	}
	var asset domain.Asset
	if err = json.Unmarshal(b, &asset); err != nil {
		t.Fatal(err)
	}
	return asset
}

func (f assetSearchHTTPFixture) queryURL(query string) string {
	return "/api/v1/projects/" + f.project.ID + "/asset-search?branchId=" + f.project.BranchID + "&" + query
}

func (f assetSearchHTTPFixture) evidenceURL(key string) string {
	return "/api/v1/projects/" + f.project.ID + "/asset-search/evidence/" + url.PathEscape(key) + "?branchId=" + f.project.BranchID
}

func assertSearchHTTP(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	v := asRow(t, w, status)
	if code != "" && domain.String(v, "code") != code {
		t.Fatalf("wrong error contract: %s", w.Body.String())
	}
	noStore := false
	for _, value := range w.Header().Values("Cache-Control") {
		for _, directive := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(directive), "no-store") {
				noStore = true
			}
		}
	}
	if !noStore {
		t.Fatalf("search response HTTP %d must not be cached: %v", status, w.Header())
	}
}

func (f assetSearchHTTPFixture) state(t *testing.T) []byte {
	t.Helper()
	snapshot, err := f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	var counts [7]int64
	err = f.store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM commands),(SELECT count(*) FROM domain_events),(SELECT count(*) FROM outbox),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_outbox),(SELECT count(*) FROM transcription_jobs)`).Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4], &counts[5], &counts[6])
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(struct {
		Snapshot domain.Snapshot
		Counts   [7]int64
	}{snapshot, counts})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAssetSearchHTTPOriginalEvidenceViewerAndRevocation(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	original := "\ufeff开头😀e\u0301\r\n\r\n真实红色原文\r\n保留这行"
	asset := f.upload(t, "原始证据.txt", original)
	before := f.state(t)
	w := request(f.api, "GET", f.queryURL("q="+url.QueryEscape("红色")+"&source=text"), nil, f.cookie, "")
	assertSearchHTTP(t, w, 200, "")
	var result domain.AssetSearchResult
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result.Items) != 1 || result.Items[0].Asset.ID != asset.ID {
		t.Fatalf("actual uploaded original missing: %+v %v", result, err)
	}
	hit := result.Items[0]
	w = request(f.api, "GET", f.evidenceURL(hit.EvidenceKey), nil, f.cookie, "")
	assertSearchHTTP(t, w, 200, "")
	var evidence domain.AssetSearchEvidence
	if err := json.Unmarshal(w.Body.Bytes(), &evidence); err != nil || evidence.OriginalURL != "/api/v1/assets/"+asset.ID+"/file" || evidence.Window.Text != "真实红色原文\r\n保留这行" {
		t.Fatalf("evidence is not the exact saved paragraph: %+v %v", evidence, err)
	}
	download := request(f.api, "GET", evidence.OriginalURL, nil, f.cookie, "")
	if download.Code != 200 || download.Body.String() != original || data.Hash(download.Body.String()) != asset.SHA256 || evidence.Hit.Asset.SHA256 != asset.SHA256 {
		t.Fatal("search/evidence/download did not preserve exact original byte SHA")
	}
	for _, path := range []string{f.queryURL("q=x"), f.evidenceURL(hit.EvidenceKey)} {
		assertSearchHTTP(t, request(f.api, "GET", path, nil, nil, ""), 401, "unauthenticated")
	}
	for _, path := range []string{strings.Split(f.queryURL(""), "?")[0], strings.Split(f.evidenceURL(hit.EvidenceKey), "?")[0]} {
		if rejected := request(f.api, "POST", path, domain.Row{}, f.cookie, f.csrf); rejected.Code != http.StatusMethodNotAllowed {
			t.Fatalf("read route accepted a mutation method: %d", rejected.Code)
		}
	}
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("two search GETs/download/rejections changed snapshot or created commands/Run/ASR")
	}
	invitation := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invitation["token"], "name": "只读检索用户", "password": "search-viewer-password-1234"}, nil, "")
	viewer := asRow(t, joined, 201)
	viewerCookie := joined.Result().Cookies()[0]
	before = f.state(t)
	for _, path := range []string{f.queryURL("q=" + url.QueryEscape("红色") + "&source=text"), f.evidenceURL(hit.EvidenceKey)} {
		assertSearchHTTP(t, request(f.api, "GET", path, nil, viewerCookie, ""), 200, "")
	}
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("viewer GET changed domain state")
	}
	if _, err := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, domain.String(domain.DecodeRow(viewer["user"]), "id")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{f.queryURL("q=x"), f.evidenceURL(hit.EvidenceKey)} {
		assertSearchHTTP(t, request(f.api, "GET", path, nil, viewerCookie, ""), 401, "unauthenticated")
	}
	if denied := request(f.api, "GET", evidence.OriginalURL, nil, viewerCookie, ""); denied.Code != 401 {
		t.Fatal("revoked viewer downloaded original")
	}
}

func TestAssetSearchHTTPRejectsAmbiguousQueriesAndForeignBranch(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	for _, query := range []string{
		"q=word&unknown=x", "q=a&q=b", "q=a&branchId=" + f.project.BranchID,
		"q=a&limit=", "q=a&limit=0", "q=a&limit=-1", "q=a&limit=51", "q=a&limit=1.5", "q=a&limit=no",
		"q=%FF", "q=%GG", "q=", "q=%20%20", "source=text", "q=a&media=any", "q=a&source=ocr",
	} {
		t.Run(query, func(t *testing.T) {
			assertSearchHTTP(t, request(f.api, "GET", f.queryURL(query), nil, f.cookie, ""), 400, "invalid_argument")
		})
	}
	assertSearchHTTP(t, request(f.api, "GET", "/api/v1/projects/"+f.project.ID+"/asset-search?q=a", nil, f.cookie, ""), 400, "invalid_argument")
	other := asRow(t, request(f.api, "POST", "/api/v1/projects", domain.Row{"name": "其他方案边界", "kind": "blank"}, f.cookie, f.csrf), 201)
	assertSearchHTTP(t, request(f.api, "GET", "/api/v1/projects/"+f.project.ID+"/asset-search?branchId="+domain.String(other, "branchId")+"&q=a", nil, f.cookie, ""), 404, "not_found")
	a := f.upload(t, "needle.txt", "needle")
	w := request(f.api, "GET", f.queryURL("q=needle&source=text"), nil, f.cookie, "")
	assertSearchHTTP(t, w, 200, "")
	var result domain.AssetSearchResult
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result.Items) != 1 || result.Items[0].Asset.ID != a.ID {
		t.Fatal("fixture result missing", err)
	}
	path := f.evidenceURL(result.Items[0].EvidenceKey)
	for _, suffix := range []string{"&unknown=x", "&branchId=" + f.project.BranchID} {
		assertSearchHTTP(t, request(f.api, "GET", path+suffix, nil, f.cookie, ""), 400, "invalid_argument")
	}
}

func TestAssetSearchHTTPStaleCursorEvidenceAndUnavailableSourceStatuses(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	a := f.upload(t, "needle display.txt", "needle one\n\nneedle two")
	w := request(f.api, "GET", f.queryURL("q=needle&source=text&limit=1"), nil, f.cookie, "")
	assertSearchHTTP(t, w, 200, "")
	var first domain.AssetSearchResult
	if err := json.Unmarshal(w.Body.Bytes(), &first); err != nil || first.NextCursor == "" || len(first.Items) != 1 {
		t.Fatal("pagination baseline missing", err)
	}
	w = request(f.api, "GET", f.queryURL("q=needle&source=metadata"), nil, f.cookie, "")
	assertSearchHTTP(t, w, 200, "")
	var metadata domain.AssetSearchResult
	if err := json.Unmarshal(w.Body.Bytes(), &metadata); err != nil {
		t.Fatal(err)
	}
	metadataKey := ""
	for _, hit := range metadata.Items {
		if hit.Source.Field == "displayName" {
			metadataKey = hit.EvidenceKey
		}
	}
	if metadataKey == "" {
		t.Fatal("no display-name source identity")
	}
	if _, err := f.store.Pool.Exec(ctx, `UPDATE asset_metadata SET display_name='changed needle',revision=revision+1 WHERE asset_id=$1`, a.ID); err != nil {
		t.Fatal(err)
	}
	before := f.state(t)
	assertSearchHTTP(t, request(f.api, "GET", f.queryURL("q=needle&source=text&limit=1&cursor="+url.QueryEscape(first.NextCursor)), nil, f.cookie, ""), 409, "search_cursor_stale")
	assertSearchHTTP(t, request(f.api, "GET", f.evidenceURL(metadataKey), nil, f.cookie, ""), 409, "search_evidence_stale")
	path, err := f.api.Assets.Resolve(ctx, f.actor, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(path, path+".held"); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(path+".held", path)
	assertSearchHTTP(t, request(f.api, "GET", f.evidenceURL(first.Items[0].EvidenceKey), nil, f.cookie, ""), 503, "search_source_unavailable")
	w = request(f.api, "GET", f.queryURL("q=needle&source=text"), nil, f.cookie, "")
	assertSearchHTTP(t, w, 200, "")
	var partial domain.AssetSearchResult
	if err = json.Unmarshal(w.Body.Bytes(), &partial); err != nil || partial.Coverage.Complete || partial.Coverage.Text.ReadFailed != 1 || partial.Counts.Complete {
		t.Fatalf("HTTP200 hid missing-source partial coverage: %+v %v", partial, err)
	}
	if err = os.Rename(path+".held", path); err != nil {
		t.Fatal(err)
	}
	assertSearchHTTP(t, request(f.api, "GET", f.evidenceURL(first.Items[0].EvidenceKey), nil, f.cookie, ""), 200, "")
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("409/503/read recovery changed snapshot or submitted work")
	}
}

func TestAssetSearchOpenAPIPreciseReadOnlyContract(t *testing.T) {
	doc := OpenAPI()
	paths := doc["paths"].(domain.Row)
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	for _, item := range []struct{ path, schema string }{{"/projects/{projectID}/asset-search", "AssetSearchResult"}, {"/projects/{projectID}/asset-search/evidence/{evidenceKey}", "AssetSearchEvidence"}} {
		path := paths[item.path].(domain.Row)
		if path["post"] != nil || path["put"] != nil || path["delete"] != nil || path["get"] == nil {
			t.Fatal("search contract must expose only reading", item.path)
		}
		get := path["get"].(domain.Row)
		parameters := append([]domain.Row{}, path["parameters"].([]domain.Row)...)
		parameters = append(parameters, get["parameters"].([]domain.Row)...)
		required := map[string]string{"projectID": "path", "branchId": "query"}
		if strings.Contains(item.path, "evidenceKey") {
			required["evidenceKey"] = "path"
		} else {
			required["q"] = "query"
		}
		for name, where := range required {
			found := 0
			for _, parameter := range parameters {
				if parameter["name"] == name && parameter["in"] == where && parameter["required"] == true {
					found++
				}
			}
			if found != 1 {
				t.Fatalf("required parameter %s not declared exactly once on %s", name, item.path)
			}
		}
		responses := get["responses"].(domain.Row)
		for _, status := range []string{"200", "400", "401", "403", "404", "409", "503"} {
			if responses[status] == nil {
				t.Fatal("status absent", item.path, status)
			}
		}
		responseSchema := responses["200"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)["schema"].(domain.Row)
		if responseSchema["$ref"] != "#/components/schemas/"+item.schema {
			t.Fatal("route uses unstructured/incorrect response schema")
		}
	}
	result := schemas["AssetSearchResult"].(domain.Row)
	evidence := schemas["AssetSearchEvidence"].(domain.Row)
	if result["additionalProperties"] != false || evidence["additionalProperties"] != false {
		t.Fatal("search responses are not precise objects")
	}
	rp := result["properties"].(domain.Row)
	ep := evidence["properties"].(domain.Row)
	for _, name := range []string{"query", "items", "counts", "coverage", "limits", "projectRevision", "branchRevision", "nextCursor", "matcherVersion"} {
		if rp[name] == nil {
			t.Fatal("response field undocumented", name)
		}
	}
	hit := rp["items"].(domain.Row)["items"].(domain.Row)["properties"].(domain.Row)
	source := hit["source"].(domain.Row)["properties"].(domain.Row)
	locator := hit["locator"].(domain.Row)["properties"].(domain.Row)
	for _, name := range []string{"sourceId", "revision", "branchId", "textSHA256", "segmentId", "alignment", "entityId", "takeId"} {
		if source[name] == nil {
			t.Fatal("source identity field absent", name)
		}
	}
	for _, name := range []string{"startCp", "endCp", "startTick", "endTick", "timebase"} {
		if locator[name].(domain.Row)["type"] != "integer" {
			t.Fatal("exact position must be an integer", name)
		}
	}
	if ep["originalUrl"].(domain.Row)["type"] != "string" || !reflect.DeepEqual(ep["hit"], rp["items"].(domain.Row)["items"]) || ep["window"].(domain.Row)["properties"].(domain.Row)["startCp"].(domain.Row)["type"] != "integer" {
		t.Fatal("evidence schema lost original URL/shared hit/absolute window offsets")
	}
}
