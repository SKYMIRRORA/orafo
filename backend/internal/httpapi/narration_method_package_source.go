package httpapi

import (
	"context"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
)

func (s *Server) prepareNarrationEditablePackage(ctx context.Context, p data.Principal, project string, in domain.NarrationPackageRequestV1) (data.NarrationPreparedPackageV1, error) {
	material, e := s.Store.PreviewNarrationPackageMaterial(ctx, p, project, in)
	if e != nil {
		return data.NarrationPreparedPackageV1{}, e
	}
	return s.prepareNarrationMaterialArchive(ctx, p, project, material)
}
func (s *Server) prepareNarrationEditableStepPackage(ctx context.Context, p data.Principal, project string, step domain.NarrationStepRequestV1) (data.NarrationPreparedPackageV1, error) {
	material, e := s.Store.PrepareNarrationPackageMaterialForStep(ctx, p, project, step)
	if e != nil {
		return data.NarrationPreparedPackageV1{}, e
	}
	return s.prepareNarrationMaterialArchive(ctx, p, project, material)
}
func (s *Server) prepareNarrationMaterialArchive(ctx context.Context, p data.Principal, project string, material data.NarrationPackageMaterialV1) (data.NarrationPreparedPackageV1, error) {
	var out data.NarrationPreparedPackageV1
	if s.Assets == nil {
		return out, domain.E("narration_package_unavailable", "源工程存储尚不可用")
	}
	source, e := s.buildArchiveFile(ctx, p, material.Snapshot, material.Audit, material.CreatedAt)
	if e != nil {
		return out, e
	}
	defer os.Remove(source.Name())
	defer source.Close()
	out, e = s.Assets.PrepareNarrationPackageWithSource(ctx, p, material, source)
	if e != nil {
		return out, e
	}
	if e = s.Store.CheckProject(ctx, p, project); e != nil {
		return data.NarrationPreparedPackageV1{}, e
	}
	return out, nil
}
