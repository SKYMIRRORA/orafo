package data

import (
	"encoding/json"
	"github.com/google/uuid"
	"orafo/internal/domain"
	"reflect"
	"sort"
)

// mergeBranch applies only explicitly selected source facts. The immutable fork
// snapshot is the comparison base; no runtime execution state is part of this graph.
func (x *commandTx) mergeBranch() error {
	input, e := payload(x.c, "sourceBranchId", "selections")
	if e != nil {
		return e
	}
	sourceID := domain.String(input, "sourceBranchId")
	if sourceID == x.c.BranchID {
		return domain.E("invalid_argument", "源分支与目标分支必须不同")
	}
	if _, e = x.load("branch", sourceID, true); e != nil {
		return e
	}
	if _, e = x.load("branch", x.c.BranchID, true); e != nil {
		return e
	}
	if e = comicMergeAllowed(x.ctx, x.tx, x.c.ProjectID, sourceID, x.c.BranchID); e != nil {
		return e
	}
	source, e := branchState(x.ctx, x.tx, x.c.ProjectID, sourceID)
	if e != nil {
		return e
	}
	target, e := branchState(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return e
	}
	base, e := commonBranchBase(x.ctx, x.tx, x.c.ProjectID, source, target)
	if e != nil {
		return e
	}
	diff := diffBranchStates(base, source, target)
	advertised := map[string]BranchDifference{}
	for _, item := range diff.Items {
		advertised[item.ResourceType+"/"+item.LogicalID] = item
	}
	selections, ok := input["selections"].([]any)
	if !ok || len(selections) == 0 || len(selections) > 20000 {
		return domain.E("invalid_argument", "合并需要 1–20000 个明确选择")
	}
	final := BranchState{BranchID: target.BranchID, HeadRevision: target.HeadRevision, Objects: map[string]BranchObject{}}
	for key, obj := range target.Objects {
		obj.Data = domain.DecodeRow(obj.Data)
		final.Objects[key] = obj
	}
	selected := map[string]bool{}
	for _, value := range selections {
		selection := domain.DecodeRow(value)
		for k := range selection {
			if k != "resourceType" && k != "logicalId" && k != "fields" {
				return domain.E("invalid_argument", "合并选择包含未知字段")
			}
		}
		key := domain.String(selection, "resourceType") + "/" + domain.String(selection, "logicalId")
		item, exists := advertised[key]
		if !exists || selected[key] {
			return domain.E("merge_conflict", "选择不属于当前差异或重复，请刷新差异")
		}
		selected[key] = true
		fields, ok := selection["fields"].([]any)
		if !ok || len(fields) == 0 {
			return domain.E("invalid_argument", "每个合并对象必须选择字段")
		}
		allowed := map[string]bool{}
		for _, f := range item.Fields {
			allowed[f.Path] = true
		}
		seen := map[string]bool{}
		for _, v := range fields {
			field, ok := v.(string)
			if !ok || !allowed[field] || seen[field] {
				return domain.E("merge_conflict", "选择字段不属于当前差异")
			}
			seen[field] = true
		}
		if item.Operation == "delete" {
			if len(fields) != 1 || !seen["*"] {
				return domain.E("invalid_argument", "删除需要完整对象选择")
			}
			if item.ResourceType == "board" || item.ResourceType == "timeline" || item.ResourceType == "brief" {
				return domain.E("merge_conflict", "不能删除分支基础结构")
			}
			delete(final.Objects, key)
			continue
		}
		src := source.Objects[key]
		if item.Operation == "create" {
			if len(fields) != 1 || !seen["*"] {
				return domain.E("invalid_argument", "新增需要完整对象选择")
			}
			src.Data = domain.DecodeRow(src.Data)
			src.Revision = 1
			src.ResourceID = ""
			final.Objects[key] = src
			continue
		}
		dst := final.Objects[key]
		for field := range seen {
			dst.Data[snake(field)] = src.Data[snake(field)]
		}
		final.Objects[key] = dst
	}
	// Freeze both identities and usages. A branch head revision protects facts that
	// were not displayed individually while scope prevents accidental broad writes.
	for _, id := range diff.Scope.EntityIDs {
		if e = x.scoped(id); e != nil {
			return e
		}
	}
	for _, id := range diff.Scope.UsageIDs {
		found := false
		for _, v := range x.c.Scope.UsageIDs {
			if v == id {
				found = true
			}
		}
		if !found {
			return domain.E("scope_mismatch", "合并使用位置不在冻结 scope.usageIds 中")
		}
	}
	mapping := map[string]string{}
	identityRows, e := rows(x.ctx, x.tx, `SELECT to_jsonb(i) FROM branch_identities i WHERE branch_id=$1 AND project_id=$2`, x.c.BranchID, x.c.ProjectID)
	if e != nil {
		return e
	}
	for _, r := range identityRows {
		mapping[domain.String(r, "logical_id")] = domain.String(r, "resource_id")
	}
	for _, obj := range target.Objects {
		mapping[obj.LogicalID] = obj.ResourceID
	}
	for key, obj := range final.Objects {
		if mapping[obj.LogicalID] == "" {
			mapping[obj.LogicalID] = uuid.NewSHA1(uuid.MustParse(x.c.CommandID), []byte("merge:"+key)).String()
		}
		obj.ResourceID = mapping[obj.LogicalID]
		final.Objects[key] = obj
	}
	snap, e := snapshot(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return e
	}
	snap.Entities = nil
	snap.ReferenceBindings = nil
	snap.Transcripts = nil
	snap.Scripts = nil
	snap.SpeechDocuments = nil
	snap.PronunciationDictionaries = nil
	snap.EntityDetailDocuments = nil
	snap.EntityDetailVersions = nil
	snap.EntityDetailDecisions = nil
	snap.BoardItems = nil
	snap.Relations = nil
	snap.Takes = nil
	snap.Tracks = nil
	snap.Clips = nil
	snap.Captions = nil
	snap.Constraints = nil
	finalRows := map[string]domain.Row{}
	for key, obj := range final.Objects {
		row := domain.DecodeRow(branchRemap(obj.Data, mapping))
		row["id"], row["revision"], row["workspace_id"], row["project_id"], row["branch_id"] = obj.ResourceID, obj.Revision, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID
		finalRows[key] = row
		api := API(row)
		switch obj.ResourceType {
		case "entityDetailDocument":
			snap.EntityDetailDocuments = append(snap.EntityDetailDocuments, api)
		case "entityDetailVersion":
			snap.EntityDetailVersions = append(snap.EntityDetailVersions, api)
		case "entityDetailDecision":
			snap.EntityDetailDecisions = append(snap.EntityDetailDecisions, api)
		case "pronunciationDictionary":
			snap.PronunciationDictionaries = append(snap.PronunciationDictionaries, api)
		case "speechDocument":
			if e = unconfirmSpeechRow(row); e != nil {
				return e
			}
			api = API(row)
			finalRows[key] = row
			snap.SpeechDocuments = append(snap.SpeechDocuments, api)
		case "scriptDocument":
			if e = unconfirmScriptRow(row); e != nil {
				return e
			}
			api = API(row)
			finalRows[key] = row
			snap.Scripts = append(snap.Scripts, api)
		case "transcript":
			snap.Transcripts = append(snap.Transcripts, api)
		case "referenceBinding":
			snap.ReferenceBindings = append(snap.ReferenceBindings, api)
		case "entity":
			snap.Entities = append(snap.Entities, api)
		case "boardItem":
			snap.BoardItems = append(snap.BoardItems, api)
		case "relation":
			snap.Relations = append(snap.Relations, api)
		case "take":
			snap.Takes = append(snap.Takes, api)
		case "track":
			snap.Tracks = append(snap.Tracks, api)
		case "clip":
			snap.Clips = append(snap.Clips, api)
		case "caption":
			snap.Captions = append(snap.Captions, api)
		case "constraint":
			snap.Constraints = append(snap.Constraints, api)
		case "brief":
			snap.Brief = api
		case "timeline":
			snap.Timeline = api
		}
	}
	if _, e = ValidateArchiveGraph(snap); e != nil {
		return &domain.Error{Code: "merge_conflict", Message: "所选修改留下无效引用或结构，请补选相关对象", Details: domain.Row{"reason": e.Error()}}
	}
	// Existing constraints are changed first only if explicitly selected. Removed
	// constraints must disappear before their entities; no implicit unlock occurs.
	for key := range selected {
		before, exists := target.Objects[key]
		if !exists || before.ResourceType != "constraint" {
			continue
		}
		raw, e := x.load("constraint", before.ResourceID, false)
		if e != nil {
			return e
		}
		after, exists := finalRows[key]
		if !exists {
			if e = x.remove("constraint", raw); e != nil {
				return e
			}
		} else {
			if patch := branchPatch(raw, after); len(patch) > 0 {
				if e = x.update("constraint", raw, patch); e != nil {
					return e
				}
			}
		}
	}
	// Clear adopted flags before any explicitly chosen new adoption. Validation
	// above requires the user to choose both sides of an adoption transition.
	for key := range selected {
		before, exists := target.Objects[key]
		after, retained := finalRows[key]
		if !exists || !retained || before.ResourceType != "take" || after["selected"] != false {
			continue
		}
		raw, e := x.load("take", before.ResourceID, false)
		if e != nil {
			return e
		}
		if raw["selected"] == true {
			if e = x.update("take", raw, domain.Row{"selected": false}); e != nil {
				return e
			}
		}
	}
	for _, kind := range branchInsertOrder {
		keys := []string{}
		for key, obj := range final.Objects {
			if obj.ResourceType == kind && selected[key] {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			before, existed := target.Objects[key]
			after := finalRows[key]
			if existed {
				if kind == "constraint" {
					continue
				}
				raw, e := x.load(kind, before.ResourceID, false)
				if e != nil {
					return e
				}
				patch := branchPatch(raw, after)
				if len(patch) > 0 {
					if e = x.update(kind, raw, patch); e != nil {
						return e
					}
				}
				continue
			}
			obj := final.Objects[key]
			if _, e = x.tx.Exec(x.ctx, `INSERT INTO branch_identities(branch_id,project_id,resource_type,logical_id,resource_id) VALUES($1,$2,$3,$4,$5) ON CONFLICT(resource_id) DO NOTHING`, x.c.BranchID, x.c.ProjectID, kind, obj.LogicalID, obj.ResourceID); e != nil {
				return e
			}
			if e = x.prepareDetailMergeRow(kind, after); e != nil {
				return e
			}
			if e = x.insert(kind, after); e != nil {
				return e
			}
		}
	}
	for i := len(branchInsertOrder) - 1; i >= 0; i-- {
		kind := branchInsertOrder[i]
		if kind == "constraint" {
			continue
		}
		for key := range selected {
			before, exists := target.Objects[key]
			if !exists || before.ResourceType != kind {
				continue
			}
			if _, exists = final.Objects[key]; exists {
				continue
			}
			raw, e := x.load(kind, before.ResourceID, false)
			if e != nil {
				return e
			}
			if kind == "clip" {
				if e = x.assertTrackUnlocked(domain.String(raw, "track_id")); e != nil {
					return e
				}
			}
			if e = x.remove(kind, raw); e != nil {
				return e
			}
		}
	}
	adoptedEntities := map[string]bool{}
	for _, change := range x.changes {
		if change.ResourceType == "take" && change.After != nil && (change.Before == nil && change.After["selected"] == true || change.Before != nil && change.Before["selected"] != change.After["selected"]) {
			adoptedEntities[domain.String(change.After, "entity_id")] = true
		}
	}
	for id := range adoptedEntities {
		entity, e := x.load("entity", id, false)
		if e != nil {
			return e
		}
		if e = x.update("entity", entity, domain.Row{"updated_at": Now()}); e != nil {
			return e
		}
	}
	for _, ent := range snap.Entities {
		if e = x.propertyRefs(domain.String(ent, "id"), ent["properties"]); e != nil {
			return e
		}
	}
	for _, clip := range snap.Clips {
		if clip["kind"] == "media" {
			take, e := x.load("take", domain.String(clip, "takeId"), false)
			if e != nil {
				return e
			}
			if take["entity_id"] != clip["entityId"] {
				return domain.E("merge_conflict", "片段 Take 不属于同一对象")
			}
			if e = x.sourceBounds(domain.String(clip, "takeId"), int64(domain.Number(clip, "sourceInTick")), int64(domain.Number(clip, "durationTick")), domain.DecodeRow(clip["playbackRate"])); e != nil {
				return e
			}
		}
	}
	return x.validateTimelineUndo()
}
func branchPatch(before, after domain.Row) domain.Row {
	patch := domain.Row{}
	for k, v := range after {
		switch k {
		case "id", "workspace_id", "project_id", "branch_id", "revision", "created_at", "updated_at":
			continue
		}
		if !reflect.DeepEqual(before[k], v) {
			patch[k] = v
		}
	}
	return patch
}

// Ensure diff JSON has actual null for an absent object, not an empty object.
func branchObjectValue(obj BranchObject) any {
	if obj.Data == nil {
		return nil
	}
	b, _ := json.Marshal(API(obj.Data))
	var out any
	json.Unmarshal(b, &out)
	return out
}
