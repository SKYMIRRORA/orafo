package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strconv"
	"strings"
)

func creativeHTTPError(w http.ResponseWriter, e error) {
	status, code, msg := 503, "DECISION_UNAVAILABLE", "原决定暂不可核对，请保留原身份稍后查询"
	var re *RuntimeError
	if errors.As(e, &re) {
		code, msg = re.Code, re.Message
		status = 409
		if code == "DECISION_INVALID" || code == "CONTROL_SELECTOR_UNSUPPORTED" {
			status = 400
		}
		if code == "AUTH_REVOKED" || code == "DECISION_FORBIDDEN" {
			status = 403
		}
		if code == "UNAUTHORIZED" {
			status = 401
		}
		if code == "AUTH_UNAVAILABLE" {
			status = 503
		}
	}
	if errors.Is(e, pgx.ErrNoRows) {
		status, code, msg = 404, "DECISION_NOT_VISIBLE", "当前范围无法读取该原件"
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, status, map[string]any{"error": map[string]any{"code": code, "message": msg}})
}
func (s *Service) creativeResponse(w http.ResponseWriter, r *http.Request, scope Scope, status int, v any) {
	b, e := json.Marshal(v)
	if e != nil || len(b) > 4<<20 {
		creativeHTTPError(w, errors.New("response unavailable"))
		return
	}
	if e = s.checkStoryOutlineScope(r, scope, false); e != nil {
		creativeHTTPError(w, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(b, '\n'))
}
func creativeLimit(r *http.Request) (int, error) {
	v := r.URL.Query().Get("limit")
	if v == "" {
		return 25, nil
	}
	n, e := strconv.Atoi(v)
	if e != nil || n < 1 || n > 50 {
		return 0, creativeError("DECISION_INVALID", "每页数量须为1到50")
	}
	return n, nil
}
func (s *Service) creativeDecisionRoutes(router chi.Router) {
	base := "/projects/{projectID}"
	router.Post(base+"/creative-decision-commands", func(w http.ResponseWriter, r *http.Request) {
		var c CreativeCommandV1
		if e := decodeJSON(w, r, &c); e != nil {
			creativeHTTPError(w, creativeError("DECISION_INVALID", "命令必须符合严格的创作决定合同"))
			return
		}
		scope, e := s.invocationHTTPScope(r, c.BranchID)
		if e != nil {
			creativeHTTPError(w, e)
			return
		}
		v, e := s.Repo.ExecuteCreativeCommand(r.Context(), scope, c)
		if e != nil {
			creativeHTTPError(w, e)
			return
		}
		status := 200
		if v.State == "rejected" {
			status = 409
		}
		s.creativeResponse(w, r, scope, status, v)
	})
	router.Get(base+"/creative-decision-receipts/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.invocationHTTPScope(r, r.URL.Query().Get("branchId"))
		if e != nil {
			creativeHTTPError(w, e)
			return
		}
		v, e := s.Repo.CreativeReceipt(r.Context(), scope, chi.URLParam(r, "messageID"))
		if e != nil {
			creativeHTTPError(w, e)
			return
		}
		s.creativeResponse(w, r, scope, 200, v)
	})
	router.Get(base+"/creative-decisions/{requestID}", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.invocationHTTPScope(r, r.URL.Query().Get("branchId"))
		if e != nil {
			creativeHTTPError(w, e)
			return
		}
		id := chi.URLParam(r, "requestID")
		if !creativeUUID(id) {
			creativeHTTPError(w, creativeError("DECISION_INVALID", "问题身份无效"))
			return
		}
		v, e := s.Repo.CreativeDecision(r.Context(), scope, id)
		if e != nil {
			creativeHTTPError(w, e)
			return
		}
		s.creativeResponse(w, r, scope, 200, v)
	})
	router.Get(base+"/creative-decisions", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.invocationHTTPScope(r, r.URL.Query().Get("branchId"))
		if e != nil {
			creativeHTTPError(w, e)
			return
		}
		limit, e := creativeLimit(r)
		if e != nil {
			creativeHTTPError(w, e)
			return
		}
		after := r.URL.Query().Get("after")
		if after != "" && !creativeUUID(after) {
			creativeHTTPError(w, creativeError("DECISION_INVALID", "分页身份无效"))
			return
		}
		v, e := s.Repo.CreativeDecisions(r.Context(), scope, after, limit)
		if e != nil {
			creativeHTTPError(w, e)
			return
		}
		s.creativeResponse(w, r, scope, 200, v)
	})
	router.Get(base+"/creative-decision-sources", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.invocationHTTPScope(r, r.URL.Query().Get("branchId"))
		if e != nil {
			creativeHTTPError(w, e)
			return
		}
		limit, e := creativeLimit(r)
		if e != nil {
			creativeHTTPError(w, e)
			return
		}
		after := int64(0)
		if v := r.URL.Query().Get("afterEvent"); v != "" {
			after, e = strconv.ParseInt(v, 10, 64)
			if e != nil || after < 0 {
				creativeHTTPError(w, creativeError("DECISION_INVALID", "分页事件无效"))
				return
			}
		}
		v, e := s.Repo.CreativeDecisionSources(r.Context(), scope, after, limit)
		if e != nil {
			creativeHTTPError(w, e)
			return
		}
		s.creativeResponse(w, r, scope, 200, v)
	})
}

