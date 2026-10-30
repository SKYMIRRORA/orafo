package data

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type AuthoringWatermark struct {
	Enabled  bool    `json:"enabled"`
	Text     string  `json:"text"`
	Position string  `json:"position"`
	Opacity  float64 `json:"opacity"`
}
type AuthoringPreferences struct {
	Theme          string                            `json:"theme"`
	Watermark      AuthoringWatermark                `json:"watermark"`
	ProjectBudgets map[string]AuthoringProjectBudget `json:"projectBudgets,omitempty"`
}
type AuthoringProjectBudget struct {
	Enabled   bool  `json:"enabled"`
	Threshold int64 `json:"threshold"`
}
type PrivateAuthoringSkill struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Instruction string `json:"instruction"`
}
type DeclarativeAuthoringPlugin struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Version      string `json:"version"`
	ToolID       string `json:"toolId"`
	Instructions string `json:"instructions"`
}
type AuthoringDocument struct {
	Revision    int64                        `json:"revision"`
	Preferences AuthoringPreferences         `json:"preferences"`
	Skills      []PrivateAuthoringSkill      `json:"skills"`
	Plugins     []DeclarativeAuthoringPlugin `json:"plugins"`
}
type SaveAuthoringDocument struct {
	ExpectedRevision int64                        `json:"expectedRevision"`
	Preferences      AuthoringPreferences         `json:"preferences"`
	Skills           []PrivateAuthoringSkill      `json:"skills"`
	Plugins          []DeclarativeAuthoringPlugin `json:"plugins"`
}

// These IDs are the existing first-party directory. A declaration cannot install code,
// create an API route or grant execution, model spending or adoption authority.
var authoringPluginTools = map[string]bool{
	"ai-animation": true, "script-to-animation": true, "image-to-anime": true, "chibi-maker": true,
	"ugc-video": true, "ai-ads": true, "ai-film-maker": true, "ai-influencer": true,
	"video-smoothing": true, "video-upscaler": true, "characters": true, "ugc-lipsync": true,
	"utility-text-chunk": true, "utility-json-extract": true, "utility-regex-extract": true,
	"utility-math": true, "utility-chart": true, "utility-qrcode": true,
}

func DefaultAuthoringDocument() AuthoringDocument {
	return AuthoringDocument{Preferences: AuthoringPreferences{Theme: "dark", Watermark: AuthoringWatermark{Position: "bottom-right", Opacity: 0.3}}, Skills: []PrivateAuthoringSkill{}, Plugins: []DeclarativeAuthoringPlugin{}}
}
func ValidateAuthoringDocument(in SaveAuthoringDocument) error {
	bad := func() error {
		return domain.E("invalid_argument", "创作偏好、技能或声明式插件的字段或数量无效")
	}
	mark := in.Preferences.Watermark
	if in.ExpectedRevision < 0 || (in.Preferences.Theme != "dark" && in.Preferences.Theme != "light") || len(mark.Text) > 300 || !utf8.ValidString(mark.Text) || (mark.Position != "bottom-right" && mark.Position != "bottom-left") || math.IsNaN(mark.Opacity) || math.IsInf(mark.Opacity, 0) || mark.Opacity < 0 || mark.Opacity > 1 || len(in.Skills) > 20 || len(in.Plugins) > 20 {
		return bad()
	}
	if len(in.Preferences.ProjectBudgets) > 100 {
		return bad()
	}
	for id, budget := range in.Preferences.ProjectBudgets {
		if !domain.ValidID(id) || budget.Threshold < 1 || budget.Threshold > 1_000_000_000 {
			return bad()
		}
	}
	ids := map[string]bool{}
	for _, row := range in.Skills {
		if !domain.ValidID(row.ID) || ids[row.ID] || strings.TrimSpace(row.Name) == "" || len(row.Name) > 120 || strings.TrimSpace(row.Instruction) == "" || len(row.Instruction) > 65536 || !utf8.ValidString(row.Name+row.Instruction) {
			return bad()
		}
		ids[row.ID] = true
	}
	ids = map[string]bool{}
	for _, row := range in.Plugins {
		if !domain.ValidID(row.ID) || ids[row.ID] || strings.TrimSpace(row.Name) == "" || len(row.Name) > 120 || strings.TrimSpace(row.Version) == "" || len(row.Version) > 64 || !authoringPluginTools[row.ToolID] || len(row.Instructions) > 16384 || !utf8.ValidString(row.Name+row.Version+row.Instructions) {
			return bad()
		}
		ids[row.ID] = true
	}
	return nil
}

