package data

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// KnowledgeRetrieveChunkRow is one durable keyword/tsvector chunk. Not an embedding.
type KnowledgeRetrieveChunkRow struct {
	ChunkID   string
	Field     string
	Body      string
	Reference KnowledgeReference
	Purpose   string
}

func knowledgeRetrieveSearchText(body string) string {
	return strings.ToLower(strings.TrimSpace(body))
}

// BuildKnowledgeRetrieveChunks emits searchable rows only when model_input is
// currently allowed. Denied/unknown/expired yield knowledge_permission_unavailable.
func BuildKnowledgeRetrieveChunks(m KnowledgeMeme, now time.Time) ([]KnowledgeRetrieveChunkRow, KnowledgeReference, error) {
	ref, err := KnowledgeReferenceForMeme(m, now)
	if err != nil {
		return nil, KnowledgeReference{}, err
	}
	type field struct {
		name string
		text string
	}
	fields := []field{{"title", m.Title}, {"summary", m.Summary}, {"mechanism", m.Mechanism}}
	if len(m.Tags) > 0 {
		fields = append(fields, field{"tags", strings.Join(m.Tags, " ")})
	}
	if len(m.Characters) > 0 {
		fields = append(fields, field{"characters", strings.Join(m.Characters, " ")})
	}
	if len(m.Uses) > 0 {
		fields = append(fields, field{"uses", strings.Join(m.Uses, " ")})
	}
	if len(m.Pitfalls) > 0 {
		fields = append(fields, field{"pitfalls", strings.Join(m.Pitfalls, " ")})
	}
	out := make([]KnowledgeRetrieveChunkRow, 0, len(fields))
	for i, f := range fields {
		text := strings.TrimSpace(f.text)
		if text == "" {
			continue
		}
		if len(text) > 4000 {
			text = string([]rune(text)[:4000])
		}
		out = append(out, KnowledgeRetrieveChunkRow{
			ChunkID:   ref.KnowledgeID + ":" + f.name + ":" + knowledgeRetrieveItoa(i),
			Field:     f.name,
			Body:      text,
			Reference: ref,
			Purpose:   "model_input",
		})
	}
	if len(out) == 0 {
		return nil, ref, domain.E("knowledge_unavailable", "allowed entry has no searchable body chunks")
	}
	return out, ref, nil
}

func knowledgeRetrieveItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// NormalizeKnowledgeRetrieveTerms mirrors the Batch1 query tokenizer for durable search.
func NormalizeKnowledgeRetrieveTerms(q string) ([]string, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, domain.E("invalid_argument", "retrieve query must not be empty")
	}
	lower := strings.ToLower(q)
	terms := strings.FieldsFunc(lower, func(r rune) bool {
		return unicode.IsSpace(r) || r == ',' || r == ';' || r == '|'
	})
	out := make([]string, 0, len(terms))
	seen := map[string]bool{}
	for _, t := range terms {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	if len(out) == 0 {
		return nil, domain.E("invalid_argument", "retrieve query must not be empty")
	}
	return out, nil
}

func DeleteKnowledgeRetrieveChunksTx(ctx context.Context, tx pgx.Tx, workspaceID, knowledgeID string) error {
	_, err := tx.Exec(ctx, `DELETE FROM knowledge_retrieve_chunks WHERE workspace_id=$1 AND knowledge_id=$2`, workspaceID, knowledgeID)
	return err
}

