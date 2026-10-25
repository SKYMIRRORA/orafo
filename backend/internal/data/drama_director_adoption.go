package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Director planning is text only. These are projections of the original drama
// contracts, shared by evidence validation and the ordinary script compiler.
// Local planning IDs never grant access to canonical entities or media.
type DramaDirectorScene struct {
	Kind        string `json:"kind"`
	SceneID     string `json:"sceneId"`
	ScriptRefID string `json:"scriptRefId"`
	Beats       []struct {
		BeatID           string   `json:"beatId"`
		ActorID          string   `json:"actorId"`
		Objective        string   `json:"objective"`
		Tactic           string   `json:"tactic"`
		Trigger          string   `json:"trigger"`
		ReactionActorIDs []string `json:"reactionActorIds"`
		VisibleEvidence  []string `json:"visibleEvidence"`
	} `json:"beats"`
	Layout struct {
		CoordinateBasis string `json:"coordinateBasis"`
		Entities        []struct {
			EntityID string  `json:"entityId"`
			X        float64 `json:"x"`
			Y        float64 `json:"y"`
			Facing   string  `json:"facing"`
		} `json:"entities"`
		AxisEndpoints []string `json:"axisEndpoints"`
		CameraRegions []string `json:"cameraRegions"`
		LightSources  []string `json:"lightSources"`
	} `json:"layout"`
	Events []struct {
		EventID                string   `json:"eventId"`
		ActorID                string   `json:"actorId"`
		TargetID               string   `json:"targetId"`
		Preconditions          []string `json:"preconditions"`
		Effect                 string   `json:"effect"`
		AfterEventIDs          []string `json:"afterEventIds"`
		VisibilityRequirements []string `json:"visibilityRequirements"`
	} `json:"events"`
	KnowledgeReveals []struct {
		FactID      string   `json:"factId"`
		ObserverIDs []string `json:"observerIds"`
		EventID     string   `json:"eventId"`
	} `json:"knowledgeReveals"`
	OpenDecisions []string `json:"openDecisions"`
}

type DramaDirectorCoverage struct {
	Kind             string `json:"kind"`
	SceneDesignRefID string `json:"sceneDesignRefId"`
	Coverage         []struct {
		BeatID              string   `json:"beatId"`
		PrimaryShotIDs      []string `json:"primaryShotIds"`
		BackupShotIDs       []string `json:"backupShotIds"`
		EvidenceRequirement string   `json:"evidenceRequirement"`
		ReactionActorID     *string  `json:"reactionActorId"`
	} `json:"coverage"`
	ScreenDirectionExceptions []struct {
		ShotID             string `json:"shotId"`
		Reason             string `json:"reason"`
		ComprehensionCheck string `json:"comprehensionCheck"`
	} `json:"screenDirectionExceptions"`
	UncoveredBeatIDs []string `json:"uncoveredBeatIds"`
	OpenDecisions    []string `json:"openDecisions"`
}

type DramaDirectorShot struct {
	ShotID               string   `json:"shotId"`
	BeatIDs              []string `json:"beatIds"`
	Framing              string   `json:"framing"`
	CameraRegion         string   `json:"cameraRegion"`
	CameraPath           string   `json:"cameraPath"`
	EventIDs             []string `json:"eventIds"`
	ActorRequirements    []string `json:"actorRequirements"`
	MustBeVisible        []string `json:"mustBeVisible"`
	PlannedStartStateIDs []string `json:"plannedStartStateIds"`
	PlannedEndStateIDs   []string `json:"plannedEndStateIds"`
	DependencyBasis      string   `json:"dependencyBasis"`
	AudioRoute           string   `json:"audioRoute"`
	CapabilityRefID      string   `json:"capabilityRefId"`
	AudioInputRefIDs     []string `json:"audioInputRefIds"`
	Timing               struct {
		RateNumerator    int64 `json:"rateNumerator"`
		RateDenominator  int64 `json:"rateDenominator"`
		StartFrame       int64 `json:"startFrame"`
		DurationFrames   int64 `json:"durationFrames"`
		HeadHandleFrames int64 `json:"headHandleFrames"`
		TailHandleFrames int64 `json:"tailHandleFrames"`
	} `json:"timing"`
	HardConstraints   []string `json:"hardConstraints"`
	SoftTargets       []string `json:"softTargets"`
	ForbiddenResults  []string `json:"forbiddenResults"`
	ExecutionBlockers []string `json:"executionBlockers"`
}
type DramaDirectorShotPlan struct {
	Kind             string              `json:"kind"`
	SceneDesignRefID string              `json:"sceneDesignRefId"`
	CoverageRefID    string              `json:"coverageRefId"`
	Shots            []DramaDirectorShot `json:"shots"`
	ImpactTargets    []string            `json:"impactTargets"`
	OpenDecisions    []string            `json:"openDecisions"`
}

func directorInvalid(message string) error { return domain.E("drama_director_invalid", message) }
func ValidateDramaDirectorCapabilities(raw json.RawMessage) error {
	var caps struct {
		CapabilityRefID string `json:"capabilityRefId"`
		Features        []struct {
			FeatureID           string `json:"featureId"`
			Supported           bool   `json:"supported"`
			AdapterVerified     bool   `json:"adapterVerified"`
			ProductionValidated bool   `json:"productionValidated"`
		} `json:"features"`
	}
	if json.Unmarshal(raw, &caps) != nil || caps.CapabilityRefID != "director-capabilities" {
		return directorInvalid("导演能力快照身份不符")
	}
	seen := map[string]bool{}
	for _, feature := range caps.Features {
		if seen[feature.FeatureID] {
			return directorInvalid("导演能力快照重复")
		}
		seen[feature.FeatureID] = true
		if feature.FeatureID == "planning.text" {
			if !feature.Supported || !feature.AdapterVerified || feature.ProductionValidated {
				return directorInvalid("导演文字规划能力合同不符")
			}
			continue
		}
		if feature.Supported || feature.AdapterVerified || feature.ProductionValidated {
			return directorInvalid("导演文字规划不得声称具备媒体制作或观察能力")
		}
	}
	for _, id := range []string{"planning.text", "media.production", "media.observation", "audio.observation"} {
		if !seen[id] {
			return directorInvalid("导演能力快照缺少明确的媒体阻塞")
		}
	}
	return nil
}
func directorIDs(ids []string) (map[string]bool, bool) {
	out := map[string]bool{}
	for _, id := range ids {
		if id == "" || out[id] {
			return nil, false
		}
		out[id] = true
	}
	return out, true
}
func directorSubset(ids []string, all map[string]bool) bool {
	seen, ok := directorIDs(ids)
	if !ok {
		return false
	}
	for id := range seen {
		if !all[id] {
			return false
		}
	}
	return true
}

