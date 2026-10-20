package gateway

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
)

const ImageEditRecipe = "orafo.masked-source-pixel-preservation.v1"
const MaskMeaning = "painted_area_is_editable"

type ImageEditInput struct {
	ProviderPlan          *ImageEditProviderPlanV1 `json:"providerPlan,omitempty"`
	SubmittedSourceSHA256 string                   `json:"submittedSourceSha256,omitempty"`
	EditableBounds        *ImageEditBoundsV1       `json:"editableBounds,omitempty"`
	SourceSHA256          string                   `json:"sourceSha256"`
	MaskSHA256            string                   `json:"maskSha256"`
	Width                 int                      `json:"width"`
	Height                int                      `json:"height"`
	Recipe                string                   `json:"recipe"`
	SourcePNG             []byte                   `json:"-"`
	ProviderMaskPNG       []byte                   `json:"-"`
}

type PixelProtection struct {
	Recipe                string `json:"recipe"`
	MaskMeaning           string `json:"maskMeaning"`
	Width                 int    `json:"width"`
	Height                int    `json:"height"`
	ChannelDepth          int    `json:"channelDepth"`
	ProtectedPixels       int    `json:"protectedPixels"`
	EditablePixels        int    `json:"editablePixels"`
	Verified              bool   `json:"verified"`
	EncodedOutputVerified bool   `json:"encodedOutputVerified"`
}

func imageError(code, message string) error {
	return &Error{Code: code, Message: message, Certainty: "not_dispatched"}
}
func decodeEditImage(data []byte) (image.Image, error) {
	if len(data) == 0 || len(data) > 48<<20 {
		return nil, imageError("IMAGE_INPUT_INVALID", "Image input must be present and at most 48 MiB")
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 16777216 {
		return nil, imageError("IMAGE_INPUT_INVALID", "Only valid PNG/JPEG inputs of at most 16 megapixels are supported")
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, imageError("IMAGE_INPUT_INVALID", "Image could not be fully decoded")
	}
	return decoded, nil
}
func rgba16(pixel color.Color) color.NRGBA64 {
	if c, ok := pixel.(color.NRGBA64); ok {
		return c
	}
	if c, ok := pixel.(color.NRGBA); ok {
		return color.NRGBA64{R: uint16(c.R) * 257, G: uint16(c.G) * 257, B: uint16(c.B) * 257, A: uint16(c.A) * 257}
	}
	return color.NRGBA64Model.Convert(pixel).(color.NRGBA64)
}
func is16Bit(img image.Image) bool {
	switch img.(type) {
	case *image.NRGBA64, *image.RGBA64, *image.Gray16:
		return true
	}
	return false
}
func editCoverage(mask image.Image, x, y int) uint16 {
	c := rgba16(mask.At(x, y))
	gray := (uint64(c.R)*2126 + uint64(c.G)*7152 + uint64(c.B)*722 + 5000) / 10000
	return uint16((gray*uint64(c.A) + 32767) / 65535)
}
func pngBytes(img image.Image) ([]byte, error) {
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	if out.Len() > 48<<20 {
		return nil, imageError("IMAGE_INPUT_TOO_LARGE", "Normalized PNG exceeds 48 MiB")
	}
	return out.Bytes(), nil
}

// PrepareImageEdit converts app masks (white painted alpha = editable) into the
// provider convention (transparent = editable). No external URL is resolved here.
func PrepareImageEdit(sourceBytes, maskBytes []byte) (*ImageEditInput, error) {
	source, err := decodeEditImage(sourceBytes)
	if err != nil {
		return nil, err
	}
	mask, err := decodeEditImage(maskBytes)
	if err != nil {
		return nil, err
	}
	if source.Bounds().Size() != mask.Bounds().Size() {
		return nil, imageError("MASK_SIZE_MISMATCH", "Mask dimensions must exactly match the pinned source image")
	}
	bounds := source.Bounds()
	provider := image.NewNRGBA64(bounds)
	editable := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			coverage := editCoverage(mask, x, y)
			if coverage > 0 {
				editable++
			}
			provider.SetNRGBA64(x, y, color.NRGBA64{R: 65535, G: 65535, B: 65535, A: 65535 - coverage})
		}
	}
	if editable == 0 {
		return nil, imageError("MASK_EMPTY", "Paint at least one editable pixel before requesting an edit")
	}
	src, err := pngBytes(source)
	if err != nil {
		return nil, err
	}
	converted, err := pngBytes(provider)
	if err != nil {
		return nil, err
	}
	return &ImageEditInput{Width: bounds.Dx(), Height: bounds.Dy(), Recipe: ImageEditRecipe, SourcePNG: src, ProviderMaskPNG: converted}, nil
}

// CompositeProtected restores source pixels wherever the app mask is zero.
// Verification compares the actual encoded PNG readback with the decoded source.
func CompositeProtected(sourceBytes, maskBytes, generatedBytes []byte) ([]byte, PixelProtection, error) {
	report := PixelProtection{Recipe: ImageEditRecipe, MaskMeaning: MaskMeaning}
	source, err := decodeEditImage(sourceBytes)
	if err != nil {
		return nil, report, err
	}
	mask, err := decodeEditImage(maskBytes)
	if err != nil {
		return nil, report, err
	}
	generated, err := decodeEditImage(generatedBytes)
	if err != nil {
		return nil, report, err
	}
	bounds := source.Bounds()
	if bounds.Size() != mask.Bounds().Size() || bounds.Size() != generated.Bounds().Size() {
		return nil, report, &Error{Code: "EDIT_OUTPUT_SIZE_MISMATCH", Message: "Returned image dimensions differ from the source; original output is retained without resizing or regeneration", Certainty: "confirmed_failed"}
	}
	report.Width, report.Height = bounds.Dx(), bounds.Dy()
	report.ChannelDepth = 8
	var output interface {
		image.Image
		Set(int, int, color.Color)
	} = image.NewNRGBA(bounds)
	if is16Bit(source) {
		output = image.NewNRGBA64(bounds)
		report.ChannelDepth = 16
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			coverage := editCoverage(mask, x, y)
			s := rgba16(source.At(x, y))
			g := rgba16(generated.At(x, y))
			if coverage == 0 {
				report.ProtectedPixels++
				output.Set(x, y, s)
				continue
			}
			report.EditablePixels++
			blend := func(a, b uint16) uint16 {
				return uint16((uint64(a)*(65535-uint64(coverage)) + uint64(b)*uint64(coverage) + 32767) / 65535)
			}
			output.Set(x, y, color.NRGBA64{R: blend(s.R, g.R), G: blend(s.G, g.G), B: blend(s.B, g.B), A: blend(s.A, g.A)})
		}
	}
	encoded, err := pngBytes(output)
	if err != nil {
		return nil, report, err
	}
	decoded, _, err := image.Decode(bytes.NewReader(encoded))
	if err != nil {
		return nil, report, err
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if editCoverage(mask, x, y) == 0 && rgba16(source.At(x, y)) != rgba16(decoded.At(x, y)) {
				return nil, report, fmt.Errorf("strict pixel protection failed at %d,%d", x, y)
			}
		}
	}
	report.Verified = true
	report.EncodedOutputVerified = true
	return encoded, report, nil
}
