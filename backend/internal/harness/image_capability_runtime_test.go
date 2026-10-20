package harness

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/color"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

type explicitImageFixture struct {
	x        *filmRuntimeFixture
	bodies   []domain.Row
	ordinary int
	status   int
}

func newExplicitImageFixture(t *testing.T) *explicitImageFixture {
	t.Helper()
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	v := &explicitImageFixture{x: newFilmRuntimeFixture(t)}
	raw := coloredPNG(t, 1024, 1024, color.NRGBA{R: 40, G: 20, B: 80, A: 255})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body domain.Row
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if r.URL.Path == "/ordinary" {
			v.ordinary++
			json.NewEncoder(w).Encode(domain.Row{"id": "ordinary-receipt", "data": domain.Row{"image_base64": []string{base64.StdEncoding.EncodeToString(raw)}}})
			return
		}
		v.bodies = append(v.bodies, body)
		if v.status != 0 {
			w.WriteHeader(v.status)
			return
		}
		json.NewEncoder(w).Encode(domain.Row{"id": "seedream-receipt", "model": gateway.SeedreamEditModel, "data": []domain.Row{{"b64_json": base64.StdEncoding.EncodeToString(raw)}}})
	}))
	t.Cleanup(server.Close)
	*v.x.f.a.Gateway = *seedreamLoopbackGateway(server)
	v.x.f.a.Gateway.Image = gateway.Channel{Endpoint: server.URL + "/ordinary", Model: "image-01", APIKey: "offline-only", AllowHTTP: true}
	v.x.f.a.Gateway.ImageProtocol = "minimax"
	// The production asset sink applies this server-owned audit envelope.
	sink := v.x.f.a.Sink
	v.x.f.a.Sink = func(ctx context.Context, run Run, op string, file gateway.Artifact) (string, error) {
		file.Provenance = map[string]any(ArtifactProvenance(run, file.Provenance))
		return sink(ctx, run, op, file)
	}
	return v
}

func (v *explicitImageFixture) referenceRequest() CreateRunRequest {
	in := v.x.request()
	in.TargetObjectID, in.ReferenceAssetIDs = v.x.robot, nil
	in.ImageCapabilityID = gateway.SeedreamReferenceCapability
	return in
}

func TestExplicitImageCapabilityHTTPZeroRefsFrozenWireAndReplay(t *testing.T) {
	v := newExplicitImageFixture(t)
	f, ctx := v.x.f, context.Background()
	in := v.referenceRequest()
	run := f.start(t, in)
	if run.ImageCapabilityID != gateway.SeedreamReferenceCapability || !run.ImageReferencePlan.Valid() || run.ImageCapabilityModel != gateway.SeedreamEditModel || run.ImageCapabilityConfigurationID != run.ImageReferencePlan.ConfigurationDigest {
		t.Fatalf("not frozen: %+v", run)
	}
	var approvedDigest string
	if err := f.s.Pool.QueryRow(ctx, `SELECT provenance->>'filmStageSourceDigest' FROM takes WHERE entity_id=$1 AND selected`, v.x.robot).Scan(&approvedDigest); err != nil || approvedDigest != run.FilmContinuity.SourceDigest {
		t.Fatal("channel change invalidated approved creative identity", approvedDigest, run.FilmContinuity.SourceDigest, err)
	}
	if got := f.send(in); got.Code != 202 {
		t.Fatal("same request replay", got.Code, got.Body.String())
	}
	changed := in
	changed.ImageCapabilityID = imageGenerateCapability
	if got := f.send(changed); got.Code != 409 {
		t.Fatal("changed capability reused original identity", got.Code, got.Body.String())
	}
	for i := 0; i < 2; i++ {
		step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if err != nil || step.Outcome != "completed" {
			t.Fatal(step, err)
		}
	}
	if len(v.bodies) != 1 || v.ordinary != 0 {
		t.Fatalf("routes seedream=%d ordinary=%d", len(v.bodies), v.ordinary)
	}
	body := v.bodies[0]
	if _, exists := body["image"]; exists {
		t.Fatal("zero references sent an image field", body["image"])
	}
	if body["model"] != gateway.SeedreamEditModel || body["watermark"] != false || body["output_format"] != "png" || !strings.Contains(domain.String(body, "prompt"), "蓝白机器人") {
		t.Fatal("actual Seedream body", body)
	}
	attempt, err := f.a.Repo.Attempt(ctx, run.ID+"-step-0001")
	// Raw reference bytes are deliberately excluded from durable Request JSON.
	// The frozen route/ordered asset identities remain; the wire assertion above
	// proves that the explicit in-memory empty set reached the actual adapter.
	if err != nil || !reflect.DeepEqual(attempt.Request.ImageReferencePlan, run.ImageReferencePlan) || len(attempt.Request.ReferenceAssetIDs) != 0 {
		t.Fatal("explicit empty reference route not durable", attempt, err)
	}
	var proofBytes []byte
	if err = f.s.Pool.QueryRow(ctx, `SELECT provenance FROM takes WHERE entity_id=$1 AND provenance->>'runId'=$2`, v.x.robot, run.ID).Scan(&proofBytes); err != nil {
		t.Fatal(err)
	}
	var proof domain.Row
	_ = json.Unmarshal(proofBytes, &proof)
	if proof["imageCapabilityId"] != run.ImageCapabilityID || proof["imageCapabilityModel"] != run.ImageCapabilityModel || proof["imageCapabilityConfigurationId"] != run.ImageCapabilityConfigurationID || proof["filmStageSourceDigest"] != run.FilmContinuity.SourceDigest {
		t.Fatal("offline route evidence", string(proofBytes))
	}
}

