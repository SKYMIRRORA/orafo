package gateway

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// ChannelKeySlot is a masked projection of one env-backed provider key.
// Raw secrets never appear in JSON; Mask shows only a prefix hint and a short tail.
type ChannelKeySlot struct {
	ID          string `json:"id"`
	Channel     string `json:"channel"`
	Label       string `json:"label"`
	EnvVar      string `json:"envVar"`
	Side        string `json:"side"`
	Vendor      string `json:"vendor"`
	PrefixHint  string `json:"prefixHint"`
	Configured  bool   `json:"configured"`
	Mask        string `json:"mask,omitempty"`
	BillingMode string `json:"billingMode,omitempty"`
}

type channelKeySlotDef struct {
	ID         string
	Channel    string
	Label      string
	EnvVar     string
	Side       string
	Vendor     string
	PrefixHint string
}

// Dual-billing MiniMax sides use sk-cp- (subscription) and sk-api- (paygo).
// DashScope / Bailian use sk- (paygo on dashscope host) and sk-sp- (token plan).
var channelKeySlotCatalog = []channelKeySlotDef{
	{ID: "text-primary", Channel: "text", Label: "文字主钥匙", EnvVar: "ORAFO_TEXT_API_KEY", Side: "primary", Vendor: "minimax", PrefixHint: "sk-cp- 或 sk-api-"},
	{ID: "text-paygo", Channel: "text", Label: "文字按量", EnvVar: "ORAFO_TEXT_PAYGO_API_KEY", Side: "paygo", Vendor: "minimax", PrefixHint: "sk-api-"},
	{ID: "text-subscription", Channel: "text", Label: "文字订阅", EnvVar: "ORAFO_TEXT_SUBSCRIPTION_API_KEY", Side: "subscription", Vendor: "minimax", PrefixHint: "sk-cp-"},
	{ID: "image-primary", Channel: "image", Label: "图片主钥匙", EnvVar: "ORAFO_IMAGE_API_KEY", Side: "primary", Vendor: "minimax", PrefixHint: "sk-cp- 或 sk-api-"},
	{ID: "image-paygo", Channel: "image", Label: "图片按量", EnvVar: "ORAFO_IMAGE_PAYGO_API_KEY", Side: "paygo", Vendor: "minimax", PrefixHint: "sk-api-"},
	{ID: "image-subscription", Channel: "image", Label: "图片订阅", EnvVar: "ORAFO_IMAGE_SUBSCRIPTION_API_KEY", Side: "subscription", Vendor: "minimax", PrefixHint: "sk-cp-"},
	{ID: "video-primary", Channel: "video", Label: "视频主钥匙", EnvVar: "ORAFO_VIDEO_API_KEY", Side: "primary", Vendor: "minimax", PrefixHint: "sk-api-"},
	{ID: "video-paygo", Channel: "video", Label: "视频按量", EnvVar: "ORAFO_VIDEO_PAYGO_API_KEY", Side: "paygo", Vendor: "minimax", PrefixHint: "sk-api-"},
	{ID: "video-subscription", Channel: "video", Label: "视频订阅", EnvVar: "ORAFO_VIDEO_SUBSCRIPTION_API_KEY", Side: "subscription", Vendor: "minimax", PrefixHint: "sk-cp-"},
	{ID: "tts-primary", Channel: "tts", Label: "配音主钥匙", EnvVar: "ORAFO_TTS_API_KEY", Side: "primary", Vendor: "dashscope", PrefixHint: "sk-"},
	{ID: "tts-paygo", Channel: "tts", Label: "配音按量", EnvVar: "ORAFO_TTS_PAYGO_API_KEY", Side: "paygo", Vendor: "dashscope", PrefixHint: "sk-"},
	{ID: "tts-subscription", Channel: "tts", Label: "配音订阅", EnvVar: "ORAFO_TTS_SUBSCRIPTION_API_KEY", Side: "subscription", Vendor: "dashscope", PrefixHint: "sk-sp-"},
	{ID: "asr-primary", Channel: "asr", Label: "转写主钥匙", EnvVar: "ORAFO_ASR_API_KEY", Side: "primary", Vendor: "minimax", PrefixHint: "sk-cp- 或 sk-api-"},
	{ID: "asr-paygo", Channel: "asr", Label: "转写按量", EnvVar: "ORAFO_ASR_PAYGO_API_KEY", Side: "paygo", Vendor: "minimax", PrefixHint: "sk-api-"},
	{ID: "asr-subscription", Channel: "asr", Label: "转写订阅", EnvVar: "ORAFO_ASR_SUBSCRIPTION_API_KEY", Side: "subscription", Vendor: "minimax", PrefixHint: "sk-cp-"},
	{ID: "audio-minimax", Channel: "audio-minimax", Label: "MiniMax 语音", EnvVar: "ORAFO_AUDIO_MINIMAX_API_KEY", Side: "primary", Vendor: "minimax", PrefixHint: "sk-cp- 或 sk-api-"},
	{ID: "qwen-image", Channel: "qwen-image", Label: "千问图像", EnvVar: "ORAFO_QWEN_IMAGE_API_KEY", Side: "primary", Vendor: "dashscope", PrefixHint: "sk-"},
	{ID: "dashscope-token-plan", Channel: "dashscope", Label: "百炼令牌计划", EnvVar: "ORAFO_DASHSCOPE_TOKEN_PLAN_API_KEY", Side: "token_plan", Vendor: "dashscope", PrefixHint: "sk-sp-"},
	{ID: "decision", Channel: "decision", Label: "决策通道", EnvVar: "ORAFO_DECISION_API_KEY", Side: "primary", Vendor: "dashscope", PrefixHint: "sk- 或 sk-sp-"},
}

