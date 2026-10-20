package data

import (
	"context"
	"orafo/internal/domain"
	"testing"
)

func TestProjectTemplatesAreAtomicIdempotentEditableAndEmptyOfFakeMedia(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	for _, kind := range []string{"visual", "narrative", "audio", "blank"} {
		t.Run(kind, func(t *testing.T) {
			operation := domain.ID()
			a, e := s.CreateProjectOperation(ctx, p, "任务结构", kind, "目标", operation)
			if e != nil {
				t.Fatal(e)
			}
			b, e := s.CreateProjectOperation(ctx, p, "任务结构", kind, "目标", operation)
			if e != nil || a.ID != b.ID {
				t.Fatal("template creation retry duplicated project", e)
			}
			snap, e := s.Snapshot(ctx, p, a.ID)
			if e != nil {
				t.Fatal(e)
			}
			if len(snap.Assets) != 0 || len(snap.Takes) != 0 {
				t.Fatal("template fabricated assets")
			}
			if len(snap.History) != 1 {
				t.Fatal("template not atomically logged as project.create")
			}
			switch kind {
			case "visual":
				if len(snap.Entities) != 1 || snap.Entities[0]["type"] != "design" {
					t.Fatal("missing visual artboard")
				}
				props := domain.DecodeRow(snap.Entities[0]["properties"])
				if domain.Number(props, "width") != 1080 || len(props["elements"].([]any)) != 0 {
					t.Fatal("artboard isn't editable empty source")
				}
			case "narrative":
				if len(snap.Entities) != 5 || len(snap.Clips) != 4 {
					t.Fatal("missing script or four animatic shots")
				}
				for _, clip := range snap.Clips {
					if clip["kind"] != "placeholder" || domain.Number(clip, "durationTick") != 4000 || clip["takeId"] != nil {
						t.Fatal("placeholder uses fabricated media")
					}
				}
			case "audio":
				if len(snap.Entities) != 2 {
					t.Fatal("missing audio starting slots")
				}
			case "blank":
				if len(snap.Entities) != 0 {
					t.Fatal("blank template should stay blank")
				}
			}
		})
	}
}
