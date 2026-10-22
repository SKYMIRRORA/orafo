package data

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func deliveryUseContext(v any) (domain.DeliveryUseContext, error) {
	c := domain.DeliveryUseContext{Purpose: "unspecified", Commercial: "unspecified"}
	if v != nil {
		if e := strictValue(v, &c); e != nil {
			return c, e
		}
	}
	if c.Purpose != "unspecified" && c.Purpose != "internal_review" && c.Purpose != "client_delivery" && c.Purpose != "public_distribution" {
		return c, domain.E("invalid_argument", "交付用途需要明确枚举，不能从简报推断")
	}
	if c.Commercial != "unspecified" && c.Commercial != "yes" && c.Commercial != "no" {
		return c, domain.E("invalid_argument", "商业用途需要明确选择")
	}
	return c, nil
}
func deliveryUseHard(status string) bool {
	return status == "context_incomplete" || status == "unavailable"
}
func deliveryUseBlocks(status string) bool {
	return deliveryUseHard(status) || status == "conflict" || status == "expired" || status == "not_yet_valid" || status == "manual_review"
}

func evaluateDeliveryUse(ctx context.Context, q querier, p Principal, project, branch, deliveryID string, g deliveryUseGraph, c domain.DeliveryUseContext, action string, lock bool) (domain.DeliveryUseCheck, bool, error) {
	check := domain.DeliveryUseCheck{AlgorithmVersion: deliveryUseAlgorithm, Context: c, Coverage: g.Coverage, Findings: []domain.DeliveryUseFinding{}, Decisions: []domain.DeliveryUseDecision{}, Ready: true}
	check.DependencyDigest = deliveryUseHash(g)
	check.ContextDigest = deliveryUseHash(c)
	check.FileDependencyDigest = deliveryUseHash(g.PackageFiles)
	allDependencies := append(append([]domain.DeliveryUseDependency{}, g.Dependencies...), g.PackageFiles...)
	sourceAssets := map[string]bool{}
	for _, d := range g.Dependencies {
		sourceAssets[d.AssetID] = true
	}
	fileAssets := map[string]bool{}
	for _, d := range g.PackageFiles {
		fileAssets[d.AssetID] = true
	}
	check.FileDependencyCount = len(g.PackageFiles)
	check.FileAssetCount = len(fileAssets)
	identities := []domain.AssetUseIdentity{}
	seen := map[string]domain.AssetUseIdentity{}
	for _, d := range allDependencies {
		identity := domain.AssetUseIdentity{AssetID: d.AssetID, SHA256: d.SHA256, Size: d.Size}
		if prior, ok := seen[d.AssetID]; ok {
			if prior != identity {
				return check, false, domain.E("delivery_use_unavailable", "同一固定原件出现不一致的字节身份")
			}
		} else {
			seen[d.AssetID] = identity
			identities = append(identities, identity)
		}
	}
	sort.Slice(identities, func(i, j int) bool { return identities[i].AssetID < identities[j].AssetID })
	records, e := LoadAssetUseRecords(ctx, q, p, project, identities, lock)
	if e != nil {
		return check, false, e
	}
	byID := map[string]domain.AssetUseRecord{}
	policies := []domain.Row{}
	filePolicies := []domain.Row{}
	unregistered := true
	for _, r := range records {
		byID[r.AssetID] = r
		if r.RegisteredBy != "" || r.RegisteredAt != "" || r.ImportedPending {
			unregistered = false
		}
		policy := domain.Row{"id": r.ID, "assetId": r.AssetID, "sha256": r.SHA256, "size": r.Size, "revision": r.Revision, "valuesDigest": r.ValuesDigest, "importedPending": r.ImportedPending, "sourceAudit": r.SourceAudit}
		if sourceAssets[r.AssetID] {
			policies = append(policies, policy)
		}
		if fileAssets[r.AssetID] {
			filePolicies = append(filePolicies, policy)
		}
	}
	check.PolicyDigest = deliveryUseHash(policies)
	check.FilePolicyDigest = deliveryUseHash(filePolicies)
	ledger, decisions, e := deliveryUseDecisions(ctx, q, p, project, branch, deliveryID, lock)
	if e != nil {
		return check, false, e
	}
	check.DecisionDigest = deliveryUseHash(ledger)
	check.Decisions = decisions
	check.CheckDigest = deliveryUseHash(domain.Row{"algorithm": check.AlgorithmVersion, "dependencies": check.DependencyDigest, "context": check.ContextDigest, "policies": check.PolicyDigest, "fileDependencies": check.FileDependencyDigest, "filePolicies": check.FilePolicyDigest, "decisions": check.DecisionDigest})
	now, e := AssetUseDatabaseTime(ctx, q)
	if e != nil {
		return check, false, e
	}
	check.CheckedAt = now.UTC().Format(time.RFC3339Nano)
	for _, d := range allDependencies {
		r, ok := byID[d.AssetID]
		if !ok {
			return check, false, domain.E("delivery_use_unavailable", "使用记录读取未覆盖全部固定原件")
		}
		v := domain.EvaluateAssetUse(r, c, d.OriginalDistribution, now)
		check.NextChangeAt = earlierDeliveryUseTime(check.NextChangeAt, v.NextChangeAt)
		for _, finding := range v.Findings {
			f := domain.DeliveryUseFinding{DependencyKey: d.Key, RequirementID: d.RequirementID, AssetID: d.AssetID, RecordID: r.ID, RecordRevision: r.Revision, ValuesDigest: r.ValuesDigest, Code: finding.Code, Status: finding.Status, Field: finding.Field, Message: finding.Message}
			f.Layer = "source"
			if d.Kind == "generated_file" {
				f.Layer = "package_file"
			}
			f.Key = "uf-" + deliveryUseHash(domain.Row{"dependency": d.Key, "recordId": r.ID, "revision": r.Revision, "valuesDigest": r.ValuesDigest, "code": f.Code, "field": f.Field})
			check.Findings = append(check.Findings, f)
		}
	}
	applyDeliveryUseDecisions(&check, action, now)
	return check, unregistered, nil
}

