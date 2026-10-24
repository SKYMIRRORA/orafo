package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
)

func creativeTeamConfigurationDifferences(left, right json.RawMessage) ([]creativeteam.ConfigurationDifference, error) {
	var l, r map[string]json.RawMessage
	if err := json.Unmarshal(left, &l); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(right, &r); err != nil {
		return nil, err
	}
	keys := map[string]bool{}
	for k := range l {
		keys[k] = true
	}
	for k := range r {
		keys[k] = true
	}
	ordered := []string{}
	for k := range keys {
		ordered = append(ordered, k)
	}
	sort.Strings(ordered)
	out := []creativeteam.ConfigurationDifference{}
	for _, k := range ordered {
		a, b := l[k], r[k]
		if a == nil {
			a = json.RawMessage(`null`)
		}
		if b == nil {
			b = json.RawMessage(`null`)
		}
		var av, bv any
		if err := json.Unmarshal(a, &av); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(b, &bv); err != nil {
			return nil, err
		}
		if !reflect.DeepEqual(av, bv) {
			out = append(out, creativeteam.ConfigurationDifference{Field: k, Left: a, Right: b})
		}
	}
	return out, nil
}
func creativeTeamInsightRevisionTx(ctx context.Context, tx pgx.Tx, p Principal, kind, key string, revision int64) (creativeteam.InsightRef, json.RawMessage, error) {
	ref := creativeteam.InsightRef{Kind: kind, ID: key, Revision: revision}
	var raw json.RawMessage
	err := tx.QueryRow(ctx, `SELECT digest,document FROM creative_team_revisions WHERE workspace_id=$1 AND kind=$2 AND key=$3 AND revision=$4`, p.WorkspaceID, kind, key, revision).Scan(&ref.Digest, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		err = domain.E("not_found", "固定配置版本不存在")
	}
	return ref, raw, err
}
func creativeTeamAddObservation(side *creativeteam.ComparisonSide, v creativeteam.TraceSummary) {
	side.ObservedGenerations++
	if v.State == "succeeded" {
		side.Succeeded++
	}
	if v.State == "failed" {
		side.Failed++
	}
	side.UnknownAttempts += v.Usage.UnknownAttempts
	side.Usage.InputTokens += v.Usage.InputTokens
	side.Usage.OutputTokens += v.Usage.OutputTokens
	side.Usage.ReportedAttempts += v.Usage.ReportedAttempts
	side.Usage.UnknownAttempts += v.Usage.UnknownAttempts
	side.Usage.HeldCredits += v.Usage.HeldCredits
	side.Usage.SettledCredits += v.Usage.SettledCredits
	side.Usage.HeldOperations += v.Usage.HeldOperations
	side.Usage.SettledOperations += v.Usage.SettledOperations
	side.Usage.ReleasedOperations += v.Usage.ReleasedOperations
	if v.SourceDigest != "" {
		for _, d := range side.SourceDigests {
			if d == v.SourceDigest {
				return
			}
		}
		side.SourceDigests = append(side.SourceDigests, v.SourceDigest)
		sort.Strings(side.SourceDigests)
	}
}
func creativeTeamComparisonUsage(side *creativeteam.ComparisonSide) {
	side.Usage.CostStatus = "unreported"
	if side.Usage.HeldOperations > 0 {
		side.Usage.CostStatus = "pending"
	} else if side.Usage.SettledOperations > 0 {
		side.Usage.CostStatus = "reported"
	} else if side.Usage.ReleasedOperations > 0 {
		side.Usage.CostStatus = "released"
	}
}

