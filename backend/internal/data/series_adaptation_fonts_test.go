package data

import (
	"context"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestSeriesOutputFontProofUsesActualReaderAndRejectsChangedFile(t *testing.T) {
	font := domain.SeriesFontProofV1{FontID: "noto-sans-sc-v1", SHA256: strings.Repeat("f", 64)}
	actual := font
	reads := 0
	ctx := WithSeriesSourceVerifiersV1(context.Background(), nil, func(_ context.Context, id string) (domain.SeriesFontProofV1, error) {
		reads++
		if id != font.FontID {
			t.Fatal(id)
		}
		return actual, nil
	})
	if e := VerifySeriesOutputFontsV1(ctx, []domain.SeriesFontProofV1{font}); e != nil || reads != 1 {
		t.Fatal(e, reads)
	}
	actual.SHA256 = strings.Repeat("e", 64)
	if e := VerifySeriesOutputFontsV1(ctx, []domain.SeriesFontProofV1{font}); e == nil || reads != 2 {
		t.Fatal("changed actual font accepted", reads)
	}
	if e := VerifySeriesOutputFontsV1(context.Background(), []domain.SeriesFontProofV1{font}); e == nil {
		t.Fatal("client hash accepted without actual reader")
	}
}
