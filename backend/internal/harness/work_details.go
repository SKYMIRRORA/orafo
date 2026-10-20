package harness

import (
	"encoding/json"
	"regexp"
	"strings"
)

// WorkSheet is compiled from the current user sentence only.
// It is not permission: scope still decides which tools exist.
// Keep web/lib/orafo/work-details.ts on the same examples.
type WorkDetail struct {
	Label  string `json:"label"`
	Value  string `json:"value"`
	Source string `json:"source"`
}

type WorkSheet struct {
	Kind     string       `json:"kind"`
	Outcome  string       `json:"outcome"`
	Locked   []WorkDetail `json:"locked"`
	Ask      []WorkDetail `json:"ask"`
	Defaults []WorkDetail `json:"defaults"`
	Next     string       `json:"next"`
	Checks   []string     `json:"checks"`
}

var (
	imageRequestRe = regexp.MustCompile(`出图|(?:画|生成|制作|做|出)(?:一|两|二|三|四|五|六|七|八|九|[0-9]+)?(?:张|幅)(?:图片|画面|图)?`)
	imageNegatedRe = regexp.MustCompile(`(?:不要|先不要|先别|不用|不必|不需要|禁止)[^。；！？!?]{0,12}(?:出图|画|生成图|做图|制作)|(?:^|[，。！？\s])别(?:再)?(?:出图|画|制作)`)
	imageDiscussRe = regexp.MustCompile(`(?:讨论|聊聊|分析一下|如果|假如)[^。；！？!?，,]{0,16}(?:画一张|画一幅|出图|生成一张|制作一张|制作一幅)`)
	imageFillerRe  = regexp.MustCompile(`麻烦你|帮我|请|一下|为当前卡|给当前卡|给这张卡|这张卡|当前卡|这张图|为当前|给当前|给这张|吧|呢`)
	imageNoiseRe   = regexp.MustCompile(`[[:punct:]，。！？、；：""''「」『』（）()\[\]【】\s]+`)
	manyImagesRe   = regexp.MustCompile(`(?:[2-9]|[1-9][0-9]+|两|二|三|四|五|六|七|八|九|多|几)(?:张|幅)`)
	oneImageRe     = regexp.MustCompile(`1张|一张|一幅`)
	shotRe         = regexp.MustCompile(`第(?:[0-9]{1,2}|[一二三四五六七八九十两]{1,3})(?:个镜头|个分镜|镜)`)
	onlyShotRe     = regexp.MustCompile(`只改|只动|其余不动|其余保持|其他镜不动|别的镜不动|别动其他|不要动其他|其他镜头保持|其他镜保持`)
	durationRe     = regexp.MustCompile(`\d+\s*(?:秒钟|分钟|秒)|(?:三十|六十|九十|十)\s*(?:秒钟|分钟|秒)`)
	deliverRe      = regexp.MustCompile(`导出成片|做成片|出片|(?:做|生成|出)一条[^。！？!?]{0,16}(?:短剧|漫剧)|(?:生成|制作)(?:一部)?(?:短剧|漫剧)`)
)

func newWorkSheet() WorkSheet {
	return WorkSheet{Locked: []WorkDetail{}, Ask: []WorkDetail{}, Defaults: []WorkDetail{}, Checks: []string{}}
}

func CompileWorkSheet(text string) WorkSheet {
	text = strings.TrimSpace(text)
	sheet := newWorkSheet()
	if text == "" {
		sheet.Kind = "discuss"
		sheet.Outcome = "还没有写下要做的事"
		sheet.Next = "先写这一轮要完成的结果。"
		sheet.Checks = []string{"没有请求，不调用工具。"}
		return sheet
	}
	switch {
	case personalMemoryMutationIntent(text):
		fillMemory(&sheet)
	case sandboxInspectIntent(text):
		fillInspect(&sheet, text)
	case reportRequested(text):
		fillReport(&sheet)
	case imageRequested(text):
		fillImage(&sheet, text)
	case onlyShotRe.MatchString(text):
		fillFilm(&sheet, text)
	case deliverRe.MatchString(text):
		fillProduction(&sheet, text)
	default:
		fillDiscuss(&sheet, text)
	}
	return sheet
}

func (s WorkSheet) AllowsTool(name string) bool {
	switch name {
	case "image_propose":
		return s.Kind == "image" && len(s.Ask) == 0
	case "sandbox_inspect":
		return s.Kind == "inspect"
	default:
		return true
	}
}

