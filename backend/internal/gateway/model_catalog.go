package gateway

import (
	"strings"

	"orafo/internal/pricelist"
)

// CatalogModel is the menu returned to the client. Ready is true only when
// an enabled metadata row matches a live channel ability. Credentials never
// leave the channel.
type CatalogModel struct {
	Verification    string   `json:"verification,omitempty"`
	ID              string   `json:"id"`
	Modality        string   `json:"modality"`
	Name            string   `json:"name"`
	Summary         string   `json:"summary"`
	Wait            string   `json:"wait"`
	Capability      string   `json:"capability,omitempty"`
	Ready           bool     `json:"ready"`
	Purchasable     bool     `json:"purchasable"`
	FixtureOnly     bool     `json:"fixtureOnly,omitempty"`
	Placeholder     bool     `json:"placeholder,omitempty"`
	ConfiguredModel string   `json:"configuredModel,omitempty"`
	RecordedOn      string   `json:"recordedOn"`
	BillingModes    []string `json:"billingModes,omitempty"`
	ActiveBilling   string   `json:"activeBilling,omitempty"`
}

// Model metadata follows new-api's models table: a row is a name, vendor,
// description, endpoints and a name rule. It does not by itself make a model
// callable. A channel ability does that. Name rules match the upstream model
// the channel publishes: 0 exact, 1 prefix, 2 contains, 3 suffix.
//
// Adding a menu name is one modelMeta. Binding it is listing the capability
// and the upstream names that capability already publishes. A channel model
// with no metadata is a missing model and shows up as configured-*.

const (
	nameExact    = 0
	namePrefix   = 1
	nameContains = 2
	nameSuffix   = 3

	draftAny  = 0
	draftOnly = 1
	draftFull = -1
)

const ModelCatalogRecordedOn = "2026-10-28"

type modelMeta struct {
	id, modality, name, summary, wait, vendor, tags string
	endpoints                                       []string
	rule                                            int
	patterns                                        []string
	status                                          int
	draft                                           int
}

