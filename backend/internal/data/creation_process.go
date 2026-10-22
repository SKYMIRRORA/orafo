package data

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/domain"
)

// CreationStep is an allowlisted projection of original durable receipts. It
// never exposes Run goals, prompts, tool arguments, provider results or paths.
type CreationStep struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	SourceID    string    `json:"sourceId"`
	RunID       string    `json:"runId,omitempty"`
	Sequence    int64     `json:"sequence,omitempty"`
	Time        time.Time `json:"time"`
	Title       string    `json:"title"`
	State       string    `json:"state"`
	ObjectIDs   []string  `json:"objectIds"`
	ArtifactIDs []string  `json:"artifactIds"`
	Operation   string    `json:"operation,omitempty"`
	Step        int       `json:"step,omitempty"`
	Detail      string    `json:"detail,omitempty"`
}
type CreationCoverage struct {
	AsOf            time.Time        `json:"asOf"`
	ProjectRevision int64            `json:"projectRevision"`
	CommandCount    int              `json:"commandCount"`
	RunCount        int              `json:"runCount"`
	EventCount      int              `json:"eventCount"`
	AttemptCount    int              `json:"attemptCount"`
	PrivateScope    string           `json:"privateScope"`
	Complete        bool             `json:"complete"`
	Omissions       []string         `json:"omissions"`
	RunSequences    map[string]int64 `json:"runSequences"`
}
type CreationProcessPage struct {
	Items      []CreationStep   `json:"items"`
	NextCursor string           `json:"nextCursor,omitempty"`
	Watermark  CreationCoverage `json:"watermark"`
}
type CreationVersion struct {
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	BranchID        string           `json:"branchId"`
	ProjectRevision int64            `json:"projectRevision"`
	Digest          string           `json:"digest"`
	CreatedAt       time.Time        `json:"createdAt"`
	Coverage        CreationCoverage `json:"coverage"`
	EntryCount      int              `json:"entryCount"`
	AssetCount      int              `json:"assetCount"`
	Snapshot        domain.Snapshot  `json:"-"`
	Items           []CreationStep   `json:"-"`
}
type CreationObject struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Revision int64  `json:"revision"`
}
type CreationAsset struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	MIMEType string `json:"mimeType"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
}
type CreationVersionDetail struct {
	Version CreationVersion  `json:"version"`
	Items   []CreationStep   `json:"items"`
	Objects []CreationObject `json:"objects"`
	Assets  []CreationAsset  `json:"assets"`
}
type SaveCreationVersion struct {
	OperationID      string `json:"operationId"`
	Name             string `json:"name"`
	BranchID         string `json:"branchId"`
	ExpectedRevision int64  `json:"expectedRevision"`
}
type CreationComparison struct {
	LeftID       string   `json:"leftId"`
	RightID      string   `json:"rightId"`
	Added        []string `json:"added"`
	Removed      []string `json:"removed"`
	Changed      []string `json:"changed"`
	ProcessAdded int      `json:"processAdded"`
}

const creationMaxEntries = 50000

func creationHash(v any) string { b, _ := json.Marshal(v); return Hash(string(b)) }
func creationNotFound() error   { return domain.E("not_found", "记录不存在或无权访问") }
func creationConflict() error {
	return domain.E("revision_conflict", "记录或工程版本已改变，请刷新核对后保存")
}

// All callers check current membership inside their own transaction. A cached
// HTTP principal, frozen snapshot or public token never grants current access.
func creationAccess(ctx context.Context, q querier, p Principal, project, branch string, write bool) (string, int64, error) {
	if !domain.ValidID(project) || !domain.ValidID(p.UserID) || !domain.ValidID(p.WorkspaceID) || branch != "" && !domain.ValidID(branch) {
		return "", 0, domain.E("invalid_argument", "工程或方案编号无效")
	}
	var resolved, role string
	var revision int64
	err := q.QueryRow(ctx, `SELECT COALESCE(NULLIF($4,'')::uuid,p.branch_id)::text,p.revision,m.role FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id AND m.user_id=$3 AND m.disabled_at IS NULL JOIN branches b ON b.project_id=p.id AND b.id=COALESCE(NULLIF($4,'')::uuid,p.branch_id) WHERE p.id=$1 AND p.workspace_id=$2`, project, p.WorkspaceID, p.UserID, branch).Scan(&resolved, &revision, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, creationNotFound()
	}
	if err != nil {
		return "", 0, err
	}
	if write && (!editRole(role) || p.TokenScope == "read") {
		return "", 0, domain.E("forbidden", "需要当前编辑权限")
	}
	return resolved, revision, nil
}

func creationTitle(kind string) string {
	switch kind {
	case "entity.create":
		return "创建节点"
	case "entity.update":
		return "修改内容"
	case "entity.delete":
		return "删除节点"
	case "take.select", "speech.adopt", "speech.segment.adopt":
		return "采用候选"
	case "take.clear":
		return "取消采用"
	case "timeline.edit", "clip.upsert", "clip.replaceTake":
		return "编辑时间线"
	case "caption.upsert", "caption.delete":
		return "修改字幕"
	case "clip.audio.fades.set":
		return "调整声音淡入淡出"
	case "reference.bind", "reference.confirm":
		return "保存参考绑定"
	case "run.accepted":
		return "任务已受理"
	case "run.succeeded", "run.completed":
		return "任务完成"
	case "run.failed":
		return "任务未完成"
	case "attempt.started", "attempt.prepared":
		return "模型步骤开始"
	case "attempt.succeeded", "attempt.completed":
		return "模型步骤完成"
	case "attempt.failed":
		return "模型步骤未完成"
	}
	if strings.Contains(kind, "tool") || strings.Contains(kind, "observed") {
		return "工具执行回执"
	}
	if strings.HasPrefix(kind, "run.") {
		return "任务状态记录"
	}
	if strings.HasPrefix(kind, "attempt.") {
		return "模型步骤回执"
	}
	return "保存项目操作"
}
func creationState(kind string) string {
	switch {
	case strings.Contains(kind, "succeeded") || strings.Contains(kind, "completed"):
		return "succeeded"
	case strings.Contains(kind, "failed"):
		return "failed"
	case strings.Contains(kind, "cancelled"):
		return "cancelled"
	case strings.Contains(kind, "waiting_external"):
		return "waiting_external"
	case strings.Contains(kind, "paused"):
		return "paused"
	case strings.Contains(kind, "started") || strings.Contains(kind, "running"):
		return "running"
	case strings.Contains(kind, "accepted"):
		return "queued"
	}
	return "recorded"
}
func creationSafeOperation(kind string) string {
	// Operation names originate from fixed contracts. Unknown names are omitted,
	// not rendered as attacker-controlled event text on a public page.
	if len(kind) > 100 {
		return ""
	}
	for _, c := range kind {
		if c != '.' && c != '_' && c != '-' && !(c >= 'a' && c <= 'z') && !(c >= 'A' && c <= 'Z') && !(c >= '0' && c <= '9') {
			return ""
		}
	}
	return kind
}

func collectCreation(ctx context.Context, q querier, p Principal, project, branch string, revision int64, asOf time.Time) ([]CreationStep, CreationCoverage, error) {
	out := []CreationStep{}
	cov := CreationCoverage{AsOf: asOf, ProjectRevision: revision, PrivateScope: "current-author", Complete: true, Omissions: []string{"仅包含当前作者可访问的运行；未记录的旧步骤不补造", "不包含个人记忆、原始提示词、模型内部思考或供应商凭据"}, RunSequences: map[string]int64{}}
	add := func(v CreationStep) error {
		if len(out) >= creationMaxEntries {
			return domain.E("snapshot_limit", "创作记录超过单次五万条上限，请按方案分开保存；没有返回截断记录")
		}
		if v.ObjectIDs == nil {
			v.ObjectIDs = []string{}
		}
		if v.ArtifactIDs == nil {
			v.ArtifactIDs = []string{}
		}
		out = append(out, v)
		return nil
	}
	rr, e := q.Query(ctx, `SELECT id::text,type,created_at,undone_by IS NOT NULL,changes FROM commands WHERE project_id=$1 AND branch_id=$2 AND created_at<=$3 ORDER BY created_at,id LIMIT 50001`, project, branch, asOf)
	if e != nil {
		return nil, cov, e
	}
	for rr.Next() {
		var id, kind string
		var at time.Time
		var undone bool
		var raw []byte
		if e = rr.Scan(&id, &kind, &at, &undone, &raw); e != nil {
			rr.Close()
			return nil, cov, e
		}
		targets := []string{}
		var changes []domain.Change
		_ = json.Unmarshal(raw, &changes)
		for _, c := range changes {
			if (c.ResourceType == "entity" || c.ResourceType == "entities") && domain.ValidID(c.ResourceID) {
				targets = append(targets, c.ResourceID)
			}
		}
		state := "saved"
		if undone {
			state = "undone"
		}
		if e = add(CreationStep{ID: "command:" + id, Kind: "command", SourceID: id, Time: at, Title: creationTitle(kind), State: state, ObjectIDs: targets, Operation: creationSafeOperation(kind)}); e != nil {
			rr.Close()
			return nil, cov, e
		}
		cov.CommandCount++
	}
	e = rr.Err()
	rr.Close()
	if e != nil {
		return nil, cov, e
	}
	// Do not even select other authors' Run data. Personal/Council/sandbox runs
	// have separate private authority and do not belong in project history.
	runIDs := []string{}
	artifacts := map[string]string{}
	ar, e := q.Query(ctx, `SELECT id::text,id::text FROM assets WHERE project_id=$1 AND workspace_id=$2 UNION ALL SELECT 'take:'||id::text,asset_id::text FROM takes WHERE project_id=$1 AND workspace_id=$2 AND branch_id=$3`, project, p.WorkspaceID, branch)
	if e != nil {
		return nil, cov, e
	}
	for ar.Next() {
		var ref, asset string
		if e = ar.Scan(&ref, &asset); e != nil {
			ar.Close()
			return nil, cov, e
		}
		artifacts[ref] = asset
		artifacts["asset:"+asset] = asset
	}
	e = ar.Err()
	ar.Close()
	if e != nil {
		return nil, cov, e
	}
	runWhere := `r.workspace_id=$1 AND r.project_id=$2 AND r.actor_id=$3 AND r.data#>>'{scope,branchId}'=$4 AND r.created_at<=$5 AND NOT (r.data ?| ARRAY['personalAgent','councilReportId','sandboxInspection'])`
	rr, e = q.Query(ctx, `SELECT r.id,r.state,r.created_at,r.data->>'modality',COALESCE(r.data#>'{scope,objectIds}','[]'::jsonb),COALESCE(r.result->'artifactRefs','[]'::jsonb) FROM runtime_runs r WHERE `+runWhere+` ORDER BY r.created_at,r.id LIMIT 50001`, p.WorkspaceID, project, p.UserID, branch, asOf)
	if e != nil {
		return nil, cov, e
	}
	for rr.Next() {
		var id, state string
		var at time.Time
		var modality *string
		var ids, refsJSON []byte
		if e = rr.Scan(&id, &state, &at, &modality, &ids, &refsJSON); e != nil {
			rr.Close()
			return nil, cov, e
		}
		var targets []string
		_ = json.Unmarshal(ids, &targets)
		var refs []string
		_ = json.Unmarshal(refsJSON, &refs)
		assetIDs := []string{}
		used := map[string]bool{}
		for _, ref := range refs {
			if asset, ok := artifacts[ref]; ok && !used[asset] {
				assetIDs = append(assetIDs, asset)
				used[asset] = true
			}
		}
		title := "创作任务"
		if modality != nil {
			switch *modality {
			case "text":
				title = "文字创作任务"
			case "image":
				title = "图片创作任务"
			case "video":
				title = "视频创作任务"
			case "speech", "audio":
				title = "声音创作任务"
			}
		}
		if e = add(CreationStep{ID: "run:" + id, Kind: "run", SourceID: id, RunID: id, Time: at, Title: title, State: state, ObjectIDs: targets, ArtifactIDs: assetIDs}); e != nil {
			rr.Close()
			return nil, cov, e
		}
		cov.RunCount++
		runIDs = append(runIDs, id)
	}
	e = rr.Err()
	rr.Close()
	if e != nil {
		return nil, cov, e
	}
	rr, e = q.Query(ctx, `SELECT e.event_id,e.run_id,e.seq,e.event_type,e.occurred_at FROM runtime_events e JOIN runtime_runs r ON r.id=e.run_id WHERE `+runWhere+` AND e.occurred_at<=$5 ORDER BY e.occurred_at,e.run_id,e.seq LIMIT 50001`, p.WorkspaceID, project, p.UserID, branch, asOf)
	if e != nil {
		return nil, cov, e
	}
	for rr.Next() {
		var id, run, kind string
		var seq int64
		var at time.Time
		if e = rr.Scan(&id, &run, &seq, &kind, &at); e != nil {
			rr.Close()
			return nil, cov, e
		}
		if e = add(CreationStep{ID: "event:" + id, Kind: "event", SourceID: id, RunID: run, Sequence: seq, Time: at, Title: creationTitle(kind), State: creationState(kind), Operation: creationSafeOperation(kind)}); e != nil {
			rr.Close()
			return nil, cov, e
		}
		cov.EventCount++
		if seq > cov.RunSequences[run] {
			cov.RunSequences[run] = seq
		}
	}
	e = rr.Err()
	rr.Close()
	if e != nil {
		return nil, cov, e
	}
	rr, e = q.Query(ctx, `SELECT a.operation_id,a.run_id,a.step,a.status,a.created_at FROM runtime_attempts a JOIN runtime_runs r ON r.id=a.run_id WHERE `+runWhere+` AND a.created_at<=$5 ORDER BY a.created_at,a.operation_id LIMIT 50001`, p.WorkspaceID, project, p.UserID, branch, asOf)
	if e != nil {
		return nil, cov, e
	}
	for rr.Next() {
		var id, run, state string
		var step int
		var at time.Time
		if e = rr.Scan(&id, &run, &step, &state, &at); e != nil {
			rr.Close()
			return nil, cov, e
		}
		if e = add(CreationStep{ID: "attempt:" + id, Kind: "attempt", SourceID: id, RunID: run, Step: step, Time: at, Title: "模型步骤回执", State: state}); e != nil {
			rr.Close()
			return nil, cov, e
		}
		cov.AttemptCount++
	}
	e = rr.Err()
	rr.Close()
	if e != nil {
		return nil, cov, e
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Time.Equal(out[j].Time) {
			return out[i].ID < out[j].ID
		}
		return out[i].Time.Before(out[j].Time)
	})
	// Cross-Run wall clocks are presentation hints. Original per-Run sequence
	// is authoritative even when timestamps are skewed or backdated.
	eventsByRun := map[string][]CreationStep{}
	for _, item := range out {
		if item.Kind == "event" {
			eventsByRun[item.RunID] = append(eventsByRun[item.RunID], item)
		}
	}
	for _, run := range runIDs {
		events := eventsByRun[run]
		sort.Slice(events, func(i, j int) bool { return events[i].Sequence < events[j].Sequence })
		for i, event := range events {
			if event.Sequence != int64(i+1) {
				cov.Complete = false
				cov.Omissions = append(cov.Omissions, fmt.Sprintf("原任务 %s 的事件序号有缺口，不能称完整回放", run))
				break
			}
		}
		if len(events) == 0 {
			cov.Complete = false
			cov.Omissions = append(cov.Omissions, "原任务 "+run+" 尚无可读取的事件回执")
		}
		eventsByRun[run] = events
	}
	consumed := map[string]int{}
	for i, item := range out {
		if item.Kind == "event" {
			out[i] = eventsByRun[item.RunID][consumed[item.RunID]]
			consumed[item.RunID]++
		}
	}
	return out, cov, nil
}

