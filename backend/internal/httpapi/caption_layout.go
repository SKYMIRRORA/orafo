package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/captionfonts"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"strconv"
)

var captionPreviewSlots = make(chan struct{}, 4)

func (s *Server) registerCaptionLayouts(r chi.Router) {
	r.Get("/projects/{projectID}/captions/capabilities", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		if e := s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID")); e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, domain.Row{"fonts": captionfonts.List(), "defaultStyle": domain.DefaultCaptionStyle(), "maxCharacters": domain.CaptionStyleMaxCharacters, "readingSpeedReminder": domain.CaptionReadingSpeedReminder, "units": "10000 basis points = 100%; font and outline use the shorter output edge", "sizes": []domain.Row{{"width": 1280, "height": 720}, {"width": 720, "height": 1280}, {"width": 1080, "height": 1080}}, "automaticOcclusionDetection": false})
	})
	r.Get("/projects/{projectID}/captions/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.CaptionCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "commandID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Post("/projects/{projectID}/captions/layout-preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		if e := s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID")); e != nil {
			fail(w, r, e)
			return
		}
		if !data.CanEdit(p) {
			fail(w, r, domain.E("forbidden", "只读会话可查看已保存字幕预览"))
			return
		}
		var input struct {
			Text      string     `json:"text"`
			StartTick int64      `json:"startTick"`
			EndTick   int64      `json:"endTick"`
			Style     domain.Row `json:"style"`
			Width     int        `json:"width"`
			Height    int        `json:"height"`
		}
		if e := decode(w, r, &input); e != nil {
			fail(w, r, e)
			return
		}
		st, e := domain.CaptionStyleFrom(input.Style)
		if e != nil {
			fail(w, r, e)
			return
		}
		s.captionLayoutResponse(w, r, input.Text, input.StartTick, input.EndTick, st, input.Width, input.Height)
	})
	r.Get("/projects/{projectID}/captions/{captionID}/layout-preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		snap, e := s.Store.SnapshotBranch(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"))
		if e != nil {
			fail(w, r, e)
			return
		}
		revision, _ := strconv.ParseInt(r.URL.Query().Get("revision"), 10, 64)
		width, _ := strconv.Atoi(r.URL.Query().Get("width"))
		height, _ := strconv.Atoi(r.URL.Query().Get("height"))
		for _, c := range snap.Captions {
			if domain.String(c, "id") == chi.URLParam(r, "captionID") {
				if revision != int64(domain.Number(c, "revision")) {
					fail(w, r, domain.E("revision_conflict", "字幕已更新，请读取服务器最新版本"))
					return
				}
				st, e := domain.CaptionStyleFrom(c["style"])
				if e != nil {
					fail(w, r, e)
					return
				}
				s.captionLayoutResponse(w, r, domain.String(c, "text"), int64(domain.Number(c, "startTick")), int64(domain.Number(c, "endTick")), st, width, height)
				return
			}
		}
		fail(w, r, domain.E("not_found", "此分支中没有这条字幕"))
	})
}
func (s *Server) captionLayoutResponse(w http.ResponseWriter, r *http.Request, text string, start, end int64, st *domain.CaptionStyle, width, height int) {
	select {
	case captionPreviewSlots <- struct{}{}:
		defer func() { <-captionPreviewSlots }()
	default:
		fail(w, r, domain.E("preview_busy", "字幕预览繁忙，请稍后再试"))
		return
	}
	v, e := media.RenderCaptionLayout(r.Context(), text, start, end, st, width, height)
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, v)
}
