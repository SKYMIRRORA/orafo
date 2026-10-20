package domain

import (
	"encoding/json"
	"reflect"
	"testing"
)

func seriesUnit(text string) SeriesTextUnitV1 {
	return SeriesTextUnitV1{ID: ID(), Revision: 1, Text: text, TextSHA256: ScriptHash(text)}
}
func seriesRef(v SeriesTextUnitV1) SeriesUnitRefV1 {
	return SeriesUnitRefV1{v.ID, v.Revision, v.TextSHA256}
}
func TestSeriesAdaptationManyToManyAlignmentSelectiveInvalidation(t *testing.T) {
	a, b := seriesUnit("雨后，来读一会儿。"), seriesUnit("营业至晚上九点。")
	x, y, z := seriesUnit("A quiet stop after the rain."), seriesUnit("Come in and read awhile."), seriesUnit("Open until nine in the evening.")
	s, target := []SeriesTextUnitV1{a, b}, []SeriesTextUnitV1{x, y, z}
	links := []SeriesAlignmentLinkV1{{ID(), []SeriesUnitRefV1{seriesRef(a)}, []SeriesUnitRefV1{seriesRef(x), seriesRef(y)}, true}, {ID(), []SeriesUnitRefV1{seriesRef(b)}, []SeriesUnitRefV1{seriesRef(z)}, true}}
	before, _ := json.Marshal(links)
	good, e := CheckSeriesAlignmentV1(s, target, links)
	if e != nil || !good.Ready {
		t.Fatal(good, e)
	}
	s[0].Revision++
	s[0].Text = "雨后，进来读一会儿。"
	s[0].TextSHA256 = ScriptHash(s[0].Text)
	changed, e := CheckSeriesAlignmentV1(s, target, links)
	if e != nil || changed.Ready || !reflect.DeepEqual(changed.NeedsReview, []string{links[0].ID}) || len(changed.UnmappedTargets) != 0 || changed.Digest == good.Digest {
		t.Fatal(changed, e)
	}
	after, _ := json.Marshal(links)
	if string(before) != string(after) {
		t.Fatal("old accepted correspondence mutated")
	}
	links[0].Source = []SeriesUnitRefV1{seriesRef(s[0])}
	links[0].MeaningConfirmed = false
	bad, e := CheckSeriesAlignmentV1(s, target, links)
	if e != nil || bad.Ready {
		t.Fatal("fresh text silently borrowed old acceptance", bad, e)
	}
}
func TestSeriesAdaptationAlignmentMissingExtraDuplicateAndRevisedTarget(t *testing.T) {
	a, b, x := seriesUnit("第一句。"), seriesUnit("第二句。"), seriesUnit("The two ideas are combined.")
	s, target := []SeriesTextUnitV1{a, b}, []SeriesTextUnitV1{x}
	links := []SeriesAlignmentLinkV1{{ID(), []SeriesUnitRefV1{seriesRef(a), seriesRef(b)}, []SeriesUnitRefV1{seriesRef(x)}, true}}
	c, e := CheckSeriesAlignmentV1(s, target, links)
	if e != nil || !c.Ready {
		t.Fatal(c, e)
	}
	more := append(target, seriesUnit("Unmapped addition"))
	c, e = CheckSeriesAlignmentV1(s, more, links)
	if e != nil || c.Ready || len(c.UnmappedTargets) != 1 {
		t.Fatal(c, e)
	}
	dup := append(append([]SeriesAlignmentLinkV1{}, links...), SeriesAlignmentLinkV1{ID(), []SeriesUnitRefV1{seriesRef(a)}, []SeriesUnitRefV1{seriesRef(x)}, true})
	if _, e = CheckSeriesAlignmentV1(s, target, dup); e == nil {
		t.Fatal("same target accepted twice")
	}
	changed := append([]SeriesTextUnitV1{}, target...)
	changed[0].Revision++
	changed[0].Text = "Changed translation"
	changed[0].TextSHA256 = ScriptHash(changed[0].Text)
	c, e = CheckSeriesAlignmentV1(s, changed, links)
	if e != nil || c.Ready || len(c.NeedsReview) != 1 {
		t.Fatal(c, e)
	}
}
