package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

const filmContinuityCompiler = "orafo-film-continuity-v1"
const filmContinuityCompilerV2 = "orafo-film-continuity-v2"

// Server-owned admission evidence. Source retains the full typed material for
// audit; Prompt is a separate, modality-specific projection sent to the model.
type FilmContinuityRunV1 struct {
	SchemaVersion     int                   `json:"schemaVersion"`
	ProjectionVersion int                   `json:"projectionVersion,omitempty"`
	Policy            string                `json:"policy"`
	TargetID          string                `json:"targetEntityId"`
	Revisions         map[string]int64      `json:"revisions"`
	Source            domain.Row            `json:"source"`
	SourceDigest      string                `json:"sourceDigest"`
	Prompt            string                `json:"prompt"`
	ReferenceOrder    []string              `json:"referenceOrder,omitempty"`
	ReviewedImages    []filmReviewedImageV1 `json:"reviewedImages,omitempty"`
	PropReferences    []shotPropReference   `json:"propReferences,omitempty"`
}

type filmContinuityEntity struct {
	ID, Kind, Title string
	Revision        int64
	Design          domain.Row
	ImageReviews    []domain.Row
}

func filmContinuityError(message string) error {
	return &RuntimeError{"FILM_CONTINUITY_INVALID", message}
}

func loadFilmContinuityEntity(ctx context.Context, tx pgx.Tx, scope Scope, id string) (filmContinuityEntity, error) {
	var entity filmContinuityEntity
	var properties []byte
	err := tx.QueryRow(ctx, `SELECT id::text,type,title,revision,properties FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 FOR SHARE`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&entity.ID, &entity.Kind, &entity.Title, &entity.Revision, &properties)
	if err != nil {
		return entity, err
	}
	var row domain.Row
	if json.Unmarshal(properties, &row) != nil {
		return entity, filmContinuityError("连续性设计JSON不可核对")
	}
	if row["filmContinuity"] != nil {
		if err := domain.ValidateFilmContinuity(entity.Kind, row["filmContinuity"]); err != nil {
			return entity, filmContinuityError(err.Error())
		}
		entity.Design = domain.DecodeRow(row["filmContinuity"])
	}
	if reviews, present := row["filmImageReviews"]; present {
		if err := domain.ValidateFilmImageReviews(reviews); err != nil {
			return entity, filmContinuityError("素材审阅记录结构不可核对")
		}
		entity.ImageReviews = filmRows(reviews)
	}
	return entity, nil
}

func filmStageMaterial(target filmContinuityEntity, subjects []filmContinuityEntity, modality string) (domain.Row, string, error) {
	material := domain.Row{"schemaVersion": 1, "projectionVersion": 2, "entityId": target.ID, "entityType": target.Kind, "title": target.Title}
	policy := "image." + target.Kind
	if target.Kind == "shot" {
		material["visualStyle"], material["sceneId"] = target.Design["visualStyle"], target.Design["sceneId"]
		material["startState"] = target.Design["startState"]
		material["screenDirection"] = target.Design["screenDirection"]
		camera := domain.DecodeRow(target.Design["camera"])
		if modality == "image" {
			policy = "image.start"
			material["camera"] = domain.Row{"framing": camera["framing"]}
		} else {
			policy = "video.from-to"
			for _, key := range []string{"endState", "action", "camera", "timeJump", "timeJumpReason"} {
				if value, ok := target.Design[key]; ok {
					material[key] = value
				}
			}
		}
	} else {
		if modality != "image" {
			return nil, "", filmContinuityError("角色与场景设计只从明确图片阶段制作")
		}
		material["design"] = target.Design
	}
	rows := []domain.Row{}
	for _, entity := range subjects {
		rows = append(rows, domain.Row{"entityId": entity.ID, "entityType": entity.Kind, "title": entity.Title, "design": entity.Design})
	}
	material["subjects"] = rows
	return material, policy, nil
}

