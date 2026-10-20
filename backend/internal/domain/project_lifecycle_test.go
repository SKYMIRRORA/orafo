package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestProjectPhaseRequiresCurrentProvisionNotRenderOrApproval(t *testing.T) {
	m := ProjectLifecycle{TrackedBranchID: "main", Intent: "production", Cycle: 2}
	r := &LifecycleEvidence{ID: "round", BranchID: "main", Cycle: 2, Current: true, Status: "approved"}
	d := &LifecycleEvidence{ID: "D2", BranchID: "main", Cycle: 2, Current: true, Status: "sealed", RoundID: "round", ManifestSHA256: strings.Repeat("a", 64)}
	f := ProjectLifecycleFacts{Management: m, Review: r, Delivery: d}
	if got := ProjectPhaseFromFacts(f); got.Stage != "review" || !strings.Contains(got.Detail, "待提供") {
		t.Fatalf("seal is ready, not delivered: %+v", got)
	}
	p := &LifecycleEvidence{ID: "provided", BranchID: "main", Cycle: 2, Current: true, Status: "active", DeliveryID: "D2", ManifestSHA256: d.ManifestSHA256}
	f.Provision = p
	if got := ProjectPhaseFromFacts(f); got.Stage != "delivered" || !strings.Contains(got.Detail, "待接收确认") {
		t.Fatalf("explicit provision must remain distinct from receipt: %+v", got)
	}
	for _, edit := range []struct {
		name string
		fn   func(*ProjectLifecycleFacts)
	}{
		{"different branch", func(f *ProjectLifecycleFacts) { f.Provision.BranchID = "explore" }},
		{"old cycle", func(f *ProjectLifecycleFacts) { f.Provision.Cycle = 1 }},
		{"different package", func(f *ProjectLifecycleFacts) { f.Provision.DeliveryID = "D1" }},
		{"wrong manifest", func(f *ProjectLifecycleFacts) { f.Provision.ManifestSHA256 = strings.Repeat("b", 64) }},
		{"voided assertion", func(f *ProjectLifecycleFacts) { f.Provision.Status = "voided" }},
		{"stale assertion", func(f *ProjectLifecycleFacts) { f.Provision.Current = false }},
		{"package absent", func(f *ProjectLifecycleFacts) { f.Delivery = nil }},
	} {
		t.Run(edit.name, func(t *testing.T) {
			ff, pp := f, *p
			ff.Provision = &pp
			edit.fn(&ff)
			if got := ProjectPhaseFromFacts(ff); got.Stage == "delivered" {
				t.Fatalf("unrelated history cannot complete current project: %+v", got)
			}
		})
	}
	f.BasisChanged = true
	if got := ProjectPhaseFromFacts(f); got.Stage != "revision" || p.Status != "active" {
		t.Fatal("new basis changes current summary but must preserve provided evidence")
	}
}

func TestProjectPauseIsOrthogonalAndLegacyManagementDoesNotBlockProduction(t *testing.T) {
	for _, stage := range []string{"draft", "production", "revision"} {
		f := ProjectLifecycleFacts{Management: ProjectLifecycle{Intent: stage, TrackedBranchID: "main", Cycle: 1}}
		before := ProjectPhaseFromFacts(f)
		if !before.ProductionAllowed {
			t.Fatal("missing lead or deadline cannot block existing production")
		}
		f.Management.PausedAt = "2026-09-16T15:20:00+08:00"
		got := ProjectPhaseFromFacts(f)
		if got.Stage != before.Stage || !got.Paused || got.ProductionAllowed {
			t.Fatalf("pause must be separate from phase: %+v", got)
		}
		f.Archived = true
		if got = ProjectPhaseFromFacts(f); got.Stage != "archived" || got.ProductionAllowed {
			t.Fatal("archive remains read-only")
		}
	}
	f := ProjectLifecycleFacts{Management: ProjectLifecycle{Intent: "production", TrackedBranchID: "main", Cycle: 1}, Review: &LifecycleEvidence{ID: "r", BranchID: "main", Cycle: 1, Current: true, Status: "changes_requested"}}
	if ProjectPhaseFromFacts(f).Stage != "revision" {
		t.Fatal("current real review changes_requested must be visible")
	}
}

