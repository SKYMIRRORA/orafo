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
	"orafo/internal/httpapi"
	"os"
	"path/filepath"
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
	api.CouncilGenerate, api.CouncilAIAvailable, api.CouncilSchedulerSupported = svc.Generate, available, true
	api.CouncilObservationAvailable = available
	api.CouncilSourceCatalog = council.ExternalSourceCatalog
	api.CouncilRepair, api.CouncilRepairStatus = svc.Repair, svc.RepairEligibility
	go svc.Run(ctx)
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
