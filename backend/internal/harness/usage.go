package harness

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

// ParseDevImageCap reads ORAFO_DEV_CAP_IMAGES. Empty or 0 means no development
// image cap. Any other value must be a non-negative integer.
func ParseDevImageCap(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	for _, c := range raw {
		if c < '0' || c > '9' {
			return 0, errors.New("ORAFO_DEV_CAP_IMAGES must be a non-negative integer")
		}
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, errors.New("ORAFO_DEV_CAP_IMAGES must be a non-negative integer")
	}
	return n, nil
}

type usageTotals struct {
	Images        float64 `json:"images"`
	VideoSeconds  float64 `json:"videoSeconds"`
	SpeechSeconds float64 `json:"speechSeconds"`
	TextTokens    float64 `json:"textTokens"`
}

// UsageMeasurement describes what a number in provider_usage actually measures.
// These are recording policies, not a count of successful or adopted artifacts.
type UsageMeasurement struct {
	Unit           string `json:"unit"`
	CountingPolicy string `json:"countingPolicy"`
	Certainty      string `json:"certainty"`
}

type UsageMeasurements struct {
	Images        UsageMeasurement `json:"images"`
	VideoSeconds  UsageMeasurement `json:"videoSeconds"`
	SpeechSeconds UsageMeasurement `json:"speechSeconds"`
	TextTokens    UsageMeasurement `json:"textTokens"`
}

func currentUsageMeasurements() UsageMeasurements {
	return UsageMeasurements{
		Images:        UsageMeasurement{Unit: "image", CountingPolicy: "pre_dispatch_reservation", Certainty: "reserved"},
		VideoSeconds:  UsageMeasurement{Unit: "second", CountingPolicy: "not_collected", Certainty: "unknown"},
		SpeechSeconds: UsageMeasurement{Unit: "second", CountingPolicy: "not_collected", Certainty: "unknown"},
		TextTokens:    UsageMeasurement{Unit: "token", CountingPolicy: "provider_reported_only", Certainty: "reported"},
	}
}

type usageView struct {
	Caps struct {
		Images *int `json:"images"`
	} `json:"caps"`
	Used         usageTotals       `json:"used"`
	Project      *usageTotals      `json:"project"`
	Measurements UsageMeasurements `json:"measurements"`
}

func (s *Service) usage(w http.ResponseWriter, r *http.Request) {
	workspace, _, err := s.identity(r)
	if err != nil {
		writeError(w, err)
		return
	}
	used, err := s.Repo.usageTotals(r.Context(), workspace, "")
	if err != nil {
		writeError(w, err)
		return
	}
	view := usageView{Used: used, Measurements: currentUsageMeasurements()}
	if s.DevImageCap > 0 {
		cap := s.DevImageCap
		view.Caps.Images = &cap
	}
	if project := strings.TrimSpace(r.URL.Query().Get("projectId")); project != "" {
		if _, _, err = s.access(r, project); err != nil {
			writeError(w, usageAccessError(err))
			return
		}
		totals, err := s.Repo.usageTotals(r.Context(), workspace, project)
		if err != nil {
			writeError(w, err)
			return
		}
		view.Project = &totals
	}
	writeJSON(w, http.StatusOK, view)
}

func usageAccessError(err error) error {
	var de *domain.Error
	if errors.As(err, &de) && de.Code == "not_found" {
		return pgx.ErrNoRows
	}
	return err
}

func (r *Repository) usageTotals(ctx context.Context, workspace, project string) (usageTotals, error) {
	var totals usageTotals
	query := `SELECT
		COALESCE(SUM(units) FILTER (WHERE modality='image'),0)::float8,
		COALESCE(SUM(units) FILTER (WHERE modality='video'),0)::float8,
		COALESCE(SUM(units) FILTER (WHERE modality='speech'),0)::float8,
		COALESCE(SUM(units) FILTER (WHERE modality='text'),0)::float8
		FROM provider_usage WHERE workspace_id=$1::uuid`
	args := []any{workspace}
	if project != "" {
		query += ` AND project_id=$2::uuid`
		args = append(args, project)
	}
	err := r.Pool.QueryRow(ctx, query, args...).Scan(&totals.Images, &totals.VideoSeconds, &totals.SpeechSeconds, &totals.TextTokens)
	return totals, err
}

// reserveDevImageCall counts one image before the provider is contacted.
// A full cap fails the attempt and leaves the provider uncalled. A later
// provider failure still keeps the row.
func (a *Activities) reserveDevImageCall(ctx context.Context, run Run) error {
	if !usageScopeReady(run) {
		return nil
	}
	tx, err := a.Repo.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "provider-usage:image:"+run.Scope.WorkspaceID); err != nil {
		return err
	}
	if a.DevImageCap > 0 {
		var used int64
		if err = tx.QueryRow(ctx, `SELECT COALESCE(SUM(units),0)::bigint FROM provider_usage WHERE workspace_id=$1::uuid AND modality='image'`, run.Scope.WorkspaceID).Scan(&used); err != nil {
			return err
		}
		if used >= int64(a.DevImageCap) {
			return &gateway.Error{Code: "DEV_CAP_REACHED", Message: fmt.Sprintf("已达到开发期出图上限（%d 张）", a.DevImageCap), Certainty: "not_dispatched"}
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO provider_usage(id,workspace_id,project_id,run_id,modality,units) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'image',1)`, uuid.NewString(), run.Scope.WorkspaceID, run.Scope.ProjectID, run.ID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *Activities) recordReportedTextUsage(ctx context.Context, run Run, attempt Attempt) error {
	if run.Modality != "text" || attempt.Result.UsageCertainty != "reported" || !usageScopeReady(run) {
		return nil
	}
	units := attempt.Result.InputTokens + attempt.Result.OutputTokens
	if units < 0 {
		return nil
	}
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte("provider-usage:text:"+attempt.OperationID))
	_, err := a.Repo.Pool.Exec(ctx, `INSERT INTO provider_usage(id,workspace_id,project_id,run_id,modality,units) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'text',$5) ON CONFLICT (id) DO NOTHING`, id.String(), run.Scope.WorkspaceID, run.Scope.ProjectID, run.ID, units)
	return err
}

func usageScopeReady(run Run) bool {
	_, workspace := uuid.Parse(run.Scope.WorkspaceID)
	_, project := uuid.Parse(run.Scope.ProjectID)
	_, id := uuid.Parse(run.ID)
	return workspace == nil && project == nil && id == nil
}
