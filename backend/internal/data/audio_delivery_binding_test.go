package data

import (
	"context"
	"encoding/json"
	"math"
	"orafo/internal/domain"
	"testing"
)

func TestAudioDeliveryBindingsCannotMasqueradeAsVideo(t *testing.T) {
	req, id := domain.ID(), domain.ID()
	for _, b := range []domain.DeliveryBinding{{RequirementID: req, Kind: "audio", AudioRenderID: id}, {RequirementID: req, Kind: "subtitles", AudioRenderID: id}, {RequirementID: req, Kind: "source-project", AudioRenderID: id}} {
		if _, e := deliveryBindings(deliveryJSON([]domain.DeliveryBinding{b})); e != nil {
			t.Fatal(e)
		}
	}
	for _, b := range []domain.DeliveryBinding{{RequirementID: req, Kind: "audio", RenderID: id}, {RequirementID: req, Kind: "video", AudioRenderID: id}, {RequirementID: req, Kind: "audio", AudioRenderID: id, RenderID: id}, {RequirementID: req, Kind: "source-project", AudioRenderID: id, RenderID: id}, {RequirementID: req, Kind: "cover", AssetID: id, AudioRenderID: id}, {RequirementID: req, Kind: "notes", Text: "text", AudioRenderID: id}} {
		if _, e := deliveryBindings(deliveryJSON([]domain.DeliveryBinding{b})); e == nil {
			t.Fatalf("accepted ambiguous binding %+v", b)
		}
	}
}

func TestBriefAudioTargetsLegacyEncodingAndStrictRole(t *testing.T) {
	req := domain.DeliverableRequirement{ID: domain.ID(), Title: "WAV", Role: "audio", Format: "wav", Required: true, Quantity: 1}
	doc := domain.BriefDocument{SchemaVersion: 1, Deliverables: []domain.DeliverableRequirement{req}}
	if e := validateBrief(&doc); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(req)
	var legacy map[string]any
	json.Unmarshal(raw, &legacy)
	if _, ok := legacy["audioTargets"]; ok {
		t.Fatal("nil target changed legacy encoding")
	}
	for _, mutate := range []func(*domain.DeliverableRequirement){func(r *domain.DeliverableRequirement) { r.Format = "mp3" }, func(r *domain.DeliverableRequirement) { r.Width = 10; r.Height = 10 }, func(r *domain.DeliverableRequirement) {
		r.Role = "video"
		r.Format = "mp4"
		r.AudioTargets = &domain.AudioDeliveryTargets{}
	}, func(r *domain.DeliverableRequirement) {
		r.AudioTargets = &domain.AudioDeliveryTargets{IntegratedLUFS: audioTarget(-16)}
	}, func(r *domain.DeliverableRequirement) {
		r.AudioTargets = &domain.AudioDeliveryTargets{MaxTruePeakDBTP: audioTarget(math.NaN())}
	}} {
		bad := req
		mutate(&bad)
		doc.Deliverables = []domain.DeliverableRequirement{bad}
		if validateBrief(&doc) == nil {
			t.Fatalf("invalid requirement %+v", bad)
		}
	}
	if deliveryExpectedKind(domain.DeliverableRequirement{Format: "wav"}) != "" {
		t.Fatal("untyped old WAV silently became a new audio role")
	}
}

func TestAudioBriefTargetsFixedRevisionAndScope(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	b, d := currentBrief(t, s, p, pr)
	requirement := domain.DeliverableRequirement{ID: domain.ID(), Title: "声音", Role: "audio", Format: "wav", Required: true, Quantity: 1, AudioTargets: &domain.AudioDeliveryTargets{IntegratedLUFS: audioTarget(-18), ToleranceLU: audioTarget(1)}}
	d.Deliverables = []domain.DeliverableRequirement{requirement}
	saveBriefTest(t, s, p, pr, d)
	b, _ = currentBrief(t, s, p, pr)
	ref := &domain.AudioDeliveryTargetSource{Kind: "brief", BriefID: domain.String(b, "id"), BriefRevision: int64(domain.Number(b, "revision")), RequirementID: requirement.ID}
	targets := briefAudioTargets(requirement)
	if e := ValidateAudioDeliveryBriefTargetsTx(ctx, s.Pool, pr.ID, pr.BranchID, targets, ref); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*domain.AudioDeliveryTargetSource){func(r *domain.AudioDeliveryTargetSource) { r.BriefRevision++ }, func(r *domain.AudioDeliveryTargetSource) { r.RequirementID = domain.ID() }, func(r *domain.AudioDeliveryTargetSource) { r.BriefID = domain.ID() }} {
		bad := *ref
		change(&bad)
		if e := ValidateAudioDeliveryBriefTargetsTx(ctx, s.Pool, pr.ID, pr.BranchID, targets, &bad); errorCode(e) != "audio_render_changed" {
			t.Fatalf("source drift accepted %v", e)
		}
	}
	if e := ValidateAudioDeliveryBriefTargetsTx(ctx, s.Pool, pr.ID, domain.ID(), targets, ref); errorCode(e) != "audio_render_changed" {
		t.Fatal(e)
	}
	if e := ValidateAudioDeliveryBriefTargetsTx(ctx, s.Pool, pr.ID, pr.BranchID, AudioDeliveryTargets{}, ref); errorCode(e) != "audio_render_changed" {
		t.Fatal(e)
	}
	d.Deliverables[0].AudioTargets.MaxTruePeakDBTP = audioTarget(-1)
	saveBriefTest(t, s, p, pr, d)
	if e := ValidateAudioDeliveryBriefTargetsTx(ctx, s.Pool, pr.ID, pr.BranchID, targets, ref); errorCode(e) != "audio_render_changed" {
		t.Fatal("new brief admitted as old", e)
	}
}

func TestAudioPackageCapsLeaveOrdinaryFilesUnchanged(t *testing.T) {
	audio := domain.DeliveryFile{Kind: "audio", AudioRenderID: domain.ID(), Audio: &domain.DeliveryAudioProof{}, MIMEType: "audio/wav", Size: 172800068}
	if limit, e := AudioDeliveryPackageLimit([]domain.DeliveryFile{audio}); e != nil || limit != 2<<30 {
		t.Fatal(limit, e)
	}
	bad := audio
	bad.Size = (1 << 30) + 1
	if _, e := AudioDeliveryPackageLimit([]domain.DeliveryFile{bad}); e == nil {
		t.Fatal("oversized WAV")
	}
	if _, e := AudioDeliveryPackageLimit([]domain.DeliveryFile{audio, {Kind: "notes", Size: 2 << 30}}); e == nil {
		t.Fatal("oversized fixed package")
	}
	if n, e := AudioDeliveryPackageLimit([]domain.DeliveryFile{{Kind: "video", Size: 3 << 30}}); e != nil || n != 0 {
		t.Fatal("ordinary path changed")
	}
}
