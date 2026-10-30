package data

import (
	"context"
	"encoding/json"
)

// ListKnowledgeRetrieveCorpus returns verified, unexpired curated memes for the
// current workspace membership. Permission is NOT pre-filtered here so the
// retrieve loop can distinguish no-hit from denied/unknown model_input.
func (s *Store) ListKnowledgeRetrieveCorpus(ctx context.Context, p Principal) ([]KnowledgeMeme, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = knowledgeAccess(ctx, tx, p, false); err != nil {
		return nil, err
	}
	if err = LockKnowledgeWorkspaceTx(ctx, tx, p.WorkspaceID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT document FROM knowledge_memes WHERE workspace_id=$1 AND document->>'status'='verified' AND (document->>'expiresAt')::timestamptz>now() ORDER BY (document->>'observedAt')::timestamptz DESC, id LIMIT 500`, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]KnowledgeMeme, 0, 32)
	for rows.Next() {
		var raw []byte
		var meme KnowledgeMeme
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &meme); err != nil {
			return nil, err
		}
		out = append(out, meme)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}