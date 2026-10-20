package media

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
)

func isProgramPreview(kind string) bool {
	return kind == domain.ProgramPreviewKind || kind == domain.ProgramPreviewKindV3 || kind == domain.ProgramPreviewKindV4 || kind == domain.ProgramPreviewKindV5 || kind == domain.ProgramPreviewKindV6
}
func previewWorkAllowanceV3(p domain.RenderPlanV3) int64 {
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
func (v previewResponse) programV3() domain.ProgramPreviewResponse {
	p := v.program()
	p.SchemaVersion = 3
	p.Kind = domain.ProgramPreviewKindV3
	p.Rendition = domain.ProgramPreviewRenditionV3
	return p
}
func (m *PreviewManager) PrepareProgramV3(ctx context.Context, p data.Principal, project, branch, digest, request string) (domain.ProgramPreviewResponse, error) {
	v, e := m.prepare(ctx, p, domain.ProgramPreviewKindV3, project, branch, digest, request)
	return v.programV3(), e
}
func (m *PreviewManager) ReadProgramV3(ctx context.Context, p data.Principal, project, branch, id string, byRequest bool) (domain.ProgramPreviewResponse, error) {
	v, e := m.read(ctx, p, domain.ProgramPreviewKindV3, project, branch, id, byRequest)
	return v.programV3(), e
}
func (m *PreviewManager) CancelProgramV3(ctx context.Context, p data.Principal, project, branch, id string, byRequest bool) (domain.ProgramPreviewResponse, error) {
	v, e := m.cancel(ctx, p, domain.ProgramPreviewKindV3, project, branch, id, byRequest)
	return v.programV3(), e
}
func (m *PreviewManager) FileProgramV3(ctx context.Context, p data.Principal, project, branch, id string) (*os.File, domain.ProgramPreviewResponse, error) {
	f, v, e := m.file(ctx, p, domain.ProgramPreviewKindV3, project, branch, id)
	return f, v.programV3(), e
}