// ValidateDramaDirectorScene checks local planning references, not story truth or
// observed geometry. The harness separately checks the actual script read.
func ValidateDramaDirectorScene(s DramaDirectorScene) error {
	if s.Kind != "scene_design" || s.SceneID == "" || s.ScriptRefID != "script-source" || s.Layout.CoordinateBasis != "planning" || len(s.Beats) == 0 || len(s.Events) == 0 {
		return directorInvalid("场面设计须来自固定剧本，且只可表示规划空间")
	}
	actors := map[string]bool{}
	for _, a := range s.Layout.Entities {
		if a.EntityID == "" || actors[a.EntityID] || math.IsNaN(a.X) || math.IsInf(a.X, 0) || math.IsNaN(a.Y) || math.IsInf(a.Y, 0) {
			return directorInvalid("规划对象重复或坐标无效")
		}
		actors[a.EntityID] = true
	}
	if len(s.Layout.AxisEndpoints) != 2 || s.Layout.AxisEndpoints[0] == s.Layout.AxisEndpoints[1] || !directorSubset(s.Layout.AxisEndpoints, actors) {
		return directorInvalid("轴线须引用两个不同的本场规划对象")
	}
	beats := map[string]bool{}
	for _, b := range s.Beats {
		if b.BeatID == "" || beats[b.BeatID] || !actors[b.ActorID] || !directorSubset(b.ReactionActorIDs, actors) {
			return directorInvalid("表演节拍或反应对象没有对应规划对象")
		}
		beats[b.BeatID] = true
	}
	events := map[string]bool{}
	for _, e := range s.Events {
		if e.EventID == "" || events[e.EventID] || !actors[e.ActorID] || !actors[e.TargetID] {
			return directorInvalid("事件身份重复或行动双方不在本场规划中")
		}
		events[e.EventID] = true
	}
	after := map[string][]string{}
	for _, e := range s.Events {
		if !directorSubset(e.AfterEventIDs, events) {
			return directorInvalid("事件依赖引用不存在或重复")
		}
		after[e.EventID] = e.AfterEventIDs
	}
	visiting, done := map[string]bool{}, map[string]bool{}
	var visit func(string) bool
	visit = func(id string) bool {
		if visiting[id] {
			return false
		}
		if done[id] {
			return true
		}
		visiting[id] = true
		for _, dep := range after[id] {
			if !visit(dep) {
				return false
			}
		}
		delete(visiting, id)
		done[id] = true
		return true
	}
	for id := range events {
		if !visit(id) {
			return directorInvalid("场面事件依赖存在循环")
		}
	}
	facts := map[string]bool{}
	for _, k := range s.KnowledgeReveals {
		if k.FactID == "" || facts[k.FactID] || !events[k.EventID] || !directorSubset(k.ObserverIDs, actors) {
			return directorInvalid("规划揭示须引用本场事件及观察对象")
		}
		facts[k.FactID] = true
	}
	return nil
}

func ValidateDramaDirectorCoverage(s DramaDirectorScene, c DramaDirectorCoverage) error {
	if err := ValidateDramaDirectorScene(s); err != nil {
		return err
	}
	if c.Kind != "coverage_plan" || c.SceneDesignRefID == "" {
		return directorInvalid("覆盖须引用实际场面提案")
	}
	beats, actors := map[string]bool{}, map[string]bool{}
	for _, b := range s.Beats {
		beats[b.BeatID] = true
	}
	for _, a := range s.Layout.Entities {
		actors[a.EntityID] = true
	}
	seen := map[string]bool{}
	for _, v := range c.Coverage {
		if !beats[v.BeatID] || seen[v.BeatID] || len(v.PrimaryShotIDs) == 0 || v.ReactionActorID != nil && !actors[*v.ReactionActorID] {
			return directorInvalid("覆盖节拍重复、缺主镜或反应对象不存在")
		}
		if _, ok := directorIDs(append(append([]string{}, v.PrimaryShotIDs...), v.BackupShotIDs...)); !ok {
			return directorInvalid("同一覆盖的主备镜身份重复")
		}
		seen[v.BeatID] = true
	}
	for _, id := range c.UncoveredBeatIDs {
		if !beats[id] || seen[id] {
			return directorInvalid("未覆盖节拍重复或与已覆盖冲突")
		}
		seen[id] = true
	}
	if len(seen) != len(beats) {
		return directorInvalid("每个场面节拍须列明覆盖或明确未覆盖")
	}
	exceptions := map[string]bool{}
	for _, v := range c.ScreenDirectionExceptions {
		if v.ShotID == "" || exceptions[v.ShotID] {
			return directorInvalid("越轴例外镜头重复")
		}
		exceptions[v.ShotID] = true
	}
	return nil
}

func DramaDirectorShotDuration(s DramaDirectorShot) (float64, error) {
	t := s.Timing
	if t.RateNumerator < 1 || t.RateDenominator < 1 || t.DurationFrames < 1 || t.StartFrame < 0 || t.HeadHandleFrames < 0 || t.TailHandleFrames < 0 {
		return 0, directorInvalid("镜头帧率、时长或把手无效")
	}
	n := new(big.Int).Mul(big.NewInt(t.DurationFrames), big.NewInt(t.RateDenominator))
	r := new(big.Rat).SetFrac(n, big.NewInt(t.RateNumerator))
	if r.Cmp(big.NewRat(3600, 1)) > 0 {
		return 0, directorInvalid("单镜时长超出原镜头合同")
	}
	v, _ := r.Float64()
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, directorInvalid("镜头时长无法精确转换")
	}
	return v, nil
}