func officialModels() []modelMeta {
	rows := []modelMeta{
		{"minimax-m3", "text", "MiniMax M3", "原生多模态文字，OpenAI 兼容 chat", "", "minimax", "text", []string{"text.generate"}, nameExact, []string{"MiniMax-M3"}, 1, draftAny},
		{"minimax-m3.1-flash", "text", "MiniMax M3.1 Flash", "Frontier Coding，思考深度可调", "", "minimax", "text", []string{"text.generate"}, nameExact, []string{"MiniMax-M3.1-Flash"}, 1, draftAny},
		{"qwen3.8-max", "text", "千问 3.8 Max", "Token Plan 白名单：推理 / 视觉 / 文本", "", "aliyun", "text", []string{"text.generate"}, nameExact, []string{"qwen3.8-max"}, 1, draftAny},
		{"qwen3.8-flash", "text", "千问 3.8 Flash", "Token Plan 白名单：推理 / 视觉 / 文本", "", "aliyun", "text", []string{"text.generate"}, nameExact, []string{"qwen3.8-flash"}, 1, draftAny},
		{"qwen3.7-max", "text", "千问 3.7 Max", "Token Plan 白名单：推理 / 文本", "", "aliyun", "text", []string{"text.generate"}, nameExact, []string{"qwen3.7-max"}, 1, draftAny},
		{"qwen3.7-plus", "text", "千问 3.7 Plus", "Token Plan 白名单：推理 / 视觉 / 文本", "", "aliyun", "text", []string{"text.generate"}, nameExact, []string{"qwen3.7-plus"}, 1, draftAny},
		{"qwen3.6-flash", "text", "千问 3.6 Flash", "Token Plan 白名单：推理 / 视觉 / 文本", "", "aliyun", "text", []string{"text.generate"}, nameExact, []string{"qwen3.6-flash"}, 1, draftAny},
		{"seedance-2.5", "video", "Seedance 2.5", "全能参考，音画同步最长约 30 秒", "2min", "volcengine", "video", []string{"video.generate"}, nameExact, []string{"doubao-seedance-2-5-260628"}, 1, draftFull},
		{"seedance-2.5-sample", "video", "Seedance 2.5 样片", "样片模式，只出 480p", "1min", "volcengine", "video", []string{"video.generate"}, nameExact, []string{"doubao-seedance-2-5-260628"}, 1, draftOnly},
		{"seedance-2.0", "video", "Seedance 2.0", "音画同步最长约 15 秒", "2min", "volcengine", "video", []string{"video.generate"}, nameExact, []string{"doubao-seedance-2-0-260128"}, 1, draftAny},
		{"wan-3.0", "video", "Wan 3.0", "视频生成", "3min", "aliyun", "video", []string{"video.generate"}, nameExact, []string{"wan3.0-video"}, 1, draftAny},
		{"wan-3.0-prime", "video", "Wan 3.0 Prime", "优速视频生成", "1min", "aliyun", "video", []string{"video.generate"}, nameExact, []string{"wan3.0-video-prime"}, 1, draftAny},
		{"vidu-q4", "video", "Vidu Q4 Preview", "需要首帧，预览通道", "3min", "vidu", "video", []string{"video.generate"}, nameExact, []string{"viduq4-preview"}, 1, draftAny},
		{"minimax-h3", "video", "Minimax H3", "当前视频通道，768P/2K", "2min", "minimax", "video", []string{"video.generate"}, nameExact, []string{"MiniMax-H3"}, 1, draftAny},
		{"minimax-h3-highspeed", "video", "Minimax H3 Highspeed", "质量与速度平衡，仅 768P", "2min", "minimax", "video", []string{"video.generate"}, nameExact, []string{"MiniMax-H3-Highspeed"}, 1, draftAny},
		{"minimax-h3-lite", "video", "Minimax H3 Lite", "轻量视频，480P/768P", "2min", "minimax", "video", []string{"video.generate"}, nameExact, []string{"MiniMax-H3-Lite"}, 1, draftAny},
		{"minimax-h3-max", "video", "Minimax H3 Max", "极速视频，480P/768P", "2min", "minimax", "video", []string{"video.generate"}, nameExact, []string{"MiniMax-H3-Max"}, 1, draftAny},
		{"minimax-hailuo-2.3", "video", "海螺 2.3", "MiniMax v1 视频；6/10秒，1080P仅6秒", "2min", "minimax", "video hailuo", []string{"video.generate"}, nameExact, []string{"MiniMax-Hailuo-2.3"}, 1, draftAny},
		{"minimax-hailuo-02", "video", "海螺 02", "MiniMax v1 视频；独立原任务与文件回执", "2min", "minimax", "video hailuo", []string{"video.generate"}, nameExact, []string{"MiniMax-Hailuo-02"}, 1, draftAny},
		{"minimax-hailuo-2.3-fast", "video", "海螺 2.3 Fast", "图生视频，需要首帧", "2min", "minimax", "video hailuo", []string{"video.generate"}, nameExact, []string{"MiniMax-Hailuo-2.3-Fast"}, 1, draftAny},
		{"lib-image-2.5-pro", "image", "Lib Image 2.5 Pro", "精准生成与编辑，复杂指令稳定还原", "资料占位，未接入", "lib", "image reference-only", nil, nameExact, nil, 1, draftAny},
		{"lib-image-2.5-fast", "image", "Lib Image 2.5 Fast", "更快的出图", "资料占位，未接入", "lib", "image reference-only", nil, nameExact, nil, 1, draftAny},
		{"lib-image", "image", "Lib Image", "通用出图", "资料占位，未接入", "lib", "image reference-only", nil, nameExact, nil, 1, draftAny},
		{"general-image-pro", "image", "General Image Pro", "通用出图", "资料占位，未接入", "general", "image reference-only", nil, nameExact, nil, 1, draftAny},
		{"general-image-v2.1", "image", "General Image V2.1", "通用出图", "资料占位，未接入", "general", "image reference-only", nil, nameExact, nil, 1, draftAny},
		{"general-image-v2", "image", "General Image V2", "通用出图", "资料占位，未接入", "general", "image reference-only", nil, nameExact, nil, 1, draftAny},
		{"seedream-5.0-pro", "image", "Seedream 5.0 Pro", "参考图与局部编辑", "20s", "volcengine", "image", []string{"image.multireference", "image.edit"}, nameExact, []string{SeedreamEditModel}, 1, draftAny},
		{"image-01", "image", "image-01", "当前文字出图", "", "minimax", "image", []string{"image.generate"}, nameExact, []string{"image-01"}, 1, draftAny},
		{"image-01-live", "image", "image-01-live", "MiniMax 参考图生图", "20s", "minimax", "image", []string{"image.live"}, nameExact, []string{"image-01-live"}, 1, draftAny},
		{"qwen-image-3.0-pro", "image", "千问图像 3.0 Pro", "文字出图和最多 3 张参考图", "40s", "aliyun", "image", []string{"image.qwen-pro"}, nameExact, []string{"qwen-image-3.0-pro"}, 1, draftAny},
		{"qwen-image-3.0", "image", "千问图像 3.0", "更快的文字出图和参考图", "25s", "aliyun", "image", []string{"image.qwen"}, nameExact, []string{"qwen-image-3.0"}, 1, draftAny},
		{"qwen-image-2.1", "image", "千问图像 2.1 Turbo 本机", "这台电脑上的文生图和图生图，长边 1024", "1min", "aliyun", "image", []string{"image.local"}, nameExact, []string{"qwen-image-2.1"}, 1, draftAny},
		{"comfy-local", "image", "ComfyUI 本机", "固定 SDXL 文生图试点，仅提示词与画幅", "2min", "selfhosted", "image", []string{"image.comfy"}, nameExact, []string{"comfy-local"}, 1, draftAny},
		{"seed-audio-1.0", "audio", "Seed Audio 1.0", "多模态音频生成，支持人声、音效、音乐一体化创作", "", "bytedance", "audio", []string{"audio.seed"}, nameExact, []string{"seed-audio-1.0"}, 1, draftAny},
		{"minimax-speech-2.8-hd", "audio", "Minimax-speech-2.8-hd", "语音 HD", "", "minimax", "audio", []string{"audio.minimax-hd"}, nameExact, []string{"speech-2.8-hd"}, 1, draftAny},
		{"minimax-speech-2.8-turbo", "audio", "Minimax-speech-2.8-turbo", "语音 Turbo", "", "minimax", "audio", []string{"audio.minimax-turbo"}, nameExact, []string{"speech-2.8-turbo"}, 1, draftAny},
		{"minimax-speech-2.6-hd", "audio", "Minimax-speech-2.6-hd", "语音 2.6 HD", "", "minimax", "audio", []string{"audio.minimax-2.6-hd"}, nameExact, []string{"speech-2.6-hd"}, 1, draftAny},
		{"minimax-speech-2.6-turbo", "audio", "Minimax-speech-2.6-turbo", "语音 2.6 Turbo", "", "minimax", "audio", []string{"audio.minimax-2.6-turbo"}, nameExact, []string{"speech-2.6-turbo"}, 1, draftAny},
		{"eleven-v3", "audio", "Eleven V3", "语音", "", "eleven", "audio", []string{"audio.eleven"}, nameExact, []string{"eleven_v3"}, 1, draftAny},
		{"eleven-music-v3", "audio", "Eleven Music V3", "音乐", "", "eleven", "audio", []string{"audio.eleven-music"}, nameExact, []string{"music_v2_5"}, 1, draftAny},
		{"mureka-v8", "audio", "Mureka V8", "音乐", "", "mureka", "audio", []string{"audio.mureka"}, nameExact, []string{"mureka-8"}, 1, draftAny},
		{"gptsovits-v2", "audio", "GPT-SoVITS 配音", "自托管语音克隆配音，仅预设音色白名单", "", "selfhosted", "audio", []string{"audio.sovits"}, nameExact, []string{"gptsovits-v2"}, 1, draftAny},
		{"qwen3-tts", "audio", "千问配音", "当前配音", "", "aliyun", "audio", []string{"audio.tts"}, nameExact, []string{"qwen3-tts-flash", "qwen-audio-3.0-tts-plus"}, 1, draftAny},
		{"minimax-asr-1.0", "transcription", "MiniMax ASR 1.0", "语音转写", "", "minimax", "transcription", []string{"audio.asr"}, nameExact, []string{"asr-1.0"}, 1, draftAny},
		{"qwen3-asr-flash", "dictation", "千问听写 ASR Flash", "麦克风听写", "", "aliyun", "dictation", []string{"audio.dictate"}, nameExact, []string{"qwen3-asr-flash", "qwen-audio-3.0-asr-flash"}, 1, draftAny},
		{"decision-model-preview", "decision", "百炼决策模型", "独立结构化决策；明确报价后使用原Run与账本，不自动加入既有编排", "待配置决策通道及版本化价格", "aliyun", "decision protocol=bailian-system-one", []string{"decision.systemone", "decision.choose", "decision.score"}, nameExact, []string{"decision-model-preview"}, 1, draftAny},
		{"jev-system-one", "decision", "Jev System One", "独立Jev结构化决策；明确报价后使用原Run与账本，不自动加入既有编排", "待配置决策通道及版本化价格", "typesafe", "decision protocol=jev", []string{"decision.systemone", "decision.choose", "decision.score"}, namePrefix, []string{"jev"}, 1, draftAny},
	}
	return rows
}

