package harness

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/drama"
	"orafo/internal/gateway"
)

type dramaScriptBlock struct {
	BlockID   string  `json:"blockId"`
	Kind      string  `json:"kind"`
	SceneID   string  `json:"sceneId"`
	SpeakerID *string `json:"speakerId"`
	Text      string  `json:"text"`
}
type dramaReadCoverage struct {
	ReadReceiptID string   `json:"readReceiptId"`
	Complete      bool     `json:"complete"`
	CoveredIDs    []string `json:"coveredIds"`
	OmittedIDs    []string `json:"omittedIds"`
}
type dramaBlockRead struct {
	StorySeriesContext *DramaStorySeriesContext `json:"storySeriesContext,omitempty"`
	StoryStateContext  *dramaStoryContext       `json:"storyStateContext,omitempty"`
	ScriptRefID        string                   `json:"scriptRefId"`
	ScriptRevision     int64                    `json:"scriptRevision"`
	DocumentDigest     string                   `json:"documentDigest"`
	Blocks             []dramaScriptBlock       `json:"blocks"`
	SceneIDs           []string                 `json:"sceneIds"`
	Coverage           dramaReadCoverage        `json:"coverage"`
	NextCursor         *string                  `json:"nextCursor"`
}
type dramaReadArgs struct {
	InputRefID string   `json:"inputRefId"`
	BlockIDs   []string `json:"blockIds"`
	Cursor     string   `json:"cursor"`
	MaxBlocks  int      `json:"maxBlocks"`
}
type dramaPageCursor struct {
	InputRefID      string `json:"inputRefId"`
	InputDigest     string `json:"inputDigest"`
	SourceDigest    string `json:"sourceDigest"`
	SelectionDigest string `json:"selectionDigest"`
	Offset          int    `json:"offset"`
}

func dramaRuntimeHash(value any) string { return fmt.Sprintf("%x", sha256.Sum256(marshal(value))) }

