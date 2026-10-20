package artboard

import (
	"context"
	"encoding/json"

	"orafo/internal/domain"
)

// GraphicRenderer points at a versioned renderer directory. Both profiles pin
// the unchanged Canvas module, font bytes and separate transparent protocol.
// Renderer.Render still verifies every input hash and fully decodes the PNG.
type GraphicRenderer struct{ Renderer }
type GraphicProfile struct {
	Profile
	BaseProfileDigest string `json:"baseProfileDigest"`
}

func (r GraphicRenderer) Profile(ctx context.Context) (GraphicProfile, error) {
	var out GraphicProfile
	b, err := r.command(ctx, nil, "--profile")
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(b, &out); err != nil {
		return out, err
	}
	if out.SchemaVersion != 1 || !domain.SupportedGraphicCanvasRendererV6(out.RendererVersion) || !domain.ValidSHA256(out.BaseProfileDigest) || !domain.ValidSHA256(out.Digest) || !domain.ValidSHA256(out.ModuleSHA256) || len(out.Fonts) != 2 {
		return out, domain.E("artboard_runtime_unavailable", "透明包装渲染器声明无效")
	}
	return out, nil
}
