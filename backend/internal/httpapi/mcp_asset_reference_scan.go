package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"

	"orafo/internal/domain"
)

func parseMCPAssetReferenceLimits(raw json.RawMessage) (domain.AssetReferenceScanLimits, error) {
	limits := domain.DefaultAssetReferenceScanLimits()
	if len(raw) == 0 {
		return limits, nil
	}
	var input struct {
		Records     *int   `json:"records"`
		Bytes       *int64 `json:"bytes"`
		RecordBytes *int   `json:"recordBytes"`
		References  *int   `json:"references"`
	}
	if err := decodeMCPArguments(raw, &input); err != nil {
		return limits, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return limits, domain.E("invalid_argument", "引用诊断预算必须为对象")
	}
	for key, v := range fields {
		if key != "records" && key != "bytes" && key != "recordBytes" && key != "references" {
			return limits, domain.E("invalid_argument", "引用诊断预算字段名称必须精确匹配")
		}
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return limits, domain.E("invalid_argument", "引用诊断预算不能为 null")
		}
	}
	if input.Records != nil {
		limits.Records = *input.Records
	}
	if input.Bytes != nil {
		limits.Bytes = *input.Bytes
	}
	if input.RecordBytes != nil {
		limits.RecordBytes = *input.RecordBytes
	}
	if input.References != nil {
		limits.References = *input.References
	}
	return limits, limits.Validate()
}

func (s *Server) mcpAssetReferenceScan(r *http.Request, raw json.RawMessage) (any, error) {
	var input struct {
		ProjectID string          `json:"projectId"`
		Limits    json.RawMessage `json:"limits"`
	}
	if err := decodeMCPArguments(raw, &input); err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, domain.E("invalid_argument", "引用诊断参数必须为对象")
	}
	for key := range fields {
		if key != "projectId" && key != "limits" {
			return nil, domain.E("invalid_argument", "引用诊断字段名称必须精确匹配")
		}
	}
	limits, err := parseMCPAssetReferenceLimits(input.Limits)
	if err != nil {
		return nil, err
	}
	result, _, err := s.readAssetReferenceReport(r, input.ProjectID, limits, assetReferenceMCPReportBytes)
	if err != nil {
		return nil, err
	}
	return result, nil
}
