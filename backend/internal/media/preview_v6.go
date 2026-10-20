package media

import (
	"context"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
)

func (v previewResponse) programV6() domain.ProgramPreviewResponse {
	p := v.program()
	p.SchemaVersion = 6
	p.Kind = domain.ProgramPreviewKindV6
	p.Rendition = domain.ProgramPreviewRenditionV6
	return p
}
func (m *PreviewManager) PrepareProgramV6(ctx context.Context, p data.Principal, project, branch, digest, request string) (domain.ProgramPreviewResponse, error) {
	v, e := m.prepare(ctx, p, domain.ProgramPreviewKindV6, project, branch, digest, request)
	return v.programV6(), e
}
func (m *PreviewManager) ReadProgramV6(ctx context.Context, p data.Principal, project, branch, id string, byRequest bool) (domain.ProgramPreviewResponse, error) {
	v, e := m.read(ctx, p, domain.ProgramPreviewKindV6, project, branch, id, byRequest)
	return v.programV6(), e
}
func (m *PreviewManager) CancelProgramV6(ctx context.Context, p data.Principal, project, branch, id string, byRequest bool) (domain.ProgramPreviewResponse, error) {
	v, e := m.cancel(ctx, p, domain.ProgramPreviewKindV6, project, branch, id, byRequest)
	return v.programV6(), e
}
func (m *PreviewManager) FileProgramV6(ctx context.Context, p data.Principal, project, branch, id string) (*os.File, domain.ProgramPreviewResponse, error) {
	f, v, e := m.file(ctx, p, domain.ProgramPreviewKindV6, project, branch, id)
	return f, v.programV6(), e
}
