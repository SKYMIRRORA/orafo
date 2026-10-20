package harness

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/assets"
	"orafo/internal/domain"
)

type unionIdentityEntry struct {
	create   func() (any, string, error)
	read     func() (any, error)
	conflict string
}

// Every original is a genuine durable rejected admission created by the real
// repository. A rejection has no Plan/Run, which is precisely the namespace
// edge missed by tests that start from an already accepted ProductionPlan.
func unionIdentityEntries(t *testing.T, f *promptFixture, series SeriesAdaptationRequestV1) map[string]unionIdentityEntry {
	t.Helper()
	ctx := context.Background()
	id := series.InvocationID
	badDigest := strings.Repeat("f", 64)
	comicSkill := builtinComicStructureV1()
	comicInstall := methodEnabled(t, f, comicSkill)
	entity := f.scope.ObjectIDs[0]
	comic := ComicMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: id, BranchID: f.scope.BranchID, SkillRef: methodRef(comicSkill), MethodSelection: MethodSelection{InstallID: comicInstall.InstallID, ExpectedRevision: comicInstall.Revision, DependencyLockID: comicInstall.DependencyLockID}, Input: domain.ComicMethodInputV1{Source: domain.ComicMethodSourceSelectionV1{Kind: "entity-content", EntityID: entity, ResourceID: entity, Revision: 1, ContentSHA256: domain.ScriptHash("原稿")}, Goal: "保留原稿并核对六格", PageWidth: 1200, PageHeight: 1800, ReadingDirection: "ltr", FontSize: 28, MaxOutputTokens: 2048, MaxDurationSeconds: 600}}
	researchSkill := builtinResearchMethodV201()
	researchInstall := methodEnabled(t, f, researchSkill)
	input, _, _ := researchPromptFixture(t)
	research := ResearchMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: id, BranchID: f.scope.BranchID, SkillRef: methodRef(researchSkill), MethodSelection: MethodSelection{InstallID: researchInstall.InstallID, ExpectedRevision: researchInstall.Revision, DependencyLockID: researchInstall.DependencyLockID}, Input: input.Input}
	// The absent Take is an explicit changed-source rejection, not synthetic
	// accepted media. Reference admission stops before file decode or FFmpeg.
	reference := CreateReferenceVideoAnalysisV1{SchemaVersion: 1, OperationID: id, ExpectedProfileDigest: badDigest, MaxDurationSeconds: 60, Request: domain.ReferenceVideoAnalysisRequestV1{SchemaVersion: 1, Source: domain.ReferenceVideoSourceV1{ActorID: f.scope.ActorID, WorkspaceID: f.scope.WorkspaceID, ProjectID: f.scope.ProjectID, BranchID: f.scope.BranchID, EntityID: entity, EntityRevision: 1, TakeID: domain.ID(), TakeRevision: 1, AssetID: domain.ID(), SHA256: badDigest, Size: 1024, MIMEType: "video/mp4"}, Range: domain.ReferenceVideoRangeV1{TimeBase: domain.RenderRational{Numerator: 1, Denominator: 1000}, StartPTS: 0, EndPTS: 1000}, Budget: domain.ReferenceVideoBudgetV1{MaxInputBytes: 1024, MaxFrames: 1, MaxDecodedPixels: 100000, MaxOutputBytes: 1024, MaxSegments: 1, CPUSeconds: 1, WallSeconds: 2}, CutThresholdPPM: 50000, MinimumSegmentTicks: 10}}
	local := &ReferenceVideoLocal{Repo: f.a.Repo, Store: f.s, Assets: &assets.Service{Store: f.s, Root: t.TempDir()}}
	for _, e := range []error{series.validate(f.scope), comic.validate(f.scope), research.validate(f.scope), reference.Validate()} {
		if e != nil {
			t.Fatal(e)
		}
	}
	return map[string]unionIdentityEntry{
		"series": {
			create: func() (any, string, error) {
				v, e := f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, CreateSeriesAdaptationV1{Request: series, ExpectedPlanDigest: badDigest}, f.a.Gateway)
				return v, v.State, e
			},
			read: func() (any, error) { return f.a.Repo.SeriesAdaptationAdmission(ctx, f.scope, id) }, conflict: "SERIES_ADAPTATION_ID_CONFLICT",
		},
		"comic": {
			create: func() (any, string, error) {
				v, e := f.a.Repo.CreateComicMethodInvocation(ctx, f.scope, CreateComicMethodInvocationV1{Request: comic, ExpectedPreviewDigest: badDigest}, f.a.Gateway)
				return v, v.State, e
			},
			read: func() (any, error) { return f.a.Repo.ComicMethodAdmission(ctx, f.scope, id) }, conflict: "IDEMPOTENCY_CONFLICT",
		},
		"research": {
			create: func() (any, string, error) {
				v, e := f.a.Repo.CreateResearchMethodInvocation(ctx, f.scope, CreateResearchMethodInvocationV1{Request: research, ExpectedPlanDigest: badDigest}, f.a.Gateway)
				return v, v.State, e
			},
			read: func() (any, error) { return f.a.Repo.ResearchMethodAdmission(ctx, f.scope, id) }, conflict: "RESEARCH_METHOD_ID_CONFLICT",
		},
		"reference": {
			create: func() (any, string, error) { v, e := local.Admit(ctx, f.scope, reference); return v, v.State, e },
			read:   func() (any, error) { return local.Admission(ctx, f.scope, id) }, conflict: "REFERENCE_VIDEO_ID_OCCUPIED",
		},
	}
}