var (
	envLocalMu   sync.Mutex
	envLocalPath string
)

// SetChannelKeysEnvPath pins the .env.local file used for key upserts.
// Empty restores auto-discovery under the process working tree.
func SetChannelKeysEnvPath(path string) {
	envLocalMu.Lock()
	defer envLocalMu.Unlock()
	envLocalPath = strings.TrimSpace(path)
}

func resolveChannelKeysEnvPath() (string, error) {
	envLocalMu.Lock()
	pinned := envLocalPath
	envLocalMu.Unlock()
	if pinned != "" {
		return pinned, nil
	}
	if v := strings.TrimSpace(os.Getenv("ORAFO_ENV_LOCAL")); v != "" {
		return v, nil
	}
	candidates := []string{
		filepath.Join("backend", ".env.local"),
		".env.local",
		filepath.Join("..", "backend", ".env.local"),
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append([]string{
			filepath.Join(wd, "backend", ".env.local"),
			filepath.Join(wd, ".env.local"),
		}, candidates...)
	}
	for _, path := range candidates {
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			abs, absErr := filepath.Abs(path)
			if absErr != nil {
				return path, nil
			}
			return abs, nil
		}
	}
	return "", errors.New("找不到 backend/.env.local，请先运行 npm run setup:env 或 npm run dev")
}

// MaskAPIKey returns a display mask: recognized prefix + bullets + last 4 runes.
// Empty input yields an empty mask. The function never logs the raw key.
func MaskAPIKey(key string) string {
	k := strings.TrimSpace(key)
	if k == "" {
		return ""
	}
	prefix := ""
	for _, p := range []string{"sk-cp-", "sk-api-", "sk-sp-", "sk-"} {
		if strings.HasPrefix(k, p) {
			prefix = p
			break
		}
	}
	runes := []rune(k)
	if len(runes) <= 4 {
		if prefix != "" {
			return prefix + "••••"
		}
		return "••••"
	}
	tail := string(runes[len(runes)-4:])
	if prefix != "" {
		return prefix + "••••" + tail
	}
	return "••••" + tail
}

func classifySlotKey(vendor, key string) BillingMode {
	switch vendor {
	case "minimax":
		return ClassifyMiniMaxKey(key)
	case "dashscope":
		return ClassifyDashScopeKey(key)
	default:
		return ClassifyAPIKey(key)
	}
}

// ListChannelKeySlots projects every known env key slot with masks only.
func ListChannelKeySlots() []ChannelKeySlot {
	out := make([]ChannelKeySlot, 0, len(channelKeySlotCatalog))
	for _, def := range channelKeySlotCatalog {
		def = resolvedChannelKeySlot(def)
		raw := strings.TrimSpace(os.Getenv(def.EnvVar))
		slot := ChannelKeySlot{
			ID:         def.ID,
			Channel:    def.Channel,
			Label:      def.Label,
			EnvVar:     def.EnvVar,
			Side:       def.Side,
			Vendor:     def.Vendor,
			PrefixHint: def.PrefixHint,
			Configured: raw != "",
		}
		if raw != "" {
			slot.Mask = MaskAPIKey(raw)
			if mode := classifySlotKey(def.Vendor, raw); mode != BillingUnknown {
				slot.BillingMode = string(mode)
			}
		}
		out = append(out, slot)
	}
	return out
}

