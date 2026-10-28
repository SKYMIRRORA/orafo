package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"orafo/internal/council"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/httpapi"
	"orafo/internal/productdev"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func configureCouncil(ctx context.Context, api *httpapi.Server, store *data.Store) {
	available := func() bool {
		if api.DomainMethods == nil || api.DomainMethods.Temporal == nil || api.Gateway == nil {
			return false
		}
		for _, cap := range api.Gateway.Capabilities() {
			if cap.ID == "text.generate" && cap.Available {
				return true
			}
		}
		return false
	}
	repoRoot, workspace := councilDevelopmentBinding(os.Getenv("ORAFO_PROFILE"), os.Getenv("ORAFO_COUNCIL_REPO_ROOT"), os.Getenv("ORAFO_COUNCIL_DEVELOPMENT_WORKSPACE_ID"), filepath.Join("..", ".local", "council-development.json"))
	svc := &council.Service{Store: store, Runner: api.DomainMethods, Context: ctx, Available: available, ObservationAvailable: available, Development: council.DevelopmentSource(repoRoot, workspace)}
	svc.DecideConfidence = func(decideCtx context.Context, state any) (float64, bool) {
		if api.Gateway == nil {
			return 0, false
		}
		noul, ok := harness.DecideNoul(decideCtx, api.Gateway, state, "synthesis_ready", "Is this council synthesis ready for owner review with adequate evidence and no critical unresolved gaps?")
		return noul, ok
	}

	svc.Executor = councilExecutionBinding(repoRoot, workspace)
	api.CouncilExecutionAvailable = svc.Executor.Ready
	api.CouncilGenerate, api.CouncilAIAvailable, api.CouncilSchedulerSupported = svc.Generate, available, true
	api.CouncilObservationAvailable = available
	api.CouncilSourceCatalog = council.ExternalSourceCatalog
	api.CouncilRepair, api.CouncilRepairStatus = svc.Repair, svc.RepairEligibility
	startBackgroundJob(ctx, svc.Run)
}

// Execution reuses the operator's fixed repository/workspace binding. Commands
// are a fixed offline catalog; model output only selects their identifiers.
func councilExecutionBinding(root, workspace string) *council.DevelopmentExecutor {
	if !filepath.IsAbs(root) || !domain.ValidID(workspace) {
		return nil
	}
	checks := map[string]productdev.Check{}
	goBin := os.Getenv("ORAFO_COUNCIL_GO_BIN")
	if goBin == "" {
		goBin, _ = exec.LookPath("go")
	}
	if goBin == "" {
		suffix := ""
		if runtime.GOOS == "windows" {
			suffix = ".exe"
		}
		candidate := filepath.Join(runtime.GOROOT(), "bin", "go"+suffix)
		if _, err := os.Stat(candidate); err == nil {
			goBin = candidate
		}
	}
	if filepath.IsAbs(goBin) {
		cmd := exec.Command(goBin, "env", "GOPATH", "GOCACHE", "GOMODCACHE", "GOROOT")
		raw, err := cmd.Output()
		if err == nil {
			values := strings.Split(strings.TrimSpace(string(raw)), "\n")
			if len(values) == 4 {
				env := []string{}
				for i, key := range []string{"GOPATH", "GOCACHE", "GOMODCACHE", "GOROOT"} {
					env = append(env, key+"="+strings.TrimSpace(values[i]))
				}
				checks["go-domain"] = productdev.Check{Program: goBin, Args: []string{"test", "./internal/domain/...", "-count=1"}, Dir: "backend", Timeout: 120 * time.Second, Env: env, Covers: []string{"backend/internal/domain/"}, Extensions: []string{".go"}}
				checks["backend-compile"] = productdev.Check{Program: goBin, Args: []string{"test", "./...", "-run=^$"}, Dir: "backend", Timeout: 180 * time.Second, Env: env, Covers: []string{"backend/"}, Extensions: []string{".go", ".mod", ".sum"}}
			}
		}
	}
	nodeBin, _ := exec.LookPath("node")
	syntax := filepath.Join(root, "scripts", "check-product-sources.mjs")
	if filepath.IsAbs(nodeBin) {
		if _, err := os.Stat(syntax); err == nil {
			checks["source-syntax"] = productdev.Check{Program: nodeBin, Args: []string{syntax}, Timeout: 60 * time.Second, Covers: []string{"web/", "packages/", "scripts/", "docs/"}, Extensions: []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".css", ".json", ".md"}}
		}
	}
	if len(checks) == 0 {
		return nil
	}
	return &council.DevelopmentExecutor{Engine: &productdev.Engine{Root: root, WorkspaceID: workspace, Checks: checks, RequireCoverage: true}}
}

// Dev supervisors keep their original inherited environment across child
// upgrades. This fixed operator file persists the local workspace binding
// without restarting the workbench or exposing paths as a browser control.
func councilDevelopmentBinding(profile, repoRoot, workspace, path string) (string, string) {
	if repoRoot != "" || workspace != "" {
		if filepath.IsAbs(repoRoot) && domain.ValidID(workspace) {
			return repoRoot, workspace
		}
		return "", ""
	}
	if profile != "dev" {
		return "", ""
	}
	f, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 16385))
	if err != nil || len(raw) > 16384 {
		return "", ""
	}
	var config struct {
		Version     int    `json:"version"`
		RepoRoot    string `json:"repoRoot"`
		WorkspaceID string `json:"workspaceId"`
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&config) != nil || d.Decode(&struct{}{}) != io.EOF || config.Version != 1 || !filepath.IsAbs(config.RepoRoot) || !domain.ValidID(config.WorkspaceID) {
		slog.Warn("council local development binding rejected")
		return "", ""
	}
	return config.RepoRoot, config.WorkspaceID
}
