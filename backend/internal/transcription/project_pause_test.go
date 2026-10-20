package transcription

import (
	"context"
	"testing"
)

func TestTranscriptionProjectPauseStopsUnsentButKeepsLateReceipt(t *testing.T) {
	t.Run("unsent rejected without provider call", func(t *testing.T) {
		a, j := setup(t)
		ctx := context.Background()
		if _, e := a.Store.Pool.Exec(ctx, `UPDATE projects SET paused_at=now(),paused_by=$2,pause_reason='明确暂停' WHERE id=$1`, j.ProjectID, j.ActorID); e != nil {
			t.Fatal(e)
		}
		if e := a.Execute(ctx, j.ID); e != nil {
			t.Fatal(e)
		}
		now, e := a.job(ctx, j.ID)
		if e != nil || now.State != "failed" || a.Gateway.(*fakeASR).calls.Load() != 0 {
			t.Fatal(now, e)
		}
		var code string
		a.Store.Pool.QueryRow(ctx, `SELECT error_code FROM transcription_jobs WHERE id=$1`, j.ID).Scan(&code)
		if code != "PROJECT_PRODUCTION_PAUSED" {
			t.Fatal(code)
		}
	})
	t.Run("already dispatched receipt persists after pause", func(t *testing.T) {
		a, j := setup(t)
		ctx := context.Background()
		f := a.Gateway.(*fakeASR)
		f.after = func() {
			if _, e := a.Store.Pool.Exec(ctx, `UPDATE projects SET paused_at=now(),paused_by=$2,pause_reason='请求发出后暂停' WHERE id=$1`, j.ProjectID, j.ActorID); e != nil {
				t.Fatal(e)
			}
		}
		if e := a.Execute(ctx, j.ID); e != nil {
			t.Fatal(e)
		}
		now, e := a.job(ctx, j.ID)
		if e != nil || now.State != "ready" || f.calls.Load() != 1 {
			t.Fatal(now, e)
		}
		var captions, selected int
		a.Store.Pool.QueryRow(ctx, `SELECT count(*) FROM captions WHERE project_id=$1`, j.ProjectID).Scan(&captions)
		a.Store.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE project_id=$1 AND selected`, j.ProjectID).Scan(&selected)
		if captions != 0 || selected != 0 {
			t.Fatal("late receipt auto-applied work", captions, selected)
		}
		if e = a.Execute(ctx, j.ID); e != nil || f.calls.Load() != 1 {
			t.Fatal("paid retry", e)
		}
	})
}
