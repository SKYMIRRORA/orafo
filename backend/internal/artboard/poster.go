package artboard

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unicode/utf8"

	"orafo/internal/assets"
	"orafo/internal/domain"
)

// PosterLayout is the editor board. textAlign is accepted from the editor and
// deliberately not forwarded: the canvas request rejects any text key other
// than the original set, and textAlign is not one of them.
type PosterLayout struct {
	Width      int             `json:"width"`
	Height     int             `json:"height"`
	Background string          `json:"background"`
	Elements   []PosterElement `json:"elements"`
}

type PosterElement struct {
	ID            string          `json:"id"`
	Type          string          `json:"type"`
	X             float64         `json:"x"`
	Y             float64         `json:"y"`
	Width         float64         `json:"width"`
	Height        float64         `json:"height"`
	Opacity       *float64        `json:"opacity,omitempty"`
	Rotation      *float64        `json:"rotation,omitempty"`
	Hidden        bool            `json:"hidden,omitempty"`
	AssetID       string          `json:"assetId,omitempty"`
	URL           string          `json:"url,omitempty"`
	Text          string          `json:"text,omitempty"`
	FontFamily    string          `json:"fontFamily,omitempty"`
	FontSize      float64         `json:"fontSize,omitempty"`
	FontWeight    int             `json:"fontWeight,omitempty"`
	LetterSpacing *float64        `json:"letterSpacing,omitempty"`
	LineHeight    *float64        `json:"lineHeight,omitempty"`
	Color         string          `json:"color,omitempty"`
	TextAlign     string          `json:"textAlign,omitempty"`
	BrandRef      json.RawMessage `json:"brandRef,omitempty"`
}

type PosterImage struct {
	AssetID string
	Bytes   []byte
}

type PosterSource struct {
	Layout      PosterLayout
	BaseAssetID string
	Images      []PosterImage
	Provider    string
}

var posterHex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func LocalNodeRenderer(directory string) (Renderer, error) {
	node, err := exec.LookPath("node")
	if err != nil {
		return Renderer{}, domain.E("artboard_runtime_unavailable", err.Error())
	}
	node, err = filepath.Abs(node)
	if err != nil {
		return Renderer{}, err
	}
	directory, err = filepath.Abs(directory)
	if err != nil {
		return Renderer{}, err
	}
	if _, err = os.Stat(filepath.Join(directory, "cli.mjs")); err != nil {
		return Renderer{}, domain.E("artboard_runtime_unavailable", err.Error())
	}
	if _, err = os.Stat(filepath.Join(directory, "renderer-profile.json")); err != nil {
		return Renderer{}, domain.E("invalid_argument", "画板导出未配置：缺少 renderer-profile.json，无法导出成品图")
	}
	renderer := Renderer{NodePath: node, Directory: directory}
	if runtime.GOOS == "windows" {
		renderer.Env = windowsNodeEnv(node)
	}
	return renderer, nil
}

func windowsNodeEnv(nodePath string) []string {
	systemRoot := os.Getenv("SystemRoot")
	if systemRoot == "" {
		systemRoot = `C:\Windows`
	}
	tmp := os.TempDir()
	path := strings.Join([]string{filepath.Dir(nodePath), filepath.Join(systemRoot, "System32")}, string(os.PathListSeparator))
	return []string{
		"PATH=" + path,
		"PATHEXT=.COM;.EXE;.BAT;.CMD",
		"SystemRoot=" + systemRoot,
		"ComSpec=" + filepath.Join(systemRoot, "System32", "cmd.exe"),
		"TEMP=" + tmp,
		"TMP=" + tmp,
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
	}
}

func RenderPosterPage(ctx context.Context, renderer Renderer, source PosterSource) ([]byte, error) {
	pages, err := RenderPosterPages(ctx, renderer, []PosterSource{source})
	if err != nil {
		return nil, err
	}
	return pages[0], nil
}

func RenderPosterPages(ctx context.Context, renderer Renderer, sources []PosterSource) ([][]byte, error) {
	if len(sources) < 1 {
		return nil, domain.E("invalid_argument", "没有可导出的页面")
	}
	profile, err := renderer.Profile(ctx)
	if err != nil {
		return nil, err
	}
	out := make([][]byte, len(sources))
	for i, source := range sources {
		request, err := BuildPosterRequest(profile, source)
		if err != nil {
			return nil, err
		}
		result, err := renderer.Render(ctx, request)
		if err != nil {
			return nil, err
		}
		marked, err := StampAIGenerated(result.PNG, source.Provider)
		if err != nil {
			return nil, err
		}
		out[i] = marked
	}
	return out, nil
}