func (a *Activities) executeDramaAgentTool(ctx context.Context, run Run, step int, call gateway.ToolCall) (gateway.Message, error) {
	out := gateway.Message{Role: "tool", ToolCallID: call.ID}
	if call.Type != "function" || !councilCallID.MatchString(call.ID) {
		return out, invocationError("DRAMA_TOOL_SCHEMA_INVALID", "工具编号与调用类型无效")
	}
	binding, err := a.Repo.DramaContext(ctx, run)
	if err != nil {
		return out, err
	}
	operations, err := dramaBindingOperations(binding)
	if err != nil {
		return out, err
	}
	operation := ""
	for _, candidate := range operations {
		if strings.ReplaceAll(candidate.OperationID, ".", "_") == call.Function.Name && run.Scope.AllowsTool(candidate.OperationID) {
			operation = candidate.OperationID
			break
		}
	}
	if operation == "" {
		return out, invocationError("DRAMA_TOOL_DENIED", "工具不属于原任务的已实现白名单")
	}
	args := json.RawMessage(call.Function.Arguments)
	if err = drama.ValidateArguments(operation, args); err != nil {
		return out, err
	}
	result, err := a.Repo.ExecuteDramaTool(ctx, run, step, call.ID, operation, args, func(tx pgx.Tx, current DramaTaskBinding) (json.RawMessage, error) {
		var result json.RawMessage
		if operation == drama.WritingPlanReadOperation {
			var err error
			result, err = dramaWritingPlanRead(current, args, call.ID)
			if err != nil {
				return nil, err
			}
		} else if operation == drama.SpecialtyReadOperation {
			var err error
			result, err = dramaSpecialtyReadInput(current, args, call.ID)
			if err != nil {
				return nil, err
			}
		} else if operation == "drama.professional.input.read" {
			var err error
			result, err = dramaProfessionalRead(current, args, call.ID)
			if err != nil {
				return nil, err
			}
		} else if operation == "drama.script.revision.read" {
			var request dramaReadArgs
			if err := json.Unmarshal(args, &request); err != nil {
				return nil, err
			}
			previous, err := a.Repo.DramaReadReceiptsTx(ctx, tx, current)
			if err != nil {
				return nil, err
			}
			read, err := dramaReadFrozen(current, request, call.ID, previous)
			if err != nil {
				return nil, err
			}
			result = marshal(read)
		} else if operation == "drama.capabilities.read" {
			var e error
			result, e = dramaDirectorReadCapabilities(current, args)
			if e != nil {
				return nil, e
			}
		} else if operation == drama.DirectorInputReadOperation {
			var e error
			result, e = dramaDirectorInputRead(current, args, call.ID)
			if e != nil {
				return nil, e
			}
		} else {
			var request struct {
				ExpectedInputDigest string          `json:"expectedInputDigest"`
				Payload             json.RawMessage `json:"payload"`
				ReplacesProposalID  string          `json:"replacesProposalId"`
			}
			if err := json.Unmarshal(args, &request); err != nil {
				return nil, err
			}
			if request.ExpectedInputDigest != current.InputDigest {
				return nil, invocationError("DRAMA_INPUT_DIGEST_MISMATCH", "提案不属于当前固定输入")
			}
			if err := validateWritingPlanReadsTx(ctx, tx, current); err != nil {
				return nil, err
			}
			receipts, err := a.Repo.DramaReadReceiptsTx(ctx, tx, current)
			if err != nil {
				return nil, err
			}
			if isSpecialtyTask(current.TaskType) {
				err = validateDramaSpecialtyEvidence(current, request.Payload, receipts)
			} else if isProfessionalTask(current.TaskType) {
				err = validateProfessionalEvidence(current, request.Payload, receipts)
			} else if current.RoleID == "director" {
				err = validateDramaDirectorEvidenceTx(ctx, tx, current, operation, request.Payload, receipts)
			} else {
				err = validateDramaEvidence(current, request.Payload, receipts)
			}
			if err != nil {
				return nil, err
			}
			if request.ReplacesProposalID != "" {
				// Replacing an arbitrary report is not a write privilege. This
				// first batch uses a new generation for semantic rework.
				return nil, invocationError("DRAMA_REPLACEMENT_REQUIRES_REWORK", "已有提案的修订须经原返工命令新代次")
			}
			id, err := a.Repo.SaveDramaProposalTx(ctx, tx, current, call.ID, operation, request.Payload)
			if err != nil {
				return nil, err
			}
			task, err := drama.Task(current.TaskType)
			if err != nil {
				return nil, err
			}
			result = marshal(map[string]any{"proposalRefId": id, "outputType": task.OutputType, "state": "submitted", "inputDigest": current.InputDigest, "notApplied": true})
		}
		if err := drama.ValidateResult(operation, result); err != nil {
			return nil, err
		}
		return result, nil
	})
	if err != nil {
		return out, err
	}
	out.Content = string(result)
	return out, nil
}