func authoringMember(ctx context.Context, tx pgx.Tx, p Principal) error {
	if p.TokenScope != "" || !domain.ValidID(p.UserID) || !domain.ValidID(p.WorkspaceID) {
		return domain.E("forbidden", "请使用本人工作室登录会话")
	}
	var role string
	err := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&role)
	if err == pgx.ErrNoRows {
		return domain.E("forbidden", "当前工作室成员权限已失效")
	}
	return err
}
func authoringDocumentTx(ctx context.Context, tx pgx.Tx, p Principal) (AuthoringDocument, error) {
	out := DefaultAuthoringDocument()
	var raw []byte
	var revision int64
	err := tx.QueryRow(ctx, `SELECT revision,document FROM account_authoring_documents WHERE workspace_id=$1 AND actor_id=$2`, p.WorkspaceID, p.UserID).Scan(&revision, &raw)
	if err == pgx.ErrNoRows {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(raw, &out); err != nil {
		return out, err
	}
	out.Revision = revision
	return out, nil
}
func (s *Store) AccountAuthoring(ctx context.Context, p Principal) (AuthoringDocument, error) {
	out := DefaultAuthoringDocument()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = authoringMember(ctx, tx, p); err != nil {
		return out, err
	}
	out, err = authoringDocumentTx(ctx, tx, p)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}
func (s *Store) SaveAccountAuthoring(ctx context.Context, p Principal, in SaveAuthoringDocument) (AuthoringDocument, error) {
	out := DefaultAuthoringDocument()
	if err := ValidateAuthoringDocument(in); err != nil {
		return out, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	projectIDs := make([]string, 0, len(in.Preferences.ProjectBudgets))
	for id := range in.Preferences.ProjectBudgets {
		projectIDs = append(projectIDs, id)
	}
	sort.Strings(projectIDs)
	for _, id := range projectIDs {
		if err = CheckProjectTx(ctx, tx, p, id); err != nil {
			return out, err
		}
	}
	if err = authoringMember(ctx, tx, p); err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "account-authoring:"+p.WorkspaceID+":"+p.UserID); err != nil {
		return out, err
	}
	out, err = authoringDocumentTx(ctx, tx, p)
	if err != nil {
		return out, err
	}
	if in.ExpectedRevision != out.Revision {
		return out, &domain.Error{Code: "conflict", Message: "创作资料已变化，原内容未覆盖，请读取当前版本后核对", CurrentRevision: out.Revision, Details: domain.Row{"current": out}}
	}
	out = AuthoringDocument{Revision: out.Revision + 1, Preferences: in.Preferences, Skills: in.Skills, Plugins: in.Plugins}
	if out.Skills == nil {
		out.Skills = []PrivateAuthoringSkill{}
	}
	if out.Plugins == nil {
		out.Plugins = []DeclarativeAuthoringPlugin{}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return out, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO account_authoring_documents(workspace_id,actor_id,revision,document) VALUES($1,$2,$3,$4) ON CONFLICT(workspace_id,actor_id) DO UPDATE SET revision=excluded.revision,document=excluded.document,updated_at=now()`, p.WorkspaceID, p.UserID, out.Revision, raw)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

type IssueRedemptionCode struct {
	RequestID string    `json:"requestId"`
	Credits   int64     `json:"credits"`
	ExpiresAt time.Time `json:"expiresAt"`
	MaxUses   int       `json:"maxUses"`
}
type RedemptionCodeReceipt struct {
	RequestID string    `json:"requestId"`
	Code      string    `json:"code,omitempty"`
	Credits   int64     `json:"credits"`
	ExpiresAt time.Time `json:"expiresAt"`
	MaxUses   int       `json:"maxUses"`
	Uses      int       `json:"uses"`
}
type RedeemCredits struct {
	RequestID string `json:"requestId"`
	Code      string `json:"code"`
}
type CreditRedemptionReceipt struct {
	RequestID string `json:"requestId"`
	Credits   int64  `json:"credits"`
	Status    string `json:"status"`
}

func authoringHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
func normalizeRedemptionCode(value string) (string, error) {
	value = strings.TrimSpace(value)
	if len(value) < 30 || len(value) > 100 || !strings.HasPrefix(value, "ORAFO-") {
		return "", domain.E("invalid_argument", "兑换码格式无效")
	}
	return value, nil
}

func (s *Store) IssueBillingRedemptionCode(ctx context.Context, p Principal, in IssueRedemptionCode) (RedemptionCodeReceipt, error) {
	out := RedemptionCodeReceipt{RequestID: in.RequestID, Credits: in.Credits, ExpiresAt: in.ExpiresAt.UTC(), MaxUses: in.MaxUses}
	if p.TokenScope != "" || !domain.ValidID(in.RequestID) || in.Credits < 1 || in.Credits > 5000000 || in.MaxUses < 1 || in.MaxUses > 100 || in.ExpiresAt.IsZero() {
		return out, domain.E("invalid_argument", "签发请求号、积分、次数或有效期无效")
	}
	in.ExpiresAt = in.ExpiresAt.UTC().Truncate(time.Microsecond)
	out.ExpiresAt = in.ExpiresAt
	raw, _ := json.Marshal(in)
	requestHash := authoringHash(string(raw))
	tx, err := s.ownerTransaction(ctx, p)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	var previousHash string
	err = tx.QueryRow(ctx, `SELECT request_hash,credits,expires_at,max_uses,uses FROM billing_redemption_codes WHERE workspace_id=$1 AND issuer_id=$2 AND request_id=$3`, p.WorkspaceID, p.UserID, in.RequestID).Scan(&previousHash, &out.Credits, &out.ExpiresAt, &out.MaxUses, &out.Uses)
	if err == nil {
		if previousHash != requestHash {
			return out, domain.E("conflict", "此签发请求号已用于其他内容，请读取原签发记录")
		}
		return out, tx.Commit(ctx)
	}
	if err != pgx.ErrNoRows {
		return out, err
	}
	var now time.Time
	if err = tx.QueryRow(ctx, `SELECT now()`).Scan(&now); err != nil {
		return out, err
	}
	if !in.ExpiresAt.After(now) || in.ExpiresAt.After(now.AddDate(1, 0, 0)) {
		return out, domain.E("invalid_argument", "兑换期限须在未来一年内")
	}
	token := make([]byte, 32)
	if _, err = rand.Read(token); err != nil {
		return out, err
	}
	code := "ORAFO-" + base64.RawURLEncoding.EncodeToString(token)
	_, err = tx.Exec(ctx, `INSERT INTO billing_redemption_codes(id,workspace_id,issuer_id,request_id,request_hash,code_hash,credits,expires_at,max_uses) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, domain.ID(), p.WorkspaceID, p.UserID, in.RequestID, requestHash, authoringHash(code), in.Credits, in.ExpiresAt, in.MaxUses)
	if err != nil {
		return out, err
	}
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	out.Code = code
	return out, nil
}
func (s *Store) BillingRedemptionCode(ctx context.Context, p Principal, id string) (RedemptionCodeReceipt, error) {
	out := RedemptionCodeReceipt{RequestID: id}
	if !domain.ValidID(id) || p.TokenScope != "" {
		return out, domain.E("invalid_argument", "原签发请求号无效")
	}
	tx, err := s.ownerTransaction(ctx, p)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	err = tx.QueryRow(ctx, `SELECT credits,expires_at,max_uses,uses FROM billing_redemption_codes WHERE workspace_id=$1 AND issuer_id=$2 AND request_id=$3`, p.WorkspaceID, p.UserID, id).Scan(&out.Credits, &out.ExpiresAt, &out.MaxUses, &out.Uses)
	if err == pgx.ErrNoRows {
		return out, domain.E("not_found", "尚未找到本人原签发记录；不会重新显示或补造原码")
	}
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}
func (s *Store) RedeemBillingCredits(ctx context.Context, p Principal, in RedeemCredits) (CreditRedemptionReceipt, error) {
	out := CreditRedemptionReceipt{RequestID: in.RequestID, Status: "redeemed"}
	code, err := normalizeRedemptionCode(in.Code)
	if err != nil {
		return out, err
	}
	if !domain.ValidID(in.RequestID) || p.TokenScope != "" {
		return out, domain.E("invalid_argument", "兑换请求号无效")
	}
	hash := authoringHash(code)
	tx, err := s.ownerTransaction(ctx, p)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	var oldHash string
	err = tx.QueryRow(ctx, `SELECT request_hash,credits FROM billing_redemption_requests WHERE workspace_id=$1 AND actor_id=$2 AND request_id=$3`, p.WorkspaceID, p.UserID, in.RequestID).Scan(&oldHash, &out.Credits)
	if err == nil {
		if oldHash != hash {
			return out, domain.E("conflict", "此兑换请求号已用于另一原码，请查询原兑换记录")
		}
		return out, tx.Commit(ctx)
	}
	if err != pgx.ErrNoRows {
		return out, err
	}
	var codeID string
	var expires, now time.Time
	var used, maxUses int
	err = tx.QueryRow(ctx, `SELECT id::text,credits,expires_at,uses,max_uses,now() FROM billing_redemption_codes WHERE workspace_id=$1 AND code_hash=$2 FOR UPDATE`, p.WorkspaceID, hash).Scan(&codeID, &out.Credits, &expires, &used, &maxUses, &now)
	if err == pgx.ErrNoRows {
		return out, domain.E("invalid_argument", "兑换码无效、已失效或不属于当前工作室")
	}
	if err != nil {
		return out, err
	}
	var consumed bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM billing_redemption_requests WHERE code_id=$1 AND actor_id=$2)`, codeID, p.UserID).Scan(&consumed); err != nil {
		return out, err
	}
	if consumed || used >= maxUses || !expires.After(now) {
		return out, domain.E("conflict", "兑换码已使用、超过次数或已过期，请核对原兑换记录")
	}
	grantID := domain.ID()
	_, err = tx.Exec(ctx, `INSERT INTO billing_grants(id,workspace_id,order_id,period,bucket,credits,starts_at,expires_at,source) VALUES($1,$2,NULL,0,'topup',$3,$4,$5,'redemption')`, grantID, p.WorkspaceID, out.Credits, now, now.AddDate(2, 0, 0))
	if err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO billing_redemption_requests(workspace_id,actor_id,request_id,code_id,request_hash,grant_id,credits) VALUES($1,$2,$3,$4,$5,$6,$7)`, p.WorkspaceID, p.UserID, in.RequestID, codeID, hash, grantID, out.Credits); err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `UPDATE billing_redemption_codes SET uses=uses+1 WHERE id=$1`, codeID); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}
func (s *Store) BillingRedemption(ctx context.Context, p Principal, id string) (CreditRedemptionReceipt, error) {
	out := CreditRedemptionReceipt{RequestID: id, Status: "redeemed"}
	if !domain.ValidID(id) || p.TokenScope != "" {
		return out, domain.E("invalid_argument", "原兑换请求号无效")
	}
	tx, err := s.ownerTransaction(ctx, p)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	err = tx.QueryRow(ctx, `SELECT credits FROM billing_redemption_requests WHERE workspace_id=$1 AND actor_id=$2 AND request_id=$3`, p.WorkspaceID, p.UserID, id).Scan(&out.Credits)
	if err == pgx.ErrNoRows {
		return out, domain.E("not_found", "尚未找到本人原兑换记录，请保留原请求号查询")
	}
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}
