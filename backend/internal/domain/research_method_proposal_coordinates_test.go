package domain

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestResearchProposalSectionCandidateCoordinatesRemainStrict(t *testing.T) {
	for _, bad := range []string{"valid", "section-as-block", "source-offset", "utf16", "unselected-omission", "used-and-omitted", "missing", "approval"} {
		t.Run(bad, func(t *testing.T) {
			p, w, in := researchSectionFixture(t)
			req := ResearchMethodModelRequestV1{Action: in.Action, SessionID: ID(), Stage: "section", SectionID: in.SectionID, Instruction: "只写所选章节", WorkingDigest: ResearchMethodWorkingStateDigestV1(w)}
			id := ID()
			v := ResearchMethodProposalV1{SchemaVersion: 1, Stage: "section", Section: &ResearchMethodSectionProposalV1{Paragraphs: []ResearchMethodParagraphV1{{ID: id, Text: "雨😀停。"}}, Claims: []ResearchMethodProposedPlacementV1{{ClaimID: w.Claims[0].ID, BlockID: id, Start: 0, End: 3, Quote: "雨😀停", OffsetUnit: "unicode_scalar"}}, OmittedClaims: []ResearchMethodClaimOmissionV1{}, Notes: []string{}}}
			switch bad {
			case "section-as-block":
				v.Section.Claims[0].BlockID = in.SectionID
			case "source-offset":
				v.Section.Claims[0].Start = 100
				v.Section.Claims[0].End = 103
			case "utf16":
				v.Section.Claims[0].End = 4
			case "unselected-omission":
				v.Section.OmittedClaims = append(v.Section.OmittedClaims, ResearchMethodClaimOmissionV1{ClaimID: ID(), Reason: "不是本节论断"})
			case "used-and-omitted":
				v.Section.OmittedClaims = append(v.Section.OmittedClaims, ResearchMethodClaimOmissionV1{ClaimID: w.Claims[0].ID, Reason: "已使用不能又遗漏"})
			case "missing":
				v.Section.Claims = []ResearchMethodProposedPlacementV1{}
			}
			original := researchModelJSON(v)
			if bad == "approval" {
				var body map[string]any
				_ = json.Unmarshal(original, &body)
				body["approved"] = true
				var decoded ResearchMethodProposalV1
				if json.Unmarshal(researchModelJSON(body), &decoded) == nil {
					t.Fatal("model acquired human authority")
				}
				return
			}
			err := v.Validate(p, w, req)
			if (err == nil) != (bad == "valid") {
				t.Fatalf("%s: %v", bad, err)
			}
			if !reflect.DeepEqual(original, researchModelJSON(v)) {
				t.Fatal("validator repaired original candidate")
			}
		})
	}
}

func TestResearchProposalTranslationSourceAndCandidateIdentitiesRemainStrict(t *testing.T) {
	for _, bad := range []string{"valid", "reversed", "missing-source", "unknown-target", "unmapped-target", "numeric-offset"} {
		t.Run(bad, func(t *testing.T) {
			p, w, in := researchTranslationEditFixture(t)
			p.Input.ModelLimits.SpokenTokens = 1024
			var e error
			p, e = CompileResearchMethodInitialPlanV1(p.Input, p.Sources)
			if e != nil {
				t.Fatal(e)
			}
			req := ResearchMethodModelRequestV1{Action: in.Action, SessionID: ID(), Stage: "spoken-script", Instruction: "保留未知", WorkingDigest: ResearchMethodWorkingStateDigestV1(w)}
			req.Action.SourcesDigest = p.SourcesDigest
			id := ID()
			v := ResearchMethodProposalV1{SchemaVersion: 1, Stage: req.Stage, Translation: &ResearchMethodTranslationProposalV1{Paragraphs: []ResearchMethodParagraphV1{{ID: id, Text: "保留原观察的未知边界。"}}, Mappings: []ResearchMethodProposedMappingV1{{SourceBlockID: w.Draft.Text.Document.Blocks[0].ID, TargetBlockIDs: []string{id}, Reason: "同义改写，保留限制。"}}, Notes: []string{}}}
			switch bad {
			case "reversed":
				v.Translation.Mappings[0].SourceBlockID = id
			case "missing-source":
				v.Translation.Mappings = []ResearchMethodProposedMappingV1{}
			case "unknown-target":
				v.Translation.Mappings[0].TargetBlockIDs = []string{w.Draft.Text.Document.Blocks[0].ID}
			case "unmapped-target":
				v.Translation.Paragraphs = append(v.Translation.Paragraphs, ResearchMethodParagraphV1{ID: ID(), Text: "没有来源映射"})
			}
			original := researchModelJSON(v)
			if bad == "numeric-offset" {
				var body map[string]any
				_ = json.Unmarshal(original, &body)
				body["translation"].(map[string]any)["mappings"].([]any)[0].(map[string]any)["start"] = 0
				var decoded ResearchMethodProposalV1
				if json.Unmarshal(researchModelJSON(body), &decoded) == nil {
					t.Fatal("invented mapping coordinate accepted")
				}
				return
			}
			e = v.Validate(p, w, req)
			if (e == nil) != (bad == "valid") {
				t.Fatalf("%s: %v", bad, e)
			}
			if !reflect.DeepEqual(original, researchModelJSON(v)) {
				t.Fatal("validator repaired mapping")
			}
		})
	}
}