func unionIdentityTableHashes(t *testing.T, f *promptFixture) map[string]string {
	t.Helper()
	rows := map[string]string{}
	for _, table := range []string{"series_adaptation_admissions", "comic_method_admissions", "research_method_admissions", "reference_video_admissions", "series_adaptation_invocations", "comic_method_invocations", "research_method_invocations", "reference_video_bindings", "production_plans", "production_outbox", "runtime_runs", "runtime_outbox", "runtime_attempts", "runtime_budget", "commands", "assets", "takes"} {
		var hash string
		if e := f.s.Pool.QueryRow(context.Background(), `SELECT md5(COALESCE(string_agg(to_jsonb(t)::text,'|' ORDER BY to_jsonb(t)::text),'')) FROM `+table+` t`).Scan(&hash); e != nil {
			t.Fatal(e)
		}
		rows[table] = hash
	}
	return rows
}

func TestMethodsUnionPGDurableRejectedIdentityBothDirections(t *testing.T) {
	for _, pair := range [][2]string{{"series", "comic"}, {"series", "research"}, {"series", "reference"}, {"comic", "research"}} {
		for _, reversed := range []bool{false, true} {
			first, second := pair[0], pair[1]
			if reversed {
				first, second = second, first
			}
			t.Run(first+"-to-"+second, func(t *testing.T) {
				f, in := seriesAdaptationPGFixture(t)
				entries := unionIdentityEntries(t, f, in)
				original, state, e := entries[first].create()
				if e != nil || state != "rejected" {
					t.Fatal("original durable rejection unavailable", first, state, e)
				}
				// Compare canonical bytes returned by the original typed reader. SQL
				// timestamps may normalize between first POST and that initial GET.
				original, e = entries[first].read()
				if e != nil {
					t.Fatal(e)
				}
				before := unionIdentityTableHashes(t, f)
				_, _, e = entries[second].create()
				var re *RuntimeError
				if !errors.As(e, &re) || re.Code != entries[second].conflict {
					t.Fatal("rejected identity rebound", first, second, e)
				}
				after, e := entries[first].read()
				if e != nil || string(marshal(original)) != string(marshal(after)) {
					t.Fatal("original complete typed receipt changed", e)
				}
				if !reflect.DeepEqual(before, unionIdentityTableHashes(t, f)) {
					t.Fatal("cross-entry changed a business table")
				}
				var admissions, plans, runs, outbox int
				if e = f.s.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM series_adaptation_admissions)+(SELECT count(*) FROM comic_method_admissions)+(SELECT count(*) FROM research_method_admissions)+(SELECT count(*) FROM reference_video_admissions),(SELECT count(*) FROM production_plans),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM production_outbox)`).Scan(&admissions, &plans, &runs, &outbox); e != nil || admissions != 1 || plans != 0 || runs != 0 || outbox != 0 || f.calls.Load() != 0 {
					t.Fatal("cross-entry side effect", admissions, plans, runs, outbox, e)
				}
			})
		}
	}
}