func BuildPosterRequest(profile Profile, source PosterSource) (Request, error) {
	layout := source.Layout
	background := layout.Background
	if background == "" {
		background = "#141414"
	}
	if !posterHex.MatchString(background) {
		return Request{}, domain.E("invalid_argument", "颜色无法导出")
	}
	decoded := map[string]Image{}
	for _, item := range source.Images {
		img, err := decodePosterImage(item.AssetID, item.Bytes)
		if err != nil {
			return Request{}, err
		}
		decoded[item.AssetID] = img
	}
	var layers []Layer
	var images []Image
	included := map[string]bool{}
	include := func(id string) error {
		img, ok := decoded[id]
		if !ok {
			return domain.E("invalid_argument", "画面原件无法读取")
		}
		if !included[id] {
			images = append(images, img)
			included[id] = true
		}
		return nil
	}
	if source.BaseAssetID != "" {
		if err := include(source.BaseAssetID); err != nil {
			return Request{}, err
		}
		img := decoded[source.BaseAssetID]
		width, height := img.Width, img.Height
		if img.Orientation >= 5 {
			width, height = height, width
		}
		x, y, w, h := coverRect(layout.Width, layout.Height, width, height)
		layers = append(layers, Layer{
			ID: domain.ID(), Type: "image", X: x, Y: y, Width: w, Height: h, Opacity: 1, AssetID: img.AssetID,
		})
	}
	fonts := map[string]Font{}
	for _, element := range layout.Elements {
		fontID := ""
		if element.Type == "text" {
			font, err := fontFor(profile, element.FontFamily)
			if err != nil {
				return Request{}, err
			}
			fonts[font.ID] = font
			fontID = font.ID
		}
		if element.Type == "image" {
			if err := include(element.AssetID); err != nil {
				return Request{}, err
			}
		}
		layer, err := element.layer(fontID)
		if err != nil {
			return Request{}, err
		}
		layers = append(layers, layer)
	}
	if len(layers) == 0 {
		return Request{}, domain.E("invalid_argument", "这一页还没有文字或画面")
	}
	selections := make([]FontSelection, 0, len(fonts))
	for _, font := range profile.Fonts {
		if _, ok := fonts[font.ID]; ok {
			selections = append(selections, FontSelection{FontID: font.ID, SHA256: font.SHA256})
		}
	}
	if images == nil {
		images = []Image{}
	}
	return Request{
		SchemaVersion:   1,
		RenderID:        domain.ID(),
		ProfileDigest:   profile.Digest,
		Board:           Board{Width: layout.Width, Height: layout.Height, Background: background, Elements: layers},
		Images:          images,
		Fonts:           selections,
		ProtectedImages: []ProtectedImage{},
	}, nil
}

func fontFor(profile Profile, family string) (Font, error) {
	if len(profile.Fonts) == 0 {
		return Font{}, domain.E("artboard_runtime_unavailable", "渲染器声明无效")
	}
	lower := strings.ToLower(family)
	wantSerif := strings.Contains(lower, "serif") && !strings.Contains(lower, "sans")
	for _, font := range profile.Fonts {
		serif := strings.Contains(strings.ToLower(font.ID), "serif")
		if serif == wantSerif {
			return font, nil
		}
	}
	return profile.Fonts[0], nil
}

func (e PosterElement) layer(fontID string) (Layer, error) {
	if !domain.ValidID(e.ID) {
		return Layer{}, domain.E("invalid_argument", "图层无法导出")
	}
	opacity := 1.0
	if e.Opacity != nil {
		opacity = *e.Opacity
	}
	rotation := 0.0
	if e.Rotation != nil {
		rotation = *e.Rotation
	}
	layer := Layer{
		ID: e.ID, Type: e.Type, X: e.X, Y: e.Y, Width: e.Width, Height: e.Height,
		Opacity: opacity, Rotation: rotation, Hidden: e.Hidden,
	}
	switch e.Type {
	case "image":
		if !domain.ValidID(e.AssetID) {
			return Layer{}, domain.E("invalid_argument", "画面原件无法读取")
		}
		layer.AssetID = e.AssetID
	case "rect":
		color := e.Color
		if color == "" {
			color = "#3a3a3a"
		}
		if !posterHex.MatchString(color) {
			return Layer{}, domain.E("invalid_argument", "颜色无法导出")
		}
		layer.Color = color
	case "text":
		size := e.FontSize
		if size == 0 {
			size = 48
		}
		if size < 1 || size > 1024 {
			return Layer{}, domain.E("invalid_argument", "字号超出可导出范围")
		}
		weight := e.FontWeight
		if weight == 0 {
			weight = 400
		}
		if weight < 100 || weight > 900 {
			return Layer{}, domain.E("invalid_argument", "字号超出可导出范围")
		}
		letter := 0.0
		if e.LetterSpacing != nil {
			letter = *e.LetterSpacing
		}
		line := 1.3
		if e.LineHeight != nil {
			line = *e.LineHeight
		}
		color := e.Color
		if color == "" {
			color = "#f5f5f5"
		}
		if !posterHex.MatchString(color) || utf8.RuneCountInString(e.Text) > 2000 || strings.ContainsRune(e.Text, 0) {
			return Layer{}, domain.E("invalid_argument", "文字无法导出")
		}
		layer.Text = e.Text
		layer.FontID = fontID
		layer.FontSize = size
		layer.FontWeight = weight
		layer.LetterSpacing = letter
		layer.LineHeight = line
		layer.Color = color
	default:
		return Layer{}, domain.E("artboard_input_invalid", "不支持的画板图层")
	}
	return layer, nil
}

