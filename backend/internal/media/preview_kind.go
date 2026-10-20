package media

import (
	"context"
	"encoding/json"
	"os"

	"orafo/internal/data"
	"orafo/internal/domain"
)

const previewOutputLimit int64 = 128 << 20

// The lifecycle is shared. Only the public response and the renderer's visual
// switch differ; a program ticket can never be read on an audio route.
type previewResponse struct {
	domain.AudioPreviewResponse
	programProxy *domain.ProgramProxy
}

func previewKind(kind string) string {
	if isProgramPreview(kind) {
		return kind
	}
	return "audio"
}
func previewExtension(kind string) string {
	if isProgramPreview(kind) {
		return ".mp4"
	}
	return ".m4a"
}
func previewRequestKey(kind string, p data.Principal, project, branch, request string) string {
	return previewKind(kind) + ":" + previewKey(p, project, branch, request)
}
func previewEntryKey(kind string, p domain.RenderPlan) string {
	return previewKind(kind) + ":" + planCacheKey(p) + ":" + p.ExecutionProfile.Digest
}

// These are conservative admission reservations, not a filesystem quota. Disk
// accounting also includes actual in-flight work and crash remnants. Every
// render checks its real work-directory size before starting the encoder.
func previewWorkAllowance(kind string, p domain.RenderPlan) int64 {
	b, _ := json.Marshal(p)
	n := int64(8<<20) + 4*int64(len(b))
	if isProgramPreview(kind) {
		seen := map[string]bool{}
		for _, f := range p.Fonts {
			if !seen[f.ID] {
				n += 32 << 20
				seen[f.ID] = true
			}
		}
	}
	return n
}
func previewReservation(kind string, p domain.RenderPlan) int64 {
	return previewOutputLimit + previewWorkAllowance(kind, p)
}
func programProxy(a *domain.AudioProxy, p domain.RenderPlan, report *PlanReport) *domain.ProgramProxy {
	return &domain.ProgramProxy{URL: a.URL, SHA256: a.SHA256, Size: a.Size, MIMEType: "video/mp4", Container: "mp4", VideoCodec: "h264", PixelFormat: p.Output.PixelFormat, Width: report.Width, Height: report.Height, FrameRate: p.Output.FrameRate, FrameCount: int64(report.Frames), Timebase: p.Output.Timebase, OutputDurationTick: p.Output.OutputDurationTick, ProgramZeroTick: 0, CaptionsBurnedIn: true, AudioCodec: "aac-lc", BitRate: 192000, SampleRate: 48000, Channels: 2, DurationSamples: report.Audio.IntendedSamples, ProgramZeroSample: 0, EncoderDelaySamples: report.Audio.EncoderDelaySamples, PaddingSamples: report.Audio.PaddingSamples}
}
func (v previewResponse) program() domain.ProgramPreviewResponse {
	return domain.ProgramPreviewResponse{SchemaVersion: v.SchemaVersion, Kind: domain.ProgramPreviewKind, Rendition: domain.ProgramPreviewRendition, Scope: v.Scope, RequestID: v.RequestID, TicketID: v.TicketID, Status: v.Status, Plan: v.Plan, CreatedAt: v.CreatedAt, ExpiresAt: v.ExpiresAt, StatusURL: v.StatusURL, RetryAfterMs: v.RetryAfterMs, Reason: v.Reason, Proxy: v.programProxy}
}
func (m *PreviewManager) Prepare(ctx context.Context, p data.Principal, project, branch, digest, request string) (domain.AudioPreviewResponse, error) {
	v, e := m.prepare(ctx, p, "audio", project, branch, digest, request)
	return v.AudioPreviewResponse, e
}
func (m *PreviewManager) PrepareProgram(ctx context.Context, p data.Principal, project, branch, digest, request string) (domain.ProgramPreviewResponse, error) {
	v, e := m.prepare(ctx, p, domain.ProgramPreviewKind, project, branch, digest, request)
	return v.program(), e
}
func (m *PreviewManager) Read(ctx context.Context, p data.Principal, project, branch, id string, byRequest bool) (domain.AudioPreviewResponse, error) {
	v, e := m.read(ctx, p, "audio", project, branch, id, byRequest)
	return v.AudioPreviewResponse, e
}
func (m *PreviewManager) ReadProgram(ctx context.Context, p data.Principal, project, branch, id string, byRequest bool) (domain.ProgramPreviewResponse, error) {
	v, e := m.read(ctx, p, domain.ProgramPreviewKind, project, branch, id, byRequest)
	return v.program(), e
}
func (m *PreviewManager) Cancel(ctx context.Context, p data.Principal, project, branch, id string, byRequest bool) (domain.AudioPreviewResponse, error) {
	v, e := m.cancel(ctx, p, "audio", project, branch, id, byRequest)
	return v.AudioPreviewResponse, e
}
func (m *PreviewManager) CancelProgram(ctx context.Context, p data.Principal, project, branch, id string, byRequest bool) (domain.ProgramPreviewResponse, error) {
	v, e := m.cancel(ctx, p, domain.ProgramPreviewKind, project, branch, id, byRequest)
	return v.program(), e
}
func (m *PreviewManager) File(ctx context.Context, p data.Principal, project, branch, id string) (*os.File, domain.AudioPreviewResponse, error) {
	f, v, e := m.file(ctx, p, "audio", project, branch, id)
	return f, v.AudioPreviewResponse, e
}
func (m *PreviewManager) FileProgram(ctx context.Context, p data.Principal, project, branch, id string) (*os.File, domain.ProgramPreviewResponse, error) {
	f, v, e := m.file(ctx, p, domain.ProgramPreviewKind, project, branch, id)
	return f, v.program(), e
}
func (m *PreviewManager) lookup(p data.Principal, project, branch, id string, byRequest bool) (*previewTicket, error) {
	return m.lookupKind(p, "audio", project, branch, id, byRequest)
}
