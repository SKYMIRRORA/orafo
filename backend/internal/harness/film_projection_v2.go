package harness

import (
	"encoding/json"
	"fmt"
	"strings"

	"orafo/internal/domain"
)

// The audit Source retains the complete schema. This model-facing projection
// describes one image only: allowed state vocabularies and later actions never
// become image instructions. It deliberately does not parse Chinese names.
func filmImagePromptV2(material domain.Row, policy string, referenceOrder ...[]string) string {
	var text strings.Builder
	line := func(format string, values ...any) { fmt.Fprintf(&text, format+"\n", values...) }
	style := domain.String(material, "visualStyle")
	if style == "" {
		style = domain.String(domain.DecodeRow(material["design"]), "visualStyle")
	}
	line("图像投影v2。统一画风：%s。只画本张当前状态，不画未来动作或其它状态。", style)
	line("直接数字绘画，不画设定纸、分栏、多视图、任何文字、字母、字幕、名称标签、签名或水印。")
	character := func(title string, design domain.Row) {
		line("角色【%s】：身份%s；轮廓%s；头部面容%s；配色%s；固定穿戴/机体%s；辨识特征%s。", title, domain.String(design, "identity"), domain.String(design, "silhouette"), domain.String(design, "face"), domain.String(design, "palette"), domain.String(design, "clothing"), filmProjectionStrings(design["distinctiveFeatures"]))
	}
	scene := func(title string, design domain.Row, state domain.Row) {
		line("场景【%s】：空间布局%s；固定地标%s；基础环境光%s。", title, domain.String(design, "layout"), filmProjectionStrings(design["landmarks"]), domain.String(design, "lighting"))
		states := map[string]string{}
		for _, value := range filmRows(state["fixtures"]) {
			states[domain.String(value, "fixtureId")] = domain.String(value, "state")
		}
		for _, fixture := range filmRows(design["fixtures"]) {
			current := domain.String(fixture, "initialState")
			if value, exists := states[domain.String(fixture, "id")]; exists {
				current = value
			}
			line("陈设【%s】：%s；准确位置%s；本图唯一当前状态【%s】。", domain.String(fixture, "id"), domain.String(fixture, "description"), domain.String(fixture, "placement"), current)
			if filmNonemittingState(current) {
				line("此陈设保持暗且不发光，没有亮点、光晕或暖色投光。")
			}
		}
		for _, edge := range filmSceneControlEdges(design) {
			line("控制关系：控制器【%s】（%s）准确位于%s，直接控制物件【%s】（%s），被控物件准确位于%s。两件陈设独立可辨，不合并、不交换位置。控制关系不表示本图正在操作；两者只呈现上述本图当前状态。", domain.String(edge.controller, "id"), domain.String(edge.controller, "description"), domain.String(edge.controller, "placement"), domain.String(edge.controlled, "id"), domain.String(edge.controlled, "description"), domain.String(edge.controlled, "placement"))
		}
		line("门窗开合、开关位置与灯具安装位置严格按上述布局。清楚显示设计要求可见的开关，不用遮挡或换位简化。不把灯移到别处。每件陈设只呈现本图唯一当前状态，灯具是否发光严格服从该状态；不得添加未定义光源、亮窗或亮招牌。")
	}
	if policy == "image.character" {
		line("独立角色参考：只画一名角色，完整全身、自然站姿、居中、均匀纯浅灰背景。使用正面或前3/4视角，定义的脸清晰可见，禁止背面视角。脸在头部正面，头、脸、胸部空间分明；胸部部件不变成眼口。严格遵守面容中的禁止项。不加场景、其他人物或剧情道具。")
		character(domain.String(material, "title"), domain.DecodeRow(material["design"]))
	} else if policy == "image.location" {
		line("无人场景参考：画面完全无人，无人物、机器人、路人、远景剪影、动物或剧情动作。保留建筑和所有固定陈设原位，不镜像。")
		scene(domain.String(material, "title"), domain.DecodeRow(material["design"]), nil)
	} else {
		line("本镜首帧：只画动作发生前这一瞬间，人物姿态和灯具状态只用下列首帧。不可预演动作或结束结果。角色身份与参考图一致，参考图光照不得覆盖当前状态。")
		subjects := filmRows(material["subjects"])
		titles := map[string]string{}
		for _, subject := range subjects {
			titles[domain.String(subject, "entityId")] = domain.String(subject, "title")
		}
		for _, prop := range filmRows(material["propReferences"]) {
			titles[domain.String(prop, "entityId")] = domain.String(prop, "title")
			line("本镜道具【%s】：%s；外观严格按对应参考图，保持既有角色身份、场景布局与灯具状态。", domain.String(prop, "title"), domain.String(prop, "content"))
		}
		if len(referenceOrder) > 0 {
			for index, id := range referenceOrder[0] {
				line("参考图%d对应【%s】。", index+1, titles[id])
			}
		}
		state := domain.DecodeRow(material["startState"])
		for _, subject := range subjects {
			design := domain.DecodeRow(subject["design"])
			if domain.String(subject, "entityType") == "character" {
				character(domain.String(subject, "title"), design)
			} else {
				scene(domain.String(subject, "title"), design, state)
			}
		}
		for _, actor := range filmRows(state["actors"]) {
			line("首帧演员【%s】：站位%s；姿态与手部%s；朝向%s；手持陈设%s。", titles[domain.String(actor, "actorId")], domain.String(actor, "position"), domain.String(actor, "pose"), domain.String(actor, "facing"), filmProjectionStrings(actor["heldFixtureIds"]))
		}
		line("镜头构图%s；画面轴线%s；此图不执行运镜。", domain.String(domain.DecodeRow(material["camera"]), "framing"), domain.String(material, "screenDirection"))
	}
	return strings.TrimSpace(text.String())
}

