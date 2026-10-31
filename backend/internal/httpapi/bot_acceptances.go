package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) registerBotAcceptances(r chi.Router) {
	r.Get("/bot-acceptances", s.listBotAcceptances)
	r.Get("/bot-acceptances/{id}", s.getBotAcceptance)
	r.Post("/bot-acceptances/{id}/accept", s.acceptBotAcceptance)
	r.Post("/bot-acceptances/{id}/reject", s.rejectBotAcceptance)
}

func (s *Server) listBotAcceptances(w http.ResponseWriter, r *http.Request) {
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "pending"
	}
	out, e := s.Store.ListBotAcceptances(r.Context(), ss.Principal, status)
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, http.StatusOK, out)
}

func (s *Server) getBotAcceptance(w http.ResponseWriter, r *http.Request) {
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	out, e := s.Store.GetBotAcceptance(r.Context(), ss.Principal, chi.URLParam(r, "id"))
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, http.StatusOK, out)
}

func (s *Server) acceptBotAcceptance(w http.ResponseWriter, r *http.Request) {
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	out, e := s.Store.AcceptBotAcceptance(r.Context(), ss.Principal, chi.URLParam(r, "id"))
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, http.StatusOK, out)
}

func (s *Server) rejectBotAcceptance(w http.ResponseWriter, r *http.Request) {
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	var in data.RejectBotAcceptanceInput
	// Body optional; nil/empty body means reject without reason.
	if r.Body != nil && r.ContentLength > 0 {
		if !knowledgeDecode(w, r, &in) {
			return
		}
	}
	out, e := s.Store.RejectBotAcceptance(r.Context(), ss.Principal, chi.URLParam(r, "id"), in)
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, http.StatusOK, out)
}

