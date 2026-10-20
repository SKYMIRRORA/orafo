package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func storyMethodPlanTx(ctx context.Context, q branchQuery, id string) (bool, error) {
	var bound bool
	e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM story_method_invocations WHERE invocation_id=$1)`, id).Scan(&bound)
	return bound, e
}

type StoryMethodItemV1 struct {
	ID               string                            `json:"id"`
	Key              string                            `json:"key"`
	Kind             string                            `json:"kind"`
	EntityID         *string                           `json:"entityId"`
	Revision         int64                             `json:"revision"`
	Generation       int                               `json:"generation"`
	State            string                            `json:"state"`
	RunID            *string                           `json:"runId"`
	SelectedResultID *string                           `json:"selectedResultId"`
	Reason           string                            `json:"reason"`
	RequirementIDs   []string                          `json:"requirementIds"`
	ImportedFrom     *domain.StoryMethodImportSourceV1 `json:"importedFrom,omitempty"`
}
type StoryMethodGroupV1 struct {
	ID               string              `json:"id"`
	Key              string              `json:"key"`
	Revision         int64               `json:"revision"`
	State            string              `json:"state"`
	Blockers         []string            `json:"blockers"`
	AcceptedResultID *string             `json:"acceptedResultId"`
	Items            []StoryMethodItemV1 `json:"items"`
}
type StoryMethodInvocationV1 struct {
	SchemaVersion int                                 `json:"schemaVersion"`
	Kind          string                              `json:"kind"`
	InvocationID  string                              `json:"invocationId"`
	Identity      domain.FilmIdentityV1               `json:"identity"`
	Revision      int64                               `json:"revision"`
	Lifecycle     string                              `json:"lifecycle"`
	State         State                               `json:"state"`
	Reason        string                              `json:"reason"`
	Control       string                              `json:"control"`
	RunID         string                              `json:"runId"`
	Groups        []StoryMethodGroupV1                `json:"groups"`
	Source        *domain.StoryMethodSourceSnapshotV1 `json:"source"`
	SourceDigest  string                              `json:"sourceDigest"`
	Admission     *StoryMethodAdmissionV1             `json:"admission"`
	Package       *StoryMethodPackageV1               `json:"package"`
}

func (r *Repository) StoryMethodInvocation(ctx context.Context, scope Scope, id string) (StoryMethodInvocationV1, error) {
	out := StoryMethodInvocationV1{SchemaVersion: 1, Kind: "story-method-invocation", InvocationID: id, Identity: domain.FilmIdentityV1{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID}, Groups: []StoryMethodGroupV1{}}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	var actor string
	var head *string
	e = tx.QueryRow(ctx, `SELECT i.revision,p.actor_id::text,p.run_id::text,r.state,r.reason,i.control,i.source_head_id::text FROM story_method_invocations i JOIN production_plans p ON p.id=i.invocation_id JOIN runtime_runs r ON r.id=p.run_id WHERE i.invocation_id=$1 AND p.workspace_id=$2 AND p.project_id=$3 AND p.branch_id=$4`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&out.Revision, &actor, &out.RunID, &out.State, &out.Reason, &out.Control, &head)
	if e != nil {
		return out, e
	}
	if actor == scope.ActorID {
		v, e := scanStoryMethodAdmission(tx.QueryRow(ctx, `SELECT `+storyMethodAdmissionColumns+` FROM story_method_invocation_admissions WHERE invocation_id=$1`, id))
		if e != nil {
			return out, e
		}
		if v.Scope != invocationIdentity(scope) {
			return out, pgx.ErrNoRows
		}
		out.Admission = &v
	}
	if e = tx.QueryRow(ctx, `SELECT lifecycle FROM story_method_invocations WHERE invocation_id=$1`, id).Scan(&out.Lifecycle); e != nil {
		return out, e
	}
	if head != nil {
		var raw []byte
		if e = tx.QueryRow(ctx, `SELECT snapshot,snapshot_digest FROM story_method_source_lineage WHERE id=$1 AND invocation_id=$2`, *head, id).Scan(&raw, &out.SourceDigest); e != nil {
			return out, e
		}
		var source domain.StoryMethodSourceSnapshotV1
		if e = json.Unmarshal(raw, &source); e != nil {
			return out, e
		}
		digest, e := domain.StoryMethodSnapshotDigest(source)
		if e != nil || digest != out.SourceDigest || source.Identity != out.Identity {
			return out, invocationError("STORY_METHOD_SOURCE_UNVERIFIABLE", "固定来源记录无法核对")
		}
		out.Source = &source
	} else {
		if e = tx.QueryRow(ctx, `SELECT initial_source_digest FROM story_method_invocations WHERE invocation_id=$1`, id).Scan(&out.SourceDigest); e != nil {
			return out, e
		}
	}
	rows, e := tx.Query(ctx, `SELECT id::text,stage_key,revision,state,blockers,accepted_result_id::text FROM story_method_groups WHERE invocation_id=$1 ORDER BY ordinal`, id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var group StoryMethodGroupV1
		var raw []byte
		if e = rows.Scan(&group.ID, &group.Key, &group.Revision, &group.State, &raw, &group.AcceptedResultID); e != nil {
			rows.Close()
			return out, e
		}
		if e = json.Unmarshal(raw, &group.Blockers); e != nil {
			rows.Close()
			return out, e
		}
		group.Items = []StoryMethodItemV1{}
		out.Groups = append(out.Groups, group)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(out.Groups) != 6 {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "方法阶段记录不完整")
	}
	for i := range out.Groups {
		group := &out.Groups[i]
		rows, e := tx.Query(ctx, `SELECT i.id::text,i.item_key,i.kind,i.entity_id::text,i.revision,i.generation,i.state,i.run_id::text,i.selected_result_id::text,i.reason,i.requirement_ids,r.proof->'importedFrom' FROM story_method_items i LEFT JOIN story_method_results r ON r.id=i.selected_result_id AND r.invocation_id=i.invocation_id WHERE i.invocation_id=$1 AND i.group_id=$2 ORDER BY i.ordinal,i.id`, id, group.ID)
		if e != nil {
			return out, e
		}
		for rows.Next() {
			var item StoryMethodItemV1
			var raw, imported []byte
			if e = rows.Scan(&item.ID, &item.Key, &item.Kind, &item.EntityID, &item.Revision, &item.Generation, &item.State, &item.RunID, &item.SelectedResultID, &item.Reason, &raw, &imported); e != nil {
				rows.Close()
				return out, e
			}
			if e = json.Unmarshal(raw, &item.RequirementIDs); e != nil {
				rows.Close()
				return out, e
			}
			if len(imported) > 0 {
				if e = json.Unmarshal(imported, &item.ImportedFrom); e != nil {
					rows.Close()
					return out, e
				}
			}
			group.Items = append(group.Items, item)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
	}
	var rawPackage []byte
	var packageHash string
	if e = tx.QueryRow(ctx, `SELECT manifest,manifest_sha256 FROM story_method_packages WHERE invocation_id=$1`, id).Scan(&rawPackage, &packageHash); e != nil && e != pgx.ErrNoRows {
		return out, e
	}
	if e == nil {
		var pack StoryMethodPackageV1
		if json.Unmarshal(rawPackage, &pack) != nil || pack.SchemaVersion != 1 || pack.Kind != "story-method-result-package" || pack.InvocationID != id || pack.Identity != out.Identity || pack.ManifestSHA256 != packageHash || len(pack.GroupResults) != 6 {
			return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原方法结果包记录无法核对")
		}
		pack.ManifestSHA256 = ""
		if textRevisionHash(pack) != packageHash {
			return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原方法结果包摘要不一致")
		}
		pack.ManifestSHA256 = packageHash
		out.Package = &pack
	}
	return out, tx.Commit(ctx)
}
