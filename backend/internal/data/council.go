package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type CouncilAgent struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Perspective string `json:"perspective"`
	Challenge   string `json:"challenge"`
	May         string `json:"may,omitempty"`
	MustNot     string `json:"mustNot,omitempty"`
	Deliver     string `json:"deliver,omitempty"`
}

func CouncilRoster() []CouncilAgent {
	seat := func(id, name, perspective, challenge string) CouncilAgent {
		return CouncilAgent{ID: id, Name: name, Perspective: perspective, Challenge: challenge}
	}
	return []CouncilAgent{
		seat("strategist", "战略顾问", "长期价值、目标与资源取舍", "质疑缺乏目标和验证办法的忙碌"),
		seat("empathy", "用户体验顾问", "真实体验、情绪、理解成本与可及性", "质疑把使用困难归咎于用户的判断"),
		seat("engineering", "工程质量顾问", "可靠性、错误、数据与可维护性", "质疑证据不足的完成声明与自动修正"),
		seat("market", "市场与竞品顾问", "市场反馈、替代方案与差异化", "质疑过期来源和没有依据的竞品推断"),
		seat("creative", "创意探索顾问", "新需求、非显然方案与低成本实验", "质疑习惯性保守和只优化现状"),
		seat("redteam", "反方审议员", "反例、失败条件、风险与隐含假设", "独立提出最强反对意见，不为反对而反对"),
		seat("moderator", "综合主持人", "分歧、证据强弱、决策与复验", "保留少数意见，不能把多数同意当事实"),
	}
}

type CouncilConfig struct {
	ExecutionEnabled   bool   `json:"executionEnabled,omitempty"`
	ProductTeamTools   bool   `json:"productTeamTools,omitempty"`
	ObservationVersion int    `json:"observationVersion,omitempty"`
	Enabled            bool   `json:"enabled"`
	AIEnabled          bool   `json:"aiEnabled"`
	DailyHour          int    `json:"dailyHour"`
	Timezone           string `json:"timezone"`
	MaxModelCalls      int    `json:"maxModelCalls"`
	MaxOutputTokens    int    `json:"maxOutputTokens"`
	ProductTeamTier    string `json:"productTeamTier,omitempty"`
	Revision           int64  `json:"revision"`
}
type CouncilConfigInput struct {
	ExecutionEnabled   bool   `json:"executionEnabled,omitempty"`
	ProductTeamTools   bool   `json:"productTeamTools,omitempty"`
	ObservationVersion int    `json:"observationVersion,omitempty"`
	Enabled            bool   `json:"enabled"`
	AIEnabled          bool   `json:"aiEnabled"`
	DailyHour          int    `json:"dailyHour"`
	Timezone           string `json:"timezone"`
	MaxModelCalls      int    `json:"maxModelCalls"`
	MaxOutputTokens    int    `json:"maxOutputTokens"`
	ProductTeamTier    string `json:"productTeamTier,omitempty"`
	ExpectedRevision   int64  `json:"expectedRevision"`
}

func DefaultCouncilConfig() CouncilConfig {
	return CouncilConfig{ObservationVersion: 1, DailyHour: 9, Timezone: "Asia/Singapore", MaxModelCalls: 16, MaxOutputTokens: 1500, Revision: 1}
}