type creationCursor struct {
	Project  string    `json:"p"`
	Branch   string    `json:"b"`
	Actor    string    `json:"a"`
	Version  string    `json:"v"`
	AsOf     time.Time `json:"t"`
	Digest   string    `json:"d"`
	Offset   int       `json:"o"`
	Limit    int       `json:"l"`
	Revision int64     `json:"r"`
}

func creationEncodeCursor(c creationCursor) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}
func creationDecodeCursor(raw string) (creationCursor, error) {
	var c creationCursor
	if len(raw) > 4096 {
		return c, domain.E("invalid_argument", "分页游标无效")
	}
	b, e := base64.RawURLEncoding.DecodeString(raw)
	if e != nil || json.Unmarshal(b, &c) != nil || c.Offset < 1 || len(c.Digest) != 64 || c.AsOf.IsZero() {
		return c, domain.E("invalid_argument", "分页游标无效")
	}
	return c, nil
}

// Live pages either retain the exact first-read projection or reject a changed
// projection. They never silently insert late records or relabel prior pages.
// Named-version pages are fully immutable, even when original Runs complete.
func (s *Store) CreationProcess(ctx context.Context, p Principal, project, branch, version, cursor string, limit int) (CreationProcessPage, error) {
	result := CreationProcessPage{Items: []CreationStep{}}
	if limit == 0 {
		limit = 50
	}
	if limit < 1 || limit > 100 {
		return result, domain.E("invalid_argument", "每页记录应为1到100条")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return result, e
	}
	defer tx.Rollback(ctx)
	resolved, rev, e := creationAccess(ctx, tx, p, project, branch, false)
	if e != nil {
		return result, e
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT transaction_timestamp()`).Scan(&at); e != nil {
		return result, e
	}
	c := creationCursor{Project: project, Branch: resolved, Actor: p.UserID, Version: version, AsOf: at, Limit: limit, Revision: rev}
	if cursor != "" {
		c, e = creationDecodeCursor(cursor)
		if e != nil {
			return result, e
		}
		if c.Project != project || c.Branch != resolved || c.Actor != p.UserID || c.Version != version || c.Limit != limit {
			return result, domain.E("invalid_argument", "分页范围已改变，请重新读取")
		}
	}
	var items []CreationStep
	var cov CreationCoverage
	if version != "" {
		v, err := creationVersionTx(ctx, tx, p, project, version)
		if err != nil {
			return result, err
		}
		if v.BranchID != resolved {
			return result, creationNotFound()
		}
		items, cov = v.Items, v.Coverage
	} else {
		items, cov, e = collectCreation(ctx, tx, p, project, resolved, c.Revision, c.AsOf)
		if e != nil {
			return result, e
		}
	}
	digest := creationHash(items)
	if c.Digest != "" && c.Digest != digest {
		return result, creationConflict()
	}
	c.Digest = digest
	if c.Offset > len(items) {
		return result, domain.E("invalid_argument", "分页位置无效")
	}
	end := c.Offset + limit
	if end > len(items) {
		end = len(items)
	}
	result.Items = items[c.Offset:end]
	result.Watermark = cov
	if end < len(items) {
		c.Offset = end
		result.NextCursor = creationEncodeCursor(c)
	}
	return result, tx.Commit(ctx)
}

func scanCreationVersion(row pgx.Row) (CreationVersion, error) {
	var v CreationVersion
	var snapshot, process, coverage []byte
	e := row.Scan(&v.ID, &v.Name, &v.BranchID, &v.ProjectRevision, &v.Digest, &v.CreatedAt, &snapshot, &process, &coverage)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, creationNotFound()
	}
	if e != nil {
		return v, e
	}
	if json.Unmarshal(snapshot, &v.Snapshot) != nil || json.Unmarshal(process, &v.Items) != nil || json.Unmarshal(coverage, &v.Coverage) != nil {
		return v, domain.E("dependency_unavailable", "固定版本记录无法解释")
	}
	v.EntryCount = len(v.Items)
	v.AssetCount = len(v.Snapshot.Assets)
	return v, nil
}

const creationVersionColumns = `id::text,name,branch_id::text,project_revision,digest,created_at,snapshot,process,coverage`

func creationVersionTx(ctx context.Context, q querier, p Principal, project, id string) (CreationVersion, error) {
	if !domain.ValidID(id) {
		return CreationVersion{}, domain.E("invalid_argument", "固定版本编号无效")
	}
	return scanCreationVersion(q.QueryRow(ctx, `SELECT `+creationVersionColumns+` FROM creation_versions WHERE id=$1 AND project_id=$2 AND workspace_id=$3 AND actor_id=$4`, id, project, p.WorkspaceID, p.UserID))
}
func creationRetryable(e error) bool {
	var pe *pgconn.PgError
	return errors.As(e, &pe) && (pe.Code == "23505" || pe.Code == "40001")
}
func (s *Store) SaveCreationVersion(ctx context.Context, p Principal, project string, in SaveCreationVersion) (CreationVersion, bool, error) {
	for attempt := 0; attempt < 3; attempt++ {
		v, replayed, e := s.saveCreationVersionOnce(ctx, p, project, in)
		if e == nil || !creationRetryable(e) {
			return v, replayed, e
		}
	}
	return CreationVersion{}, false, creationConflict()
}
func (s *Store) saveCreationVersionOnce(ctx context.Context, p Principal, project string, in SaveCreationVersion) (CreationVersion, bool, error) {
	var empty CreationVersion
	in.Name = strings.TrimSpace(in.Name)
	if !domain.ValidID(in.OperationID) || utf8.RuneCountInString(in.Name) < 1 || utf8.RuneCountInString(in.Name) > 120 || in.ExpectedRevision < 1 {
		return empty, false, domain.E("invalid_argument", "请填写版本名、原请求编号和当前工程修订")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return empty, false, e
	}
	defer tx.Rollback(ctx)
	// The project lock serializes this request with ordinary domain edits.
	if _, e = tx.Exec(ctx, `SELECT 1 FROM projects WHERE id=$1 FOR UPDATE`, project); e != nil {
		return empty, false, e
	}
	branch, rev, e := creationAccess(ctx, tx, p, project, in.BranchID, true)
	if e != nil {
		return empty, false, e
	}
	in.BranchID = branch
	hash := creationHash(in)
	var existingID, oldHash string
	e = tx.QueryRow(ctx, `SELECT id::text,request_hash FROM creation_versions WHERE project_id=$1 AND actor_id=$2 AND operation_id=$3`, project, p.UserID, in.OperationID).Scan(&existingID, &oldHash)
	if e == nil {
		if hash != oldHash {
			return empty, false, domain.E("idempotency_conflict", "同一保存请求不能更换内容")
		}
		v, err := creationVersionTx(ctx, tx, p, project, existingID)
		return v, true, err
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return empty, false, e
	}
	if rev != in.ExpectedRevision {
		return empty, false, creationConflict()
	}
	snap, e := snapshot(ctx, tx, project, branch)
	if e != nil {
		return empty, false, e
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT transaction_timestamp()`).Scan(&at); e != nil {
		return empty, false, e
	}
	items, cov, e := collectCreation(ctx, tx, p, project, branch, rev, at)
	if e != nil {
		return empty, false, e
	}
	snap = creationAuthoringSnapshot(snap)
	cov.Omissions = append(cov.Omissions, "固定工程仅保存创作正文与编辑结构；不保存对话、旧检查点、评审评论、会话及原始工具载荷", "会话删除水位的跨模块同步尚未接入；本版本没有存储对话或工具正文")
	// Snapshot, states, attempts and watermarks are captured in this same MVCC
	// snapshot. No later read of the live Run/Attempt supplies historical state.
	v := CreationVersion{ID: domain.ID(), Name: in.Name, BranchID: branch, ProjectRevision: rev, CreatedAt: at, Coverage: cov, Items: items, Snapshot: snap, EntryCount: len(items), AssetCount: len(snap.Assets)}
	v.Digest = creationHash(struct {
		SchemaVersion int              `json:"schemaVersion"`
		Snapshot      domain.Snapshot  `json:"snapshot"`
		Items         []CreationStep   `json:"items"`
		Coverage      CreationCoverage `json:"coverage"`
	}{1, snap, items, cov})
	snapJSON, _ := json.Marshal(snap)
	processJSON, _ := json.Marshal(items)
	covJSON, _ := json.Marshal(cov)
	if len(snapJSON)+len(processJSON) > 32<<20 {
		return empty, false, domain.E("snapshot_limit", "固定版本超过32MiB上限，没有保存截断版本")
	}
	_, e = tx.Exec(ctx, `INSERT INTO creation_versions(id,workspace_id,project_id,branch_id,actor_id,operation_id,name,project_revision,request_hash,digest,snapshot,process,coverage,created_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, v.ID, p.WorkspaceID, project, branch, p.UserID, in.OperationID, in.Name, rev, hash, v.Digest, snapJSON, processJSON, covJSON, at)
	if e != nil {
		return empty, false, e
	}
	return v, false, tx.Commit(ctx)
}
func (s *Store) CreationVersions(ctx context.Context, p Principal, project, branch string) ([]CreationVersion, error) {
	resolved, _, e := creationAccess(ctx, s.Pool, p, project, branch, false)
	if e != nil {
		return nil, e
	}
	rr, e := s.Pool.Query(ctx, `SELECT `+creationVersionColumns+` FROM creation_versions WHERE project_id=$1 AND workspace_id=$2 AND actor_id=$3 AND branch_id=$4 ORDER BY created_at DESC,id LIMIT 201`, project, p.WorkspaceID, p.UserID, resolved)
	if e != nil {
		return nil, e
	}
	defer rr.Close()
	out := []CreationVersion{}
	for rr.Next() {
		v, err := scanCreationVersion(rr)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if len(out) > 200 {
		return nil, domain.E("snapshot_limit", "固定版本超过单次200条上限")
	}
	return out, rr.Err()
}
func (s *Store) CreationVersion(ctx context.Context, p Principal, project, id string) (CreationVersion, error) {
	if _, _, e := creationAccess(ctx, s.Pool, p, project, "", false); e != nil {
		return CreationVersion{}, e
	}
	return creationVersionTx(ctx, s.Pool, p, project, id)
}
func CreationVersionView(v CreationVersion) CreationVersionDetail {
	out := CreationVersionDetail{Version: v, Items: v.Items, Objects: []CreationObject{}, Assets: []CreationAsset{}}
	for _, r := range v.Snapshot.Entities {
		out.Objects = append(out.Objects, CreationObject{domain.String(r, "id"), domain.String(r, "type"), domain.String(r, "title"), int64(domain.Number(r, "revision"))})
	}
	for _, r := range v.Snapshot.Assets {
		out.Assets = append(out.Assets, CreationAsset{domain.String(r, "id"), domain.String(r, "name"), domain.String(r, "mimeType"), int64(domain.Number(r, "size")), domain.String(r, "sha256")})
	}
	return out
}
func (s *Store) CompareCreationVersions(ctx context.Context, p Principal, project, left, right string) (CreationComparison, error) {
	out := CreationComparison{LeftID: left, RightID: right, Added: []string{}, Removed: []string{}, Changed: []string{}}
	a, e := s.CreationVersion(ctx, p, project, left)
	if e != nil {
		return out, e
	}
	b, e := s.CreationVersion(ctx, p, project, right)
	if e != nil {
		return out, e
	}
	if a.BranchID != b.BranchID {
		return out, domain.E("invalid_argument", "请选择同一方案的两个版本")
	}
	index := func(v domain.Snapshot) map[string]string {
		out := map[string]string{}
		for _, rs := range [][]domain.Row{v.Entities, v.Takes, v.Clips, v.Captions, v.Tracks, v.Relations, v.BoardItems} {
			for _, r := range rs {
				id := domain.String(r, "id")
				if id != "" {
					out[id] = creationHash(r)
				}
			}
		}
		return out
	}
	aa, bb := index(a.Snapshot), index(b.Snapshot)
	for id, hash := range aa {
		next, ok := bb[id]
		if !ok {
			out.Removed = append(out.Removed, id)
		} else if next != hash {
			out.Changed = append(out.Changed, id)
		}
	}
	for id := range bb {
		if _, ok := aa[id]; !ok {
			out.Added = append(out.Added, id)
		}
	}
	sort.Strings(out.Added)
	sort.Strings(out.Removed)
	sort.Strings(out.Changed)
	known := map[string]bool{}
	for _, r := range a.Items {
		known[r.ID] = true
	}
	for _, r := range b.Items {
		if !known[r.ID] {
			out.ProcessAdded++
		}
	}
	return out, nil
}

// CreationVersionCopy copies only the frozen authoring graph. ImportProject
// remaps identities; historical receipts are evidence, never new dispatches.
func (s *Store) CopyCreationVersion(ctx context.Context, p Principal, project, id, operation, name string) (ImportResult, error) {
	var empty ImportResult
	if !domain.ValidID(operation) || strings.TrimSpace(name) == "" {
		return empty, domain.E("invalid_argument", "复制需要原请求编号和新工程名")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT 1 FROM projects WHERE id=$1 FOR SHARE`, project); e != nil {
		return empty, e
	}
	if _, _, e := creationAccess(ctx, tx, p, project, "", true); e != nil {
		return empty, e
	}
	v, e := creationVersionTx(ctx, tx, p, project, id)
	if e != nil {
		return empty, e
	}
	v.Snapshot = creationAuthoringSnapshot(v.Snapshot)
	prepared := map[string]domain.Row{}
	for _, a := range v.Snapshot.Assets {
		aid := domain.String(a, "id")
		var raw []byte
		if e = tx.QueryRow(ctx, `SELECT to_jsonb(a) FROM assets a WHERE id=$1 AND project_id=$2 AND workspace_id=$3 AND sha256=$4 AND size=$5 FOR SHARE`, aid, project, p.WorkspaceID, a["sha256"], a["size"]).Scan(&raw); e != nil {
			return empty, domain.E("source_stale", "固定版本原件已不可用；没有复制或启动运行")
		}
		var r domain.Row
		_ = json.Unmarshal(raw, &r)
		prepared[aid] = r
	}
	audit, _ := json.Marshal(domain.Row{"creationVersionId": id, "creationVersionDigest": v.Digest, "process": v.Items, "coverage": v.Coverage, "attribution": "Historical evidence only; imported project does not resume original Runs."})
	return s.ImportProject(ctx, p, operation, creationHash(domain.Row{"versionId": id, "digest": v.Digest, "name": name}), name, v.Snapshot, prepared, audit)
}
