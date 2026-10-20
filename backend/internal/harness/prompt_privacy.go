package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
)

func purgePromptMemory(ctx context.Context, tx pgx.Tx, workspace, project, id string) error {
	var enabled bool
	if e := tx.QueryRow(ctx, `SELECT to_regclass('runtime_prompt_previews') IS NOT NULL`).Scan(&enabled); e != nil || !enabled {
		return e
	}
	_, e := tx.Exec(ctx, `UPDATE runtime_prompt_previews SET payload=jsonb_set(jsonb_set(jsonb_set(jsonb_set(jsonb_set(payload,'{render}','{"payloadDeleted":true}'::jsonb),'{memories}','[]'::jsonb),'{ready}','false'::jsonb),'{payloadDeleted}','true'::jsonb),'{diagnostics}','[{"code":"SOURCE_DELETED","severity":"blocking","message":"引用的记忆材料已删除","fieldPath":"/memories"}]'::jsonb) WHERE workspace_id=$1 AND project_id=$2 AND payload->'render'->'memoryIds' ? $3`, workspace, project, id)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{frozenPrompt,render}','{"payloadDeleted":true}'::jsonb) WHERE workspace_id=$1 AND project_id=$2 AND data->'frozenPrompt'->'render'->'memoryIds' ? $3`, workspace, project, id)
	return e
}
