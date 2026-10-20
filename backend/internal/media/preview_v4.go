package media

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
)

func previewWorkAllowanceV4(p domain.RenderPlanV4) int64 {
	b, _ := json.Marshal(p)
	n := int64(8<<20) + 4*int64(len(b))
	seen := map[string]bool{}
	for _, f := range p.Fonts {
		if !seen[f.ID] {
			n += 32 << 20
			seen[f.ID] = true
		}
	}
	return n
}
func (v previewResponse) programV4() domain.ProgramPreviewResponse {
	p := v.program()
	p.SchemaVersion = 4
	p.Kind = domain.ProgramPreviewKindV4
	p.Rendition = domain.ProgramPreviewRenditionV4
	return p
}
func (m *PreviewManager) PrepareProgramV4(ctx context.Context, p data.Principal, project, branch, digest, request string) (domain.ProgramPreviewResponse, error) {
	v, e := m.prepare(ctx, p, domain.ProgramPreviewKindV4, project, branch, digest, request)
	return v.programV4(), e
}
func (m *PreviewManager) ReadProgramV4(ctx context.Context, p data.Principal, project, branch, id string, byRequest bool) (domain.ProgramPreviewResponse, error) {
	v, e := m.read(ctx, p, domain.ProgramPreviewKindV4, project, branch, id, byRequest)
	return v.programV4(), e
}
func (m *PreviewManager) CancelProgramV4(ctx context.Context, p data.Principal, project, branch, id string, byRequest bool) (domain.ProgramPreviewResponse, error) {
	v, e := m.cancel(ctx, p, domain.ProgramPreviewKindV4, project, branch, id, byRequest)
	return v.programV4(), e
}
func (m *PreviewManager) FileProgramV4(ctx context.Context, p data.Principal, project, branch, id string) (*os.File, domain.ProgramPreviewResponse, error) {
	f, v, e := m.file(ctx, p, domain.ProgramPreviewKindV4, project, branch, id)
	return f, v.programV4(), e
}