func earlierDeliveryUseTime(a, b string) string {
	if b == "" {
		return a
	}
	if a == "" {
		return b
	}
	at, e1 := time.Parse(time.RFC3339Nano, a)
	bt, e2 := time.Parse(time.RFC3339Nano, b)
	if e1 == nil && e2 == nil && bt.Before(at) {
		return b
	}
	return a
}

// Return the immutable decision ledger plus current membership identity. Clock
// expiry is deliberately excluded from its digest and evaluated at admission.
func deliveryUseDecisions(ctx context.Context, q querier, p Principal, project, branch, id string, lock bool) ([]domain.Row, []domain.DeliveryUseDecision, error) {
	ledger := []domain.Row{}
	out := []domain.DeliveryUseDecision{}
	if id == "" {
		return ledger, out, nil
	}
	rr, e := rows(ctx, q, `SELECT to_jsonb(d) FROM delivery_use_decisions d WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND delivery_revision_id=$4 ORDER BY created_at,id LIMIT 1001`, p.WorkspaceID, project, branch, id)
	if e != nil {
		return nil, nil, e
	}
	if len(rr) > 1000 {
		return nil, nil, domain.E("delivery_use_unavailable", "本固定版本的决定超过检查上限")
	}
	revoked := map[string]bool{}
	for _, r := range rr {
		if domain.String(r, "kind") == "revoke" {
			revoked[domain.String(r, "previous_id")] = true
		}
	}
	for _, r := range rr {
		ledger = append(ledger, domain.Row{"id": r["id"], "kind": r["kind"], "revision": r["revision"], "previousId": r["previous_id"], "decision": r["decision"]})
		if domain.String(r, "kind") == "revoke" {
			continue
		}
		var d domain.DeliveryUseDecision
		if e = strictValue(r["decision"], &d); e != nil {
			return nil, nil, domain.E("delivery_use_unavailable", "保存的决定无法核验")
		}
		d.ID = domain.String(r, "id")
		d.ActorID = domain.String(r, "actor_id")
		d.DeliveryRevisionID = id
		d.CreatedAt = domain.String(r, "created_at")
		d.Revoked = revoked[d.ID]
		var role string
		var revision int64
		var disabled *time.Time
		sql := `SELECT role,revision,disabled_at FROM memberships WHERE workspace_id=$1 AND user_id=$2`
		if lock {
			sql += " FOR SHARE"
		}
		err := q.QueryRow(ctx, sql, p.WorkspaceID, d.ActorID).Scan(&role, &revision, &disabled)
		if err != nil && err != pgx.ErrNoRows {
			return nil, nil, err
		}
		d.Active = err == nil && disabled == nil && revision == d.ActorMembershipRevision && !d.Revoked && ((d.Kind == "exception" && role == "owner") || (d.Kind == "manual_review" && editRole(role)))
		ledger = append(ledger, domain.Row{"actor": d.ActorID, "membershipRevision": revision, "role": role, "disabled": disabled != nil})
		out = append(out, d)
	}
	return ledger, out, nil
}