// BoundChannel is the live adapter that currently serves a model. It names
// the channel type only. Endpoints and keys stay on the channel.
type BoundChannel struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// ManagedModel is one menu row plus the new-api management fields. Missing is
// true when a live channel published an upstream name that no metadata covers.
type ManagedModel struct {
	Verification  string         `json:"verification,omitempty"`
	Revision      int64          `json:"revision"`
	Patterns      []string       `json:"patterns"`
	ID            string         `json:"id"`
	Modality      string         `json:"modality"`
	Name          string         `json:"name"`
	Summary       string         `json:"summary"`
	Vendor        string         `json:"vendor"`
	Tags          string         `json:"tags"`
	NameRule      int            `json:"nameRule"`
	Status        int            `json:"status"`
	SyncOfficial  int            `json:"syncOfficial"`
	Endpoints     []string       `json:"endpoints"`
	Ready         bool           `json:"ready"`
	Upstream      string         `json:"upstream,omitempty"`
	BoundChannels []BoundChannel `json:"boundChannels"`
	Missing       bool           `json:"missing"`
	BillingModes  []string       `json:"billingModes,omitempty"`
	ActiveBilling string         `json:"activeBilling,omitempty"`
}

type CatalogVendor struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// ModelDesk is the management projection: vendors, metadata, and upstream
// names that a channel published without metadata.
type ModelDesk struct {
	Vendors []CatalogVendor `json:"vendors"`
	Models  []ManagedModel  `json:"models"`
	Missing []string        `json:"missing"`
}

