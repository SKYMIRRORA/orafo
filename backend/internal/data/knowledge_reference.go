package data

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// A reference identifies the current curated entry and its explicit model-input
// permission. It does not attest that a linked webpage was fetched or read.
type KnowledgeReference struct {
	KnowledgeID        string `json:"knowledgeId"`
	Revision           int64  `json:"revision"`
	DocumentDigest     string `json:"documentDigest"`
	PermissionRevision int64  `json:"permissionRevision"`
	PermissionDigest   string `json:"permissionDigest"`
}

type KnowledgeSource struct {
	Reference KnowledgeReference `json:"reference"`
	Document  KnowledgeMeme      `json:"document"`
}

type KnowledgeSources struct {
	Sources    []KnowledgeSource `json:"sources"`
	Truncated  bool              `json:"truncated"`
	HasMore    bool              `json:"hasMore"`
	NextCursor string            `json:"nextCursor,omitempty"`
}

func KnowledgeMemeSourceDigest(m KnowledgeMeme) string {
	raw, _ := json.Marshal(m.KnowledgeMemeInput)
	return Hash(string(raw))
}

func KnowledgeMemeDocumentDigest(m KnowledgeMeme) string {
	raw, _ := json.Marshal(m)
	return Hash(string(raw))
}

func KnowledgePermissionDigest(p *KnowledgeModelInputPermission) string {
	raw, _ := json.Marshal(p)
	return Hash(string(raw))
}