func applyDeliveryUseDecisions(check *domain.DeliveryUseCheck, action string, now time.Time) {
	check.Ready = true
	for i := range check.Decisions {
		d := &check.Decisions[i]
		if d.DependencyDigest != check.DependencyDigest || d.ContextDigest != check.ContextDigest || d.PolicyDigest != check.PolicyDigest {
			d.Active = false
		}
		if d.CoversPackageFiles && (d.FileDependencyDigest != check.FileDependencyDigest || d.FilePolicyDigest != check.FilePolicyDigest) {
			d.Active = false
		}
		if d.ExpiresAt != "" {
			at, e := time.Parse(time.RFC3339Nano, d.ExpiresAt)
			if e != nil || !now.Before(at) {
				d.Active = false
			} else if d.Active {
				check.NextChangeAt = earlierDeliveryUseTime(check.NextChangeAt, d.ExpiresAt)
			}
		}
	}
	for i := range check.Findings {
		f := &check.Findings[i]
		f.DecisionID = ""
		if !deliveryUseBlocks(f.Status) {
			continue
		}
		if !deliveryUseHard(f.Status) {
			for _, d := range check.Decisions {
				if !d.Active || !containsDeliveryUse(d.Actions, action) || !containsDeliveryUse(d.FindingKeys, f.Key) || (d.Kind == "manual_review" && f.Status != "manual_review") {
					continue
				}
				f.DecisionID = d.ID
				break
			}
		}
		if f.DecisionID == "" {
			check.Ready = false
		}
	}
	for _, n := range check.Coverage.Notes {
		if n.Blocking {
			check.Ready = false
		}
	}
}
func containsDeliveryUse(values []string, key string) bool {
	for _, v := range values {
		if v == key {
			return true
		}
	}
	return false
}

func decodeDeliveryUseGraph(v any) (deliveryUseGraph, error) {
	var g deliveryUseGraph
	if v == nil {
		return g, domain.E("delivery_use_legacy", "此旧固定版本尚无保存的使用检查")
	}
	if e := strictValue(v, &g); e != nil {
		return g, domain.E("delivery_use_unavailable", "固定依赖清单损坏")
	}
	if len(g.Dependencies) > deliveryUseDependencyLimit {
		return g, domain.E("delivery_use_unavailable", "固定依赖超过检查上限")
	}
	seen := map[string]bool{}
	assets := map[string]bool{}
	for _, d := range g.Dependencies {
		key := d.Key
		d.Key = ""
		if key != "du-"+deliveryUseHash(d) || seen[key] || !domain.ValidID(d.AssetID) || !domain.ValidSHA256(d.SHA256) || d.Size <= 0 {
			return g, domain.E("delivery_use_unavailable", "固定依赖内容或原件身份损坏")
		}
		seen[key] = true
		assets[d.AssetID] = true
	}
	if g.Coverage.DependencyCount != len(g.Dependencies) || g.Coverage.AssetCount != len(assets) || g.Coverage.Limit != deliveryUseDependencyLimit {
		return g, domain.E("delivery_use_unavailable", "固定依赖覆盖计数不一致")
	}
	return g, nil
}
func fixedDeliveryUseGraph(ctx context.Context, q querier, project, branch string, d domain.Row) (deliveryUseGraph, bool, error) {
	var g deliveryUseGraph
	var e error
	legacy := d["use_dependencies"] == nil
	if !legacy {
		g, e = decodeDeliveryUseGraph(d["use_dependencies"])
	} else {
		g, e = collectDeliveryUseDependencies(ctx, q, project, branch, deliveryFiles(d["files"]))
		if e == nil {
			g.note("", "legacy_unchecked", "原固定包没有历史使用检查；此处仅为当前补充核对", false)
		}
	}
	if e != nil {
		return g, legacy, e
	}
	for _, f := range deliveryFiles(d["files"]) {
		if f.Kind != "notes" && f.Kind != "subtitles" && f.Kind != "source-project" {
			continue
		}
		a, err := one(ctx, q, "assets", f.AssetID, project, false)
		if err != nil {
			return g, legacy, err
		}
		if domain.String(a, "sha256") != f.SHA256 || int64(domain.Number(a, "size")) != f.Size {
			return g, legacy, domain.E("delivery_use_unavailable", "固定生成文件的字节身份不一致")
		}
		dep := deliveryUseAsset(f, a, "generated_file", true)
		dep.Key = "du-" + deliveryUseHash(dep)
		g.PackageFiles = append(g.PackageFiles, dep)
	}
	sort.Slice(g.PackageFiles, func(i, j int) bool { return g.PackageFiles[i].Key < g.PackageFiles[j].Key })
	return g, legacy, nil
}
func deliveryUseUnavailable(err error) domain.DeliveryUseCheck {
	g := newDeliveryUseGraph()
	g.note("", "unavailable", "使用依赖未能完整读取；不能用人工例外跳过", true)
	return domain.DeliveryUseCheck{AlgorithmVersion: deliveryUseAlgorithm, Coverage: g.Coverage, Findings: []domain.DeliveryUseFinding{}, Decisions: []domain.DeliveryUseDecision{}, Ready: false}
}

