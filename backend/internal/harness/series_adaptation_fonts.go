package harness

import (
	"context"
	"orafo/internal/domain"
	"sort"
)

type SeriesFontOptionsV1 struct {
	SchemaVersion int                        `json:"schemaVersion"`
	Kind          string                     `json:"kind"`
	Scope         SkillInvocationScopeV1     `json:"scope"`
	Fonts         []domain.SeriesFontProofV1 `json:"fonts"`
}

func (s *SeriesLocal) SeriesOutputFonts(ctx context.Context, scope Scope) (SeriesFontOptionsV1, error) {
	out := SeriesFontOptionsV1{SchemaVersion: 1, Kind: "series-output-fonts", Scope: invocationIdentity(scope), Fonts: []domain.SeriesFontProofV1{}}
	if s == nil || s.Repo == nil || s.Renderer == nil {
		return out, invocationError("SERIES_RENDER_UNAVAILABLE", "本地排版服务暂不可用，尚未固定输出字体")
	}
	if e := readStoryOutlineAuthority(ctx, s.Repo.Pool, scope, false); e != nil {
		return out, e
	}
	profile, e := s.Renderer.Profile(ctx)
	if e != nil {
		return out, e
	}
	for _, font := range profile.Fonts {
		out.Fonts = append(out.Fonts, domain.SeriesFontProofV1{FontID: font.ID, SHA256: font.SHA256})
	}
	sort.Slice(out.Fonts, func(i, j int) bool { return out.Fonts[i].FontID < out.Fonts[j].FontID })
	if e = domain.ValidateSeriesOutputFontsV1(out.Fonts); e != nil {
		return out, e
	}
	// The reader may have taken time loading the real renderer/font files.
	// Recheck current access before exposing even this scoped metadata.
	if e = readStoryOutlineAuthority(ctx, s.Repo.Pool, scope, false); e != nil {
		return SeriesFontOptionsV1{}, e
	}
	return out, nil
}
