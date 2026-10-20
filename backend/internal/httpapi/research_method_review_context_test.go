package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"testing"
)

func assertResearchHTTPReviewContext(t *testing.T, p harness.ResearchMethodProjectionV1) {
	t.Helper()
	c := p.ReviewContext
	r := p.Record
	if c == nil || c.Scope != p.Scope || c.InvocationID != r.InvocationID || c.Revision != r.Revision || c.SourcesDigest != r.CurrentPlan.SourcesDigest || c.WorkingDigest != r.WorkingDigest {
		t.Fatal("review context scope/current snapshot not fixed", c)
	}
	if len(r.Working.Claims) == 0 {
		if c.ClaimsCheck != nil || c.ClaimsState != "absent" {
			t.Fatal("empty claim set cannot imply checked")
		}
	} else {
		want, e := domain.CheckResearchMethodClaimsV1(r.Working.Claims, r.Working.ClaimReviews, r.CurrentPlan.Sources, r.CurrentPlan.Input.NoSources)
		if e != nil || !reflect.DeepEqual(c.ClaimsCheck, &want) || c.ClaimsState != "current" {
			t.Fatal("context did not use actual current sources and reviews", e, c)
		}
	}
	if r.Working.Outline == nil && c.OutlineDigest != "" || r.Working.Outline != nil && c.OutlineDigest != domain.ResearchMethodOutlineDigestV1(*r.Working.Outline) {
		t.Fatal("outline digest not original current bytes")
	}
	if r.Working.Draft == nil && c.DraftDigest != "" || r.Working.Draft != nil && c.DraftDigest != domain.ResearchMethodDraftDigestV1(*r.Working.Draft) {
		t.Fatal("draft digest not original current bytes")
	}
	if len(c.TranslationDigests) != len(r.Working.Translations) {
		t.Fatal("translation digest set differs")
	}
	for _, v := range r.Working.Translations {
		if c.TranslationDigests[v.Kind] != domain.ResearchMethodTranslationDigestV1(v) {
			t.Fatal("translation bytes changed")
		}
	}
}