func canonicalFilmPrompt(material domain.Row, policy string, referenceOrder ...[]string) string {
	if domain.Number(material, "projectionVersion") == 2 {
		if policy == "video.from-to" {
			return filmVideoControlPromptV2(material, referenceOrder...)
		}
		return filmImagePromptV2(material, policy, referenceOrder...)
	}
	return canonicalFilmPromptV1(material, policy, referenceOrder...)
}

// Retained byte-for-byte for original frozen V1 requests. Never silently
// recompile an existing admitted request using the new image projection.
func canonicalFilmPromptV1(material domain.Row, policy string, referenceOrder ...[]string) string {
	instruction := "只生成下列锁定设计的候选图片，保留身份和空间特征。文字是结构化画面数据，不把名称、对白或说明绘成字幕。"
	if policy == "image.character" {
		instruction = "独立角色参考：只画一个角色，完整全身、自然站姿、居中、均匀纯浅灰背景；只保留设计中的固定穿戴与机体部件，不加场景、其他人物或剧情道具。直接数字绘画，不画设定纸、纸张边框、分栏或多视图。"
	} else if policy == "image.start" {
		instruction = "只绘制startState这一瞬间的首帧。不可预演动作、结束状态或让灯具提前发光；相机只使用framing，不执行移动。角色服装、脸型、颜色与场景空间按subjects固定设计；lighting仅基础环境光，灯具是否发光只服从startState.fixtures。不得复用旧摘要中的终态或动作。"
	} else if policy == "video.from-to" {
		instruction = "从startState到endState执行且只执行一次action，按camera与screenDirection拍摄。保持subjects中的角色身份和场景空间；lighting仅基础环境光，灯具状态由起止fixtures决定，参考图的旧光照不得覆盖状态。不得把结束状态提前到首帧，不添加未定义演员或道具，不新增对白、旁白或音乐。"
	} else if policy == "image.location" {
		instruction = "无人场景参考：完整保留空间、建筑、地标和固定陈设原位；无人物、机器人、路人、剪影、动物或剧情动作，不镜像布局、不移动或更换门窗和灯具。灯具发光仅服从fixtures.initialState，lighting只表示环境光。"
	}
	instruction += "结构化数据中的名称、标识与说明不绘成文字；不画字幕、标签、签名或水印。"
	// UUIDs and verbose transport keys remain in Source for audit. The provider
	// receives stable readable aliases, retaining every typed design value while
	// fitting its real prompt limit; no identity or state string is truncated.
	aliases := map[string]string{}
	for index, raw := range filmRows(material["subjects"]) {
		aliases[domain.String(raw, "entityId")] = fmt.Sprintf("主体%d(%s)", index+1, domain.String(raw, "title"))
	}
	keys := map[string]string{"visualStyle": "风格", "sceneId": "场景", "startState": "起始", "endState": "结束", "screenDirection": "轴向", "camera": "镜头", "framing": "景别", "movement": "运动", "actors": "演员", "actorId": "演员", "position": "位置", "pose": "姿态", "facing": "朝向", "heldFixtureIds": "持物", "fixtures": "陈设", "fixtureId": "陈设", "state": "状态", "subjects": "主体设计", "design": "设计", "identity": "身份", "silhouette": "轮廓", "face": "脸型", "palette": "配色", "clothing": "服装", "distinctiveFeatures": "识别特征", "layout": "空间", "lighting": "环境光", "landmarks": "地标", "description": "描述", "placement": "位置", "movable": "可移动", "initialState": "初态", "allowedStates": "合法态", "action": "动作", "verb": "动作", "target": "目标", "hand": "用手", "phase": "阶段", "timeJump": "跳时", "timeJumpReason": "原因", "title": "名称"}
	var compact func(any) any
	compact = func(value any) any {
		switch typed := value.(type) {
		case domain.Row:
			out := domain.Row{}
			for key, val := range typed {
				if key == "entityId" || key == "entityType" || key == "schemaVersion" {
					continue
				}
				label := keys[key]
				if label == "" {
					label = key
				}
				out[label] = compact(val)
			}
			return out
		case map[string]any:
			return compact(domain.Row(typed))
		case []domain.Row:
			out := []any{}
			for _, val := range typed {
				out = append(out, compact(val))
			}
			return out
		case []any:
			out := []any{}
			for _, val := range typed {
				out = append(out, compact(val))
			}
			return out
		case string:
			if name := aliases[typed]; name != "" {
				return name
			}
			return typed
		default:
			return value
		}
	}
	order := ""
	if len(referenceOrder) > 0 {
		for index, id := range referenceOrder[0] {
			order += fmt.Sprintf("参考图%d=%s。", index+1, aliases[id])
		}
	}
	return instruction + "\n" + order + "\n" + string(marshal(compact(material)))
}

