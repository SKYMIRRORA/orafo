package httpapi

import (
	"net/http"
	"testing"

	"orafo/internal/domain"
)

func TestAdminTaskOpenAPI(t *testing.T) {
	spec := OpenAPI()
	paths := domain.DecodeRow(spec["paths"])
	schemas := domain.DecodeRow(domain.DecodeRow(spec["components"])["schemas"])
	for _, path := range []string{"/council/admin-tasks", "/council/admin-tasks/{id}", "/council/admin-tasks/{id}/continue", "/council/admin-tasks/{id}/transition"} {
		if paths[path] == nil {
			t.Fatal(path)
		}
	}
	for _, name := range []string{"AdminTask", "AdminTaskCreateInput", "AdminTaskContinueInput", "AdminTaskTransitionInput", "AdminTaskList", "AdminTaskEvent", "AdminBrief"} {
		if domain.DecodeRow(schemas[name])["additionalProperties"] != false {
			t.Fatal(name)
		}
	}
	post := domain.DecodeRow(domain.DecodeRow(paths["/council/admin-tasks"])["post"])
	if domain.DecodeRow(post["responses"])["201"] == nil {
		t.Fatal("create must publish 201")
	}
	listGet := domain.DecodeRow(domain.DecodeRow(paths["/council/admin-tasks"])["get"])
	if listGet["parameters"] == nil {
		t.Fatal("list must require projectId query")
	}
}

func TestAdminTaskHTTPAuthCSRFCreateContinue(t *testing.T) {
	api, store := testAPI(t)
	ss, e := store.Setup(t.Context(), "admin-task-http-owner", "admin-task-http-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	project, e := store.CreateProject(t.Context(), ss.Principal, "创作管理员验收", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "GET", "/api/v1/council/admin-tasks?projectId="+project.ID, nil, nil, ""), 401)
	asRow(t, request(api, "GET", "/api/v1/council/admin-tasks?projectId="+project.ID, nil, cookie, ""), 403)
	api.developerUserIDs = map[string]bool{ss.Principal.UserID: true}
	listed := asRow(t, request(api, "GET", "/api/v1/council/admin-tasks?projectId="+project.ID, nil, cookie, ""), 200)
	if listed["tasks"] == nil {
		t.Fatal(listed)
	}
	body := domain.Row{"id": domain.ID(), "goal": "把海报导出修好并验收", "projectId": project.ID}
	asRow(t, request(api, "POST", "/api/v1/council/admin-tasks", body, cookie, ""), 403)
	created := asRow(t, request(api, "POST", "/api/v1/council/admin-tasks", body, cookie, ss.CSRFToken), 201)
	if created["id"] != body["id"] || created["status"] != "running" {
		t.Fatal(created)
	}
	asRow(t, request(api, "GET", "/api/v1/council/admin-tasks/"+domain.String(body, "id"), nil, cookie, ""), 200)
	transition := domain.Row{
		"status":          "needs_you",
		"summary":         "发布还是先存草稿？",
		"decisionOptions": []string{"先发布", "只存草稿"},
	}
	needs := asRow(t, request(api, "POST", "/api/v1/council/admin-tasks/"+domain.String(body, "id")+"/transition", transition, cookie, ss.CSRFToken), 200)
	if needs["status"] != "needs_you" {
		t.Fatal(needs)
	}
	continued := asRow(t, request(api, "POST", "/api/v1/council/admin-tasks/"+domain.String(body, "id")+"/continue", domain.Row{"option": "只存草稿"}, cookie, ss.CSRFToken), 200)
	if continued["status"] != "running" || continued["selectedOption"] != "只存草稿" {
		t.Fatal(continued)
	}
}
