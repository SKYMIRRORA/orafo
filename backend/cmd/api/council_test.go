package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCouncilDevelopmentBindingOperatorOnly(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "binding.json")
	workspace := "3d05db81-1859-4eaa-ba35-5c5788c8da65"
	raw, _ := json.Marshal(map[string]any{"version": 1, "repoRoot": root, "workspaceId": workspace})
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if r, w := councilDevelopmentBinding("dev", "", "", path); r != root || w != workspace {
		t.Fatal("operator binding unavailable")
	}
	for _, profile := range []string{"test", "production", ""} {
		if r, w := councilDevelopmentBinding(profile, "", "", path); r != "" || w != "" {
			t.Fatal("local development file enabled outside dev")
		}
	}
	if r, w := councilDevelopmentBinding("dev", root, "", path); r != "" || w != "" {
		t.Fatal("partial environment silently gained file authority")
	}
	if r, w := councilDevelopmentBinding("production", root, workspace, path); r != root || w != workspace {
		t.Fatal("explicit operator env binding rejected")
	}
	for _, body := range []string{`{"version":1,"repoRoot":"../private","workspaceId":"` + workspace + `"}`, string(raw) + ` {}`, string(raw[:len(raw)-1]) + `,"unknown":true}`} {
		_ = os.WriteFile(path, []byte(body), 0600)
		if r, w := councilDevelopmentBinding("dev", "", "", path); r != "" || w != "" {
			t.Fatal("invalid local config admitted")
		}
	}
}

func TestCouncilExecutionCatalogIsScopedAndFixed(t *testing.T) {
	root := t.TempDir()
	workspace := "3d05db81-1859-4eaa-ba35-5c5788c8da65"
	if councilExecutionBinding("relative", workspace) != nil || councilExecutionBinding(root, "not-workspace") != nil {
		t.Fatal("execution gained an unbound workspace")
	}
	binding := councilExecutionBinding(root, workspace)
	if binding == nil {
		t.Fatal("Go test toolchain should supply a fixed offline check catalog")
	}
	if !binding.Engine.RequireCoverage {
		t.Fatal("model could select unrelated checks")
	}
	check := binding.Engine.Checks["backend-compile"]
	if check.Program == "" || check.Dir != "backend" || len(check.Covers) != 1 || check.Covers[0] != "backend/" {
		t.Fatal("compile check does not cover actual backend modifications", check)
	}
}
