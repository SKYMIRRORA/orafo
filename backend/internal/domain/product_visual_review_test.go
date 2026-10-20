package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func productVisualReviewFixture(t *testing.T) (FrozenProductVisualSourceV1, ProductVisualPlanV1, []ProductVisualPackageOutputV1) {
	t.Helper()
	s, input := productVisualDomainFixture()
	d := ProductVisualDetailV1{ID(), ID(), strings.Repeat("d", 64)}
	s.Selection.Variant = &d
	input.Source = s.Selection
	for _, field := range DetailFields("product", "productVariant") {
		knowledge := "unknown"
		if field.Key == "packagingText" {
			knowledge = "none"
		}
		s.Facts = append(s.Facts, ProductVisualFactV1{Key: "productVariant." + field.Key, DocumentID: d.DocumentID, VersionID: d.VersionID, ContentHash: d.ContentHash, Field: field.Key, Knowledge: knowledge, SourceNature: "recorded", SourceNote: "作者核对原资料：没有包装文字", ConfirmationID: ID()})
	}
	s.Digest = ProductVisualSourceDigest(s)
	plan, e := CompileProductVisualPlanV1(s, input)
	if e != nil {
		t.Fatal(e)
	}
	invocation := ID()
	background := ProductVisualCandidateV1{ID(), 1, ID(), ID(), ID(), ID(), strings.Repeat("e", 64), 100, 1024, 1024}
	var items []ProductVisualPackageOutputV1
	for _, size := range plan.Outputs {
		pin := ProductVisualOutputPinV1{InvocationID: invocation, Size: size.Size, SourceDigest: s.Digest, PlanDigest: plan.Digest, Background: background, Design: ProductVisualEntityV1{ID(), 1}, RenderID: ID(), RenderInputDigest: strings.Repeat("f", 64), RenderProfileDigest: strings.Repeat("0", 64), PNG: ProductVisualCandidateV1{ID(), 1, ID(), ID(), ID(), ID(), strings.Repeat("1", 64), 200, size.Width, size.Height}}
		review := ProductVisualReviewV1{SchemaVersion: 1, ID: ID(), ReviewerID: s.Scope.ActorID, Output: pin, Decision: "accepted", ComparedOriginal: true, Checks: []ProductVisualHumanCheckV1{}}
		for _, required := range ProductVisualRequiredChecksV1(s, plan) {
			check := ProductVisualHumanCheckV1{Key: required.Key, State: "pass", Visibility: "visible", Reason: "与原件逐项对照，没有观察到改动"}
			if required.Basis == "no-copy" || required.Basis == "no-brand" {
				check.State = "not_applicable"
				check.Visibility = "not_visual"
				check.Reason = "这次计划没有选择此项"
			}
			if required.Basis == "confirmed-packaging-fact" {
				check.State = "not_applicable"
				check.Visibility = "not_visible"
				check.Reason = "已核对指定原图，没有包装文字"
			}
			review.Checks = append(review.Checks, check)
		}
		items = append(items, ProductVisualPackageOutputV1{Path: "png/" + size.Size + ".png", Output: pin, Review: review})
	}
	return s, plan, items
}

func TestProductVisualReviewCompletePinsAndHumanChoices(t *testing.T) {
	s, p, items := productVisualReviewFixture(t)
	for _, item := range items {
		if e := ValidateProductVisualReviewV1(s, p, item.Output, item.Review); e != nil {
			t.Fatal(e)
		}
	}
	for _, name := range []string{"unchecked-original", "missing-row", "duplicate-row", "new-png", "new-design", "new-profile", "new-background", "unknown-row", "not-visible-pass", "skip-visible-original", "missing-reason", "unresolved"} {
		t.Run(name, func(t *testing.T) {
			s, p, items := productVisualReviewFixture(t)
			current := items[0].Output
			review := items[0].Review
			switch name {
			case "unchecked-original":
				review.ComparedOriginal = false
			case "missing-row":
				review.Checks = review.Checks[1:]
			case "duplicate-row":
				review.Checks[1] = review.Checks[0]
			case "new-png":
				current.PNG.SHA256 = strings.Repeat("2", 64)
			case "new-design":
				current.Design.Revision++
			case "new-profile":
				current.RenderProfileDigest = strings.Repeat("3", 64)
			case "new-background":
				current.Background.Generation++
			case "unknown-row":
				review.Checks[0].Key = "machine-consistency"
			case "not-visible-pass":
				review.Checks[0].Visibility = "not_visible"
			case "skip-visible-original":
				review.Checks[0].State = "not_applicable"
			case "missing-reason":
				review.Checks[0].Reason = " "
			case "unresolved":
				review.Checks[0].State = "unknown"
			}
			if e := ValidateProductVisualReviewV1(s, p, current, review); e == nil {
				t.Fatal("invalid review accepted")
			}
		})
	}
}

