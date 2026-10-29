package data

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/data/sqlc"
	"orafo/internal/domain"
)

type Principal struct {
	UserID      string
	WorkspaceID string
	Role        string
	TokenScope  string
}
type Store struct {
	Pool                   *pgxpool.Pool
	MediaCandidateVerifier func(context.Context, domain.Row) error
}

func Open(ctx context.Context, url string) (*Store, error) {
	p, e := pgxpool.New(ctx, url)
	if e != nil {
		return nil, e
	}
	if e = p.Ping(ctx); e != nil {
		p.Close()
		return nil, e
	}
	return &Store{Pool: p}, nil
}

// Migrate applies every *.sql file in dir. The ledger key is the full base
// filename (filepath.Base), never the numeric prefix alone. sort.Strings order
// is lexicographic on that full name. See migrations/README.md and
// knownMigrationAliases for numbering and rename rules.
func (s *Store) Migrate(ctx context.Context, dir string) error {
	if e := s.ensureMigrationLedger(ctx); e != nil {
		return e
	}
	files, e := filepath.Glob(filepath.Join(dir, "*.sql"))
	if e != nil {
		return e
	}
	sort.Strings(files)
	if e = s.reconcileKnownMigrationAliases(ctx, files); e != nil {
		return e
	}
	for _, f := range files {
		if e = s.applyMigrationFile(ctx, f); e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) ensureMigrationLedger(ctx context.Context) error {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(84722341)`); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations(version text PRIMARY KEY,applied_at timestamptz NOT NULL DEFAULT now(),checksum text)`); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `ALTER TABLE schema_migrations ADD COLUMN IF NOT EXISTS checksum text`); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (s *Store) applyMigrationFile(ctx context.Context, path string) error {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(84722341)`); e != nil {
		return e
	}
	body, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	name := filepath.Base(path)
	sum := migrationChecksum(body)
	var recorded *string
	e = tx.QueryRow(ctx, `SELECT checksum FROM schema_migrations WHERE version=$1`, name).Scan(&recorded)
	applied := e == nil
	if errors.Is(e, pgx.ErrNoRows) {
		applied = false
		e = nil
	}
	if e != nil {
		return e
	}
	hasChecksum := recorded != nil
	current := ""
	if hasChecksum {
		current = *recorded
	}
	decision, e := decideMigration(applied, hasChecksum, current, sum)
	if e != nil {
		return fmt.Errorf("迁移 %s 已执行过，文件内容和当时不一致，已停止后续迁移: %w", name, e)
	}
	switch decision {
	case migrationSkip:
		return nil
	case migrationBaseline:
		tag, err := tx.Exec(ctx, `UPDATE schema_migrations SET checksum=$2 WHERE version=$1 AND checksum IS NULL`, name, sum)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return fmt.Errorf("迁移 %s 的校验记录没有写上", name)
		}
	case migrationApply:
		if _, e = tx.Exec(ctx, string(body)); e != nil {
			return fmt.Errorf("migration %s: %w", path, e)
		}
		if _, e = tx.Exec(ctx, `INSERT INTO schema_migrations(version,checksum) VALUES($1,$2)`, name, sum); e != nil {
			return e
		}
	default:
		return fmt.Errorf("迁移 %s 的处理无法确定", name)
	}
	return tx.Commit(ctx)
}
func (s *Store) CheckProject(ctx context.Context, p Principal, id string) error {
	var exists bool
	e := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id WHERE p.id=$1 AND p.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL)`, id, p.WorkspaceID, p.UserID).Scan(&exists)
	if e != nil {
		return e
	}
	if !exists {
		return domain.E("not_found", "项目不存在或无权访问")
	}
	return nil
}
func Hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func camel(s string) string {
	p := strings.Split(s, "_")
	for i := 1; i < len(p); i++ {
		if p[i] != "" {
			p[i] = strings.ToUpper(p[i][:1]) + p[i][1:]
		}
	}
	return strings.Join(p, "")
}
func snake(s string) string {
	var b strings.Builder
	for _, c := range s {
		if c >= 'A' && c <= 'Z' {
			b.WriteByte('_')
			b.WriteRune(c + 32)
		} else {
			b.WriteRune(c)
		}
	}
	return b.String()
}
func API(r domain.Row) domain.Row {
	o := domain.Row{}
	for k, v := range r {
		if (k == "visual" || k == "audio_fades" || k == "picture_motion" || k == "graphic") && v == nil {
			continue // Preserve the API representation of pre-visual clip snapshots.
		}
		if k == "storage_key" || k == "password_hash" {
			continue
		}
		o[camel(k)] = v
	}
	if _, ok := r["storage_key"]; ok {
		o["url"] = "/api/v1/assets/" + domain.String(r, "id") + "/file"
	}
	if v, ok := o["sortOrder"]; ok {
		o["order"] = v
	}
	return o
}

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func rows(ctx context.Context, q querier, sql string, args ...any) ([]domain.Row, error) {
	r, e := q.Query(ctx, sql, args...)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	out := []domain.Row{}
	for r.Next() {
		var b []byte
		if e = r.Scan(&b); e != nil {
			return nil, e
		}
		v := domain.Row{}
		if e = json.Unmarshal(b, &v); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, r.Err()
}
func one(ctx context.Context, q querier, table, id, projectID string, lock bool) (domain.Row, error) {
	sql := "SELECT to_jsonb(t) FROM " + table + " t WHERE id=$1 AND project_id=$2"
	if table == "projects" {
		sql = "SELECT to_jsonb(t) FROM projects t WHERE id=$1 AND id=$2"
	}
	if lock {
		sql += " FOR UPDATE"
	}
	var b []byte
	e := q.QueryRow(ctx, sql, id, projectID).Scan(&b)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "对象不存在或超出项目范围")
	}
	if e != nil {
		return nil, e
	}
	v := domain.Row{}
	e = json.Unmarshal(b, &v)
	return v, e
}
func (s *Store) ListProjects(ctx context.Context, p Principal) ([]domain.Project, error) {
	rr, e := rows(ctx, s.Pool, `SELECT to_jsonb(p) FROM projects p WHERE workspace_id=$1 ORDER BY updated_at DESC LIMIT 100`, p.WorkspaceID)
	if e != nil {
		return nil, e
	}
	out := []domain.Project{}
	for _, r := range rr {
		var v domain.Project
		b, _ := json.Marshal(API(r))
		json.Unmarshal(b, &v)
		out = append(out, v)
	}
	return out, nil
}
func (s *Store) Snapshot(ctx context.Context, p Principal, id string) (domain.Snapshot, error) {
	return s.SnapshotBranch(ctx, p, id, "")
}
func (s *Store) SnapshotBranch(ctx context.Context, p Principal, id, branchID string) (domain.Snapshot, error) {
	if e := s.CheckProject(ctx, p, id); e != nil {
		return domain.Snapshot{}, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return domain.Snapshot{}, e
	}
	defer tx.Rollback(ctx)
	v, e := snapshot(ctx, tx, id, branchID)
	if e == nil {
		e = tx.Commit(ctx)
	}
	return v, e
}

