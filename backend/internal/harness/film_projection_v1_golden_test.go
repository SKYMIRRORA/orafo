package harness

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"orafo/internal/domain"
	"testing"
)

// Golden inputs and hashes were captured from the four original successful
// durable real-provider attempts before image projection V2 existed.
func TestFilmProjectionV1OriginalAttemptGoldenHashes(t *testing.T) {
	cases := []struct{ name, policy, source, sha string }{
		{"送货机器人", "image.character", "{\"design\":{\"clothing\":\"无衣着，机身即为外形\",\"distinctiveFeatures\":[\"圆形头顶天线\",\"胸前圆灯\",\"方形背负货箱\"],\"face\":\"两圆眼，无眉无嘴，眼为黑圆点\",\"identity\":\"老街送货员\",\"kind\":\"character\",\"palette\":\"机身青灰，货箱米黄，圆灯暖黄\",\"schemaVersion\":1,\"silhouette\":\"圆头方身短腿，背负方形货箱\",\"visualStyle\":\"二维手绘漫剧，水墨淡彩底，柔边黑墨轮廓，纸面颗粒，雨丝白线\"},\"entityId\":\"golden-entity\",\"entityType\":\"character\",\"schemaVersion\":1,\"subjects\":[],\"title\":\"送货机器人\"}", "a39f300f525a397fe099960403ffa1e82a7883ca7605641ddbb6fd8bb4b5904c"},
		{"停电老街", "image.location", "{\"design\":{\"fixtures\":[{\"allowedStates\":[\"未亮\",\"点亮\"],\"description\":\"木柱挑檐街灯，纸罩圆灯\",\"id\":\"fixture_1\",\"initialState\":\"未亮\",\"movable\":false,\"placement\":\"街心右侧木柱顶端\"}],\"kind\":\"scene\",\"landmarks\":[\"青石板路\",\"右侧木楼\",\"左侧砖墙\",\"远处牌坊\"],\"layout\":\"横长街面，左低右高延伸至牌坊\",\"lighting\":\"雨夜阴天，街面冷灰散光，无人造光源\",\"schemaVersion\":1,\"visualStyle\":\"二维手绘漫剧，水墨淡彩底，柔边黑墨轮廓，纸面颗粒，雨丝白线\"},\"entityId\":\"golden-entity\",\"entityType\":\"location\",\"schemaVersion\":1,\"subjects\":[],\"title\":\"停电老街\"}", "1cef8c5294042e067e82fcdc7b88ca033dc4e498189a749809c25289e9ef9bac"},
		{"家门廊", "image.location", "{\"design\":{\"fixtures\":[{\"allowedStates\":[\"未亮\",\"点亮\"],\"description\":\"铁臂玻璃罩壁灯、铜底座；木门内右侧门框腰高有米白小方按键开关，按下控制此灯\",\"id\":\"fixture_2\",\"initialState\":\"未亮\",\"movable\":false,\"placement\":\"门廊檐口正中，铁臂贴墙\"}],\"kind\":\"scene\",\"landmarks\":[\"向屋内敞开的木门\",\"两级石阶\",\"门右陶盆\"],\"layout\":\"木门居中并向屋内敞开，门前两级石阶，右侧陶盆，檐口正中壁灯；灯开关在门内右侧门框腰高处\",\"lighting\":\"雨夜阴天，廊下冷灰散光，无人造光源\",\"schemaVersion\":1,\"visualStyle\":\"二维手绘漫剧，水墨淡彩底，柔边黑墨轮廓，纸面颗粒，雨丝白线\"},\"entityId\":\"golden-entity\",\"entityType\":\"location\",\"schemaVersion\":1,\"subjects\":[],\"title\":\"家门廊\"}", "4076991000acc715b6c8d2f5f322eccba2eea86128326e9cd62c8417b7cfc7e6"},
		{"迷路女孩", "image.character", "{\"design\":{\"clothing\":\"赭红连衣裙，明黄雨靴\",\"distinctiveFeatures\":[\"双短辫\",\"明黄雨靴\"],\"face\":\"圆脸大眼，弯眉小嘴，脸颊淡红\",\"identity\":\"放学迷路的邻家女孩\",\"kind\":\"character\",\"palette\":\"短发乌黑，衣裙赭红，雨靴明黄\",\"schemaVersion\":1,\"silhouette\":\"小个圆脸，扎双短辫\",\"visualStyle\":\"二维手绘漫剧，水墨淡彩底，柔边黑墨轮廓，纸面颗粒，雨丝白线\"},\"entityId\":\"golden-entity\",\"entityType\":\"character\",\"schemaVersion\":1,\"subjects\":[],\"title\":\"迷路女孩\"}", "78ae681333751093f335f2cc035ec9375712eae92b0cb57ad97a4de6e399d889"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var source domain.Row
			if err := json.Unmarshal([]byte(tc.source), &source); err != nil {
				t.Fatal(err)
			}
			prompt := canonicalFilmPrompt(source, tc.policy)
			sum := sha256.Sum256([]byte(prompt))
			if hex.EncodeToString(sum[:]) != tc.sha {
				t.Fatal("original V1 prompt bytes were rewritten")
			}
		})
	}
}