func ReplaceKnowledgeRetrieveChunksTx(ctx context.Context, tx pgx.Tx, workspaceID string, rows []KnowledgeRetrieveChunkRow) error {
	// Empty replace is an honest failure — callers that mean "clear index" must use DeleteKnowledgeRetrieveChunksTx.
	// Silent no-op would look like a successful ingest with zero chunks.
	if len(rows) == 0 {
		return domain.E("invalid_argument", "replace retrieve chunks requires at least one row; use DeleteKnowledgeRetrieveChunksTx to clear")
	}
	knowledgeID := rows[0].Reference.KnowledgeID
	if err := DeleteKnowledgeRetrieveChunksTx(ctx, tx, workspaceID, knowledgeID); err != nil {
		return err
	}
	for _, row := range rows {
		if row.Reference.KnowledgeID != knowledgeID || row.Purpose != "model_input" {
			return domain.E("invalid_argument", "retrieve chunk purpose or knowledge id mismatch")
		}
		searchText := knowledgeRetrieveSearchText(row.Body)
		_, err := tx.Exec(ctx, `
INSERT INTO knowledge_retrieve_chunks(
  workspace_id, knowledge_id, chunk_id, field, body, search_text, search_vector, purpose,
  document_revision, document_digest, permission_revision, permission_digest
) VALUES (
  $1,$2,$3,$4,$5,$6, to_tsvector('simple', $6), $7, $8,$9,$10,$11
)`,
			workspaceID, knowledgeID, row.ChunkID, row.Field, row.Body, searchText, row.Purpose,
			row.Reference.Revision, row.Reference.DocumentDigest, row.Reference.PermissionRevision, row.Reference.PermissionDigest,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// SyncKnowledgeRetrieveIndexTx rebuilds durable chunks for the given corpus snapshot:
// allowed memes are upserted; denied/unknown/expired lose any prior chunks.
func SyncKnowledgeRetrieveIndexTx(ctx context.Context, tx pgx.Tx, workspaceID string, docs []KnowledgeMeme, now time.Time) error {
	keep := map[string]bool{}
	for _, m := range docs {
		chunks, _, err := BuildKnowledgeRetrieveChunks(m, now)
		if err != nil {
			if e, ok := err.(*domain.Error); ok && (e.Code == "knowledge_permission_unavailable" || e.Code == "knowledge_unavailable") {
				if err := DeleteKnowledgeRetrieveChunksTx(ctx, tx, workspaceID, m.ID); err != nil {
					return err
				}
				continue
			}
			return err
		}
		if err := ReplaceKnowledgeRetrieveChunksTx(ctx, tx, workspaceID, chunks); err != nil {
			return err
		}
		keep[m.ID] = true
	}
	// Drop orphan chunks for knowledge ids no longer in the verified corpus snapshot.
	rows, err := tx.Query(ctx, `SELECT DISTINCT knowledge_id::text FROM knowledge_retrieve_chunks WHERE workspace_id=$1`, workspaceID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		if !keep[id] {
			if err := DeleteKnowledgeRetrieveChunksTx(ctx, tx, workspaceID, id); err != nil {
				return err
			}
		}
	}
	return rows.Err()
}

type KnowledgeRetrieveChunkHit struct {
	ChunkID   string
	Field     string
	Body      string
	Score     int
	Reference KnowledgeReference
}

// SearchKnowledgeRetrieveChunks runs durable keyword match (all terms via strpos
// on search_text) with ts_rank(to_tsvector('simple', ...)) for ordering only.
// CJK honesty: there is no Chinese tokenizer/segmenter engine — substring strpos
// is the matcher; tsvector('simple') is Latin-oriented ranking scaffolding.
// Not vector similarity and not a real CJK FTS config.
func SearchKnowledgeRetrieveChunksTx(ctx context.Context, tx pgx.Tx, workspaceID string, terms []string, limit int) ([]KnowledgeRetrieveChunkHit, error) {
	if len(terms) == 0 {
		return nil, domain.E("invalid_argument", "retrieve query must not be empty")
	}
	if limit < 1 || limit > 20 {
		return nil, domain.E("invalid_argument", "retrieve limit must be 1..20")
	}
	q := strings.Join(terms, " ")
	rows, err := tx.Query(ctx, `
SELECT chunk_id, field, body,
  GREATEST(1, ceil(ts_rank(search_vector, plainto_tsquery('simple', $3)) * 100)::int) AS score,
  knowledge_id::text, document_revision, document_digest, permission_revision, permission_digest
FROM knowledge_retrieve_chunks
WHERE workspace_id=$1
  AND purpose='model_input'
  AND NOT EXISTS (
    SELECT 1 FROM unnest($2::text[]) AS t(term) WHERE strpos(search_text, term) = 0
  )
ORDER BY score DESC, knowledge_id, field
LIMIT $4`, workspaceID, terms, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]KnowledgeRetrieveChunkHit, 0, limit)
	for rows.Next() {
		var hit KnowledgeRetrieveChunkHit
		if err := rows.Scan(
			&hit.ChunkID, &hit.Field, &hit.Body, &hit.Score,
			&hit.Reference.KnowledgeID, &hit.Reference.Revision, &hit.Reference.DocumentDigest,
			&hit.Reference.PermissionRevision, &hit.Reference.PermissionDigest,
		); err != nil {
			return nil, err
		}
		out = append(out, hit)
	}
	return out, rows.Err()
}

// SyncAndSearchKnowledgeRetrieve persists allowed chunks then keyword-searches them.
func (s *Store) SyncAndSearchKnowledgeRetrieve(ctx context.Context, p Principal, docs []KnowledgeMeme, terms []string, limit int, now time.Time) ([]KnowledgeRetrieveChunkHit, error) {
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
	if err = SyncKnowledgeRetrieveIndexTx(ctx, tx, p.WorkspaceID, docs, now); err != nil {
		return nil, err
	}
	hits, err := SearchKnowledgeRetrieveChunksTx(ctx, tx, p.WorkspaceID, terms, limit)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return hits, nil
}
