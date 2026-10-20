package media

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
)

func previewWorkAllowanceV5(p domain.RenderPlanV5) int64 {
	b, _ := json.Marshal(p)
	n := int64(8<<20) + domain.MaxPictureMotionGraphBytes + 4*int64(len(b))
	seen := map[string]bool{}
	for _, f := range p.Fonts {
		if !seen[f.ID] {
			n += 32 << 20
			seen[f.ID] = true
		}
	}
	return n
}
func (v previewResponse) programV5() domain.ProgramPreviewResponse {
	p := v.program()
	p.SchemaVersion = 5
	p.Kind = domain.ProgramPreviewKindV5
	p.Rendition = domain.ProgramPreviewRenditionV5
	return p
}
func (m *PreviewManager) PrepareProgramV5(ctx context.Context, p data.Principal, project, branch, digest, request string) (domain.ProgramPreviewResponse, error) {
	v, e := m.prepare(ctx, p, domain.ProgramPreviewKindV5, project, branch, digest, request)
	return v.programV5(), e
}
func (m *PreviewManager) ReadProgramV5(ctx context.Context, p data.Principal, project, branch, id string, byRequest bool) (domain.ProgramPreviewResponse, error) {
	v, e := m.read(ctx, p, domain.ProgramPreviewKindV5, project, branch, id, byRequest)
	return v.programV5(), e
}
func (m *PreviewManager) CancelProgramV5(ctx context.Context, p data.Principal, project, branch, id string, byRequest bool) (domain.ProgramPreviewResponse, error) {
	v, e := m.cancel(ctx, p, domain.ProgramPreviewKindV5, project, branch, id, byRequest)
	return v.programV5(), e
}
func (m *PreviewManager) FileProgramV5(ctx context.Context, p data.Principal, project, branch, id string) (*os.File, domain.ProgramPreviewResponse, error) {
	f, v, e := m.file(ctx, p, domain.ProgramPreviewKindV5, project, branch, id)
	return f, v.programV5(), e
}
