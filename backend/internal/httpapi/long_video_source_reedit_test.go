package httpapi

import (
	"bytes"
	"context"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Compare every PCM sample from original and reimported editable timelines,
// then exercise real leased gain/design edits and a second original source ZIP.
// This verifies bytes and source graphs, never human creative/listening quality.
func longVideoHTTPSourceReedit(t *testing.T, f assetSearchHTTPFixture, variant domain.LongVideoOutputV1, imported domain.Snapshot) {
	t.Helper()
	ctx := context.Background()
	service := media.NewPlanService(f.store, f.api.Assets)
	defer service.Close()
	render := func(project, branch, label string) []byte {
		_, plan, e := service.CompileAudioDelivery(ctx, f.actor, project, branch)
		if e != nil {
			t.Fatal(e)
		}
		if plan.Output.ProgramDurationTick != variant.DurationTick {
			t.Fatal("reopened independent duration differs")
		}
		file := filepath.Join(t.TempDir(), label+".wav")
		if _, e = media.RenderAudioDeliveryV1(ctx, plan, service.Resolver(f.actor), file); e != nil {
			t.Fatal(e)
		}
		raw, e := exec.Command("ffmpeg", "-v", "error", "-i", file, "-f", "s24le", "-acodec", "pcm_s24le", "-ac", "2", "-ar", "48000", "-").Output()
		if e != nil {
			t.Fatal(e)
		}
		return raw
	}
	baseline := render(f.project.ID, variant.BranchID, "original-source")
	project, branch := imported.Project.ID, imported.Project.BranchID
	if !bytes.Equal(baseline, render(project, branch, "reopened-source")) {
		t.Fatal("complete original PCM differs after original source import")
	}
	execute := func(kind string, payload domain.Row, entities []string, revs map[string]int64) {
		c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.actor.WorkspaceID, ProjectID: project, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Type: kind, Scope: domain.Scope{EntityIDs: entities}, ExpectedRevisions: revs, Payload: mustLongVideoHTTPJSON(payload)}
		if kind == "clip.upsert" {
			c.Scope.UsageIDs = []string{domain.String(payload, "id")}
		}
		asRow(t, request(f.api, "POST", "/api/v1/projects/"+project+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, c), f.cookie, f.csrf), 200)
	}
	for _, c := range imported.Clips {
		payload := domain.Row{}
		for _, key := range []string{"id", "timelineId", "entityId", "takeId", "kind", "trackId", "startTick", "sourceInTick", "durationTick", "sourceTimebase", "timebase", "playbackRate", "visual"} {
			if v, ok := c[key]; ok {
				payload[key] = v
			}
		}
		payload["volume"] = 0.5
		execute("clip.upsert", payload, []string{domain.String(c, "entityId")}, map[string]int64{domain.String(c, "id"): int64(domain.Number(c, "revision"))})
	}
	designText := "回开后可编辑标题"
	found := false
	for _, d := range imported.Entities {
		if domain.String(d, "type") != "design" {
			continue
		}
		props := domain.DecodeRow(d["properties"])
		elements, ok := props["elements"].([]any)
		if !ok {
			t.Fatal("native cover layers missing")
		}
		for _, item := range elements {
			layer := domain.DecodeRow(item)
			if domain.String(layer, "type") == "text" {
				layer["text"] = designText
				for k, v := range layer {
					item.(map[string]any)[k] = v
				}
				found = true
			}
		}
		execute("entity.update", domain.Row{"id": d["id"], "properties": props}, []string{domain.String(d, "id")}, map[string]int64{domain.String(d, "id"): int64(domain.Number(d, "revision"))})
	}
	if !found {
		t.Fatal("source native cover text was not editable")
	}
	changed := render(project, branch, "gain-half")
	if len(changed) != len(baseline) {
		t.Fatal("gain changed sample count")
	}
	sample := func(b []byte) int32 {
		v := int32(b[0]) | int32(b[1])<<8 | int32(b[2])<<16
		if v&0x800000 != 0 {
			v -= 1 << 24
		}
		return v
	}
	different := false
	for i := 0; i < len(changed); i += 3 {
		before, got := sample(baseline[i:i+3]), sample(changed[i:i+3])
		delta := got - before/2
		if delta < -1 || delta > 1 {
			t.Fatal("full PCM gain mismatch", i, before, got)
		}
		different = different || before != got
	}
	if !different {
		t.Fatal("real gain did not change waveform")
	}
	w := request(f.api, "GET", "/api/v1/projects/"+project+"/export?format=zip&branchId="+branch, nil, f.cookie, "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	r := asRow(t, importRequest(f.api, w.Body.Bytes(), "短片改稿后第二次回开", domain.ID(), f.cookie, f.csrf), 201)
	next := domain.String(domain.DecodeRow(r["project"]), "id")
	again, e := f.store.Snapshot(ctx, f.actor, next)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(changed, render(next, again.Project.BranchID, "reopened-gain")) {
		t.Fatal("second ZIP changed full edited PCM")
	}
	hasCaption, hasDesign := false, false
	for _, c := range again.Captions {
		hasCaption = hasCaption || domain.String(c, "text") == "真实 ZIP 回开后的作者字幕。"
	}
	for _, d := range again.Entities {
		if domain.String(d, "type") == "design" {
			for _, v := range domain.DecodeRow(d["properties"])["elements"].([]any) {
				hasDesign = hasDesign || domain.String(domain.DecodeRow(v), "text") == designText
			}
		}
	}
	if !hasCaption || !hasDesign {
		t.Fatal("second original source ZIP lost editable caption/cover text")
	}
	if base := os.Getenv("ORAFO_LONG_VIDEO_WIRE"); base != "" {
		dir := filepath.Join(base, t.Name())
		name := "reedit-" + variant.ShortKey + "-" + variant.Format
		if e = os.WriteFile(filepath.Join(dir, name+".orafo.zip"), w.Body.Bytes(), 0600); e != nil {
			t.Fatal(e)
		}
		proof := domain.Row{"actualSourceImport": true, "allPCMSamplesCompared": len(changed) / 3, "actualGain": 0.5, "actualNativeCoverTextEdited": true, "actualCaptionEdited": true, "actualSecondImport": true, "editedZIPBytes": w.Body.Len(), "editedZIPSHA256": data.Hash(w.Body.String()), "humanListeningApproval": false}
		if e = os.WriteFile(filepath.Join(dir, name+".json"), mustLongVideoHTTPJSON(proof), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
