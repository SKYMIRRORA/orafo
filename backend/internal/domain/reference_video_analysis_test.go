package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func referenceDomainInput() ReferenceVideoAnalysisRequestV1 {
	id := "11111111-1111-4111-8111-111111111111"
	return ReferenceVideoAnalysisRequestV1{SchemaVersion: 1, Source: ReferenceVideoSourceV1{ActorID: id, WorkspaceID: id, ProjectID: id, BranchID: id, EntityID: id, EntityRevision: 1, TakeID: id, TakeRevision: 1, AssetID: id, SHA256: strings.Repeat("a", 64), Size: 1, MIMEType: "video/mp4"}, Range: ReferenceVideoRangeV1{TimeBase: RenderRational{Numerator: 1, Denominator: 1000}, StartPTS: -100, EndPTS: 1000}, Budget: ReferenceVideoBudgetV1{MaxInputBytes: 100 << 20, MaxFrames: 7200, MaxDecodedPixels: 30000000000, MaxOutputBytes: 64 << 20, MaxSegments: 32, CPUSeconds: 120, WallSeconds: 180}, CutThresholdPPM: 200000, MinimumSegmentTicks: 1}
}
func TestReferenceVideoStrictContract(t *testing.T) {
	in := referenceDomainInput()
	b, _ := json.Marshal(in)
	var got ReferenceVideoAnalysisRequestV1
	if e := json.Unmarshal(b, &got); e != nil {
		t.Fatal(e)
	}
	cases := map[string]string{"duplicate": strings.Replace(string(b), `"schemaVersion":1`, `"schemaVersion":1,"schemaVersion":1`, 1), "unknown": strings.Replace(string(b), `"schemaVersion":1`, `"schemaVersion":1,"url":"https://example.test"`, 1), "nested unknown": strings.Replace(string(b), `"numerator":1`, `"numerator":1,"url":"x"`, 1), "null": strings.Replace(string(b), `"maxFrames":7200`, `"maxFrames":null`, 1), "unsafe pts": strings.Replace(string(b), `"endPTS":1000`, `"endPTS":9007199254740992`, 1), "over pixels": strings.Replace(string(b), `"maxDecodedPixels":30000000000`, `"maxDecodedPixels":30000000001`, 1), "unbound cpu": strings.Replace(string(b), `"cpuSeconds":120`, `"cpuSeconds":0`, 1), "missing": strings.Replace(string(b), `"cutThresholdPPM":200000,`, "", 1)}
	for name, bad := range cases {
		t.Run(name, func(t *testing.T) {
			if e := json.Unmarshal([]byte(bad), &got); e == nil {
				t.Fatal("invalid contract accepted", bad)
			}
		})
	}
}
func TestReferenceVideoManualBoundaryContract(t *testing.T) {
	v := ReferenceVideoBoundariesV1{SchemaVersion: 1, AnalysisDigest: strings.Repeat("a", 64), Boundaries: []int64{-10, 0, 100}, Confirmed: true, Reason: "我指定切点，内容还需逐项核对"}
	if e := v.Validate(); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*ReferenceVideoBoundariesV1){func(x *ReferenceVideoBoundariesV1) { x.Confirmed = false }, func(x *ReferenceVideoBoundariesV1) { x.Reason = " " }, func(x *ReferenceVideoBoundariesV1) { x.Boundaries = []int64{0, 0, 1} }, func(x *ReferenceVideoBoundariesV1) { x.Boundaries = []int64{1, 0} }} {
		x := v
		change(&x)
		if e := x.Validate(); e == nil {
			t.Fatal("invalid manual boundary passed")
		}
	}
}
