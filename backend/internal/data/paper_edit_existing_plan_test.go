package data

import (
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"testing"
)

func peID(s string) string { return uuid.NewSHA1(uuid.NameSpaceOID, []byte("pe:"+s)).String() }
func peFixture() (paperExistingInput, domain.PaperExistingRequest) {
	scope := domain.PaperExistingScope{WorkspaceID: peID("w"), ActorID: peID("a"), ProjectID: peID("p"), BranchID: peID("b"), TimelineID: peID("tl"), ProjectRevision: 8, BranchRevision: 8, TimelineRevision: 1}
	doc := domain.TranscriptDocument{SchemaVersion: 1, Language: "en", Granularity: "sentence", Speakers: []domain.TranscriptSpeaker{{ID: "s", Label: "Synthetic"}}, Segments: []domain.TranscriptSegment{{ID: peID("open"), StartTick: 0, EndTick: 4000, Text: "Keep the opening.", SpeakerID: "s", Alignment: "human_checked"}, {ID: peID("mid"), StartTick: 4000, EndTick: 6000, Text: "Delete this line.", SpeakerID: "s", Alignment: "human_checked"}, {ID: peID("end"), StartTick: 6000, EndTick: 12000, Text: "Keep the ending.", SpeakerID: "s", Alignment: "human_checked"}}}
	src := domain.TranscriptSource{EntityID: peID("entity"), EntityRevision: 1, TakeID: peID("take"), TakeRevision: 1, AssetID: peID("asset"), SHA256: strings.Repeat("a", 64), Name: "Synthetic TTS", MIME: "video/quicktime", DurationTick: 12000, StartTick: 0, EndTick: 12000, Timebase: 1000}
	tr := domain.Row{"id": peID("tr"), "revision": float64(2), "document": asRow(doc), "source": asRow(src)}
	clip := domain.Row{"id": peID("target"), "entity_id": src.EntityID, "take_id": src.TakeID, "kind": "media", "track_id": peID("A"), "timeline_id": scope.TimelineID, "start_tick": float64(0), "source_in_tick": float64(0), "duration_tick": float64(12000), "timebase": float64(1000), "source_timebase": float64(1000), "playback_rate": domain.Row{"numerator": float64(1), "denominator": float64(1)}, "volume": float64(1), "revision": float64(3), "visual": nil, "audio_fades": nil, "picture_motion": nil}
	caps := []domain.Row{}
	for _, s := range doc.Segments {
		caps = append(caps, domain.Row{"id": peID("cap:" + s.ID), "timeline_id": scope.TimelineID, "start_tick": float64(s.StartTick), "end_tick": float64(s.EndTick), "timebase": float64(1000), "text": s.Text, "revision": float64(1), "style": nil, "source_anchor": domain.Row{"transcriptId": tr["id"], "transcriptRevision": tr["revision"], "segmentId": s.ID, "usageId": clip["id"], "usageRevision": clip["revision"], "takeId": src.TakeID, "assetId": src.AssetID, "sourceStartTick": float64(s.StartTick), "sourceEndTick": float64(s.EndTick), "needsReview": false}})
	}
	in := paperExistingInput{Scope: scope, Source: domain.PaperExistingSource{TranscriptID: peID("tr"), TranscriptRevision: 2, TranscriptDigest: domain.PaperExistingHash(doc), EntityID: src.EntityID, TakeID: src.TakeID, AssetID: src.AssetID, SHA256: src.SHA256, Size: 1234, MimeType: src.MIME, DurationTick: 12000}, Document: doc, Clips: []domain.Row{clip}, Tracks: []domain.Row{{"id": peID("A"), "revision": float64(1), "locked": false, "kind": "video"}, {"id": peID("B"), "revision": float64(1), "locked": false, "kind": "video"}}, Captions: caps, Transcripts: []domain.Row{tr}, Entities: []domain.Row{{"id": src.EntityID, "title": "Synthetic dialogue"}}}
	r := domain.PaperExistingRequest{SchemaVersion: 1, CommandID: peID("cmd"), BranchID: scope.BranchID, TargetUsageID: peID("target"), TranscriptID: peID("tr"), TranscriptRevision: 2, SegmentID: peID("mid"), Mode: "gap", TrackIDs: []string{}, Companions: []domain.PaperExistingCompanion{}}
	return in, r
}
func peCompile(t *testing.T, in paperExistingInput, r domain.PaperExistingRequest) domain.PaperExistingPreview {
	t.Helper()
	p, e := buildPaperExisting(in, r)
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestPaperExistingGapRippleCaptions(t *testing.T) {
	for _, mode := range []string{"gap", "ripple"} {
		t.Run(mode, func(t *testing.T) {
			in, r := peFixture()
			before := domain.PaperExistingHash(in)
			r.Mode = mode
			if mode == "ripple" {
				r.TrackIDs = []string{peID("A")}
			}
			p := peCompile(t, in, r)
			if before != domain.PaperExistingHash(in) {
				t.Fatal("mutated input")
			}
			wantEnd, rightStart := int64(12000), int64(6000)
			if mode == "ripple" {
				wantEnd, rightStart = 10000, 4000
			}
			if len(p.Plan.Effects) != 1 || p.Plan.Effects[0].Action != "split" || len(p.Plan.Changes) != 5 || p.Plan.ProgramDurationAfterTick != wantEnd || p.Plan.RemovedTargetDurationTick != 2000 {
				t.Fatalf("wrong plan %+v", p.Plan)
			}
			right := p.Plan.Effects[0].After[1]
			if right.StartTick != rightStart || right.SourceStartTick != 6000 || right.SourceEndTick != 12000 {
				t.Fatal("wrong source/timeline mapping")
			}
			found := false
			for _, ch := range p.Plan.Changes {
				if ch.ResourceID == peID("cap:"+peID("mid")) && ch.After != nil {
					t.Fatal("deleted caption retained")
				}
				if ch.ResourceID == peID("cap:"+peID("end")) {
					found = true
					if timelineTick(ch.After, "start_tick") != rightStart || domain.String(asRow(ch.After["source_anchor"]), "usageId") != right.UsageID || ch.After["text"] != "Keep the ending." {
						t.Fatal("caption incorrectly rebound")
					}
				}
			}
			if !found {
				t.Fatal("missing caption effect")
			}
			if !reflect.DeepEqual(p, peCompile(t, in, r)) {
				t.Fatal("unstable plan/ids")
			}
		})
	}
}
func TestPaperExistingOtherUsageProgramDelta(t *testing.T) {
	in, r := peFixture()
	other := cloneTimelineRow(in.Clips[0])
	other["id"] = peID("other")
	other["track_id"] = peID("B")
	other["start_tick"] = float64(40000)
	in.Clips = append(in.Clips, other)
	r.Mode = "ripple"
	r.TrackIDs = []string{peID("A")}
	p := peCompile(t, in, r)
	if p.Plan.ProgramDurationBeforeTick != 52000 || p.Plan.ProgramDurationAfterTick != 52000 || p.Plan.ActualProgramDurationDelta != 0 {
		t.Fatal("false whole program shortening")
	}
	for _, c := range p.Plan.Changes {
		if c.ResourceID == peID("other") {
			t.Fatal("same asset changed on unselected track")
		}
	}
	r.TrackIDs = append(r.TrackIDs, peID("B"))
	p = peCompile(t, in, r)
	found := false
	for _, e := range p.Plan.Effects {
		if e.UsageID == peID("other") {
			found = true
			if e.Action != "move" || e.After[0].StartTick != 38000 || e.Reason != "selected-track" {
				t.Fatal("future usage effect")
			}
		}
	}
	if !found || p.Plan.ActualProgramDurationDelta != -2000 {
		t.Fatal("missing ripple effect")
	}
}
func TestPaperExistingRejectsAmbiguity(t *testing.T) {
	tests := []struct {
		name, code string
		mutate     func(*paperExistingInput, *domain.PaperExistingRequest)
	}{
		{"alignment", "paper_existing_alignment_required", func(i *paperExistingInput, r *domain.PaperExistingRequest) {
			i.Document.Segments[1].Alignment = "provider"
		}},
		{"partial", "paper_existing_partial_segment", func(i *paperExistingInput, r *domain.PaperExistingRequest) {
			i.Clips[0]["source_in_tick"] = float64(5000)
			i.Clips[0]["duration_tick"] = float64(7000)
		}},
		{"rate alias", "paper_existing_unsupported", func(i *paperExistingInput, r *domain.PaperExistingRequest) {
			i.Clips[0]["playback_rate"] = domain.Row{"numerator": 2, "denominator": 2}
		}},
		{"rate033", "paper_existing_unsupported", func(i *paperExistingInput, r *domain.PaperExistingRequest) {
			i.Clips[0]["playback_rate"] = domain.Row{"numerator": 33, "denominator": 100}
		}},
		{"track locked", "track_locked", func(i *paperExistingInput, r *domain.PaperExistingRequest) { i.Tracks[0]["locked"] = true }},
		{"wrongbranch", "scope_mismatch", func(i *paperExistingInput, r *domain.PaperExistingRequest) { r.BranchID = peID("wrong") }},
		{"stale transcript", "paper_existing_source_changed", func(i *paperExistingInput, r *domain.PaperExistingRequest) { r.TranscriptRevision++ }},
		{"edited deletion", "paper_existing_caption_conflict", func(i *paperExistingInput, r *domain.PaperExistingRequest) { i.Captions[1]["text"] = "Hand written" }},
		{"stale caption", "paper_existing_caption_conflict", func(i *paperExistingInput, r *domain.PaperExistingRequest) {
			a := asRow(i.Captions[1]["source_anchor"])
			a["needsReview"] = true
			i.Captions[1]["source_anchor"] = a
		}},
		{"partial caption", "paper_existing_caption_conflict", func(i *paperExistingInput, r *domain.PaperExistingRequest) {
			i.Captions[1]["start_tick"] = float64(4500)
		}},
		{"companion absent", "paper_existing_companion_required", func(i *paperExistingInput, r *domain.PaperExistingRequest) {
			b := cloneTimelineRow(i.Clips[0])
			b["id"] = peID("other")
			b["track_id"] = peID("B")
			i.Clips = append(i.Clips, b)
		}},
	}
	for _, v := range tests {
		t.Run(v.name, func(t *testing.T) {
			in, r := peFixture()
			v.mutate(&in, &r)
			before := domain.PaperExistingHash(in)
			_, e := buildPaperExisting(in, r)
			var de *domain.Error
			if !errors.As(e, &de) || de.Code != v.code {
				t.Fatalf("want %s got %v", v.code, e)
			}
			if domain.PaperExistingHash(in) != before {
				t.Fatal("failed planner mutated input")
			}
		})
	}
}
func TestPaperExistingExplicitCompanionAndRetainedText(t *testing.T) {
	in, r := peFixture()
	in.Captions[2]["text"] = "Edited ending stays"
	b := cloneTimelineRow(in.Clips[0])
	b["id"] = peID("broll")
	b["track_id"] = peID("B")
	in.Clips = append(in.Clips, b)
	r.Companions = []domain.PaperExistingCompanion{{UsageID: peID("broll"), Strategy: "keep-absolute"}}
	p := peCompile(t, in, r)
	for _, c := range p.Plan.Changes {
		if c.ResourceID == peID("broll") {
			t.Fatal("kept companion edited")
		}
		if c.ResourceID == peID("cap:"+peID("end")) && c.After["text"] != "Edited ending stays" {
			t.Fatal("retained caption text replaced")
		}
	}
	r.Companions[0].Strategy = "follow-cut"
	p = peCompile(t, in, r)
	if len(p.Plan.Effects) != 2 {
		t.Fatal("explicit companion omitted")
	}
	r.Mode = "ripple"
	r.TrackIDs = []string{peID("A")}
	_, e := buildPaperExisting(in, r)
	var de *domain.Error
	if !errors.As(e, &de) || de.Code != "paper_existing_companion_conflict" {
		t.Fatal(e)
	}
}
func TestPaperExistingStrictRequest(t *testing.T) {
	_, r := peFixture()
	raw, _ := json.Marshal(r)
	for _, bad := range []string{strings.Replace(string(raw), `"mode":"gap"`, `"mode":"gap","mode":"ripple"`, 1), strings.Replace(string(raw), `"companions":[]`, `"companions":null`, 1), strings.Replace(string(raw), `"mode":"gap"`, `"mode":"gap","unexpected":true`, 1)} {
		var got domain.PaperExistingRequest
		if json.Unmarshal([]byte(bad), &got) == nil {
			t.Fatal("accepted malformed request")
		}
	}
	var got domain.PaperExistingRequest
	if e := json.Unmarshal(raw, &got); e != nil {
		t.Fatal(e)
	}
}
func TestPaperExistingKeptCompanionUsesActualRate(t *testing.T) {
	in, r := peFixture()
	other := cloneTimelineRow(in.Clips[0])
	other["id"] = peID("fast")
	other["track_id"] = peID("B")
	other["duration_tick"] = float64(6000)
	other["playback_rate"] = domain.Row{"numerator": float64(2), "denominator": float64(1)}
	in.Clips = append(in.Clips, other)
	r.Companions = []domain.PaperExistingCompanion{{UsageID: peID("fast"), Strategy: "keep-absolute"}}
	p := peCompile(t, in, r)
	found := false
	for _, e := range p.Plan.Effects {
		if e.UsageID == peID("fast") {
			found = true
			if e.Before.SourceEndTick != 12000 || e.After[0].SourceEndTick != 12000 {
				t.Fatal("2x companion source range falsely reported at 1x")
			}
		}
	}
	if !found {
		t.Fatal("missing companion")
	}
}
func TestPaperExistingUnselectedTimebaseAndFractionalSourceFailClosed(t *testing.T) {
	for _, name := range []string{"timebase", "source-timebase", "source-fraction"} {
		t.Run(name, func(t *testing.T) {
			in, r := peFixture()
			other := cloneTimelineRow(in.Clips[0])
			other["id"] = peID("unselected")
			other["track_id"] = peID("B")
			other["start_tick"] = float64(40000)
			switch name {
			case "timebase":
				other["timebase"] = float64(48000)
			case "source-timebase":
				other["source_timebase"] = float64(48000)
			case "source-fraction":
				other["duration_tick"] = float64(1001)
				other["playback_rate"] = domain.Row{"numerator": float64(33), "denominator": float64(100)}
			}
			in.Clips = append(in.Clips, other)
			_, e := buildPaperExisting(in, r)
			var de *domain.Error
			if !errors.As(e, &de) || de.Code != "paper_existing_unsupported" {
				t.Fatalf("misleading program/source duration %v", e)
			}
		})
	}
}
func TestPaperExistingLockedCaptionTrack(t *testing.T) {
	in, r := peFixture()
	in.Tracks = append(in.Tracks, domain.Row{"id": peID("captiontrack"), "kind": "caption", "locked": true, "revision": float64(1)})
	_, e := buildPaperExisting(in, r)
	var de *domain.Error
	if !errors.As(e, &de) || de.Code != "track_locked" {
		t.Fatal(e)
	}
}