type CreativeListV1 struct {
	Items     []CreativeRecordV1 `json:"items"`
	NextAfter string             `json:"nextAfter"`
}

func (r *Repository) CreativeDecisions(ctx context.Context, s Scope, after string, limit int) (CreativeListV1, error) {
	out := CreativeListV1{Items: []CreativeRecordV1{}}
	if limit < 1 || limit > 50 || after != "" && !creativeUUID(after) {
		return out, creativeError("DECISION_INVALID", "分页参数无效")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = creativeAuthority(ctx, tx, s, s.ActorID, false); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT data FROM creative_decision_requests WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND id::text>$4 ORDER BY id LIMIT $5`, s.WorkspaceID, s.ProjectID, s.BranchID, after, limit+1)
	if e != nil {
		return out, e
	}
	records := []CreativeRecordV1{}
	for rows.Next() {
		var raw []byte
		var v CreativeRecordV1
		if e = rows.Scan(&raw); e != nil {
			rows.Close()
			return out, e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			rows.Close()
			return out, e
		}
		records = append(records, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(records) > limit {
		records = records[:limit]
		out.NextAfter = records[len(records)-1].ID
	}
	for _, v := range records {
		p, e := creativePlan(ctx, tx, v.PlanID)
		if e != nil {
			return out, e
		}
		t, e := creativeTask(ctx, tx, v.TaskID, v.PlanID)
		if e != nil {
			return out, e
		}
		v, e = creativeEffective(ctx, tx, v, p, t)
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, v)
	}
	return out, tx.Commit(ctx)
}

type CreativeSourceV1 struct {
	CommandID             string          `json:"commandId"`
	Type                  string          `json:"type"`
	ActorID               string          `json:"actorId"`
	EventID               int64           `json:"eventId"`
	Payload               json.RawMessage `json:"payload"`
	Changes               json.RawMessage `json:"changes"`
	UndoneBy              *string         `json:"undoneBy"`
	CanonicalAvailability string          `json:"canonicalAvailability"`
	CanonicalRequest      *string         `json:"canonicalRequest"`
}
type CreativeSourcesV1 struct {
	Items          []CreativeSourceV1 `json:"items"`
	NextAfterEvent *int64             `json:"nextAfterEvent"`
	SupportedTypes []string           `json:"supportedTypes"`
}

func (r *Repository) CreativeDecisionSources(ctx context.Context, s Scope, after int64, limit int) (CreativeSourcesV1, error) {
	out := CreativeSourcesV1{Items: []CreativeSourceV1{}, SupportedTypes: []string{"take.select", "brief.change.decide", "reference.confirm", "entityDetails.confirm", "entityDetails.withdraw", "constraint.set", "review.decide", "film.step.apply:take-select", "film.step.apply:reference-confirm"}}
	if after < 0 || limit < 1 || limit > 50 {
		return out, creativeError("DECISION_INVALID", "分页参数无效")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = creativeAuthority(ctx, tx, s, s.ActorID, false); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT id,type,actor_id,(result->>'eventId')::bigint,payload,changes,undone_by,command_request_json FROM commands WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND (result->>'eventId')::bigint>$4 AND (type=ANY($5::text[]) OR (type='film.step.apply' AND payload#>>'{request,operation,kind}' IN ('take-select','reference-confirm'))) ORDER BY (result->>'eventId')::bigint LIMIT $6`, s.WorkspaceID, s.ProjectID, s.BranchID, after, out.SupportedTypes[:7], limit+1)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var v CreativeSourceV1
		if e = rows.Scan(&v.CommandID, &v.Type, &v.ActorID, &v.EventID, &v.Payload, &v.Changes, &v.UndoneBy, &v.CanonicalRequest); e != nil {
			return out, e
		}
		v.CanonicalAvailability = "legacy_unverifiable"
		if v.CanonicalRequest != nil && strings.TrimSpace(*v.CanonicalRequest) != "" {
			v.CanonicalAvailability = "original_canonical_available"
		}
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	rows.Close()
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		n := out.Items[len(out.Items)-1].EventID
		out.NextAfterEvent = &n
	}
	return out, tx.Commit(ctx)
}
