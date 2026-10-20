package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func useHTTPURL(f assetSearchHTTPFixture, a string) string {
	return "/api/v1/projects/" + f.project.ID + "/assets/" + a + "/use-record"
}
func useHTTPRead(t *testing.T, f assetSearchHTTPFixture, a string) domain.AssetUseRecord {
	t.Helper()
	w := request(f.api, "GET", useHTTPURL(f, a)+"?branchId="+f.project.BranchID, nil, f.cookie, "")
	assertSearchHTTP(t, w, 200, "")
	var v struct {
		Record domain.AssetUseRecord `json:"record"`
	}
	if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	return v.Record
}
func useHTTPCommand(f assetSearchHTTPFixture, r domain.AssetUseRecord, v domain.AssetUseValues) domain.Command {
	body, _ := json.Marshal(domain.Row{"assetId": r.AssetID, "values": v, "reason": "HTTP实际保存用户资料", "confirmImported": false})
	return domain.Command{CommandID: domain.ID(), Type: "assetUse.save", SchemaVersion: 1, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{AssetIDs: []string{r.AssetID}, EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{r.ID: r.Revision}, Payload: body, CorrelationID: domain.ID()}
}
func TestAssetUseHTTPRealOriginalSaveHistoryReceiptAndNoURLFetch(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	a := f.upload(t, "来源证明.txt", "用户原始内容🙂\r\n不得自动认定许可")
	r := useHTTPRead(t, f, a.ID)
	if r.RegisteredBy != "" || r.SHA256 != a.SHA256 || r.Size != a.Size {
		t.Fatal(r)
	}
	var fetched atomic.Int32
	proof := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fetched.Add(1); w.WriteHeader(200) }))
	defer proof.Close()
	v := domain.UnknownAssetUseValues()
	v.SourceURL = proof.URL + "/not-fetched"
	v.SourceNotes = "来自用户说明"
	v.OriginalDistribution = "forbidden"
	v.Proofs = []domain.AssetUseProof{{ID: domain.ID(), Title: "用户材料", Text: "待核对", URL: proof.URL + "/evidence"}}
	c := useHTTPCommand(f, r, v)
	save := request(f.api, "POST", useHTTPURL(f, a.ID)+"/commands", c, f.cookie, f.csrf)
	assertSearchHTTP(t, save, 200, "")
	var result domain.Result
	_ = json.Unmarshal(save.Body.Bytes(), &result)
	if result.CommandID != c.CommandID || result.BranchID != c.BranchID || result.Revisions[r.ID] != r.Revision+1 {
		t.Fatal("wrong success envelope")
	}
	before := f.state(t)
	record := useHTTPRead(t, f, a.ID)
	if record.ValuesDigest != domain.AssetUseValuesDigest(v) || record.RegisteredBy != f.actor.UserID {
		t.Fatal(record)
	}
	assertSearchHTTP(t, request(f.api, "GET", useHTTPURL(f, a.ID)+"/history?branchId="+f.project.BranchID+"&limit=1", nil, f.cookie, ""), 200, "")
	receipt := request(f.api, "GET", useHTTPURL(f, a.ID)+"/commands/"+c.CommandID+"?branchId="+f.project.BranchID, nil, f.cookie, "")
	assertSearchHTTP(t, receipt, 200, "")
	decoded := asRow(t, receipt, 200)
	if decoded["assetId"] != a.ID || decoded["actorId"] != f.actor.UserID {
		t.Fatal("receipt identity omitted")
	}
	assertSearchHTTP(t, request(f.api, "GET", useHTTPURL(f, a.ID)+"/commands/"+domain.ID()+"?branchId="+f.project.BranchID, nil, f.cookie, ""), 404, "not_found")
	if !bytes.Equal(before, f.state(t)) || fetched.Load() != 0 {
		t.Fatal("readonly fetched URL or changed data")
	}
	file := request(f.api, "GET", "/api/v1/assets/"+a.ID+"/file", nil, f.cookie, "")
	if file.Code != 200 {
		t.Fatal(file.Code)
	}
	sum := sha256.Sum256(file.Body.Bytes())
	if hex.EncodeToString(sum[:]) != a.SHA256 {
		t.Fatal("original changed by declaration")
	}
	assertSearchHTTP(t, request(f.api, "POST", useHTTPURL(f, a.ID)+"/commands", c, f.cookie, f.csrf), 200, "")
	var runs, attempts int
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts)`).Scan(&runs, &attempts); e != nil || runs != 0 || attempts != 0 {
		t.Fatal("declaration dispatched model", e)
	}
}
func TestAssetUseHTTPStrictQueriesAuthorityAndArchive(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	a := f.upload(t, "independent.txt", "source bytes")
	r := useHTTPRead(t, f, a.ID)
	c := useHTTPCommand(f, r, domain.UnknownAssetUseValues())
	for _, query := range []string{"", "branchId=" + f.project.BranchID + "&branchId=" + f.project.BranchID, "branchId=" + f.project.BranchID + "&unknown=x", "branchId=%GG", "branchId=x"} {
		assertSearchHTTP(t, request(f.api, "GET", useHTTPURL(f, a.ID)+"?"+query, nil, f.cookie, ""), 400, "invalid_argument")
	}
	for _, query := range []string{"limit=0", "limit=51", "limit=1.5", "limit=1&limit=2", "cursor=not-canonical"} {
		assertSearchHTTP(t, request(f.api, "GET", useHTTPURL(f, a.ID)+"/history?branchId="+f.project.BranchID+"&"+query, nil, f.cookie, ""), 400, "invalid_argument")
	}
	assertSearchHTTP(t, request(f.api, "GET", useHTTPURL(f, a.ID)+"?branchId="+f.project.BranchID, nil, nil, ""), 401, "unauthenticated")
	wrong := c
	wrong.Payload = []byte(strings.Replace(string(c.Payload), `"schemaVersion":1`, `"schemaVersion":9`, 1))
	assertSearchHTTP(t, request(f.api, "POST", useHTTPURL(f, a.ID)+"/commands", wrong, f.cookie, f.csrf), 400, "invalid_asset_use")
	inv := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": inv["token"], "name": "限制记录查看人", "password": "asset-use-viewer-1234"}, nil, "")
	session := asRow(t, joined, 201)
	viewerCookie := joined.Result().Cookies()[0]
	viewerID := domain.String(domain.DecodeRow(session["user"]), "id")
	assertSearchHTTP(t, request(f.api, "GET", useHTTPURL(f, a.ID)+"?branchId="+f.project.BranchID, nil, viewerCookie, ""), 200, "")
	viewerCmd := c
	viewerCmd.Actor.ID = viewerID
	viewerCmd.CommandID = domain.ID()
	assertSearchHTTP(t, request(f.api, "POST", useHTTPURL(f, a.ID)+"/commands", viewerCmd, viewerCookie, domain.String(session, "csrfToken")), 403, "forbidden")
	archive := useHTTPCommand(f, r, domain.UnknownAssetUseValues())
	archive.Type = "project.archive"
	archive.Payload = []byte(`{"archived":true}`)
	current, e := f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	archive.ExpectedRevisions = map[string]int64{f.project.ID: current.Project.Revision}
	archive.Scope = domain.Scope{}
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", archive, f.cookie, f.csrf), 200)
	assertSearchHTTP(t, request(f.api, "POST", useHTTPURL(f, a.ID)+"/commands", c, f.cookie, f.csrf), 409, "project_archived")
	_ = useHTTPRead(t, f, a.ID)
	if _, e := f.store.Pool.Exec(context.Background(), `UPDATE memberships SET disabled_at=clock_timestamp() WHERE user_id=$1 AND workspace_id=$2`, viewerID, f.actor.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	assertSearchHTTP(t, request(f.api, "GET", useHTTPURL(f, a.ID)+"?branchId="+f.project.BranchID, nil, viewerCookie, ""), 401, "unauthenticated")
}
func TestAssetUseHTTPPortableZIPRealBytes(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	a := f.upload(t, "授权说明原件.txt", "真实UTF8原件\r\n只记录来源🙂")
	r := useHTTPRead(t, f, a.ID)
	v := domain.UnknownAssetUseValues()
	v.CommercialUse = "allowed"
	v.OriginalDistribution = "forbidden"
	v.RestrictionsText = "仅限合同指定项目"
	c := useHTTPCommand(f, r, v)
	asRow(t, request(f.api, "POST", useHTTPURL(f, a.ID)+"/commands", c, f.cookie, f.csrf), 200)
	archive := request(f.api, "GET", "/api/v1/projects/"+f.project.ID+"/export?format=zip&branchId="+f.project.BranchID, nil, f.cookie, "")
	if archive.Code != 200 {
		t.Fatal(archive.Code, archive.Body.String())
	}
	zr, e := zip.NewReader(bytes.NewReader(archive.Body.Bytes()), int64(archive.Body.Len()))
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, entry := range zr.File {
		if entry.Name == "project.orafo.json" {
			file, _ := entry.Open()
			b, _ := io.ReadAll(file)
			file.Close()
			var snap domain.Snapshot
			if e = json.Unmarshal(b, &snap); e != nil || len(snap.AssetUseRecords) != 1 || snap.AssetUseRecords[0].Values.OriginalDistribution != "forbidden" {
				t.Fatal("export lost conditions", e)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("no source snapshot")
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, e := form.CreateFormFile("file", "use-record.orafo.zip")
	if e != nil {
		t.Fatal(e)
	}
	_, _ = file.Write(archive.Body.Bytes())
	_ = form.WriteField("name", "使用记录真实导入")
	_ = form.Close()
	req := httptest.NewRequest("POST", "/api/v1/projects/import", &body)
	req.AddCookie(f.cookie)
	req.Header.Set("X-CSRF-Token", f.csrf)
	req.Header.Set("Idempotency-Key", domain.ID())
	req.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, req)
	asRow(t, w, 201)
	var result data.ImportResult
	if e = json.Unmarshal(w.Body.Bytes(), &result); e != nil {
		t.Fatal(e)
	}
	fresh := f
	fresh.project = result.Project
	mapped := useHTTPRead(t, fresh, result.IDMap[a.ID])
	if !mapped.ImportedPending || mapped.Values.OriginalDistribution != "forbidden" || mapped.Values.CommercialUse != "allowed" || mapped.SourceAudit[0].SourceAssetID != a.ID {
		t.Fatal("import silently erased restriction or granted permission", mapped)
	}
	original := request(f.api, "GET", "/api/v1/assets/"+mapped.AssetID+"/file", nil, f.cookie, "")
	if original.Code != 200 {
		t.Fatal(original.Code)
	}
	sum := sha256.Sum256(original.Body.Bytes())
	if hex.EncodeToString(sum[:]) != a.SHA256 || int64(original.Body.Len()) != a.Size {
		t.Fatal("import original bytes changed")
	}
}
func TestAssetUseOpenAPIExactSchemasAndRoutes(t *testing.T) {
	doc := OpenAPI()
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	v := schemas["AssetUseValues"].(domain.Row)
	if v["additionalProperties"] != false || len(v["required"].([]string)) != 13 {
		t.Fatal("values schema weakened")
	}
	paths := doc["paths"].(domain.Row)
	base := "/projects/{projectID}/assets/{assetID}/use-record"
	for _, suffix := range []string{"", "/history", "/commands/{commandID}"} {
		route := paths[base+suffix].(domain.Row)["get"].(domain.Row)
		params := route["parameters"].([]domain.Row)
		if params[0]["name"] != "branchId" || params[0]["required"] != true {
			t.Fatal("branch missing")
		}
	}
	if _, ok := CommandPayloadSchemas()["assetUse.save"]; !ok {
		t.Fatal("save command omitted")
	}
	if schemas["Snapshot"].(domain.Row)["properties"].(domain.Row)["assetUseRecords"] == nil {
		t.Fatal("snapshot contract omitted typed records")
	}
}

func TestAssetUseHTTPReadDeadlineAndAuthenticationErrorsAreNotCacheable(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	a := f.upload(t, "bounded-read.txt", "实际原件不变")
	before := f.state(t)
	tx, e := f.store.Pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	if _, e = tx.Exec(context.Background(), `LOCK TABLE asset_use_records IN ACCESS EXCLUSIVE MODE`); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	r := httptest.NewRequest("GET", useHTTPURL(f, a.ID)+"?branchId="+f.project.BranchID, nil).WithContext(ctx)
	r.AddCookie(f.cookie)
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, r)
	assertSearchHTTP(t, w, 503, "asset_use_unavailable")
	if strings.Contains(w.Body.String(), a.SHA256) {
		t.Fatal("timed out read published record")
	}
	if e = tx.Rollback(context.Background()); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(f.state(t), before) {
		t.Fatal("read timeout changed application data")
	}
	// Authentication rejects before the normal route handler is called.
	assertSearchHTTP(t, request(f.api, "GET", "/api/v1/projects", nil, nil, ""), 401, "")
}