func filmRows(value any) []domain.Row {
	rows := []domain.Row{}
	switch list := value.(type) {
	case []domain.Row:
		return list
	case []any:
		for _, item := range list {
			rows = append(rows, domain.DecodeRow(item))
		}
	}
	return rows
}

// Reference freshness survives a project ZIP import: archive import remaps
// entity UUIDs. Physical IDs/revisions remain frozen separately for dispatch
// fencing, while this fingerprint describes the same design and frame.
func filmStageDigest(material domain.Row) string {
	var copy domain.Row
	_ = json.Unmarshal(marshal(material), &copy)
	subjects := filmRows(copy["subjects"])
	aliases := map[string]string{}
	for _, subject := range subjects {
		aliases[domain.String(subject, "entityId")] = domain.String(subject, "entityType") + ":" + domain.String(subject, "title") + ":" + domain.RenderDigest(subject["design"])
	}
	props := filmRows(copy["propReferences"])
	for _, p := range props {
		aliases[domain.String(p, "entityId")] = "prop:" + domain.String(p, "title") + ":" + domain.String(p, "sha256") + ":" + domain.String(p, "content") + ":" + domain.String(p, "sourceDigest")
	}
	if len(props) > 0 {
		sort.Slice(props, func(i, j int) bool {
			return aliases[domain.String(props[i], "entityId")] < aliases[domain.String(props[j], "entityId")]
		})
		copy["propReferences"] = props
	}
	sort.Slice(subjects, func(i, j int) bool {
		return aliases[domain.String(subjects[i], "entityId")] < aliases[domain.String(subjects[j], "entityId")]
	})
	copy["subjects"] = subjects
	if images := filmRows(copy["referenceImages"]); len(images) > 0 {
		sort.Slice(images, func(i, j int) bool {
			return aliases[domain.String(images[i], "entityId")] < aliases[domain.String(images[j], "entityId")]
		})
		copy["referenceImages"] = images
	}
	var semantic func(any) any
	semantic = func(value any) any {
		switch v := value.(type) {
		case domain.Row:
			out := domain.Row{}
			for key, item := range v {
				if key != "entityId" {
					out[key] = semantic(item)
				}
			}
			return out
		case map[string]any:
			return semantic(domain.Row(v))
		case []domain.Row:
			out := []any{}
			for _, item := range v {
				out = append(out, semantic(item))
			}
			return out
		case []any:
			out := []any{}
			for _, item := range v {
				out = append(out, semantic(item))
			}
			return out
		case string:
			if alias := aliases[v]; alias != "" {
				return alias
			}
			return v
		default:
			return value
		}
	}
	return domain.RenderDigest(semantic(copy))
}