func ValidateDramaDirectorPlan(s DramaDirectorScene, c DramaDirectorCoverage, p DramaDirectorShotPlan) error {
	if err := ValidateDramaDirectorCoverage(s, c); err != nil {
		return err
	}
	if p.Kind != "shot_plan" || p.SceneDesignRefID != c.SceneDesignRefID || p.CoverageRefID == "" || len(p.Shots) < 1 || len(p.Shots) > 6 {
		return directorInvalid("本批仅支持同一真实场面、覆盖的一至六镜规划")
	}
	beats, events, regions := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, v := range s.Beats {
		beats[v.BeatID] = true
	}
	for _, v := range s.Events {
		events[v.EventID] = true
	}
	for _, v := range s.Layout.CameraRegions {
		regions[v] = true
	}
	shots := map[string]DramaDirectorShot{}
	for _, v := range p.Shots {
		if _, found := shots[v.ShotID]; found || v.ShotID == "" || !directorSubset(v.BeatIDs, beats) || !directorSubset(v.EventIDs, events) || len(v.BeatIDs) == 0 || len(v.EventIDs) == 0 || !regions[v.CameraRegion] {
			return directorInvalid("镜头身份、节拍、事件或摄影区域不属于本场面")
		}
		if v.DependencyBasis != "planned" || v.CapabilityRefID != "director-capabilities" || len(v.AudioInputRefIDs) > 0 || len(v.PlannedStartStateIDs) > 0 || len(v.PlannedEndStateIDs) > 0 || len(v.ExecutionBlockers) == 0 {
			return directorInvalid("本批只有文字规划，无已观察状态、真实音频或媒体执行能力；须保留执行阻塞")
		}
		if _, err := DramaDirectorShotDuration(v); err != nil {
			return err
		}
		shots[v.ShotID] = v
	}
	for _, v := range c.Coverage {
		for _, id := range append(append([]string{}, v.PrimaryShotIDs...), v.BackupShotIDs...) {
			shot, ok := shots[id]
			if !ok {
				return directorInvalid("覆盖指向不存在的最终镜头")
			}
			found := false
			for _, beat := range shot.BeatIDs {
				if beat == v.BeatID {
					found = true
				}
			}
			if !found {
				return directorInvalid("覆盖镜头没有包含对应节拍")
			}
		}
	}
	for _, v := range c.ScreenDirectionExceptions {
		if _, ok := shots[v.ShotID]; !ok {
			return directorInvalid("越轴例外没有对应最终镜头")
		}
	}
	return nil
}

type DramaDirectorAdoptionRequest struct {
	CommandID                string                  `json:"commandId"`
	Mode                     string                  `json:"mode"`
	Confirmed                bool                    `json:"confirmed"`
	RequirementID            string                  `json:"requirementId"`
	ExpectedEntityRevision   int64                   `json:"expectedEntityRevision"`
	ExpectedDocumentRevision int64                   `json:"expectedDocumentRevision"`
	ExpectedDocumentDigest   string                  `json:"expectedDocumentDigest"`
	EditLeases               []domain.EditLeaseProof `json:"editLeases,omitempty"`
}
type DramaDirectorCompiledShot struct {
	ShotID          string  `json:"shotId"`
	ProposalID      string  `json:"proposalId"`
	Title           string  `json:"title"`
	Description     string  `json:"description"`
	DurationSeconds float64 `json:"durationSeconds"`
}
type DramaDirectorAdoption struct {
	CommandID string        `json:"commandId"`
	Result    domain.Result `json:"result"`
}
type DramaDirectorCandidate struct {
	KnowledgeInvalidated     bool                        `json:"knowledgeInvalidated,omitempty"`
	KnowledgePayloadDeleted  bool                        `json:"knowledgePayloadDeleted,omitempty"`
	MemoryInvalidated        bool                        `json:"memoryInvalidated,omitempty"`
	MemoryPayloadDeleted     bool                        `json:"memoryPayloadDeleted,omitempty"`
	PlanID                   string                      `json:"planId"`
	ArtifactID               string                      `json:"artifactId"`
	TaskID                   string                      `json:"taskId"`
	Generation               int                         `json:"generation"`
	RunID                    string                      `json:"runId"`
	SourceEntityID           string                      `json:"sourceEntityId"`
	SourceDocumentID         string                      `json:"sourceDocumentId"`
	ExpectedEntityRevision   int64                       `json:"expectedEntityRevision"`
	ExpectedDocumentRevision int64                       `json:"expectedDocumentRevision"`
	ExpectedDocumentDigest   string                      `json:"expectedDocumentDigest"`
	RequirementChoices       []domain.ScriptRequirement  `json:"requirementChoices"`
	Payload                  DramaDirectorShotPlan       `json:"payload"`
	Shots                    []DramaDirectorCompiledShot `json:"shots"`
	Adoptable                bool                        `json:"adoptable"`
	Blockers                 []string                    `json:"blockers"`
	Adoption                 *DramaDirectorAdoption      `json:"adoption"`
}

type dramaDirectorPayload struct {
	DocumentID    string                      `json:"documentId"`
	RequirementID string                      `json:"requirementId"`
	ArtifactID    string                      `json:"artifactId"`
	Shots         []DramaDirectorCompiledShot `json:"shots"`
}
type dramaDirectorReservation struct {
	PlanID, ArtifactID, WorkspaceID, ProjectID, BranchID, ActorID, RequestHash string
	Request                                                                    DramaDirectorAdoptionRequest
	Command                                                                    domain.Command
	Result                                                                     *domain.Result
}

func compileDramaDirectorShots(artifact string, s DramaDirectorScene, c DramaDirectorCoverage, p DramaDirectorShotPlan) ([]DramaDirectorCompiledShot, error) {
	if err := ValidateDramaDirectorPlan(s, c, p); err != nil {
		return nil, err
	}
	if len(s.OpenDecisions)+len(c.OpenDecisions)+len(c.UncoveredBeatIDs)+len(p.OpenDecisions)+len(p.ImpactTargets) > 0 {
		return nil, directorInvalid("仍有未决、未覆盖或超出首次补镜的影响目标，不能采用")
	}
	out := []DramaDirectorCompiledShot{}
	for i, v := range p.Shots {
		raw, err := json.MarshalIndent(struct {
			PlanningOnly     bool                  `json:"planningOnly"`
			SourceArtifactID string                `json:"sourceArtifactId"`
			SceneDesignRefID string                `json:"sceneDesignRefId"`
			CoverageRefID    string                `json:"coverageRefId"`
			Scene            DramaDirectorScene    `json:"scene"`
			Coverage         DramaDirectorCoverage `json:"coverage"`
			Shot             DramaDirectorShot     `json:"shot"`
		}{true, artifact, p.SceneDesignRefID, p.CoverageRefID, s, c, v}, "", "  ")
		if err != nil {
			return nil, err
		}
		description := "导演文字规划；尚未生成、观察或采用任何媒体。场面对象为规划代号。\n" + string(raw)
		if utf8.RuneCountInString(description) > 10000 {
			return nil, directorInvalid("完整镜头规划超过原镜头说明上限，须先明确精简候选，未截断信息")
		}
		duration, err := DramaDirectorShotDuration(v)
		if err != nil {
			return nil, err
		}
		out = append(out, DramaDirectorCompiledShot{ShotID: v.ShotID, ProposalID: uuid.NewSHA1(uuid.NameSpaceOID, []byte("drama-director-shot:"+artifact+":"+v.ShotID)).String(), Title: fmt.Sprintf("导演规划 %02d · %s", i+1, v.ShotID), Description: description, DurationSeconds: duration})
	}
	return out, nil
}

