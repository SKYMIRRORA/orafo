package data

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"orafo/internal/domain"
)

func TestProjectDurationUnknownUntilAuthorSetsIt(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	for _, kind := range []string{"blank", "visual", "narrative", "audio"} {
		t.Run(kind, func(t *testing.T) {
			op := domain.ID()
			pr, e := s.CreateProjectOperation(ctx, p, "未指定时长", kind, "静态图或待定制作", op)
			if e != nil {
				t.Fatal(e)
			}
			b, d := currentBrief(t, s, p, pr)
			if d.DurationSeconds != 0 || domain.Number(b, "durationSeconds") != 0 {
				t.Fatalf("invented duration: document=%d scalar=%v", d.DurationSeconds, b["durationSeconds"])
			}
			resolved, e := s.ResolveBriefInputs(ctx, p, pr.ID, pr.BranchID, nil)
			if e != nil || resolved.Document.DurationSeconds != 0 {
				t.Fatalf("context changed unknown duration: %v %+v", e, resolved)
			}
			receipt, e := s.ProjectCreationReceipt(ctx, p, op)
			if e != nil {
				t.Fatal(e)
			}
			d.DurationSeconds = 42
			saveBriefTest(t, s, p, pr, d)
			b, d = currentBrief(t, s, p, pr)
			if d.DurationSeconds != 42 || domain.Number(b, "durationSeconds") != 42 {
				t.Fatal("explicit duration lost")
			}
			replay, e := s.CreateProjectOperation(ctx, p, "未指定时长", kind, "静态图或待定制作", op)
			if e != nil || !reflect.DeepEqual(replay, receipt.Project) {
				t.Fatal("original creation receipt changed", e)
			}
			_, d = currentBrief(t, s, p, pr)
			if d.DurationSeconds != 42 {
				t.Fatal("creation replay reset authored duration")
			}
		})
	}
}

func TestBriefDurationClearHasConsistentProjection(t *testing.T) {
	s, p, pr := fixture(t)
	b, d := currentBrief(t, s, p, pr)
	d.DurationSeconds = 30
	saveBriefTest(t, s, p, pr, d)
	d.DurationSeconds = 0
	saveBriefTest(t, s, p, pr, d)
	b, d = currentBrief(t, s, p, pr)
	if d.DurationSeconds != 0 || domain.Number(b, "durationSeconds") != 0 {
		t.Fatalf("cleared duration fabricated a projection: %+v", b)
	}
	var seconds int
	if e := s.Pool.QueryRow(context.Background(), `SELECT duration_seconds FROM briefs WHERE id=$1`, b["id"]).Scan(&seconds); e != nil || seconds != 0 {
		t.Fatal("SQL projection differs", seconds, e)
	}
	if _, e := s.Pool.Exec(context.Background(), `UPDATE briefs SET duration_seconds=-1 WHERE id=$1`, b["id"]); e == nil {
		t.Fatal("negative duration accepted")
	}
}

func TestBriefDurationMigrationPreservesExistingRecords(t *testing.T) {
	s, p, pr := fixture(t)
	_, d := currentBrief(t, s, p, pr)
	d.DurationSeconds = 30
	saveBriefTest(t, s, p, pr, d)
	before, _ := currentBrief(t, s, p, pr)
	sql, e := os.ReadFile(filepath.Join("..", "..", "migrations", "059_brief_unknown_duration.sql"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(context.Background(), string(sql)); e != nil {
		t.Fatal(e)
	}
	after, _ := currentBrief(t, s, p, pr)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("migration rewrote an existing authored record")
	}
}