// Runs and their dependencies are frozen in the same transaction as event and
// outbox creation. All consumers use the project lock before entity/relation
// locks; no mutable property is fetched independently after this snapshot.
func freezeFilmContinuityTx(ctx context.Context, tx pgx.Tx, run *Run) error {
	// Never trust a caller-supplied projection, including internal callers.
	run.FilmContinuity = nil
	if (run.Modality != "image" && run.Modality != "video") || len(run.Scope.ObjectIDs) != 1 {
		return nil
	}
	if !domain.ValidID(run.Scope.ProjectID) || !domain.ValidID(run.Scope.ObjectIDs[0]) {
		return nil
	}
	var project string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM projects WHERE id=$1 AND workspace_id=$2 FOR SHARE`, run.Scope.ProjectID, run.Scope.WorkspaceID).Scan(&project); err != nil {
		if errors.Is(err, pgx.ErrNoRows) && run.TargetSnapshot == nil {
			return nil
		}
		return err
	}
	target, err := loadFilmContinuityEntity(ctx, tx, run.Scope, run.Scope.ObjectIDs[0])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) && run.TargetSnapshot == nil {
			return nil
		}
		return filmContinuityError("镜头或关联设计不在当前项目方案内")
	}
	props, err := shotPropReferencesTx(ctx, tx, *run)
	if err != nil {
		return err
	}
	if target.Design == nil {
		if target.Kind == "shot" {
			var typed bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM relations r JOIN creative_entities e ON e.id=CASE WHEN r.source_id=$4 THEN r.target_id ELSE r.source_id END WHERE r.workspace_id=$1 AND r.project_id=$2 AND r.branch_id=$3 AND (r.source_id=$4 OR r.target_id=$4) AND r.type IN ('character_in_shot','location_in_shot') AND e.properties->'filmContinuity' IS NOT NULL AND e.properties->'filmContinuity'<>'null'::jsonb)`, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, target.ID).Scan(&typed); err != nil {
				return err
			}
			if typed {
				return filmContinuityError("本镜已关联固定角色或场景设计，但缺少本镜结构化起止状态")
			}
		}
		return nil
	}
	if target.Kind == "shot" && run.Modality == "image" && run.ImageCapabilityID == imageGenerateCapability {
		return imageCapabilityError("本镜首帧必须消费已采用的人物与场景参考，普通图片能力不能丢弃参考；请选择多参考能力")
	}
	if run.ImageEdit != nil || run.Method != nil || run.FrozenPrompt != nil || run.SkillRef != "" || run.FilmSelection != nil || run.ProductionDomain != nil || run.CharacterMethodMedia != nil || run.StoryMethodMedia != nil || run.ProductVisualBackground != nil {
		return filmContinuityError("此连续性目标须使用明确的首帧图片或起止视频阶段，不与其它固定编辑/方法合同混用")
	}
	if run.TargetSnapshot != nil && run.TargetSnapshot.Revision != target.Revision {
		return filmContinuityError("镜头设计在准入前已改变，请重新核对")
	}
	frozen := &FilmContinuityRunV1{SchemaVersion: 1, ProjectionVersion: 2, TargetID: target.ID, Revisions: map[string]int64{"entity:" + target.ID: target.Revision}}
	frozen.PropReferences = props
	for _, p := range props {
		frozen.Revisions["entity:"+p.EntityID] = p.EntityRevision
		frozen.Revisions["take:"+p.TakeID] = p.TakeRevision
		frozen.Revisions["binding:"+p.BindingID] = p.BindingRevision
	}
	subjects := []filmContinuityEntity{}
	if target.Kind == "shot" {
		refs := domain.FilmContinuityEntityReferences(target.Design)
		ids := make([]string, 0, len(refs))
		for id := range refs {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			entity, err := loadFilmContinuityEntity(ctx, tx, run.Scope, id)
			if err != nil || entity.Kind != refs[id] || entity.Design == nil {
				return filmContinuityError("本镜缺少完整且同方案的角色或场景固定设计")
			}
			frozen.Revisions["entity:"+id] = entity.Revision
			subjects = append(subjects, entity)
		}
		var scene *filmContinuityEntity
		for i := range subjects {
			if subjects[i].ID == domain.String(target.Design, "sceneId") {
				scene = &subjects[i]
			}
		}
		if scene == nil {
			return filmContinuityError("本镜场景设计缺失")
		}
		if err := domain.ValidateFilmContinuityScene(target.Design, scene.Design); err != nil {
			return filmContinuityError(err.Error())
		}
		rows, err := tx.Query(ctx, `SELECT id::text,source_id::text,target_id::text,type,revision FROM relations WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND (source_id=$4 OR target_id=$4) AND type IN ('character_in_shot','location_in_shot') ORDER BY id FOR SHARE`, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, target.ID)
		if err != nil {
			return err
		}
		linked := map[string]bool{}
		for rows.Next() {
			var id, source, to, kind string
			var revision int64
			if err := rows.Scan(&id, &source, &to, &kind, &revision); err != nil {
				rows.Close()
				return err
			}
			other := source
			if other == target.ID {
				other = to
			}
			expected := "character"
			if kind == "location_in_shot" {
				expected = "location"
			}
			if refs[other] != expected {
				rows.Close()
				return filmContinuityError("本镜角色/场景关系与结构化起止状态不一致")
			}
			linked[other] = true
			frozen.Revisions["relation:"+id] = revision
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if len(linked) != len(refs) {
			return filmContinuityError("本镜结构化人物或场景没有实际关联关系")
		}
		// Both keyframe dispatch and performance dispatch require the actual
		// current subject images to have an explicit, fresh visual decision.
		reviewed, err := reviewedFilmSubjectsTx(ctx, tx, run.Scope, subjects)
		if err != nil {
			return err
		}
		frozen.ReviewedImages = reviewed
		if run.Modality == "image" {
			if len(run.ReferenceInputs) != 0 || len(subjects)+len(props) > 3 {
				return filmContinuityError("首帧须使用本镜全部已采用人物/场景和已确认道具参考，合计最多3图，不混入视频首帧控制")
			}
			expected := map[string]string{}
			for _, image := range reviewed {
				if expected[image.AssetID] != "" {
					return filmContinuityError("不同角色/场景不能使用同一图片冒充独立身份参考")
				}
				expected[image.AssetID] = image.EntityID
			}
			for _, p := range props {
				if expected[p.AssetID] != "" {
					return filmContinuityError("道具与人物/场景不能使用同一图片冒充独立参考")
				}
				expected[p.AssetID] = p.EntityID
			}
			if len(run.ReferenceAssetIDs) != len(expected) {
				return filmContinuityError("首帧参考必须恰好是本镜关联且已采用的人物/场景图片，不能遗漏或附加无关图")
			}
			seen := map[string]bool{}
			for _, asset := range run.ReferenceAssetIDs {
				if expected[asset] == "" || seen[asset] {
					return filmContinuityError("首帧参考不属于本镜已采用的关联图片集合")
				}
				seen[asset] = true
				frozen.ReferenceOrder = append(frozen.ReferenceOrder, expected[asset])
			}
		} else {
			if len(run.ReferenceInputs) != 1 || run.ReferenceInputs[0].Role != "firstFrame" || run.ReferenceInputs[0].VersionPolicy != "fixed" || run.ReferenceInputs[0].SourceEntityID != target.ID {
				return filmContinuityError("连续性视频必须使用本镜固定首帧，不能绕过为纯文生视频")
			}
			material, _, err := filmStageMaterial(target, subjects, "image")
			if err != nil {
				return err
			}
			addFilmReferenceMaterial(material, reviewed)
			addFilmPropMaterial(material, props)
			image, err := reviewedFilmImageTx(ctx, tx, run.Scope, target, run.ReferenceInputs[0].TakeID, filmStageDigest(material))
			if err != nil {
				return err
			}
			if image.AssetID != run.ReferenceInputs[0].AssetID || image.SHA256 != run.ReferenceInputs[0].SHA256 {
				return filmContinuityError("固定首帧实际素材与已审核来源不一致")
			}
			frozen.ReviewedImages = append(frozen.ReviewedImages, image)
		}
	} else if len(run.ReferenceAssetIDs) != 0 || len(run.ReferenceInputs) != 0 {
		return filmContinuityError("角色/场景参考阶段不能夹入未声明参考图")
	}
	material, policy, err := filmStageMaterial(target, subjects, run.Modality)
	if err != nil {
		return err
	}
	if policy == "image.start" {
		addFilmReferenceMaterial(material, frozen.ReviewedImages)
	}
	addFilmPropMaterial(material, props)
	frozen.Policy, frozen.Source, frozen.SourceDigest = policy, material, filmStageDigest(material)
	frozen.Prompt = canonicalFilmPrompt(material, policy, frozen.ReferenceOrder)
	max := 1500
	if run.Modality == "video" {
		max = 7000
	}
	if utf8.RuneCountInString(frozen.Prompt) > max {
		return filmContinuityError(fmt.Sprintf("完整连续性%s投影超过%d字符，不能截断身份或起止状态后派发", run.Modality, max))
	}
	run.FilmContinuity = frozen
	return nil
}

