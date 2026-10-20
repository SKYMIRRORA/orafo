package httpapi

import (
	"encoding/json"
	"net/http"

	"orafo/internal/domain"
	"orafo/internal/harness"
)

func (s *Server) billingQuote(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Items []harness.QuoteItem `json:"items"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	dec.DisallowUnknownFields()
	if dec.Decode(&body) != nil || dec.More() {
		fail(w, r, domain.E("invalid_argument", "报价内容无效"))
		return
	}
	quoted, err := harness.QuotePreview(s.Gateway, body.Items)
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, 200, quoted)
}
