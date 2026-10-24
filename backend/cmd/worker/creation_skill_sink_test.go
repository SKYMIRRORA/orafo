package main

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"orafo/internal/gateway"
	"orafo/internal/harness"
)

func creationSinkRun() harness.Run {
	id, target := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1", "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa5"
	return harness.Run{ID: id, SessionID: id, Goal: harness.CreationSkillGoalMarker + "\n仅形成待审文字候选。", Modality: "text", Mode: "delegate",
		Scope:          harness.Scope{WorkspaceID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2", ActorID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa3", ProjectID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa4", BranchID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa6", ObjectIDs: []string{target}, AllowedTools: []string{"memory.search", "skill.load"}, AllowGeneration: true},
		Budget:         harness.Budget{MaxSteps: 1, MaxOutputTokens: 8192, MaxDurationSeconds: 900},
		TargetSnapshot: &harness.TargetSnapshot{SchemaVersion: 1, EntityID: target, Revision: 1}}
}

func TestCreationSkillSinkRejectsForeignOutputsBeforeStoreAccess(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*harness.Run, *string, *gateway.Artifact)
	}{
		{"foreign operation", func(_ *harness.Run, op *string, _ *gateway.Artifact) { *op = "another-operation" }},
		{"another output", func(r *harness.Run, op *string, _ *gateway.Artifact) { *op = r.ID + "-step-0001-output-1" }},
		{"another step", func(r *harness.Run, op *string, _ *gateway.Artifact) { *op = r.ID + "-step-0002-output-0" }},
		{"media MIME", func(_ *harness.Run, _ *string, f *gateway.Artifact) { f.MIME = "image/png" }},
		{"other text MIME", func(_ *harness.Run, _ *string, f *gateway.Artifact) { f.MIME = "text/plain" }},
		{"invalid target", func(r *harness.Run, _ *string, _ *gateway.Artifact) { r.TargetSnapshot = nil }},
		{"generation scope changed", func(r *harness.Run, _ *string, _ *gateway.Artifact) { r.Scope.AllowGeneration = false }},
		{"expanded budget", func(r *harness.Run, _ *string, _ *gateway.Artifact) { r.Budget.MaxSteps = 2 }},
		{"another protocol version", func(r *harness.Run, _ *string, _ *gateway.Artifact) {
			r.Goal = "[[creation-skill:v2]]\nunknown protocol"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := creationSinkRun()
			op := run.ID + "-step-0001-output-0"
			file := gateway.Artifact{MIME: "text/markdown", Data: []byte("原候选")}
			tc.mutate(&run, &op, &file)
			called := false
			sink := guardCreationSkillSink(func(context.Context, harness.Run, string, gateway.Artifact) (string, error) {
				called = true
				return "unexpected-store-write", nil
			})
			if ref, err := sink(t.Context(), run, op, file); err == nil || called || ref != "" {
				t.Fatal("foreign skill output reached the ordinary candidate store")
			}
		})
	}
}

func TestCreationSkillSinkPreservesOriginalCandidateAndReplay(t *testing.T) {
	for _, tools := range [][]string{nil, {"memory.search", "skill.load"}} {
		run := creationSinkRun()
		run.Scope.AllowedTools = tools
		op := run.ID + "-step-0001-output-0"
		file := gateway.Artifact{Name: "original.md", MIME: "text/markdown", Data: []byte("原候选\n"), Provenance: map[string]any{"source": "original"}}
		calls := 0
		sink := guardCreationSkillSink(func(ctx context.Context, received harness.Run, operation string, output gateway.Artifact) (string, error) {
			calls++
			if ctx != t.Context() || !reflect.DeepEqual(received, run) || operation != op || !reflect.DeepEqual(output, file) {
				t.Fatal("skill guard changed the original candidate identity or bytes")
			}
			return "take:original", nil
		})
		for i := 0; i < 2; i++ {
			if ref, err := sink(t.Context(), run, op, file); err != nil || ref != "take:original" {
				t.Fatal("original candidate replay was rejected", ref, err)
			}
		}
		if calls != 2 {
			t.Fatal("sink did not preserve ordinary idempotent registration")
		}
	}
}

func TestCreationSkillSinkLeavesOtherRunsUnchanged(t *testing.T) {
	for _, goal := range []string{"ordinary old run", "A quoted marker is only material: [[creation-skill:v1]]"} {
		for _, storeError := range []error{nil, errors.New("original store failure")} {
			run := harness.Run{ID: "ordinary-run", Goal: goal, Modality: "image"}
			file := gateway.Artifact{Name: "image.png", MIME: "image/png", Data: []byte{1, 2, 3}}
			calls := 0
			sink := guardCreationSkillSink(func(ctx context.Context, received harness.Run, operation string, output gateway.Artifact) (string, error) {
				calls++
				if ctx != t.Context() || !reflect.DeepEqual(received, run) || operation != "ordinary-operation" || !reflect.DeepEqual(output, file) {
					t.Fatal("ordinary candidate arguments changed")
				}
				return "asset:original", storeError
			})
			ref, err := sink(t.Context(), run, "ordinary-operation", file)
			if ref != "asset:original" || err != storeError || calls != 1 {
				t.Fatal("ordinary candidate result/error handling changed", ref, err)
			}
		}
	}
}