func (s WorkSheet) Prompt() string {
	raw, _ := json.Marshal(s)
	return "工作细节单（由这一句用户原文编译，不是你的判断，也不是授权）。已锁定项按原值保留。待问项没有答案，不能补写，也不能为它调用图片提案或新检查。默认项可以沿用，但要说明是默认。核对项只对照真实回执：排队、受理和你的措辞都不是完成。\n" + string(raw)
}

func imageRequested(text string) bool {
	if imageNegatedRe.MatchString(text) || imageDiscussRe.MatchString(text) {
		return false
	}
	return imageRequestRe.MatchString(text)
}

func reportRequested(text string) bool {
	if sandboxInspectIntent(text) {
		return false
	}
	return strings.Contains(text, "报告") || strings.Contains(text, "原检查")
}

func imageSubjectMissing(text string) bool {
	cleaned := imageRequestRe.ReplaceAllString(text, "")
	cleaned = imageFillerRe.ReplaceAllString(cleaned, "")
	cleaned = imageNoiseRe.ReplaceAllString(cleaned, "")
	return len([]rune(cleaned)) == 0
}

func shotLabel(text string) (string, bool) {
	label := shotRe.FindString(text)
	return label, label != ""
}

func ratioValues(text string) []string {
	found := []string{}
	if strings.Contains(text, "竖屏") || strings.Contains(text, "9:16") || strings.Contains(text, "9比16") {
		found = append(found, "竖屏")
	}
	if strings.Contains(text, "横屏") || strings.Contains(text, "16:9") || strings.Contains(text, "16比9") {
		found = append(found, "横屏")
	}
	if strings.Contains(text, "方图") || strings.Contains(text, "1:1") || strings.Contains(text, "1比1") {
		found = append(found, "方形")
	}
	return found
}

func styleValue(text string) string {
	found := []string{}
	for _, item := range []string{"手绘", "水彩", "写实", "扁平", "像素", "水墨"} {
		if strings.Contains(text, item) {
			found = append(found, item)
		}
	}
	return strings.Join(found, "、")
}

func clipText(text string, n int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= n {
		return string(runes)
	}
	return string(runes[:n]) + "…"
}

func fillMemory(sheet *WorkSheet) {
	sheet.Kind = "memory"
	sheet.Outcome = "让这句偏好留到个人记忆里，由你确认"
	sheet.Next = "说明可以在个人记忆面板审阅。这一轮不制作，也不新建检查。"
	sheet.Checks = []string{"不声称已经记住、已经忘记或已经改了偏好。", "不准备图片提案，不新建素材检查。"}
}

func fillInspect(sheet *WorkSheet, text string) {
	sheet.Kind = "inspect"
	sheet.Outcome = "核对当前项目里真实素材的技术测量"
	sheet.Locked = []WorkDetail{{Label: "测量范围", Value: "文件身份、摘要、类型、字节、时长、宽高、音视频流数量、接触表布局", Source: "policy"}}
	sheet.Next = "先读取当前项目的素材，只用真实编号发起检查。没有编号就说明还没定位到文件。"
	if imageRequested(text) {
		sheet.Next += "出图另说一次，这一轮不准备提案。"
	}
	sheet.Checks = []string{"排队或受理不是检查完成。", "只有 ready 的报告能引用测量值。", "不补码率、编码、帧率、响度、转录、剧情或配音分配。", "不发明素材编号。"}
}

func fillReport(sheet *WorkSheet) {
	sheet.Kind = "report"
	sheet.Outcome = "读已经完成的检查报告"
	sheet.Next = "读取原检查报告。没有原编号时先查当前项目的运行记录。不新建检查。"
	sheet.Checks = []string{"只引用 ready 报告里的测量。", "不新建检查，也不把未测量项目说成已核对。"}
}