type CouncilSignalInput struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"`
	Title        string `json:"title"`
	Body         string `json:"body"`
	EvidenceType string `json:"evidenceType"`
	SourceLabel  string `json:"sourceLabel"`
	SourceURL    string `json:"sourceUrl,omitempty"`
	ObservedAt   string `json:"observedAt"`
}
type CouncilSignal struct {
	CouncilSignalInput
	CreatedAt string `json:"createdAt"`
}
type CouncilEvidence struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Label      string `json:"label"`
	Detail     string `json:"detail"`
	Source     string `json:"source"`
	ObservedAt string `json:"observedAt"`
}
type CouncilHealth struct {
	Projects    int               `json:"projects"`
	ActiveRuns  int               `json:"activeRuns"`
	FailedRuns  int               `json:"failedRuns"`
	UnknownRuns int               `json:"unknownRuns"`
	ObservedAt  string            `json:"observedAt"`
	Evidence    []CouncilEvidence `json:"evidence"`
	Gaps        []string          `json:"gaps"`
}
type CouncilFinding struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Detail      string   `json:"detail"`
	Severity    string   `json:"severity"`
	EvidenceIDs []string `json:"evidenceIds"`
}
type CouncilDiscussion struct {
	AgentID string `json:"agentId"`
	Phase   string `json:"phase"`
	Text    string `json:"text"`
	RunID   string `json:"runId"`
	State   string `json:"state"`
	Error   string `json:"error,omitempty"`
}
type CouncilAction struct {
	Execution         *CouncilActionExecution  `json:"execution,omitempty"`
	ExecutionAttempts []CouncilActionExecution `json:"executionAttempts,omitempty"`
	ID                string                   `json:"id"`
	Title             string                   `json:"title"`
	Rationale         string                   `json:"rationale"`
	Priority          string                   `json:"priority"`
	Status            string                   `json:"status"`
	Verification      string                   `json:"verification"`
	Revision          int64                    `json:"revision"`
	History           []CouncilActionEvent     `json:"history,omitempty"`
}
type CouncilActionEvent struct {
	From         string `json:"from"`
	To           string `json:"to"`
	Verification string `json:"verification"`
	ActorID      string `json:"actorId"`
	ChangedAt    string `json:"changedAt"`
}
type CouncilActionInput struct {
	Status           string `json:"status"`
	Verification     string `json:"verification"`
	ExpectedRevision int64  `json:"expectedRevision"`
}
type CouncilReport struct {
	CarryoverActions    []CouncilCarryoverAction    `json:"carryoverActions,omitempty"`
	CarryoverCaptured   bool                        `json:"carryoverCaptured,omitempty"`
	DevelopmentAction   *CouncilDevelopmentAction   `json:"developmentAction,omitempty"`
	ObservationVersion  int                         `json:"observationVersion,omitempty"`
	Observations        []CouncilObservationReceipt `json:"observations,omitempty"`
	ID                  string                      `json:"id"`
	Day                 string                      `json:"day"`
	State               string                      `json:"state"`
	Engine              string                      `json:"engine"`
	CreatedAt           string                      `json:"createdAt"`
	UpdatedAt           string                      `json:"updatedAt"`
	Summary             string                      `json:"summary"`
	Config              CouncilConfig               `json:"config"`
	Health              CouncilHealth               `json:"health"`
	Signals             []CouncilSignal             `json:"signals"`
	Findings            []CouncilFinding            `json:"findings"`
	Discussion          []CouncilDiscussion         `json:"discussion"`
	Actions             []CouncilAction             `json:"actions"`
	Gaps                []string                    `json:"gaps"`
	Dissent             []string                    `json:"dissent"`
	Revision            int64                       `json:"revision"`
	ProjectID           string                      `json:"projectId"`
	BranchID            string                      `json:"branchId"`
	LeaseToken          string                      `json:"-"`
	Development         []CouncilEvidence           `json:"development"`
	DevelopmentCaptured bool                        `json:"developmentCaptured"`
	ValidationErrors    []CouncilValidationError    `json:"validationErrors"`
	RepairAuthorization *CouncilRepairAuthorization `json:"repairAuthorization,omitempty"`
	RepairReviews       []CouncilRepairReview       `json:"repairReviews,omitempty"`
	RepairEligibility   *CouncilRepairEligibility   `json:"repairEligibility,omitempty"`
}
type CouncilCapabilities struct {
	ObservationToolsSupported bool `json:"observationToolsSupported"`
	SchedulerSupported        bool `json:"schedulerSupported"`
	AISupported               bool `json:"aiSupported"`
	ExternalMonitoring        bool `json:"externalMonitoring"`
	AutomaticFixes            bool `json:"automaticFixes"`
	PollSeconds               int  `json:"pollSeconds"`
}
// CouncilPermissions mirrors councilAccess for the current principal after a successful read.
// HTTP still requires a developer-allowlisted browser session; bearer access keys never reach this view.
type CouncilPermissions struct {
	Role         string `json:"role"`
	TokenScope   string `json:"tokenScope"`
	CanObserve   bool   `json:"canObserve"`
	CanRun       bool   `json:"canRun"`
	CanAct       bool   `json:"canAct"`
	CanConfigure bool   `json:"canConfigure"`
}

// CouncilPermissionsFor projects the same owner + read-token rules as councilAccess.
// Call only after a successful councilAccess(read); Role is always "owner".
func CouncilPermissionsFor(p Principal) CouncilPermissions {
	write := p.TokenScope != "read"
	return CouncilPermissions{
		Role:         "owner",
		TokenScope:   p.TokenScope,
		CanObserve:   true,
		CanRun:       write,
		CanAct:       write,
		CanConfigure: write,
	}
}

type CouncilOverview struct {
	Tools             []CouncilToolInfo        `json:"tools"`
	Sources           []CouncilExternalSource  `json:"sources"`
	ObservationLimits CouncilObservationLimits `json:"observationLimits"`
	Config            CouncilConfig            `json:"config"`
	Roster            []CouncilAgent           `json:"roster"`
	ProductTeam       []CouncilAgent           `json:"productTeam"`
	Signals           []CouncilSignal          `json:"signals"`
	Reports           []CouncilReport          `json:"reports"`
	Health            CouncilHealth            `json:"health"`
	Capabilities      CouncilCapabilities      `json:"capabilities"`
	Permissions       CouncilPermissions       `json:"permissions"`
}

