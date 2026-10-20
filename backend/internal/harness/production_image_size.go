package harness

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"orafo/internal/gateway"
)

func validateProductionImageSize(recipe, size string) error {
	if size == "" {
		return nil
	}
	if recipe != "provider.image" {
		return errors.New("IMAGE_SIZE_REQUIRES_IMAGE_STAGE")
	}
	switch size {
	case "1024x1024", "1536x1024", "1024x1536", "1536x864":
		return nil
	}
	return errors.New("IMAGE_SIZE_UNSUPPORTED")
}

// Only new explicitly sized production stages opt into this output contract.
// Decode the actual bytes; neither provider nor persisted metadata is evidence.
func productionImageDimensions(run Run, result gateway.Result) *gateway.Error {
	if run.ProductionTaskID == "" && run.CharacterMethodMedia == nil || run.Modality != "image" || run.Size == "" {
		return nil
	}
	width, height := 0, 0
	if _, e := fmt.Sscanf(run.Size, "%dx%d", &width, &height); e != nil || validateProductionImageSize("provider.image", run.Size) != nil {
		return &gateway.Error{Code: "IMAGE_SIZE_CONTRACT_INVALID", Message: "原阶段的图像尺寸合同无效，输出未登记为候选。", Certainty: "confirmed_failed"}
	}
	if len(result.Artifacts) != 1 {
		return &gateway.Error{Code: "IMAGE_SIZE_CONTRACT_MISSING", Message: "原阶段要求一张明确尺寸的图片，实际图片数量不符。", Certainty: "confirmed_failed"}
	}
	data := result.Artifacts[0].Data
	config, _, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 16_000_000 {
		return &gateway.Error{Code: "OUTPUT_DECODE_FAILED", Message: "实际返回的图像字节无法安全解码，未登记为候选。", Certainty: "confirmed_failed"}
	}
	decoded, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return &gateway.Error{Code: "OUTPUT_DECODE_FAILED", Message: "实际返回的图像字节无法解码，未登记为候选。", Certainty: "confirmed_failed"}
	}
	actual := decoded.Bounds()
	if actual.Dx() != width || actual.Dy() != height {
		return &gateway.Error{Code: "IMAGE_SIZE_CONTRACT_MISMATCH", Message: fmt.Sprintf("原阶段要求 %d×%d 像素，实际图片为 %d×%d。原结果已保留，未裁切或登记为符合合同的候选，不会自动重复生成。", width, height, actual.Dx(), actual.Dy()), Certainty: "confirmed_failed"}
	}
	return nil
}
