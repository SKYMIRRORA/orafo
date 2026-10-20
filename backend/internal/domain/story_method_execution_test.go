package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func methodExpansionFixture(t *testing.T, count int) (StoryMethodInputV1, StoryMethodSourceSnapshotV1) {
	t.Helper()
	s := StoryMethodSourceSnapshotV1{SchemaVersion: 1, Kind: "story-method-source-snapshot", ScriptEntity: StoryMethodEntityV1{ID: ID(), Revision: 1, Type: "script"}, OrderedShots: []StoryMethodShotSourceV1{}, ReferencedEntities: []StoryMethodEntityV1{}, MissingItems: []StoryMethodSourceIssueV1{}}
	for i := 0; i < count; i++ {
		s.OrderedShots = append(s.OrderedShots, StoryMethodShotSourceV1{Entity: StoryMethodEntityV1{ID: ID(), Revision: 1, Type: "shot"}, Requirements: []ScriptRequirement{{ID: ID()}}})
	}
	digest, e := StoryMethodSnapshotDigest(s)
	if e != nil {
		t.Fatal(e)
	}
	return StoryMethodInputV1{Saved: &StoryMethodSourceRefV1{SourceID: ID(), SnapshotDigest: digest}, Visual: "video", Sound: "voice", Goal: "保留原稿，逐镜核对"}, s
}

func TestStoryMethodExpansionKeepsThirtySixRealShotIdentitiesAndSourceOrder(t *testing.T) {
	in, source := methodExpansionFixture(t, 36)
	id := ID()
	plan, e := ExpandStoryMethodV1(id, in, &source)
	if e != nil {
		t.Fatal(e)
	}
	if len(plan.Groups) != 6 || len(plan.Groups[3].Items) != 36 {
		t.Fatal("shots lost or fake generic task cap")
	}
	for i, shot := range source.OrderedShots {
		item := plan.Groups[3].Items[i]
		if item.EntityID != shot.Entity.ID || !reflect.DeepEqual(item.RequirementIDs, []string{shot.Requirements[0].ID}) || item.State != "waiting_input" {
			t.Fatal("source mapping changed", item)
		}
	}
	source.OrderedShots[0], source.OrderedShots[35] = source.OrderedShots[35], source.OrderedShots[0]
	in.Saved.SnapshotDigest, _ = StoryMethodSnapshotDigest(source)
	reordered, e := ExpandStoryMethodV1(id, in, &source)
	if e != nil || reordered.Groups[3].Items[0].ID != plan.Groups[3].Items[35].ID || reordered.Groups[3].Items[35].ID != plan.Groups[3].Items[0].ID {
		t.Fatal("reordering changed stable item identities", e)
	}
	if reordered.SourceDigest == plan.SourceDigest {
		t.Fatal("reordering did not change original source digest")
	}
}

func TestStoryMethodExpansionNeverAcceptsEmptyGroupsOrSparseOriginal(t *testing.T) {
	in, source := methodExpansionFixture(t, 0)
	source.MissingItems = []StoryMethodSourceIssueV1{{Code: "missing_shots", BlocksShotWork: true}, {Code: "unmapped_requirement", BlocksShotWork: true}}
	in.Saved.SnapshotDigest, _ = StoryMethodSnapshotDigest(source)
	plan, e := ExpandStoryMethodV1(ID(), in, &source)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(plan.Groups[0].Blockers, []string{"missing_shots", "unmapped_requirement"}) {
		t.Fatal("missing source facts hidden")
	}
	for _, group := range plan.Groups {
		if group.State == "accepted" || group.State == "succeeded" {
			t.Fatal("compile falsely human approved")
		}
		if len(group.Items) == 0 && len(group.Blockers) == 0 {
			t.Fatal("empty group passed", group.Key)
		}
	}
	in.Sound = "silent"
	plan, e = ExpandStoryMethodV1(ID(), in, &source)
	if e != nil || !reflect.DeepEqual(plan.Groups[4].Blockers, []string{"silent_route_brief_and_author_review_required"}) {
		t.Fatal("silent route auto approved", e)
	}
}

