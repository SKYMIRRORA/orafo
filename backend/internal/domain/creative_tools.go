package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const CreativeToolPrepare = "creative.tool.prepare"

// CreativeToolRequest is a project preparation request, never a provider dispatch.
// All generation still uses the original Runtime quote, Run and review paths.
type CreativeToolRequest struct {
	OperationID      string `json:"operationId"`
	Profile          string `json:"profile"`
	Title            string `json:"title,omitempty"`
	Prompt           string `json:"prompt,omitempty"`
	Script           string `json:"script,omitempty"`
	Subject          string `json:"subject,omitempty"`
	Product          string `json:"product,omitempty"`
	Audience         string `json:"audience,omitempty"`
	SellingPoints    string `json:"sellingPoints,omitempty"`
	CallToAction     string `json:"callToAction,omitempty"`
	ReferenceAssetID string `json:"referenceAssetId,omitempty"`
	SourceProjectID  string `json:"sourceProjectId,omitempty"`
	SourceBranchID   string `json:"sourceBranchId,omitempty"`
	SourceEntityID   string `json:"sourceEntityId,omitempty"`
	Ratio            string `json:"ratio,omitempty"`
	DurationSeconds  int    `json:"durationSeconds,omitempty"`
	Style            string `json:"style,omitempty"`
}

type CreativeToolStep struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Action   string `json:"action"`
	EntityID string `json:"entityId"`
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
}

var creativeToolNames = map[string]string{
	"ai-animation": "AI动画", "script-to-animation": "剧本转动画", "image-to-anime": "图片动漫化", "chibi-maker": "Q版人物", "ugc-video": "UGC种草视频", "ai-ads": "AI广告", "ai-film-maker": "AI电影制作", "ai-influencer": "AI虚拟网红",
}

func CreativeToolName(profile string) string { return creativeToolNames[profile] }
func CreativeToolImage(profile string) bool {
	return profile == "image-to-anime" || profile == "chibi-maker"
}

func NormalizeCreativeToolRequest(in CreativeToolRequest) (CreativeToolRequest, error) {
	bad := func() (CreativeToolRequest, error) {
		return in, E("invalid_argument", "创作工具资料不完整或超出限制，请保留输入并核对")
	}
	if !ValidID(in.OperationID) || CreativeToolName(in.Profile) == "" {
		return bad()
	}
	for _, field := range []struct {
		value string
		max   int
	}{{in.Title, 100}, {in.Prompt, 2000}, {in.Script, 20000}, {in.Subject, 2000}, {in.Product, 2000}, {in.Audience, 1000}, {in.SellingPoints, 2000}, {in.CallToAction, 1000}, {in.Style, 200}} {
		if !utf8.ValidString(field.value) || strings.ContainsRune(field.value, 0) || utf8.RuneCountInString(field.value) > field.max {
			return bad()
		}
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		in.Title = CreativeToolName(in.Profile)
	}
	if len(in.Title) > 300 {
		return bad()
	}
	if in.Ratio == "" {
		in.Ratio = "16:9"
		if in.Profile == "ugc-video" || in.Profile == "ai-influencer" {
			in.Ratio = "9:16"
		}
		if CreativeToolImage(in.Profile) {
			in.Ratio = "1:1"
		}
	}
	switch in.Ratio {
	case "16:9", "9:16", "1:1", "4:3", "3:4":
	default:
		return bad()
	}
	if !CreativeToolImage(in.Profile) {
		if in.DurationSeconds == 0 {
			in.DurationSeconds = 30
		}
		if in.DurationSeconds != 30 && in.DurationSeconds != 60 && in.DurationSeconds != 90 {
			return bad()
		}
	} else if in.DurationSeconds != 0 {
		return bad()
	}
	switch in.Profile {
	case "ai-animation", "ai-film-maker":
		if strings.TrimSpace(in.Prompt) == "" {
			return bad()
		}
	case "script-to-animation":
		if strings.TrimSpace(in.Script) == "" {
			return bad()
		}
	case "chibi-maker":
		if strings.TrimSpace(in.Subject) == "" {
			return bad()
		}
	case "ugc-video":
		if strings.TrimSpace(in.Product) == "" {
			return bad()
		}
	case "ai-ads":
		if strings.TrimSpace(in.Product) == "" || strings.TrimSpace(in.SellingPoints) == "" {
			return bad()
		}
	case "ai-influencer":
		if strings.TrimSpace(in.Subject) == "" || strings.TrimSpace(in.Prompt) == "" {
			return bad()
		}
	case "image-to-anime":
		for _, id := range []string{in.ReferenceAssetID, in.SourceProjectID, in.SourceBranchID, in.SourceEntityID} {
			if !ValidID(id) {
				return bad()
			}
		}
	}
	if in.Profile != "image-to-anime" && (in.ReferenceAssetID != "" || in.SourceProjectID != "" || in.SourceBranchID != "" || in.SourceEntityID != "") {
		return bad()
	}
	return in, nil
}