// A cursor must have been issued in an actual durable read receipt in this
// generation. Its opaque fields alone never authorize an offset or resource.
func dramaReadFrozen(binding DramaTaskBinding, args dramaReadArgs, callID string, previous []json.RawMessage) (dramaBlockRead, error) {
	var resource *DramaFrozenResource
	for i := range binding.Resources {
		if binding.Resources[i].InputRefID == args.InputRefID {
			resource = &binding.Resources[i]
			break
		}
	}
	if resource == nil || resource.Kind == "production_artifact" {
		return dramaBlockRead{}, invocationError("DRAMA_RESOURCE_DENIED", "正文工具只读取本任务固定正文资源")
	}
	var source dramaBlockRead
	if json.Unmarshal(resource.Data, &source) != nil || source.ScriptRevision < 1 || len(source.Blocks) == 0 {
		return source, invocationError("DRAMA_RESOURCE_INVALID", "固定来源不是可读取的完整正文视图")
	}
	if err := drama.ValidateResult("drama.script.revision.read", resource.Data); err != nil {
		return source, err
	}
	selection := append([]string(nil), args.BlockIDs...)
	sort.Strings(selection)
	wanted := map[string]bool{}
	for _, id := range selection {
		if wanted[id] {
			return source, invocationError("DRAMA_BLOCK_SELECTION_INVALID", "正文范围包含重复块")
		}
		wanted[id] = true
	}
	blocks := []dramaScriptBlock{}
	all := len(selection) == 0
	for _, block := range source.Blocks {
		if all || wanted[block.BlockID] {
			blocks = append(blocks, block)
		}
		delete(wanted, block.BlockID)
	}
	if len(wanted) > 0 {
		return source, invocationError("DRAMA_BLOCK_SELECTION_INVALID", "正文范围包含不存在的固定块")
	}
	selectionDigest := dramaRuntimeHash(selection)
	start := 0
	if args.Cursor != "" {
		issued := false
		for _, raw := range previous {
			var old dramaBlockRead
			if json.Unmarshal(raw, &old) == nil && old.NextCursor != nil && *old.NextCursor == args.Cursor {
				issued = true
				break
			}
		}
		cursorBytes, err := base64.RawURLEncoding.DecodeString(args.Cursor)
		var cursor dramaPageCursor
		if !issued || err != nil || json.Unmarshal(cursorBytes, &cursor) != nil || cursor.InputRefID != resource.InputRefID || cursor.SourceDigest != resource.Digest || cursor.InputDigest != binding.InputDigest || cursor.SelectionDigest != selectionDigest || cursor.Offset < 1 || cursor.Offset >= len(blocks) {
			return source, invocationError("DRAMA_CURSOR_INVALID", "翻页必须沿当前代次原读取回执的固定资源与范围")
		}
		start = cursor.Offset
	}
	count := args.MaxBlocks
	if count == 0 {
		count = 50
	}
	if count < 1 || count > 100 {
		return source, invocationError("DRAMA_PAGE_LIMIT_INVALID", "正文分页上限为1至100块")
	}
	end := start + count
	if end > len(blocks) {
		end = len(blocks)
	}
	if resource.InputRefID == "script-source" {
		source.StorySeriesContext = binding.StorySeries
	}
	source.Blocks = blocks[start:end]
	source.SceneIDs = []string{}
	source.Coverage = dramaReadCoverage{ReadReceiptID: "read-" + dramaRuntimeHash([]any{binding.TaskID, binding.Generation, callID})[:40], Complete: end == len(blocks), CoveredIDs: []string{}, OmittedIDs: []string{}}
	seenScenes := map[string]bool{}
	for _, block := range source.Blocks {
		source.Coverage.CoveredIDs = append(source.Coverage.CoveredIDs, block.BlockID)
		if !seenScenes[block.SceneID] {
			source.SceneIDs = append(source.SceneIDs, block.SceneID)
			seenScenes[block.SceneID] = true
		}
	}
	for _, block := range blocks[end:] {
		source.Coverage.OmittedIDs = append(source.Coverage.OmittedIDs, block.BlockID)
	}
	source.NextCursor = nil
	if end < len(blocks) {
		cursor := base64.RawURLEncoding.EncodeToString(marshal(dramaPageCursor{InputRefID: resource.InputRefID, InputDigest: binding.InputDigest, SourceDigest: resource.Digest, SelectionDigest: selectionDigest, Offset: end}))
		source.NextCursor = &cursor
	}
	return source, nil
}

