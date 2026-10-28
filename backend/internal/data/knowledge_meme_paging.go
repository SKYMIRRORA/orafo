package data

import (
	"encoding/base64"
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"time"
)

type KnowledgeMemePage struct {
	Cursor string
	Limit  int
}
type knowledgeMemeCursor struct {
	Version    int       `json:"v"`
	Binding    string    `json:"binding"`
	ObservedAt time.Time `json:"observedAt"`
	ID         string    `json:"id"`
	IssuedAt   time.Time `json:"issuedAt"`
}

func knowledgeMemeBinding(p Principal, q, status, mechanism string, limit int) string {
	raw, _ := json.Marshal([]any{p.WorkspaceID, p.UserID, strings.ToLower(strings.Join(strings.Fields(q), " ")), status, strings.ToLower(strings.TrimSpace(mechanism)), limit})
	return authoringHash(string(raw))
}

// A cursor is a query-bound position, never a credential. Every page still checks
// the current Principal and membership, and SQL always uses that workspace.
func parseKnowledgeMemeCursor(raw, binding string) (knowledgeMemeCursor, error) {
	out := knowledgeMemeCursor{Version: 1, Binding: binding, IssuedAt: time.Now().UTC()}
	bad := func() (knowledgeMemeCursor, error) {
		return out, domain.E("search_cursor_stale", "知识查询条件或原分页位置已变化，请从第一页重新读取")
	}
	if raw == "" {
		return out, nil
	}
	if len(raw) > 2048 {
		return bad()
	}
	body, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return bad()
	}
	if json.Unmarshal(body, &out) != nil || out.Version != 1 || out.Binding != binding || !domain.ValidID(out.ID) || out.ObservedAt.IsZero() || out.IssuedAt.Before(time.Now().Add(-30*time.Minute)) || out.IssuedAt.After(time.Now().Add(time.Minute)) {
		return bad()
	}
	return out, nil
}
func encodeKnowledgeMemeCursor(cursor knowledgeMemeCursor) string {
	raw, _ := json.Marshal(cursor)
	return base64.RawURLEncoding.EncodeToString(raw)
}
