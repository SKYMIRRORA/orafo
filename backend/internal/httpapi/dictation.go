package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

func (s *Server) dictationGateway() *gateway.Gateway {
	if s.Gateway != nil {
		return s.Gateway
	}
	return gateway.FromEnv()
}

func dictateFailure(err error) error {
	var ge *gateway.Error
	if !errors.As(err, &ge) {
		return domain.E("dependency_unavailable", "语音识别没有完成，请再说一次")
	}
	switch ge.Code {
	case "MODEL_DISABLED":
		return domain.E("capability_unavailable", "该语音输入模型已停用，本次没有发送")
	case "MODEL_METADATA_UNAVAILABLE":
		return domain.E("dependency_unavailable", "语音模型启停状态暂时无法确认，本次没有发送")
	case "PROVIDER_NOT_CONFIGURED":
		return domain.E("capability_unavailable", "语音输入还没有接上千问。在 backend/.env.local 填写 ORAFO_TTS_* 后重新运行 npm run dev")
	case "DICTATION_AUDIO_INVALID":
		return domain.E("invalid_argument", "这段录音无法识别，请再用语音按钮说一次")
	case "DICTATION_TOO_LONG":
		return domain.E("file_too_large", "这段语音超过三分钟，请说短一些再试")
	default:
		return domain.E("dependency_unavailable", "千问这次没有返回文字，请再说一次")
	}
}

func (s *Server) dictate(w http.ResponseWriter, r *http.Request) {
	principal, hasPrincipal := Principal(r)
	if hasPrincipal && !data.CanEdit(principal) {
		fail(w, r, domain.E("forbidden", "需要编辑权限才能使用语音识别"))
		return
	}
	if s.Store != nil && !hasPrincipal {
		fail(w, r, domain.E("unauthenticated", "请先登录"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, dictationBodyLimit)
	if err := r.ParseMultipartForm(dictationBodyLimit); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) || err.Error() == "http: request body too large" {
			fail(w, r, domain.E("file_too_large", "这段语音太长了，请说短一些再试"))
			return
		}
		fail(w, r, domain.E("invalid_argument", "没有收到可识别的录音"))
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, _, err := r.FormFile("audio")
	if err != nil {
		fail(w, r, domain.E("invalid_argument", "没有收到可识别的录音"))
		return
	}
	defer file.Close()
	audio, err := io.ReadAll(io.LimitReader(file, dictationBodyLimit+1))
	if err != nil || len(audio) > dictationBodyLimit {
		fail(w, r, domain.E("file_too_large", "这段语音太长了，请说短一些再试"))
		return
	}
	operationID := middleware.GetReqID(r.Context())
	if operationID == "" {
		operationID = domain.ID()
	}
	if s.Store != nil {
		g := s.dictationGateway()
		if err = s.checkDictationModel(r.Context(), g); err != nil {
			fail(w, r, dictateFailure(err))
			return
		}
		quote, quoteErr := pricelist.QuoteCall(pricelist.Call{Modality: "dictation", Model: g.Dictation.Model})
		if quoteErr != nil {
			fail(w, r, domain.E("price_unavailable", "语音识别还没有公开单价，这次不会发给供应商"))
			return
		}
		if err = s.Store.AdmitProvider(r.Context(), principal.WorkspaceID, "dictation", operationID); err != nil {
			fail(w, r, err)
			return
		}
		if err = s.Store.ReserveProvider(r.Context(), principal.WorkspaceID, operationID, quote); err != nil {
			_ = s.Store.EndProvider(r.Context(), principal.WorkspaceID, "dictation", operationID)
			fail(w, r, err)
			return
		}
		var text string
		err = s.checkDictationModel(r.Context(), g)
		if err == nil {
			text, err = g.Dictate(r.Context(), gateway.DictationInput{OperationID: operationID, Data: audio})
		}
		outcome := "settled"
		if err != nil {
			outcome = "held"
			var ge *gateway.Error
			if errors.As(err, &ge) && (ge.Certainty == "not_dispatched" || ge.Certainty == "confirmed_failed") {
				outcome = "released"
			}
		}
		_ = s.Store.FinishProvider(r.Context(), principal.WorkspaceID, operationID, outcome, quote.Credits)
		_ = s.Store.EndProvider(r.Context(), principal.WorkspaceID, "dictation", operationID)
		if err != nil {
			fail(w, r, dictateFailure(err))
			return
		}
		respond(w, 200, domain.Row{"text": text})
		return
	}
	text, err := s.dictationGateway().Dictate(r.Context(), gateway.DictationInput{OperationID: operationID, Data: audio})
	if err != nil {
		fail(w, r, dictateFailure(err))
		return
	}
	respond(w, 200, domain.Row{"text": text})
}

func (s *Server) checkDictationModel(ctx context.Context, g *gateway.Gateway) error {
	rows, err := s.Store.ModelMetadata(ctx)
	if err != nil {
		return &gateway.Error{Code: "MODEL_METADATA_UNAVAILABLE", Message: "语音模型状态暂不可读", Certainty: "not_dispatched"}
	}
	return g.WithModelMetadata(rows).CheckNamedModelAdmission("audio.dictate", g.Dictation.Model)
}

const dictationBodyLimit = 8 << 20
