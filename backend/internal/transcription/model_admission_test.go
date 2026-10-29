package transcription

import (
	"context"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
	"testing"
)

type modelAdmissionMeter struct {
	reserve                             func() error
	admitted, reserved, released, ended int
	quote                               pricelist.Quote
}

func (m *modelAdmissionMeter) AdmitProvider(context.Context, string, string, string) error {
	m.admitted++
	return nil
}
func (m *modelAdmissionMeter) ReserveProvider(_ context.Context, _, _ string, quote pricelist.Quote) error {
	m.reserved++
	m.quote = quote
	return m.reserve()
}

func TestASRPriceUsesFrozenTrimAndOriginalReceipt(t *testing.T) {
	a, j := setup(t)
	ctx := context.Background()
	provider := a.Gateway.(*fakeASR)
	meter := &modelAdmissionMeter{reserve: func() error { return nil }}
	a.Meter = meter
	if err := a.Execute(ctx, j.ID); err != nil { t.Fatal(err) }
	if err := a.Execute(ctx, j.ID); err != nil { t.Fatal(err) }
	if provider.calls.Load() != 1 || meter.reserved != 1 || meter.quote.Credits != 2 || meter.quote.Version != "minimax-asr-list-2026-10-29" || provider.input.DurationMillis != 2000 {
		t.Fatalf("quote must use frozen two-second trim, replay must not charge twice: calls=%d meter=%+v", provider.calls.Load(), meter)
	}
}
func (m *modelAdmissionMeter) FinishProvider(_ context.Context, _, _, outcome string, _ int64) error {
	if outcome == "released" {
		m.released++
	}
	return nil
}
func (m *modelAdmissionMeter) EndProvider(context.Context, string, string, string) error {
	m.ended++
	return nil
}

func TestModelMetadataPGASRStopBeforeMeterAndOriginalUnknown(t *testing.T) {
	a, j := setup(t)
	ctx := context.Background()
	provider := a.Gateway.(*fakeASR)
	p := data.Principal{WorkspaceID: j.WorkspaceID, UserID: j.ActorID, Role: "owner"}
	row := domain.ModelMetadata{ID: gateway.CustomModelID("audio.asr", "asr-1.0"), Modality: "transcription", Name: "转写资料", Vendor: "custom", Endpoint: "audio.asr", Upstream: "asr-1.0", Status: 1}
	first, err := a.Store.SaveModelMetadata(ctx, p, data.SaveModelMetadataInput{CommandID: domain.ID(), Metadata: row}, row)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.checkModelAdmission(ctx); err != nil {
		t.Fatal(err)
	}
	stopped := first
	stopped.Status = 0
	if _, err = a.Store.SaveModelMetadata(ctx, p, data.SaveModelMetadataInput{CommandID: domain.ID(), ExpectedRevision: 1, StatusOnly: true, Metadata: stopped}, stopped); err != nil {
		t.Fatal(err)
	}
	if err = a.checkModelAdmission(ctx); err == nil {
		t.Fatal("fresh ASR stop was not observed")
	}
	meter := &modelAdmissionMeter{reserve: func() error { return nil }}
	a.Meter = meter
	if err = a.Execute(ctx, j.ID); err != nil {
		t.Fatal(err)
	}
	stored, err := a.job(ctx, j.ID)
	if err != nil || stored.State != "failed" || provider.calls.Load() != 0 || meter.admitted != 0 || meter.reserved != 0 {
		t.Fatal("ASR stopped before meter was sent or held", stored.State, provider.calls.Load(), meter, err)
	}
	// An old uncertain dispatch is observed before the current disabled model.
	if _, err = a.Store.Pool.Exec(ctx, `UPDATE transcription_jobs SET state='unknown_outcome' WHERE id=$1`, j.ID); err != nil {
		t.Fatal(err)
	}
	if err = a.Execute(ctx, j.ID); err != nil {
		t.Fatal(err)
	}
	stored, err = a.job(ctx, j.ID)
	if err != nil || stored.State != "unknown_outcome" || provider.calls.Load() != 0 || meter.reserved != 0 {
		t.Fatal("ASR original unknown was re-dispatched", stored.State, provider.calls.Load(), meter, err)
	}
}