func TestExplicitImageCapabilityConfigurationDriftAndOriginalReceipt(t *testing.T) {
	v := newExplicitImageFixture(t)
	f, ctx := v.x.f, context.Background()
	in := v.referenceRequest()
	run := f.start(t, in)
	endpoint := f.a.Gateway.ImageEditEndpoint
	f.a.Gateway.ImageEditEndpoint = endpoint + "/changed"
	replayed := f.send(in)
	var original Run
	if replayed.Code != 202 || json.Unmarshal(replayed.Body.Bytes(), &original) != nil || !reflect.DeepEqual(original.ImageReferencePlan, run.ImageReferencePlan) || original.ImageCapabilityConfigurationID != run.ImageCapabilityConfigurationID {
		t.Fatal("exact replay recompiled its frozen provider route", replayed.Code, replayed.Body.String())
	}
	step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "requires_input" || !strings.Contains(step.Reason, "IMAGE_CAPABILITY_INVALID") {
		t.Fatal(step, err)
	}
	var rows int
	if err = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 || len(v.bodies) != 0 || v.ordinary != 0 {
		t.Fatal("configuration drift dispatched", rows, len(v.bodies), v.ordinary)
	}
	f.a.Gateway.ImageEditEndpoint = endpoint
	sink := f.a.Sink
	f.a.Sink = func(context.Context, Run, string, gateway.Artifact) (string, error) {
		return "", errors.New("test sink unavailable after durable provider response")
	}
	step, err = f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "requires_input" || !strings.Contains(step.Reason, "FINALIZATION_FAILED") {
		t.Fatal("expected controlled post-response registration failure", step, err)
	}
	if len(v.bodies) != 1 {
		t.Fatal("no original receipt")
	}
	// Reconcile the accepted original response before checking a new route or
	// newly edited canon: neither condition can authorize another paid send.
	f.a.Gateway.ImageEditEndpoint = endpoint + "/changed-after-accept"
	design := filmRuntimeCharacter("EDITED_AFTER_ACCEPT")
	v.x.updateDesign(t, v.x.robot, design)
	f.a.Sink = sink
	step, err = f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "completed" || len(v.bodies) != 1 || v.ordinary != 0 {
		t.Fatal("original receipt was lost/reposted", step, err, len(v.bodies), v.ordinary)
	}
	var selected int
	if err = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE provenance->>'runId'=$1 AND selected`, run.ID).Scan(&selected); err != nil || selected != 0 {
		t.Fatal("paid candidate auto adopted", selected, err)
	}
}

func TestExplicitImageCapabilityLegacyAndThreeActualReferences(t *testing.T) {
	v := newExplicitImageFixture(t)
	f, ctx := v.x.f, context.Background()
	for _, kind := range []string{"legacy-ordinary", "explicit-ordinary", "legacy-reference", "explicit-reference"} {
		t.Run(kind, func(t *testing.T) {
			in := v.referenceRequest()
			if strings.HasSuffix(kind, "reference") {
				in = v.x.request()
			}
			if kind == "explicit-ordinary" {
				in.ImageCapabilityID = imageGenerateCapability
			} else if kind == "explicit-reference" {
				in.ImageCapabilityID = gateway.SeedreamReferenceCapability
			} else {
				in.ImageCapabilityID = ""
			}
			if kind == "explicit-reference" {
				in.ReferenceAssetIDs = []string{v.x.assets[2], v.x.assets[0], v.x.assets[1]}
			}
			run := f.start(t, in)
			step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if err != nil || step.Outcome != "completed" {
				t.Fatal(step, err)
			}
			if strings.HasSuffix(kind, "reference") {
				body := v.bodies[len(v.bodies)-1]
				refs, ok := body["image"].([]any)
				if !ok || len(refs) != 3 {
					t.Fatal("did not consume exact three actual refs", body)
				}
				for i, id := range in.ReferenceAssetIDs {
					raw, loadErr := f.a.LoadAsset(ctx, run.Scope, id)
					if loadErr != nil || refs[i] != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(raw) {
						t.Fatal("actual reference order was changed", i, loadErr)
					}
				}
			}
		})
	}
	if v.ordinary != 2 || len(v.bodies) != 2 {
		t.Fatal("legacy route changed", v.ordinary, len(v.bodies))
	}
}

func TestExplicitImageCapabilityRejectsBeforeProvider(t *testing.T) {
	v := newExplicitImageFixture(t)
	f, ctx := v.x.f, context.Background()
	foreign, err := f.s.CreateProject(ctx, f.p, "foreign image scope", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	foreignEntity := uuid.NewString()
	_, err = f.s.Execute(ctx, f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.create", WorkspaceID: f.p.WorkspaceID, ProjectID: foreign.ID, BranchID: foreign.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Payload: marshal(domain.Row{"id": foreignEntity, "type": "character", "title": "other project's actor"})})
	if err != nil {
		t.Fatal(err)
	}
	foreignAsset, _, err := f.assetStore.Register(ctx, f.p, foreign.ID, foreignEntity, "foreign.png", "image/png", strings.NewReader(string(f.raw)))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		edit func(*CreateRunRequest)
	}{
		{"non-image", func(in *CreateRunRequest) { in.Modality = "text" }},
		{"multiple-outputs", func(in *CreateRunRequest) { in.Budget.MaxImages = 2 }},
		{"too-many-refs", func(in *CreateRunRequest) {
			in.ReferenceAssetIDs = append(append([]string{}, v.x.assets...), v.x.assets[0])
		}},
		{"ordinary-refs", func(in *CreateRunRequest) {
			in.ImageCapabilityID = imageGenerateCapability
			in.ReferenceAssetIDs = v.x.assets
		}},
		{"ordinary-implicit-shot-refs", func(in *CreateRunRequest) {
			in.ImageCapabilityID = imageGenerateCapability
			in.TargetObjectID = v.x.shot
		}},
		{"fixed-input", func(in *CreateRunRequest) {
			in.ReferenceInputs = []ReferenceInputSelection{{BindingID: f.binding, ExpectedRevision: 1}}
		}},
		{"image-edit", func(in *CreateRunRequest) { in.ImageEdit = &ImageEditRequest{} }},
		{"method", func(in *CreateRunRequest) { in.MethodSelection = &MethodSelection{} }},
		{"skill", func(in *CreateRunRequest) { in.SkillRef = "unrelated-method" }},
		{"foreign-asset", func(in *CreateRunRequest) { in.ReferenceAssetIDs = []string{uuid.NewString()} }},
		{"actual-other-project-asset", func(in *CreateRunRequest) { in.ReferenceAssetIDs = []string{foreignAsset.ID} }},
		{"foreign-target", func(in *CreateRunRequest) { in.TargetObjectID = uuid.NewString() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := v.referenceRequest()
			tc.edit(&in)
			got := f.send(in)
			if got.Code < 400 {
				t.Fatal("invalid request admitted", got.Code, got.Body.String())
			}
			var n int
			f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE id=$1`, in.ID).Scan(&n)
			if n != 0 {
				t.Fatal("invalid request inserted Run")
			}
			if tc.name == "ordinary-implicit-shot-refs" && !strings.Contains(got.Body.String(), "IMAGE_CAPABILITY_INVALID") {
				t.Fatal("missing specific no-reference rejection", got.Body.String())
			}
		})
	}
	for _, value := range []any{"", nil, "image.edit", 1} {
		t.Run("invalid-json-selector", func(t *testing.T) {
			in := v.referenceRequest()
			var body domain.Row
			_ = json.Unmarshal(marshal(in), &body)
			body["imageCapabilityId"] = value
			if got := f.send(body); got.Code < 400 {
				t.Fatal("invalid selector admitted", got.Code)
			}
		})
	}
	in := v.referenceRequest()
	var body domain.Row
	_ = json.Unmarshal(marshal(in), &body)
	body["imageReferencePlan"] = domain.Row{"model": "caller-injected"}
	if got := f.send(body); got.Code < 400 {
		t.Fatal("caller provider plan admitted")
	}
	if v.ordinary != 0 || len(v.bodies) != 0 {
		t.Fatal("rejection contacted provider")
	}
}

