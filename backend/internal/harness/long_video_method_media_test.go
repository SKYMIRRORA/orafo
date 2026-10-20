package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"orafo/internal/objectstore"
)

func longVideoDecode(t *testing.T, file, kind string) []byte {
	t.Helper()
	args := []string{"-nostdin", "-hide_banner", "-v", "error", "-i", file}
	if kind == "video" {
		args = append(args, "-map", "0:v:0", "-an", "-pix_fmt", "rgb24", "-f", "rawvideo", "pipe:1")
	} else {
		args = append(args, "-map", "0:a:0", "-vn", "-c:a", "pcm_s24le", "-ar", "48000", "-ac", "2", "-f", "s24le", "pipe:1")
	}
	command := exec.CommandContext(context.Background(), "ffmpeg", args...)
	var err bytes.Buffer
	command.Stderr = &err
	out, e := command.Output()
	if e != nil {
		t.Fatal("full actual decode", e, err.String())
	}
	return out
}
func longVideoExecuteWithLease(t *testing.T, v longVideoFixture, c domain.Command) domain.Result {
	t.Helper()
	f, ctx := v.f, v.ctx
	needs, e := f.s.RequiredEditLeases(ctx, f.p, c)
	if e != nil {
		t.Fatal(e)
	}
	client, secret, token := domain.ID(), data.Hash(domain.ID()), data.Hash(domain.ID())
	if _, e = f.s.HeartbeatPresence(ctx, f.p, c.ProjectID, client, domain.PresenceHeartbeat{ClientToken: secret, BranchID: c.BranchID, Sequence: 1, State: domain.PresenceState{Surface: "timeline", Activity: "viewing", Selection: []string{}}}); e != nil {
		t.Fatal(e)
	}
	for _, need := range needs.Required {
		current, e := f.s.EditLease(ctx, f.p, c.ProjectID, need.ResourceKind, need.ResourceID)
		if e != nil {
			t.Fatal(e)
		}
		got, e := f.s.ApplyLeaseAction(ctx, f.p, c.ProjectID, need.ResourceKind, need.ResourceID, domain.LeaseAction{OperationID: domain.ID(), Action: "acquire", ClientID: client, ClientToken: secret, Token: token, ExpectedGeneration: current.Generation})
		if e != nil || got.Proof == nil {
			t.Fatal(e, got)
		}
		c.EditLeases = append(c.EditLeases, *got.Proof)
	}
	result, e := f.s.Execute(ctx, f.p, c)
	if e != nil {
		t.Fatal(e)
	}
	return result
}