type snapshotQuery struct {
	table       string
	projectWide bool
	out         *[]domain.Row
}

func bindSnapshotTables(v *domain.Snapshot) ([]snapshotQuery, error) {
	dest := map[string]*[]domain.Row{
		"project_brand_kit_pins":     &v.BrandKitPins,
		"creative_entities":          &v.Entities,
		"board_items":                &v.BoardItems,
		"relations":                  &v.Relations,
		"reference_bindings":         &v.ReferenceBindings,
		"paper_edits":                &v.PaperEdits,
		"transcripts":                &v.Transcripts,
		"script_documents":           &v.Scripts,
		"assets":                     &v.Assets,
		"takes":                      &v.Takes,
		"tracks":                     &v.Tracks,
		"clips":                      &v.Clips,
		"captions":                   &v.Captions,
		"review_comments":            &v.Comments,
		"checkpoints":                &v.Checkpoints,
		"constraints":                &v.Constraints,
		"review_rounds":              &v.Reviews,
		"asset_metadata":             &v.AssetMetadata,
		"brand_kits":                 &v.BrandKits,
		"brand_kit_revisions":        &v.BrandKitRevisions,
		"speech_documents":           &v.SpeechDocuments,
		"pronunciation_dictionaries": &v.PronunciationDictionaries,
		"creative_collections":       &v.Collections,
		"entity_detail_documents":    &v.EntityDetailDocuments,
		"entity_detail_versions":     &v.EntityDetailVersions,
		"entity_detail_decisions":    &v.EntityDetailDecisions,
	}
	if len(dest) != len(snapshotDocumentTables) {
		return nil, fmt.Errorf("快照绑定和工程目录数量不一致")
	}
	out := make([]snapshotQuery, 0, len(snapshotDocumentTables))
	for _, spec := range snapshotDocumentTables {
		rowsOut := dest[spec.Name]
		if rowsOut == nil {
			return nil, fmt.Errorf("快照表 %s 没有对应字段", spec.Name)
		}
		out = append(out, snapshotQuery{table: spec.Name, projectWide: spec.ProjectWide, out: rowsOut})
	}
	return out, nil
}
func snapshot(ctx context.Context, q querier, id string, branchIDs ...string) (domain.Snapshot, error) {
	return snapshotWithUseRecords(ctx, q, id, true, branchIDs...)
}

