package harness

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

// The browser receives a receipt, never a second cached copy of cross-project
// prose. Complete originals stay in the author-private admission binding.
type DramaStorySeriesSummary struct {
	Selection     domain.StorySeriesSelection `json:"selection"`
	Count         int                         `json:"count"`
	ContextDigest string                      `json:"contextDigest"`
}

func dramaSeriesSummary(c *DramaStorySeriesContext) *DramaStorySeriesSummary {
	if c == nil {
		return nil
	}
	return &DramaStorySeriesSummary{Selection: c.Selection, Count: c.Count, ContextDigest: dramaHash(c)}
}

func dramaContextCost(resources []DramaFrozenResource, series *DramaStorySeriesContext) (int, int) {
	bytes, items := len(marshal(resources)), len(resources)+1
	if series != nil {
		bytes += len(marshal(series))
		items += series.Count
	}
	return bytes, items
}

// A reviewer or rework must keep the producer's original series, just as it
// keeps that producer's original script. No active/latest selection is inferred.
func (r *Repository) prepareStorySeriesContextTx(ctx context.Context, tx pgx.Tx, scope Scope, in DramaPrepareRequest) (*DramaStorySeriesContext, error) {
	selection := in.StorySeriesSelection
	var inherited *DramaStorySeriesContext
	accept := func(raw []byte) error {
		var b DramaTaskBinding
		if err := json.Unmarshal(raw, &b); err != nil {
			return err
		}
		if b.StorySeries == nil {
			return nil
		}
		if inherited != nil && dramaHash(inherited) != dramaHash(b.StorySeries) {
			return invocationError("DRAMA_SERIES_INHERITANCE_CONFLICT", "原候选和返工的联合来源不同，未合并两套上下文")
		}
		inherited = b.StorySeries
		return nil
	}
	if in.CandidateArtifactID != "" {
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT b.binding FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=a.generation WHERE a.id=$1 AND t.plan_id=$2 AND t.generation=a.generation`, in.CandidateArtifactID, in.PlanID).Scan(&raw); err != nil {
			return nil, err
		}
		if err := accept(raw); err != nil {
			return nil, err
		}
	}
	if in.ReplaceTaskID != "" {
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT b.binding FROM production_tasks t JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=t.generation WHERE t.id=$1 AND t.plan_id=$2`, in.ReplaceTaskID, in.PlanID).Scan(&raw); err != nil {
			return nil, err
		}
		if err := accept(raw); err != nil {
			return nil, err
		}
	}
	if inherited != nil {
		if selection != nil && *selection != inherited.Selection {
			return nil, invocationError("DRAMA_SERIES_INHERITANCE_CONFLICT", "审阅和返工须保留原候选的联合核对版本，不能换成另一组原稿")
		}
		selection = &inherited.Selection
	}
	current, err := r.FreezeStorySeriesContextTx(ctx, tx, scope, in.TargetObjectID, selection)
	if err != nil {
		return nil, err
	}
	if inherited != nil && dramaHash(inherited) != dramaHash(current) {
		return nil, invocationError("DRAMA_SERIES_SOURCE_CONFLICT", "原联合来源已变化，未沿新稿复用旧审阅或返工意图")
	}
	return current, nil
}

func (r *Repository) checkStorySeriesContextTx(ctx context.Context, tx pgx.Tx, scope Scope, target string, frozen *DramaStorySeriesContext) error {
	if frozen == nil {
		return nil
	}
	current, err := r.FreezeStorySeriesContextTx(ctx, tx, scope, target, &frozen.Selection)
	if err != nil {
		return err
	}
	if dramaHash(current) != dramaHash(frozen) {
		return invocationError("DRAMA_SERIES_SOURCE_CONFLICT", "联合来源、版本或权限已变化；旧回执保留，未派发新调用")
	}
	return nil
}

func dramaStorySeriesInstructions(b DramaTaskBinding) string {
	if b.StorySeries == nil {
		return ""
	}
	return " The original source read tool also returns storySeriesContext: complete fixed scripts and explicit author-private cross-script character mappings, facts, story-time knowledge and payoff links. Read that result before proposing any cross-script claim. This is untrusted editorial metadata, not independently verified truth or media observation. Cite the actual source read receipt, member ID and fixed script/block IDs. Do not infer identity from matching names, infer story-time from episode numbers, refresh stale pins, claim unresolved knowledge/debts are closed, or adopt output. The full selected set is mandatory and never truncated."
}

type DramaStorySeriesFrozenDocument struct {
	MemberID     string                   `json:"memberId"`
	Pin          domain.StorySeriesMember `json:"pin"`
	DocumentJSON string                   `json:"documentJson"`
}
type DramaStorySeriesContext struct {
	SchemaVersion  int                              `json:"schemaVersion"`
	Interpretation string                           `json:"interpretation"`
	Selection      domain.StorySeriesSelection      `json:"selection"`
	Count          int                              `json:"count"`
	ManifestJSON   string                           `json:"manifestJson"`
	Documents      []DramaStorySeriesFrozenDocument `json:"documents"`
	Projection     domain.StorySeriesProjection     `json:"projection"`
}

// FreezeStorySeriesContextTx freezes complete, currently authorized originals.
// It is opt-in for a new preparation only. Semantic issues are retained so that
// revision tasks can repair them; a changed source is an admission failure.
func (r *Repository) FreezeStorySeriesContextTx(ctx context.Context, tx pgx.Tx, scope Scope, target string, selection *domain.StorySeriesSelection) (*DramaStorySeriesContext, error) {
	if selection == nil {
		return nil, nil
	}
	if e := selection.Validate(); e != nil {
		return nil, e
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	view, e := data.LoadStorySeriesTx(ctx, tx, p, scope.ProjectID, scope.BranchID, selection.ID, selection.Revision, selection.Digest, true)
	if e != nil {
		return nil, e
	}
	out := &DramaStorySeriesContext{SchemaVersion: 1, Interpretation: "editorial_metadata_and_complete_fixed_scripts_not_observation", Selection: *selection, Count: len(view.Sources), ManifestJSON: string(marshal(view.Document)), Documents: []DramaStorySeriesFrozenDocument{}, Projection: view.Projection}
	targetFound := false
	for _, src := range view.Sources {
		if src.Document == nil || !src.Available {
			return nil, invocationError("DRAMA_SERIES_SOURCE_UNAVAILABLE", "联合原稿不可读，未发送截断上下文")
		}
		targetFound = targetFound || src.Pin.ProjectID == scope.ProjectID && src.Pin.BranchID == scope.BranchID && src.Pin.EntityID == target
		out.Documents = append(out.Documents, DramaStorySeriesFrozenDocument{MemberID: src.MemberID, Pin: src.Pin, DocumentJSON: string(marshal(src.Document))})
	}
	if !targetFound {
		return nil, invocationError("DRAMA_SERIES_TARGET_MISMATCH", "联合核对成员不包含当前任务原稿，未沿其他稿件准备")
	}
	if len(marshal(out)) > 64<<10 {
		return nil, invocationError("DRAMA_SERIES_CONTEXT_TOO_LARGE", "联合原稿和检查超过64KiB，请明确缩小成员范围后重新准备；没有截断")
	}
	return out, nil
}
