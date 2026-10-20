package gateway

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Native MiniMax image_generation is not an OpenAI images/generations endpoint.
// Request base64 so the durable attempt owns immutable bytes before finalization.
func miniMaxImageBody(model, prompt, size string) map[string]any {
	body := map[string]any{"model": model, "prompt": prompt, "n": 1, "response_format": "base64", "prompt_optimizer": false}
	if size == "" {
		size = "1024x1024"
	}
	parts := strings.Split(size, "x")
	if len(parts) == 2 {
		width, _ := strconv.Atoi(parts[0])
		height, _ := strconv.Atoi(parts[1])
		body["width"], body["height"] = width, height
	}
	return body
}

func decodeMiniMaxImages(raw []byte, secrets ...string) ([]byte, string, error) {
	var response struct {
		ID   string `json:"id"`
		Data struct {
			Images []string `json:"image_base64"`
			URLs   []string `json:"image_urls"`
		} `json:"data"`
		Base *struct {
			Code    int    `json:"status_code"`
			Message string `json:"status_msg"`
		} `json:"base_resp"`
	}
	if json.Unmarshal(raw, &response) != nil {
		return nil, "", &Error{"OUTPUT_INVALID", "MiniMax returned an unreadable image response. Generation will not be repeated automatically.", "unknown_outcome", false}
	}
	if response.Base != nil && response.Base.Code != 0 {
		message := fmt.Sprintf("MiniMax 图像请求失败（错误码 %d）。", response.Base.Code)
		if detail := safeMiniMaxStatusMessage(response.Base.Message, secrets...); detail != "" {
			message += "供应商说明：" + detail + "。"
		}
		message += "请核对原请求参数与服务端设置；原记录已保留，不会自动重复发送。"
		return nil, response.ID, &Error{fmt.Sprintf("MINIMAX_STATUS_%d", response.Base.Code), message, "confirmed_failed", false}
	}
	if len(response.Data.Images) != 1 || response.Data.Images[0] == "" {
		return nil, response.ID, &Error{"OUTPUT_INVALID", "MiniMax did not return the requested single base64 image. Generation will not be repeated automatically.", "confirmed_failed", false}
	}
	converted, err := json.Marshal(map[string]any{"data": []map[string]string{{"b64_json": response.Data.Images[0]}}})
	return converted, response.ID, err
}
