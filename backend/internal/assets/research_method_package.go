package assets

import (
	"context"
	"encoding/json"
	"io"
	"os"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

// Only the actual original receipt grants preparation. No caller-supplied file
// bytes or manifest can substitute for the server's current reviewed materials.
func (s *Service) PrepareResearchMethodPackage(ctx context.Context, p data.Principal, project string, plan data.ResearchMethodPackagePlanV1) error {
	m, files, e := s.Store.ResearchMethodPackageMaterial(ctx, p, project, plan)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(s.Root, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(s.Root, "research-package-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if e = domain.WriteResearchMethodPackageV1(ctx, f, m, files, domain.ResearchMethodPackageMaxBytesV1); e != nil {
		return e
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return e
	}
	var body domain.Row
	if e = json.Unmarshal(plan.Command.Payload, &body); e != nil {
		return e
	}
	asset := domain.DecodeRow(body["asset"])
	staged, e := s.PrepareArchive(ctx, p, domain.String(asset, "name"), plan.SHA256, plan.Size, f)
	if e != nil {
		return e
	}
	for _, key := range []string{"name", "mime_type", "sha256", "storage_key"} {
		if domain.String(staged, key) != domain.String(asset, key) {
			return domain.E("research_package_changed", "实际暂存固定包与原计划不同")
		}
	}
	for _, key := range []string{"size", "width", "height", "duration_ms"} {
		if domain.Number(staged, key) != domain.Number(asset, key) {
			return domain.E("research_package_changed", "实际暂存固定包字节或类型不同")
		}
	}
	return s.VerifyResearchMethodArchive(ctx, p, asset, m, files)
}

// The private original Command bridge calls this while holding parent/project
// locks, after recomputing source, full review and actual Script revision proof.
func (s *Service) VerifyResearchMethodArchive(ctx context.Context, p data.Principal, asset domain.Row, m domain.ResearchMethodPackageManifestV1, files map[string][]byte) error {
	if m.Scope.WorkspaceID != p.WorkspaceID || m.Scope.ActorID != p.UserID || !data.CanEdit(p) {
		return domain.E("forbidden", "固定包作者范围不同")
	}
	expected, n, e := domain.ResearchMethodPackageBytesV1(ctx, m, files)
	if e != nil {
		return e
	}
	if expected != domain.String(asset, "sha256") || n != int64(domain.Number(asset, "size")) || domain.String(asset, "mime_type") != "application/zip" {
		return domain.E("research_package_changed", "原固定包成员与预览实际字节不同")
	}
	path, e := s.Path(domain.String(asset, "storage_key"))
	if e != nil {
		return e
	}
	actual, size, e := objectstore.HashFileContext(ctx, path)
	if e != nil {
		return e
	}
	if actual != expected || size != n {
		return domain.E("research_package_changed", "暂存ZIP实际字节已变化，未登记资产")
	}
	return nil
}