func TestStoryMethodExpansionRejectsWrongProofTooManyShotsAndDuplicates(t *testing.T) {
	in, source := methodExpansionFixture(t, 1)
	in.Saved.SnapshotDigest = strings.Repeat("f", 64)
	if _, e := ExpandStoryMethodV1(ID(), in, &source); e == nil {
		t.Fatal("changed source accepted")
	}
	in, source = methodExpansionFixture(t, 37)
	if _, e := ExpandStoryMethodV1(ID(), in, &source); e == nil {
		t.Fatal("37th shot discarded")
	}
	in, source = methodExpansionFixture(t, 2)
	source.OrderedShots[1].Entity.ID = source.OrderedShots[0].Entity.ID
	in.Saved.SnapshotDigest, _ = StoryMethodSnapshotDigest(source)
	if _, e := ExpandStoryMethodV1(ID(), in, &source); e == nil {
		t.Fatal("duplicate subject accepted")
	}
}

func TestStoryMethodInputClosedUnionRetainsExactOriginal(t *testing.T) {
	idea := "外景·渡口\r\n她举起伞🙂。<>&"
	in := StoryMethodInputV1{Original: &StoryMethodOriginalIdeaV1{idea, ID(), 2, strings.Repeat("a", 64)}, Visual: "still", Sound: "silent", Goal: "一部有明确作者审看的静帧短片"}
	raw, _ := json.Marshal(in)
	var read StoryMethodInputV1
	if e := json.Unmarshal(raw, &read); e != nil || !reflect.DeepEqual(in, read) {
		t.Fatal("original changed", e)
	}
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	body["saved"] = StoryMethodSourceRefV1{ID(), strings.Repeat("b", 64)}
	raw, _ = json.Marshal(body)
	if e := json.Unmarshal(raw, &read); e == nil {
		t.Fatal("two sources accepted")
	}
	body["saved"] = nil
	body["originOutlineCommandId"] = ID()
	raw, _ = json.Marshal(body)
	if e := json.Unmarshal(raw, &read); e == nil {
		t.Fatal("invented outline provenance accepted")
	}
}

func TestStoryMethodDefinitionRequiresAllSixHumanGates(t *testing.T) {
	d := StoryMethodExecutionV1{SchemaVersion: 1, Kind: "story-short", Adapter: "story-short-v1", PackageSHA256: strings.Repeat("a", 64), MaxShots: 36, Stages: StoryMethodStageDefinitionsV1()}
	if e := d.Validate(); e != nil {
		t.Fatal(e)
	}
	d.Stages[3].RequiresReview = false
	if e := d.Validate(); e == nil {
		t.Fatal("coverage approval removed")
	}
	d.Stages = StoryMethodStageDefinitionsV1()
	d.Stages[2].DependsOn = []string{"structure"}
	if e := d.Validate(); e == nil {
		t.Fatal("direction gate bypassed")
	}
	d.Stages = StoryMethodStageDefinitionsV1()[:2]
	if e := d.Validate(); e == nil {
		t.Fatal("two candidate steps called a full story method")
	}
}

func TestStoryMethodAggregateBudgetDoesNotRelaxCreativeRunBudget(t *testing.T) {
	b := StoryMethodBudgetV1{MaxProviderOperations: 200, MaxImages: 36, MaxVideos: 36, MaxSpeechSegments: 100, MaxOutputTokens: 200000, MaxLocalOperations: 500, MaxDurationSeconds: 86400}
	if e := b.Validate(); e != nil {
		t.Fatal(e)
	}
	b.MaxImages = 201
	if e := b.Validate(); e == nil {
		t.Fatal("single category exceeds provider operation authority")
	}
	b.MaxImages = 36
	b.MaxProviderOperations = 1025
	if e := b.Validate(); e == nil {
		t.Fatal("unbounded method allocation accepted")
	}
}