func fillImage(sheet *WorkSheet, text string) {
	sheet.Kind = "image"
	sheet.Outcome = "为当前指定对象准备一张待审图片"
	sheet.Locked = []WorkDetail{{Label: "用户原话", Value: clipText(text, 180), Source: "user_turn"}}
	ratios := ratioValues(text)
	switch {
	case manyImagesRe.MatchString(text):
		sheet.Ask = []WorkDetail{{Label: "张数", Value: "这一轮只能准备 1 张。先说做哪一张。", Source: "missing"}}
	case len(ratios) > 1:
		sheet.Ask = []WorkDetail{{Label: "画幅", Value: "画幅写了不止一种。这一张用哪一种？", Source: "missing"}}
	case imageSubjectMissing(text):
		sheet.Ask = []WorkDetail{{Label: "画面", Value: "这一张画什么？先说画面，再准备提案。", Source: "missing"}}
	case onlyShotRe.MatchString(text) && !shotRe.MatchString(text):
		sheet.Ask = []WorkDetail{{Label: "镜头", Value: "要改哪一镜？其他镜先不动。", Source: "missing"}}
	}
	if !manyImagesRe.MatchString(text) {
		source := "default"
		value := "未写张数，本轮按 1 张"
		if oneImageRe.MatchString(text) {
			source = "user_turn"
			value = "1 张"
		}
		if source == "user_turn" {
			sheet.Locked = append(sheet.Locked, WorkDetail{Label: "张数", Value: value, Source: source})
		} else if len(sheet.Ask) == 0 {
			sheet.Defaults = append(sheet.Defaults, WorkDetail{Label: "张数", Value: value, Source: source})
		}
	}
	if len(ratios) == 1 {
		sheet.Locked = append(sheet.Locked, WorkDetail{Label: "画幅", Value: ratios[0], Source: "user_turn"})
	} else if len(ratios) == 0 && len(sheet.Ask) == 0 {
		sheet.Defaults = append(sheet.Defaults, WorkDetail{Label: "画幅", Value: "未写明，沿用提案给出的尺寸", Source: "default"})
	}
	if style := styleValue(text); style != "" && !imageSubjectMissing(text) {
		sheet.Locked = append(sheet.Locked, WorkDetail{Label: "风格", Value: style, Source: "user_turn"})
	}
	if label, ok := shotLabel(text); ok {
		sheet.Locked = append(sheet.Locked, WorkDetail{Label: "镜头", Value: "只处理" + label, Source: "user_turn"})
	}
	sheet.Checks = []string{"提案还没有开始生成，确认前不会制作。", "提示词保留用户原话里的画面要求。", "这一轮只有 1 张。", "不宣称已经采用。"}
	if len(sheet.Ask) > 0 {
		sheet.Next = "先问这一句。得到回答前不准备提案。"
		return
	}
	sheet.Next = "当前范围有指定对象时，准备一张待审提案。没有打开项目或没有指定对象时，先说明缺哪一个，不编造目标。"
}

func fillFilm(sheet *WorkSheet, text string) {
	sheet.Kind = "film"
	sheet.Outcome = "只处理用户点名的镜头"
	sheet.Checks = []string{"只动点名的那一镜。", "不把其他镜说成已经改完。", "这一轮不出图。"}
	if label, ok := shotLabel(text); ok {
		sheet.Locked = []WorkDetail{{Label: "镜头", Value: "只处理" + label, Source: "user_turn"}}
		sheet.Next = "先读当前项目里" + label + "的现有文字，说明这一步改的是描述，还是还要新的候选。不直接出图。"
		return
	}
	sheet.Ask = []WorkDetail{{Label: "镜头", Value: "要改哪一镜？其他镜先不动。", Source: "missing"}}
	sheet.Next = "先问这一句。得到镜号前不改文，也不出图。"
}

func fillProduction(sheet *WorkSheet, text string) {
	sheet.Kind = "production"
	sheet.Outcome = "把短剧收成能拍的规格"
	sheet.Checks = []string{"时长按这一轮写明的值。", "这一轮不出图，也不导出成片。"}
	if label := durationRe.FindString(text); label != "" {
		sheet.Locked = append(sheet.Locked, WorkDetail{Label: "时长", Value: strings.TrimSpace(label), Source: "user_turn"})
		sheet.Next = "按这个时长整理人物、场景和镜数。这一轮不出图、不出成片。"
	} else {
		sheet.Ask = []WorkDetail{{Label: "时长", Value: "先定时长：30 秒、60 秒或 90 秒。这一轮不出图。", Source: "missing"}}
		sheet.Next = "先问时长。没有时长不开始制作。"
	}
	if label, ok := shotLabel(text); ok {
		sheet.Locked = append(sheet.Locked, WorkDetail{Label: "镜头", Value: label, Source: "user_turn"})
	}
}

func fillDiscuss(sheet *WorkSheet, text string) {
	sheet.Kind = "discuss"
	sheet.Outcome = "把这件事说清楚，并指出下一步"
	sheet.Next = "需要事实时读取项目列表或当前项目。讨论本身不制作，也不新建检查。"
	sheet.Checks = []string{"项目、卡片、素材和运行状态只引用工具回执。", "不宣称已经生成、已经采用或已经检查完成。"}
	if label, ok := shotLabel(text); ok {
		sheet.Locked = []WorkDetail{{Label: "镜头", Value: label, Source: "user_turn"}}
		sheet.Next = "先读当前项目里" + label + "的现有内容。不改其他镜，不出图。"
	}
}
