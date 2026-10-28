package data

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"time"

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
	catalog, err := ParseRedeemCatalog(os.Getenv("ORAFO_REDEEM_CODES"))
	if err != nil {
		return nil, err
	}
	if len(catalog) == 0 {
		return nil, domain.E("redeem_unconfigured", "管理员尚未配置兑换目录")
	}
	normalized := strings.ToUpper(strings.TrimSpace(code))
	offer, ok := catalog[normalized]
	if !ok || !validRedeemCode(normalized) {
		return nil, domain.E("not_found", "这个兑换码无效")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR UPDATE`, p.WorkspaceID); err != nil {
		return nil, err
	}
	digest := redeemDigest(normalized)
	var existingCredits int64
	var existingExpiry time.Time
	err = tx.QueryRow(ctx, `SELECT r.credits,g.expires_at FROM billing_redemptions r JOIN billing_grants g ON g.id=r.grant_id WHERE r.workspace_id=$1 AND r.code_digest=$2`, p.WorkspaceID, digest).Scan(&existingCredits, &existingExpiry)
	if err == nil {
		if err = tx.Commit(ctx); err != nil {
			return nil, err
		}
		return domain.Row{"credits": existingCredits, "expiresAt": existingExpiry, "alreadyRedeemed": true}, nil
	}
	if err != pgx.ErrNoRows {
		return nil, err
	}
	now := time.Now().UTC()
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

func (s *Store) PlanIntent(ctx context.Context, workspace string) (domain.Row, error) {
	var tier, cycle string
	var updated time.Time
	err := s.Pool.QueryRow(ctx, `SELECT tier,cycle,updated_at FROM billing_plan_intents WHERE workspace_id=$1`, workspace).Scan(&tier, &cycle, &updated)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return domain.Row{"tier": tier, "cycle": cycle, "updatedAt": updated}, nil
}

func (s *Store) SavePlanIntent(ctx context.Context, p Principal, tier, cycle string) (domain.Row, error) {
	if p.Role != "owner" || p.TokenScope == "read" {
		return nil, domain.E("forbidden", "仅工作区所有者可以预约方案")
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
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR UPDATE`, p.WorkspaceID); err != nil {
		return nil, err
	}
	var currentTier, currentCycle string
	err = tx.QueryRow(ctx, `SELECT tier, cycle FROM billing_subscriptions WHERE workspace_id=$1 AND ends_at>now()`, p.WorkspaceID).Scan(&currentTier, &currentCycle)
	if err == pgx.ErrNoRows {
		return nil, domain.E("conflict", "当前没有有效会员，可以直接购买")
	}
	if err != nil {
		return nil, err
	}
	if currentTier == tier && currentCycle == cycle {
		return nil, domain.E("conflict", "这已经是当前方案")
	}
	if _, err = tx.Exec(ctx, `INSERT INTO billing_plan_intents(workspace_id,actor_id,tier,cycle) VALUES($1,$2,$3,$4) ON CONFLICT(workspace_id) DO UPDATE SET actor_id=excluded.actor_id,tier=excluded.tier,cycle=excluded.cycle,updated_at=now()`, p.WorkspaceID, p.UserID, tier, cycle); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.PlanIntent(ctx, p.WorkspaceID)
}

func (s *Store) ClearPlanIntent(ctx context.Context, p Principal) error {
	if p.Role != "owner" || p.TokenScope == "read" {
		return domain.E("forbidden", "仅工作区所有者可以取消预约")
	}
	_, err := s.Pool.Exec(ctx, `DELETE FROM billing_plan_intents WHERE workspace_id=$1`, p.WorkspaceID)
	return err
}

func (s *Store) SettledCredits(ctx context.Context, workspace string) (int64, error) {
	var credits int64
	err := s.Pool.QueryRow(ctx, `SELECT COALESCE(sum(settled_credits),0) FROM billing_holds WHERE workspace_id=$1 AND status='settled' AND settled_credits IS NOT NULL AND updated_at >= COALESCE((SELECT starts_at FROM billing_subscriptions WHERE workspace_id=$1 AND ends_at>now()), now()-interval '31 days')`, workspace).Scan(&credits)
	return credits, err
}

type AccountPreferences struct {
	Appearance      string   `json:"appearance"`
	WatermarkShow   bool     `json:"watermarkShow"`
	WatermarkText   string   `json:"watermarkText"`
	PluginIDs       []string `json:"pluginIds"`
	BudgetEnabled   bool     `json:"budgetEnabled"`
	BudgetThreshold int64    `json:"budgetThreshold"`
	Generation      string   `json:"generation"`
}

func DefaultAccountPreferences() AccountPreferences {
	return AccountPreferences{Appearance: "dark", WatermarkShow: true, WatermarkText: "AI生成", PluginIDs: []string{}, BudgetEnabled: false, BudgetThreshold: 1000, Generation: "manual"}
}

func NormalizeAccountPreferences(in AccountPreferences) (AccountPreferences, error) {
	out := DefaultAccountPreferences()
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
	var raw []byte
	err := s.Pool.QueryRow(ctx, `SELECT jsonb_build_object('appearance',appearance,'watermarkShow',watermark_show,'watermarkText',watermark_text,'pluginIds',plugin_ids,'budgetEnabled',budget_enabled,'budgetThreshold',budget_threshold,'generation',generation) FROM account_preferences WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID).Scan(&raw)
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
	return NormalizeAccountPreferences(prefs)
}

func (s *Store) SaveAccountPreferences(ctx context.Context, p Principal, in AccountPreferences) (AccountPreferences, error) {
	if p.TokenScope == "read" {
		return AccountPreferences{}, domain.E("forbidden", "只读身份不能保存偏好")
	}
	prefs, err := NormalizeAccountPreferences(in)
	if err != nil {
		return AccountPreferences{}, err
	}
	encoded, err := json.Marshal(prefs.PluginIDs)
	if err != nil {
		return AccountPreferences{}, err
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO account_preferences(workspace_id,user_id,appearance,watermark_show,watermark_text,plugin_ids,budget_enabled,budget_threshold,generation) VALUES($1,$2,$3,$4,$5,$6::jsonb,$7,$8,$9) ON CONFLICT(workspace_id,user_id) DO UPDATE SET appearance=excluded.appearance,watermark_show=excluded.watermark_show,watermark_text=excluded.watermark_text,plugin_ids=excluded.plugin_ids,budget_enabled=excluded.budget_enabled,budget_threshold=excluded.budget_threshold,generation=excluded.generation,updated_at=now()`, p.WorkspaceID, p.UserID, prefs.Appearance, prefs.WatermarkShow, prefs.WatermarkText, string(encoded), prefs.BudgetEnabled, prefs.BudgetThreshold, prefs.Generation)
	if err != nil {
		return AccountPreferences{}, err
	}
	return prefs, nil
}
