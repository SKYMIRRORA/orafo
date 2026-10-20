// Package artboard runs the fixed local Canvas renderer. It is not a public
// authoring API: callers must supply current authorized, hash-verified originals.
package artboard

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"orafo/internal/assets"
	"orafo/internal/domain"
)

type Font struct {
	ID     string `json:"id"`
	SHA256 string `json:"sha256"`
}
type Profile struct {
	SchemaVersion   int    `json:"schemaVersion"`
	RendererVersion string `json:"rendererVersion"`
	Digest          string `json:"digest"`
	NodeVersion     string `json:"nodeVersion"`
	BrowserVersion  string `json:"browserVersion"`
	Fonts           []Font `json:"fonts"`
	ModuleSHA256    string `json:"moduleSHA256"`
}
type Image struct {
	AssetID     string `json:"assetId"`
	SHA256      string `json:"sha256"`
	MIMEType    string `json:"mimeType"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Orientation int    `json:"orientation"`
	Bytes       []byte `json:"base64"`
}
type FontSelection struct {
	FontID string `json:"fontId"`
	SHA256 string `json:"sha256"`
}
type Layer struct {
	ID, Type                               string
	X, Y, Width, Height, Opacity, Rotation float64
	Hidden                                 bool
	AssetID, Text, FontID, Color           string
	FontSize, LetterSpacing, LineHeight    float64
	FontWeight                             int
}

func (e Layer) MarshalJSON() ([]byte, error) {
	v := map[string]any{"id": e.ID, "type": e.Type, "x": e.X, "y": e.Y, "width": e.Width, "height": e.Height, "opacity": e.Opacity, "rotation": e.Rotation}
	if e.Hidden {
		v["hidden"] = true
	}
	switch e.Type {
	case "image":
		v["assetId"] = e.AssetID
	case "rect":
		v["color"] = e.Color
	case "text":
		v["text"] = e.Text
		v["fontId"] = e.FontID
		v["fontSize"] = e.FontSize
		v["fontWeight"] = e.FontWeight
		v["letterSpacing"] = e.LetterSpacing
		v["lineHeight"] = e.LineHeight
		v["color"] = e.Color
	default:
		return nil, domain.E("artboard_input_invalid", "不支持的画板图层")
	}
	return json.Marshal(v)
}

type Board struct {
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	Background string  `json:"background"`
	Elements   []Layer `json:"elements"`
}
type ProtectedImage struct {
	LayerID                 string `json:"layerId"`
	AssetID                 string `json:"assetId"`
	SHA256                  string `json:"sha256"`
	Mode                    string `json:"mode"`
	Scale                   string `json:"scale"`
	SourceBoundaryConfirmed bool   `json:"sourceBoundaryConfirmed"`
}
type Request struct {
	SchemaVersion   int              `json:"schemaVersion"`
	RenderID        string           `json:"renderId"`
	ProfileDigest   string           `json:"profileDigest"`
	Board           Board            `json:"board"`
	Images          []Image          `json:"images"`
	Fonts           []FontSelection  `json:"fonts"`
	ProtectedImages []ProtectedImage `json:"protectedImages"`
}
type Result struct {
	SchemaVersion          int    `json:"schemaVersion"`
	RenderID               string `json:"renderId"`
	ProfileDigest          string `json:"profileDigest"`
	InputDigest            string `json:"inputDigest"`
	MIMEType               string `json:"mimeType"`
	Width                  int    `json:"width"`
	Height                 int    `json:"height"`
	SHA256                 string `json:"sha256"`
	Bytes                  int    `json:"bytes"`
	PNG                    []byte `json:"pngBase64"`
	BlockedNetworkAttempts int    `json:"blockedNetworkAttempts"`
}

// Env, when non-empty, is the child process environment. Existing callers leave
// it empty so the fixed sandbox below stays in place. Poster export on Windows
// sets a minimal environment that can start the local node executable.
type Renderer struct {
	NodePath, Directory string
	Env                 []string
}
type limitedOutput struct {
	bytes.Buffer
	max int
}

func (b *limitedOutput) Write(p []byte) (int, error) {
	if len(p) > b.max-b.Len() {
		return 0, errors.New("renderer output limit")
	}
	return b.Buffer.Write(p)
}
func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func (r Renderer) command(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	if !filepath.IsAbs(r.NodePath) || !filepath.IsAbs(r.Directory) {
		return nil, domain.E("artboard_runtime_unavailable", "渲染器需要固定的绝对路径")
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	argv := append([]string{filepath.Join(r.Directory, "cli.mjs")}, args...)
	cmd := exec.CommandContext(ctx, r.NodePath, argv...)
	// The deterministic renderer receives no provider credentials, DB URLs,
	// proxy settings, NODE_OPTIONS or dynamic-loader options from its worker.
	// A non-empty Env is only for the poster renderer, which may need a local
	// node to start; every other caller keeps this sandbox.
	if len(r.Env) == 0 {
		cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=/tmp", "TMPDIR=/tmp", "TMP=/tmp", "LANG=C.UTF-8", "LC_ALL=C.UTF-8"}
	} else {
		cmd.Env = r.Env
	}
	cmd.Stdin = bytes.NewReader(input)
	stdout := &limitedOutput{max: 190 * 1024 * 1024}
	stderr := &limitedOutput{max: 8192}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	configureCancellation(cmd)
	if e := cmd.Run(); e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var fail struct {
			Code string `json:"code"`
		}
		if json.Unmarshal(stderr.Bytes(), &fail) == nil && len(fail.Code) > 0 {
			return nil, domain.E("artboard_render_failed", fail.Code)
		}
		if len(r.Env) > 0 {
			detail := strings.TrimSpace(stderr.String())
			if detail == "" {
				detail = e.Error()
			}
			return nil, domain.E("artboard_render_failed", detail)
		}
		return nil, domain.E("artboard_render_failed", "固定画板渲染器执行失败")
	}
	return stdout.Bytes(), nil
}
func (r Renderer) Profile(ctx context.Context) (Profile, error) {
	var out Profile
	b, e := r.command(ctx, nil, "--profile")
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(b, &out); e != nil {
		return out, e
	}
	if out.SchemaVersion != 1 || !domain.ValidSHA256(out.Digest) || !domain.ValidSHA256(out.ModuleSHA256) || out.RendererVersion != "orafo-artboard-canvas-v1" || len(out.Fonts) != 2 {
		return out, domain.E("artboard_runtime_unavailable", "渲染器声明无效")
	}
	return out, nil
}
func (r Renderer) Render(ctx context.Context, in Request) (Result, error) {
	var out Result
	if in.SchemaVersion != 1 || !domain.ValidID(in.RenderID) || !domain.ValidSHA256(in.ProfileDigest) || in.Board.Width < 16 || in.Board.Height < 16 || in.Board.Width > 8192 || in.Board.Height > 8192 || int64(in.Board.Width)*int64(in.Board.Height) > 33554432 {
		return out, domain.E("artboard_input_invalid", "画板输入身份或大小无效")
	}
	if len(in.Images) > 16 || len(in.Board.Elements) > 64 {
		return out, domain.E("artboard_input_invalid", "画板资源数量过多")
	}
	var total int64
	for _, a := range in.Images {
		total += int64(len(a.Bytes))
		if total > 100*1024*1024 || len(a.Bytes) == 0 || sum(a.Bytes) != a.SHA256 {
			return out, domain.E("artboard_source_changed", "画板原件字节与声明不一致")
		}
		config, format, e := image.DecodeConfig(bytes.NewReader(a.Bytes))
		if e != nil || config.Width != a.Width || config.Height != a.Height || config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 32000000 || "image/"+format != a.MIMEType || (format != "png" && format != "jpeg") {
			return out, domain.E("artboard_source_changed", "画板原件格式或大小不一致")
		}
		orientation, e := assets.ImageOrientation(bytes.NewReader(a.Bytes), format)
		if e != nil || orientation != a.Orientation {
			return out, domain.E("artboard_source_changed", "画板原件方向与实际元数据不一致")
		}
	}
	raw, e := json.Marshal(in)
	if e != nil {
		return out, e
	}
	b, e := r.command(ctx, raw)
	if e != nil {
		return out, e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e = d.Decode(&out); e != nil {
		return out, e
	}
	if d.Decode(new(any)) != io.EOF {
		return out, errors.New("renderer response trailing data")
	}
	if out.SchemaVersion != 1 || out.RenderID != in.RenderID || out.ProfileDigest != in.ProfileDigest || out.InputDigest != sum(raw) || out.MIMEType != "image/png" || out.Width != in.Board.Width || out.Height != in.Board.Height || out.Bytes != len(out.PNG) || out.SHA256 != sum(out.PNG) || out.BlockedNetworkAttempts != 0 {
		return Result{}, domain.E("artboard_result_invalid", "实际PNG与固定请求不一致")
	}
	img, format, e := image.Decode(bytes.NewReader(out.PNG))
	if e != nil || format != "png" || img.Bounds().Dx() != out.Width || img.Bounds().Dy() != out.Height {
		return Result{}, fmt.Errorf("invalid renderer PNG")
	}
	return out, nil
}
