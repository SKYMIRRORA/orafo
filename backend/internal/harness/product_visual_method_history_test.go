package harness

import (
	"context"
	"strings"
	"testing"
)

func TestProductVisualMethodHistoryOneParentExcludesBackgroundAndRender(t *testing.T) {
	f := newProductMethodFixture(t)
	ctx := context.Background()
	skillID := strings.Split(f.request.SkillRef, "@")[0]
	count := func(want int64) {
		t.Helper()
		got, e := f.a.Repo.methodHistoricalRuns(ctx, f.scope, skillID)
		if e != nil || got != want {
			t.Fatal("method history", got, want, e)
		}
	}
	count(0)
	admitted, pin := f.selectedBackground(t)
	count(1)
	design := f.previewDesign(t, f.designRequest(t, admitted, pin, "square"))
	f.applyDesign(t, design)
	f.acceptRender(t, f.renderRequest(t, admitted, design))
	count(1)
	// Historical catalog tags on any implementation Run must never double count
	// one admitted production. Use real background/render associations above.
	var runs []string
	rows, e := f.store.Pool.Query(ctx, `SELECT p.run_id FROM production_plans p WHERE p.id=$1
 UNION SELECT run_id FROM product_visual_method_backgrounds WHERE invocation_id=$1
 UNION SELECT p.run_id FROM production_plans p JOIN product_visual_method_renders r ON r.render_id=p.id WHERE r.invocation_id=$1
 UNION SELECT b.run_id FROM product_visual_render_bindings b JOIN product_visual_method_renders r ON r.render_id=b.plan_id WHERE r.invocation_id=$1`, admitted.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			t.Fatal(e)
		}
		runs = append(runs, id)
	}
	rows.Close()
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	if len(runs) != 4 {
		t.Fatal("expected actual method parent, background, local render parent and child", runs)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{skillRef}',to_jsonb($1::text),true) WHERE id=ANY($2::text[])`, f.request.SkillRef, runs); e != nil {
		t.Fatal(e)
	}
	count(1)
	if f.calls.Load() != 1 {
		t.Fatal("history triggered an extra provider operation", f.calls.Load())
	}
}