func directorProposalTx(ctx context.Context, tx pgx.Tx, a dramaAdoptionArtifact, id, operation string, out any) error {
	var raw json.RawMessage
	var digest string
	if err := tx.QueryRow(ctx, `SELECT payload,payload_digest FROM drama_agent_proposals WHERE id=$1 AND task_id=$2 AND generation=$3 AND input_digest=$4 AND operation_id=$5`, id, a.TaskID, a.Generation, a.Binding.InputDigest, operation).Scan(&raw, &digest); err != nil {
		return err
	}
	if digest != dramaAdoptionDigest(raw) || json.Unmarshal(raw, out) != nil {
		return directorInvalid("原工具提案摘要或内容不符")
	}
	return nil
}

func directorEvidenceTx(ctx context.Context, tx pgx.Tx, a dramaAdoptionArtifact) (DramaDirectorScene, DramaDirectorCoverage, DramaDirectorShotPlan, error) {
	var s DramaDirectorScene
	var c DramaDirectorCoverage
	var p DramaDirectorShotPlan
	if a.Binding.RoleID != "director" || (a.Binding.TaskType != "shot.plan" && a.Binding.TaskType != "shot.revise") || json.Unmarshal(a.Envelope.Payload, &p) != nil {
		return s, c, p, directorInvalid("此入口只接受导演当前镜头规划产物")
	}
	var capability *dramaAdoptionResource
	for i := range a.Binding.Resources {
		r := &a.Binding.Resources[i]
		if r.InputRefID == "director-capabilities" {
			if capability != nil {
				return s, c, p, directorInvalid("能力资料键重复")
			}
			capability = r
		}
	}
	if capability == nil || capability.Kind != "capabilities" || capability.ID != "director-text-planning-v1" || capability.Digest != dramaAdoptionDigest(capability.Data) {
		return s, c, p, directorInvalid("原能力资料缺失或摘要不符")
	}
	if err := ValidateDramaDirectorCapabilities(capability.Data); err != nil {
		return s, c, p, err
	}
	var capabilityRead bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2 AND input_digest=$3 AND operation_id='drama.capabilities.read' AND status='succeeded' AND result=$4::jsonb)`, a.TaskID, a.Generation, a.Binding.InputDigest, capability.Data).Scan(&capabilityRead); err != nil {
		return s, c, p, err
	}
	if !capabilityRead {
		return s, c, p, directorInvalid("原代次未实际读取固定能力资料")
	}
	if err := directorProposalTx(ctx, tx, a, p.SceneDesignRefID, "drama.scene.design.propose", &s); err != nil {
		return s, c, p, err
	}
	if err := directorProposalTx(ctx, tx, a, p.CoverageRefID, "drama.scene.coverage.propose", &c); err != nil {
		return s, c, p, err
	}
	if c.SceneDesignRefID != p.SceneDesignRefID {
		return s, c, p, directorInvalid("镜头与覆盖不是同一真实场面提案")
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_proposals WHERE task_id=$1 AND generation=$2 AND input_digest=$3 AND operation_id='drama.shots.plan.propose' AND payload_digest=$4 AND payload=$5::jsonb)`, a.TaskID, a.Generation, a.Binding.InputDigest, dramaAdoptionDigest(a.Envelope.Payload), a.Envelope.Payload).Scan(&exists); err != nil {
		return s, c, p, err
	}
	if !exists {
		return s, c, p, directorInvalid("最终镜头结果没有对应本代已保存的镜头提案")
	}
	err := ValidateDramaDirectorPlan(s, c, p)
	return s, c, p, err
}

func directorSourceTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, a dramaAdoptionArtifact, s DramaDirectorScene) (DramaDirectorCandidate, domain.ScriptDocument, error) {
	out := DramaDirectorCandidate{TaskID: a.TaskID, Generation: a.Generation, RunID: a.RunID, SourceEntityID: a.Target, RequirementChoices: []domain.ScriptRequirement{}, Shots: []DramaDirectorCompiledShot{}, Blockers: []string{}}
	var raw json.RawMessage
	err := tx.QueryRow(ctx, `SELECT d.id::text,d.revision,d.document,e.revision FROM script_documents d JOIN creative_entities e ON e.id=d.entity_id WHERE d.entity_id::text=$1 AND d.workspace_id=$2 AND d.project_id=$3 AND d.branch_id=$4 AND e.type='script' FOR UPDATE OF d,e`, a.Target, p.WorkspaceID, project, branch).Scan(&out.SourceDocumentID, &out.ExpectedDocumentRevision, &raw, &out.ExpectedEntityRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, domain.ScriptDocument{}, domain.E("drama_script_document_required", "请先在原剧本开启结构化稿及原文要求，再准备导演规划")
	}
	if err != nil {
		return out, domain.ScriptDocument{}, err
	}
	out.ExpectedDocumentDigest = dramaAdoptionDocumentDigest(raw)
	var doc domain.ScriptDocument
	if json.Unmarshal(raw, &doc) != nil || domain.ValidateScript(doc) != nil {
		return out, doc, directorInvalid("原完整结构化剧本无法核对")
	}
	var source dramaAdoptionResource
	var view dramaAdoptionRead
	n := 0
	for _, r := range a.Binding.Resources {
		if r.InputRefID == "script-source" {
			source = r
			n++
		}
	}
	if n != 1 || source.Kind != "script" || source.ID != out.SourceDocumentID || source.Revision != out.ExpectedDocumentRevision || source.Digest != dramaAdoptionDigest(source.Data) || json.Unmarshal(source.Data, &view) != nil || view.ScriptRefID != "script-source" || view.ScriptRevision != out.ExpectedDocumentRevision || view.DocumentDigest != out.ExpectedDocumentDigest || a.Frozen.ObjectRevision != out.ExpectedEntityRevision {
		return out, doc, domain.E("drama_source_changed", "当前完整剧本与原任务固定来源已不同，请保留候选重新准备")
	}
	sceneFound := false
	for _, b := range view.Blocks {
		if b.SceneID == s.SceneID {
			sceneFound = true
		}
	}
	if !sceneFound {
		return out, doc, directorInvalid("场面身份不在原任务实际固定剧本中")
	}
	// Recheck the original durable reads; a saved report alone is not proof that
	// the model consumed those blocks. No summary, metadata or later read counts.
	rows, err := tx.Query(ctx, `SELECT result FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2 AND input_digest=$3 AND operation_id='drama.script.revision.read' AND status='succeeded'`, a.TaskID, a.Generation, a.Binding.InputDigest)
	if err != nil {
		return out, doc, err
	}
	expected, covered := map[string]dramaAdoptionBlock{}, map[string]bool{}
	for _, b := range view.Blocks {
		expected[b.BlockID] = b
	}
	for rows.Next() {
		var raw json.RawMessage
		if err = rows.Scan(&raw); err != nil {
			rows.Close()
			return out, doc, err
		}
		var read dramaAdoptionRead
		if json.Unmarshal(raw, &read) != nil {
			rows.Close()
			return out, doc, directorInvalid("原读取回执无法核对")
		}
		if read.ScriptRefID != view.ScriptRefID || read.ScriptRevision != view.ScriptRevision || read.DocumentDigest != view.DocumentDigest {
			continue
		}
		actual := map[string]dramaAdoptionBlock{}
		for _, b := range read.Blocks {
			actual[b.BlockID] = b
		}
		for _, id := range read.Coverage.CoveredIDs {
			if want, ok := expected[id]; !ok || !reflect.DeepEqual(want, actual[id]) {
				rows.Close()
				return out, doc, directorInvalid("原实际读取内容与固定剧本不符")
			}
			covered[id] = true
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, doc, err
	}
	if len(covered) != len(expected) {
		return out, doc, domain.E("drama_read_required", "导演没有实际读完固定原剧本，不能采用")
	}
	for _, req := range doc.Requirements {
		if req.Disposition != "active" || !domain.ScriptAnchorCurrent(doc, req.Anchor) {
			continue
		}
		for _, b := range doc.Blocks {
			if b.ID == req.Anchor.BlockID && b.SceneID == s.SceneID {
				out.RequirementChoices = append(out.RequirementChoices, req)
			}
		}
	}
	if len(out.RequirementChoices) == 0 {
		out.Blockers = append(out.Blockers, "请在原剧本为本场面建立并核对一个有效原文要求")
	}
	for _, proposal := range doc.Proposals {
		if proposal.State == "applied" {
			out.Blockers = append(out.Blockers, "原剧本已有已应用补镜，本批只允许首次建立镜头")
			break
		}
	}
	for _, link := range doc.Links {
		if link.Deleted {
			continue
		}
		var shot bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id::text=$1 AND project_id=$2 AND branch_id=$3 AND type='shot')`, link.TargetEntityID, project, branch).Scan(&shot); err != nil {
			return out, doc, err
		}
		if shot {
			out.Blockers = append(out.Blockers, "原剧本已有镜头关联，本批不会覆盖或追加")
			break
		}
	}
	return out, doc, nil
}

func readDirectorAdoptionTx(ctx context.Context, tx pgx.Tx, id string) (dramaDirectorReservation, error) {
	var r dramaDirectorReservation
	var request, command, result json.RawMessage
	err := tx.QueryRow(ctx, `SELECT plan_id,artifact_id,workspace_id::text,project_id::text,branch_id::text,actor_id::text,request_hash,request,command,result FROM drama_director_adoptions WHERE command_id=$1 FOR UPDATE`, id).Scan(&r.PlanID, &r.ArtifactID, &r.WorkspaceID, &r.ProjectID, &r.BranchID, &r.ActorID, &r.RequestHash, &request, &command, &result)
	if err != nil {
		return r, err
	}
	if json.Unmarshal(request, &r.Request) != nil || json.Unmarshal(command, &r.Command) != nil {
		return r, directorInvalid("原导演采用回执无法核对")
	}
	var payload dramaDirectorPayload
	if r.Command.Type != "drama.director.shots.apply" || domain.StrictFilmJSON(r.Command.Payload, &payload, []string{"documentId", "requirementId", "artifactId", "shots"}) != nil {
		return r, directorInvalid("原导演采用命令类型不符")
	}
	r.Command.Payload = marshalJSON(payload)
	if len(result) > 0 && string(result) != "null" {
		r.Result = &domain.Result{}
		if err = json.Unmarshal(result, r.Result); err != nil {
			return r, err
		}
	}
	return r, nil
}

func (s *Store) ReadDramaDirectorCandidate(ctx context.Context, p Principal, project, plan, artifact string) (DramaDirectorCandidate, error) {
	var out DramaDirectorCandidate
	for _, id := range []string{project, plan, artifact} {
		if !domain.ValidID(id) {
			return out, domain.E("invalid_argument", "候选读取需要原UUID身份")
		}
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	branch, err := dramaAdoptionOwnerTx(ctx, tx, p, project, plan, false)
	if err != nil {
		return out, err
	}
	var taskID, runID, target string
	var generation int
	var bindingRaw json.RawMessage
	if err = tx.QueryRow(ctx, `SELECT a.task_id,a.generation,a.run_id,t.spec->>'targetObjectId',b.binding FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id JOIN drama_agent_task_bindings b ON b.task_id=a.task_id AND b.generation=a.generation WHERE a.id=$1 AND t.plan_id=$2`, artifact, plan).Scan(&taskID, &generation, &runID, &target, &bindingRaw); err != nil {
		return out, err
	}
	var memoryState dramaMemoryGuardBinding
	if json.Unmarshal(bindingRaw, &memoryState) != nil {
		return out, directorInvalid("原任务绑定无法读取")
	}
	if memoryState.MemoryPayloadDeleted || memoryState.KnowledgePayloadDeleted {
		out = DramaDirectorCandidate{PlanID: plan, ArtifactID: artifact, TaskID: taskID, Generation: generation, RunID: runID, SourceEntityID: target, MemoryInvalidated: memoryState.MemoryInvalidated, MemoryPayloadDeleted: memoryState.MemoryPayloadDeleted, KnowledgeInvalidated: memoryState.KnowledgeInvalidated, KnowledgePayloadDeleted: memoryState.KnowledgePayloadDeleted, RequirementChoices: []domain.ScriptRequirement{}, Shots: []DramaDirectorCompiledShot{}, Blockers: []string{"制作输入正文已清理，仅保留原任务元信息"}}
		var cmd string
		e := tx.QueryRow(ctx, `SELECT command_id::text FROM drama_director_adoptions WHERE plan_id=$1 AND artifact_id=$2 AND result IS NOT NULL`, plan, artifact).Scan(&cmd)
		if e == nil {
			r, e := readDirectorAdoptionTx(ctx, tx, cmd)
			if e != nil {
				return out, e
			}
			result := *r.Result
			result.Changes = []domain.Change{}
			out.Adoption = &DramaDirectorAdoption{CommandID: cmd, Result: result}
		} else if !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
		return out, tx.Commit(ctx)
	}
	// A completed receipt is historical even when the original source later
	// changes. It is read before current adoptability and never recompiled.
	var adoptionCommand string
	err = tx.QueryRow(ctx, `SELECT command_id::text FROM drama_director_adoptions WHERE plan_id=$1 AND artifact_id=$2 AND workspace_id=$3 AND project_id=$4 AND branch_id=$5 AND actor_id=$6 AND result IS NOT NULL`, plan, artifact, p.WorkspaceID, project, branch, p.UserID).Scan(&adoptionCommand)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if adoptionCommand != "" {
		r, e := readDirectorAdoptionTx(ctx, tx, adoptionCommand)
		if e != nil {
			return out, e
		}
		out = DramaDirectorCandidate{PlanID: plan, ArtifactID: artifact, MemoryInvalidated: memoryState.MemoryInvalidated, KnowledgeInvalidated: memoryState.KnowledgeInvalidated, Shots: []DramaDirectorCompiledShot{}, RequirementChoices: []domain.ScriptRequirement{}, Blockers: []string{"此候选已按原命令采用"}, Adoption: &DramaDirectorAdoption{CommandID: adoptionCommand, Result: *r.Result}}
		var payload dramaDirectorPayload
		if json.Unmarshal(r.Command.Payload, &payload) == nil {
			out.SourceDocumentID = payload.DocumentID
			out.Shots = payload.Shots
		}
		// Retain the immutable origin identity for refresh/rework, without asking
		// the current task generation or later source to authorize history anew.
		var report json.RawMessage
		if err = tx.QueryRow(ctx, `SELECT a.task_id,a.generation,a.run_id,a.report FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id WHERE a.id=$1 AND t.plan_id=$2`, artifact, plan).Scan(&out.TaskID, &out.Generation, &out.RunID, &report); err != nil {
			return out, err
		}
		var envelope dramaAdoptionEnvelope
		if json.Unmarshal(report, &envelope) != nil || json.Unmarshal(envelope.Payload, &out.Payload) != nil || out.Payload.Kind != "shot_plan" || len(r.Command.Scope.EntityIDs) != 1 {
			return out, directorInvalid("原导演采用历史缺少固定产物身份")
		}
		out.SourceEntityID = r.Command.Scope.EntityIDs[0]
		out.ExpectedEntityRevision = r.Request.ExpectedEntityRevision
		out.ExpectedDocumentRevision = r.Request.ExpectedDocumentRevision
		out.ExpectedDocumentDigest = r.Request.ExpectedDocumentDigest
		return out, tx.Commit(ctx)
	}
	a, err := loadDramaAdoptionArtifactTx(ctx, tx, plan, artifact)
	if err != nil {
		return out, err
	}
	scene, coverage, shotPlan, err := directorEvidenceTx(ctx, tx, a)
	if err != nil {
		return out, err
	}
	out, _, sourceErr := directorSourceTx(ctx, tx, p, project, branch, a, scene)
	out.PlanID = plan
	out.ArtifactID = artifact
	out.Payload = shotPlan
	out.MemoryInvalidated = memoryState.MemoryInvalidated
	out.KnowledgeInvalidated = memoryState.KnowledgeInvalidated
	if out.KnowledgeInvalidated {
		out.Blockers = append(out.Blockers, "知识输入或许可已变化，旧选择失效，不自动替换")
	}
	if out.MemoryInvalidated {
		out.Blockers = append(out.Blockers, "制作记忆已变化，旧检索失效，不自动替换")
	}
	if sourceErr != nil {
		var de *domain.Error
		if !errors.As(sourceErr, &de) {
			return out, sourceErr
		}
		out.Blockers = append(out.Blockers, de.Message)
	}
	shots, compileErr := compileDramaDirectorShots(artifact, scene, coverage, shotPlan)
	if compileErr != nil {
		out.Blockers = append(out.Blockers, compileErr.Error())
	} else {
		out.Shots = shots
	}
	var control, status, role string
	if err = tx.QueryRow(ctx, `SELECT p.control,j.status,m.role FROM production_plans p JOIN projects j ON j.id::text=p.project_id JOIN memberships m ON m.workspace_id::text=p.workspace_id AND m.user_id=$2 AND m.disabled_at IS NULL WHERE p.id=$1`, plan, p.UserID).Scan(&control, &status, &role); err != nil {
		return out, err
	}
	if control != "" || status == "archived" || !editRole(role) || p.TokenScope == "read" {
		out.Blockers = append(out.Blockers, "当前权限、计划控制或归档状态不允许采用")
	}
	// Time expiry does not itself mutate durable flags. Recheck the exact
	// current source and permission for this read-only affordance as adoption
	// will do again in its transaction; retain historical body until purged.
	if err = validateDramaKnowledgeGuardTx(ctx, tx, p, project, branch, target, memoryState); err != nil {
		var de *domain.Error
		if !errors.As(err, &de) {
			return out, err
		}
		out.Blockers = append(out.Blockers, de.Message)
	}
	out.Adoptable = len(out.Blockers) == 0
	return out, tx.Commit(ctx)
}

func compileDirectorAdoptionTx(ctx context.Context, tx pgx.Tx, p Principal, project, plan, artifact, branch string, in DramaDirectorAdoptionRequest) (domain.Command, error) {
	var out domain.Command
	a, err := loadDramaAdoptionArtifactTx(ctx, tx, plan, artifact)
	if err != nil {
		return out, err
	}
	if err = validateDramaAdoptionMemoryTx(ctx, tx, p, project, branch, a.Target, a.TaskID, a.Generation); err != nil {
		return out, err
	}
	scene, coverage, shotPlan, err := directorEvidenceTx(ctx, tx, a)
	if err != nil {
		return out, err
	}
	candidate, _, err := directorSourceTx(ctx, tx, p, project, branch, a, scene)
	if err != nil {
		return out, err
	}
	if in.Mode != "initial_only" || !in.Confirmed {
		return out, domain.E("confirmation_required", "请明确确认首次建立镜头，不允许覆盖原镜头")
	}
	if in.ExpectedEntityRevision != candidate.ExpectedEntityRevision || in.ExpectedDocumentRevision != candidate.ExpectedDocumentRevision || in.ExpectedDocumentDigest != candidate.ExpectedDocumentDigest {
		return out, domain.E("revision_conflict", "原剧本已换版，请读取原候选核对")
	}
	if len(candidate.Blockers) > 0 {
		return out, directorInvalid(strings.Join(candidate.Blockers, "；"))
	}
	found := false
	for _, req := range candidate.RequirementChoices {
		if req.ID == in.RequirementID {
			found = true
		}
	}
	if !found {
		return out, domain.E("source_changed", "所选原文要求不是本场面当前有效的精确锚点")
	}
	shots, err := compileDramaDirectorShots(artifact, scene, coverage, shotPlan)
	if err != nil {
		return out, err
	}
	out = domain.Command{CommandID: in.CommandID, Type: "drama.director.shots.apply", SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{a.Target}}, ExpectedRevisions: map[string]int64{a.Target: candidate.ExpectedEntityRevision, candidate.SourceDocumentID: candidate.ExpectedDocumentRevision}, CorrelationID: plan, Payload: marshalJSON(dramaDirectorPayload{DocumentID: candidate.SourceDocumentID, RequirementID: in.RequirementID, ArtifactID: artifact, Shots: shots})}
	return out, nil
}

func validateDirectorAdoptionRequest(project, plan, artifact string, in DramaDirectorAdoptionRequest) error {
	for _, id := range []string{project, plan, artifact, in.CommandID, in.RequirementID} {
		if !domain.ValidID(id) {
			return domain.E("invalid_argument", "导演采用需要稳定原UUID身份")
		}
	}
	if in.Mode != "initial_only" || !in.Confirmed {
		return domain.E("confirmation_required", "必须明确确认首次建立镜头")
	}
	if in.ExpectedEntityRevision < 1 || in.ExpectedDocumentRevision < 1 || !domain.ValidSHA256(in.ExpectedDocumentDigest) {
		return domain.E("invalid_argument", "导演采用须固定完整原稿修订与摘要")
	}
	return nil
}

func (s *Store) AdoptDramaDirectorCandidate(ctx context.Context, p Principal, project, plan, artifact string, in DramaDirectorAdoptionRequest) (domain.Result, error) {
	if err := validateDirectorAdoptionRequest(project, plan, artifact, in); err != nil {
		return domain.Result{}, err
	}
	semantic := in
	semantic.EditLeases = nil
	intent := dramaAdoptionDigest(struct {
		Project, Plan, Artifact, Actor, Workspace string
		Request                                   DramaDirectorAdoptionRequest
	}{project, plan, artifact, p.UserID, p.WorkspaceID, semantic})
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return domain.Result{}, err
	}
	defer tx.Rollback(ctx)
	branch, err := dramaAdoptionOwnerTx(ctx, tx, p, project, plan, true)
	if err != nil {
		return domain.Result{}, err
	}
	r, err := readDirectorAdoptionTx(ctx, tx, in.CommandID)
	if err == nil {
		if r.RequestHash != intent || r.PlanID != plan || r.ArtifactID != artifact || r.ActorID != p.UserID {
			return domain.Result{}, domain.E("idempotency_conflict", "原导演采用commandId不能换候选、范围或原稿")
		}
		if r.Result != nil {
			out := *r.Result
			deleted, readErr := dramaMemoryReceiptDeletedTx(ctx, tx, plan, artifact)
			if readErr != nil {
				return domain.Result{}, readErr
			}
			if deleted {
				out.Changes = []domain.Change{}
			}
			out.Replayed = true
			return out, tx.Commit(ctx)
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return domain.Result{}, err
	} else {
		var used bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1) OR EXISTS(SELECT 1 FROM drama_director_adoptions WHERE artifact_id=$2)`, in.CommandID, artifact).Scan(&used); err != nil {
			return domain.Result{}, err
		}
		if used {
			return domain.Result{}, domain.E("idempotency_conflict", "原命令或候选已有采用回执，请读取原ID")
		}
		command, e := compileDirectorAdoptionTx(ctx, tx, p, project, plan, artifact, branch, in)
		if e != nil {
			return domain.Result{}, e
		}
		r = dramaDirectorReservation{PlanID: plan, ArtifactID: artifact, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID, RequestHash: intent, Request: semantic, Command: command}
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.Result{}, err
	}
	r.Command.EditLeases = in.EditLeases
	return s.execute(ctx, p, r.Command, &dramaDirectorBridge{reservation: r})
}