func LockKnowledgeWorkspaceTx(ctx context.Context, tx pgx.Tx, workspace string) error {
	if !domain.ValidID(workspace) {
		return knowledgeInvalid("知识引用须属于当前工作室")
	}
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,87711))`, workspace)
	return err
}

// All readers and writers use the same order: current membership, workspace
// advisory lock, then source/consumer rows. No network work occurs while held.
func LockKnowledgeReferencesTx(ctx context.Context, tx pgx.Tx, p Principal) error {
	if err := knowledgeAccess(ctx, tx, p, false); err != nil {
		return err
	}
	return LockKnowledgeWorkspaceTx(ctx, tx, p.WorkspaceID)
}

func KnowledgeReferenceForMeme(m KnowledgeMeme, now time.Time) (KnowledgeReference, error) {
	var out KnowledgeReference
	if !domain.ValidID(m.ID) || m.Revision < 1 || m.Status != "verified" || m.VerifiedAt == "" {
		return out, domain.E("knowledge_unavailable", "知识条目须为当前已人工核验的原版本")
	}
	expiry, err := time.Parse(time.RFC3339Nano, m.ExpiresAt)
	if err != nil || !now.Before(expiry) {
		return out, domain.E("knowledge_unavailable", "知识条目已过期，未使用旧正文")
	}
	p := m.ModelInputPermission
	if p == nil || p.Status != "allowed" || p.Revision < 1 || strings.TrimSpace(p.Basis) == "" || !domain.ValidID(p.GrantedBy) || p.GrantedAt == nil || p.GrantedAt.IsZero() || p.GrantedAt.After(now.Add(5*time.Minute)) || p.ValidUntil == nil || !now.Before(*p.ValidUntil) || p.SourceDigest != KnowledgeMemeSourceDigest(m) {
		return out, domain.E("knowledge_permission_unavailable", "原知识内容没有当前有效、明确的模型输入许可")
	}
	return KnowledgeReference{KnowledgeID: m.ID, Revision: m.Revision, DocumentDigest: KnowledgeMemeDocumentDigest(m), PermissionRevision: p.Revision, PermissionDigest: KnowledgePermissionDigest(p)}, nil
}

func ValidateKnowledgeReference(ref KnowledgeReference) error {
	if !domain.ValidID(ref.KnowledgeID) || ref.Revision < 1 || !domain.ValidSHA256(ref.DocumentDigest) || ref.PermissionRevision < 1 || !domain.ValidSHA256(ref.PermissionDigest) {
		return knowledgeInvalid("固定知识引用须有原条目、内容修订摘要与用途许可修订摘要")
	}
	return nil
}

func KnowledgeMemeCharacters(m KnowledgeMeme) int {
	// Count the complete typed document, including source and permission metadata.
	// Neither a source field nor an authored hint is silently truncated to fit.
	raw, _ := json.Marshal(m)
	return utf8.RuneCount(raw)
}

func ReadKnowledgeReferencesTx(ctx context.Context, tx pgx.Tx, p Principal, refs []KnowledgeReference, maxEntries, maxCharacters int) ([]KnowledgeMeme, error) {
	if maxEntries < 1 || maxEntries > 3 || maxCharacters < 1 || maxCharacters > 12000 || len(refs) < 1 || len(refs) > maxEntries {
		return nil, knowledgeInvalid("本批固定知识须为1至3条且整组符合当前岗位上限")
	}
	if err := LockKnowledgeReferencesTx(ctx, tx, p); err != nil {
		return nil, err
	}
	out := make([]KnowledgeMeme, 0, len(refs))
	seen, characters := map[string]bool{}, 0
	for _, ref := range refs {
		if err := ValidateKnowledgeReference(ref); err != nil {
			return nil, err
		}
		if seen[ref.KnowledgeID] {
			return nil, knowledgeInvalid("同一知识条目不能重复固定")
		}
		seen[ref.KnowledgeID] = true
		m, _, err := readKnowledgeMeme(ctx, tx, p.WorkspaceID, ref.KnowledgeID, false)
		if err != nil {
			return nil, err
		}
		current, err := KnowledgeReferenceForMeme(m, time.Now().UTC())
		if err != nil {
			return nil, err
		}
		if current != ref {
			return nil, domain.E("knowledge_reference_stale", "知识正文、核验或模型输入许可已变化；不会替换为最新内容")
		}
		characters += KnowledgeMemeCharacters(m)
		out = append(out, m)
	}
	if characters > maxCharacters {
		return nil, domain.E("knowledge_group_overflow", "完整知识组超过本岗位字符上限，未截断或静默丢条")
	}
	return out, nil
}

func ListKnowledgeSourcesTx(ctx context.Context, tx pgx.Tx, p Principal, query, after string) (KnowledgeSources, error) {
	out := KnowledgeSources{Sources: []KnowledgeSource{}}
	if !validMemeText(query, 200) {
		return out, knowledgeInvalid("知识查询不能超过200字符")
	}
	if after != "" && (len(after) != 36 || !domain.ValidID(after)) {
		return out, knowledgeInvalid("知识续读游标无效")
	}
	if err := LockKnowledgeReferencesTx(ctx, tx, p); err != nil {
		return out, err
	}
	if after != "" {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM knowledge_memes WHERE workspace_id=$1 AND id=$2::uuid)`, p.WorkspaceID, after).Scan(&exists); err != nil {
			return out, err
		}
		if !exists {
			return out, knowledgeInvalid("知识续读游标不在当前工作区")
		}
	}
	query = strings.ToLower(strings.Join(strings.Fields(query), " "))
	rows, err := tx.Query(ctx, `SELECT document FROM knowledge_memes WHERE workspace_id=$1 AND document->>'status'='verified' AND (document->>'expiresAt')::timestamptz>now() AND document#>>'{modelInputPermission,status}'='allowed' AND ($2='' OR NOT EXISTS(SELECT 1 FROM unnest(string_to_array($2,' ')) AS terms(term) WHERE strpos(lower(COALESCE(document->>'title','') || ' ' || COALESCE(document->>'summary','') || ' ' || COALESCE(document->>'mechanism','') || ' ' || COALESCE((document->'tags')::text,'') || ' ' || COALESCE((document->'characters')::text,'') || ' ' || COALESCE((document->'uses')::text,'') || ' ' || COALESCE((document->'pitfalls')::text,'')),term)=0)) AND ($3='' OR ((document->>'observedAt')::timestamptz, id) < (SELECT (document->>'observedAt')::timestamptz, id FROM knowledge_memes WHERE workspace_id=$1 AND id=$3::uuid)) ORDER BY (document->>'observedAt')::timestamptz DESC,id LIMIT 501`, p.WorkspaceID, query, after)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var raw []byte
		var meme KnowledgeMeme
		if err = rows.Scan(&raw); err != nil {
			return out, err
		}
		count++
		if count > 500 {
			out.Truncated = true
			out.HasMore = true
			if len(out.Sources) > 0 {
				out.NextCursor = out.Sources[len(out.Sources)-1].Reference.KnowledgeID
			}
			break
		}
		if err = json.Unmarshal(raw, &meme); err != nil {
			return out, err
		}
		ref, e := KnowledgeReferenceForMeme(meme, time.Now().UTC())
		if e != nil {
			continue
		}
		out.Sources = append(out.Sources, KnowledgeSource{Reference: ref, Document: meme})
	}
	return out, rows.Err()
}