func TestLongVideoPGActualTwoRatiosFullDecodeReopenCaptionEdit(t *testing.T) {
	v := newLongVideoFixture(t)
	f, ctx := v.f, v.ctx
	adoption := longVideoAdoptFixture(t, v)
	service := media.NewPlanService(f.s, v.files)
	t.Cleanup(service.Close)
	for _, out := range adoption.LongVideo.Outputs {
		t.Run(out.Format, func(t *testing.T) {
			width, height := 320, 180
			if out.Format == "vertical" {
				width, height = 180, 320
			}
			options := media.Options{Mode: "final", Width: width, Height: height}
			snap, plan, e := service.CompileV3(ctx, f.p, f.project.ID, out.BranchID, options)
			if e != nil {
				t.Fatal(e)
			}
			dir := t.TempDir()
			file := filepath.Join(dir, "original.mp4")
			report, e := media.RenderFromPlanV3(ctx, plan, service.Resolver(f.p), file, service.Compiler)
			if e != nil {
				t.Fatal("original final video renderer", e)
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				t.Fatal(e)
			}
			facts, e := media.CheckMethodRenderedVideoBytes(ctx, raw, plan.Output, 6000)
			if e != nil {
				t.Fatal("actual full final video proof", e)
			}
			originalRGB, originalPCM := longVideoDecode(t, file, "video"), longVideoDecode(t, file, "audio")
			// The original checked renderer allows AAC's complete final packet
			// (up to 2048 padding samples). Keep and compare it in full instead
			// of trimming bytes to make an invented exact-WAV condition pass.
			if len(originalRGB) != width*height*3*150 || len(originalPCM) != int(facts.DecodedAudioSamples)*6 || facts.DecodedAudioSamples < plan.Output.AudioSampleCount || facts.DecodedAudioSamples-plan.Output.AudioSampleCount > 2048 {
				t.Fatal("full decoded duration differs", len(originalRGB), len(originalPCM))
			}
			longVideoWire(t, "render-plan", plan)
			longVideoWire(t, "render-report", report)
			longVideoWire(t, "decoded-facts", facts)
			prepared := map[string]domain.Row{}
			for _, a := range snap.Assets {
				id := domain.String(a, "id")
				physical, e := v.files.Resolve(ctx, f.p, id)
				if e != nil {
					t.Fatal(e)
				}
				sha, size, e := objectstore.HashFileContext(ctx, physical)
				if e != nil || sha != domain.String(a, "sha256") || size != int64(domain.Number(a, "size")) {
					t.Fatal("source bytes replaced", e)
				}
				prepared[id], e = f.s.Asset(ctx, f.p, id)
				if e != nil {
					t.Fatal(e)
				}
			}
			imported, e := f.s.ImportProject(ctx, f.p, domain.ID(), domain.LongVideoMethodHash(snap), "真实本机短片回开", snap, prepared, json.RawMessage(`{"syntheticProvider":true,"actualLocalMedia":true,"humanListeningApproved":false}`))
			if e != nil {
				t.Fatal(e)
			}
			reopen, replan, e := service.CompileV3(ctx, f.p, imported.Project.ID, imported.Project.BranchID, options)
			if e != nil {
				t.Fatal(e)
			}
			refile := filepath.Join(dir, "reopened.mp4")
			if _, e = media.RenderFromPlanV3(ctx, replan, service.Resolver(f.p), refile, service.Compiler); e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(originalRGB, longVideoDecode(t, refile, "video")) || !bytes.Equal(originalPCM, longVideoDecode(t, refile, "audio")) {
				t.Fatal("whole decoded reopened media differs")
			}
			var caption domain.Row
			for _, c := range reopen.Captions {
				if domain.Number(c, "startTick") == 0 {
					caption = c
				}
			}
			if caption == nil {
				t.Fatal("reopened editable caption absent")
			}
			id := domain.String(caption, "id")
			command := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: imported.Project.ID, BranchID: imported.Project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "caption.upsert", Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{id: int64(domain.Number(caption, "revision"))}, Payload: marshal(domain.Row{"id": id, "startTick": caption["startTick"], "endTick": caption["endTick"], "timebase": 1000, "text": "作者再编辑：条件仍完整保留。"})}
			result := longVideoExecuteWithLease(t, v, command)
			longVideoWire(t, "caption-edit-result", result)
			changed, edited, e := service.CompileV3(ctx, f.p, imported.Project.ID, imported.Project.BranchID, options)
			if e != nil {
				t.Fatal(e)
			}
			editedfile := filepath.Join(dir, "edited.mp4")
			if _, e = media.RenderFromPlanV3(ctx, edited, service.Resolver(f.p), editedfile, service.Compiler); e != nil {
				t.Fatal(e)
			}
			editedRGB, editedPCM := longVideoDecode(t, editedfile, "video"), longVideoDecode(t, editedfile, "audio")
			if bytes.Equal(originalRGB, editedRGB) || !bytes.Equal(originalPCM, editedPCM) {
				t.Fatal("actual caption edit must change picture and retain full source sound")
			}
			// H.264 prediction may change later decoded pixels after an earlier glyph
			// changes. Verify duration and the actual unchanged media plan instead of
			// making a false lossless-pixel promise about separately encoded exports.
			if len(editedRGB) != len(originalRGB) || !reflect.DeepEqual(replan.Usages, edited.Usages) || !reflect.DeepEqual(replan.Sources, edited.Sources) {
				t.Fatal("caption edit changed original retained media")
			}
			if _, e = data.ValidateArchiveGraph(changed); e != nil {
				t.Fatal(e)
			}
			longVideoWire(t, "edited-source", changed)
			longVideoWire(t, "edited-plan", edited)
		})
	}
}
