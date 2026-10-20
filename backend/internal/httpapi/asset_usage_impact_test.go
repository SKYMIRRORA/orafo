package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func impactURL(id string) string { return "/api/v1/assets/" + id + "/usage-impact?scope=workspace" }

func TestAssetUsageImpactHTTPTwoIndependentOriginalsAndReadonlyViewer(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	other := f
	created := request(f.api, "POST", "/api/v1/projects", domain.Row{"name": "独立项目第二份原件", "kind": "blank"}, f.cookie, f.csrf)
	asRow(t, created, 201)
	if err := json.Unmarshal(created.Body.Bytes(), &other.project); err != nil {
		t.Fatal(err)
	}
	first := f.upload(t, "同名原件.txt", "真实独立字节\n不能继承另项目替换授权")
	second := other.upload(t, "另一项目.txt", "真实独立字节\n不能继承另项目替换授权")
	different := other.upload(t, "同名原件.txt", "不同字节")
	if first.ID == second.ID || first.SHA256 != second.SHA256 {
		t.Fatal("fixture lost independent original identity")
	}
	before, otherBefore := f.state(t), other.state(t)
	w := request(f.api, "GET", impactURL(first.ID), nil, f.cookie, "")
	assertSearchHTTP(t, w, 200, "")
	var result domain.AssetUsageImpactResult
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, item := range result.Items {
		if item.Asset.ID == different.ID {
			t.Fatal("same name was mistaken for byte identity")
		}
		if item.Kind == "asset" {
			seen[item.Asset.ID] = item.Asset.Identity
		}
	}
	if seen[first.ID] != "exact" || seen[second.ID] != "same_bytes" || result.Counts.Assets != 2 || result.Counts.Projects != 2 || result.Counts.Locations != 0 || result.Counts.Dependencies != 0 {
		t.Fatalf("independent originals were merged or inventory counted as usage: %+v", result)
	}
	if len(result.Coverage.NotScanned) == 0 {
		t.Fatal("current read falsely claims all historical reference types")
	}
	if bytes.Contains(w.Body.Bytes(), []byte("storageKey")) || bytes.Contains(w.Body.Bytes(), []byte("storage_key")) {
		t.Fatal("private storage locator leaked")
	}
	if !bytes.Equal(before, f.state(t)) || !bytes.Equal(otherBefore, other.state(t)) {
		t.Fatal("GET changed either project or dispatched work")
	}
	invitation := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invitation["token"], "name": "使用清单只读用户", "password": "impact-viewer-password-1234"}, nil, "")
	viewer := asRow(t, joined, 201)
	cookie := joined.Result().Cookies()[0]
	before, otherBefore = f.state(t), other.state(t)
	assertSearchHTTP(t, request(f.api, "GET", impactURL(first.ID), nil, cookie, ""), 200, "")
	if !bytes.Equal(before, f.state(t)) || !bytes.Equal(otherBefore, other.state(t)) {
		t.Fatal("viewer read changed domain state")
	}
	if _, err := f.store.Pool.Exec(context.Background(), `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, domain.String(domain.DecodeRow(viewer["user"]), "id")); err != nil {
		t.Fatal(err)
	}
	denied := request(f.api, "GET", impactURL(first.ID), nil, cookie, "")
	assertSearchHTTP(t, denied, 401, "unauthenticated")
	for _, private := range []string{first.Name, first.SHA256, second.ID, other.project.Name} {
		if strings.Contains(denied.Body.String(), private) {
			t.Fatal("revoked read leaked content", private)
		}
	}
}

func TestAssetUsageImpactHTTPStrictInputsAndStalePage(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	first := f.upload(t, "first.txt", "shared bytes")
	_ = f.upload(t, "second.txt", "shared bytes")
	base := strings.Split(impactURL(first.ID), "?")[0]
	for _, query := range []string{"", "scope=project", "scope=workspace&scope=workspace", "scope=workspace&sha=probe", "scope=workspace&unknown=x", "scope=workspace&limit=0", "scope=workspace&limit=101", "scope=workspace&limit=", "scope=workspace&limit=1.5", "scope=workspace&limit=1&limit=2", "scope=workspace&cursor=%GG", "scope=workspace&cursor=not-a-cursor", "scope=workspace&cursor=" + strings.Repeat("a", 8193)} {
		assertSearchHTTP(t, request(f.api, "GET", base+"?"+query, nil, f.cookie, ""), 400, "invalid_argument")
	}
	assertSearchHTTP(t, request(f.api, "GET", impactURL("not-uuid"), nil, f.cookie, ""), 400, "invalid_argument")
	assertSearchHTTP(t, request(f.api, "GET", impactURL(domain.ID()), nil, f.cookie, ""), 404, "not_found")
	assertSearchHTTP(t, request(f.api, "GET", impactURL(first.ID), nil, nil, ""), 401, "unauthenticated")
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		if w := request(f.api, method, base, domain.Row{}, f.cookie, f.csrf); w.Code != 405 {
			t.Fatalf("read-only route accepted %s: %d", method, w.Code)
		}
	}
	w := request(f.api, "GET", impactURL(first.ID)+"&limit=1", nil, f.cookie, "")
	assertSearchHTTP(t, w, 200, "")
	var page domain.AssetUsageImpactResult
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.NextCursor == "" {
		t.Fatal("no continuation for independent assets", err)
	}
	if _, err := f.store.Pool.Exec(context.Background(), `UPDATE projects SET name='使用清单修订变化',revision=revision+1 WHERE id=$1`, f.project.ID); err != nil {
		t.Fatal(err)
	}
	before := f.state(t)
	assertSearchHTTP(t, request(f.api, "GET", impactURL(first.ID)+"&limit=1&cursor="+url.QueryEscape(page.NextCursor), nil, f.cookie, ""), 409, "usage_impact_stale")
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("stale page caused a mutation")
	}
}

func TestAssetUsageImpactOpenAPIPreciseReadOnlyContract(t *testing.T) {
	doc := OpenAPI()
	item := doc["paths"].(domain.Row)["/assets/{assetID}/usage-impact"].(domain.Row)
	if item["post"] != nil || item["put"] != nil || item["delete"] != nil {
		t.Fatal("usage projection advertises writes")
	}
	get := item["get"].(domain.Row)
	parameters := append(append([]domain.Row{}, item["parameters"].([]domain.Row)...), get["parameters"].([]domain.Row)...)
	for name, where := range map[string]string{"assetID": "path", "scope": "query"} {
		count := 0
		for _, p := range parameters {
			if p["name"] == name && p["in"] == where && p["required"] == true {
				count++
			}
		}
		if count != 1 {
			t.Fatal("ambiguous required parameter", name, count)
		}
	}
	responses := get["responses"].(domain.Row)
	for _, status := range []string{"200", "400", "401", "403", "404", "409", "503"} {
		if responses[status] == nil {
			t.Fatal("missing status", status)
		}
	}
	schema := doc["components"].(domain.Row)["schemas"].(domain.Row)["AssetUsageImpactResult"].(domain.Row)
	if schema["additionalProperties"] != false {
		t.Fatal("unstructured response contract")
	}
	props := schema["properties"].(domain.Row)
	for _, field := range []string{"anchor", "items", "counts", "coverage", "limits", "digest", "nextCursor", "projectionVersion"} {
		if props[field] == nil {
			t.Fatal("undocumented result field", field)
		}
	}
	row := props["items"].(domain.Row)["items"].(domain.Row)["properties"].(domain.Row)
	for _, field := range []string{"asset", "project", "branch", "entity", "take", "resourceId", "revision", "category", "versionPolicy", "clip", "sourceRange"} {
		if row[field] == nil {
			t.Fatal("missing actual identity", field)
		}
	}
	clip := row["clip"].(domain.Row)["anyOf"].([]domain.Row)[0]["properties"].(domain.Row)
	for _, field := range []string{"sourceOutNumerator", "sourceOutDenominator"} {
		if clip[field].(domain.Row)["type"] != "string" {
			t.Fatal("exact rational endpoint must not be rounded to a JSON number", field)
		}
	}
}

func TestAssetUsageImpactHTTPDeadlineReturnsUnavailableWithoutPartialContent(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	a := f.upload(t, "不得随超时泄漏的来源.txt", "bounded usage projection")
	before := f.state(t)
	tx, err := f.store.Pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(context.Background(), `LOCK TABLE clips IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	// Authentication and inventory reads succeed; the relation read then reaches
	// its real five-second database cancellation budget while this lock is held.
	w := request(f.api, "GET", impactURL(a.ID), nil, f.cookie, "")
	assertSearchHTTP(t, w, 503, "usage_impact_unavailable")
	if strings.Contains(w.Body.String(), a.Name) || strings.Contains(w.Body.String(), a.SHA256) || strings.Contains(w.Body.String(), "items") {
		t.Fatal("unfinished permission-bounded projection leaked partial data")
	}
	if err = tx.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("deadline failure changed state or dispatched work")
	}
}
