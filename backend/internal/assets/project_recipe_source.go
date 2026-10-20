package assets

import (
	"context"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
)

// Resolves the authorized original through the existing storage service. Cache
// materialization is permitted; it never registers another Asset or modifies a project.
func (s *Service) VerifyProjectRecipeSource(ctx context.Context, p data.Principal, proof domain.ProjectRecipeSource) (int, error) {
	file, e := s.Resolve(ctx, p, proof.AssetID)
	if e != nil {
		return 0, e
	}
	sum, size, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		return 0, e
	}
	if sum != proof.SHA256 || size != proof.Size {
		return 0, domain.E("recipe_source_changed", "主图原件与固定输入校验值不一致")
	}
	f, e := os.Open(file)
	if e != nil {
		return 0, e
	}
	defer f.Close()
	config, format, e := image.DecodeConfig(f)
	if e != nil {
		return 0, domain.E("invalid_argument", "主图无法识别为 PNG 或 JPEG")
	}
	mime := "image/" + format
	if mime != proof.MimeType || config.Width != proof.Width || config.Height != proof.Height {
		return 0, domain.E("recipe_source_changed", "主图实际格式或尺寸与登记不一致")
	}
	if _, e = f.Seek(0, 0); e != nil {
		return 0, e
	}
	orientation, e := projectRecipeOrientation(f, format)
	if e != nil {
		return 0, e
	}
	return orientation, ctx.Err()
}
