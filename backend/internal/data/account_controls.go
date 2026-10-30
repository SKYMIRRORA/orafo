package data

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type RedeemOffer struct {
	Credits int64
	Days    int
}

var builtinPluginIDs = map[string]bool{
	"service-text": true, "service-image": true, "service-video": true, "service-audio": true,
	"video-smoothing": true, "video-upscaler": true,
}

func ParseRedeemCatalog(raw string) (map[string]RedeemOffer, error) {
	out := map[string]RedeemOffer{}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out, nil
	}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		code, spec, ok := strings.Cut(part, "=")
		creditsText, daysText, daysOK := strings.Cut(spec, ":")
		code = strings.ToUpper(strings.TrimSpace(code))
		credits, creditsErr := strconv.ParseInt(strings.TrimSpace(creditsText), 10, 64)
		days, daysErr := strconv.Atoi(strings.TrimSpace(daysText))
		if !ok || !daysOK || creditsErr != nil || daysErr != nil || !validRedeemCode(code) || credits < 1 || credits > 10_000_000 || days < 1 || days > 366 {
			return nil, domain.E("invalid_argument", "兑换目录配置无效")
		}
		if _, exists := out[code]; exists {
			return nil, domain.E("invalid_argument", "兑换目录有重复的码")
		}
		out[code] = RedeemOffer{Credits: credits, Days: days}
	}
	return out, nil
}

