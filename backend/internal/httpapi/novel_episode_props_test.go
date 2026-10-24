package httpapi

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestNovelEpisodePropsOpenAPIBranchAndOriginalCommandRecovery(t *testing.T) {
	document := OpenAPI()
	paths := document["paths"].(domain.Row)
	operation := paths["/projects/{projectID}/novel-episode-props"].(domain.Row)["get"].(domain.Row)
	params := operation["parameters"].([]domain.Row)
	if len(params) < 1 || params[0]["name"] != "branchId" || params[0]["required"] != true {
		t.Fatal("original child branch must be explicit", params)
	}
	schemas := document["components"].(domain.Row)["schemas"].(domain.Row)
	for _, name := range []string{"NovelEpisodePropsV1", "PropAssetOriginV1"} {
		if schemas[name] == nil {
			t.Fatal("missing discoverable original-source contract", name)
		}
	}
	props := schemas["Snapshot"].(domain.Row)["properties"].(domain.Row)
	if props["novelEpisodeLinks"] == nil || props["propAssetReferences"] == nil {
		t.Fatal("current original-source projection missing from ordinary project reads")
	}
	wanted := map[string][]string{
		"novel.episode.link":       {"id", "parentProjectId", "parentBranchId", "parentScriptId", "handoffNoteId"},
		"novel.episode.prop.reuse": {"id", "entityId", "linkId", "sourceEntityId", "sourceTakeId", "assetId", "sha256"},
	}
	for kind, fields := range wanted {
		payload := CommandPayloadSchemas()[kind]
		if payload["additionalProperties"] != false || !reflect.DeepEqual(payload["required"], fields) {
			t.Fatal("original identity contract weakened", kind, payload)
		}
	}
	encoded, err := json.Marshal(schemas["PropAssetOriginV1"])
	if err != nil || strings.Contains(string(encoded), "storageKey") || strings.Contains(string(encoded), "storage_key") {
		t.Fatal("private physical storage identity leaked through origin contract", err)
	}
}

func TestNovelEpisodePropsHTTPReadonlyScopeAndNoImplicitLinks(t *testing.T) {
	api, store := testAPI(t)
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "原著分集来源核对", "password": "local-episode-prop-test-only"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	project := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "普通未关联项目", "kind": "narrative", "description": "来源工程和相同标题不授予道具权限"}, cookie, csrf), 201)
	projectID, branchID := domain.String(project, "id"), domain.String(project, "branchId")
	path := "/api/v1/projects/" + projectID + "/novel-episode-props?branchId=" + branchID
	state := func() string {
		var value string
		if err := store.Pool.QueryRow(context.Background(), `SELECT jsonb_build_array((SELECT count(*) FROM commands),(SELECT count(*) FROM novel_episode_links),(SELECT count(*) FROM project_asset_references),(SELECT count(*) FROM takes),(SELECT count(*) FROM assets))::text`).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	before := state()
	t.Run("no link discovery or mutation on ordinary read", func(t *testing.T) {
		w := request(api, "GET", path, nil, cookie, "")
		body := asRow(t, w, 200)
		if w.Header().Get("Cache-Control") != "no-store" || !reflect.DeepEqual(body["links"], []any{}) || !reflect.DeepEqual(body["props"], []any{}) {
			t.Fatal("unlinked project gained implicit authority", w.Header(), body)
		}
	})
	t.Run("strict explicit scope", func(t *testing.T) {
		for _, query := range []string{"", "?branchId=bad", "?branchId=" + branchID + "&branchId=" + branchID, "?branchId=" + branchID + "&parentProjectId=" + domain.ID(), "?branchId=" + branchID + "%ZZ"} {
			asRow(t, request(api, "GET", "/api/v1/projects/"+projectID+"/novel-episode-props"+query, nil, cookie, ""), 400)
		}
		asRow(t, request(api, "GET", path, nil, nil, ""), 401)
		asRow(t, request(api, "GET", "/api/v1/projects/"+domain.ID()+"/novel-episode-props?branchId="+branchID, nil, cookie, ""), 404)
	})
	t.Run("viewer reads but cannot establish authority", func(t *testing.T) {
		user := domain.String(domain.DecodeRow(session["user"]), "id")
		workspace := domain.String(domain.DecodeRow(session["workspace"]), "id")
		if _, err := store.Pool.Exec(context.Background(), `UPDATE memberships SET role='viewer' WHERE user_id=$1 AND workspace_id=$2`, user, workspace); err != nil {
			t.Fatal(err)
		}
		asRow(t, request(api, "GET", path, nil, cookie, ""), 200)
		id := domain.ID()
		input := domain.NovelEpisodeLinkInput{ID: domain.ID(), ParentProjectID: domain.ID(), ParentBranchID: domain.ID(), ParentScriptID: domain.ID(), HandoffNoteID: domain.ID()}
		payload, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		asRow(t, request(api, "POST", "/api/v1/projects/"+projectID+"/commands", domain.Command{SchemaVersion: 1, CommandID: id, CorrelationID: id, Type: domain.NovelEpisodeLinkCommand, WorkspaceID: workspace, ProjectID: projectID, BranchID: branchID, Actor: domain.Actor{Kind: "user", ID: user}, Scope: domain.Scope{EntityIDs: []string{input.HandoffNoteID}}, ExpectedRevisions: map[string]int64{input.HandoffNoteID: 1, input.ID: 0}, Payload: payload}, cookie, csrf), 403)
	})
	if after := state(); after != before {
		t.Fatal("read-only scope checks dispatched commands or created source facts", before, after)
	}
}