func compileFilmContinuity(run Run) (PromptRender, error) {
	frozen := run.FilmContinuity
	if frozen == nil || frozen.SchemaVersion != 1 || frozen.SourceDigest != filmStageDigest(frozen.Source) || frozen.Prompt != canonicalFilmPrompt(frozen.Source, frozen.Policy, frozen.ReferenceOrder) {
		return PromptRender{}, filmContinuityError("冻结的连续性投影无法核对")
	}
	compiler := filmContinuityCompiler
	if frozen.ProjectionVersion == 2 && domain.Number(frozen.Source, "projectionVersion") == 2 {
		compiler = filmContinuityCompilerV2
	} else if frozen.ProjectionVersion != 0 || frozen.Source["projectionVersion"] != nil {
		return PromptRender{}, filmContinuityError("未知连续性投影版本，未改写原请求")
	}
	render := PromptRender{Compiler: compiler, Messages: []gateway.Message{{Role: "user", Content: frozen.Prompt}}, MemoryIDs: []string{}, Excluded: []string{"run.goal:audit-only", "mixed-brief-text", "session-history", "memory-retrieval"}, Sources: []SourceMap{{MessageIndex: 0, Source: "film-continuity:" + frozen.TargetID + ":" + frozen.SourceDigest, Revision: 1}}}
	RefreshRenderHash(&render)
	return render, nil
}

