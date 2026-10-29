package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"orafo/internal/domain"
)

func parseWaveformRequest(assetID, raw string) (domain.WaveformRequest, error) {
	r := domain.WaveformRequest{Source: domain.WaveformSource{AssetID: assetID}, Level: 8, BinCount: 2048}
	q, e := url.ParseQuery(raw)
	if e != nil {
		return r, domain.E("invalid_waveform_request", "波形查询参数无效")
	}
	for k, v := range q {
		if len(v) != 1 || v[0] == "" {
			return r, domain.E("invalid_waveform_request", "波形参数不能重复或为空")
		}
		switch k {
		case "sha256", "size", "streamIndex", "level", "startBin", "binCount":
		default:
			return r, domain.E("invalid_waveform_request", "波形请求包含未知参数")
		}
	}
	r.Source.SHA256 = q.Get("sha256")
	parse := func(name string, required bool, defaultValue int64) (int64, error) {
		v := q.Get(name)
		if v == "" && !required {
			return defaultValue, nil
		}
		if v == "" || strings.Trim(v, "0123456789") != "" {
			return 0, domain.E("invalid_waveform_request", "波形参数必须为非负整数")
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return 0, domain.E("invalid_waveform_request", "波形整数参数超出范围")
		}
		return n, nil
	}
	r.Source.Size, e = parse("size", true, 0)
	if e != nil {
		return r, e
	}
	for _, field := range []struct {
		name     string
		target   *int
		fallback int64
	}{{"level", &r.Level, 8}, {"startBin", &r.StartBin, 0}, {"binCount", &r.BinCount, 2048}} {
		v, err := parse(field.name, false, field.fallback)
		if err != nil {
			return r, err
		}
		if v > 2147483647 {
			return r, domain.E("invalid_waveform_request", "波形整数参数超出范围")
		}
		*field.target = int(v)
	}
	if q.Has("streamIndex") {
		v, err := parse("streamIndex", true, 0)
		if err != nil {
			return r, err
		}
		if v > 63 {
			return r, domain.E("invalid_waveform_request", "波形音轨索引超出范围")
		}
		n := int(v)
		r.StreamIndex = &n
	}
	return r, r.Validate()
}
func (s *Server) assetWaveform(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	q, e := parseWaveformRequest(chi.URLParam(r, "assetID"), r.URL.RawQuery)
	if e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	session, ok := Session(r)
	if !ok {
		fail(w, r, domain.E("authentication_required", "未登录或会话已过期"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	v, e := s.Waveforms.Read(ctx, p, q)
	if e == nil {
		// Session/token revocation is checked again after potentially slow decode.
		fresh, err := s.Store.Authenticate(ctx, session.Token, strings.HasPrefix(r.Header.Get("Authorization"), "Bearer "))
		if err != nil {
			e = err
		} else if fresh.Principal.UserID != p.UserID || fresh.Principal.WorkspaceID != p.WorkspaceID {
			e = domain.E("unauthenticated", "登录账户已变化，请重新读取波形")
		}
	}
	if e != nil {
		if errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded) {
			e = domain.E("waveform_unavailable", "波形读取已取消或超时，可重新读取")
		}
		if de, ok := e.(*domain.Error); ok && de.Code == "waveform_busy" {
			w.Header().Set("Retry-After", "1")
		}
		fail(w, r, e)
		return
	}
	respond(w, http.StatusOK, v)
}