// Lifecycle records a past provided fact from the technical basis, even when a
// policy cannot currently be read. Its separate currentUseCheck must then say
// unavailable. Export, freeze, and every ordinary snapshot remain strict.
func snapshotLifecycleBasis(ctx context.Context, q querier, project, branch string) (domain.Snapshot, error) {
	return snapshotWithUseRecords(ctx, q, project, false, branch)
}

func snapshotWithUseRecords(ctx context.Context, q querier, id string, includeUseRecords bool, branchIDs ...string) (domain.Snapshot, error) {
	v := domain.Snapshot{}
	var b []byte
	e := q.QueryRow(ctx, `SELECT to_jsonb(p) FROM projects p WHERE id=$1`, id).Scan(&b)
	if e != nil {
		return v, e
	}
	r := domain.Row{}
	json.Unmarshal(b, &r)
	branchID := domain.String(r, "branch_id")
	if len(branchIDs) > 0 && branchIDs[0] != "" {
		branchID = branchIDs[0]
	}
	branch, e := branchRow(ctx, q, id, branchID)
	if e != nil {
		return v, e
	}
	r = branchContext(r, branch)
	bb, _ := json.Marshal(API(r))
	json.Unmarshal(bb, &v.Project)
	queries, e := bindSnapshotTables(&v)
	if e != nil {
		return v, e
	}
	for _, t := range queries {
		filter := " WHERE project_id=$1 AND branch_id=$2"
		args := []any{id, branchID}
		if t.projectWide {
			filter = " WHERE project_id=$1"
			args = []any{id}
		}
		rr, err := rows(ctx, q, "SELECT to_jsonb(t) - 'snapshot' FROM "+t.table+" t"+filter+" ORDER BY id LIMIT 5001", args...)
		if err != nil {
			return v, err
		}
		if len(rr) > 5000 {
			return v, domain.E("snapshot_limit", "此项目的 "+t.table+" 超过当前快照 5000 条上限，请分拆项目后继续；未返回截断快照")
		}
		*t.out = []domain.Row{}
		for _, r := range rr {
			*t.out = append(*t.out, API(r))
		}
	}
	singletons := map[string]*domain.Row{"briefs": &v.Brief, "timelines": &v.Timeline}
	if len(singletons) != len(snapshotSingletons) {
		return v, fmt.Errorf("工程单行目录和快照字段不一致")
	}
	for _, name := range snapshotSingletons {
		dest := singletons[name]
		if dest == nil {
			return v, fmt.Errorf("工程单行 %s 没有对应字段", name)
		}
		rr, err := rows(ctx, q, "SELECT to_jsonb(t) FROM "+name+" t WHERE project_id=$1 AND branch_id=$2 LIMIT 1", id, branchID)
		if err != nil {
			return v, err
		}
		if len(rr) > 0 {
			*dest = API(rr[0])
		}
	}
	rr, e := rows(ctx, q, `SELECT jsonb_build_object('commandId',id,'branchId',branch_id,'type',type,'actorId',actor_id,'createdAt',created_at,'undoneBy',undone_by,'changes',changes) FROM commands WHERE project_id=$1 AND branch_id=$2 AND type<>'story.series.save' ORDER BY created_at DESC LIMIT 50`, id, branchID)
	v.History = rr
	for _, script := range v.Scripts {
		d, err := decodeScript(fromAPI(script))
		if err != nil {
			return v, err
		}
		script["coverageStates"] = domain.ScriptCoverageStates(d, v.Entities, v.Takes, v.Assets)
	}
	if e != nil {
		return v, e
	}
	if includeUseRecords {
		v.AssetUseRecords, e = LoadAssetUseRecords(ctx, q, Principal{WorkspaceID: v.Project.WorkspaceID}, id, assetUseIdentities(v.Assets), false)
	}
	if e == nil {
		e = appendNovelEpisodeSnapshot(ctx, q, &v, branchID, includeUseRecords)
	}
	return v, e
}
func (s *Store) CreateProject(ctx context.Context, p Principal, name, kind, description string) (domain.Project, error) {
	return s.CreateProjectOperation(ctx, p, name, kind, description, domain.ID())
}
func (s *Store) CreateProjectOperation(ctx context.Context, p Principal, name, kind, description, operationID string) (domain.Project, error) {
	if e := projectCreationPrincipal(p, true); e != nil {
		return domain.Project{}, e
	}
	if e := ValidateProjectCreationOperation(operationID); e != nil {
		return domain.Project{}, e
	}
	request, e := normalizeProjectCreation(name, kind, description)
	if e != nil {
		return domain.Project{}, e
	}
	name = request.Name
	commandID := projectCreationCommandID(p, operationID)
	id := uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":project")).String()
	branch := uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":branch")).String()
	board := uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":board")).String()
	timeline := uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":timeline")).String()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return domain.Project{}, e
	}
	defer tx.Rollback(ctx)
	var currentRole string
	if e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&currentRole); e != nil || !editRole(currentRole) {
		return domain.Project{}, domain.E("forbidden", "当前成员没有项目创建权限")
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, canonicalCommandLockID(commandID)); e != nil {
		return domain.Project{}, e
	}
	if e = textRevisionIDAvailable(ctx, tx, commandID); e != nil {
		return domain.Project{}, e
	}
	requestBytes, _ := json.Marshal(domain.Row{"name": name, "kind": kind, "description": description})
	fingerprint := Hash(string(requestBytes))
	var previousHash, previousProject, previousBranch string
	var previousPayload, previousChanges []byte
	e = tx.QueryRow(ctx, `SELECT request_hash,project_id,branch_id,payload,changes FROM commands WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 AND type='project.create' AND correlation_id=$4`, commandID, p.WorkspaceID, p.UserID, operationID).Scan(&previousHash, &previousProject, &previousBranch, &previousPayload, &previousChanges)
	if e == nil {
		if previousHash != fingerprint {
			return domain.Project{}, domain.E("idempotency_conflict", "项目创建幂等键已用于其他内容")
		}
		receipt, err := decodeProjectCreationReceipt(p, operationID, previousProject, previousBranch, previousHash, previousPayload, previousChanges)
		return receipt.Project, err
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return domain.Project{}, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO projects(id,workspace_id,branch_id,board_id,timeline_id,name,kind,description) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, p.WorkspaceID, branch, board, timeline, name, kind, description)
	if e != nil {
		return domain.Project{}, e
	}
	for _, entry := range []struct {
		q string
		a []any
	}{{`INSERT INTO branches(id,project_id,workspace_id,name,board_id,timeline_id) VALUES($1,$2,$3,'主方案',$4,$5)`, []any{branch, id, p.WorkspaceID, board, timeline}}, {`INSERT INTO briefs(id,workspace_id,project_id,branch_id,goal) VALUES($1,$2,$3,$4,$5)`, []any{domain.ID(), p.WorkspaceID, id, branch, description}}, {`INSERT INTO boards(id,workspace_id,project_id,branch_id,name) VALUES($1,$2,$3,$4,'创作画布')`, []any{board, p.WorkspaceID, id, branch}}, {`INSERT INTO timelines(id,workspace_id,project_id,branch_id,name) VALUES($1,$2,$3,$4,'主时间线')`, []any{timeline, p.WorkspaceID, id, branch}}} {
		if _, e = tx.Exec(ctx, entry.q, entry.a...); e != nil {
			return domain.Project{}, e
		}
	}
	trackIDs := map[string]string{}
	for i, k := range []string{"video", "audio", "caption"} {
		trackIDs[k] = uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":track:"+k)).String()
		_, e = tx.Exec(ctx, `INSERT INTO tracks(id,workspace_id,project_id,branch_id,timeline_id,name,kind,sort_order) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, trackIDs[k], p.WorkspaceID, id, branch, timeline, []string{"画面", "声音", "字幕"}[i], k, i)
		if e != nil {
			return domain.Project{}, e
		}
	}
	var projectBytes []byte
	if e = tx.QueryRow(ctx, `SELECT to_jsonb(p) FROM projects p WHERE id=$1`, id).Scan(&projectBytes); e != nil {
		return domain.Project{}, e
	}
	projectRow := domain.Row{}
	json.Unmarshal(projectBytes, &projectRow)
	changes := []domain.Change{{ResourceType: "project", ResourceID: id, After: projectRow, Fields: []string{"*"}}}
	initial := &commandTx{ctx: ctx, tx: tx, p: p, c: domain.Command{CommandID: commandID, WorkspaceID: p.WorkspaceID, ProjectID: id, BranchID: branch}, project: projectRow, changes: []domain.Change{}, revisions: map[string]int64{id: 1}}
	if e = initial.initializeTemplate(kind, trackIDs); e != nil {
		return domain.Project{}, e
	}
	changes = append(changes, initial.changes...)
	changesBytes, _ := json.Marshal(changes)
	eventBytes, _ := json.Marshal(domain.Row{"commandId": commandID, "type": "project.create", "projectRevision": 1, "changes": changes})
	var eventID int64
	if e = tx.QueryRow(ctx, `INSERT INTO domain_events(id,workspace_id,project_id,command_id,type,payload) VALUES($1,$2,$3,$4,'project.create',$5) RETURNING seq`, domain.ID(), p.WorkspaceID, id, commandID, eventBytes).Scan(&eventID); e != nil {
		return domain.Project{}, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO outbox(event_seq) VALUES($1)`, eventID); e != nil {
		return domain.Project{}, e
	}
	resultBytes, _ := json.Marshal(domain.Result{CommandID: commandID, ProjectRevision: 1, Changes: changes, Revisions: initial.revisions, EventID: eventID})
	if _, e = tx.Exec(ctx, `INSERT INTO commands(id,workspace_id,project_id,branch_id,actor_id,type,request_hash,payload,result,changes,correlation_id) VALUES($1,$2,$3,$4,$5,'project.create',$6,$7,$8,$9,$10)`, commandID, p.WorkspaceID, id, branch, p.UserID, fingerprint, requestBytes, resultBytes, changesBytes, operationID); e != nil {
		return domain.Project{}, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO entity_revisions(id,workspace_id,project_id,resource_id,resource_type,revision,command_id,snapshot) VALUES($1,$2,$3,$3,'project',1,$4,$5)`, domain.ID(), p.WorkspaceID, id, commandID, projectBytes); e != nil {
		return domain.Project{}, e
	}
	original, e := originalCreatedProject(projectRow)
	if e != nil {
		return domain.Project{}, e
	}
	if e = recordCreativeToolCreationIntent(ctx, tx, p, operationID, id, branch); e != nil {
		return domain.Project{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return domain.Project{}, e
	}
	return original, nil
}
func (s *Store) Asset(ctx context.Context, p Principal, id string) (domain.Row, error) {
	var b []byte
	e := s.Pool.QueryRow(ctx, `SELECT to_jsonb(a) FROM assets a JOIN memberships m ON m.workspace_id=a.workspace_id WHERE a.id=$1 AND a.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL`, id, p.WorkspaceID, p.UserID).Scan(&b)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "素材不存在或无权访问")
	}
	if e != nil {
		return nil, e
	}
	r := domain.Row{}
	json.Unmarshal(b, &r)
	return r, nil
}
func Now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func (s *Store) Take(ctx context.Context, p Principal, id string) (domain.Row, error) {
	var b []byte
	if e := s.Pool.QueryRow(ctx, `SELECT to_jsonb(t) FROM takes t JOIN memberships m ON m.workspace_id=t.workspace_id WHERE t.id=$1 AND t.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL`, id, p.WorkspaceID, p.UserID).Scan(&b); e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return nil, domain.E("not_found", "Take 不存在或无权访问")
		}
		return nil, e
	}
	r := domain.Row{}
	e := json.Unmarshal(b, &r)
	return r, e
}

func (s *Store) Events(ctx context.Context, projectID string, cursor int64) ([]sqlc.ProjectEventsRow, error) {
	id, e := uuid.Parse(projectID)
	if e != nil {
		return nil, domain.E("invalid_argument", "项目 ID 必须为 UUID")
	}
	events, err := sqlc.New(s.Pool).ProjectEvents(ctx, sqlc.ProjectEventsParams{ProjectID: pgtype.UUID{Bytes: id, Valid: true}, Seq: cursor})
	if err != nil {
		return nil, err
	}
	for i := range events {
		events[i].Payload, err = publicProjectEventPayload(events[i].Payload)
		if err != nil {
			return nil, err
		}
	}
	return events, nil
}
