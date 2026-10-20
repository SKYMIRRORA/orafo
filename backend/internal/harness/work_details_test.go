package harness

import (
	"slices"
	"strings"
	"testing"
)

func TestCompileWorkSheet(t *testing.T) {
	t.Parallel()
	cases := []struct {
		text    string
		kind    string
		ask     string
		image   bool
		inspect bool
		locked  []string
		next    string
	}{
		{text: "帮我看看有哪些项目", kind: "discuss", image: false, inspect: false, next: "项目列表"},
		{text: "画一张", kind: "image", ask: "这一张画什么？先说画面，再准备提案。", image: false, inspect: false},
		{text: "为当前卡画一张雨夜门口的机器人", kind: "image", image: true, inspect: false, locked: []string{"用户原话", "张数"}, next: "待审提案"},
		{text: "请为当前卡制作一张黄昏海边图片。", kind: "image", image: true, inspect: false, locked: []string{"用户原话", "张数"}, next: "待审提案"},
		{text: "制作一幅黄昏海边图片", kind: "image", image: true, locked: []string{"用户原话", "张数"}},
		{text: "请为当前卡制作一张图片。", kind: "image", ask: "这一张画什么？先说画面，再准备提案。", image: false},
		{text: "请给当前卡制作一张图片。", kind: "image", ask: "这一张画什么？先说画面，再准备提案。", image: false},
		{text: "请给这张卡制作一张图片。", kind: "image", ask: "这一张画什么？先说画面，再准备提案。", image: false},
		{text: "制作两幅竖屏的猫", kind: "image", ask: "这一轮只能准备 1 张。先说做哪一张。", image: false, locked: []string{"用户原话", "画幅"}},
		{text: "先别制作一张黄昏海边图片", kind: "discuss", image: false},
		{text: "不要制作一幅黄昏海边图片", kind: "discuss", image: false},
		{text: "讨论一下制作一张黄昏海边图片怎么样", kind: "discuss", image: false},
		{text: "讨论一下制作一幅黄昏海边图片怎么样", kind: "discuss", image: false},
		{text: "画两张竖屏的猫", kind: "image", ask: "这一轮只能准备 1 张。先说做哪一张。", image: false, locked: []string{"用户原话", "画幅"}},
		{text: "画一张竖屏的猫，也要横屏", kind: "image", ask: "画幅写了不止一种。这一张用哪一种？", image: false, locked: []string{"用户原话", "张数"}},
		{text: "记住：我喜欢竖屏", kind: "memory", image: false, inspect: false, next: "个人记忆"},
		{text: "检查这个视频的时长", kind: "inspect", image: false, inspect: true, locked: []string{"测量范围"}},
		{text: "检查这个视频，再画一张修复图", kind: "inspect", image: false, inspect: true, next: "出图另说一次"},
		{text: "查看原检查的实际报告，不要新增检查", kind: "report", image: false, inspect: false, next: "不新建检查"},
		{text: "只改第三镜的运镜，其他镜保持", kind: "film", image: false, inspect: false, locked: []string{"镜头"}, next: "第三镜"},
		{text: "只改镜头，别动其他", kind: "film", ask: "要改哪一镜？其他镜先不动。", image: false},
		{text: "做一条短剧", kind: "production", ask: "先定时长：30 秒、60 秒或 90 秒。这一轮不出图。", image: false},
		{text: "做一条 30 秒的短剧，暴雨里机器人送小女孩回家", kind: "production", image: false, inspect: false, locked: []string{"时长"}, next: "不出图"},
		{text: "只改第三镜，画一张雨夜门口的灯", kind: "image", image: true, inspect: false, locked: []string{"用户原话", "张数", "镜头"}},
		{text: "讨论一下画一张猫怎么样", kind: "discuss", image: false, inspect: false},
		{text: "讨论完了，现在画一张猫", kind: "image", image: true, locked: []string{"用户原话"}},
		{text: "特别画一张猫", kind: "image", image: true},
		{text: "第三镜的灯是灭的还是亮的", kind: "discuss", image: false, inspect: false, locked: []string{"镜头"}, next: "不改其他镜，不出图"},
		{text: "先别画，我们聊聊结局", kind: "discuss", image: false},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			t.Parallel()
			sheet := CompileWorkSheet(tc.text)
			if sheet.Kind != tc.kind {
				t.Fatalf("kind %s", sheet.Kind)
			}
			ask := ""
			if len(sheet.Ask) > 0 {
				ask = sheet.Ask[0].Value
			}
			if ask != tc.ask || len(sheet.Ask) > 1 {
				t.Fatalf("ask %#v", sheet.Ask)
			}
			if sheet.AllowsTool("image_propose") != tc.image || sheet.AllowsTool("sandbox_inspect") != tc.inspect {
				t.Fatalf("tools image=%v inspect=%v", sheet.AllowsTool("image_propose"), sheet.AllowsTool("sandbox_inspect"))
			}
			got := []string{}
			for _, item := range sheet.Locked {
				got = append(got, item.Label)
			}
			for _, label := range tc.locked {
				if !slices.Contains(got, label) {
					t.Fatalf("missing %s in %v", label, sheet.Locked)
				}
			}
			if tc.next != "" && !strings.Contains(sheet.Next, tc.next) {
				t.Fatalf("next %s", sheet.Next)
			}
			if tc.kind == "image" && tc.image {
				found := false
				for _, item := range append(sheet.Locked, sheet.Defaults...) {
					if item.Label == "画幅" || item.Label == "张数" {
						found = true
					}
				}
				if !strings.Contains(sheet.Prompt(), tc.text) || !found && tc.text == "为当前卡画一张雨夜门口的机器人" {
					t.Fatal("prompt dropped the sentence or the count")
				}
			}
		})
	}
	bare := CompileWorkSheet("为当前卡画一张雨夜门口的机器人")
	if len(bare.Defaults) != 1 || bare.Defaults[0].Label != "画幅" || bare.Defaults[0].Source != "default" {
		t.Fatal("missing ratio default", bare.Defaults)
	}
	portrait := CompileWorkSheet("画两张竖屏的猫")
	if portrait.Locked[1].Value != "竖屏" {
		t.Fatal("portrait was not kept while asking which one", portrait.Locked)
	}
	duration := CompileWorkSheet("做一条 30 秒的短剧，暴雨里机器人送小女孩回家")
	if duration.Locked[0].Value != "30 秒" {
		t.Fatal(duration.Locked)
	}
}

func TestPersonalSchemasFollowWorkSheet(t *testing.T) {
	t.Parallel()
	scope := Scope{AllowedTools: []string{"project_list", "image_propose", "sandbox_inspect", "sandbox_report_read"}}
	names := func(goal string) []string {
		out := []string{}
		for _, item := range personalSchemas(scope, goal) {
			out = append(out, item.(map[string]any)["function"].(map[string]any)["name"].(string))
		}
		return out
	}
	discuss := names("帮我看看有哪些项目")
	if !slices.Contains(discuss, "project_list") || slices.Contains(discuss, "image_propose") || slices.Contains(discuss, "sandbox_inspect") {
		t.Fatal(discuss)
	}
	image := names("为当前卡画一张雨夜门口的机器人")
	if !slices.Contains(image, "image_propose") || slices.Contains(image, "sandbox_inspect") {
		t.Fatal(image)
	}
	inspect := names("检查这个视频的时长")
	if slices.Contains(inspect, "image_propose") || !slices.Contains(inspect, "sandbox_inspect") {
		t.Fatal(inspect)
	}
}
