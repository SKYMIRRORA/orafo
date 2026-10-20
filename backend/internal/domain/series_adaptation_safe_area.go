package domain

import "unicode/utf8"

// This proves geometry only. Actual glyph fitting is checked by the fixed
// Canvas renderer with requireTextFit, never inferred from a character count.
func CheckSeriesBoardSafeAreaV1(board SeriesDesignDocumentV1, spec SeriesVariantSpecV1) error {
	if e := board.Validate(); e != nil {
		return e
	}
	if e := spec.Validate(); e != nil {
		return e
	}
	if board.Width != spec.Width || board.Height != spec.Height {
		return seriesInvalid("本版画板与固定尺寸不同")
	}
	if len(board.Background) != 7 {
		return seriesInvalid("本版固定画板背景需要明确RGB颜色；原件仍完整保留")
	}
	left := float64(spec.Width) * float64(spec.SafeArea.LeftBP) / 10000
	right := float64(spec.Width) * (1 - float64(spec.SafeArea.RightBP)/10000)
	top := float64(spec.Height) * float64(spec.SafeArea.TopBP) / 10000
	bottom := float64(spec.Height) * (1 - float64(spec.SafeArea.BottomBP)/10000)
	for _, l := range board.Elements {
		if l.Width < 1 || l.Height < 1 || (l.Type == "text" || l.Type == "rect") && len(l.Color) != 7 {
			return seriesInvalid("本版图层大小或颜色超出固定排版器范围")
		}
		if l.Type != "text" {
			continue
		}
		if utf8.RuneCountInString(l.Text) > 2000 || l.LineHeight < 0.5 || l.LineHeight > 4 || l.LetterSpacing < -20 || l.LetterSpacing > 200 {
			return seriesInvalid("本版文字或行距超出完整排版范围，请明确分层调整；不会截断")
		}
		if l.Hidden || l.Opacity <= 0 || l.X < left || l.Y < top || l.X+l.Width > right || l.Y+l.Height > bottom || l.FontSize < float64(spec.SafeArea.MinFontPixels) {
			return E("series_safe_area_conflict", "本版文字超出明确安全区、不可见或小于最小字号，请调整排版")
		}
	}
	return nil
}
