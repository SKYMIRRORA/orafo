package pricelist

import "orafo/internal/domain"

// MiniMax's CNY legacy-video list, recorded 2026-10-29. Quotes are per
// completed video, not requested seconds times a rounded per-second rate.
func hailuoQuote(c Call) (Quote, error) {
	bad := domain.E("price_unavailable", "海螺模型、时长或分辨率没有对应价目，未派发")
	if c.DurationSeconds != 6 && c.DurationSeconds != 10 || c.InputImages < 0 || c.InputImages > 1 {
		return Quote{}, bad
	}
	var credits int64
	switch c.Model {
	case "MiniMax-Hailuo-2.3", "MiniMax-Hailuo-02":
		if videoResolution(c.Resolution) == "768p" {
			credits = 2000
			if c.DurationSeconds == 10 {
				credits = 4000
			}
		} else if videoResolution(c.Resolution) == "1080p" && c.DurationSeconds == 6 {
			credits = 3500
		}
	case "MiniMax-Hailuo-2.3-Fast":
		if c.InputImages != 1 {
			return Quote{}, bad
		}
		if videoResolution(c.Resolution) == "768p" {
			credits = 1350
			if c.DurationSeconds == 10 {
				credits = 2250
			}
		} else if videoResolution(c.Resolution) == "1080p" && c.DurationSeconds == 6 {
			credits = 2310
		}
	}
	if credits == 0 {
		return Quote{}, bad
	}
	return Quote{Version: "hailuo-video-list-2026-10-29", SKU: "video." + c.Model + "." + videoResolution(c.Resolution), Model: c.Model, Credits: credits}, nil
}
