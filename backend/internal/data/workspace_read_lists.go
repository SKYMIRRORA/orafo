package data

import (
	"context"
	"orafo/internal/domain"
	"strings"
	"time"
	"unicode/utf8"
)

// ReadListQuery uses an original visible row as the keyset anchor. The SQL
// independently scopes both the anchor and returned rows to this identity.
type ReadListQuery struct {
	BeforeID string
	Query    string
	Status   string
	From     string
	To       string
}

func readListQuery(values []ReadListQuery) (ReadListQuery, error) {
	var q ReadListQuery
	if len(values) > 0 {
		q = values[0]
	}
	q.Query = strings.TrimSpace(q.Query)
	if q.BeforeID != "" && !domain.ValidID(q.BeforeID) || !utf8.ValidString(q.Query) || strings.ContainsRune(q.Query, '\x00') || utf8.RuneCountInString(q.Query) > 120 {
		return q, domain.E("invalid_argument", "列表游标或搜索条件无效")
	}
	for _, stamp := range []string{q.From, q.To} {
		if stamp != "" {
			if _, e := time.Parse("2006-01-02", stamp); e != nil {
				return q, domain.E("invalid_argument", "日期筛选无效")
			}
		}
	}
	if q.From != "" && q.To != "" && q.From > q.To {
		return q, domain.E("invalid_argument", "结束日期须不早于开始日期")
	}
	return q, nil
}

func (s *Store) BillingOrdersPage(ctx context.Context, p Principal, query ReadListQuery) (domain.Row, error) {
	q, e := readListQuery([]ReadListQuery{query})
	if e != nil {
		return nil, e
	}
	if q.Status != "" && q.Status != "pending" && q.Status != "paid" && q.Status != "cancelled" {
		return nil, domain.E("invalid_argument", "订单状态无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if e = supportMember(ctx, tx, p, false); e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT id::text,kind,tier,cycle,credits,amount_fen,status,created_at FROM billing_orders WHERE workspace_id=$1 AND ($2::text='' OR status=$2) AND ($3::text='' OR strpos(lower(id::text||' '||tier||' '||kind||' '||CASE tier WHEN 'chenghuai' THEN '澄怀' WHEN 'yishi' THEN '遗世' WHEN 'yufeng' THEN '御风' WHEN 'lingxu' THEN '凌虚' WHEN 'yuhua' THEN '羽化' ELSE '' END),lower($3))>0) AND ($4::text='' OR (created_at,id)<(SELECT created_at,id FROM billing_orders WHERE workspace_id=$1 AND id=NULLIF($4,'')::uuid)) AND ($5::text='' OR created_at>=NULLIF($5,'')::date) AND ($6::text='' OR created_at<NULLIF($6,'')::date+interval '1 day') ORDER BY created_at DESC,id DESC LIMIT 51`, p.WorkspaceID, q.Status, q.Query, q.BeforeID, q.From, q.To)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	items := []domain.Row{}
	for rows.Next() {
		var id, kind, tier, cycle, status string
		var credits, amount int64
		var stamp interface{}
		if e = rows.Scan(&id, &kind, &tier, &cycle, &credits, &amount, &status, &stamp); e != nil {
			return nil, e
		}
		items = append(items, domain.Row{"id": id, "kind": kind, "tier": tier, "cycle": cycle, "credits": credits, "amountFen": amount, "status": status, "createdAt": stamp})
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	cursor := ""
	if len(items) > 50 {
		items = items[:50]
		cursor = items[49]["id"].(string)
	}
	return domain.Row{"items": items, "nextCursor": cursor}, tx.Commit(ctx)
}