func validRedeemCode(code string) bool {
	if len(code) < 4 || len(code) > 32 {
		return false
	}
	for _, r := range code {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

func redeemDigest(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

func (s *Store) RedeemCode(ctx context.Context, p Principal, code string) (domain.Row, error) {
	if p.Role != "owner" || p.TokenScope == "read" {
		return nil, domain.E("forbidden", "仅工作区所有者可以兑换")
	}
	normalized := strings.ToUpper(strings.TrimSpace(code))
	if !validRedeemCode(normalized) {
		return nil, domain.E("not_found", "这个兑换码无效")
	}
	tx, err := s.ownerTransaction(ctx, p)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	digest := redeemDigest(normalized)
	var existingCredits int64
	var existingExpiry time.Time
	err = tx.QueryRow(ctx, `SELECT r.credits,g.expires_at FROM billing_redemptions r JOIN billing_grants g ON g.id=r.grant_id WHERE r.workspace_id=$1 AND r.code_digest=$2`, p.WorkspaceID, digest).Scan(&existingCredits, &existingExpiry)
	if err == nil {
		if err = tx.Commit(ctx); err != nil {
			return nil, err
		}
		return domain.Row{"credits": existingCredits, "expiresAt": existingExpiry.UTC(), "alreadyRedeemed": true}, nil
	}
	if err != pgx.ErrNoRows {
		return nil, err
	}
	// Recover the original grant before configuration gates for a new grant.
	catalog, err := ParseRedeemCatalog(os.Getenv("ORAFO_REDEEM_CODES"))
	if err != nil {
		return nil, err
	}
	if len(catalog) == 0 {
		return nil, domain.E("redeem_unconfigured", "管理员尚未配置兑换目录")
	}
	offer, ok := catalog[normalized]
	if !ok {
		return nil, domain.E("not_found", "这个兑换码无效")
	}
	// PostgreSQL stores timestamptz at microsecond precision. Return exactly the
	// same original cutoff that a later receipt read will recover.
	now := time.Now().UTC().Truncate(time.Microsecond)
	expires := now.AddDate(0, 0, offer.Days)
	grantID := domain.ID()
	if _, err = tx.Exec(ctx, `INSERT INTO billing_grants(id,workspace_id,order_id,period,bucket,credits,starts_at,expires_at,source) VALUES($1,$2,NULL,0,'topup',$3,$4,$5,'redemption')`, grantID, p.WorkspaceID, offer.Credits, now, expires); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO billing_redemptions(id,workspace_id,actor_id,code_digest,grant_id,credits) VALUES($1,$2,$3,$4,$5,$6)`, domain.ID(), p.WorkspaceID, p.UserID, digest, grantID, offer.Credits); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return domain.Row{"credits": offer.Credits, "expiresAt": expires, "alreadyRedeemed": false}, nil
}

// RedemptionReceipt reads the original workspace/code identity. A 404 never
// authorizes automatic POST; catalogue changes never block an original receipt.
func (s *Store) RedemptionReceipt(ctx context.Context, p Principal, digest string) (domain.Row, error) {
	if p.Role != "owner" || p.TokenScope == "read" {
		return nil, domain.E("forbidden", "仅工作区所有者可以核对兑换回执")
	}
	if len(digest) != 64 {
		return nil, domain.E("invalid_argument", "兑换回执摘要无效")
	}
	decoded, err := hex.DecodeString(digest)
	if err != nil || len(decoded) != sha256.Size {
		return nil, domain.E("invalid_argument", "兑换回执摘要无效")
	}
	tx, err := s.ownerTransaction(ctx, p)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var credits int64
	var expiry time.Time
	err = tx.QueryRow(ctx, `SELECT r.credits,g.expires_at FROM billing_redemptions r JOIN billing_grants g ON g.id=r.grant_id AND g.workspace_id=r.workspace_id WHERE r.workspace_id=$1 AND r.code_digest=$2`, p.WorkspaceID, strings.ToLower(digest)).Scan(&credits, &expiry)
	if err == pgx.ErrNoRows {
		return nil, domain.E("not_found", "当前工作室没有这个兑换码的原回执；不会自动再次兑换")
	}
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return domain.Row{"credits": credits, "expiresAt": expiry.UTC(), "alreadyRedeemed": true}, nil
}

type planIntentState struct {
	tier, cycle string
	updated     time.Time
	revision    int64
	active      bool
}

func (in planIntentState) row() domain.Row {
	if !in.active {
		return nil
	}
	return domain.Row{"tier": in.tier, "cycle": in.cycle, "updatedAt": in.updated.UTC(), "revision": in.revision}
}

func readPlanIntent(ctx context.Context, reader accountPreferencesReader, workspace string) (planIntentState, error) {
	var in planIntentState
	err := reader.QueryRow(ctx, `SELECT tier,cycle,updated_at,revision,active FROM billing_plan_intents WHERE workspace_id=$1`, workspace).Scan(&in.tier, &in.cycle, &in.updated, &in.revision, &in.active)
	if err == pgx.ErrNoRows {
		return in, nil
	}
	return in, err
}

// PlanIntent reports current state, including a cancellation tombstone revision.
// It is not a receipt proving that any particular earlier request was accepted.
func (s *Store) PlanIntent(ctx context.Context, workspace string) (domain.Row, int64, error) {
	in, err := readPlanIntent(ctx, s.Pool, workspace)
	return in.row(), in.revision, err
}

func planIntentConflict(revision int64) error {
	return &domain.Error{Code: "revision_conflict", Message: "预约已在另一处更新，请保留本次选择并核对当前版本", CurrentRevision: revision}
}

func (s *Store) SavePlanIntent(ctx context.Context, p Principal, expectedRevision int64, tier, cycle string) (domain.Row, error) {
	if p.Role != "owner" || p.TokenScope == "read" {
		return nil, domain.E("forbidden", "仅工作区所有者可以预约方案")
	}
	if expectedRevision < 0 {
		return nil, domain.E("invalid_argument", "缺少有效的预约版本")
	}
	if cycle != "month" && cycle != "year" {
		return nil, domain.E("invalid_argument", "请选择月付或年付")
	}
	known := false
	for _, plan := range BillingPlans {
		if plan.ID == tier {
			known = true
		}
	}
	if !known {
		return nil, domain.E("invalid_argument", "请选择有效的会员方案")
	}
	tx, err := s.ownerTransaction(ctx, p)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	intent, err := readPlanIntent(ctx, tx, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	// A matching current body can reconcile a lost ACK without rewriting it.
	// A future version never establishes such a match.
	if intent.active && expectedRevision <= intent.revision && intent.tier == tier && intent.cycle == cycle {
		if err = tx.Commit(ctx); err != nil {
			return nil, err
		}
		return intent.row(), nil
	}
	if expectedRevision != intent.revision {
		return nil, planIntentConflict(intent.revision)
	}
	var currentTier, currentCycle string
	err = tx.QueryRow(ctx, `SELECT tier,cycle FROM billing_subscriptions WHERE workspace_id=$1 AND ends_at>now()`, p.WorkspaceID).Scan(&currentTier, &currentCycle)
	if err == pgx.ErrNoRows {
		return nil, domain.E("conflict", "当前没有有效会员，可以直接购买")
	}
	if err != nil {
		return nil, err
	}
	if currentTier == tier && currentCycle == cycle {
		return nil, domain.E("conflict", "这已经是当前方案")
	}
	if intent.revision == 0 {
		tag, writeErr := tx.Exec(ctx, `INSERT INTO billing_plan_intents(workspace_id,actor_id,tier,cycle,revision,active) VALUES($1,$2,$3,$4,1,true) ON CONFLICT(workspace_id) DO NOTHING`, p.WorkspaceID, p.UserID, tier, cycle)
		if writeErr != nil {
			return nil, writeErr
		}
		if tag.RowsAffected() != 1 {
			return nil, planIntentConflict(intent.revision)
		}
	} else {
		tag, writeErr := tx.Exec(ctx, `UPDATE billing_plan_intents SET actor_id=$2,tier=$3,cycle=$4,revision=revision+1,active=true,updated_at=now() WHERE workspace_id=$1 AND revision=$5`, p.WorkspaceID, p.UserID, tier, cycle, expectedRevision)
		if writeErr != nil {
			return nil, writeErr
		}
		if tag.RowsAffected() != 1 {
			return nil, planIntentConflict(intent.revision)
		}
	}
	intent, err = readPlanIntent(ctx, tx, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return intent.row(), nil
}

func (s *Store) ClearPlanIntent(ctx context.Context, p Principal, expectedRevision int64) (int64, error) {
	if p.Role != "owner" || p.TokenScope == "read" {
		return 0, domain.E("forbidden", "仅工作区所有者可以取消预约")
	}
	if expectedRevision < 0 {
		return 0, domain.E("invalid_argument", "缺少有效的预约版本")
	}
	tx, err := s.ownerTransaction(ctx, p)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	intent, err := readPlanIntent(ctx, tx, p.WorkspaceID)
	if err != nil {
		return 0, err
	}
	if !intent.active && expectedRevision <= intent.revision {
		if err = tx.Commit(ctx); err != nil {
			return 0, err
		}
		return intent.revision, nil
	}
	if expectedRevision != intent.revision {
		return 0, planIntentConflict(intent.revision)
	}
	tag, err := tx.Exec(ctx, `UPDATE billing_plan_intents SET actor_id=$2,active=false,revision=revision+1,updated_at=now() WHERE workspace_id=$1 AND revision=$3 AND active`, p.WorkspaceID, p.UserID, expectedRevision)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() != 1 {
		return 0, planIntentConflict(intent.revision)
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, err
	}
	return intent.revision + 1, nil
}

func (s *Store) SettledCredits(ctx context.Context, workspace string) (int64, error) {
	var credits int64
	err := s.Pool.QueryRow(ctx, `SELECT COALESCE(sum(settled_credits),0) FROM billing_holds WHERE workspace_id=$1 AND status='settled' AND settled_credits IS NOT NULL AND updated_at >= COALESCE((SELECT starts_at FROM billing_subscriptions WHERE workspace_id=$1 AND ends_at>now()), now()-interval '31 days')`, workspace).Scan(&credits)
	return credits, err
}

// ProjectSettledCredits sums settled holds that can be tied to this project through
// the original runtime attempt. It does not change freeze order or create holds.
// Holds with no runtime attempt stay in the studio total only.
func (s *Store) ProjectSettledCredits(ctx context.Context, workspace, project string) (int64, error) {
	if _, err := uuid.Parse(project); err != nil {
		return 0, domain.E("invalid_argument", "项目编号无效")
	}
	var exists bool
	if err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects WHERE id=$1 AND workspace_id=$2)`, project, workspace).Scan(&exists); err != nil {
		return 0, err
	}
	if !exists {
		return 0, domain.E("not_found", "当前工作室没有这个项目")
	}
	var credits int64
	err := s.Pool.QueryRow(ctx, `SELECT COALESCE(sum(h.settled_credits),0) FROM billing_holds h JOIN runtime_attempts a ON a.operation_id=h.operation_id JOIN runtime_runs r ON r.id=a.run_id WHERE h.workspace_id=$1 AND r.workspace_id=$1::text AND r.project_id=$2 AND h.status='settled' AND h.settled_credits IS NOT NULL AND h.updated_at >= COALESCE((SELECT starts_at FROM billing_subscriptions WHERE workspace_id=$1 AND ends_at>now()), now()-interval '31 days')`, workspace, project).Scan(&credits)
	return credits, err
}

type ComposerModelPreferences struct {
	Image string `json:"image,omitempty"`
	Video string `json:"video,omitempty"`
	Audio string `json:"audio,omitempty"`
}

type AccountPreferences struct {
	ComposerModels     *ComposerModelPreferences `json:"composerModels,omitempty"`
	StarredSkillIds    *[]string                 `json:"starredSkillIds,omitempty"`
	Revision           int64                     `json:"revision"`
	Appearance         string                    `json:"appearance"`
	WatermarkShow      bool                      `json:"watermarkShow"`
	WatermarkText      string                    `json:"watermarkText"`
	PluginIDs          []string                  `json:"pluginIds"`
	PluginsAllDisabled bool                      `json:"pluginsAllDisabled"`
	BudgetEnabled      bool                      `json:"budgetEnabled"`
	BudgetThreshold    int64                     `json:"budgetThreshold"`
	Generation         string                    `json:"generation"`
}

func DefaultAccountPreferences() AccountPreferences {
	return AccountPreferences{Appearance: "dark", WatermarkShow: true, WatermarkText: "AI生成", PluginIDs: []string{}, BudgetEnabled: false, BudgetThreshold: 1000, Generation: "manual"}
}

func NormalizeAccountPreferences(in AccountPreferences) (AccountPreferences, error) {
	out := DefaultAccountPreferences()
	if in.ComposerModels != nil {
		models := *in.ComposerModels
		for _, id := range []string{models.Image, models.Video, models.Audio} {
			if len(id) > 80 || strings.TrimSpace(id) != id || strings.ContainsAny(id, " \t\r\n") {
				return out, domain.E("invalid_argument", "模型偏好ID无效")
			}
		}
		if models.Image != "" || models.Video != "" || models.Audio != "" {
			out.ComposerModels = &models
		}
	}
	if in.StarredSkillIds != nil {
		seen := map[string]bool{}
		clean := make([]string, 0, len(*in.StarredSkillIds))
		for _, id := range *in.StarredSkillIds {
			if len(id) == 0 || len(id) > 80 || strings.TrimSpace(id) != id || strings.ContainsAny(id, " \t\r\n") {
				return out, domain.E("invalid_argument", "收藏技能ID无效")
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			clean = append(clean, id)
			if len(clean) > 64 {
				return out, domain.E("invalid_argument", "收藏技能至多 64 项")
			}
		}
		out.StarredSkillIds = &clean
	}
	if in.Appearance == "light" {
		out.Appearance = "light"
	}
	out.WatermarkShow = in.WatermarkShow
	text := strings.TrimSpace(in.WatermarkText)
	if text == "" {
		text = "AI生成"
	}
	if len([]rune(text)) > 8 || strings.ContainsAny(text, "\r\n\t") {
		return out, domain.E("invalid_argument", "水印文字须为 1 到 8 个字")
	}
	out.WatermarkText = text
	seen := map[string]bool{}
	for _, id := range in.PluginIDs {
		if builtinPluginIDs[id] && !seen[id] {
			out.PluginIDs = append(out.PluginIDs, id)
			seen[id] = true
		}
	}
	if out.PluginIDs == nil {
		out.PluginIDs = []string{}
	}
	sort.Strings(out.PluginIDs)
	out.PluginsAllDisabled = in.PluginsAllDisabled
	if out.PluginsAllDisabled {
		out.PluginIDs = []string{}
	}
	out.BudgetEnabled = in.BudgetEnabled
	if in.BudgetThreshold < 1 || in.BudgetThreshold > 10_000_000 {
		return out, domain.E("invalid_argument", "提醒阈值须为 1 到 10000000 的整数")
	}
	out.BudgetThreshold = in.BudgetThreshold
	if in.Generation == "automatic" {
		out.Generation = "automatic"
	}
	return out, nil
}

func (s *Store) AccountPreferences(ctx context.Context, p Principal) (AccountPreferences, error) {
	return readAccountPreferences(ctx, s.Pool, p)
}

type accountPreferencesReader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func readAccountPreferences(ctx context.Context, reader accountPreferencesReader, p Principal) (AccountPreferences, error) {
	var raw []byte
	err := reader.QueryRow(ctx, `SELECT jsonb_build_object('revision',revision,'appearance',appearance,'watermarkShow',watermark_show,'watermarkText',watermark_text,'pluginIds',plugin_ids,'pluginsAllDisabled',plugins_all_disabled,'budgetEnabled',budget_enabled,'budgetThreshold',budget_threshold,'generation',generation,'composerModels',composer_models) FROM account_preferences WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID).Scan(&raw)
	if err == pgx.ErrNoRows {
		return DefaultAccountPreferences(), nil
	}
	if err != nil {
		return AccountPreferences{}, err
	}
	var prefs AccountPreferences
	if err = json.Unmarshal(raw, &prefs); err != nil {
		return AccountPreferences{}, err
	}
	normalized, err := NormalizeAccountPreferences(prefs)
	normalized.Revision = prefs.Revision
	return normalized, err
}

func (s *Store) SaveAccountPreferences(ctx context.Context, p Principal, expectedRevision int64, in AccountPreferences) (AccountPreferences, error) {
	if p.TokenScope == "read" {
		return AccountPreferences{}, domain.E("forbidden", "只读身份不能保存偏好")
	}
	if expectedRevision < 0 {
		return AccountPreferences{}, domain.E("invalid_argument", "缺少有效的偏好版本")
	}
	prefs, err := NormalizeAccountPreferences(in)
	if err != nil {
		return AccountPreferences{}, err
	}
	models := []byte("{}")
	if prefs.ComposerModels != nil {
		models, err = json.Marshal(prefs.ComposerModels)
		if err != nil {
			return AccountPreferences{}, err
		}
	}
	skills := []byte("[]")
	if prefs.StarredSkillIds != nil {
		skills, err = json.Marshal(*prefs.StarredSkillIds)
		if err != nil {
			return AccountPreferences{}, err
		}
	}
	encoded, err := json.Marshal(prefs.PluginIDs)
	if err != nil {
		return AccountPreferences{}, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return AccountPreferences{}, err
	}
	defer tx.Rollback(ctx)
	// Serialize this new preference CAS with workspace membership changes. No
	// transaction spans browser/provider I/O, and other users' rows are never read.
	var workspace string
	if err = tx.QueryRow(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR NO KEY UPDATE`, p.WorkspaceID).Scan(&workspace); err != nil {
		return AccountPreferences{}, err
	}
	var active bool
	if err = tx.QueryRow(ctx, `SELECT true FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&active); err != nil {
		if err == pgx.ErrNoRows {
			return AccountPreferences{}, domain.E("forbidden", "当前账号已不能访问这个工作室")
		}
		return AccountPreferences{}, err
	}
	current, err := readAccountPreferences(ctx, tx, p)
	if err != nil {
		return AccountPreferences{}, err
	}
	// Older clients do not know composerModels. Omission keeps that newer
	// preference; an explicit empty object can clear it under the same CAS.
	if in.ComposerModels == nil {
		prefs.ComposerModels = current.ComposerModels
		if prefs.ComposerModels != nil {
			models, err = json.Marshal(prefs.ComposerModels)
			if err != nil {
				return AccountPreferences{}, err
			}
		}
	}
	// Older clients do not know starredSkillIds. Omission keeps that newer
	// preference; an explicit empty array can clear it under the same CAS.
	if in.StarredSkillIds == nil {
		prefs.StarredSkillIds = current.StarredSkillIds
		if prefs.StarredSkillIds != nil {
			skills, err = json.Marshal(*prefs.StarredSkillIds)
			if err != nil {
				return AccountPreferences{}, err
			}
		}
	}
	currentValues := current
	currentValues.Revision = 0
	// A lost acknowledgement may be reconciled only against the same normalized
	// current body. It never increments a revision or overwrites a newer body.
	if current.Revision > 0 && expectedRevision <= current.Revision && reflect.DeepEqual(currentValues, prefs) {
		if err = tx.Commit(ctx); err != nil {
			return AccountPreferences{}, err
		}
		return current, nil
	}
	if current.Revision != expectedRevision {
		return AccountPreferences{}, domain.E("revision_conflict", "偏好已在另一处更新，请先读取当前版本并保留本次修改")
	}
	if current.Revision == 0 {
		tag, insertErr := tx.Exec(ctx, `INSERT INTO account_preferences(workspace_id,user_id,appearance,watermark_show,watermark_text,plugin_ids,plugins_all_disabled,budget_enabled,budget_threshold,generation,composer_models,starred_skill_ids,revision) VALUES($1,$2,$3,$4,$5,$6::jsonb,$7,$8,$9,$10,$11::jsonb,$12::jsonb,1) ON CONFLICT(workspace_id,user_id) DO NOTHING`, p.WorkspaceID, p.UserID, prefs.Appearance, prefs.WatermarkShow, prefs.WatermarkText, string(encoded), prefs.PluginsAllDisabled, prefs.BudgetEnabled, prefs.BudgetThreshold, prefs.Generation, string(models), string(skills))
		if insertErr != nil {
			return AccountPreferences{}, insertErr
		}
		if tag.RowsAffected() != 1 {
			return AccountPreferences{}, domain.E("revision_conflict", "偏好已在另一处创建，请先读取当前版本")
		}
	} else {
		tag, updateErr := tx.Exec(ctx, `UPDATE account_preferences SET appearance=$3,watermark_show=$4,watermark_text=$5,plugin_ids=$6::jsonb,plugins_all_disabled=$7,budget_enabled=$8,budget_threshold=$9,generation=$10,composer_models=$12::jsonb,starred_skill_ids=$13::jsonb,revision=revision+1,updated_at=now() WHERE workspace_id=$1 AND user_id=$2 AND revision=$11`, p.WorkspaceID, p.UserID, prefs.Appearance, prefs.WatermarkShow, prefs.WatermarkText, string(encoded), prefs.PluginsAllDisabled, prefs.BudgetEnabled, prefs.BudgetThreshold, prefs.Generation, expectedRevision, string(models), string(skills))
		if updateErr != nil {
			return AccountPreferences{}, updateErr
		}
		if tag.RowsAffected() != 1 {
			return AccountPreferences{}, domain.E("revision_conflict", "偏好已在另一处更新，请先读取当前版本")
		}
	}
	prefs.Revision = current.Revision + 1
	if err = tx.Commit(ctx); err != nil {
		return AccountPreferences{}, err
	}
	return prefs, nil
}
