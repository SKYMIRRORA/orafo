package httpapi

import (
	"context"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"testing"
)

func TestPublicRuntimeMountPreservesIdentityAndUsesChildPaths(t *testing.T) {
	api, store := testAPI(t)
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "Runtime mount", "password": "local-runtime-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie, csrf := setup.Result().Cookies()[0], domain.String(session, "csrfToken")
	project := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "Runtime routing", "kind": "blank"}, cookie, csrf), 201)
	runtime := harness.NewService(store.Pool, nil, &gateway.Gateway{})
	runtime.SetAuthorize(func(r *http.Request) (string, string, error) {
		p, ok := Principal(r)
		if !ok {
			return "", "", domain.E("unauthorized", "session lost")
		}
		return p.WorkspaceID, p.UserID, nil
	})
	runtime.SetProjectAccess(func(ctx context.Context, workspace, actor, project string) error {
		return store.CheckProject(ctx, data.Principal{WorkspaceID: workspace, UserID: actor}, project)
	})
	api.Runtime = runtime.Handler()
	asRow(t, request(api, "GET", "/api/v1/runtime/capabilities", nil, nil, ""), 401)
	capability := asRow(t, request(api, "GET", "/api/v1/runtime/capabilities", nil, cookie, ""), 200)
	if capability["executionEngine"] != "temporal" {
		t.Fatal(capability)
	}
	input := domain.Row{"projectId": project["id"], "goal": "路由验证", "prompt": domain.Row{"id": "preview", "version": 1, "sections": []any{domain.Row{"id": "s", "role": "user", "content": "A real prompt"}}}}
	preview := asRow(t, request(api, "POST", "/api/v1/runtime/prompts/preview", input, cookie, csrf), 200)
	if domain.Number(preview, "providerCalls") != 0 || preview["render"] == nil {
		t.Fatal(preview)
	}
	asRow(t, request(api, "GET", "/api/v1/runtime/prompts?projectId="+domain.String(project, "id"), nil, cookie, ""), 200)
	input["projectId"] = domain.ID()
	denied := request(api, "POST", "/api/v1/runtime/prompts/preview", input, cookie, csrf)
	if denied.Code == 200 {
		t.Fatal("child route lost project authorization")
	}
}