func TestProductVisualReviewUnknownPackagingCannotBeInferred(t *testing.T) {
	s, p, items := productVisualReviewFixture(t)
	for i := range s.Facts {
		if s.Facts[i].Field == "packagingText" {
			s.Facts[i].Knowledge = "unknown"
		}
	}
	s.Digest = ProductVisualSourceDigest(s)
	p, e := CompileProductVisualPlanV1(s, p.Input)
	if e != nil {
		t.Fatal(e)
	}
	item := items[0]
	item.Output.SourceDigest = s.Digest
	item.Output.PlanDigest = p.Digest
	item.Review.Output = item.Output
	for _, state := range []string{"pass", "not_applicable", "unknown"} {
		for i := range item.Review.Checks {
			if item.Review.Checks[i].Key == "product.packagingText" {
				item.Review.Checks[i].State = state
			}
		}
		if e := ValidateProductVisualReviewV1(s, p, item.Output, item.Review); e == nil {
			t.Fatalf("accepted unknown packaging via %s", state)
		}
	}
	item.Review.Decision = "rejected"
	if e := ValidateProductVisualReviewV1(s, p, item.Output, item.Review); e != nil {
		t.Fatal("honest unknown rejection must persist", e)
	}
}

func TestProductVisualReviewNonVisualFactRecordsLimitation(t *testing.T) {
	s, p, items := productVisualReviewFixture(t)
	s.Facts[0].Knowledge = "known"
	s.Facts[0].Value = "作者资料中的非视觉信息"
	s.Digest = ProductVisualSourceDigest(s)
	p, e := CompileProductVisualPlanV1(s, p.Input)
	if e != nil {
		t.Fatal(e)
	}
	item := items[0]
	item.Output.SourceDigest = s.Digest
	item.Output.PlanDigest = p.Digest
	item.Review.Output = item.Output
	item.Review.Checks = append(item.Review.Checks, ProductVisualHumanCheckV1{Key: "product.fact." + s.Facts[0].Key, State: "not_applicable", Visibility: "not_visual", Reason: "只能追溯作者资料，图片不能认证这项事实"})
	if e := ValidateProductVisualReviewV1(s, p, item.Output, item.Review); e != nil {
		t.Fatal(e)
	}
	item.Review.Checks[len(item.Review.Checks)-1].State = "pass"
	if e := ValidateProductVisualReviewV1(s, p, item.Output, item.Review); e == nil {
		t.Fatal("nonvisual author assertion became image-verified fact")
	}
}

func TestProductVisualReviewStrictWireCanonicalRoundTrip(t *testing.T) {
	_, _, items := productVisualReviewFixture(t)
	v := items[0].Review
	v.Checks[0].Reason = "中文 <>&\n逐项核对"
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(b), `\u003c\u003e\u0026\n`) {
		t.Fatal("canonical escapes changed")
	}
	var got ProductVisualReviewV1
	if e = json.Unmarshal(b, &got); e != nil || !reflect.DeepEqual(got, v) {
		t.Fatal(e)
	}
	for _, bad := range []string{strings.Replace(string(b), `"schemaVersion":1`, `"schemaVersion":1,"schemaVersion":1`, 1), strings.Replace(string(b), `"checks":[`, `"checks":[{"key":"extra"},`, 1), strings.Replace(string(b), `"comparedOriginal":true`, `"comparedOriginal":null`, 1), strings.Replace(string(b), `"background":{`, `"background":{"providerVerified":true,`, 1)} {
		if e = json.Unmarshal([]byte(bad), &got); e == nil {
			t.Fatal("invalid wire accepted")
		}
	}
}

func TestProductVisualPackageRequiresEachActualReviewedSize(t *testing.T) {
	s, p, items := productVisualReviewFixture(t)
	archive := ProductVisualArchivePinV1{strings.Repeat("a", 64), 4321, strings.Repeat("b", 64)}
	id, invocation := ID(), items[0].Output.InvocationID
	v, e := BuildProductVisualPackageManifestV1(id, "陶瓷杯主图", "1.0.0", invocation, s, p, items[0].Output.Background, items, archive)
	if e != nil {
		t.Fatal(e)
	}
	if len(v.Outputs) != 3 || v.SourcePath != "source.orafo.zip" || v.Digest != ProductVisualPackageDigest(v) {
		t.Fatal("incomplete manifest")
	}
	reversed := []ProductVisualPackageOutputV1{items[2], items[0], items[1]}
	again, e := BuildProductVisualPackageManifestV1(id, v.Name, v.Version, invocation, s, p, items[0].Output.Background, reversed, archive)
	if e != nil || !reflect.DeepEqual(v, again) {
		t.Fatal("package ordering must follow frozen plan", e)
	}
	for _, name := range []string{"missing-size", "duplicate-size", "rejected", "stale-review", "duplicate-asset", "different-background", "path-traversal", "wrong-dimensions", "no-source-bytes"} {
		t.Run(name, func(t *testing.T) {
			s, p, items := productVisualReviewFixture(t)
			a := archive
			switch name {
			case "missing-size":
				items = items[:2]
			case "duplicate-size":
				items[1] = items[0]
			case "rejected":
				items[1].Review.Decision = "rejected"
			case "stale-review":
				items[1].Output.Design.Revision++
			case "duplicate-asset":
				items[1].Output.PNG.AssetID = items[0].Output.PNG.AssetID
				items[1].Review.Output = items[1].Output
			case "different-background":
				items[1].Output.Background.Generation++
				items[1].Review.Output = items[1].Output
			case "path-traversal":
				items[1].Path = "../source.png"
			case "wrong-dimensions":
				items[1].Output.PNG.Height = 1080
				items[1].Review.Output = items[1].Output
			case "no-source-bytes":
				a.Bytes = 0
			}
			if _, e := BuildProductVisualPackageManifestV1(ID(), "商品图", "1.0.0", items[0].Output.InvocationID, s, p, items[0].Output.Background, items, a); e == nil {
				t.Fatal("incomplete package accepted")
			}
		})
	}
}