type filmControlEdge struct{ controller, controlled domain.Row }

// controlsFixtureId is active: switch.controlsFixtureId=lamp. Keep declaration
// order stable, and never infer topology from a Chinese label or description.
func filmSceneControlEdges(design domain.Row) []filmControlEdge {
	fixtures := filmRows(design["fixtures"])
	byID := map[string]domain.Row{}
	for _, fixture := range fixtures {
		byID[domain.String(fixture, "id")] = fixture
	}
	edges := []filmControlEdge{}
	for _, fixture := range fixtures {
		if target := byID[domain.String(fixture, "controlsFixtureId")]; target != nil {
			edges = append(edges, filmControlEdge{fixture, target})
		}
	}
	return edges
}

// Existing V2 videos without a topology retain their exact original prompt.
// Full source keeps the relationship; only its model-facing representation is
// expanded here. V1 never enters this compiler.
func filmVideoControlPromptV2(material domain.Row, referenceOrder ...[]string) string {
	topologies := []struct {
		title string
		edges []filmControlEdge
	}{}
	titles := map[string]string{}
	for _, subject := range filmRows(material["subjects"]) {
		titles[domain.String(subject, "entityId")] = domain.String(subject, "title")
		if edges := filmSceneControlEdges(domain.DecodeRow(subject["design"])); len(edges) > 0 {
			topologies = append(topologies, struct {
				title string
				edges []filmControlEdge
			}{domain.String(subject, "title"), edges})
		}
	}
	if len(topologies) == 0 {
		return canonicalFilmPromptV1(material, "video.from-to", referenceOrder...)
	}
	var projected domain.Row
	_ = json.Unmarshal(marshal(material), &projected)
	projectedSubjects := filmRows(projected["subjects"])
	for i, subject := range projectedSubjects {
		design := domain.DecodeRow(subject["design"])
		fixtures := filmRows(design["fixtures"])
		for _, fixture := range fixtures {
			delete(fixture, "controlsFixtureId")
		}
		design["fixtures"], subject["design"] = fixtures, design
		projectedSubjects[i] = subject
	}
	projected["subjects"] = projectedSubjects
	var text strings.Builder
	fmt.Fprintln(&text, canonicalFilmPromptV1(projected, "video.from-to", referenceOrder...))
	states := func(key string) map[string]string {
		out := map[string]string{}
		for _, fixture := range filmRows(domain.DecodeRow(material[key])["fixtures"]) {
			out[domain.String(fixture, "fixtureId")] = domain.String(fixture, "state")
		}
		return out
	}
	start, end := states("startState"), states("endState")
	action := domain.DecodeRow(material["action"])
	target := domain.DecodeRow(action["target"])
	for _, scene := range topologies {
		for _, edge := range scene.edges {
			controller, controlled := domain.String(edge.controller, "id"), domain.String(edge.controlled, "id")
			fmt.Fprintf(&text, "场景【%s】控制关系：控制器【%s】（%s）位于%s，直接控制物件【%s】（%s），被控物件位于%s。控制器与被控物件是两件独立陈设，保持安装位置。\n", scene.title, controller, domain.String(edge.controller, "description"), domain.String(edge.controller, "placement"), controlled, domain.String(edge.controlled, "description"), domain.String(edge.controlled, "placement"))
			if start[controlled] == end[controlled] {
				fmt.Fprintf(&text, "被控物件【%s】全镜保持【%s】，不虚构状态变化。\n", controlled, start[controlled])
				continue
			}
			if jumped, _ := material["timeJump"].(bool); jumped {
				fmt.Fprintf(&text, "本镜明确跳时，依原跳时原因呈现被控物件【%s】从【%s】至【%s】；不虚构未定义的操作动作。\n", controlled, start[controlled], end[controlled])
				continue
			}
			if domain.String(target, "kind") == "fixture" && domain.String(target, "id") == controller {
				hand := map[string]string{"left": "左手", "right": "右手", "both": "双手", "none": "不使用手"}[domain.String(action, "hand")]
				phase := map[string]string{"prepare": "准备", "perform": "执行", "complete": "完成", "hold": "保持"}[domain.String(action, "phase")]
				fmt.Fprintf(&text, "状态变化因果：演员【%s】，手部【%s】，动作阶段【%s】，对控制器【%s】执行一次【%s】；动作目标是此控制器，不是被控物件【%s】本体。操作后被控物件才从【%s】变为【%s】，不可提前呈现结束结果。控制器自身从【%s】至【%s】。\n", titles[domain.String(action, "actorId")], hand, phase, controller, domain.String(action, "verb"), controlled, start[controlled], end[controlled], start[controller], end[controller])
			}
		}
	}
	return strings.TrimSpace(text.String())
}

func filmNonemittingState(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "off", "unlit", "dark", "未亮", "熄灭":
		return true
	}
	return false
}

func filmProjectionStrings(value any) string {
	values := []string{}
	switch rows := value.(type) {
	case []string:
		values = rows
	case []any:
		for _, item := range rows {
			if text, ok := item.(string); ok {
				values = append(values, text)
			}
		}
	}
	if len(values) == 0 {
		return "无"
	}
	return strings.Join(values, "、")
}
