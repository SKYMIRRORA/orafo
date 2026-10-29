package data

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestPrivateStorySeriesPGPortableArchiveOmitsPrivateMetadata(t *testing.T) {
	f := newSeriesPGFixture(t)
	ctx := context.Background()
	if _, e := f.s.Execute(ctx, f.p, f.command); e != nil {
		t.Fatal(e)
	}
	bob := collabMember(t, f.s, f.p, "editor")
	if _, e := f.s.StorySeries(ctx, bob, f.root.ID, f.root.BranchID, f.id); errorCode(e) != "not_found" {
		t.Fatal("other editor read private series", e)
	}
	var original, after string
	query := `SELECT jsonb_build_object('payload',payload,'result',result,'changes',changes,'semanticRequest',semantic_request)::text FROM commands WHERE id=$1`
	if e := f.s.Pool.QueryRow(ctx, query, f.command.CommandID).Scan(&original); e != nil {
		t.Fatal(e)
	}
	var publicCommand string
	if e := f.s.Pool.QueryRow(ctx, `SELECT id::text FROM commands WHERE project_id=$1 AND type='entity.create' ORDER BY id LIMIT 1`, f.root.ID).Scan(&publicCommand); e != nil {
		t.Fatal(e)
	}
	for _, actor := range []Principal{f.p, bob} {
		view, audit, e := f.s.ArchiveSnapshot(ctx, actor, f.root.ID, f.root.BranchID)
		if e != nil {
			t.Fatal(e)
		}
		raw, e := json.Marshal(domain.Row{"snapshot": view, "audit": audit})
		if e != nil {
			t.Fatal(e)
		}
		for _, secret := range []string{f.series.Title, f.sources[0].Pin.ScriptID, f.series.Knowledge[0].ID, f.series.Knowledge[0].Fact.RecordID, "story.series.save", "storySeries"} {
			if strings.Contains(string(raw), secret) {
				t.Fatalf("portable archive leaked private %s to actor %s", secret, actor.UserID)
			}
		}
		if !strings.Contains(string(raw), publicCommand) || !strings.Contains(string(raw), f.sources[2].Pin.EntityID) {
			t.Fatal("public command or editable entity identity lost")
		}
	}
	if e := f.s.Pool.QueryRow(ctx, query, f.command.CommandID).Scan(&after); e != nil || original != after {
		t.Fatal("export rewrote immutable private source receipt", e)
	}
	if receipt, e := f.s.StorySeriesCommandReceipt(ctx, f.p, f.root.ID, f.root.BranchID, f.command.CommandID); e != nil || receipt.Request.CommandID != f.command.CommandID {
		t.Fatal("owner's original private receipt changed", e)
	}
}