func (s *Store) ReadDramaDirectorAdoption(ctx context.Context, p Principal, project, plan, artifact, command string) (domain.Result, error) {
	for _, id := range []string{project, plan, artifact, command} {
		if !domain.ValidID(id) {
			return domain.Result{}, domain.E("invalid_argument", "原采用回读须使用原UUID")
		}
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return domain.Result{}, err
	}
	defer tx.Rollback(ctx)
	branch, err := dramaAdoptionOwnerTx(ctx, tx, p, project, plan, false)
	if err != nil {
		return domain.Result{}, err
	}
	r, err := readDirectorAdoptionTx(ctx, tx, command)
	if err != nil {
		return domain.Result{}, err
	}
	if r.PlanID != plan || r.ArtifactID != artifact || r.WorkspaceID != p.WorkspaceID || r.ProjectID != project || r.BranchID != branch || r.ActorID != p.UserID {
		return domain.Result{}, domain.E("forbidden", "回执不属于原作者及当前工程分支")
	}
	if r.Result == nil {
		return domain.Result{}, domain.E("drama_adoption_pending", "原采用尚无终态；保留原commandId只读恢复")
	}
	out := *r.Result
	deleted, err := dramaMemoryReceiptDeletedTx(ctx, tx, plan, artifact)
	if err != nil {
		return domain.Result{}, err
	}
	if deleted {
		out.Changes = []domain.Change{}
	}
	out.Replayed = true
	return out, tx.Commit(ctx)
}