func (g *Gateway) ModelCatalog() []CatalogModel {
	if g == nil {
		g = &Gateway{}
	}
	out := []CatalogModel{}
	for _, row := range catalogFrom(g, g.modelMetas()) {
		// G-03: nil-endpoint placeholders never enter the public selection menu.
		if row.Placeholder {
			continue
		}
		if row.Modality == "image" || row.Modality == "video" || row.Modality == "audio" {
			out = append(out, row)
		}
	}
	return out
}

func (g *Gateway) ModelDesk() ModelDesk {
	if g == nil {
		g = &Gateway{}
	}
	metas := g.modelMetas()
	byID := make(map[string]modelMeta, len(metas))
	for _, meta := range metas {
		byID[meta.id] = meta
	}
	caps := g.Capabilities()
	// The management view includes disabled metadata; the selection menu does not.
	catalogMetas := append([]modelMeta{}, metas...)
	for i := range catalogMetas {
		catalogMetas[i].status = 1
	}
	catalog := catalogFrom(g, catalogMetas)
	models := make([]ManagedModel, 0, len(catalog))
	counts := map[string]int{}
	for _, item := range catalog {
		meta, known := byID[item.ID]
		row := ManagedModel{ID: item.ID, Modality: item.Modality, Name: item.Name, Summary: item.Summary, Status: 1, Patterns: []string{}, Endpoints: []string{}, BoundChannels: []BoundChannel{}, Ready: item.Ready, Verification: item.Verification, Missing: !known}
		if known {
			row.Vendor = meta.vendor
			row.Tags = meta.tags
			row.NameRule = meta.rule
			row.Status = meta.status
			row.SyncOfficial = 1
			row.Patterns = append([]string{}, meta.patterns...)
			for _, stored := range g.modelMetadata {
				if stored.ID == item.ID {
					row.Revision = stored.Revision
					row.SyncOfficial = 0
				}
			}
			row.Ready = item.Ready && meta.status == 1
			if len(meta.endpoints) > 0 {
				row.Endpoints = append([]string{}, meta.endpoints...)
			}
			counts[meta.vendor]++
		}
		if item.Ready {
			row.Upstream = item.ConfiguredModel
			row.BoundChannels = []BoundChannel{g.boundChannel(item.Capability)}
		}
		if row.Ready {
			row.BillingModes, row.ActiveBilling = g.billingForLegacyChannel(item.Capability)
		}
		models = append(models, row)
	}
	vendors := make([]CatalogVendor, 0, 9)
	seen := map[string]bool{}
	for _, meta := range metas {
		if seen[meta.vendor] || counts[meta.vendor] == 0 {
			continue
		}
		seen[meta.vendor] = true
		vendors = append(vendors, CatalogVendor{ID: meta.vendor, Name: vendorName(meta.vendor), Count: counts[meta.vendor]})
	}
	return ModelDesk{Vendors: vendors, Models: models, Missing: missingUpstream(caps, metas)}
}