func councilInvalid(message string) error { return domain.E("invalid_argument", message) }
func councilAccess(ctx context.Context, tx pgx.Tx, p Principal, write bool) error {
	if !domain.ValidID(p.WorkspaceID) || !domain.ValidID(p.UserID) {
		return domain.E("forbidden", "智囊团身份无效")
	}
	var role string
	e := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&role)
	if errors.Is(e, pgx.ErrNoRows) || e == nil && role != "owner" {
		return domain.E("forbidden", "只有当前工作室所有者能使用智囊团")
	}
	if e != nil {
		return e
	}
	if write && p.TokenScope == "read" {
		return domain.E("forbidden", "只读密钥不能修改智囊团")
	}
	return nil
}
func councilConfig(ctx context.Context, tx pgx.Tx, p Principal) (CouncilConfig, error) {
	out := DefaultCouncilConfig()
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT document FROM council_configs WHERE workspace_id=$1`, p.WorkspaceID).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	e = json.Unmarshal(raw, &out)
	if out.ObservationVersion == 0 {
		out.ObservationVersion = 1
	}
	return out, e
}
func validateCouncilConfig(in CouncilConfigInput) error {
	if in.ExecutionEnabled && in.ObservationVersion != 3 {
		return councilInvalid("自主开发仅适用于产品团队版本3")
	}
	if in.ObservationVersion < 0 || in.ObservationVersion > 3 || (in.ObservationVersion == 2 && in.MaxModelCalls < 23) {
		return councilInvalid("观测版本须为1、2或3；v2须明确接纳至少23次模型调用上限")
	}
	callCeiling := 24
	if in.ObservationVersion == 3 {
		if in.ProductTeamTier != "duty" && in.ProductTeamTier != "full" {
			return councilInvalid("产品团队须明确选择值日档或全员档")
		}
		callCeiling = 64
		if in.MaxModelCalls < ProductTeamMinimumCalls(CouncilConfig{ObservationVersion: 3, ProductTeamTier: in.ProductTeamTier, ExecutionEnabled: in.ExecutionEnabled}) {
			return councilInvalid("产品团队只读值日/全员至少21/44次；含自主开发至少27/50次，次数不是积分")
		}
	}
	if in.ExpectedRevision < 1 || in.DailyHour < 0 || in.DailyHour > 23 || in.MaxModelCalls < 14 || in.MaxModelCalls > callCeiling || in.MaxOutputTokens < 256 || in.MaxOutputTokens > 4000 {
		return councilInvalid("时间、修订号或模型预算无效；版本1和2的调用上限是14至24，产品团队最多64，单次输出256至4000 tokens")
	}
	if len(in.Timezone) > 80 {
		return councilInvalid("时区无效")
	}
	if _, e := time.LoadLocation(in.Timezone); e != nil {
		return councilInvalid("请使用有效的IANA时区")
	}
	return nil
}
func (s *Store) UpdateCouncilConfig(ctx context.Context, p Principal, in CouncilConfigInput, now time.Time) (CouncilConfig, error) {
	out := CouncilConfig{}
	if e := validateCouncilConfig(in); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = councilAccess(ctx, tx, p, true); e != nil {
		return out, e
	}
	// A workspace lock also serializes first creation where no config row exists.
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,93210))`, p.WorkspaceID); e != nil {
		return out, e
	}
	old, e := councilConfig(ctx, tx, p)
	if e != nil {
		return out, e
	}
	if old.Revision != in.ExpectedRevision {
		return out, domain.E("conflict", "智囊团设置已改变，请刷新后重试")
	}
	if in.ObservationVersion == 0 {
		in.ObservationVersion = old.ObservationVersion
	}
	if in.ObservationVersion == 2 && in.MaxModelCalls < 23 {
		return out, councilInvalid("v2须明确接纳至少23次模型调用上限")
	}
	tier := ""
	if in.ObservationVersion == 3 {
		tier = in.ProductTeamTier
	}
	out = CouncilConfig{ObservationVersion: in.ObservationVersion, Enabled: in.Enabled, AIEnabled: in.AIEnabled, DailyHour: in.DailyHour, Timezone: in.Timezone, MaxModelCalls: in.MaxModelCalls, MaxOutputTokens: in.MaxOutputTokens, ProductTeamTier: tier, ExecutionEnabled: in.ExecutionEnabled, ProductTeamTools: in.ObservationVersion == 3, Revision: old.Revision + 1}
	raw, _ := json.Marshal(out)
	_, e = tx.Exec(ctx, `INSERT INTO council_configs(workspace_id,actor_id,revision,document,updated_at) VALUES($1,$2,$3,$4,$5) ON CONFLICT(workspace_id) DO UPDATE SET actor_id=$2,revision=$3,document=$4,updated_at=$5`, p.WorkspaceID, p.UserID, out.Revision, raw, now)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func validateCouncilSignal(in CouncilSignalInput, now time.Time) error {
	if !domain.ValidID(in.ID) || !councilOneOf(in.Kind, "requirement", "improvement", "error", "market", "competitor", "correction") || !councilOneOf(in.EvidenceType, "fact", "observation", "inference") {
		return councilInvalid("信号编号、类别或证据类型无效")
	}
	for _, v := range []struct {
		s   string
		max int
	}{{in.Title, 120}, {in.Body, 6000}, {in.SourceLabel, 200}} {
		if strings.TrimSpace(v.s) == "" || utf8.RuneCountInString(v.s) > v.max || !utf8.ValidString(v.s) {
			return councilInvalid("信号标题、内容和来源必填且不能超长")
		}
	}
	if in.SourceURL != "" {
		u, e := url.Parse(in.SourceURL)
		if e != nil || len(in.SourceURL) > 2000 || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return councilInvalid("来源地址须为有效HTTP网页地址")
		}
	}
	observed, e := time.Parse(time.RFC3339Nano, in.ObservedAt)
	if e != nil || observed.After(now.Add(5*time.Minute)) {
		return councilInvalid("观测时间必须有效且不能在未来")
	}
	return nil
}
func councilOneOf(v string, allowed ...string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}
func (s *Store) CreateCouncilSignal(ctx context.Context, p Principal, in CouncilSignalInput, now time.Time) (CouncilSignal, error) {
	out := CouncilSignal{}
	if e := validateCouncilSignal(in, now); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = councilAccess(ctx, tx, p, true); e != nil {
		return out, e
	}
	request, _ := json.Marshal(in)
	digest := Hash(string(request))
	out = CouncilSignal{in, now.UTC().Format(time.RFC3339Nano)}
	raw, _ := json.Marshal(out)
	_, e = tx.Exec(ctx, `INSERT INTO council_signals(id,workspace_id,actor_id,request_digest,document,created_at) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(id) DO NOTHING`, in.ID, p.WorkspaceID, p.UserID, digest, raw, now)
	if e != nil {
		return out, e
	}
	var storedDigest string
	e = tx.QueryRow(ctx, `SELECT document,request_digest FROM council_signals WHERE id=$1 AND workspace_id=$2`, in.ID, p.WorkspaceID).Scan(&raw, &storedDigest)
	if errors.Is(e, pgx.ErrNoRows) || e == nil && storedDigest != digest {
		return out, domain.E("conflict", "信号编号已使用，原记录未改变")
	}
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func councilSignals(ctx context.Context, tx pgx.Tx, p Principal) ([]CouncilSignal, error) {
	out := []CouncilSignal{}
	rows, e := tx.Query(ctx, `SELECT document FROM council_signals WHERE workspace_id=$1 ORDER BY created_at DESC,id DESC LIMIT 100`, p.WorkspaceID)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var v CouncilSignal
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return out, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func councilHealth(ctx context.Context, tx pgx.Tx, p Principal, now time.Time) (CouncilHealth, error) {
	out := CouncilHealth{ObservedAt: now.UTC().Format(time.RFC3339Nano), Evidence: []CouncilEvidence{}, Gaps: []string{"运行计数是数据库状态，不证明作品质量或业务完成。", "业务运行采样不包含源码内容、错误追踪、用户访谈或市场自动采集；工程资料是否连接请核对开发证据与缺口。"}}
	e := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM projects WHERE workspace_id=$1::uuid),(SELECT count(*) FROM runtime_runs WHERE workspace_id=$1::text AND NOT(data ? 'councilReportId') AND state NOT IN('succeeded','failed','cancelled')),(SELECT count(*) FROM runtime_runs WHERE workspace_id=$1::text AND NOT(data ? 'councilReportId') AND state='failed' AND created_at>=$2::timestamptz-interval '24 hours'),(SELECT count(DISTINCT r.id) FROM runtime_runs r JOIN runtime_attempts a ON a.run_id=r.id WHERE r.workspace_id=$1::text AND NOT(r.data ? 'councilReportId') AND a.status='unknown_outcome')`, p.WorkspaceID, now).Scan(&out.Projects, &out.ActiveRuns, &out.FailedRuns, &out.UnknownRuns)
	if e != nil {
		return out, e
	}
	out.Evidence = append(out.Evidence, CouncilEvidence{"health.projects", "fact", "工作室工程记录总数，不代表用户数或市场需求", fmt.Sprint(out.Projects), "database:projects", out.ObservedAt}, CouncilEvidence{"health.active", "fact", "未结束的Runtime任务，含暂停和中断，不代表正在执行", fmt.Sprint(out.ActiveRuns), "database:runtime_runs", out.ObservedAt}, CouncilEvidence{"health.failed", "fact", "过去24小时创建且目前失败的任务；零条不代表健康", fmt.Sprint(out.FailedRuns), "database:runtime_runs", out.ObservedAt}, CouncilEvidence{"health.unknown", "observation", "仅登记为unknown_outcome的任务；零条不代表所有回执已有结论", fmt.Sprint(out.UnknownRuns), "database:runtime_attempts:unknown_outcome", out.ObservedAt})
	return out, nil
}
func (s *Store) CouncilOverview(ctx context.Context, p Principal) (CouncilOverview, error) {
	out := CouncilOverview{Roster: CouncilRoster(), ProductTeam: ProductTeamRoster(), Reports: []CouncilReport{}, Capabilities: CouncilCapabilities{PollSeconds: 30}}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = councilAccess(ctx, tx, p, false); e != nil {
		return out, e
	}
	out.Permissions = CouncilPermissionsFor(p)
	if out.Config, e = councilConfig(ctx, tx, p); e != nil {
		return out, e
	}
	if out.Config.ObservationVersion == 3 {
		day, _ := CouncilDay(out.Config, time.Now())
		out.Roster = ProductTeamSpeakers(out.Config, day)
	}
	if out.Signals, e = councilSignals(ctx, tx, p); e != nil {
		return out, e
	}
	if out.Health, e = councilHealth(ctx, tx, p, time.Now()); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT document FROM council_reports WHERE workspace_id=$1 ORDER BY created_at DESC,id DESC LIMIT 30`, p.WorkspaceID)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var v CouncilReport
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return out, e
		}
		out.Reports = append(out.Reports, v)
	}
	return out, rows.Err()
}
func councilReport(ctx context.Context, tx pgx.Tx, p Principal, id string, lock bool) (CouncilReport, error) {
	out := CouncilReport{}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT document FROM council_reports WHERE workspace_id=$1 AND (id=$2 OR id=(SELECT report_id FROM council_report_requests WHERE workspace_id=$1 AND id=$2))`+suffix, p.WorkspaceID, id).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "报告不存在")
	}
	if e != nil {
		return out, e
	}
	e = json.Unmarshal(raw, &out)
	return out, e
}
func (s *Store) CouncilReport(ctx context.Context, p Principal, id string) (CouncilReport, error) {
	out := CouncilReport{}
	if !domain.ValidID(id) {
		return out, councilInvalid("报告编号无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = councilAccess(ctx, tx, p, false); e != nil {
		return out, e
	}
	return councilReport(ctx, tx, p, id, false)
}

// Claim freezes the observed evidence once. The daily uniqueness prevents
// duplicate paid deliberations across tabs, restarts and scheduler processes.
func (s *Store) ClaimCouncilReport(ctx context.Context, p Principal, id, day, engine string, now time.Time) (CouncilReport, bool, error) {
	out := CouncilReport{}
	if !domain.ValidID(id) || !councilOneOf(engine, "rules", "ai") {
		return out, false, councilInvalid("报告编号或模式无效")
	}
	if _, e := time.Parse("2006-01-02", day); e != nil {
		return out, false, councilInvalid("报告日期无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, false, e
	}
	defer tx.Rollback(ctx)
	if e = councilAccess(ctx, tx, p, true); e != nil {
		return out, false, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,93210))`, p.WorkspaceID); e != nil {
		return out, false, e
	}
	cfg, e := councilConfig(ctx, tx, p)
	if e != nil {
		return out, false, e
	}
	var existing string
	e = tx.QueryRow(ctx, `SELECT id::text FROM council_reports WHERE workspace_id=$1 AND report_day=$2::date AND engine=$3`, p.WorkspaceID, day, engine).Scan(&existing)
	if e == nil {
		out, e = councilReport(ctx, tx, p, existing, true)
		if e != nil {
			return out, false, e
		}
		if e = councilBindRequest(ctx, tx, p, id, existing); e != nil {
			return out, false, e
		}
		token := domain.ID()
		tag, e := tx.Exec(ctx, `UPDATE council_reports SET lease_token=$3,lease_until=$4::timestamptz+interval '120 seconds' WHERE workspace_id=$1 AND id=$2 AND document->>'state'='running' AND (lease_until IS NULL OR lease_until<=$4)`, p.WorkspaceID, existing, token, now)
		if e != nil {
			return out, false, e
		}
		claimed := tag.RowsAffected() == 1
		if claimed {
			out.LeaseToken = token
		}
		return out, claimed, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, false, e
	}
	if engine == "ai" && !cfg.AIEnabled {
		return out, false, domain.E("forbidden", "请先明确开启有预算限制的模型讨论")
	}
	// A reused UUID must never become a new daily operation.
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM council_reports WHERE id=$1)`, id).Scan(&occupied); e != nil {
		return out, false, e
	}
	if occupied {
		return out, false, domain.E("conflict", "报告编号已用于另一份报告")
	}
	health, e := councilHealth(ctx, tx, p, now)
	if e != nil {
		return out, false, e
	}
	signals, e := councilSignals(ctx, tx, p)
	if e != nil {
		return out, false, e
	}
	stamp := now.UTC().Format(time.RFC3339Nano)
	out = CouncilReport{ID: id, Day: day, Engine: engine, State: "running", CreatedAt: stamp, UpdatedAt: stamp, Config: cfg, Health: health, Signals: signals, Findings: []CouncilFinding{}, Discussion: []CouncilDiscussion{}, Actions: []CouncilAction{}, Dissent: []string{}, Development: []CouncilEvidence{}, Gaps: append([]string{}, health.Gaps...), Revision: 1, LeaseToken: domain.ID()}
	out.ObservationVersion = cfg.ObservationVersion
	e = tx.QueryRow(ctx, `SELECT id::text,branch_id::text FROM projects WHERE workspace_id=$1 AND status='active' ORDER BY created_at,id LIMIT 1`, p.WorkspaceID).Scan(&out.ProjectID, &out.BranchID)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, false, e
	}
	raw, _ := json.Marshal(out)
	_, e = tx.Exec(ctx, `INSERT INTO council_reports(id,workspace_id,actor_id,report_day,engine,document,lease_token,lease_until,created_at,updated_at) VALUES($1,$2,$3,$4::date,$5,$6,$8,$7::timestamptz+interval '120 seconds',$7,$7)`, id, p.WorkspaceID, p.UserID, day, engine, raw, now, out.LeaseToken)
	if e != nil {
		return out, false, e
	}
	if e = councilBindRequest(ctx, tx, p, id, out.ID); e != nil {
		return out, false, e
	}
	return out, true, tx.Commit(ctx)
}

func councilBindRequest(ctx context.Context, tx pgx.Tx, p Principal, id, report string) error {
	_, e := tx.Exec(ctx, `INSERT INTO council_report_requests(id,workspace_id,report_id) VALUES($1,$2,$3) ON CONFLICT(id) DO NOTHING`, id, p.WorkspaceID, report)
	if e != nil {
		return e
	}
	var valid bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM council_report_requests WHERE id=$1 AND workspace_id=$2 AND report_id=$3)`, id, p.WorkspaceID, report).Scan(&valid)
	if e != nil {
		return e
	}
	if !valid {
		return domain.E("conflict", "请求编号已绑定另一份报告")
	}
	return nil
}

