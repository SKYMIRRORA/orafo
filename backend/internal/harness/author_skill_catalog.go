package harness

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// This is an authoring read model. Reading a draft or revoked version never
// changes Skill(), installation or dispatch eligibility.
type AuthorSkillCatalogPage struct {
	Sources    []MethodSource `json:"sources"`
	Versions   []Skill        `json:"versions"`
	NextCursor string         `json:"nextCursor"`
	HasMore    bool           `json:"hasMore"`
}

type authorSkillCursor struct {
	SchemaVersion int    `json:"schemaVersion"`
	WorkspaceID   string `json:"workspaceId"`
	ProjectID     string `json:"projectId"`
	SkillID       string `json:"skillId"`
	Query         string `json:"query"`
	After         string `json:"after"`
}

func authorSkillReadAuthority(ctx context.Context, q branchQuery, scope Scope) error {
	if !domain.ValidProjectRecipeID(scope.WorkspaceID) || !domain.ValidProjectRecipeID(scope.ProjectID) || !domain.ValidProjectRecipeID(scope.ActorID) {
		return pgx.ErrNoRows
	}
	var role string
	e := q.QueryRow(ctx, `SELECT m.role FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id WHERE m.workspace_id::text=$1 AND p.id::text=$2 AND m.user_id::text=$3 AND m.disabled_at IS NULL`, scope.WorkspaceID, scope.ProjectID, scope.ActorID).Scan(&role)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if e != nil || role != "owner" && role != "editor" && role != "reviewer" && role != "viewer" {
		return &RuntimeError{"AUTH_REVOKED", "当前项目方法读取权限已变化"}
	}
	return nil
}

const authorSkillVersionsCTE = `WITH versions AS (
 SELECT id,version,definition || jsonb_build_object('status',status) AS definition
 FROM runtime_skill_versions WHERE workspace_id=$1 AND project_id=$2
 UNION ALL SELECT value->>'id',value->>'version',value FROM jsonb_array_elements($3::jsonb)
) `

func authorSkillPageInput(scope Scope, skillID, query, cursor string, limit int) (authorSkillCursor, int, error) {
	c := authorSkillCursor{SchemaVersion: 1, WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, SkillID: skillID, Query: query}
	bad := func() (authorSkillCursor, int, error) {
		return c, 0, &RuntimeError{"SKILL_CATALOG_INVALID", "方法目录范围、搜索或分页位置无效"}
	}
	if limit == 0 {
		limit = 30
	}
	if limit < 1 || limit > 50 || len(skillID) > 300 || len(query) > 200 || strings.TrimSpace(query) != query || len(cursor) > 4096 {
		return bad()
	}
	if cursor != "" {
		b, e := base64.RawURLEncoding.DecodeString(cursor)
		var saved authorSkillCursor
		if e != nil || domain.DecodeTextRevisionObjectStrict(b, &saved, []string{"schemaVersion", "workspaceId", "projectId", "skillId", "query", "after"}, nil) != nil || saved.SchemaVersion != 1 || saved.WorkspaceID != scope.WorkspaceID || saved.ProjectID != scope.ProjectID || saved.SkillID != skillID || saved.Query != query || saved.After == "" || len(saved.After) > 300 {
			return bad()
		}
		c = saved
	}
	return c, limit, nil
}