func TestProjectBasisIgnoresLayoutCandidatesAndScheduleButDetectsUsedMedia(t *testing.T) {
	s := Snapshot{
		Project:  Project{BranchID: "main", Name: "Original", Revision: 3},
		Brief:    Row{"id": "b", "revision": 4},
		Entities: []Row{{"id": "e", "type": "video", "title": "Scene", "content": "", "properties": Row{}, "revision": 1}},
		Takes:    []Row{{"id": "take", "entityId": "e", "assetId": "asset", "selected": true}},
		Assets:   []Row{{"id": "asset", "sha256": "original", "size": 100, "mimeType": "video/mp4"}},
		Clips:    []Row{{"id": "clip", "takeId": "take", "startTick": 0, "sourceInTick": 1000, "durationTick": 2000, "revision": 1}},
		Captions: []Row{{"id": "caption", "text": "原文", "startTick": 0, "endTick": 1000, "style": Row{"fontSize": 40}}},
	}
	copySnapshot := func() Snapshot { b, _ := json.Marshal(s); var c Snapshot; _ = json.Unmarshal(b, &c); return c }
	base := ProjectWorkDigest(s)
	c := copySnapshot()
	c.Project.Name, c.Project.Revision = "New schedule label", 99
	c.BoardItems = []Row{{"id": "placement", "x": 999}}
	c.Comments = []Row{{"id": "comment", "text": "review note"}}
	c.Reviews = []Row{{"id": "r", "status": "approved"}}
	c.History = []Row{{"type": "project.pause"}}
	c.Entities[0]["revision"] = 10
	c.Clips[0]["revision"] = 10
	c.Takes = append(c.Takes, Row{"id": "candidate", "assetId": "newasset", "selected": false, "status": "candidate"})
	c.Assets = append(c.Assets, Row{"id": "newasset", "sha256": "new"})
	if ProjectWorkDigest(c) != base {
		t.Fatal("layout, candidates, management and review facts are not creative baseline changes")
	}
	for _, mutate := range []struct {
		name string
		fn   func(*Snapshot)
	}{
		{"Brief", func(c *Snapshot) { c.Brief["revision"] = 5 }},
		{"body", func(c *Snapshot) { c.Entities[0]["content"] = "改后文案" }},
		{"trim", func(c *Snapshot) { c.Clips[0]["sourceInTick"] = 1200 }},
		{"subtitle style", func(c *Snapshot) { c.Captions[0]["style"] = Row{"fontSize": 60} }},
		{"subtitle needs review", func(c *Snapshot) { c.Captions[0]["needsReview"] = true }},
		{"adopted source bytes", func(c *Snapshot) { c.Assets[0]["sha256"] = "different" }},
		{"branch", func(c *Snapshot) { c.Project.BranchID = "explore" }},
	} {
		t.Run(mutate.name, func(t *testing.T) {
			c := copySnapshot()
			mutate.fn(&c)
			if ProjectWorkDigest(c) == base {
				t.Fatal("semantic change hidden")
			}
		})
	}
}

func TestProvisionInformationRequiresActualTimeAndConfirmation(t *testing.T) {
	now := time.Date(2026, 9, 16, 8, 0, 0, 0, time.UTC)
	v := ProvisionInformation{Recipient: "品牌项目组", Method: "provided_elsewhere", ProvidedAt: "2026-09-16T15:30:00+08:00", Evidence: "已提供固定D2；待对方确认", Confirmed: true}
	if err := ValidateProvisionInformation(v, now); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"2026-09-16T15:30:00", "2026-09-16T16:01:00+08:00"} {
		c := v
		c.ProvidedAt = bad
		if ValidateProvisionInformation(c, now) == nil {
			t.Fatal("missing offset or future time accepted")
		}
	}
	v.Confirmed = false
	if ValidateProvisionInformation(v, now) == nil {
		t.Fatal("unchecked actual occurrence cannot submit")
	}
	if ValidateProjectDueDate("") != nil || ValidateProjectDueDate("2026-09-20") != nil || ValidateProjectDueDate("2026-02-29") == nil {
		t.Fatal("calendar date validation")
	}
}