func (r *Repository) ValidateDramaResultEvidence(ctx context.Context, run Run, payload json.RawMessage) error {
	binding, err := r.DramaContext(ctx, run)
	if err != nil {
		return err
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = validateWritingPlanReadsTx(ctx, tx, binding); err != nil {
		return err
	}
	receipts, err := r.DramaReadReceiptsTx(ctx, tx, binding)
	if err != nil {
		return err
	}
	if isSpecialtyTask(binding.TaskType) {
		return validateDramaSpecialtyFinalTx(ctx, tx, binding, payload)
	}
	if isProfessionalTask(binding.TaskType) {
		if err = validateProfessionalEvidence(binding, payload, receipts); err != nil {
			return err
		}
		return validateProfessionalFinalTx(ctx, tx, binding, payload)
	}
	if binding.RoleID == "director" {
		return validateDramaDirectorEvidenceTx(ctx, tx, binding, "drama.role.result", payload, receipts)
	}
	return validateDramaEvidence(binding, payload, receipts)
}

func validateDramaEvidence(binding DramaTaskBinding, payload json.RawMessage, receipts []json.RawMessage) error {
	refs := map[string]DramaFrozenResource{}
	allBlocks := map[string]bool{}
	requiredReads := map[string]map[string]bool{}
	for _, resource := range binding.Resources {
		refs[resource.InputRefID] = resource
		var read dramaBlockRead
		if json.Unmarshal(resource.Data, &read) == nil {
			if len(read.Blocks) > 0 {
				key := dramaRuntimeHash([]any{read.ScriptRefID, read.ScriptRevision, read.DocumentDigest})
				requiredReads[key] = map[string]bool{}
				for _, block := range read.Blocks {
					requiredReads[key][block.BlockID] = true
				}
			}
			for _, block := range read.Blocks {
				allBlocks[block.BlockID] = true
			}
		}
	}
	var manifest struct {
		Anchors []struct {
			AnchorID string `json:"anchorId"`
			Value    struct {
				ScriptID string `json:"scriptId"`
				BlockID  string `json:"blockId"`
			} `json:"value"`
		} `json:"anchors"`
	}
	_ = json.Unmarshal(binding.Manifest, &manifest)
	readIDs := map[string]bool{}
	covered := map[string]bool{}
	for _, raw := range receipts {
		var read dramaBlockRead
		if json.Unmarshal(raw, &read) != nil {
			return invocationError("DRAMA_READ_RECEIPT_INVALID", "原读取回执无法核对")
		}
		readIDs[read.Coverage.ReadReceiptID] = true
		for _, id := range read.Coverage.CoveredIDs {
			covered[id] = true
			key := dramaRuntimeHash([]any{read.ScriptRefID, read.ScriptRevision, read.DocumentDigest})
			if expected := requiredReads[key]; expected != nil {
				delete(expected, id)
			}
		}
	}
	if len(readIDs) == 0 {
		return invocationError("DRAMA_READ_REQUIRED", "岗位提交前必须实际读取固定正文")
	}
	for _, missing := range requiredReads {
		if len(missing) > 0 {
			return invocationError("DRAMA_READ_COVERAGE_INCOMPLETE", "本批岗位要求完整读取已冻结正文；缺失范围不得由摘要或其他来源替代")
		}
	}
	if binding.RoleID == "script_reviewer" {
		var review struct {
			ReviewedRefID string `json:"reviewedRefId"`
			Coverage      struct {
				ReadReceiptIDs []string `json:"readReceiptIds"`
				OmittedTargets []string `json:"omittedTargets"`
			} `json:"coverage"`
			ReviewScope struct {
				BlockIDs []string `json:"blockIds"`
			} `json:"reviewScope"`
			Criteria []struct {
				Outcome   string   `json:"outcome"`
				AnchorIDs []string `json:"anchorIds"`
			} `json:"criteria"`
			Findings []struct {
				AnchorIDs   []string `json:"anchorIds"`
				EvidenceIDs []string `json:"evidenceIds"`
			} `json:"findings"`
			Resolved []string `json:"resolvedFindingIds"`
		}
		if json.Unmarshal(payload, &review) != nil {
			return invocationError("DRAMA_REVIEW_INVALID", "审校输出无法读取")
		}
		subject, ok := refs[review.ReviewedRefID]
		if !ok {
			return invocationError("DRAMA_REVIEW_SCOPE_INVALID", "受审对象必须来自固定资料键")
		}
		if subject.Kind == "production_artifact" {
			found := false
			for _, resource := range binding.Resources {
				if resource.Kind == "candidate_script" && resource.ID == subject.ID {
					subject = resource
					found = true
					break
				}
			}
			if !found {
				return invocationError("DRAMA_REVIEW_SCOPE_INVALID", "受审候选缺少同产物的完整正文视图")
			}
		}
		var subjectRead dramaBlockRead
		if json.Unmarshal(subject.Data, &subjectRead) != nil || len(subjectRead.Blocks) == 0 {
			return invocationError("DRAMA_REVIEW_SCOPE_INVALID", "受审对象没有可定位的固定正文")
		}
		subjectBlocks := map[string]bool{}
		subjectAnchors := map[string]bool{}
		for _, block := range subjectRead.Blocks {
			subjectBlocks[block.BlockID] = true
			subjectAnchors[block.BlockID] = true
		}
		for _, anchor := range manifest.Anchors {
			if subjectBlocks[anchor.Value.BlockID] && (anchor.Value.ScriptID == subject.ID || anchor.Value.ScriptID == subjectRead.ScriptRefID) {
				subjectAnchors[anchor.AnchorID] = true
			}
		}
		subjectReceiptIDs := map[string]bool{}
		for _, raw := range receipts {
			var read dramaBlockRead
			if json.Unmarshal(raw, &read) == nil && read.ScriptRefID == subjectRead.ScriptRefID && read.ScriptRevision == subjectRead.ScriptRevision && read.DocumentDigest == subjectRead.DocumentDigest {
				subjectReceiptIDs[read.Coverage.ReadReceiptID] = true
			}
		}
		for _, id := range review.Coverage.ReadReceiptIDs {
			if !readIDs[id] {
				return invocationError("DRAMA_REVIEW_EVIDENCE_INVALID", "审校引用了未实际完成的读取回执")
			}
		}
		for _, id := range review.ReviewScope.BlockIDs {
			if !subjectBlocks[id] || !covered[id] {
				return invocationError("DRAMA_REVIEW_COVERAGE_INCOMPLETE", "审校范围包含未读取正文块")
			}
		}
		for _, criterion := range review.Criteria {
			if criterion.Outcome == "supported" && len(criterion.AnchorIDs) == 0 {
				return invocationError("DRAMA_REVIEW_EVIDENCE_INVALID", "肯定判断需要实际正文锚点")
			}
			for _, id := range criterion.AnchorIDs {
				if !subjectAnchors[id] {
					return invocationError("DRAMA_REVIEW_EVIDENCE_INVALID", "审校锚点不在固定正文内")
				}
			}
		}
		for _, finding := range review.Findings {
			for _, id := range finding.AnchorIDs {
				if !subjectAnchors[id] {
					return invocationError("DRAMA_REVIEW_EVIDENCE_INVALID", "问题锚点不在固定正文内")
				}
			}
			// This first batch issues text-read evidence only. A model cannot
			// manufacture visual/audio evidence or private external keys.
			for _, id := range finding.EvidenceIDs {
				if !subjectReceiptIDs[id] {
					return invocationError("DRAMA_REVIEW_EVIDENCE_INVALID", "问题证据不是本任务原读取回执")
				}
			}
		}
		if len(review.Resolved) > 0 {
			if err := validateDramaRecheckResolution(binding, payload, receipts); err != nil {
				return err
			}
		}
	} else {
		var proposal struct {
			BaseRefID string             `json:"baseRefId"`
			Mode      string             `json:"mode"`
			Blocks    []dramaScriptBlock `json:"blocks"`
			Patches   []struct {
				BlockID                 string `json:"blockId"`
				ExpectedContentRevision int64  `json:"expectedContentRevision"`
			} `json:"patches"`
		}
		if json.Unmarshal(payload, &proposal) != nil {
			return invocationError("DRAMA_PROPOSAL_INVALID", "正文提案无法读取")
		}
		if (binding.TaskType == "episode.draft" && proposal.Mode != "create") || (binding.TaskType == "episode.revise" && proposal.Mode != "patch") {
			return invocationError("DRAMA_TASK_PAYLOAD_MISMATCH", "本次草拟或局部修改任务不能消费另一种正文产物")
		}
		base, ok := refs[proposal.BaseRefID]
		if !ok {
			return invocationError("DRAMA_PROPOSAL_SCOPE_INVALID", "提案基稿不在固定输入内")
		}
		var baseRead dramaBlockRead
		if json.Unmarshal(base.Data, &baseRead) != nil || baseRead.ScriptRevision < 1 {
			return invocationError("DRAMA_PROPOSAL_SCOPE_INVALID", "提案基稿须为固定正文视图")
		}
		seenBlocks := map[string]bool{}
		for _, block := range proposal.Blocks {
			if seenBlocks[block.BlockID] {
				return invocationError("DRAMA_BLOCK_ID_CONFLICT", "提案正文块编号重复")
			}
			seenBlocks[block.BlockID] = true
		}
		seenPatches := map[string]bool{}
		for _, patch := range proposal.Patches {
			if !allBlocks[patch.BlockID] || !covered[patch.BlockID] || patch.ExpectedContentRevision != baseRead.ScriptRevision || seenPatches[patch.BlockID] {
				return invocationError("DRAMA_PATCH_SCOPE_INVALID", "局部修改目标必须属于已读取的固定正文")
			}
			seenPatches[patch.BlockID] = true
		}
		if proposal.Mode == "patch" {
			return validateDramaWriterPatch(binding, payload, receipts)
		}
	}
	return nil
}
