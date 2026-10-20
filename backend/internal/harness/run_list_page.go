package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"strconv"
	"time"

	"github.com/google/uuid"
)

type RunListPage struct {
	Runs       []Run  `json:"runs"`
	NextCursor string `json:"nextCursor,omitempty"`
}

type runListCursor struct {
	Version   int       `json:"v"`
	Workspace string    `json:"w"`
	Project   string    `json:"p"`
	Branch    string    `json:"b"`
	CreatedAt time.Time `json:"t"`
	ID        string    `json:"id"`
}

func runListLimit(raw string) (int, error) {
	if raw == "" {
		return 100, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 100 {
		return 0, &RuntimeError{"INVALID_RUN_PAGE", "Run page limit must be an integer between 1 and 100"}
	}
	return n, nil
}

func decodeRunListCursor(raw, workspace, project, branch string) (runListCursor, error) {
	invalid := func() (runListCursor, error) {
		return runListCursor{}, &RuntimeError{"INVALID_RUN_CURSOR", "Run cursor is invalid or belongs to another project or branch"}
	}
	if raw == "" {
		return runListCursor{}, nil
	}
	if len(raw) > 1024 {
		return invalid()
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return invalid()
	}
	var value runListCursor
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&value) != nil || value.Version != 1 || value.Workspace != workspace || value.Project != project || value.Branch != branch || value.CreatedAt.IsZero() || uuid.Validate(value.ID) != nil {
		return invalid()
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return invalid()
	}
	return value, nil
}

const runListScanBatch = 100

// ListBranchPage applies the caller's current read policy before counting rows
// or creating a cursor. Its public boundary must never identify a hidden Run.
// Raw keyset batches are closed before visibility checks may query the pool.
// A long hidden history may require several batches, each cancellable by ctx.
func (r *Repository) ListBranchPage(ctx context.Context, workspace, project, branch, cursor string, limit int, visible func(Run) bool) (RunListPage, error) {
	page := RunListPage{Runs: []Run{}}
	if limit < 1 || limit > 100 {
		return page, &RuntimeError{"INVALID_RUN_PAGE", "Run page limit must be between 1 and 100"}
	}
	after, err := decodeRunListCursor(cursor, workspace, project, branch)
	if err != nil {
		return page, err
	}
	if visible == nil {
		return page, &RuntimeError{"AUTH_UNAVAILABLE", "Run pagination requires the current visibility policy"}
	}
	for {
		if err := ctx.Err(); err != nil {
			return RunListPage{}, err
		}
		batch, err := r.listBranchPageBatch(ctx, workspace, project, branch, after)
		if err != nil {
			return RunListPage{}, err
		}
		for _, run := range batch {
			if err := ctx.Err(); err != nil {
				return RunListPage{}, err
			}
			// The SQL tuple predicate strictly advances over immutable raw keys.
			if after.ID == run.ID && after.CreatedAt.Equal(run.CreatedAt) {
				return RunListPage{}, &RuntimeError{"INVALID_RUN_CURSOR", "Run pagination did not advance"}
			}
			after.ID, after.CreatedAt = run.ID, run.CreatedAt
			allowed := visible(run)
			if err := ctx.Err(); err != nil {
				return RunListPage{}, err
			}
			if !allowed {
				continue
			}
			if len(page.Runs) == limit {
				last := page.Runs[len(page.Runs)-1]
				b, err := json.Marshal(runListCursor{Version: 1, Workspace: workspace, Project: project, Branch: branch, CreatedAt: last.CreatedAt, ID: last.ID})
				if err != nil {
					return RunListPage{}, err
				}
				page.NextCursor = base64.RawURLEncoding.EncodeToString(b)
				return page, nil
			}
			page.Runs = append(page.Runs, run)
		}
		if len(batch) < runListScanBatch {
			return page, nil
		}
	}
}

func (r *Repository) listBranchPageBatch(ctx context.Context, workspace, project, branch string, after runListCursor) ([]Run, error) {
	rows, err := r.Pool.Query(ctx, `SELECT `+runColumns+` FROM runtime_runs
		WHERE workspace_id=$1 AND project_id=$2 AND NOT (data ? 'experiment')
		AND ($3='' OR data #>> '{scope,branchId}'=$3)
		AND ($4='' OR (created_at,id)<($5::timestamptz,$4))
		ORDER BY created_at DESC,id DESC LIMIT $6`, workspace, project, branch, after.ID, after.CreatedAt, runListScanBatch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	batch := make([]Run, 0, runListScanBatch)
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		batch = append(batch, run)
	}
	return batch, rows.Err()
}
