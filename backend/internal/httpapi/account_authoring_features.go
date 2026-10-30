package httpapi

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func accountAuthoringPrincipal(w http.ResponseWriter, r *http.Request, developer bool) (data.Principal, bool) {
	w.Header().Set("Cache-Control", "private, no-store")
	ss, ok := Session(r)
	if !ok || ss.Principal.TokenScope != "" || !domain.ValidID(ss.Principal.UserID) || !domain.ValidID(ss.Principal.WorkspaceID) || developer && !ss.Developer {
		fail(w, r, domain.E("forbidden", "请使用已核对权限的本人工作室登录会话"))
		return data.Principal{}, false
	}
	return ss.Principal, true
}
func decodeAccountAuthoring(w http.ResponseWriter, r *http.Request, out any, limit int64) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if decoder.Decode(out) != nil || decoder.Decode(new(any)) != io.EOF {
		return domain.E("invalid_argument", "请求字段、类型或大小无效；未保存内容")
	}
	return nil
}

// Mounted beside registerUserProfile: this function owns authentication and CSRF.
func (s *Server) registerAccountAuthoringFeatures(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(s.authenticate)
		r.Get("/auth/authoring", func(w http.ResponseWriter, r *http.Request) {
			p, ok := accountAuthoringPrincipal(w, r, false)
			if !ok {
				return
			}
			out, err := s.Store.AccountAuthoring(r.Context(), p)
			if err != nil {
				fail(w, r, err)
				return
			}
			respond(w, 200, out)
		})
		r.Put("/auth/authoring", func(w http.ResponseWriter, r *http.Request) {
			p, ok := accountAuthoringPrincipal(w, r, false)
			if !ok {
				return
			}
			var body struct {
				ExpectedRevision *int64                            `json:"expectedRevision"`
				Preferences      data.AuthoringPreferences         `json:"preferences"`
				Skills           []data.PrivateAuthoringSkill      `json:"skills"`
				Plugins          []data.DeclarativeAuthoringPlugin `json:"plugins"`
			}
			if err := decodeAccountAuthoring(w, r, &body, 3_000_000); err != nil {
				fail(w, r, err)
				return
			}
			if body.ExpectedRevision == nil {
				fail(w, r, domain.E("invalid_argument", "请提供本次读取的 expectedRevision"))
				return
			}
			in := data.SaveAuthoringDocument{ExpectedRevision: *body.ExpectedRevision, Preferences: body.Preferences, Skills: body.Skills, Plugins: body.Plugins}
			out, err := s.Store.SaveAccountAuthoring(r.Context(), p, in)
			if err != nil {
				fail(w, r, err)
				return
			}
			respond(w, 200, out)
		})
		r.Post("/billing/redemption-codes", func(w http.ResponseWriter, r *http.Request) {
			p, ok := accountAuthoringPrincipal(w, r, true)
			if !ok {
				return
			}
			var in data.IssueRedemptionCode
			if err := decodeAccountAuthoring(w, r, &in, 4096); err != nil {
				fail(w, r, err)
				return
			}
			out, err := s.Store.IssueBillingRedemptionCode(r.Context(), p, in)
			if err != nil {
				fail(w, r, err)
				return
			}
			respond(w, 200, out)
		})
		r.Get("/billing/redemption-codes/{requestID}", func(w http.ResponseWriter, r *http.Request) {
			p, ok := accountAuthoringPrincipal(w, r, true)
			if !ok {
				return
			}
			out, err := s.Store.BillingRedemptionCode(r.Context(), p, chi.URLParam(r, "requestID"))
			if err != nil {
				fail(w, r, err)
				return
			}
			respond(w, 200, out)
		})
		r.Post("/billing/redemption-requests", func(w http.ResponseWriter, r *http.Request) {
			p, ok := accountAuthoringPrincipal(w, r, false)
			if !ok {
				return
			}
			var in data.RedeemCredits
			if err := decodeAccountAuthoring(w, r, &in, 4096); err != nil {
				fail(w, r, err)
				return
			}
			out, err := s.Store.RedeemBillingCredits(r.Context(), p, in)
			if err != nil {
				fail(w, r, err)
				return
			}
			respond(w, 200, out)
		})
		r.Get("/billing/redemption-requests/{requestID}", func(w http.ResponseWriter, r *http.Request) {
			p, ok := accountAuthoringPrincipal(w, r, false)
			if !ok {
				return
			}
			out, err := s.Store.BillingRedemption(r.Context(), p, chi.URLParam(r, "requestID"))
			if err != nil {
				fail(w, r, err)
				return
			}
			respond(w, 200, out)
		})
	})
}

func registerAccountAuthoringFeaturesOpenAPI(paths, schemas domain.Row) {
	response := func(value any) domain.Row {
		return domain.Row{"200": domain.Row{"description": "Private current record or original request receipt", "content": domain.Row{"application/json": domain.Row{"schema": rwfResponse(schemas, value)}}}, "400": domain.Row{"description": "Invalid fields, code or declared limits"}, "403": domain.Row{"description": "Current actor browser authority or owner/developer issuer authority required"}, "409": domain.Row{"description": "Stale revision, mismatched original request, already consumed or expired code; no overwrite or duplicate grant"}}
	}
	operation := func(summary string, request any, reply any) domain.Row {
		out := domain.Row{"summary": summary, "security": []domain.Row{{"sessionCookie": []string{}}}, "responses": response(reply), "description": "Private actor/workspace state. Cookie writes require CSRF. Skills and plugins are bounded declarations, not executable code or execution authority. Redemption codes are hashed at rest, workspace bound, expire, and are single-use per actor. Original request IDs are immutable; grants and receipts commit in one transaction. Raw code is returned only on first issuance, never by recovery."}
		if request != nil {
			out["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": rwfResponse(schemas, request)}}}
		}
		return out
	}
	paths["/auth/authoring"] = domain.Row{"get": operation("Read personal authoring preferences, private skills and plugin declarations", nil, data.AuthoringDocument{}), "put": operation("Save private authoring document using expectedRevision CAS", data.SaveAuthoringDocument{}, data.AuthoringDocument{})}
	paths["/billing/redemption-codes"] = domain.Row{"post": operation("Issue a workspace credit code (developer owner only; raw code once)", data.IssueRedemptionCode{}, data.RedemptionCodeReceipt{})}
	paths["/billing/redemption-requests"] = domain.Row{"post": operation("Redeem workspace code as current owner using original request ID", data.RedeemCredits{}, data.CreditRedemptionReceipt{})}
	for _, spec := range []struct {
		path, summary string
		reply         any
	}{{"/billing/redemption-codes/{requestID}", "Read own original issuance metadata without redisclosing raw code", data.RedemptionCodeReceipt{}}, {"/billing/redemption-requests/{requestID}", "Read own original redemption receipt without new grant", data.CreditRedemptionReceipt{}}} {
		op := operation(spec.summary, nil, spec.reply)
		op["parameters"] = []domain.Row{{"name": "requestID", "in": "path", "required": true, "schema": UUIDSchema()}}
		op["responses"].(domain.Row)["404"] = domain.Row{"description": "Original private request is not yet recorded"}
		paths[spec.path] = domain.Row{"get": op}
	}
}