func TestExplicitImageCapabilityUnknownOriginalIDNeverFallsBack(t *testing.T) {
	v := newExplicitImageFixture(t)
	f, ctx := v.x.f, context.Background()
	v.status = 502
	run := f.start(t, v.referenceRequest())
	for i := 0; i < 2; i++ {
		step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if err != nil || step.Outcome != "unknown_outcome" {
			t.Fatal("unknown original dispatch was changed", step, err)
		}
		f.a.Gateway.ImageEditEndpoint += "/changed"
	}
	if len(v.bodies) != 1 || v.ordinary != 0 {
		t.Fatal("unknown response caused a second dispatch/fallback", len(v.bodies), v.ordinary)
	}
}

func TestExplicitImageCapabilitySelectorDoesNotChangeCreativeDigest(t *testing.T) {
	source := domain.Row{"projectionVersion": 2, "policy": "image.character", "design": filmRuntimeCharacter("robot")}
	run := Run{ImageCapabilityID: gateway.SeedreamReferenceCapability, ImageCapabilityModel: gateway.SeedreamEditModel, ImageCapabilityConfigurationID: strings.Repeat("a", 64)}
	before := filmStageDigest(source)
	proof := ArtifactProvenance(run, map[string]any{"imageCapabilityId": "forged", "imageCapabilityModel": "forged", "imageCapabilityConfigurationId": "forged"})
	if proof["imageCapabilityId"] != run.ImageCapabilityID || proof["imageCapabilityModel"] != run.ImageCapabilityModel || proof["imageCapabilityConfigurationId"] != run.ImageCapabilityConfigurationID || before != filmStageDigest(source) {
		t.Fatal("route provenance corrupted creative identity")
	}
	legacy := ArtifactProvenance(Run{}, proof)
	if !reflect.DeepEqual(legacy["imageCapabilityId"], nil) {
		t.Fatal("legacy artifact inherited forged route")
	}
}