func decodePosterImage(assetID string, raw []byte) (Image, error) {
	if !domain.ValidID(assetID) || len(raw) == 0 {
		return Image{}, domain.E("invalid_argument", "画面原件无法读取")
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg") {
		return Image{}, domain.E("invalid_argument", "画面原件无法读取")
	}
	orientation, err := assets.ImageOrientation(bytes.NewReader(raw), format)
	if err != nil {
		return Image{}, domain.E("invalid_argument", "画面原件无法读取")
	}
	return Image{
		AssetID: assetID, SHA256: sum(raw), MIMEType: "image/" + format,
		Width: config.Width, Height: config.Height, Orientation: orientation, Bytes: raw,
	}, nil
}

func coverRect(boardW, boardH, imageW, imageH int) (x, y, w, h float64) {
	bw, bh := float64(boardW), float64(boardH)
	iw, ih := float64(imageW), float64(imageH)
	if iw < 1 || ih < 1 || bw < 1 || bh < 1 {
		return 0, 0, bw, bh
	}
	scale := math.Max(bw/iw, bh/ih)
	w, h = iw*scale, ih*scale
	return (bw - w) / 2, (bh - h) / 2, w, h
}

func PosterDownload(pages [][]byte) (filename, contentType string, body []byte, err error) {
	if len(pages) < 1 {
		return "", "", nil, domain.E("invalid_argument", "没有可导出的页面")
	}
	if len(pages) == 1 {
		return "01.png", "image/png", pages[0], nil
	}
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	for i, page := range pages {
		entry, err := archive.Create(fmt.Sprintf("%02d.png", i+1))
		if err != nil {
			return "", "", nil, err
		}
		if _, err = entry.Write(page); err != nil {
			return "", "", nil, err
		}
	}
	if err = archive.Close(); err != nil {
		return "", "", nil, err
	}
	return "图文.zip", "application/zip", buf.Bytes(), nil
}

var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

func StampAIGenerated(png []byte, provider string) ([]byte, error) {
	if len(png) < 8 || !bytes.Equal(png[:8], pngSignature) {
		return nil, domain.E("invalid_argument", "导出的画面不是 PNG")
	}
	head, tail, err := splitBeforeIEND(png)
	if err != nil {
		return nil, err
	}
	provider = cleanProvider(provider)
	text := "AI 生成"
	if provider != "" {
		text += "\n" + provider
	}
	var out bytes.Buffer
	out.Write(head)
	out.Write(pngChunk("iTXt", itxt("Comment", text)))
	out.Write(pngChunk("iTXt", itxt("XML:com.adobe.xmp", xmpPacket(provider))))
	out.Write(tail)
	return out.Bytes(), nil
}

func cleanProvider(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	var b strings.Builder
	n := 0
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
		n++
		if n >= 80 {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

func splitBeforeIEND(png []byte) (head, tail []byte, err error) {
	i := 8
	for i+12 <= len(png) {
		n := int(binary.BigEndian.Uint32(png[i : i+4]))
		if n < 0 || i+12+n > len(png) {
			return nil, nil, domain.E("invalid_argument", "导出的画面不是 PNG")
		}
		kind := string(png[i+4 : i+8])
		if kind == "IEND" {
			return png[:i], png[i:], nil
		}
		i += 12 + n
	}
	return nil, nil, domain.E("invalid_argument", "导出的画面不是 PNG")
}

func pngChunk(kind string, data []byte) []byte {
	buf := make([]byte, 12+len(data))
	binary.BigEndian.PutUint32(buf[:4], uint32(len(data)))
	copy(buf[4:8], kind)
	copy(buf[8:], data)
	sum := crc32.ChecksumIEEE(buf[4 : 8+len(data)])
	binary.BigEndian.PutUint32(buf[8+len(data):], sum)
	return buf
}

func itxt(keyword, text string) []byte {
	var b bytes.Buffer
	b.WriteString(keyword)
	b.WriteByte(0)
	b.WriteByte(0)
	b.WriteByte(0)
	b.WriteByte(0)
	b.WriteByte(0)
	b.WriteString(text)
	return b.Bytes()
}

func xmpPacket(provider string) string {
	creator := ""
	if provider != "" {
		creator = "<dc:creator><rdf:Seq><rdf:li>" + xmlEscape(provider) + "</rdf:li></rdf:Seq></dc:creator>"
	}
	return `<?xpacket begin="` + "\ufeff" + `" id="W5M0MpCehiHzreSzNTczkc9d"?>` +
		`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` +
		`<rdf:Description rdf:about="" xmlns:dc="http://purl.org/dc/elements/1.1/">` +
		`<dc:description><rdf:Alt><rdf:li xml:lang="x-default">AI 生成</rdf:li></rdf:Alt></dc:description>` +
		creator +
		`</rdf:Description></rdf:RDF></x:xmpmeta><?xpacket end="w"?>`
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
