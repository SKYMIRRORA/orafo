package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const ProjectListMaxCursorBytes = 8192

type ProjectListQuery struct {
	Status string `json:"status"`
	Kind   string `json:"kind"`
	Q      string `json:"q"`
	Sort   string `json:"sort"`
	Limit  int    `json:"limit"`
}

type ProjectPage struct {
	Scope         ProjectListScope `json:"scope"`
	Projects      []Project        `json:"projects"`
	Query         ProjectListQuery `json:"query"`
	NextCursor    *string          `json:"nextCursor"`
	HasMore       bool             `json:"hasMore"`
	CatalogDigest string           `json:"catalogDigest"`
	MatchedCount  int64            `json:"matchedCount"`
	CheckedAt     string           `json:"checkedAt"`
}

// The authenticated principal, never a query parameter. Empty pages still bind
// their authority to the requesting workspace and user.
type ProjectListScope struct {
	WorkspaceID string `json:"workspaceId"`
	UserID      string `json:"userId"`
}

func NormalizeProjectListQuery(v ProjectListQuery) (ProjectListQuery, error) {
	if v.Status == "" {
		v.Status = "all"
	}
	if v.Kind == "" {
		v.Kind = "all"
	}
	if v.Sort == "" {
		v.Sort = "updated"
	}
	if v.Limit == 0 {
		v.Limit = 50
	}
	if !utf8.ValidString(v.Q) {
		return v, E("invalid_argument", "项目名称查询不是有效 UTF-8")
	}
	for _, c := range v.Q {
		if unicode.IsControl(c) {
			return v, E("invalid_argument", "项目名称查询不能包含控制字符")
		}
	}
	v.Q = strings.TrimSpace(v.Q)
	if !oneOf(v.Status, "all", "active", "archived") || !oneOf(v.Kind, "all", "blank", "visual", "narrative", "audio") || !oneOf(v.Sort, "updated", "name") || v.Limit < 1 || v.Limit > 100 || len(v.Q) > 800 || utf8.RuneCountInString(v.Q) > 200 {
		return v, E("invalid_argument", "项目目录筛选、排序、名称或页数无效")
	}
	return v, nil
}