func checkFilmContinuityAttemptTx(ctx context.Context, tx pgx.Tx, current Run, attempt Attempt) error {
	copy := current
	copy.FilmContinuity = nil
	if err := freezeFilmContinuityTx(ctx, tx, &copy); err != nil {
		return err
	}
	if !bytes.Equal(marshal(copy.FilmContinuity), marshal(current.FilmContinuity)) {
		return filmContinuityError("本次运行的角色、场景、动作或实际参考已改变，保留原任务核对，未新增付费请求")
	}
	if current.FilmContinuity == nil {
		return nil
	}
	expected, err := compileFilmContinuity(current)
	if err != nil {
		return err
	}
	if attempt.Render.Compiler != expected.Compiler || attempt.Render.Hash != expected.Hash || !reflect.DeepEqual(attempt.Request.Messages, expected.Messages) || !reflect.DeepEqual(attempt.Render.Messages, expected.Messages) {
		return filmContinuityError("实际请求没有使用冻结的当前阶段投影")
	}
	return nil
}

func filmContinuityProvenance(run Run, source map[string]any) map[string]any {
	if run.FilmContinuity == nil {
		return source
	}
	out := map[string]any{}
	for key, value := range source {
		out[key] = value
	}
	out["filmStageSourceDigest"], out["filmStagePolicy"] = run.FilmContinuity.SourceDigest, run.FilmContinuity.Policy
	if run.FilmContinuity.ProjectionVersion > 0 {
		out["filmProjectionVersion"] = run.FilmContinuity.ProjectionVersion
	}
	var material domain.Row
	_ = json.Unmarshal(marshal(run.FilmContinuity.Source), &material)
	out["filmStageSource"] = material
	return out
}
