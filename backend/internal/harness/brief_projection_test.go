package harness

import (
	"strings"
	"testing"

	"orafo/internal/domain"
)

func projectedBriefFixture() Run {
	spec := domain.ReferenceSpec{Role: "firstFrame", VersionPolicy: "fixed", Status: "confirmed", Polarity: "include", Range: domain.ReferenceRange{Kind: "whole"}}
	sections := []domain.BriefTextSection{{Kind: "brief", Text: "项目目标：送女孩回家"}, {Kind: "reference", BindingID: "fixed-frame", Text: "旧首帧正文：快速向右冲刺\n不能再慢下来", ReferenceSummary: "固定首帧：fixed-frame；来源=shot@2"}, {Kind: "fact", Text: "已确认：女孩左手持灯"}, {Kind: "constraint", Text: "hard约束：时长=5秒"}}
	text := []string{}
	for _, section := range sections {
		text = append(text, section.Text)
	}
	return Run{Goal: "镜头走慢些，机器人回头等女孩", Modality: "video", ReferenceModel: "MiniMax-H3", ReferenceInputs: []FrozenReferenceInput{{BindingID: "fixed-frame", BindingRevision: 1, Role: "firstFrame", MIME: "image/png", Width: 512, Height: 512, Size: 64}}, Brief: &domain.BriefInputSnapshot{Text: strings.Join(text, "\n"), TextSections: sections, References: []domain.Row{{"bindingId": "fixed-frame", "revision": int64(1), "spec": spec}}, Ready: true}}
}

func TestFirstFrameContextUsesSourceBoundariesAndKeepsCurrentAction(t *testing.T) {
	for _, modality := range []string{"image", "text", "speech", "video"} {
		t.Run(modality, func(t *testing.T) {
			run := projectedBriefFixture()
			run.Modality = modality
			if modality != "video" {
				run.ReferenceInputs = nil
			}
			text, err := briefTextForRun(run)
			if err != nil || strings.Contains(text, "快速向右冲刺") || strings.Contains(text, "不能再慢下来") || !strings.Contains(text, "女孩左手持灯") || !strings.Contains(text, "时长=5秒") {
				t.Fatal("old motion leaked or professional facts disappeared", text, err)
			}
			if strings.Contains(text, "固定首帧：") != (modality == "video") {
				t.Fatal("modality did not match fixed-frame metadata", text)
			}
			prompt := PromptDefinition{Sections: []Section{{ID: "project-brief-frozen", Role: "user", Content: text, Required: true}}}
			render, err := Compile(prompt, run.Goal, nil, 24000)
			if err != nil || !strings.Contains(string(marshal(render.Messages)), "镜头走慢些，机器人回头等女孩") || strings.Contains(string(marshal(render.Messages)), "快速向右冲刺") {
				t.Fatal("current third-shot action was overridden", render, err)
			}
			if !strings.Contains(run.Brief.Text, "不能再慢下来") {
				t.Fatal("projection rewrote frozen source evidence")
			}
		})
	}
}

func TestFirstFrameProjectionRejectsUnrecoverableOrCorruptBoundaries(t *testing.T) {
	for _, modality := range []string{"image", "text", "video"} {
		run := projectedBriefFixture()
		run.Modality = modality
		if modality != "video" {
			run.ReferenceInputs = nil
		}
		run.Brief.TextSections = nil
		if _, err := briefTextForRun(run); err == nil {
			t.Fatal("legacy text was heuristically stripped", modality)
		}
	}
	run := projectedBriefFixture()
	run.Brief.TextSections[1].Text = "a different source"
	if _, err := briefTextForRun(run); err == nil {
		t.Fatal("corrupt section text was used")
	}
	run = projectedBriefFixture()
	run.Brief.TextSections[1].BindingID = "unrelated"
	if _, err := briefTextForRun(run); err == nil {
		t.Fatal("missing source boundary silently fell through")
	}
	run = projectedBriefFixture()
	run.Brief.TextSections[1].ReferenceSummary = ""
	if _, err := briefTextForRun(run); err == nil {
		t.Fatal("video frame lost its source metadata")
	}
}