// ChannelKeyUpdate is one env var assignment. Empty Value clears the slot.
type ChannelKeyUpdate struct {
	EnvVar string `json:"envVar"`
	Value  string `json:"value"`
}

func knownChannelKeyEnv(envVar string) bool {
	for _, def := range channelKeySlotCatalog {
		if def.EnvVar == envVar {
			return true
		}
	}
	return false
}

func validateChannelKeyValue(envVar, value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if strings.ContainsAny(value, "\r\n\x00") {
		return errors.New("密钥不能包含换行")
	}
	if len(value) > 512 {
		return errors.New("密钥过长")
	}
	for _, def := range channelKeySlotCatalog {
		def = resolvedChannelKeySlot(def)
		if def.EnvVar != envVar {
			continue
		}
		mode := classifySlotKey(def.Vendor, value)
		switch def.Side {
		case "paygo":
			if def.Vendor == "minimax" && mode != BillingPaygo {
				return fmt.Errorf("%s 应按量钥匙，请使用 sk-api- 前缀", def.Label)
			}
			if def.Vendor == "dashscope" && mode != BillingPaygo {
				return fmt.Errorf("%s 应按量钥匙，请使用 sk- 前缀（非 sk-sp-）", def.Label)
			}
		case "subscription", "token_plan":
			if mode != BillingSubscription {
				if def.Vendor == "minimax" {
					return fmt.Errorf("%s 应订阅钥匙，请使用 sk-cp- 前缀", def.Label)
				}
				return fmt.Errorf("%s 应订阅/令牌钥匙，请使用 sk-sp- 前缀", def.Label)
			}
		}
		return nil
	}
	return errors.New("未知的通道钥匙槽")
}

// ApplyChannelKeyUpdates writes allowed keys into backend/.env.local and the
// process environment. It never returns raw secrets. Callers should refresh
// in-memory channel keys afterwards when a Gateway is held.
func ApplyChannelKeyUpdates(updates []ChannelKeyUpdate) ([]ChannelKeySlot, error) {
	if len(updates) == 0 {
		return ListChannelKeySlots(), nil
	}
	normalized := make([]ChannelKeyUpdate, 0, len(updates))
	seen := map[string]bool{}
	for _, item := range updates {
		envVar := strings.TrimSpace(item.EnvVar)
		if envVar == "" {
			return nil, errors.New("缺少环境变量名")
		}
		if !knownChannelKeyEnv(envVar) {
			return nil, fmt.Errorf("不允许写入 %s", envVar)
		}
		if seen[envVar] {
			return nil, fmt.Errorf("重复的钥匙槽 %s", envVar)
		}
		seen[envVar] = true
		value := strings.TrimSpace(item.Value)
		if err := validateChannelKeyValue(envVar, value); err != nil {
			return nil, err
		}
		normalized = append(normalized, ChannelKeyUpdate{EnvVar: envVar, Value: value})
	}

	path, err := resolveChannelKeysEnvPath()
	if err != nil {
		return nil, err
	}

	envLocalMu.Lock()
	defer envLocalMu.Unlock()

	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("无法读取 backend/.env.local")
	}
	text := string(raw)
	original := text
	for _, item := range normalized {
		text = upsertEnvAssignment(text, item.EnvVar, item.Value)
	}
	if text != original {
		// Refuse clobbering an external edit that landed between read and write.
		fresh, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, errors.New("无法核对 backend/.env.local")
		}
		if string(fresh) != original {
			return nil, errors.New("backend/.env.local 已在其他位置修改，请刷新后重试")
		}
		tmp := path + ".orafo-keys.tmp"
		if writeErr := os.WriteFile(tmp, []byte(text), 0o600); writeErr != nil {
			return nil, errors.New("无法写入临时密钥文件")
		}
		if renameErr := os.Rename(tmp, path); renameErr != nil {
			_ = os.Remove(tmp)
			return nil, errors.New("无法保存 backend/.env.local")
		}
	}
	for _, item := range normalized {
		_ = os.Setenv(item.EnvVar, item.Value)
	}
	return ListChannelKeySlots(), nil
}

