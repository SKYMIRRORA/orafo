package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
)

type AudioDeliveryDiagnostic struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	UsageID  string `json:"usageId,omitempty"`
}
type AudioDeliveryLimits struct {
	MaxProgramDurationTick int64 `json:"maxProgramDurationTick"`
	MaxMediaUsages         int   `json:"maxMediaUsages"`
	MaxSourceBytes         int64 `json:"maxSourceBytes"`
	MaxOutputBytes         int64 `json:"maxOutputBytes"`
	Timebase               int64 `json:"timebase"`
}
type AudioDeliveryPlanResponse struct {
	Kind          string                    `json:"kind"`
	SchemaVersion int                       `json:"schemaVersion"`
	Scope         domain.RenderReadScope    `json:"scope"`
	CheckedAt     string                    `json:"checkedAt"`
	Plan          domain.AudioRenderPlanV1  `json:"plan"`
	Access        []domain.RenderAccess     `json:"access"`
	Limits        AudioDeliveryLimits       `json:"limits"`
	Diagnostics   []AudioDeliveryDiagnostic `json:"diagnostics"`
}

func (s *Server) registerAudioDelivery(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "private, no-store")
				next.ServeHTTP(w, r)
			})
		})
		r.Use(s.authenticate)
		r.Get("/projects/{projectID}/audio-render-plan", s.readAudioDeliveryPlan)
		r.Post("/projects/{projectID}/audio-renders", s.createAudioDelivery)
		r.Get("/projects/{projectID}/audio-renders/{exportID}", s.readAudioDelivery)
		r.Post("/projects/{projectID}/audio-renders/{exportID}/cancel", s.cancelAudioDelivery)
	})
}
func audioDeliveryQuery(r *http.Request) (url.Values, error) {
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		return nil, domain.E("invalid_argument", "音频计划查询编码无效")
	}
	for k, v := range q {
		if len(v) != 1 || (k != "branchId" && k != "projectRevision" && k != "branchHeadRevision" && k != "timelineRevision") {
			return nil, domain.E("invalid_argument", "音频计划查询参数未知或重复")
		}
	}
	if !data.ValidAudioDeliveryID(q.Get("branchId")) {
		return nil, domain.E("invalid_argument", "音频计划须指定固定方案")
	}
	return q, nil
}
func (s *Server) readAudioDeliveryPlan(w http.ResponseWriter, r *http.Request) {
	q, e := audioDeliveryQuery(r)
	if e != nil {
		s.failAudioDelivery(w, r, e)
		return
	}
	project := chi.URLParam(r, "projectID")
	if !data.ValidAudioDeliveryID(project) {
		fail(w, r, domain.E("invalid_argument", "项目身份无效"))
		return
	}
	expected := map[string]int64{}
	for _, key := range []string{"projectRevision", "branchHeadRevision", "timelineRevision"} {
		if q.Has(key) {
			v, er := strconv.ParseInt(q.Get(key), 10, 64)
			if er != nil || v < 1 || v > 9007199254740991 {
				fail(w, r, domain.E("invalid_argument", "音频计划修订无效"))
				return
			}
			expected[key] = v
		}
	}
	p, _ := Principal(r)
	ctx, done := context.WithTimeout(r.Context(), 20*time.Second)
	defer done()
	_, plan, e := s.AudioDeliveryCompiler(ctx, p, project, q.Get("branchId"))
	if e != nil {
		fail(w, r, renderPlanReadError(e))
		return
	}
	for key, v := range map[string]int64{"projectRevision": plan.Scope.ProjectRevision, "branchHeadRevision": plan.Scope.BranchHeadRevision, "timelineRevision": plan.Scope.TimelineRevision} {
		if want, ok := expected[key]; ok && want != v {
			fail(w, r, domain.E("audio_render_changed", "作品修订已变化，未返回另一份音频计划"))
			return
		}
	}
	if e = s.projectCreationAuthCurrent(r, p); e != nil {
		s.failAudioDelivery(w, r, e)
		return
	}
	diagnostics := []AudioDeliveryDiagnostic{}
	for _, x := range plan.Exclusions {
		message := "此片段仅提供画面，未加入声音混音"
		if x.Reason == "visual-placeholder" {
			message = "此画面占位保留节目时长，不产生声音"
		}
		diagnostics = append(diagnostics, AudioDeliveryDiagnostic{Code: x.Reason, Severity: "info", Message: message, UsageID: x.UsageID})
	}
	allSilent := len(plan.Audio.Contributors) > 0
	for _, c := range plan.Audio.Contributors {
		allSilent = allSilent && (c.Muted || c.GainLinear == 0)
	}
	if allSilent {
		diagnostics = append(diagnostics, AudioDeliveryDiagnostic{Code: "all-contributors-muted", Severity: "warning", Message: "所有已绑定声音均已静音或增益为零，成品将保留节目长度并输出静音"})
	}
	access := []domain.RenderAccess{}
	for _, src := range plan.Sources {
		access = append(access, domain.RenderAccess{AssetID: src.AssetID, URL: "/api/v1/assets/" + src.AssetID + "/file"})
	}
	respond(w, 200, AudioDeliveryPlanResponse{Kind: domain.AudioRenderKindV1, SchemaVersion: 1, Scope: domain.RenderReadScope{WorkspaceID: p.WorkspaceID, UserID: p.UserID}, CheckedAt: time.Now().UTC().Format(time.RFC3339Nano), Plan: plan, Access: access, Limits: AudioDeliveryLimits{MaxProgramDurationTick: 3600000, MaxMediaUsages: 150, MaxSourceBytes: 4 << 30, MaxOutputBytes: 1 << 30, Timebase: 1000}, Diagnostics: diagnostics})
}

