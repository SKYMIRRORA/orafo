package harness

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"orafo/internal/drama"
)

func dramaDirectorCandidateResource(b DramaTaskBinding) *DramaFrozenResource {
	var found *DramaFrozenResource
	for i := range b.Resources {
		r := &b.Resources[i]
		if r.InputRefID != "candidate-source" {
			continue
		}
		if found != nil {
			return nil
		}
		found = r
	}
	if found == nil || found.Kind != "production_artifact" || !json.Valid(found.Data) || found.Digest != dramaHash(json.RawMessage(found.Data)) {
		return nil
	}
	return found
}

func dramaDirectorInputRead(b DramaTaskBinding, args json.RawMessage, callID string) (json.RawMessage, error) {
	var in struct {
		InputRefID string `json:"inputRefId"`
	}
	if err := drama.StrictDecode(args, &in); err != nil {
		return nil, err
	}
	if !dramaDirectorTask(b) || b.TaskType != "shot.revise" {
		return nil, invocationError("DRAMA_DIRECTOR_TASK_DENIED", "导演候选读取只属于 shot.revise")
	}
	if in.InputRefID != "candidate-source" {
		return nil, invocationError("DRAMA_RESOURCE_DENIED", "导演输入读取仅覆盖冻结的候选来源")
	}
	resource := dramaDirectorCandidateResource(b)
	if resource == nil {
		return nil, invocationError("DRAMA_RESOURCE_INVALID", "本代 shot.revise 没有可核对的冻结候选")
	}
	read := professionalRead{InputRefID: resource.InputRefID, SourceDigest: resource.Digest, Data: resource.Data}
	read.Coverage.ReadReceiptID = callID
	read.Coverage.Complete = true
	return marshal(read), nil
}

// Frozen candidate metadata is not evidence. shot.revise must actually read
// candidate-source through the issued input.read before any propose/result.
func validateDramaDirectorCandidateReadTx(ctx context.Context, tx pgx.Tx, b DramaTaskBinding) error {
	if b.TaskType != "shot.revise" {
		return nil
	}
	resource := dramaDirectorCandidateResource(b)
	if resource == nil {
		for _, r := range b.Resources {
			if r.InputRefID == "candidate-source" {
				return invocationError("DRAMA_DIRECTOR_CANDIDATE_INVALID", "shot.revise 候选来源固定损坏或重复")
			}
		}
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT result FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2 AND operation_id=$3 AND status='succeeded' AND input_digest=$4`, b.TaskID, b.Generation, drama.DirectorInputReadOperation, b.InputDigest)
	if err != nil {
		return err
	}
	defer rows.Close()
	covered := false
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return err
		}
		var read professionalRead
		if json.Unmarshal(raw, &read) != nil || !read.Coverage.Complete || read.Coverage.ReadReceiptID == "" {
			continue
		}
		if read.InputRefID == resource.InputRefID && read.SourceDigest == resource.Digest && dramaHash(read.Data) == resource.Digest {
			covered = true
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if !covered {
		return invocationError("DRAMA_DIRECTOR_CANDIDATE_READ_REQUIRED", "shot.revise 提交前须实际读取冻结的 candidate-source")
	}
	return nil
}
