package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"orafo/internal/domain"
)

const assetReferenceHTTPReportBytes = 8 << 20
const assetReferenceMCPReportBytes = 2 << 20

func (s *Server) registerAssetReferenceScan(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "private, no-store")
				next.ServeHTTP(w, r)
			})
		})
		r.Use(s.authenticate)
		r.Get("/projects/{projectID}/asset-reference-scan", s.assetReferenceScan)
	})
}

func parseAssetReferenceScanQuery(raw string) (domain.AssetReferenceScanLimits, error) {
	limits := domain.DefaultAssetReferenceScanLimits()
	v, err := url.ParseQuery(raw)
	if err != nil {
		return limits, domain.E("invalid_argument", "引用诊断参数编码无效")
	}
	for key, values := range v {
		if len(values) != 1 || values[0] == "" {
			return limits, domain.E("invalid_argument", "引用诊断参数不能重复或为空")
		}
		for _, c := range values[0] {
			if c < '0' || c > '9' {
				return limits, domain.E("invalid_argument", "引用诊断预算须为正整数")
			}
		}
		n, err := strconv.ParseInt(values[0], 10, 64)
		if err != nil || n <= 0 {
			return limits, domain.E("invalid_argument", "引用诊断预算无效")
		}
		maximum := domain.DefaultAssetReferenceScanLimits()
		switch key {
		case "records":
			if n > int64(maximum.Records) {
				return limits, domain.E("invalid_argument", "引用诊断记录预算超过上限")
			}
			limits.Records = int(n)
		case "bytes":
			limits.Bytes = n
		case "recordBytes":
			if n > int64(maximum.RecordBytes) {
				return limits, domain.E("invalid_argument", "引用诊断单记录预算超过上限")
			}
			limits.RecordBytes = int(n)
		case "references":
			if n > int64(maximum.References) {
				return limits, domain.E("invalid_argument", "引用诊断引用预算超过上限")
			}
			limits.References = int(n)
		default:
			return limits, domain.E("invalid_argument", "引用诊断包含未知参数")
		}
	}
	return limits, limits.Validate()
}

func assetReferenceReadError(err error) error {
	var de *domain.Error
	if errors.As(err, &de) {
		return err
	}
	return domain.E("asset_reference_scan_unavailable", "引用诊断未能安全完成，请稍后重新检查")
}

func marshalAssetReferenceReport(result domain.AssetReferenceScanResult, maximum int) ([]byte, error) {
	b, err := json.Marshal(result)
	if err != nil {
		return nil, assetReferenceReadError(err)
	}
	if len(b)+1 > maximum {
		return nil, domain.E("asset_reference_response_limit", "引用诊断报告超过本入口上限，请降低扫描预算；未返回部分报告")
	}
	return append(b, '\n'), nil
}

// The database scanner rechecks membership after its read-only MVCC snapshot.
// Reauthenticate immediately before publishing as well: a bearer can be revoked
// or a cookie can switch workspace without changing that membership row.
func (s *Server) readAssetReferenceReport(r *http.Request, project string, limits domain.AssetReferenceScanLimits, maximum int) (domain.AssetReferenceScanResult, []byte, error) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	p, _ := Principal(r)
	result, err := s.Store.AssetReferenceScan(ctx, p, project, limits)
	if err != nil {
		return domain.AssetReferenceScanResult{}, nil, assetReferenceReadError(err)
	}
	b, err := marshalAssetReferenceReport(result, maximum)
	if err != nil {
		return domain.AssetReferenceScanResult{}, nil, err
	}
	ss, ok := Session(r)
	if !ok {
		return domain.AssetReferenceScanResult{}, nil, domain.E("authentication_required", "未登录或会话已过期")
	}
	fresh, err := s.Store.Authenticate(ctx, ss.Token, strings.HasPrefix(r.Header.Get("Authorization"), "Bearer "))
	if err != nil {
		return domain.AssetReferenceScanResult{}, nil, assetReferenceReadError(err)
	}
	if fresh.Principal.UserID != p.UserID || fresh.Principal.WorkspaceID != p.WorkspaceID {
		return domain.AssetReferenceScanResult{}, nil, domain.E("unauthenticated", "引用诊断账户或工作区已变化，请重新检查")
	}
	if fresh.Principal.Role != p.Role || fresh.Principal.TokenScope != p.TokenScope {
		return domain.AssetReferenceScanResult{}, nil, domain.E("forbidden", "引用诊断权限已变化，请重新检查")
	}
	if err = ctx.Err(); err != nil {
		return domain.AssetReferenceScanResult{}, nil, assetReferenceReadError(err)
	}
	return result, b, nil
}

func (s *Server) assetReferenceScan(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength > 0 {
		fail(w, r, domain.E("invalid_argument", "引用诊断 GET 不接受请求体"))
		return
	}
	if r.Body != nil {
		b, err := io.ReadAll(io.LimitReader(r.Body, 1))
		if err != nil || len(b) != 0 {
			fail(w, r, domain.E("invalid_argument", "引用诊断 GET 不接受请求体"))
			return
		}
	}
	limits, err := parseAssetReferenceScanQuery(r.URL.RawQuery)
	if err != nil {
		fail(w, r, err)
		return
	}
	_, body, err := s.readAssetReferenceReport(r, chi.URLParam(r, "projectID"), limits, assetReferenceHTTPReportBytes)
	if err != nil {
		fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