func upsertEnvAssignment(text, key, value string) string {
	rendered := key + "="
	if value == "" {
		rendered = key + "="
	} else if strings.ContainsAny(value, " \t\"'#") || strings.Contains(value, "=") {
		escaped := strings.ReplaceAll(value, `\`, `\\`)
		escaped = strings.ReplaceAll(escaped, `"`, `\"`)
		rendered = key + `="` + escaped + `"`
	} else {
		rendered = key + "=" + value
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	prefix := key + "="
	found := false
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if strings.HasPrefix(trim, prefix) || strings.HasPrefix(line, prefix) {
			lines[i] = rendered
			found = true
			break
		}
	}
	if !found {
		if len(lines) == 0 {
			return rendered + "\n"
		}
		if lines[len(lines)-1] == "" {
			lines[len(lines)-1] = rendered
			lines = append(lines, "")
		} else {
			lines = append(lines, rendered, "")
		}
	}
	out := strings.Join(lines, "\n")
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out
}

// ReloadChannelKeysFromEnv refreshes credentials and chooses one complete
// account before a new Run is admitted. Existing receipts retain their original
// account fingerprint; no dispatched request is retried on another track.
func (g *Gateway) ReloadChannelKeysFromEnv() {
	if g == nil {
		return
	}
	// Restore the startup primary endpoint/model before applying keys. A prior
	// selection of a secondary must not turn its endpoint into the primary.
	for capability, primary := range g.billingPrimaries {
		switch capability {
		case "text.generate":
			g.Text = primary
		case "image.generate":
			g.Image = primary
		case "audio.asr":
			g.ASR = primary
		case "audio.dictate":
			g.Dictation = primary
		case "video.generate":
			g.Video = primary
		case "audio.tts":
			g.Speech = primary
		case "image.qwen":
			g.QwenImage = primary
		case "audio.minimax-hd":
			g.AudioMinimax = primary
		}
	}
	g.Text.APIKey = strings.TrimSpace(os.Getenv("ORAFO_TEXT_API_KEY"))
	g.Image.APIKey = strings.TrimSpace(os.Getenv("ORAFO_IMAGE_API_KEY"))
	g.ImageEditAPIKey = strings.TrimSpace(os.Getenv("ORAFO_IMAGE_EDIT_API_KEY"))
	g.Video.APIKey = strings.TrimSpace(os.Getenv("ORAFO_VIDEO_API_KEY"))
	g.Speech.APIKey = strings.TrimSpace(os.Getenv("ORAFO_TTS_API_KEY"))
	g.ASR.APIKey = strings.TrimSpace(os.Getenv("ORAFO_ASR_API_KEY"))
	g.Dictation.APIKey = strings.TrimSpace(firstNonEmpty(os.Getenv("ORAFO_DICTATION_API_KEY"), os.Getenv("ORAFO_TTS_API_KEY")))
	g.AudioMinimax.APIKey = strings.TrimSpace(os.Getenv("ORAFO_AUDIO_MINIMAX_API_KEY"))
	g.AudioSeed.APIKey = strings.TrimSpace(os.Getenv("ORAFO_AUDIO_SEED_API_KEY"))
	g.AudioEleven.APIKey = strings.TrimSpace(os.Getenv("ORAFO_AUDIO_ELEVEN_API_KEY"))
	g.AudioMureka.APIKey = strings.TrimSpace(os.Getenv("ORAFO_AUDIO_MUREKA_API_KEY"))
	g.QwenImage.APIKey = strings.TrimSpace(firstNonEmpty(os.Getenv("ORAFO_QWEN_IMAGE_API_KEY"), os.Getenv("ORAFO_TTS_API_KEY")))
	g.LocalImage.APIKey = strings.TrimSpace(os.Getenv("ORAFO_LOCAL_IMAGE_API_KEY"))
	g.Decision.APIKey = strings.TrimSpace(os.Getenv("ORAFO_DECISION_API_KEY"))
	configureBillingChannels(g)
}

func resolvedChannelKeySlot(def channelKeySlotDef) channelKeySlotDef {
	if def.Channel != "text" {
		return def
	}
	def.Vendor = textChannelVendor(Channel{Endpoint: os.Getenv("ORAFO_TEXT_ENDPOINT"), Model: os.Getenv("ORAFO_TEXT_MODEL")})
	if def.Vendor == "dashscope" {
		switch def.Side {
		case "primary":
			def.PrefixHint = "sk- 或 sk-sp-"
		case "paygo":
			def.PrefixHint = "sk-（非 sk-sp-）"
		case "subscription":
			def.PrefixHint = "sk-sp-"
		}
	}
	return def
}