// Statistics describe only this explicit observation page. They are never a
// ranking, an auto-release decision or evidence of a causal improvement.
func (s *Store) CreativeTeamComparison(ctx context.Context, p Principal, q creativeteam.ComparisonQuery) (creativeteam.ConfigurationComparison, error) {
	out := creativeteam.ConfigurationComparison{Differences: []creativeteam.ConfigurationDifference{}, ObservedAt: time.Now().UTC(), Notice: "仅汇总本页真实观察和人工评价；不同输入不能作因果比较。即使输入相同，也未经受控试验，不自动判胜、启用、采用或调用模型。"}
	if (q.Kind != "definition" && q.Kind != "recipe") || q.Key == "" || len(q.Key) > 100 || q.LeftRevision < 1 || q.RightRevision < 1 || q.LeftRevision == q.RightRevision {
		return out, domain.E("invalid_argument", "请选择同一配置的两个不同固定版本")
	}
	limit, err := creativeTeamInsightLimit(q.Limit)
	if err != nil {
		return out, err
	}
	scope := creativeTeamInsightScopeHash(p, q.TraceQuery, fmt.Sprintf("comparison:%s:%s:%d:%d", q.Kind, q.Key, q.LeftRevision, q.RightRevision))
	c, err := creativeTeamInsightDecodeCursor(q.Cursor, scope)
	if err != nil {
		return out, err
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = creativeTeamInsightAuthorizeTx(ctx, tx, p, q.TraceQuery); err != nil {
		return out, err
	}
	var l, r json.RawMessage
	out.Left.Ref, l, err = creativeTeamInsightRevisionTx(ctx, tx, p, q.Kind, q.Key, q.LeftRevision)
	if err != nil {
		return out, err
	}
	out.Right.Ref, r, err = creativeTeamInsightRevisionTx(ctx, tx, p, q.Kind, q.Key, q.RightRevision)
	if err != nil {
		return out, err
	}
	out.Differences, err = creativeTeamConfigurationDifferences(l, r)
	if err != nil {
		return out, err
	}
	out.Left.SourceDigests = []string{}
	out.Right.SourceDigests = []string{}
	// The field path is chosen from a closed server-side enum, never user SQL.
	path := "{creativeTeam,definitionRef}"
	if q.Kind == "recipe" {
		path = "{creativeTeam,recipeRef}"
	}
	left, _ := json.Marshal(out.Left.Ref)
	right, _ := json.Marshal(out.Right.Ref)
	args := []any{p.WorkspaceID, p.UserID, q.ProjectID, q.BranchID, left, right}
	where := ` AND (b.binding#>'` + path + `'=$5::jsonb OR b.binding#>'` + path + `'=$6::jsonb)`
	if q.Cursor != "" {
		where += ` AND (g.created_at,g.task_id,g.generation)<($7,$8,$9)`
		args = append(args, c.At, c.ID, c.Generation)
	}
	args = append(args, limit+1)
	rows, err := tx.Query(ctx, `SELECT `+creativeTeamTraceColumns+creativeTeamTraceFrom+` WHERE `+creativeTeamTraceWhere+where+fmt.Sprintf(` ORDER BY g.created_at DESC,g.task_id DESC,g.generation DESC LIMIT $%d`, len(args)), args...)
	if err != nil {
		return out, err
	}
	observations := []creativeteam.TraceSummary{}
	for rows.Next() {
		v, e := creativeTeamScanTrace(rows)
		if e != nil {
			rows.Close()
			return out, e
		}
		observations = append(observations, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	more := len(observations) > limit
	if more {
		observations = observations[:limit]
	}
	missingSource := false
	for _, v := range observations {
		ref := v.DefinitionRef
		if q.Kind == "recipe" {
			ref = v.RecipeRef
		}
		side := &out.Left
		if ref != nil && reflect.DeepEqual(*ref, out.Right.Ref) {
			side = &out.Right
		}
		creativeTeamAddObservation(side, v)
		if v.SourceDigest == "" {
			missingSource = true
		}
		// One annotation belongs to one actual task generation; list pagination
		// does not duplicate its contribution and no private comment is projected.
		var evaluations, scores int
		err = tx.QueryRow(ctx, `SELECT count(*),COALESCE(sum(score),0) FROM creative_team_evaluations WHERE workspace_id=$1 AND user_id=$2 AND project_id=$3 AND branch_id=$4 AND task_id::text=$5 AND generation=$6 AND run_id::text=$7`, p.WorkspaceID, p.UserID, q.ProjectID, q.BranchID, v.TaskID, v.Generation, v.RunID).Scan(&evaluations, &scores)
		if err != nil {
			return out, err
		}
		side.Evaluations += evaluations
		side.ScoreTotal += scores
	}
	creativeTeamComparisonUsage(&out.Left)
	creativeTeamComparisonUsage(&out.Right)
	next := ""
	if more {
		last := observations[len(observations)-1]
		next = creativeTeamInsightEncodeCursor(creativeTeamInsightCursor{Scope: scope, At: last.CreatedAt, ID: last.TaskID, Generation: last.Generation})
	}
	out.Coverage = creativeTeamInsightCoverage(len(observations), limit, more, next)
	out.SameObservedInputs = !missingSource && !more && q.Cursor == "" && len(out.Left.SourceDigests) > 0 && reflect.DeepEqual(out.Left.SourceDigests, out.Right.SourceDigests)
	return out, tx.Commit(ctx)
}
