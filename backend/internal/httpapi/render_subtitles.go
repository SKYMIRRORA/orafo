package httpapi

import (
	"fmt"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"net/url"
	"orafo/internal/domain"
)

func (s *Server) fixedRenderSubtitles(w http.ResponseWriter, r *http.Request) {
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		fail(w, r, domain.E("invalid_argument", "固定字幕查询无效"))
		return
	}
	for key, values := range q {
		if len(values) != 1 || key != "branchId" && key != "expectedPlanDigest" {
			fail(w, r, domain.E("invalid_argument", "固定字幕不接受未知或重复查询"))
			return
		}
	}
	p, _ := Principal(r)
	snap, e := s.Store.FixedRenderSubtitleSnapshot(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "exportID"), q.Get("branchId"), q.Get("expectedPlanDigest"))
	if e != nil {
		fail(w, r, e)
		return
	}
	body := Captions(snap.Captions, "srt")
	if e = s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID")); e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="subtitles.srt"`)
	w.Header().Set("X-Subtitle-Cue-Count", fmt.Sprint(len(snap.Captions)))
	w.Header().Set("X-Render-Plan-Digest", q.Get("expectedPlanDigest"))
	io.WriteString(w, body)
}