// Check token structure before decoding: JSON duplicate keys otherwise silently
// replace an earlier actor/target identity. Depth is bounded with the raw body.
func uniqueAudioJSON(d *json.Decoder, depth int) error {
	if depth > 8 {
		return domain.E("invalid_argument", "音频请求嵌套过深")
	}
	token, e := d.Token()
	if e != nil {
		return e
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		keys := map[string]bool{}
		for d.More() {
			key, e := d.Token()
			if e != nil {
				return e
			}
			s, ok := key.(string)
			if !ok || keys[s] {
				return domain.E("invalid_argument", "音频请求不接受重复字段")
			}
			keys[s] = true
			if e = uniqueAudioJSON(d, depth+1); e != nil {
				return e
			}
		}
	case '[':
		for d.More() {
			if e = uniqueAudioJSON(d, depth+1); e != nil {
				return e
			}
		}
	default:
		return domain.E("invalid_argument", "音频请求 JSON 无效")
	}
	_, e = d.Token()
	return e
}
func decodeAudioDelivery(w http.ResponseWriter, r *http.Request, out any, required []string, targets bool) error {
	if r.URL.RawQuery != "" {
		return domain.E("invalid_argument", "音频请求参数须放在正文")
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	if e != nil || !utf8.Valid(raw) {
		return domain.E("invalid_argument", "音频请求须为不超过 16 KiB 的 UTF-8 JSON")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if e = uniqueAudioJSON(d, 0); e != nil {
		return domain.E("invalid_argument", "音频请求包含无效或重复字段")
	}
	if _, e = d.Token(); e != io.EOF {
		return domain.E("invalid_argument", "音频请求只能包含一个 JSON 对象")
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return domain.E("invalid_argument", "音频请求必须为对象")
	}
	for _, key := range required {
		v, ok := fields[key]
		if !ok || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return domain.E("invalid_argument", "音频请求缺少固定字段："+key)
		}
	}
	allowed := map[string]bool{}
	for _, key := range required {
		allowed[key] = true
	}
	if targets {
		allowed["targetSource"] = true
	}
	for key := range fields {
		// encoding/json accepts case-insensitive aliases. A saved identity must
		// have one exact spelling, so aliases cannot overwrite a required key.
		if !allowed[key] {
			return domain.E("invalid_argument", "音频请求包含未知或大小写不准确的字段")
		}
	}
	if ref, ok := fields["targetSource"]; ok {
		var source map[string]json.RawMessage
		if bytes.Equal(bytes.TrimSpace(ref), []byte("null")) || json.Unmarshal(ref, &source) != nil || len(source) != 4 {
			return domain.E("invalid_argument", "简报目标来源须完整指定或省略")
		}
		for _, key := range []string{"kind", "briefId", "briefRevision", "requirementId"} {
			if v, present := source[key]; !present || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
				return domain.E("invalid_argument", "简报目标来源字段缺失")
			}
		}
	}
	if targets {
		var tf map[string]json.RawMessage
		if json.Unmarshal(fields["targets"], &tf) != nil || tf == nil || len(tf) != 3 {
			return domain.E("invalid_argument", "目标须包含三个明确数值或 null")
		}
		for _, key := range []string{"integratedLufs", "toleranceLu", "maxTruePeakDbtp"} {
			if _, ok := tf[key]; !ok {
				return domain.E("invalid_argument", "音频目标字段缺失")
			}
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if e = decoder.Decode(out); e != nil {
		return domain.E("invalid_argument", "音频请求字段类型无效或包含未知字段")
	}
	return nil
}
func (s *Server) createAudioDelivery(w http.ResponseWriter, r *http.Request) {
	var body data.AudioDeliveryRequest
	required := []string{"id", "actorId", "workspaceId", "branchId", "expectedPlanDigest", "expectedProfileDigest", "projectRevision", "branchHeadRevision", "timelineRevision", "targets"}
	if e := decodeAudioDelivery(w, r, &body, required, true); e != nil {
		s.failAudioDelivery(w, r, e)
		return
	}
	p, _ := Principal(r)
	if !data.CanEdit(p) {
		fail(w, r, domain.E("forbidden", "创建音频成品需要编辑权限"))
		return
	}
	if e := data.ValidateAudioDeliveryRequest(p, body); e != nil {
		s.failAudioDelivery(w, r, e)
		return
	}
	project := chi.URLParam(r, "projectID")
	if !data.ValidAudioDeliveryID(project) {
		fail(w, r, domain.E("invalid_argument", "项目身份无效"))
		return
	}
	ctx, done := context.WithTimeout(r.Context(), 25*time.Second)
	defer done()
	prior, e := s.Store.FindAudioDeliveryRequest(ctx, p, project, body)
	if e != nil {
		s.failAudioDelivery(w, r, e)
		return
	}
	if prior != nil {
		if e = s.projectCreationAuthCurrent(r, p); e != nil {
			s.failAudioDelivery(w, r, e)
			return
		}
		respond(w, 202, prior)
		return
	}
	if s.AudioDeliveryReady == nil {
		fail(w, r, domain.E("capability_unavailable", "音频成品任务服务尚未就绪"))
		return
	}
	if e = s.AudioDeliveryReady(ctx); e != nil {
		s.failAudioDelivery(w, r, e)
		return
	}
	reject := func(cause error) {
		prior, failure := s.Store.RejectAudioDelivery(ctx, p, project, body, cause)
		if auth := s.projectCreationAuthCurrent(r, p); auth != nil {
			fail(w, r, auth)
			return
		}
		if failure != nil {
			fail(w, r, failure)
			return
		}
		respond(w, 202, prior)
	}
	snap, plan, e := s.AudioDeliveryCompiler(ctx, p, project, body.BranchID)
	if e != nil {
		reject(renderPlanReadError(e))
		return
	}
	if e = media.ValidateAudioRenderSnapshotV1(snap, plan); e != nil {
		reject(e)
		return
	}
	accepted, e := s.Store.AcceptAudioDelivery(ctx, p, snap, plan, body)
	if e != nil {
		reject(e)
		return
	}
	if e = s.projectCreationAuthCurrent(r, p); e != nil {
		s.failAudioDelivery(w, r, e)
		return
	}
	respond(w, 202, accepted)
}
func (s *Server) readAudioDelivery(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		fail(w, r, domain.E("invalid_argument", "音频记录读取不接受查询参数"))
		return
	}
	p, _ := Principal(r)
	ctx, done := context.WithTimeout(r.Context(), 5*time.Second)
	defer done()
	v, e := s.Store.AudioDelivery(ctx, p, chi.URLParam(r, "projectID"), chi.URLParam(r, "exportID"))
	if e != nil {
		s.failAudioDelivery(w, r, e)
		return
	}
	if e = s.projectCreationAuthCurrent(r, p); e != nil {
		s.failAudioDelivery(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) cancelAudioDelivery(w http.ResponseWriter, r *http.Request) {
	var body data.AudioDeliveryCancelRequest
	if e := decodeAudioDelivery(w, r, &body, []string{"actorId", "workspaceId", "expectedPlanDigest"}, false); e != nil {
		s.failAudioDelivery(w, r, e)
		return
	}
	p, _ := Principal(r)
	v, e := s.Store.CancelAudioDelivery(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "exportID"), body)
	if e != nil {
		s.failAudioDelivery(w, r, e)
		return
	}
	if e = s.projectCreationAuthCurrent(r, p); e != nil {
		s.failAudioDelivery(w, r, e)
		return
	}
	respond(w, 200, v)
}

func (s *Server) failAudioDelivery(w http.ResponseWriter, r *http.Request, err error) {
	var de *domain.Error
	if errors.As(err, &de) && de.Code == "audio_render_rejected" {
		p, _ := Principal(r)
		if auth := s.projectCreationAuthCurrent(r, p); auth != nil {
			fail(w, r, auth)
			return
		}
	}
	fail(w, r, err)
}