// Save uses report revision CAS; a delayed engine can never overwrite an
// owner's action disposition or a newer checkpoint.
func (s *Store) SaveCouncilReport(ctx context.Context, p Principal, in CouncilReport) error {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = councilAccess(ctx, tx, p, true); e != nil {
		return e
	}
	old, e := councilReport(ctx, tx, p, in.ID, true)
	if e != nil {
		return e
	}
	if old.Revision != in.Revision || old.Day != in.Day || old.Engine != in.Engine {
		return domain.E("conflict", "报告已更新，请从原记录继续")
	}
	var leaseOK bool
	if !domain.ValidID(in.LeaseToken) {
		return domain.E("conflict", "报告执行租约无效")
	}
	if e = tx.QueryRow(ctx, `SELECT COALESCE(lease_token=$3::uuid AND lease_until>now(),false) FROM council_reports WHERE workspace_id=$1 AND id=$2`, p.WorkspaceID, in.ID, in.LeaseToken).Scan(&leaseOK); e != nil {
		return e
	}
	if !leaseOK {
		return domain.E("conflict", "报告执行租约已改变，请从原记录继续")
	}
	// Frozen inputs and scope stay authoritative even if a model suggests otherwise.
	in.Config = old.Config
	in.ObservationVersion = old.ObservationVersion
	for _, prior := range old.Observations {
		found := false
		before, _ := json.Marshal(prior)
		for _, next := range in.Observations {
			if next.ID == prior.ID {
				after, _ := json.Marshal(next)
				found = string(before) == string(after)
				break
			}
		}
		if !found {
			return domain.E("conflict", "原观测回执不得覆盖或删除")
		}
	}
	in.Health = old.Health
	in.Signals = old.Signals
	in.CreatedAt = old.CreatedAt
	in.ProjectID = old.ProjectID
	in.BranchID = old.BranchID
	in.RepairAuthorization = old.RepairAuthorization
	in.RepairReviews = old.RepairReviews
	in.RepairEligibility = nil
	if old.CarryoverCaptured {
		in.CarryoverActions, in.CarryoverCaptured = old.CarryoverActions, true
	}
	if old.DevelopmentAction != nil {
		before, _ := json.Marshal(old.DevelopmentAction)
		after, _ := json.Marshal(in.DevelopmentAction)
		if string(before) != string(after) {
			return domain.E("conflict", "原开发行动引用不得替换或删除")
		}
	}
	for _, action := range old.Actions {
		if action.Status == "proposed" && action.Revision == 1 && len(action.History) == 0 {
			continue
		}
		before, _ := json.Marshal(old.Actions)
		after, _ := json.Marshal(in.Actions)
		if string(before) != string(after) {
			return domain.E("conflict", "已处置的行动不得被新综合覆盖")
		}
		break
	}
	for _, prior := range old.Discussion {
		if prior.State != "succeeded" || prior.Text == "" {
			continue
		}
		found := false
		for _, next := range in.Discussion {
			if next.RunID == prior.RunID {
				found = next.AgentID == prior.AgentID && next.Phase == prior.Phase && next.State == prior.State && next.Text == prior.Text
				break
			}
		}
		if !found {
			return domain.E("conflict", "原成员意见与无效综合不得覆盖或删除")
		}
	}
	if old.DevelopmentCaptured || len(old.Discussion) > 0 {
		in.Development = old.Development
		in.DevelopmentCaptured = old.DevelopmentCaptured
	}
	in.Revision++
	in.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	raw, e := json.Marshal(in)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE council_reports SET revision=$3,document=$4,updated_at=now(),lease_until=CASE WHEN $5='running' THEN now()+interval '120 seconds' ELSE NULL END,lease_token=CASE WHEN $5='running' THEN lease_token ELSE NULL END WHERE workspace_id=$1 AND id=$2`, p.WorkspaceID, in.ID, in.Revision, raw, in.State)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (s *Store) GenerateCouncilRuleReport(ctx context.Context, p Principal, day string, now time.Time) (CouncilReport, error) {
	return s.GenerateCouncilRuleReportWithID(ctx, p, domain.ID(), day, now)
}
func (s *Store) GenerateCouncilRuleReportWithID(ctx context.Context, p Principal, id, day string, now time.Time) (CouncilReport, error) {
	out, claimed, e := s.ClaimCouncilReport(ctx, p, id, day, "rules", now)
	if e != nil || !claimed {
		return out, e
	}
	return s.CompleteCouncilRuleReport(ctx, p, out, now)
}

// Complete also accepts a caller-captured development snapshot before the
// initial rule report checkpoint. No model statements or debate are fabricated.
func (s *Store) CompleteCouncilRuleReport(ctx context.Context, p Principal, out CouncilReport, now time.Time) (CouncilReport, error) {
	if out.Engine != "rules" {
		return out, councilInvalid("仅规则报告能使用规则巡检完成入口")
	}
	out.Summary = "规则巡检已完成。结论来自已保存信号与数据库状态，没有运行模型讨论。"
	out.State = "succeeded"
	add := func(key, title, detail, severity, priority string, evidence ...string) {
		out.Findings = append(out.Findings, CouncilFinding{key, title, detail, severity, evidence})
		out.Actions = append(out.Actions, CouncilAction{ID: domain.ID(), Title: title, Rationale: detail, Priority: priority, Status: "proposed", Verification: "", Revision: 1})
	}
	if out.Health.UnknownRuns > 0 {
		add("unknown", "先核对未知运行回执", "只查询原任务与原供应商请求，核对结果及扣费后再决定后续动作；不要盲目重派。", "critical", "P0", "health.unknown")
	}
	if out.Health.FailedRuns > 0 {
		add("failed", "复核近24小时失败任务", "按原任务定位失败阶段和影响，保留错误事实；计数本身不能证明同一个缺陷。", "warning", "P1", "health.failed")
	}
	for _, signal := range out.Signals {
		if signal.EvidenceType == "inference" {
			out.Findings = append(out.Findings, CouncilFinding{ID: signal.ID, Title: "待验证假设 · " + signal.Title, Detail: signal.Body, Severity: "info", EvidenceIDs: []string{signal.ID}})
		}
	}
	if len(out.Findings) == 0 {
		out.Findings = append(out.Findings, CouncilFinding{ID: "coverage", Title: "已检查范围内暂无规则触发项", Detail: "不代表没有潜在需求、市场变化或代码缺陷；现有自动观测只覆盖数据库运行状态。", Severity: "info", EvidenceIDs: []string{"health.active", "health.failed", "health.unknown"}})
	}
	if e := s.SaveCouncilReport(ctx, p, out); e != nil {
		return out, e
	}
	return s.CouncilReport(ctx, p, out.ID)
}
func (s *Store) UpdateCouncilAction(ctx context.Context, p Principal, reportID, actionID string, in CouncilActionInput, now time.Time) (CouncilReport, error) {
	out := CouncilReport{}
	if !domain.ValidID(reportID) || !domain.ValidID(actionID) || in.ExpectedRevision < 1 || !councilOneOf(in.Status, "proposed", "accepted", "in_progress", "verified", "rejected", "deferred") || utf8.RuneCountInString(in.Verification) > 4000 {
		return out, councilInvalid("行动编号、状态、修订号或验证内容无效")
	}
	if in.Status == "verified" && strings.TrimSpace(in.Verification) == "" {
		return out, councilInvalid("完成验证必须填写实际验证结果")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = councilAccess(ctx, tx, p, true); e != nil {
		return out, e
	}
	out, e = councilReport(ctx, tx, p, reportID, true)
	if e != nil {
		return out, e
	}
	currentDevelopment := out.State == "running" && out.DevelopmentAction != nil && out.DevelopmentAction.ReportID == out.ID && out.DevelopmentAction.ActionID == actionID
	if out.State != "succeeded" && !currentDevelopment {
		return out, domain.E("conflict", "综合修订尚未完成，行动暂时只读，请等待当前原任务")
	}
	found := false
	for i, a := range out.Actions {
		if a.ID != actionID {
			continue
		}
		found = true
		if out.State == "running" && (a.Execution == nil || a.Execution.ID != out.DevelopmentAction.ExecutionID || !(councilOneOf(in.Status, "deferred", "rejected") || a.Status == "deferred" && in.Status == "accepted")) {
			return out, domain.E("conflict", "当前开发行动仅可暂缓、不采用，或从暂缓恢复原行动")
		}
		if a.Revision != in.ExpectedRevision {
			return out, domain.E("conflict", "行动状态已改变，请刷新")
		}
		if in.Status == "verified" && a.Status != "in_progress" {
			return out, domain.E("conflict", "请先接受并实施行动，再记录验证结果")
		}
		if in.Status == "in_progress" && a.Status != "accepted" {
			return out, domain.E("conflict", "请先接受行动，再开始实施")
		}
		out.Actions[i].Status = in.Status
		out.Actions[i].Verification = in.Verification
		out.Actions[i].Revision++
		out.Actions[i].History = append(out.Actions[i].History, CouncilActionEvent{From: a.Status, To: in.Status, Verification: in.Verification, ActorID: p.UserID, ChangedAt: now.UTC().Format(time.RFC3339Nano)})
	}
	if !found {
		return out, domain.E("not_found", "报告中没有这项行动")
	}
	out.Revision++
	out.UpdatedAt = now.UTC().Format(time.RFC3339Nano)
	raw, _ := json.Marshal(out)
	_, e = tx.Exec(ctx, `UPDATE council_reports SET revision=$3,document=$4,updated_at=$5 WHERE workspace_id=$1 AND id=$2`, p.WorkspaceID, reportID, out.Revision, raw, now)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

func CouncilDay(cfg CouncilConfig, now time.Time) (string, bool) {
	loc, e := time.LoadLocation(cfg.Timezone)
	if e != nil {
		return "", false
	}
	local := now.In(loc)
	return local.Format("2006-01-02"), local.Hour() >= cfg.DailyHour
}
func (s *Store) DueCouncilPrincipals(ctx context.Context, now time.Time) ([]Principal, error) {
	out := []Principal{}
	rows, e := s.Pool.Query(ctx, `SELECT c.workspace_id::text,c.actor_id::text,c.document FROM council_configs c JOIN memberships m ON m.workspace_id=c.workspace_id AND m.user_id=c.actor_id WHERE m.role='owner' AND m.disabled_at IS NULL AND c.document->>'enabled'='true' AND extract(hour FROM ($1::timestamptz AT TIME ZONE (c.document->>'timezone')))>=(c.document->>'dailyHour')::integer AND NOT EXISTS(SELECT 1 FROM council_reports r WHERE r.workspace_id=c.workspace_id AND r.report_day=($1::timestamptz AT TIME ZONE (c.document->>'timezone'))::date AND r.engine=CASE WHEN c.document->>'aiEnabled'='true' THEN 'ai' ELSE 'rules' END) ORDER BY c.updated_at,c.workspace_id LIMIT 100`, now)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var p Principal
		var raw []byte
		var cfg CouncilConfig
		if e = rows.Scan(&p.WorkspaceID, &p.UserID, &raw); e != nil {
			return out, e
		}
		if e = json.Unmarshal(raw, &cfg); e != nil {
			return out, e
		}
		_, due := CouncilDay(cfg, now)
		if due {
			p.Role = "owner"
			out = append(out, p)
		}
	}
	return out, rows.Err()
}

type PendingCouncilReport struct {
	Principal       Principal
	ID, Day, Engine string
}

func (s *Store) PendingCouncilReports(ctx context.Context) ([]PendingCouncilReport, error) {
	out := []PendingCouncilReport{}
	rows, e := s.Pool.Query(ctx, `SELECT r.workspace_id::text,r.actor_id::text,r.id::text,r.report_day::text,r.engine FROM council_reports r JOIN memberships m ON m.workspace_id=r.workspace_id AND m.user_id=r.actor_id WHERE m.role='owner' AND m.disabled_at IS NULL AND r.document->>'state'='running' AND (r.lease_until IS NULL OR r.lease_until<=now()) ORDER BY r.updated_at LIMIT 100`)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var v PendingCouncilReport
		if e = rows.Scan(&v.Principal.WorkspaceID, &v.Principal.UserID, &v.ID, &v.Day, &v.Engine); e != nil {
			return out, e
		}
		v.Principal.Role = "owner"
		out = append(out, v)
	}
	return out, rows.Err()
}

// Release after a short checkpoint so the next collector pass can advance the
// same persisted turn without waiting for the crash-recovery timeout.
func (s *Store) ReleaseCouncilReportLease(ctx context.Context, p Principal, report CouncilReport) error {
	if !domain.ValidID(report.ID) || !domain.ValidID(report.LeaseToken) {
		return councilInvalid("报告执行租约无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = councilAccess(ctx, tx, p, true); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE council_reports SET lease_token=NULL,lease_until=now() WHERE workspace_id=$1 AND id=$2 AND lease_token=$3 AND document->>'state'='running'`, p.WorkspaceID, report.ID, report.LeaseToken)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