type dramaDirectorBridge struct{ reservation dramaDirectorReservation }

func directorReservationMatches(saved, requested dramaDirectorReservation, c domain.Command) bool {
	c.EditLeases = nil
	return saved.RequestHash == requested.RequestHash && saved.PlanID == requested.PlanID && saved.ArtifactID == requested.ArtifactID && saved.WorkspaceID == requested.WorkspaceID && saved.ProjectID == requested.ProjectID && saved.BranchID == requested.BranchID && saved.ActorID == requested.ActorID && reflect.DeepEqual(saved.Command, c)
}
func (b *dramaDirectorBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	r := b.reservation
	branch, err := dramaAdoptionOwnerTx(ctx, tx, p, c.ProjectID, r.PlanID, true)
	if err != nil {
		return err
	}
	if branch != c.BranchID {
		return domain.E("forbidden", "导演采用仅限原作者及原分支")
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, canonicalCommandLockID(c.CommandID)); err != nil {
		return err
	}
	saved, err := readDirectorAdoptionTx(ctx, tx, c.CommandID)
	if errors.Is(err, pgx.ErrNoRows) {
		var used bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, c.CommandID).Scan(&used); err != nil {
			return err
		}
		if used {
			return domain.E("idempotency_conflict", "此commandId已用于其他原命令")
		}
		return nil
	}
	if err != nil {
		return err
	}
	if !directorReservationMatches(saved, r, c) {
		return domain.E("idempotency_conflict", "导演原采用保留记录与实际命令不同")
	}
	return nil
}
func (b *dramaDirectorBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, _ domain.Row) error {
	r := b.reservation
	expected, err := compileDirectorAdoptionTx(ctx, tx, p, r.ProjectID, r.PlanID, r.ArtifactID, r.BranchID, r.Request)
	if err != nil {
		return err
	}
	actual := c
	actual.EditLeases = nil
	if !reflect.DeepEqual(actual, expected) {
		return domain.E("drama_adoption_changed", "候选或原稿在确认期间已变化，未写入")
	}
	return reserveDirectorAdoptionTx(ctx, tx, r, expected)
}
func reserveDirectorAdoptionTx(ctx context.Context, tx pgx.Tx, r dramaDirectorReservation, c domain.Command) error {
	saved, err := readDirectorAdoptionTx(ctx, tx, c.CommandID)
	if err == nil {
		if !directorReservationMatches(saved, r, c) {
			return domain.E("idempotency_conflict", "原导演采用意图不同")
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	var used bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_director_adoptions WHERE artifact_id=$1)`, r.ArtifactID).Scan(&used); err != nil {
		return err
	}
	if used {
		return domain.E("idempotency_conflict", "候选已有原采用记录")
	}
	_, err = tx.Exec(ctx, `INSERT INTO drama_director_adoptions(command_id,plan_id,artifact_id,workspace_id,project_id,branch_id,actor_id,request_hash,request,command) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, c.CommandID, r.PlanID, r.ArtifactID, r.WorkspaceID, r.ProjectID, r.BranchID, r.ActorID, r.RequestHash, marshalJSON(r.Request), marshalJSON(c))
	return err
}
func (*dramaDirectorBridge) prepare(*commandTx) {}

