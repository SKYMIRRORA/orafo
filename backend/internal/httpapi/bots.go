package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) registerBots(r chi.Router) {
	r.Get("/bots", s.listBots)
	r.Post("/bots", s.createBot)
	r.Get("/bots/{id}", s.getBot)
	r.Patch("/bots/{id}", s.patchBot)
}

func (s *Server) listBots(w http.ResponseWriter, r *http.Request) {
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	out, e := s.Store.ListBots(r.Context(), ss.Principal)
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, http.StatusOK, out)
}

func (s *Server) getBot(w http.ResponseWriter, r *http.Request) {
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	out, e := s.Store.GetBot(r.Context(), ss.Principal, chi.URLParam(r, "id"))
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, http.StatusOK, out)
}

func (s *Server) createBot(w http.ResponseWriter, r *http.Request) {
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	var in data.CreateBotInput
	if !knowledgeDecode(w, r, &in, "name") {
		return
	}
	out, e := s.Store.CreateBot(r.Context(), ss.Principal, in)
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, http.StatusCreated, out)
}

func (s *Server) patchBot(w http.ResponseWriter, r *http.Request) {
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	var in data.PatchBotInput
	if !knowledgeDecode(w, r, &in) {
		return
	}
	out, e := s.Store.UpdateBot(r.Context(), ss.Principal, chi.URLParam(r, "id"), in)
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, http.StatusOK, out)
}

func registerBotsOpenAPI(paths, schemas domain.Row) {
	stamp := domain.Row{"type": "string", "format": "date-time", "maxLength": 40}
	schemas["Bot"] = obj(domain.Row{
		"id":           UUIDSchema(),
		"name":         domain.Row{"type": "string", "minLength": 1, "maxLength": 40},
		"summary":      domain.Row{"type": "string", "maxLength": 500},
		"instructions": domain.Row{"type": "string", "maxLength": 2000},
		"createdAt":    stamp,
	}, "id", "name", "createdAt")
	schemas["BotList"] = obj(domain.Row{
		"items": domain.Row{"type": "array", "items": ref("Bot"), "maxItems": 200},
	}, "items")
	schemas["CreateBot"] = obj(domain.Row{
		"name":            domain.Row{"type": "string", "minLength": 1, "maxLength": 40},
		"summary":         domain.Row{"type": "string", "maxLength": 500},
		"instructions":    domain.Row{"type": "string", "maxLength": 2000},
		"clientRequestId": UUIDSchema(),
	}, "name")
	schemas["PatchBot"] = obj(domain.Row{
		"name":         domain.Row{"type": "string", "minLength": 1, "maxLength": 40},
		"summary":      domain.Row{"type": "string", "maxLength": 500},
		"instructions": domain.Row{"type": "string", "maxLength": 2000},
	})
	content := func(name string) domain.Row {
		return domain.Row{"application/json": domain.Row{"schema": ref(name)}}
	}
	paths["/bots"] = domain.Row{
		"get": domain.Row{
			"summary":     "List current user's creator-private bots in this workspace; empty items is still 200",
			"description": "Session required. Returns only bots owned by the current user. local-assistant is out-of-band and never appears. No cross-user ACL in v1. Empty registry returns items:[].",
			"security":    []domain.Row{{"sessionCookie": []string{}}},
			"responses": domain.Row{
				"200":     domain.Row{"description": "Owner-private bot list; items may be empty", "headers": domain.Row{"Cache-Control": domain.Row{"schema": domain.Row{"type": "string", "const": "private, no-store"}}}, "content": content("BotList")},
				"401":     domain.Row{"description": "Current browser session required", "content": content("Error")},
				"default": domain.Row{"description": "Structured error", "content": content("Error")},
			},
		},
		"post": domain.Row{
			"summary":     "Create a creator-private bot; server mints UUID; optional clientRequestId is idempotent per owner",
			"description": "Session + CSRF required. Name required; summary and instructions optional. No slug/avatar/model/visibility in v1. Absent clientRequestId always creates a new row. Matching clientRequestId replays the original bot. Create is immediately visible on GET /bots for the same owner.",
			"security":    []domain.Row{{"sessionCookie": []string{}}},
			"requestBody": domain.Row{"required": true, "content": content("CreateBot")},
			"responses": domain.Row{
				"201":     domain.Row{"description": "Created or idempotent replay of original bot", "headers": domain.Row{"Cache-Control": domain.Row{"schema": domain.Row{"type": "string", "const": "private, no-store"}}}, "content": content("Bot")},
				"400":     domain.Row{"description": "Invalid body", "content": content("Error")},
				"401":     domain.Row{"description": "Current browser session required", "content": content("Error")},
				"403":     domain.Row{"description": "Reserved for future capability gates or read-only token; CSRF/membership denial", "content": content("Error")},
				"409":     domain.Row{"description": "clientRequestId reused with a different body", "content": content("Error")},
				"default": domain.Row{"description": "Structured error", "content": content("Error")},
			},
		},
	}
	paths["/bots/{id}"] = domain.Row{
		"get": domain.Row{
			"summary":     "Read one creator-private bot by id for preview",
			"description": "Session required. Returns the bot only when owned by the current user in this workspace. Missing, invalid, or not-owned id collapses to 404 (same creator-private visibility as list). local-assistant is out-of-band and never returned here.",
			"security":    []domain.Row{{"sessionCookie": []string{}}},
			"parameters": []domain.Row{
				{"in": "path", "name": "id", "required": true, "schema": UUIDSchema()},
			},
			"responses": domain.Row{
				"200":     domain.Row{"description": "Owner-private bot", "headers": domain.Row{"Cache-Control": domain.Row{"schema": domain.Row{"type": "string", "const": "private, no-store"}}}, "content": content("Bot")},
				"401":     domain.Row{"description": "Current browser session required", "content": content("Error")},
				"403":     domain.Row{"description": "Membership denial or read-only capability gate; not used for not-owned bot (that is 404)", "content": content("Error")},
				"404":     domain.Row{"description": "Bot missing, invalid id, or not owned by current user", "content": content("Error")},
				"default": domain.Row{"description": "Structured error", "content": content("Error")},
			},
		},
		"patch": domain.Row{
			"summary":     "Partial update of open bot fields (name/summary/instructions) for the owner",
			"description": "Session + CSRF required. Creator-private ownership matches GET. At least one of name, summary, instructions required. Omitted fields unchanged; present empty summary/instructions clear those columns. No invent fields (no slug/avatar/model/visibility/messaging/goals). Missing/unowned/invalid id → 404.",
			"security":    []domain.Row{{"sessionCookie": []string{}}},
			"parameters": []domain.Row{
				{"in": "path", "name": "id", "required": true, "schema": UUIDSchema()},
			},
			"requestBody": domain.Row{"required": true, "content": content("PatchBot")},
			"responses": domain.Row{
				"200":     domain.Row{"description": "Updated owner-private bot", "headers": domain.Row{"Cache-Control": domain.Row{"schema": domain.Row{"type": "string", "const": "private, no-store"}}}, "content": content("Bot")},
				"400":     domain.Row{"description": "Invalid body or empty patch", "content": content("Error")},
				"401":     domain.Row{"description": "Current browser session required", "content": content("Error")},
				"403":     domain.Row{"description": "Membership denial, CSRF denial, or read-only token; not used for not-owned bot (that is 404)", "content": content("Error")},
				"404":     domain.Row{"description": "Bot missing, invalid id, or not owned by current user", "content": content("Error")},
				"default": domain.Row{"description": "Structured error", "content": content("Error")},
			},
		},
	}
}
