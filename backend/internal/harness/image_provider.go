package harness

func (s *Service) admitImageProvider(in CreateRunRequest) (string, string, error) {
	if in.ImageProvider == "" {
		return "", "", nil
	}
	if in.ImageCapabilityID != "" || in.ImageEdit != nil || in.Modality != "image" || in.Mode != "delegate" || in.Budget.MaxImages != 1 || len(in.ReferenceInputs) > 0 || in.ContextPolicy != nil || in.MethodSelection != nil || in.PromptSelection != nil || in.PromptPreviewID != "" || in.SpeechSegment != nil || in.Speech != nil || in.Video != nil || in.Text != nil || in.SkillRef != "" || in.ExpectedBriefDigest != "" || in.ExpectedReferenceModel != "" {
		return "", "", &RuntimeError{"IMAGE_PROVIDER_INVALID", "指定图像模型只用于普通单图，不能和其它通道、蒙版或固定控制一起用"}
	}
	if s.Gateway == nil {
		return "", "", &RuntimeError{"IMAGE_PROVIDER_UNAVAILABLE", "这个图像模型还没有配置"}
	}
	route, ok := s.Gateway.OpenImageProvider(in.ImageProvider)
	if !ok {
		return "", "", &RuntimeError{"IMAGE_PROVIDER_UNAVAILABLE", "这个图像模型还没有配置"}
	}
	refs := len(in.ReferenceAssetIDs)
	if refs < route.MinRefs || refs > route.MaxRefs {
		return "", "", &RuntimeError{"IMAGE_PROVIDER_INVALID", "这个图像模型的参考图数量不符合要求"}
	}
	if !s.Gateway.NamedImageSizeAllowed(in.ImageProvider, in.Size) {
		return "", "", &RuntimeError{"CONTROL_UNSUPPORTED", "这个图像模型不支持该画幅"}
	}
	return route.Model, route.ConfigurationID, nil
}
