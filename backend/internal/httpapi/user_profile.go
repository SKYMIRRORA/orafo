package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) registerUserProfile(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(s.authenticate)
		r.Get("/auth/profile", s.userProfile)
		r.Put("/auth/profile", s.updateUserProfile)
	})
}
func (s *Server) userProfile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p, _ := Principal(r)
	v, e := s.Store.UserProfile(r.Context(), p)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) updateUserProfile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p, _ := Principal(r)
	if p.TokenScope != "" {
		fail(w, r, domain.E("forbidden", "请使用本人登录会话修改个人资料"))
		return
	}
	var body struct {
		DisplayName      string `json:"displayName"`
		ExpectedRevision *int64 `json:"expectedRevision"`
	}
	if e := decode(w, r, &body); e != nil {
		fail(w, r, e)
		return
	}
	if body.ExpectedRevision == nil {
		fail(w, r, domain.E("invalid_argument", "请提供当前个人资料版本"))
		return
	}
	in := data.UserProfileInput{DisplayName: body.DisplayName, ExpectedRevision: *body.ExpectedRevision}
	v, e := s.Store.UpdateUserProfile(r.Context(), p, in)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}

func registerUserProfileOpenAPI(paths, schemas domain.Row) {
	str := domain.Row{"type": "string"}
	revision := domain.Row{"type": "integer", "minimum": 0}
	schemas["UserProfile"] = obj(domain.Row{"userId": str, "loginName": str, "displayName": str, "revision": revision, "updatedAt": domain.Row{"type": []string{"string", "null"}}}, "userId", "loginName", "displayName", "revision", "updatedAt")
	response := domain.Row{"200": domain.Row{"description": "Current user's independent display profile; login identity unchanged", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"$ref": "#/components/schemas/UserProfile"}}}}}
	paths["/auth/profile"] = domain.Row{"get": domain.Row{"summary": "Read own display profile, falling back to the immutable login name before first save", "responses": response}, "put": domain.Row{"summary": "Save own display name by revision using a cookie session and CSRF; bearer tokens forbidden; never change login credentials", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": obj(domain.Row{"displayName": domain.Row{"type": "string", "minLength": 1, "maxLength": 40}, "expectedRevision": revision}, "displayName", "expectedRevision")}}}, "responses": response}}
}
