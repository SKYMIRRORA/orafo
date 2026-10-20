package harness

import (
	"context"
	"encoding/json"
)

type MethodSource struct {
	ID                string `json:"id"`
	Title             string `json:"title"`
	SourceNamespace   string `json:"sourceNamespace"`
	AvailableVersions int    `json:"availableVersions"`
}
type MethodSourcePage struct {
	Sources    []MethodSource `json:"sources"`
	Versions   []Skill        `json:"versions"`
	NextCursor string         `json:"nextCursor"`
}

// Each page is ordered by a stable source identity or explicit version string.
// Page position never means latest, recommended, installed, or enabled.
func (r *Repository) MethodSourcePage(ctx context.Context, scope Scope, skillID, after string) (MethodSourcePage, error) {
	out := MethodSourcePage{Sources: []MethodSource{}, Versions: []Skill{}}
	if len(skillID) > 300 || len(after) > 300 {
		return out, &RuntimeError{"METHOD_CURSOR_INVALID", "方法或版本分页位置无效"}
	}
	const sourceCTE = `WITH versions AS (SELECT id,version,definition || jsonb_build_object('status',status) AS definition FROM runtime_skill_versions WHERE workspace_id=$1 AND project_id=$2 AND status IN ('published','deprecated') UNION ALL SELECT value->>'id',value->>'version',value FROM jsonb_array_elements($3::jsonb)) `
	if skillID == "" {
		rows, e := r.Pool.Query(ctx, sourceCTE+`SELECT id,(array_agg(definition ORDER BY version DESC))[1]->>'title',count(*) FROM versions WHERE ($4='' OR id>$4) GROUP BY id ORDER BY id LIMIT 51`, scope.WorkspaceID, scope.ProjectID, marshal(BuiltinSkills()), after)
		if e != nil {
			return out, e
		}
		defer rows.Close()
		for rows.Next() {
			var s MethodSource
			if e = rows.Scan(&s.ID, &s.Title, &s.AvailableVersions); e != nil {
				return out, e
			}
			s.SourceNamespace = methodNamespace(s.ID)
			out.Sources = append(out.Sources, s)
		}
		if e = rows.Err(); e != nil {
			return out, e
		}
		if len(out.Sources) > 50 {
			out.Sources = out.Sources[:50]
			out.NextCursor = out.Sources[49].ID
		}
	} else {
		rows, e := r.Pool.Query(ctx, sourceCTE+`SELECT definition FROM versions WHERE id=$4 AND ($5='' OR version<$5) ORDER BY version DESC LIMIT 51`, scope.WorkspaceID, scope.ProjectID, marshal(BuiltinSkills()), skillID, after)
		if e != nil {
			return out, e
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			var s Skill
			if e = rows.Scan(&raw); e != nil {
				return out, e
			}
			if e = json.Unmarshal(raw, &s); e != nil {
				return out, e
			}
			out.Versions = append(out.Versions, s)
		}
		if e = rows.Err(); e != nil {
			return out, e
		}
		if len(out.Versions) > 50 {
			out.Versions = out.Versions[:50]
			out.NextCursor = out.Versions[49].Version
		}
	}
	return out, nil
}
