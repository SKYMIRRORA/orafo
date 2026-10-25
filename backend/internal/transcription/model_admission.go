package transcription

import (
	"context"
	"orafo/internal/gateway"
)

func (a *Activities) checkModelAdmission(ctx context.Context) error {
	rows, err := a.Store.ModelMetadata(ctx)
	if err != nil {
		return &gateway.Error{Code: "MODEL_METADATA_UNAVAILABLE", Message: "语音模型状态暂不可读，本次不发送", Certainty: "not_dispatched"}
	}
	endpoint, model := a.transcriptionModelIdentity()
	if endpoint != "audio.asr" || model == "" {
		return &gateway.Error{Code: "MODEL_METADATA_UNAVAILABLE", Message: "原转写适配器没有固定模型身份，本次不发送", Certainty: "not_dispatched"}
	}
	return (&gateway.Gateway{}).WithModelMetadata(rows).CheckNamedModelAdmission(endpoint, model)
}

func (a *Activities) transcriptionModelIdentity() (string, string) {
	if named, ok := a.Gateway.(interface{ TranscriptionModelIdentity() (string, string) }); ok {
		return named.TranscriptionModelIdentity()
	}
	return "", "" // An unnamed adapter cannot start new billed work.
}
