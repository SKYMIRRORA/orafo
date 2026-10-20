package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
)

func (s *Server) ConfigureSeriesAdaptationMethods() error {
	if s.DomainMethods == nil || s.Media == nil {
		return domain.E("dependency_unavailable", "原制作与媒体服务尚未配置")
	}
	a := &harness.Activities{Repo: s.DomainMethods.Repo, ProductVisualLocal: s.ProductVisualMethods}
	if e := a.ConfigureSeriesAdaptationRuntime(s.Store, s.Assets, s.Media); e != nil {
		return e
	}
	s.SeriesLocal = a.SeriesLocal
	s.SeriesLocal.SourceArchiveBuilder = s.buildArchiveFile
	s.SeriesLocal.FrameSourceArchiveBuilder = s.buildSeriesFrameArchive
	return nil
}