// The unique execute type switch invokes this method only for this private
// bridge. It reuses the original propose/apply primitives in one original
// command transaction, preserving canonical validation, anchors and events.
func (b *dramaDirectorBridge) apply(x *commandTx) error {
	if x.c.Type != "drama.director.shots.apply" {
		return directorInvalid("导演事务命令类型不符")
	}
	var body dramaDirectorPayload
	if err := domain.StrictFilmJSON(x.c.Payload, &body, []string{"documentId", "requirementId", "artifactId", "shots"}); err != nil {
		return err
	}
	if len(body.Shots) < 1 || len(body.Shots) > 6 || body.ArtifactID != b.reservation.ArtifactID {
		return directorInvalid("导演事务镜头范围不符")
	}
	// Initial CAS is against the caller's frozen source. Later primitive reads
	// may advance only through revisions written by this same transaction.
	if _, _, err := x.scriptRow(body.DocumentID); err != nil {
		return err
	}
	original := x.c
	expected := map[string]int64{}
	for id, rev := range original.ExpectedRevisions {
		expected[id] = rev
	}
	x.c.ExpectedRevisions = expected
	defer func() { x.c = original }()
	for _, shot := range body.Shots {
		x.c.Type = "script.shots.propose"
		x.c.Payload = marshalJSON(domain.Row{"id": body.DocumentID, "proposalId": shot.ProposalID, "requirementId": body.RequirementID, "title": shot.Title, "description": shot.Description, "durationSeconds": shot.DurationSeconds})
		if err := x.proposeScriptShot(); err != nil {
			return err
		}
		x.c.ExpectedRevisions[body.DocumentID] = x.revisions[body.DocumentID]
		x.c.Type = "script.shots.apply"
		x.c.Payload = marshalJSON(domain.Row{"id": body.DocumentID, "proposalId": shot.ProposalID, "confirmed": true})
		if err := x.applyScriptShot(); err != nil {
			return err
		}
		x.c.ExpectedRevisions[body.DocumentID] = x.revisions[body.DocumentID]
	}
	return nil
}
func (*dramaDirectorBridge) verifyChanges(x *commandTx) error {
	for _, c := range x.changes {
		if c.ResourceType == "scriptDocument" {
			continue
		}
		if (c.ResourceType == "entity" && c.Before == nil && domain.String(c.After, "type") == "shot") || (c.ResourceType == "boardItem" && c.Before == nil) {
			continue
		}
		return directorInvalid("导演首次补镜不得修改既有实体、参考绑定、媒体或时间线")
	}
	return nil
}
func (*dramaDirectorBridge) finish(ctx context.Context, tx pgx.Tx, _ Principal, c domain.Command, _ []byte, result domain.Result) error {
	tag, err := tx.Exec(ctx, `UPDATE drama_director_adoptions SET result=$2,applied_at=now() WHERE command_id=$1 AND result IS NULL`, c.CommandID, marshalJSON(result))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return directorInvalid("原导演采用回执未能保存，所有镜头均未提交")
	}
	return nil
}
func rejectReservedDramaDirectorCommand(ctx context.Context, tx pgx.Tx, id string) error {
	var used bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_director_adoptions WHERE command_id=$1)`, id).Scan(&used); err != nil {
		return err
	}
	if used {
		return domain.E("drama_adoption_required", "此命令仅可从原导演候选明确采用入口恢复")
	}
	return nil
}