func vendorName(id string) string {
	switch id {
	case "volcengine":
		return "火山方舟"
	case "aliyun":
		return "阿里云"
	case "vidu":
		return "Vidu"
	case "minimax":
		return "MiniMax"
	case "lib":
		return "Lib"
	case "general":
		return "通用"
	case "bytedance":
		return "字节"
	case "eleven":
		return "ElevenLabs"
	case "mureka":
		return "Mureka"
	case "selfhosted":
		return "自托管"
	case "typesafe":
		return "TypeSafe / Jev"
	default:
		return id
	}
}

func (g *Gateway) boundChannel(capability string) BoundChannel {
	switch capability {
	case "text.generate":
		return BoundChannel{Name: "文字", Type: "openai-compatible"}
	case "image.generate":
		return BoundChannel{Name: "出图", Type: channelType(g.ImageProtocol, "image")}
	case "image.live":
		return BoundChannel{Name: "参考图生图", Type: "minimax"}
	case "image.qwen", "image.qwen-pro":
		return BoundChannel{Name: "千问图像", Type: "qwen"}
	case "image.local":
		return BoundChannel{Name: "本机图像", Type: "local"}
	case "image.comfy":
		return BoundChannel{Name: "ComfyUI 本机", Type: "comfy"}
	case "image.multireference", "image.edit":
		return BoundChannel{Name: "Seedream", Type: channelType(g.ImageEditProtocol, "seedream")}
	case "video.generate":
		return BoundChannel{Name: "视频", Type: channelType(g.VideoProtocol, "video")}
	case "audio.tts":
		return BoundChannel{Name: "配音", Type: channelType(g.SpeechProtocol, "dashscope")}
	case "audio.seed":
		return BoundChannel{Name: "Seed Audio", Type: "seed"}
	case "audio.minimax-hd", "audio.minimax-turbo", "audio.minimax-2.6-hd", "audio.minimax-2.6-turbo":
		return BoundChannel{Name: "MiniMax 语音", Type: "minimax"}
	case "audio.asr":
		return BoundChannel{Name: "转写", Type: "minimax"}
	case "audio.dictate":
		return BoundChannel{Name: "听写", Type: "dashscope"}
	case "audio.eleven":
		return BoundChannel{Name: "Eleven 语音", Type: "eleven"}
	case "audio.eleven-music":
		return BoundChannel{Name: "Eleven 音乐", Type: "eleven"}
	case "audio.mureka":
		return BoundChannel{Name: "Mureka", Type: "mureka"}
	case "audio.sovits":
		return BoundChannel{Name: "GPT-SoVITS 配音", Type: "sovits"}
	case "decision.systemone", "decision.choose", "decision.score":
		return BoundChannel{Name: "决策", Type: channelType(g.DecisionProvider, "bailian")}
	default:
		return BoundChannel{Name: "通道", Type: channelType(capability, "channel")}
	}
}

