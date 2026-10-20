package assets

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"io"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
)

// Actual originals only. SVG may be verified as an attachment; it is never
// executed or described as a decoded composition image.
func (s *Service) VerifyProductVisualAsset(ctx context.Context, p data.Principal, want domain.ProductVisualAssetV1) (domain.ProductVisualAssetProofV1, error) {
	out := domain.ProductVisualAssetProofV1{Asset: want}
	bad := func() (domain.ProductVisualAssetProofV1, error) {
		return out, domain.E("product_visual_source_changed", "实际原件的格式、字节或图像规格与固定来源不一致")
	}
	if want.Bytes < 1 || want.Bytes > MaxUpload || !domain.ValidSHA256(want.SHA256) {
		return bad()
	}
	file, e := s.Resolve(ctx, p, want.AssetID)
	if e != nil {
		return out, e
	}
	stat, e := os.Stat(file)
	if e != nil {
		return out, e
	}
	if stat.Size() != want.Bytes {
		return bad()
	}
	f, e := os.Open(file)
	if e != nil {
		return out, e
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(f, MaxUpload+1))
	if e != nil {
		return out, e
	}
	sum := sha256.Sum256(raw)
	if int64(len(raw)) != want.Bytes || hex.EncodeToString(sum[:]) != want.SHA256 {
		return bad()
	}
	if want.MIMEType == "image/svg+xml" {
		return out, ctx.Err()
	}
	if want.MIMEType != "image/png" && want.MIMEType != "image/jpeg" {
		return bad()
	}
	config, format, e := image.DecodeConfig(bytes.NewReader(raw))
	if e != nil || "image/"+format != want.MIMEType || config.Width != want.Width || config.Height != want.Height || config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 32000000 {
		return bad()
	}
	orientation, e := projectRecipeOrientation(bytes.NewReader(raw), format)
	if e != nil {
		return out, e
	}
	img, actual, e := image.Decode(bytes.NewReader(raw))
	if e != nil || actual != format {
		return bad()
	}
	transparent := false
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y && !transparent; y++ {
		if e = ctx.Err(); e != nil {
			return out, e
		}
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a != 0xffff {
				transparent = true
				break
			}
		}
	}
	w, h := want.Width, want.Height
	if orientation >= 5 {
		w, h = h, w
	}
	v := domain.ProductVisualImageV1{AssetID: want.AssetID, SHA256: want.SHA256, Bytes: want.Bytes, MIMEType: want.MIMEType, Width: want.Width, Height: want.Height, Orientation: orientation, DisplayWidth: w, DisplayHeight: h, HasTransparency: transparent}
	if e = domain.ValidateProductVisualImage(v); e != nil {
		return out, e
	}
	out.Image = &v
	return out, ctx.Err()
}
