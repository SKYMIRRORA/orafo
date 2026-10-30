package httpapi

import (
	"bytes"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"unicode/utf8"
)

func accountSecurityPrincipal(w http.ResponseWriter, r *http.Request) (data.Principal, string, bool) {
	p, ok := accountAuthoringPrincipal(w, r, false)
	if !ok {
		return p, "", false
	}
	cookie, err := r.Cookie("orafo_session")
	if err != nil || cookie.Value == "" {
		fail(w, r, domain.E("forbidden", "账户安全需要本人的网页登录会话"))
		return p, "", false
	}
	return p, cookie.Value, true
}
func decodeAccountSecurity(w http.ResponseWriter, r *http.Request, out any) error {
	bad := func() error {
		return domain.E("invalid_argument", "账户安全请求须为不超过4 KiB的有效单一JSON对象，不能有未知或重复字段")
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if err != nil || !utf8.Valid(raw) || !personalValidEscapes(raw) {
		return bad()
	}
	stream := json.NewDecoder(bytes.NewReader(raw))
	token, err := stream.Token()
	if err != nil || token != json.Delim('{') {
		return bad()
	}
	var seen []string
	for stream.More() {
		key, err := stream.Token()
		name, ok := key.(string)
		if err != nil || !ok {
			return bad()
		}
		// encoding/json folds struct field names (including Unicode simple
		// folds). Reject aliases that would silently overwrite the same
		// command ID, credential or session target during the final decode.
		for _, previous := range seen {
			if strings.EqualFold(previous, name) {
				return bad()
			}
		}
		seen = append(seen, name)
		var value json.RawMessage
		if stream.Decode(&value) != nil || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return bad()
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(out) != nil || decoder.Decode(new(any)) != io.EOF {
		return bad()
	}
	return nil
}
func (s *Server) registerAccountSecurity(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(s.authenticate)
		r.Get("/auth/security/sessions", func(w http.ResponseWriter, r *http.Request) {
			p, token, ok := accountSecurityPrincipal(w, r)
			if !ok {
				return
			}
			out, err := s.Store.OwnAccountSessions(r.Context(), p, token)
			if err != nil {
				fail(w, r, err)
				return
			}
			respond(w, 200, out)
		})
		r.Post("/auth/security/password", func(w http.ResponseWriter, r *http.Request) {
			p, token, ok := accountSecurityPrincipal(w, r)
			if !ok {
				return
			}
			var in data.ChangeOwnPassword
			if err := decodeAccountSecurity(w, r, &in); err != nil {
				fail(w, r, err)
				return
			}
			out, err := s.Store.ChangeOwnAccountPassword(r.Context(), p, token, in)
			if err != nil {
				fail(w, r, err)
				return
			}
			respond(w, 200, out)
		})
		r.Post("/auth/security/revoke-sessions", func(w http.ResponseWriter, r *http.Request) {
			p, token, ok := accountSecurityPrincipal(w, r)
			if !ok {
				return
			}
			var in data.RevokeOwnSessions
			if err := decodeAccountSecurity(w, r, &in); err != nil {
				fail(w, r, err)
				return
			}
			out, err := s.Store.RevokeOtherOwnSessions(r.Context(), p, token, in)
			if err != nil {
				fail(w, r, err)
				return
			}
			respond(w, 200, out)
		})
		r.Get("/auth/security/commands/{requestID}", func(w http.ResponseWriter, r *http.Request) {
			p, token, ok := accountSecurityPrincipal(w, r)
			if !ok {
				return
			}
			out, err := s.Store.OwnAccountSecurityReceipt(r.Context(), p, token, chi.URLParam(r, "requestID"))
			if err != nil {
				fail(w, r, err)
				return
			}
			respond(w, 200, out)
		})
	})
}
func registerAccountSecurityOpenAPI(paths, schemas domain.Row) {
	operation := func(summary string, input any, output any) domain.Row {
		out := domain.Row{"summary": summary, "security": []domain.Row{{"sessionCookie": []string{}}}, "description": "Current authenticated actor and live membership only, never bearer. Cookie writes require CSRF. Password change verifies the current bcrypt credential and keeps only the current browser session; the final password-login gate locks the same user and rechecks its previously verified hash. Passwords are never retained in command receipts. Original command GET is read-only; unknown results do not authorize a new ID. Session metadata has no cookie, CSRF, IP, device or password fields.", "responses": domain.Row{"200": domain.Row{"description": "Private sessions or original security receipt", "content": domain.Row{"application/json": domain.Row{"schema": rwfResponse(schemas, output)}}}, "400": domain.Row{"description": "Invalid body or current password mismatch; no credential change"}, "401": domain.Row{"description": "Current browser session expired"}, "403": domain.Row{"description": "Browser/actor/membership authority required"}, "409": domain.Row{"description": "Original command identity differs; preserve the original ID"}, "429": domain.Row{"description": "Current password check throttled; original GET remains available"}}}
		if input != nil {
			out["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": rwfResponse(schemas, input)}}}
		}
		return out
	}
	paths["/auth/security/sessions"] = domain.Row{"get": operation("List at most 100 own active browser sessions, marking current", nil, data.AccountSessions{})}
	paths["/auth/security/password"] = domain.Row{"post": operation("Verify current password, change own credential and revoke other browser sessions atomically", data.ChangeOwnPassword{}, data.AccountSecurityReceipt{})}
	paths["/auth/security/revoke-sessions"] = domain.Row{"post": operation("Revoke one or all other own browser sessions with original request ID", data.RevokeOwnSessions{}, data.AccountSecurityReceipt{})}
	get := operation("Read own original security command receipt without retrying a mutation", nil, data.AccountSecurityReceipt{})
	get["parameters"] = []domain.Row{{"name": "requestID", "in": "path", "required": true, "schema": UUIDSchema()}}
	get["responses"].(domain.Row)["404"] = domain.Row{"description": "Original result has not been confirmed; preserve its ID"}
	paths["/auth/security/commands/{requestID}"] = domain.Row{"get": get}
}
