package data

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

const projectListVersion = "workspace-project-catalog-v2"
const projectListRows = 50000
const projectListBytes = 16 << 20
const projectListTTL = 15 * time.Minute

type projectListMembership struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Role     string `json:"role"`
}
type projectListCursor struct {
	Version    string                  `json:"version"`
	Workspace  string                  `json:"workspace"`
	Actor      string                  `json:"actor"`
	TokenScope string                  `json:"tokenScope"`
	Membership projectListMembership   `json:"membership"`
	Query      domain.ProjectListQuery `json:"query"`
	Digest     string                  `json:"digest"`
	LastID     string                  `json:"lastId"`
	LastName   string                  `json:"lastName"`
	LastUpdate string                  `json:"lastUpdate"`
	IssuedAt   string                  `json:"issuedAt"`
	ExpiresAt  string                  `json:"expiresAt"`
}

func projectListEncode(v projectListCursor) string {
	b, _ := json.Marshal(v)
	return base64.RawURLEncoding.EncodeToString(b)
}
func projectListDecode(raw string) (projectListCursor, error) {
	var v projectListCursor
	invalid := func() (projectListCursor, error) {
		return v, domain.E("invalid_argument", "项目目录游标无效或编码不规范")
	}
	if raw == "" || len(raw) > domain.ProjectListMaxCursorBytes {
		return invalid()
	}
	b, e := base64.RawURLEncoding.Strict().DecodeString(raw)
	if e != nil || !utf8.Valid(b) || base64.RawURLEncoding.EncodeToString(b) != raw {
		return invalid()
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e = d.Decode(&v); e != nil {
		return invalid()
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return invalid()
	}
	canonical, _ := json.Marshal(v)
	if !bytes.Equal(b, canonical) {
		return invalid()
	}
	return v, nil
}
func projectListMember(ctx context.Context, q querier, p Principal) (projectListMembership, error) {
	var v projectListMembership
	e := q.QueryRow(ctx, `SELECT id::text,revision,role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, p.WorkspaceID, p.UserID).Scan(&v.ID, &v.Revision, &v.Role)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, domain.E("forbidden", "项目目录读取权限已失效")
	}
	return v, e
}

// ListProjectsPage holds at most limit+1 Project DTOs. Every page streams the
// full authorized catalog into a bounded digest. Budgets bound returned scan
// bytes/rows and cooperate with a deadline, not physical PostgreSQL work.
func (s *Store) ListProjectsPage(ctx context.Context, p Principal, query domain.ProjectListQuery, rawCursor string) (out domain.ProjectPage, err error) {
	defer func() {
		if err != nil {
			out = domain.ProjectPage{}
			var de *domain.Error
			if !errors.As(err, &de) {
				err = domain.E("project_list_unavailable", "项目目录暂时无法完整读取，请稍后重新读取")
			}
		}
	}()
	query, err = domain.NormalizeProjectListQuery(query)
	if err != nil {
		return out, err
	}
	if !domain.ValidID(p.WorkspaceID) || !domain.ValidID(p.UserID) || (p.TokenScope != "" && p.TokenScope != "read" && p.TokenScope != "write") {
		return out, domain.E("forbidden", "项目目录账号范围无效")
	}
	var cursor projectListCursor
	if rawCursor != "" {
		if cursor, err = projectListDecode(rawCursor); err != nil {
			return out, err
		}
	}
	bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := s.Pool.BeginTx(bounded, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(bounded)
	member, err := projectListMember(bounded, tx, p)
	if err != nil {
		return out, err
	}
	var now time.Time
	if err = tx.QueryRow(bounded, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return out, err
	}
	if rawCursor != "" {
		issued, e1 := time.Parse(time.RFC3339Nano, cursor.IssuedAt)
		expiry, e2 := time.Parse(time.RFC3339Nano, cursor.ExpiresAt)
		_, e3 := time.Parse(time.RFC3339Nano, cursor.LastUpdate)
		if cursor.Version != projectListVersion || cursor.Workspace != p.WorkspaceID || cursor.Actor != p.UserID || cursor.TokenScope != p.TokenScope || cursor.Query != query || !domain.ValidSHA256(cursor.Digest) || !domain.ValidID(cursor.LastID) || e1 != nil || e2 != nil || e3 != nil || issued.After(now) || !expiry.After(now) || expiry.Sub(issued) != projectListTTL {
			return out, domain.E("invalid_argument", "项目目录游标已过期或不属于本账号与查询")
		}
		if cursor.Membership != member {
			return out, domain.E("project_list_changed", "成员状态已变化，请从第一页重新读取项目目录")
		}
	}
	h := sha256.New()
	header, _ := json.Marshal(struct {
		Version                      string
		Actor, Workspace, TokenScope string
		Membership                   projectListMembership
		Query                        domain.ProjectListQuery
	}{projectListVersion, p.UserID, p.WorkspaceID, p.TokenScope, member, query})
	h.Write(header)
	rr, err := tx.Query(bounded, `SELECT to_jsonb(p) FROM projects p WHERE workspace_id=$1 ORDER BY id /* project directory digest */`, p.WorkspaceID)
	if err != nil {
		return out, err
	}
	count, total := 0, 0
	for rr.Next() {
		if err = bounded.Err(); err != nil {
			rr.Close()
			return out, err
		}
		var raw []byte
		if err = rr.Scan(&raw); err != nil {
			rr.Close()
			return out, err
		}
		count++
		total += len(raw)
		if count > projectListRows || total > projectListBytes {
			rr.Close()
			return out, domain.E("project_list_unavailable", "项目目录超过本次完整核对预算，未返回不完整目录")
		}
		var length [8]byte
		binary.BigEndian.PutUint64(length[:], uint64(len(raw)))
		h.Write(length[:])
		h.Write(raw)
	}
	err = rr.Err()
	rr.Close()
	if err != nil {
		return out, err
	}
	digest := hex.EncodeToString(h.Sum(nil))
	if rawCursor != "" && cursor.Digest != digest {
		return out, domain.E("project_list_changed", "项目目录已变化，请从第一页重新读取")
	}
	where := `workspace_id=$1 AND ($2='all' OR ($2='active' AND status<>'archived') OR ($2='archived' AND status='archived')) AND ($3='all' OR kind=$3) AND ($4='' OR strpos(lower(name),lower($4))>0)`
	args := []any{p.WorkspaceID, query.Status, query.Kind, query.Q}
	out = domain.ProjectPage{Scope: domain.ProjectListScope{WorkspaceID: p.WorkspaceID, UserID: p.UserID}, Projects: []domain.Project{}, Query: query, CatalogDigest: digest, CheckedAt: now.UTC().Format(time.RFC3339Nano)}
	if err = tx.QueryRow(bounded, `SELECT count(*) FROM projects WHERE `+where, args...).Scan(&out.MatchedCount); err != nil {
		return out, err
	}
	order := `updated_at DESC,id DESC`
	if query.Sort == "name" {
		order = `name COLLATE "C" ASC,id ASC`
	}
	if rawCursor != "" {
		// Validate the actual last row, so a malformed/tampered key cannot silently
		// use a different order value under an otherwise current digest.
		var exists bool
		if err = tx.QueryRow(bounded, `SELECT EXISTS(SELECT 1 FROM projects WHERE `+where+` AND id=$5 AND name=$6 AND updated_at=$7::timestamptz)`, append(args, cursor.LastID, cursor.LastName, cursor.LastUpdate)...).Scan(&exists); err != nil {
			return out, err
		}
		if !exists {
			return out, domain.E("invalid_argument", "项目目录游标末项与当前查询不一致")
		}
		if query.Sort == "name" {
			where += ` AND (name COLLATE "C",id)>($5::text COLLATE "C",$6::uuid)`
			args = append(args, cursor.LastName, cursor.LastID)
		} else {
			where += ` AND (updated_at,id)<($5::timestamptz,$6::uuid)`
			args = append(args, cursor.LastUpdate, cursor.LastID)
		}
	}
	// Limit is validated as an integer and remains a bound parameter.
	limitPosition := "$5"
	if len(args) == 6 {
		limitPosition = "$7"
	}
	args = append(args, query.Limit+1)
	rr, err = tx.Query(bounded, `SELECT to_jsonb(p) FROM projects p WHERE `+where+` ORDER BY `+order+` LIMIT `+limitPosition, args...)
	if err != nil {
		return out, err
	}
	for rr.Next() {
		var raw []byte
		if err = rr.Scan(&raw); err != nil {
			rr.Close()
			return out, err
		}
		var row domain.Row
		if err = json.Unmarshal(raw, &row); err != nil {
			rr.Close()
			return out, err
		}
		b, _ := json.Marshal(API(row))
		var project domain.Project
		if err = json.Unmarshal(b, &project); err != nil {
			rr.Close()
			return out, err
		}
		out.Projects = append(out.Projects, project)
	}
	err = rr.Err()
	rr.Close()
	if err != nil {
		return out, err
	}
	out.HasMore = len(out.Projects) > query.Limit
	if out.HasMore {
		out.Projects = out.Projects[:query.Limit]
		last := out.Projects[len(out.Projects)-1]
		issued, expiry := now.UTC().Format(time.RFC3339Nano), now.Add(projectListTTL).UTC().Format(time.RFC3339Nano)
		if rawCursor != "" {
			issued, expiry = cursor.IssuedAt, cursor.ExpiresAt
		}
		next := projectListEncode(projectListCursor{projectListVersion, p.WorkspaceID, p.UserID, p.TokenScope, member, query, digest, last.ID, last.Name, last.UpdatedAt, issued, expiry})
		if len(next) > domain.ProjectListMaxCursorBytes {
			return out, domain.E("project_list_unavailable", "项目目录末项超出游标预算")
		}
		out.NextCursor = &next
	}
	if err = tx.Commit(bounded); err != nil {
		return out, err
	}
	// A new Pool read sees revocation committed after the RepeatableRead snapshot.
	current, err := projectListMember(bounded, s.Pool, p)
	if err != nil {
		return out, err
	}
	if current != member {
		return out, domain.E("project_list_changed", "成员状态已变化，请重新读取项目目录")
	}
	if err = bounded.Err(); err != nil {
		return out, err
	}
	return out, nil
}
