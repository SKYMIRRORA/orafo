package httpapi

import (
	"orafo/internal/domain"
	"strings"
)

func registerCommunityOpenAPI(paths, schemas domain.Row) {
	any := domain.Row{"type": "object", "additionalProperties": true}
	schemas["CommunityList"] = obj(domain.Row{"items": arr(any), "nextCursor": StringSchema()}, "items", "nextCursor")
	schemas["CommunityReceipt"] = obj(domain.Row{"mutationId": UUIDSchema(), "objectId": StringSchema(), "revision": intSchema(), "stateRevision": intSchema(), "state": domain.Row{}, "projectId": UUIDSchema(), "post": any, "profile": any, "media": any}, "mutationId", "objectId", "revision")
	properties := domain.Row{"clientMutationId": UUIDSchema(), "exposureToken": UUIDSchema(), "expectedRevision": intSchema(), "expectedStateRevision": intSchema(), "assignmentRevision": intSchema(), "bookmarkStateRevision": intSchema(), "postRevision": intSchema(), "handle": StringSchema(), "displayName": StringSchema(), "bio": StringSchema(), "title": StringSchema(), "body": StringSchema(), "format": StringSchema(), "reuseMode": StringSchema(), "rootId": UUIDSchema(), "replyToId": UUIDSchema(), "name": StringSchema(), "action": StringSchema(), "reason": StringSchema(), "postId": UUIDSchema(), "commentId": UUIDSchema(), "commentPolicy": StringSchema(), "pinnedRootCommentId": StringSchema(), "personalized": boolSchema(), "targetWorkspaceId": UUIDSchema(), "operationId": UUIDSchema()}
	for _, k := range []string{"tags", "mediaIds", "folderIds", "ids", "topics", "excludedTopics"} {
		properties[k] = arr(StringSchema())
	}
	schemas["CommunityMutation"] = obj(properties, "clientMutationId")
	schemas["CommunityEvent"] = obj(domain.Row{"eventId": UUIDSchema(), "postId": UUIDSchema(), "token": UUIDSchema(), "kind": domain.Row{"type": "string", "enum": []string{"exposure", "read"}}, "visibleMillis": intSchema(), "visibleFraction": numberSchema(), "foreground": boolSchema(), "playedMillis": intSchema(), "durationMillis": intSchema(), "reachedMiddle": boolSchema()}, "eventId", "postId", "token", "kind")
	schemas["CommunityCapabilities"] = obj(domain.Row{"moderator": boolSchema()}, "moderator")
	content := func(schema domain.Row) domain.Row {
		return domain.Row{"application/json": domain.Row{"schema": schema}}
	}
	binary := domain.Row{"image/png": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}, "video/mp4": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}
	queried := map[string]bool{"/feed": true, "/posts/{id}/comments": true, "/profiles/{handle}/posts": true, "/me/profile": true, "/me/posts": true, "/me/bookmarks": true, "/me/folders": true, "/me/bookmarks/{id}/folders": true, "/me/preferences": true, "/me/feedback": true, "/me/notifications": true, "/me/sources": true, "/moderation/posts": true}
	operation := func(method, path string) domain.Row {
		o := domain.Row{"summary": "Community " + method + " " + path + "; current authorization, private no-store projection and stable operation identity", "responses": domain.Row{"200": domain.Row{"description": "Current safe result", "content": content(any)}, "default": domain.Row{"description": "Structured error", "content": content(ref("Error"))}}}
		if method != "get" {
			o["requestBody"] = domain.Row{"required": true, "content": content(ref("CommunityMutation"))}
			o["responses"].(domain.Row)["200"].(domain.Row)["content"] = content(ref("CommunityReceipt"))
			o["security"] = []domain.Row{{"sessionCookie": []string{}}}
			o["description"] = "Non-GET community routes reject API tokens. Use a browser cookie session from auth login, and do not send ORAFO_API_TOKEN on the same request."
		}
		if method == "get" && queried[path] {
			params := []domain.Row{}
			for _, k := range []string{"cursor", "tab", "format", "topic", "language", "q", "scene", "rootId", "folderId"} {
				params = append(params, domain.Row{"name": k, "in": "query", "schema": StringSchema()})
			}
			params = append(params, domain.Row{"name": "limit", "in": "query", "schema": intSchema()})
			o["parameters"] = params
		}
		return o
	}
	routes := []struct{ path, methods string }{{"/feed", "get"}, {"/posts/{id}", "get patch"}, {"/profiles/{handle}", "get"}, {"/profiles/{handle}/posts", "get"}, {"/posts/{id}/comments", "get post"}, {"/posts/{id}/media/{mediaId}", "get"}, {"/me/capabilities", "get"}, {"/me/media/{id}", "get"}, {"/me/profile", "get put"}, {"/me/posts", "get"}, {"/me/posts/{id}", "get"}, {"/posts", "post"}, {"/posts/{id}/submit", "post"}, {"/posts/{id}/withdraw", "post"}, {"/posts/{id}/comment-settings", "patch"}, {"/posts/{id}/like", "put delete"}, {"/posts/{id}/bookmark", "put delete"}, {"/comments/{id}", "patch delete"}, {"/me/bookmarks", "get"}, {"/me/folders", "get post"}, {"/me/folders/{id}", "patch delete"}, {"/me/bookmarks/{id}/folders", "get put"}, {"/profiles/{id}/follow", "put delete"}, {"/profiles/{id}/block", "put delete"}, {"/me/preferences", "get patch"}, {"/me/preferences/reset", "post"}, {"/me/feedback", "get"}, {"/me/feedback/posts/{id}", "put delete"}, {"/me/notifications", "get"}, {"/me/notifications/read", "post"}, {"/reports", "post"}, {"/me/mutations/{id}", "get"}, {"/events", "post"}, {"/posts/{id}/start-project", "post"}, {"/me/sources", "get"}, {"/media", "post"}, {"/moderation/posts", "get"}, {"/moderation/posts/{id}/decision", "post"}}
	for _, route := range routes {
		item := domain.Row{}
		params := []domain.Row{}
		for _, name := range []string{"id", "handle", "mediaId"} {
			if strings.Contains(route.path, "{"+name+"}") {
				schema := UUIDSchema()
				if name == "handle" {
					schema = StringSchema()
				}
				params = append(params, domain.Row{"name": name, "in": "path", "required": true, "schema": schema})
			}
		}
		if len(params) > 0 {
			item["parameters"] = params
		}
		for _, method := range strings.Fields(route.methods) {
			item[method] = operation(method, route.path)
		}
		paths["/community"+route.path] = item
	}
	media := paths["/community/media"].(domain.Row)["post"].(domain.Row)
	media["requestBody"] = domain.Row{"required": true, "content": domain.Row{"multipart/form-data": domain.Row{"schema": obj(domain.Row{"clientMutationId": UUIDSchema(), "assetId": UUIDSchema(), "file": domain.Row{"type": "string", "format": "binary"}}, "clientMutationId")}}}
	paths["/community/events"].(domain.Row)["post"].(domain.Row)["requestBody"] = domain.Row{"required": true, "content": content(obj(domain.Row{"events": domain.Row{"type": "array", "maxItems": 50, "items": ref("CommunityEvent")}}, "events"))}
	paths["/community/events"].(domain.Row)["post"].(domain.Row)["responses"].(domain.Row)["200"].(domain.Row)["content"] = content(obj(domain.Row{"accepted": intSchema()}, "accepted"))
	for _, path := range []string{"/community/posts/{id}/media/{mediaId}", "/community/me/media/{id}"} {
		paths[path].(domain.Row)["get"].(domain.Row)["responses"].(domain.Row)["200"].(domain.Row)["content"] = binary
	}
	paths["/community/me/capabilities"].(domain.Row)["get"].(domain.Row)["responses"].(domain.Row)["200"].(domain.Row)["content"] = content(ref("CommunityCapabilities"))
	for _, path := range []string{"/community/feed", "/community/posts/{id}", "/community/posts/{id}/comments", "/community/posts/{id}/media/{mediaId}", "/community/profiles/{handle}", "/community/profiles/{handle}/posts"} {
		paths[path].(domain.Row)["get"].(domain.Row)["security"] = []domain.Row{{}, {"sessionCookie": []string{}}, {"bearerAuth": []string{}}}
	}
}