func (x *commandTx) validateDeliveryUseDecision(raw any, deliveryID string, check domain.DeliveryUseCheck) (domain.DeliveryUseDecision, error) {
	var in domain.DeliveryUseDecisionInput
	var out domain.DeliveryUseDecision
	if e := strictValue(raw, &in); e != nil {
		return out, e
	}
	if !domain.ValidID(in.ID) || in.CheckDigest != check.CheckDigest {
		return out, domain.E("revision_conflict", "使用条件或决定已变化，请重新核对本次精确目标")
	}
	if in.Kind != "manual_review" && in.Kind != "exception" {
		return out, domain.E("invalid_argument", "决定类型不受支持")
	}
	validText := func(s string, n int) bool {
		return strings.TrimSpace(s) != "" && utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(s) <= n
	}
	if !validText(in.Reason, 1000) || len(in.FindingKeys) == 0 || len(in.FindingKeys) > 5000 || len(in.Actions) == 0 || len(in.Actions) > 3 {
		return out, domain.E("invalid_argument", "请填写理由并逐项选择本次决定覆盖的条件与动作")
	}
	var role string
	var memberRev int64
	if e := x.tx.QueryRow(x.ctx, `SELECT role,revision FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, x.p.WorkspaceID, x.p.UserID).Scan(&role, &memberRev); e != nil {
		return out, domain.E("forbidden", "当前成员不可作此决定")
	}
	if !editRole(role) || (in.Kind == "exception" && role != "owner") {
		return out, domain.E("forbidden", "显式禁止或期限例外只可由当前工作区 owner 记录")
	}
	now, e := AssetUseDatabaseTime(x.ctx, x.tx)
	if e != nil {
		return out, e
	}
	if in.Kind == "exception" && !validText(in.Basis, 1000) {
		return out, domain.E("invalid_argument", "专门例外需要填写有权作决定的依据")
	}
	if in.Kind == "exception" && in.ExpiresAt == "" {
		return out, domain.E("invalid_argument", "专门例外需要明确有效截止")
	}
	if in.ExpiresAt != "" {
		at, e := time.Parse(time.RFC3339, in.ExpiresAt)
		if e != nil || !now.Before(at) {
			return out, domain.E("invalid_argument", "决定截止必须是明确时区的未来时刻")
		}
	}
	seen := map[string]bool{}
	for _, a := range in.Actions {
		if seen[a] || (a != "freeze" && a != "seal" && a != "download") {
			return out, domain.E("invalid_argument", "决定动作无效或重复")
		}
		seen[a] = true
	}
	byKey := map[string]domain.DeliveryUseFinding{}
	for _, f := range check.Findings {
		byKey[f.Key] = f
		if deliveryUseHard(f.Status) {
			return out, domain.E("delivery_use_incomplete", "缺失用途或不可读取依赖不能例外")
		}
	}
	for _, n := range check.Coverage.Notes {
		if n.Blocking {
			return out, domain.E("delivery_use_incomplete", "不完整依赖不能例外")
		}
	}
	coversFiles := false
	seen = map[string]bool{}
	for _, key := range in.FindingKeys {
		f, ok := byKey[key]
		if !ok || seen[key] || !deliveryUseBlocks(f.Status) || (in.Kind == "manual_review" && f.Status != "manual_review") {
			return out, domain.E("invalid_argument", "只能精确选择当前待核对条件；禁止全局放行")
		}
		seen[key] = true
		if f.Layer == "package_file" {
			coversFiles = true
		}
	}
	out = domain.DeliveryUseDecision{ID: in.ID, Kind: in.Kind, DeliveryRevisionID: deliveryID, ActorID: x.p.UserID, ActorMembershipRevision: memberRev, CreatedAt: now.UTC().Format(time.RFC3339Nano), CheckDigest: check.CheckDigest, DependencyDigest: check.DependencyDigest, ContextDigest: check.ContextDigest, PolicyDigest: check.PolicyDigest, FindingKeys: in.FindingKeys, Reason: in.Reason, Basis: in.Basis, ExpiresAt: in.ExpiresAt, Actions: in.Actions, Active: true}
	out.FileDependencyDigest = check.FileDependencyDigest
	out.FilePolicyDigest = check.FilePolicyDigest
	out.CoversPackageFiles = coversFiles
	return out, nil
}
func (x *commandTx) insertDeliveryUseDecision(d domain.DeliveryUseDecision) error {
	return x.insert("deliveryUseDecision", domain.Row{"id": d.ID, "delivery_revision_id": d.DeliveryRevisionID, "kind": d.Kind, "actor_id": x.p.UserID, "command_id": x.c.CommandID, "decision": deliveryJSON(d)})
}
func (x *commandTx) recordDeliveryUseDecision() error {
	r, e := payload(x.c, "deliveryRevisionId", "useDecision")
	if e != nil {
		return e
	}
	d, e := x.load("deliveryRevision", domain.String(r, "deliveryRevisionId"), true)
	if e != nil {
		return e
	}
	g, _, e := fixedDeliveryUseGraph(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, d)
	if e != nil {
		return e
	}
	c, e := deliveryUseContext(d["use_context"])
	if e != nil {
		return e
	}
	check, _, e := evaluateDeliveryUse(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, domain.String(d, "id"), g, c, "seal", true)
	if e != nil {
		return e
	}
	decision, e := x.validateDeliveryUseDecision(r["useDecision"], domain.String(d, "id"), check)
	if e != nil {
		return e
	}
	return x.insertDeliveryUseDecision(decision)
}
func (x *commandTx) revokeDeliveryUseDecision() error {
	r, e := payload(x.c, "id", "deliveryRevisionId", "decisionId", "reason")
	if e != nil {
		return e
	}
	if !domain.ValidID(domain.String(r, "id")) || strings.TrimSpace(domain.String(r, "reason")) == "" || !utf8.ValidString(domain.String(r, "reason")) || strings.ContainsRune(domain.String(r, "reason"), 0) || utf8.RuneCountInString(domain.String(r, "reason")) > 1000 {
		return domain.E("invalid_argument", "撤销需要稳定身份与原因")
	}
	d, e := x.load("deliveryRevision", domain.String(r, "deliveryRevisionId"), true)
	if e != nil {
		return e
	}
	old, e := x.load("deliveryUseDecision", domain.String(r, "decisionId"), true)
	if e != nil {
		return e
	}
	if old["delivery_revision_id"] != d["id"] || old["kind"] == "revoke" {
		return domain.E("scope_mismatch", "决定不属于本固定版本")
	}
	var role string
	if e = x.tx.QueryRow(x.ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, x.p.WorkspaceID, x.p.UserID).Scan(&role); e != nil {
		return e
	}
	if (old["kind"] == "exception" && role != "owner") || (old["kind"] == "manual_review" && role != "owner" && old["actor_id"] != x.p.UserID) {
		return domain.E("forbidden", "无权撤销此决定")
	}
	var exists bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM delivery_use_decisions WHERE previous_id=$1 AND kind='revoke')`, old["id"]).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return domain.E("no_change", "此决定已撤销，原事件仍保留")
	}
	return x.insert("deliveryUseDecision", domain.Row{"id": r["id"], "delivery_revision_id": d["id"], "kind": "revoke", "actor_id": x.p.UserID, "command_id": x.c.CommandID, "previous_id": old["id"], "decision": domain.Row{"reason": r["reason"]}})
}

