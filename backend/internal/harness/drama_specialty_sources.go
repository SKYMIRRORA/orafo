package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

type dramaSpecialtyCanonEvidence struct {
	ScriptID        string                   `json:"scriptId"`
	ScriptRevision  int64                    `json:"scriptRevision"`
	DocumentDigest  string                   `json:"documentDigest"`
	Document        domain.ScriptDocument    `json:"document"`
	EditorialChecks *dramaStoryContext       `json:"editorialChecks"`
	StoryPoint      DramaSpecialtyStoryPoint `json:"storyPoint"`
	SelectedFactIDs []string                 `json:"selectedFactIds"`
	ProposedChange  string                   `json:"proposedChange,omitempty"`
	Interpretation  string                   `json:"interpretation"`
}

func readDramaSpecialtyCanonTx(ctx context.Context, tx pgx.Tx, scope Scope, target string) (dramaSpecialtyCanonEvidence, error) {
	var out dramaSpecialtyCanonEvidence
	var raw json.RawMessage
	var kind string
	err := tx.QueryRow(ctx, `SELECT d.id::text,d.revision,d.document,e.type FROM script_documents d JOIN creative_entities e ON e.id=d.entity_id AND e.workspace_id=d.workspace_id AND e.project_id=d.project_id AND e.branch_id=d.branch_id WHERE e.id::text=$1 AND e.workspace_id::text=$2 AND e.project_id::text=$3 AND e.branch_id::text=$4 FOR SHARE OF d,e`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&out.ScriptID, &out.ScriptRevision, &raw, &kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, invocationError("DRAMA_SPECIALTY_SOURCE_REQUIRED", "正史专项需要本分支真实结构化原稿及故事状态")
	}
	if err != nil {
		return out, err
	}
	if kind != "script" || drama.StrictDecode(raw, &out.Document) != nil || domain.ValidateScript(out.Document) != nil || out.Document.StoryState == nil || len(out.Document.StoryState.Facts) == 0 {
		return out, invocationError("DRAMA_SPECIALTY_SOURCE_REQUIRED", "原稿缺有效故事状态或正史断言；不以任务要求补写证据")
	}
	checks, err := dramaStoryContextTx(ctx, tx, scope, out.Document, out.ScriptID)
	if err != nil {
		return out, err
	}
	out.EditorialChecks = checks
	out.DocumentDigest = dramaHash(raw)
	out.Interpretation = "author_editorial_records_not_media_observation_or_verified_audience_understanding"
	return out, nil
}

func dramaSpecialtySourceResourcesTx(ctx context.Context, tx pgx.Tx, scope Scope, target string, expected int64, taskType string, selection *DramaSpecialtySelection) (ProductionFrozen, []DramaFrozenResource, error) {
	if err := validateDramaSpecialtySelection(taskType, selection); err != nil {
		return ProductionFrozen{}, nil, err
	}
	var objectID string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM creative_entities WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4 FOR SHARE`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&objectID); err != nil {
		return ProductionFrozen{}, nil, err
	}
	frozen, err := freezeProduction(ctx, tx, scope, ProductionTaskSpec{TargetObjectID: target})
	if err != nil {
		return frozen, nil, err
	}
	if frozen.ObjectRevision != expected {
		return frozen, nil, invocationError("DRAMA_SOURCE_CONFLICT", "专项原目标已换版；没有改取其他目标")
	}
	task, _ := drama.SpecialtyTask(taskType)
	var value any
	id := target
	revision := expected
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	switch task.SourceAdapter {
	case "canon.v1":
		v, e := readDramaSpecialtyCanonTx(ctx, tx, scope, target)
		if e != nil {
			return frozen, nil, e
		}
		pointFound := false
		for _, block := range v.Document.Blocks {
			if block.ID == selection.Canon.StoryPoint.BlockID {
				pointFound = true
			}
		}
		if !pointFound {
			return frozen, nil, invocationError("DRAMA_SPECIALTY_SOURCE_INVALID", "故事点不在当前固定原稿")
		}
		facts := map[string]bool{}
		for _, fact := range v.Document.StoryState.Facts {
			facts[fact.ID] = true
		}
		for _, selected := range selection.Canon.FactIDs {
			if !facts[selected] {
				return frozen, nil, invocationError("DRAMA_SPECIALTY_SOURCE_INVALID", "所选正史断言不在当前原稿")
			}
		}
		v.StoryPoint = selection.Canon.StoryPoint
		v.SelectedFactIDs = selection.Canon.FactIDs
		v.ProposedChange = selection.Canon.ProposedChange
		value, id, revision = v, v.ScriptID, v.ScriptRevision
	case "delivery.v1":
		v, e := data.SpecialtyDeliveryEvidenceTx(ctx, tx, p, scope.ProjectID, scope.BranchID, selection.Delivery.DeliveryRevisionID, selection.Delivery.ReopenedProjectID)
		if e != nil {
			return frozen, nil, e
		}
		value, id, revision = v, v.DeliveryRevisionID, v.Revision
	case "evaluation.v1":
		v, e := data.SpecialtyEvaluationEvidenceTx(ctx, tx, p, scope.ProjectID, scope.BranchID, selection.Evaluation.EvaluationIDs, taskType == "evaluation.version.compare")
		if e != nil {
			return frozen, nil, e
		}
		value = map[string]any{"evaluations": v, "deidentifiedConfirmedByAuthor": true, "interpretation": "selected_original_author_ratings_not_an_experiment_or_automatic_publication"}
		id = selection.Evaluation.EvaluationIDs[0]
		revision = 1
	default:
		return frozen, nil, invocationError("DRAMA_SPECIALTY_UNAVAILABLE", "专项来源适配器未实现")
	}
	raw := marshal(value)
	if len(raw) > 1<<20 {
		return frozen, nil, invocationError("DRAMA_SPECIALTY_SOURCE_TOO_LARGE", "专项完整原来源超过1MiB，不截断后声称完整")
	}
	envelope := dramaSpecialtySource{SourceSchema: task.SourceAdapter, DataJSON: string(raw)}
	body := marshal(envelope)
	return frozen, []DramaFrozenResource{{InputRefID: "specialty-source", Kind: "specialty_evidence", ID: id, Revision: revision, Digest: dramaHash(json.RawMessage(body)), Data: body}}, nil
}

func resolveDramaSpecialtyContext(taskType string, selection *DramaSpecialtySelection) (*DramaSpecialtyContext, error) {
	if err := validateDramaSpecialtySelection(taskType, selection); err != nil {
		return nil, err
	}
	if selection == nil {
		return nil, nil
	}
	task, _ := drama.SpecialtyTask(taskType)
	profile, err := creativeteam.ResolveSpecialtyProfile(selection.ProfileRef, taskType, task.RoleID)
	if err != nil {
		return nil, err
	}
	return &DramaSpecialtyContext{Selection: *selection, Profile: profile}, nil
}