func channelType(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func missingUpstream(caps []Capability, metas []modelMeta) []string {
	covered := map[string]bool{}
	for _, meta := range metas {
		// A disabled registered model still owns its upstream name. Otherwise a
		// configured-* fallback would immediately bypass the disabled row.
		for _, cap := range caps {
			if !cap.Available || cap.Model == "" {
				continue
			}
			for _, endpoint := range meta.endpoints {
				if endpoint != cap.ID {
					continue
				}
				for _, pattern := range meta.patterns {
					if modelNameMatches(meta.rule, pattern, cap.Model) {
						covered[cap.Model] = true
					}
				}
			}
		}
	}
	missing := []string{}
	seen := map[string]bool{}
	for _, cap := range caps {
		if !cap.Available || cap.Model == "" || covered[cap.Model] || seen[cap.Model] {
			continue
		}
		seen[cap.Model] = true
		missing = append(missing, cap.Model)
	}
	return missing
}

func findMetaForCatalogID(id string) modelMeta {
	for _, m := range officialModels() {
		if m.id == id {
			return m
		}
	}
	return modelMeta{}
}

func catalogModelPriced(meta modelMeta) bool {
	if len(meta.patterns) == 0 {
		return false
	}
	modality := meta.modality
	switch modality {
	case "transcription":
		modality = "asr"
	case "audio":
		modality = "speech"
	case "decision", "dictation":
		return false
	}
	for _, pattern := range meta.patterns {
		if pricelist.HasNonEmptyPrice(modality, pattern) {
			return true
		}
	}
	return false
}

func catalogModelFixtureOnly(id string) bool {
	switch {
	case strings.HasPrefix(id, "seedance-"), strings.HasPrefix(id, "wan-"), strings.HasPrefix(id, "vidu-"):
		return true
	default:
		return false
	}
}

func catalogFrom(g *Gateway, metas []modelMeta) []CatalogModel {
	caps := g.Capabilities()
	result := make([]CatalogModel, 0, len(metas)+3)
	for _, meta := range metas {
		if meta.status != 1 {
			continue
		}
		item := CatalogModel{ID: meta.id, Modality: meta.modality, Name: meta.name, Summary: meta.summary, Wait: meta.wait, RecordedOn: ModelCatalogRecordedOn}
		if len(meta.endpoints) == 0 {
			// G-03: endpoints=nil is documentation-only; never Ready/purchasable.
			item.Placeholder = true
			item.Verification = "placeholder_no_endpoints"
			item.Ready = false
			item.Purchasable = false
			result = append(result, item)
			continue
		}
		item.FixtureOnly = catalogModelFixtureOnly(meta.id)
		if item.FixtureOnly && item.Verification == "" {
			item.Verification = "fixture_only_unverified_production_output"
		}
		if draftAllows(g, meta) {
			if cap, ok := g.matchAbility(caps, meta); ok {
				item.Ready = true
				item.Capability = cap.ID
				if cap.Verification != "" {
					item.Verification = cap.Verification
				}
				item.ConfiguredModel = cap.Model
			}
		}
		// G-04: fixture-only rows may be Ready for demos but are not purchasable.
		// Section 18: purchasable also requires a non-empty pricelist quote for an upstream pattern.
		item.Purchasable = item.Ready && !item.FixtureOnly && !item.Placeholder && catalogModelPriced(meta)
		result = append(result, item)
	}
	for _, extra := range []struct{ modality, capability, id, summary string }{
		{"image", "image.generate", "configured-image", "当前已接入的出图模型"},
		{"video", "video.generate", "configured-video", "当前已接入的视频模型"},
		{"audio", "audio.tts", "configured-audio", "当前已接入的配音模型"},
	} {
		cap, ok := liveCapability(caps, extra.capability)
		if !ok || catalogCovers(result, extra.modality, extra.capability, cap.Model) {
			continue
		}
		blocked := false
		for _, meta := range metas {
			if meta.status == 0 {
				for _, endpoint := range meta.endpoints {
					if endpoint == cap.ID {
						for _, pattern := range meta.patterns {
							if modelNameMatches(meta.rule, pattern, cap.Model) {
								blocked = true
							}
						}
					}
				}
			}
		}
		if blocked {
			continue
		}
		result = insertCatalog(result, CatalogModel{ID: extra.id, Modality: extra.modality, Name: cap.Model, Summary: extra.summary, Capability: extra.capability, Ready: true, ConfiguredModel: cap.Model, RecordedOn: ModelCatalogRecordedOn})
	}
	for i := range result {
		if result[i].Ready {
			result[i].BillingModes, result[i].ActiveBilling = g.billingForLegacyChannel(result[i].Capability)
		}
		if result[i].Placeholder {
			result[i].Ready = false
			result[i].Purchasable = false
			continue
		}
		if result[i].FixtureOnly {
			result[i].Purchasable = false
			continue
		}
		meta := findMetaForCatalogID(result[i].ID)
		result[i].Purchasable = result[i].Ready && catalogModelPriced(meta)
	}
	return result
}

// This is a read-only projection of configured modes and the ready adapter's
// active key prefix. It does not select a channel, verify an account or represent a bill.
func (g *Gateway) billingForLegacyChannel(capability string) ([]string, string) {
	if modes, active := g.configuredBillingModes(capability); len(modes) > 0 {
		return modes, active
	}
	mode := BillingUnknown
	switch capability {
	case "text.generate":
		if textChannelVendor(g.Text) == "dashscope" {
			mode = ClassifyDashScopeKey(g.Text.APIKey)
		} else {
			mode = ClassifyMiniMaxKey(g.Text.APIKey)
		}
	case "audio.asr":
		mode = ClassifyMiniMaxKey(g.ASR.APIKey)
	case "audio.dictate":
		mode = ClassifyDashScopeKey(g.Dictation.APIKey)
	case "image.generate", "image.live":
		if g.ImageProtocol == "minimax" {
			mode = ClassifyMiniMaxKey(g.Image.APIKey)
		}
	case "video.generate":
		if g.VideoProtocol == "" || g.VideoProtocol == "minimax" || g.VideoProtocol == "minimax-hailuo" {
			mode = ClassifyMiniMaxKey(g.Video.APIKey)
		} else if g.VideoProtocol == "wan" {
			mode = ClassifyDashScopeKey(g.Video.APIKey)
		}
	case "audio.minimax-hd", "audio.minimax-turbo", "audio.minimax-2.6-hd", "audio.minimax-2.6-turbo":
		mode = ClassifyMiniMaxKey(g.AudioMinimax.APIKey)
	case "audio.tts":
		if g.SpeechProtocol == "dashscope" {
			mode = ClassifyDashScopeKey(g.Speech.APIKey)
		}
	case "image.qwen", "image.qwen-pro":
		mode = ClassifyDashScopeKey(g.QwenImage.APIKey)
	}
	if mode == BillingUnknown {
		return nil, ""
	}
	return []string{string(mode)}, string(mode)
}

func draftAllows(g *Gateway, meta modelMeta) bool {
	switch meta.draft {
	case draftOnly:
		return g.VideoDraft
	case draftFull:
		return !g.VideoDraft
	default:
		return true
	}
}

func (g *Gateway) matchAbility(caps []Capability, meta modelMeta) (Capability, bool) {
	for _, endpoint := range meta.endpoints {
		cap, ok := liveCapability(caps, endpoint)
		if !ok {
			continue
		}
		models := []string{cap.Model}
		if endpoint == "video.generate" {
			if served := g.videoChannelModels(); len(served) > 0 {
				models = served
			}
		}
		for _, pattern := range meta.patterns {
			for _, model := range models {
				if modelNameMatches(meta.rule, pattern, model) {
					cap.Model = model
					return cap, true
				}
			}
		}
	}
	return Capability{}, false
}

func modelNameMatches(rule int, pattern, model string) bool {
	switch rule {
	case namePrefix:
		return pattern != "" && strings.HasPrefix(model, pattern)
	case nameContains:
		return pattern != "" && strings.Contains(model, pattern)
	case nameSuffix:
		return pattern != "" && strings.HasSuffix(model, pattern)
	default:
		return pattern != "" && model == pattern
	}
}

func liveCapability(caps []Capability, id string) (Capability, bool) {
	for _, cap := range caps {
		if cap.ID == id && cap.Available && cap.Model != "" {
			return cap, true
		}
	}
	return Capability{}, false
}

func catalogCovers(list []CatalogModel, modality, capability, model string) bool {
	for _, item := range list {
		if item.Modality == modality && item.Capability == capability && item.Ready && item.ConfiguredModel == model {
			return true
		}
	}
	return false
}

func insertCatalog(list []CatalogModel, extra CatalogModel) []CatalogModel {
	last := -1
	for i, item := range list {
		if item.Modality == extra.Modality {
			last = i
		}
	}
	if last < 0 {
		return append(list, extra)
	}
	next := append([]CatalogModel{}, list[:last+1]...)
	next = append(next, extra)
	return append(next, list[last+1:]...)
}