func registerBotAcceptancesOpenAPI(paths, schemas domain.Row) {
	stamp := domain.Row{"type": "string", "format": "date-time", "maxLength": 40}
	statusSchema := domain.Row{"type": "string", "enum": []string{"pending", "accepted", "rejected"}}
	schemas["BotAcceptance"] = obj(domain.Row{
		"id":        UUIDSchema(),
		"botId":     UUIDSchema(),
		"taskId":    UUIDSchema(),
		"title":     domain.Row{"type": "string", "minLength": 1, "maxLength": 200},
		"summary":   domain.Row{"type": "string", "maxLength": 2000},
		"createdAt": stamp,
		"status":    statusSchema,
		"reason":    domain.Row{"type": "string", "maxLength": 2000},
	}, "id", "botId", "title", "createdAt", "status")
	schemas["BotAcceptanceList"] = obj(domain.Row{
		"items": domain.Row{"type": "array", "items": ref("BotAcceptance"), "maxItems": 200},
	}, "items")
	schemas["RejectBotAcceptance"] = obj(domain.Row{
		"reason": domain.Row{"type": "string", "maxLength": 2000},
	})
	content := func(name string) domain.Row {
		return domain.Row{"application/json": domain.Row{"schema": ref(name)}}
	}
	paths["/bot-acceptances"] = domain.Row{
		"get": domain.Row{
			"summary":     "List creator-private bot acceptances filtered by status (default pending); empty items is still 200",
			"description": "Session required. Returns only acceptances owned by the current user. Empty queue returns items:[]. Default status=pending. Not Decision/G-04; no bot↔bot messaging. No invent create product here.",
			"security":    []domain.Row{{"sessionCookie": []string{}}},
			"parameters": []domain.Row{
				{"in": "query", "name": "status", "required": false, "schema": statusSchema, "description": "Filter status; defaults to pending"},
			},
			"responses": domain.Row{
				"200":     domain.Row{"description": "Owner-private acceptance list; items may be empty", "headers": domain.Row{"Cache-Control": domain.Row{"schema": domain.Row{"type": "string", "const": "private, no-store"}}}, "content": content("BotAcceptanceList")},
				"400":     domain.Row{"description": "Invalid status", "content": content("Error")},
				"401":     domain.Row{"description": "Current browser session required", "content": content("Error")},
				"403":     domain.Row{"description": "Membership denial; not used for empty queue (that is 200 items:[])", "content": content("Error")},
				"default": domain.Row{"description": "Structured error", "content": content("Error")},
			},
		},
	}
	paths["/bot-acceptances/{id}"] = domain.Row{
		"get": domain.Row{
			"summary":     "Read one creator-private bot acceptance by id (detail + outcome re-read)",
			"description": "Session required. Missing/unowned/invalid id → 404. Used for supervise detail and lost-response original-operation READ recovery. Opening detail never implies accept/reject.",
			"security":    []domain.Row{{"sessionCookie": []string{}}},
			"parameters": []domain.Row{
				{"in": "path", "name": "id", "required": true, "schema": UUIDSchema()},
			},
			"responses": domain.Row{
				"200":     domain.Row{"description": "Owner-private acceptance", "headers": domain.Row{"Cache-Control": domain.Row{"schema": domain.Row{"type": "string", "const": "private, no-store"}}}, "content": content("BotAcceptance")},
				"401":     domain.Row{"description": "Current browser session required", "content": content("Error")},
				"403":     domain.Row{"description": "Membership denial; not used for not-owned (that is 404)", "content": content("Error")},
				"404":     domain.Row{"description": "Acceptance missing, invalid id, or not owned", "content": content("Error")},
				"default": domain.Row{"description": "Structured error", "content": content("Error")},
			},
		},
	}
	paths["/bot-acceptances/{id}/accept"] = domain.Row{
		"post": domain.Row{
			"summary":     "Accept a pending bot acceptance (idempotent if already accepted)",
			"description": "Session + CSRF required. Creator-private. pending→accepted; already accepted replays same row; already rejected → 409. Not Decision/G-04.",
			"security":    []domain.Row{{"sessionCookie": []string{}}},
			"parameters": []domain.Row{
				{"in": "path", "name": "id", "required": true, "schema": UUIDSchema()},
			},
			"responses": domain.Row{
				"200":     domain.Row{"description": "Accepted or idempotent replay", "headers": domain.Row{"Cache-Control": domain.Row{"schema": domain.Row{"type": "string", "const": "private, no-store"}}}, "content": content("BotAcceptance")},
				"401":     domain.Row{"description": "Current browser session required", "content": content("Error")},
				"403":     domain.Row{"description": "Membership/CSRF/read-only denial; not used for not-owned (404)", "content": content("Error")},
				"404":     domain.Row{"description": "Acceptance missing, invalid id, or not owned", "content": content("Error")},
				"409":     domain.Row{"description": "Already decided with a different outcome", "content": content("Error")},
				"default": domain.Row{"description": "Structured error", "content": content("Error")},
			},
		},
	}
	paths["/bot-acceptances/{id}/reject"] = domain.Row{
		"post": domain.Row{
			"summary":     "Reject a pending bot acceptance; optional reason body (idempotent if already rejected)",
			"description": "Session + CSRF required. Creator-private. Body optional {reason}. pending→rejected; already rejected replays; already accepted → 409.",
			"security":    []domain.Row{{"sessionCookie": []string{}}},
			"parameters": []domain.Row{
				{"in": "path", "name": "id", "required": true, "schema": UUIDSchema()},
			},
			"requestBody": domain.Row{"required": false, "content": content("RejectBotAcceptance")},
			"responses": domain.Row{
				"200":     domain.Row{"description": "Rejected or idempotent replay", "headers": domain.Row{"Cache-Control": domain.Row{"schema": domain.Row{"type": "string", "const": "private, no-store"}}}, "content": content("BotAcceptance")},
				"400":     domain.Row{"description": "Invalid reason", "content": content("Error")},
				"401":     domain.Row{"description": "Current browser session required", "content": content("Error")},
				"403":     domain.Row{"description": "Membership/CSRF/read-only denial; not used for not-owned (404)", "content": content("Error")},
				"404":     domain.Row{"description": "Acceptance missing, invalid id, or not owned", "content": content("Error")},
				"409":     domain.Row{"description": "Already decided with a different outcome", "content": content("Error")},
				"default": domain.Row{"description": "Structured error", "content": content("Error")},
			},
		},
	}
}
