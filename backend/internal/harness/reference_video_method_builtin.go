package harness

import (
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"strings"
)

// The installed method selects the closed local adapter; optional ASR and
// authored Shot adoption still require their own explicit original commands.
func ReferenceVideoMethodDefinitionV1() Skill {
	return Skill{ID: "orafo.reference-video", Version: "1.0.0", Title: "参考视频拆解", Status: "published", Verification: "adapter_implemented_live_unverified", Description: "固定原视频与范围，核对真实关键帧和候选分段，明确填写观察与自己的镜头稿，确认后采用为可编辑镜头。", Instructions: "先核对授权来源、范围、分析目标与本地预算。算法只依据实际帧差给出候选，不声称理解画面。人工调整边界重新取得真实帧；逐段区分观察、推断与未确定。声音转录需要另行明确核对原音轨范围与一次外部请求，未确定不能自动成为事实。自己填写镜头描述与作者时长，核对完整预览后显式采用；原片和既有剪辑不改。结果未知只查询原操作。", RequiredInputs: []string{}, Inputs: []Variable{}, Tools: []string{}, Steps: []MethodStep{}, Capabilities: []string{}, Outputs: []string{"local-frame-evidence", "human-observations", "author-shot-drafts", "editable-shot-commands"}, WhenNotToUse: []string{"要求模型自动确认画面内容", "无法读取授权原片或超过本地资源预算", "要求生成镜头自动替换原片或既有剪辑"}, Checks: []string{"fixed_source_bytes", "actual_pts_frames", "explicit_human_observations", "complete_command_receipt"}, DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "reference-video", ReferenceVideo: &domain.ReferenceVideoExecutionV1{SchemaVersion: 1, Kind: "reference-video", Adapter: "reference-video-local-v1", MaxRangeSeconds: 120, MaxWallSeconds: 90, MaxSegments: 32, SoundMapping: "single-audio-zero-origin-v1"}}}
}
func validateReferenceVideoDomainMethod(s Skill, _ []gateway.Capability) MethodValidation {
	v := MethodValidation{Valid: true, Checks: []ValidationCheck{}, MissingCapabilities: []string{}, Verification: "deterministic_domain_contract_only"}
	check := func(name string, ok bool, message string) {
		v.Checks = append(v.Checks, ValidationCheck{name, ok, message})
		v.Valid = v.Valid && ok
	}
	check("reference-video-profile", s.Execution == nil && s.DomainExecution != nil && s.DomainExecution.Kind == "reference-video" && s.DomainExecution.Validate() == nil, "需固定已实现的参考视频本地执行合同")
	check("identity", s.ID != "" && s.Title != "" && semver.MatchString(s.Version), "需要固定方法身份")
	check("instructions", strings.TrimSpace(s.Instructions) != "" && s.Description != "" && len(s.WhenNotToUse) > 0, "需说明实际用途与限制")
	check("closed-local-actions", len(s.RequiredInputs) == 0 && len(s.Inputs) == 0 && len(s.Tools) == 0 && len(s.Steps) == 0 && len(s.Capabilities) == 0, "来源、观察、声音和采用必须使用逐次明确的领域合同，不能隐式调用模型")
	check("actual-outputs", reflect.DeepEqual(s.Outputs, []string{"local-frame-evidence", "human-observations", "author-shot-drafts", "editable-shot-commands"}), "只承诺真实证据、作者记录与可编辑镜头")
	return v
}
