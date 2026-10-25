package harness

import (
	"context"
	"errors"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

func (a *Activities) checkModelAdmission(ctx context.Context, req gateway.Request) error {
	rows, err := (&data.Store{Pool: a.Repo.Pool}).ModelMetadata(ctx)
	if err != nil {
		return &RuntimeError{Code: "MODEL_METADATA_UNAVAILABLE", Message: "无法核对模型启停状态，本次不发送，请保留原任务"}
	}
	err = a.Gateway.WithModelMetadata(rows).CheckModelAdmission(req)
	var rejected *gateway.Error
	if errors.As(err, &rejected) {
		return &RuntimeError{Code: rejected.Code, Message: rejected.Message}
	}
	return err
}
