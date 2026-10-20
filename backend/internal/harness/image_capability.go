package harness

import (
	"context"
	"encoding/json"
	"reflect"

	"github.com/jackc/pgx/v5"

	"orafo/internal/gateway"
)

const imageGenerateCapability = "image.generate"

type ImageCapabilityID string

func (id *ImageCapabilityID) UnmarshalJSON(raw []byte) error {
	var value string
	if json.Unmarshal(raw, &value) != nil || (value != imageGenerateCapability && value != gateway.SeedreamReferenceCapability) {
		return imageCapabilityError("显式imageCapabilityId必须是image.generate或image.multireference")
	}
	*id = ImageCapabilityID(value)
	return nil
}

func imageCapabilityError(message string) error {
	return &RuntimeError{"IMAGE_CAPABILITY_INVALID", message}
}

// The selector is input; the plan/configuration is exclusively server-owned.
// Omission is deliberately the original route, including legacy reference runs.
func (s *Service) admitImageCapability(ctx context.Context, workspace, actor string, in CreateRunRequest) (*gateway.ImageReferenceProviderPlanV1, string, string, error) {
	if in.ImageCapabilityID == "" {
		return nil, "", "", nil
	}
	if in.ImageCapabilityID != imageGenerateCapability && in.ImageCapabilityID != gateway.SeedreamReferenceCapability {
		return nil, "", "", imageCapabilityError("图片能力只能选择image.generate或image.multireference")
	}
	if in.Modality != "image" || in.Budget.MaxImages != 1 || in.ImageEdit != nil || len(in.ReferenceInputs) > 0 || in.ExpectedBriefDigest != "" || in.ExpectedReferenceModel != "" || in.MethodSelection != nil || in.SkillRef != "" || in.PromptSelection != nil || in.PromptPreviewID != "" || in.ContextPolicy != nil || in.SpeechSegment != nil || in.Speech != nil || in.Video != nil || in.Text != nil {
		return nil, "", "", imageCapabilityError("显式图片能力只用于普通单图任务，不能混用其它方法、固定控制或媒体")
	}
	if s.Gateway == nil {
		return nil, "", "", imageCapabilityError("图片能力未配置")
	}
	if in.ImageCapabilityID == imageGenerateCapability {
		if len(in.ReferenceAssetIDs) > 0 {
			return nil, "", "", imageCapabilityError("普通图片能力不消费参考图，请明确选择多参考能力")
		}
		if !gateway.ImageSizeAllowed(s.Gateway.ImageProtocol, in.Size) {
			return nil, "", "", imageCapabilityError("普通图片能力不支持该画幅")
		}
		model, configuration, err := s.Gateway.MethodConfiguration(imageGenerateCapability)
		return nil, configuration, model.Model, err
	}
	if len(in.ReferenceAssetIDs) > 3 || !gateway.SeedreamReferenceSizeAllowed(in.Size) {
		return nil, "", "", imageCapabilityError("多参考能力只接受0至3张实际参考和已核对画幅")
	}
	plan, err := s.Gateway.ImageReferenceConfiguration()
	if err != nil {
		return nil, "", "", err
	}
	if len(in.ReferenceAssetIDs) > 0 {
		if err = s.admitReferenceAssets(ctx, workspace, actor, in); err != nil {
			return nil, "", "", err
		}
	}
	return plan, plan.ConfigurationDigest, plan.Model, nil
}

func (a *Activities) prepareImageCapability(ctx context.Context, run Run, request *gateway.Request) error {
	if a.Gateway == nil {
		return imageCapabilityError("原图片通道尚未配置")
	}
	if run.ImageCapabilityID == imageGenerateCapability {
		model, configuration, err := a.Gateway.MethodConfiguration(imageGenerateCapability)
		if err != nil || model.Model != run.ImageCapabilityModel || configuration != run.ImageCapabilityConfigurationID {
			return imageCapabilityError("原普通图片配置已变化，请恢复原配置；未切换其它通道")
		}
		return nil
	}
	if run.ImageCapabilityID != gateway.SeedreamReferenceCapability || !run.ImageReferencePlan.Valid() {
		return imageCapabilityError("原多参考图片计划不可核对，未退回普通图像通道")
	}
	plan, err := a.Gateway.ImageReferenceConfiguration()
	if err != nil || !reflect.DeepEqual(plan, run.ImageReferencePlan) {
		return imageCapabilityError("原多参考图片配置已变化，请恢复原配置；未切换普通通道")
	}
	images := &gateway.ImageReferenceInputV1{Images: []gateway.ImageReferenceBytesV1{}}
	if len(run.ReferenceAssetIDs) > 0 {
		images, err = loadProjectReferenceImages(ctx, a.Repo.Pool, a.LoadAsset, run.Scope, run.ReferenceAssetIDs)
		if err != nil {
			return err
		}
	}
	request.ImageReferencePlan = run.ImageReferencePlan
	request.ImageReferences = images
	request.ReferenceAssetIDs = append([]string(nil), run.ReferenceAssetIDs...)
	request.RunID = run.ID
	return nil
}

func checkImageCapabilityAttempt(ctx context.Context, tx pgx.Tx, run Run, attempt Attempt) error {
	if run.ImageCapabilityID == "" {
		return nil
	}
	r := attempt.Request
	if run.Modality != "image" || r.Modality != "image" || r.Count != 1 || r.ImageEdit != nil || r.Reference != nil || r.Speech != nil || r.Video != nil || len(r.Tools) > 0 || len(run.ImageCapabilityConfigurationID) != 64 || run.ImageCapabilityModel == "" || attempt.MethodConfigurationID != run.ImageCapabilityConfigurationID {
		return imageCapabilityError("实际派发与原单图能力不一致")
	}
	if run.ImageCapabilityID == gateway.SeedreamReferenceCapability {
		if !run.ImageReferencePlan.Valid() || run.ImageCapabilityConfigurationID != run.ImageReferencePlan.ConfigurationDigest || run.ImageCapabilityModel != run.ImageReferencePlan.Model || !reflect.DeepEqual(r.ImageReferencePlan, run.ImageReferencePlan) || r.ImageReferences == nil || r.ImageReferences.Images == nil || len(r.ImageReferences.Images) != len(run.ReferenceAssetIDs) || !reflect.DeepEqual(r.ReferenceAssetIDs, run.ReferenceAssetIDs) && !(len(r.ReferenceAssetIDs) == 0 && len(run.ReferenceAssetIDs) == 0) || r.RunID != run.ID {
			return imageCapabilityError("实际多参考派发没有使用原冻结配置与完整参考集合")
		}
		for index, id := range run.ReferenceAssetIDs {
			var sha, mime string
			if err := tx.QueryRow(ctx, `SELECT sha256,mime_type FROM assets WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, id, run.Scope.WorkspaceID, run.Scope.ProjectID).Scan(&sha, &mime); err != nil || r.ImageReferences.Images[index].Index != index+1 || r.ImageReferences.Images[index].SHA256 != sha || r.ImageReferences.Images[index].MIME != mime {
				return imageCapabilityError("实际参考字节不属于原项目的冻结参考集合")
			}
		}
		return nil
	}
	if run.ImageCapabilityID != imageGenerateCapability || run.ImageReferencePlan != nil || r.ImageReferencePlan != nil || r.ImageReferences != nil || len(run.ReferenceAssetIDs) > 0 {
		return imageCapabilityError("实际普通图片派发混入另一通道")
	}
	return nil
}
