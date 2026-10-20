package data

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Fixed method sources are live references even when the ordinary plan only
// contains a domain-profile discriminator. Only actual source identity paths
// are read: output speech documents and authored body text are not references.
// The caller already holds the original project lock, shared by admissions.
func fixedMethodSourceUndoReferences(ctx context.Context, tx pgx.Tx, p Principal, project string, ids []string) error {
	var kind, id string
	e := tx.QueryRow(ctx, `
 SELECT kind,id FROM (
 SELECT 'narration' AS kind,n.invocation_id::text AS id
 FROM narration_method_invocations n
 WHERE n.workspace_id=$1 AND n.project_id=$2 AND (
 n.plan#>>'{input,source,manuscript,document,entityId}'=ANY($3::text[]) OR
 n.plan#>>'{source,selection,manuscript,document,entityId}'=ANY($3::text[]) OR
 n.plan#>>'{input,source,media,entityId}'=ANY($3::text[]) OR
 n.plan#>>'{source,media,entityId}'=ANY($3::text[]) OR
 n.plan#>>'{source,transcript,source,entityId}'=ANY($3::text[]))
 UNION ALL
 SELECT 'reference-video',b.plan_id
 FROM reference_video_bindings b JOIN production_plans p ON p.id=b.plan_id
 WHERE p.workspace_id::uuid=$1 AND p.project_id::uuid=$2 AND
 b.binding#>>'{admission,request,source,entityId}'=ANY($3::text[])
 ) fixed_refs ORDER BY kind,id LIMIT 1`, p.WorkspaceID, project, ids).Scan(&kind, &id)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	return &domain.Error{Code: "undo_conflict", Message: "新稿已被其他方法固定引用，整组保留", Details: domain.Row{"methodKind": kind, "invocationId": id}}
}