func requireDeliveryUse(check domain.DeliveryUseCheck) error {
	if check.Ready {
		return nil
	}
	return &domain.Error{Code: "delivery_use_blocked", Message: "本次固定交付的使用条件尚未满足，请查看精确条件与当前决定", Details: check}
}
func deliveryUsePreviewMatches(raw any, check domain.DeliveryUseCheck, allUnknown bool) error {
	digest, ok := raw.(string)
	if raw != nil && !ok {
		return domain.E("invalid_argument", "使用检查摘要必须是字符串")
	}
	if (raw == nil || digest == "") && allUnknown {
		return nil
	}
	if digest != check.CheckDigest {
		return &domain.Error{Code: "revision_conflict", Message: "素材使用条件或决定已变化，请读取最新检查；原输入仍保留", Details: check}
	}
	return nil
}

// The caller builds the ZIP first. This short final transaction orders policy
// changes against download admission; it never locks a whole file transfer.
func (s *Store) AdmitDeliveryDownload(ctx context.Context, p Principal, project, branch, id, manifestSHA string) (check domain.DeliveryUseCheck, returned error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	defer func() {
		if returned != nil && ctx.Err() != nil {
			returned = domain.E("delivery_use_unavailable", "下载前检查超时或已取消；未开始提供固定包")
		}
	}()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return check, e
	}
	defer tx.Rollback(ctx)
	var found string
	if e = tx.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1 AND workspace_id=$2 FOR SHARE`, project, p.WorkspaceID).Scan(&found); e != nil {
		return check, e
	}
	if e = tx.QueryRow(ctx, `SELECT user_id FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&found); e != nil {
		return check, domain.E("not_found", "项目不存在或无权访问")
	}
	d, e := one(ctx, tx, "delivery_revisions", id, project, false)
	if e != nil {
		return check, e
	}
	if domain.String(d, "branch_id") != branch {
		return check, domain.E("scope_mismatch", "固定版本不属于此方案")
	}
	var stored string
	if e = tx.QueryRow(ctx, `SELECT manifest_sha256 FROM delivery_packages WHERE delivery_revision_id=$1`, id).Scan(&stored); e != nil {
		return check, e
	}
	if stored != manifestSHA {
		return check, domain.E("checksum_mismatch", "准备下载的固定包身份已不一致")
	}
	g, _, e := fixedDeliveryUseGraph(ctx, tx, project, branch, d)
	if e != nil {
		return check, e
	}
	c, e := deliveryUseContext(d["use_context"])
	if e != nil {
		return check, e
	}
	check, _, e = evaluateDeliveryUse(ctx, tx, p, project, branch, id, g, c, "download", true)
	if e != nil {
		return check, e
	}
	if e = requireDeliveryUse(check); e != nil {
		return check, e
	}
	return check, tx.Commit(ctx)
}

// Publication must use fresh authority outside a repeatable-read snapshot.
// A database outage is unavailable, not a fabricated permission revocation.
func (s *Store) recheckDeliveryRead(ctx context.Context, p Principal, project string) error {
	err := s.CheckProject(ctx, p, project)
	if err == nil {
		return nil
	}
	var de *domain.Error
	if errors.As(err, &de) && (de.Code == "not_found" || de.Code == "forbidden" || de.Code == "unauthenticated") {
		return domain.E("forbidden", "读取期间项目权限已失效")
	}
	return domain.E("delivery_use_unavailable", "读取结束时无法核验当前权限；未返回受保护内容")
}