// Identity/version keysets remain stable when created_at ties or a draft is
// saved. They deliberately do not assert that lexical order is latest.
func (r *Repository) AuthorSkillCatalog(ctx context.Context, scope Scope, skillID, query, cursor string, limit int) (AuthorSkillCatalogPage, error) {
	out := AuthorSkillCatalogPage{Sources: []MethodSource{}, Versions: []Skill{}}
	c, limit, e := authorSkillPageInput(scope, skillID, query, cursor, limit)
	if e != nil {
		return out, e
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = authorSkillReadAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if skillID == "" {
		rows, err := tx.Query(ctx, authorSkillVersionsCTE+`SELECT id,(array_agg(definition ORDER BY version COLLATE "C" DESC))[1]->>'title',count(*) FROM versions WHERE ($4='' OR id COLLATE "C">$4 COLLATE "C") AND ($5='' OR id IN (SELECT id FROM versions WHERE strpos(lower(id||' '||coalesce(definition->>'title','')),lower($5))>0)) GROUP BY id ORDER BY id COLLATE "C" LIMIT $6`, scope.WorkspaceID, scope.ProjectID, marshal(BuiltinSkills()), c.After, query, limit+1)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var item MethodSource
			if e = rows.Scan(&item.ID, &item.Title, &item.AvailableVersions); e != nil {
				rows.Close()
				return out, e
			}
			item.SourceNamespace = methodNamespace(item.ID)
			out.Sources = append(out.Sources, item)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
		if len(out.Sources) > limit {
			out.HasMore = true
			out.Sources = out.Sources[:limit]
			c.After = out.Sources[limit-1].ID
		}
	} else {
		rows, err := tx.Query(ctx, authorSkillVersionsCTE+`SELECT definition FROM versions WHERE id=$4 AND ($5='' OR version COLLATE "C">$5 COLLATE "C") AND ($6='' OR strpos(lower(id||' '||coalesce(definition->>'title','')),lower($6))>0) ORDER BY version COLLATE "C" LIMIT $7`, scope.WorkspaceID, scope.ProjectID, marshal(BuiltinSkills()), skillID, c.After, query, limit+1)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var raw []byte
			var item Skill
			if e = rows.Scan(&raw); e != nil {
				rows.Close()
				return out, e
			}
			if e = json.Unmarshal(raw, &item); e != nil {
				rows.Close()
				return out, e
			}
			out.Versions = append(out.Versions, item)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
		if len(out.Versions) > limit {
			out.HasMore = true
			out.Versions = out.Versions[:limit]
			c.After = out.Versions[limit-1].Version
		}
	}
	if out.HasMore {
		out.NextCursor = base64.RawURLEncoding.EncodeToString(marshal(c))
	}
	if e = tx.Commit(ctx); e != nil {
		return AuthorSkillCatalogPage{}, e
	}
	if e = authorSkillReadAuthority(ctx, r.Pool, scope); e != nil {
		return AuthorSkillCatalogPage{}, e
	}
	return out, nil
}

// Exact author read intentionally differs from the published-only Skill()
// resolver. It is never called by Run admission or provider dispatch.
func (r *Repository) AuthorSkillVersion(ctx context.Context, scope Scope, id, version string) (Skill, error) {
	var out Skill
	if id == "" || version == "" || len(id) > 300 || len(version) > 300 {
		return out, &RuntimeError{"SKILL_CATALOG_INVALID", "请选择完整的方法身份和固定版本"}
	}
	if e := authorSkillReadAuthority(ctx, r.Pool, scope); e != nil {
		return out, e
	}
	found := false
	for _, s := range BuiltinSkills() {
		if s.ID == id && s.Version == version {
			out = s
			found = true
			break
		}
	}
	if !found {
		var raw []byte
		var status string
		if e := r.Pool.QueryRow(ctx, `SELECT definition,status FROM runtime_skill_versions WHERE workspace_id=$1 AND project_id=$2 AND id=$3 AND version=$4`, scope.WorkspaceID, scope.ProjectID, id, version).Scan(&raw, &status); e != nil {
			return out, e
		}
		if e := json.Unmarshal(raw, &out); e != nil {
			return Skill{}, e
		}
		if out.ID != id || out.Version != version {
			return Skill{}, &RuntimeError{"SKILL_SOURCE_CONFLICT", "保存的方法身份与版本不一致"}
		}
		out.Status = status
	}
	if e := authorSkillReadAuthority(ctx, r.Pool, scope); e != nil {
		return Skill{}, e
	}
	return out, nil
}