func CreativeToolDerivedID(operation, slot string) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:creative-tool:v1:"+operation+":"+slot)).String()
}

func CreativeToolDigest(in CreativeToolRequest) string {
	raw, _ := json.Marshal(in)
	return ScriptHash(string(raw))
}

func CreativeToolDescription(in CreativeToolRequest) string {
	return CreativeToolName(in.Profile) + " · " + in.Prompt + "\n创作资料：" + CreativeToolDigest(in)
}

// CompileCreativeToolPrompt keeps user facts separate from proposed creative text.
// It makes no claim that actors, scenes, video or lip sync have been generated.
func CompileCreativeToolPrompt(in CreativeToolRequest) string {
	lines := []string{"创作任务：" + CreativeToolName(in.Profile)}
	for _, f := range []struct{ label, value string }{{"用户要求", in.Prompt}, {"角色设定", in.Subject}, {"商品事实", in.Product}, {"受众", in.Audience}, {"卖点", in.SellingPoints}, {"行动引导", in.CallToAction}, {"风格", in.Style}} {
		if strings.TrimSpace(f.value) != "" {
			lines = append(lines, f.label+"：\n"+f.value)
		}
	}
	lines = append(lines, "画幅："+in.Ratio)
	if CreativeToolImage(in.Profile) {
		if in.Profile == "chibi-maker" {
			lines = append(lines, "绘制Q版人物形象；根据角色设定确定头身比例、轮廓和服装，保留识别点；输出一张完整人物图。")
		} else {
			lines = append(lines, "以实际提供的原图为唯一人物和构图参考，转换为动漫画风；保留人物身份、姿态与主要构图，不声称逐像素保真。")
		}
	} else {
		lines = append(lines, fmt.Sprintf("目标时长：%d秒。请先提供可审阅的制作方案，按剧本、角色、场景、逐镜动作/时长/对白/声音与人工检查点组织；区分用户事实与创意建议。", in.DurationSeconds))
		switch in.Profile {
		case "ugc-video":
			lines = append(lines, "采用自然口播与商品使用展示结构；不得编造亲身体验、销量或功效。口型同步须待实际工具及人工核对。")
		case "ai-ads":
			lines = append(lines, "明确开场钩子、卖点证据、演示镜头与行动引导，不编造商品性能。")
		case "ai-influencer":
			lines = append(lines, "固定虚拟人物的身份、外貌、声线和表达习惯；列出角色一致性检查点，未经实际声音/口型检查不能声称已完成数字人。")
		case "ai-animation", "script-to-animation":
			lines = append(lines, "先固定角色、场景和动作节拍，逐镜标明起态、动作和终态；素材均待生成与人工核对。")
		case "ai-film-maker":
			lines = append(lines, "以电影叙事安排场次、景别、空间关系和剪辑节奏，区分制作计划与实际成片。")
		}
		if in.Script != "" {
			lines = append(lines, "用户原剧本（保留原文，不擅自采用改稿）：\n"+in.Script)
		}
	}
	return strings.Join(lines, "\n\n")
}
