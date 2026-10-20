package data

import (
	"context"
	"orafo/internal/domain"
	"reflect"
)

// This accepts only the author's explicit output selection and proves every
// hash using the server's existing font reader. It never modifies the master.
func VerifySeriesOutputFontsV1(ctx context.Context, fonts []domain.SeriesFontProofV1) error {
	if e := domain.ValidateSeriesOutputFontsV1(fonts); e != nil {
		return e
	}
	if len(fonts) == 0 {
		return nil
	}
	wants := map[string]string{}
	for _, f := range fonts {
		wants[f.FontID] = f.SHA256
	}
	actual, e := seriesFreezeFonts(ctx, wants)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(actual, fonts) {
		return domain.E("series_source_unavailable", "所选输出字体与实际文件不同")
	}
	return nil
}
