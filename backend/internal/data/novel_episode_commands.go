package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func isNovelEpisodeCommand(kind string) bool {
	return kind == domain.NovelEpisodeLinkCommand || kind == domain.NovelEpisodePropReuseCommand
}
func init() {
	tableNames["novelEpisodeLink"] = "novel_episode_links"
	tableNames["propAssetReference"] = "project_asset_references"
}

func lockNovelProjects(ctx context.Context, tx pgx.Tx, workspace, parent, child string) error {
	if parent == child {
		return novelSourceError()
	}
	ids := []string{parent, child}
	sort.Strings(ids)
	rows, e := tx.Query(ctx, `SELECT id::text FROM projects WHERE workspace_id=$1 AND id=ANY($2::uuid[]) ORDER BY id FOR UPDATE`, workspace, ids)
	if e != nil {
		return e
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			return e
		}
		found++
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if found != 2 {
		return novelSourceError()
	}
	return nil
}

// Cross-project writes lock both aggregates in one stable order. Existing
// ordinary commands own only their project; Runtime uses nonblocking SHARE.
func lockNovelEpisodeParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	if c.Type == "take.select" {
		var payload domain.Row
		if json.Unmarshal(c.Payload, &payload) != nil || !domain.ValidID(domain.String(payload, "id")) {
			return nil
		}
		var parent string
		err := tx.QueryRow(ctx, `SELECT source_project_id::text FROM project_asset_references WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND take_id=$4`, p.WorkspaceID, c.ProjectID, c.BranchID, payload["id"]).Scan(&parent)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return lockNovelProjects(ctx, tx, p.WorkspaceID, parent, c.ProjectID)
	}
	if !isNovelEpisodeCommand(c.Type) {
		return nil
	}
	raw, err := domain.DecodeNovelEpisodeCommand(c.Type, c.Payload)
	if err != nil {
		return err
	}
	// Immutable completed/refused identities are resolved by Execute's original
	// child/member/command locks. A changed link/parent argument must not preempt
	// its canonical conflict or turn a historical replay into fresh source work.
	var recorded bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1 UNION ALL SELECT 1 FROM text_revision_admissions WHERE id=$1)`, c.CommandID).Scan(&recorded); err != nil {
		return err
	}
	if recorded {
		return nil
	}
	parent := ""
	if c.Type == domain.NovelEpisodeLinkCommand {
		var in domain.NovelEpisodeLinkInput
		json.Unmarshal(raw, &in)
		parent = in.ParentProjectID
	} else {
		var in domain.NovelEpisodePropReuseInput
		json.Unmarshal(raw, &in)
		if err = tx.QueryRow(ctx, `SELECT parent_project_id::text FROM novel_episode_links WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, in.LinkID, p.WorkspaceID, c.ProjectID, c.BranchID).Scan(&parent); err != nil {
			return novelQueryError(err)
		}
	}
	return lockNovelProjects(ctx, tx, p.WorkspaceID, parent, c.ProjectID)
}

func novelRecordUUID(scope domain.NovelPropScope, kind, key string) string {
	b := []byte(Hash(string(marshalJSON([]string{"orafo:novel:v1", scope.ProjectID, scope.BranchID, scope.ScriptID, kind, key})))[:32])
	b[12] = '5'
	const hex = "0123456789abcdef"
	var v byte
	for i, c := range hex {
		if c == rune(b[16]) {
			v = byte(i)
		}
	}
	b[16] = hex[(v&3)|8]
	return fmt.Sprintf("%s-%s-%s-%s-%s", b[:8], b[8:12], b[12:16], b[16:20], b[20:])
}
func committedNovelCommand(ctx context.Context, q PropOriginQuerier, id, workspace, project, branch, kind string) (domain.Row, domain.Result, error) {
	var zero domain.Result
	row, err := novelRow(ctx, q, "commands", id, workspace, project, branch, false)
	if err != nil {
		return nil, zero, err
	}
	if domain.String(row, "type") != kind {
		return nil, zero, novelSourceError()
	}
	var result domain.Result
	var changes []domain.Change
	if json.Unmarshal(marshalJSON(row["result"]), &result) != nil || json.Unmarshal(marshalJSON(row["changes"]), &changes) != nil || result.CommandID != id || result.EventID < 1 || result.Replayed || !sameFilmChanges(result.Changes, changes) {
		return nil, zero, novelSourceError()
	}
	var eventRaw []byte
	var command, eventType string
	if err = q.QueryRow(ctx, `SELECT command_id::text,type,payload FROM domain_events WHERE seq=$1 AND workspace_id=$2 AND project_id=$3`, result.EventID, workspace, project).Scan(&command, &eventType, &eventRaw); err != nil {
		return nil, zero, novelQueryError(err)
	}
	var event struct {
		CommandID string          `json:"commandId"`
		BranchID  string          `json:"branchId"`
		Changes   []domain.Change `json:"changes"`
	}
	if json.Unmarshal(eventRaw, &event) != nil || command != id || eventType != kind || event.CommandID != id || kind != "project.create" && event.BranchID != branch || !sameFilmChanges(event.Changes, changes) {
		return nil, zero, novelSourceError()
	}
	return row, result, nil
}

func (x *commandTx) linkNovelEpisode() error {
	var in domain.NovelEpisodeLinkInput
	if _, err := domain.DecodeNovelEpisodeCommand(x.c.Type, x.c.Payload); err != nil {
		return err
	}
	json.Unmarshal(x.c.Payload, &in)
	if err := novelProject(x.ctx, x.tx, x.p.WorkspaceID, in.ParentProjectID, in.ParentBranchID, false); err != nil {
		return err
	}
	note, err := novelRow(x.ctx, x.tx, "creative_entities", in.HandoffNoteID, x.p.WorkspaceID, in.ParentProjectID, in.ParentBranchID, true)
	if err != nil {
		return err
	}
	if err = x.scoped(in.HandoffNoteID); err != nil {
		return err
	}
	if x.c.ExpectedRevisions[in.HandoffNoteID] != int64(domain.Number(note, "revision")) {
		return domain.E("revision_conflict", "原分集交接记录已变化")
	}
	var envelope struct {
		Format string                `json:"format"`
		Scope  domain.NovelPropScope `json:"scope"`
		Kind   string                `json:"kind"`
		Key    string                `json:"key"`
		Value  domain.Row            `json:"value"`
	}
	scope := domain.NovelPropScope{ProjectID: in.ParentProjectID, BranchID: in.ParentBranchID, ScriptID: in.ParentScriptID}
	if domain.String(note, "type") != "note" || json.Unmarshal([]byte(domain.String(note, "content")), &envelope) != nil || envelope.Format != "orafo:novel:v1" || envelope.Kind != "handoff" || envelope.Scope != scope || novelRecordUUID(scope, "handoff", envelope.Key) != in.HandoffNoteID {
		return novelSourceError()
	}
	h := envelope.Value
	tagged := false
	if tags, ok := domain.DecodeRow(note["properties"])["tags"].([]any); ok {
		for _, t := range tags {
			tagged = tagged || t == "orafo:novel:v1"
		}
	}
	if !tagged {
		return novelSourceError()
	}
	number := int(domain.Number(h, "number"))
	sourceHash, outlineHash, bodyHash := domain.String(h, "sourceHash"), domain.String(h, "outlineHash"), domain.String(h, "bodyHash")
	if domain.Number(h, "version") != 1 || domain.String(h, "phase") != "complete" || domain.String(h, "workspaceId") != x.p.WorkspaceID || domain.String(h, "projectId") != x.c.ProjectID || domain.String(h, "branchId") != x.c.BranchID || number < 1 || number > 100 || !domain.ValidSHA256(sourceHash) || !domain.ValidSHA256(outlineHash) || !domain.ValidSHA256(bodyHash) || envelope.Key != fmt.Sprintf("source-%s:outline-%s:episode-%d", sourceHash, outlineHash, number) {
		return novelSourceError()
	}
	parentScript, e := novelRow(x.ctx, x.tx, "creative_entities", in.ParentScriptID, x.p.WorkspaceID, in.ParentProjectID, in.ParentBranchID, true)
	if e != nil {
		return e
	}
	if !inString(domain.String(parentScript, "type"), "script", "text") {
		return novelSourceError()
	}
	childScript := domain.String(h, "scriptId")
	if err = x.scoped(childScript); err != nil {
		return err
	}
	child, e := novelRow(x.ctx, x.tx, "creative_entities", childScript, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID, true)
	if e != nil {
		return e
	}
	if domain.String(child, "type") != "script" {
		return novelSourceError()
	}
	actor := domain.String(h, "actorId")
	operation := domain.String(h, "operationId")
	if !domain.ValidProjectRecipeID(actor) || ValidateProjectCreationOperation(operation) != nil {
		return novelSourceError()
	}
	creator := x.p
	creator.UserID = actor
	creationID := projectCreationCommandID(creator, operation)
	creation, _, e := committedNovelCommand(x.ctx, x.tx, creationID, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID, "project.create")
	if e != nil {
		return e
	}
	if domain.String(creation, "actor_id") != actor || domain.String(creation, "correlation_id") != operation {
		return novelSourceError()
	}
	receipt, e := decodeProjectCreationReceipt(creator, operation, x.c.ProjectID, x.c.BranchID, domain.String(creation, "request_hash"), marshalJSON(creation["payload"]), marshalJSON(creation["changes"]))
	if e != nil {
		return e
	}
	var request ProjectCreationRequest
	if json.Unmarshal(marshalJSON(h["request"]), &request) != nil || request != receipt.Request || receipt.Project.Kind != "narrative" {
		return novelSourceError()
	}
	if request.Description != fmt.Sprintf("小说改编第%d集；来源工程 %s；全文来源 %s。正文保存于本集剧本。", number, in.ParentProjectID, sourceHash) {
		return novelSourceError()
	}
	initID := domain.String(h, "scriptCommandId")
	if !domain.ValidProjectRecipeID(initID) {
		return novelSourceError()
	}
	init, result, e := committedNovelCommand(x.ctx, x.tx, initID, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID, "script.initialize")
	if e != nil {
		return e
	}
	payload := domain.DecodeRow(init["payload"])
	documentID := domain.String(h, "documentId")
	if domain.String(init, "actor_id") != actor || domain.String(payload, "entityId") != childScript || domain.String(payload, "id") != documentID {
		return novelSourceError()
	}
	provenEntity, provenDoc := false, false
	for _, change := range result.Changes {
		if change.ResourceType == "entity" && change.ResourceID == childScript && change.Before != nil && change.After != nil && domain.String(change.After, "type") == "script" && Hash(domain.String(change.After, "content")) == bodyHash {
			provenEntity = true
		}
		if change.ResourceType == "scriptDocument" && change.ResourceID == documentID && change.Before == nil && domain.String(change.After, "entity_id") == childScript {
			var doc domain.ScriptDocument
			if json.Unmarshal(marshalJSON(change.After["document"]), &doc) == nil && Hash(domain.ScriptText(doc)) == bodyHash {
				provenDoc = true
			}
		}
	}
	if !provenEntity || !provenDoc {
		return novelSourceError()
	}
	var nested bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM novel_episode_links WHERE workspace_id=$1 AND (project_id=$2 OR parent_project_id=$3))`, x.p.WorkspaceID, in.ParentProjectID, x.c.ProjectID).Scan(&nested); e != nil {
		return e
	}
	if nested {
		return domain.E("scope_mismatch", "本批仅连接原著工程的直接制作子工程")
	}
	values := domain.Row{"id": in.ID, "parent_project_id": in.ParentProjectID, "parent_branch_id": in.ParentBranchID, "parent_script_id": in.ParentScriptID, "child_script_id": childScript, "document_id": documentID, "handoff_note_id": in.HandoffNoteID, "handoff_note_revision": note["revision"], "episode_number": number, "source_hash": sourceHash, "outline_hash": outlineHash, "body_hash": bodyHash, "creation_command_id": creationID, "initialize_command_id": initID, "command_id": x.c.CommandID}
	old, e := one(x.ctx, x.tx, "novel_episode_links", in.ID, x.c.ProjectID, true)
	if e == nil {
		if domain.String(old, "branch_id") != x.c.BranchID || domain.String(old, "parent_project_id") != in.ParentProjectID || domain.String(old, "child_script_id") != childScript || domain.String(old, "initialize_command_id") != initID || domain.String(old, "creation_command_id") != creationID {
			return novelSourceError()
		}
		if x.c.ExpectedRevisions[in.ID] != int64(domain.Number(old, "revision")) {
			return domain.E("revision_conflict", "原父子来源登记已变化")
		}
		delete(values, "id")
		return x.update("novelEpisodeLink", old, values)
	}
	var de *domain.Error
	if !errors.As(e, &de) || de.Code != "not_found" {
		return e
	}
	if r, ok := x.c.ExpectedRevisions[in.ID]; ok && r != 0 {
		return domain.E("revision_conflict", "来源登记身份已存在")
	}
	var exists bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM novel_episode_links WHERE project_id=$1 AND branch_id=$2 OR id=$3)`, x.c.ProjectID, x.c.BranchID, in.ID).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return domain.E("revision_conflict", "本制作方案已有原著来源，请读取原登记")
	}
	return x.insert("novelEpisodeLink", values)
}
func inString(v string, values ...string) bool {
	for _, s := range values {
		if s == v {
			return true
		}
	}
	return false
}

func (x *commandTx) reuseNovelEpisodeProp() error {
	var in domain.NovelEpisodePropReuseInput
	if _, e := domain.DecodeNovelEpisodeCommand(x.c.Type, x.c.Payload); e != nil {
		return e
	}
	json.Unmarshal(x.c.Payload, &in)
	for _, id := range []string{in.EntityID, in.SourceEntityID} {
		if e := x.scoped(id); e != nil {
			return e
		}
	}
	link, e := x.load("novelEpisodeLink", in.LinkID, true)
	if e != nil {
		return e
	}
	if e = novelCurrentLink(x.ctx, x.tx, x.p.WorkspaceID, link, true); e != nil {
		return e
	}
	parent, branch := domain.String(link, "parent_project_id"), domain.String(link, "parent_branch_id")
	if e = novelProject(x.ctx, x.tx, x.p.WorkspaceID, parent, branch, false); e != nil {
		return e
	}
	source, e := novelRow(x.ctx, x.tx, "creative_entities", in.SourceEntityID, x.p.WorkspaceID, parent, branch, true)
	if e != nil {
		return e
	}
	take, e := novelRow(x.ctx, x.tx, "takes", in.SourceTakeID, x.p.WorkspaceID, parent, branch, true)
	if e != nil {
		return e
	}
	asset, e := novelRow(x.ctx, x.tx, "assets", in.AssetID, x.p.WorkspaceID, parent, "", true)
	if e != nil {
		return e
	}
	if domain.String(source, "type") != "prop" || domain.String(take, "entity_id") != in.SourceEntityID || domain.String(take, "asset_id") != in.AssetID || !inString(domain.String(take, "status"), "candidate", "accepted") || domain.String(asset, "sha256") != in.SHA256 || !inString(domain.String(asset, "mime_type"), "image/png", "image/jpeg") || domain.String(asset, "storage_key") == "" {
		return novelSourceError()
	}
	if x.c.ExpectedRevisions[in.SourceEntityID] != int64(domain.Number(source, "revision")) || x.c.ExpectedRevisions[in.SourceTakeID] != int64(domain.Number(take, "revision")) {
		return domain.E("revision_conflict", "原著道具或来源候选已变化")
	}
	sources, pins, semantic, e := novelParentBasis(x.ctx, x.tx, x.p.WorkspaceID, link, source, true)
	if e != nil {
		return e
	}
	var exists bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM takes WHERE id=$1)`, in.ID).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return domain.E("revision_conflict", "候选身份已存在，请查询原操作")
	}
	if _, ok := x.c.ExpectedRevisions[in.EntityID]; !ok {
		return domain.E("invalid_argument", "目标道具需要明确原版本；新对象提供0")
	}
	target, e := one(x.ctx, x.tx, "creative_entities", in.EntityID, x.c.ProjectID, true)
	if e != nil {
		var de *domain.Error
		if !errors.As(e, &de) || de.Code != "not_found" {
			return e
		}
		if x.c.ExpectedRevisions[in.EntityID] != 0 {
			return domain.E("revision_conflict", "新道具身份必须未存在")
		}
		var occupied bool
		if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id=$1)`, in.EntityID).Scan(&occupied); e != nil {
			return e
		}
		if occupied {
			return domain.E("revision_conflict", "道具身份已被其它工程占用")
		}
		properties := domain.Row{"tags": []any{"orafo:anchor", "orafo:anchor:prop"}}
		if len(sources) > 0 {
			properties["novelCanonSources"] = sources
		}
		if e = domain.ValidateEntityProperties("prop", properties); e != nil {
			return e
		}
		if e = x.insert("entity", domain.Row{"id": in.EntityID, "type": "prop", "title": source["title"], "content": source["content"], "properties": properties}); e != nil {
			return e
		}
		if e = x.insert("boardItem", domain.Row{"id": uuid.NewSHA1(uuid.NameSpaceURL, []byte(x.c.CommandID+":prop-board")).String(), "board_id": x.project["board_id"], "entity_id": in.EntityID, "x": in.X, "y": in.Y}); e != nil {
			return e
		}
	} else {
		if domain.String(target, "type") != "prop" || domain.String(target, "branch_id") != x.c.BranchID || x.c.ExpectedRevisions[in.EntityID] != int64(domain.Number(target, "revision")) {
			return domain.E("revision_conflict", "目标道具已变化或不属于本制作方案")
		}
		properties := domain.DecodeRow(target["properties"])
		if len(sources) > 0 {
			prior := []domain.NovelPropSource{}
			if raw, ok := properties["novelCanonSources"]; ok {
				prior, e = domain.ParseNovelPropSources(raw)
				if e != nil {
					return e
				}
			}
			properties["novelCanonSources"] = append(prior, sources...)
		}
		if e = domain.ValidateEntityProperties("prop", properties); e != nil {
			return e
		}
		if e = x.update("entity", target, domain.Row{"properties": properties, "updated_at": Now()}); e != nil {
			return e
		}
	}
	origin := PropAssetOrigin{LinkID: in.LinkID, LinkRevision: int64(domain.Number(link, "revision")), SourceProjectID: parent, SourceBranchID: branch, SourceScriptID: domain.String(link, "parent_script_id"), SourceEntityID: in.SourceEntityID, SourceEntityRevision: int64(domain.Number(source, "revision")), SourceTakeID: in.SourceTakeID, SourceTakeRevision: int64(domain.Number(take, "revision")), SourceTakeStatus: domain.String(take, "status"), AssetID: in.AssetID, SHA256: in.SHA256, CommandID: x.c.CommandID, BasisRevisions: pins}
	digest := domain.RenderDigest(domain.Row{"origin": origin, "source": semantic})
	label := in.Label
	if label == "" {
		label = "关联原著道具原件"
	}
	if e = x.insert("take", domain.Row{"id": in.ID, "entity_id": in.EntityID, "asset_id": in.AssetID, "label": label, "status": "candidate", "selected": false, "provenance": domain.Row{"origin": "novel_episode_prop_reuse", "linkId": in.LinkID, "sourceEntityId": in.SourceEntityID, "sourceTakeId": in.SourceTakeID, "sourceAssetId": in.AssetID, "sourceSha256": in.SHA256, "commandId": x.c.CommandID}}); e != nil {
		return e
	}
	return x.insert("propAssetReference", domain.Row{"id": uuid.NewSHA1(uuid.NameSpaceURL, []byte(x.c.CommandID+":asset-reference")).String(), "entity_id": in.EntityID, "take_id": in.ID, "asset_id": in.AssetID, "link_id": in.LinkID, "link_revision": origin.LinkRevision, "source_project_id": parent, "source_branch_id": branch, "source_script_id": origin.SourceScriptID, "source_entity_id": in.SourceEntityID, "source_entity_revision": origin.SourceEntityRevision, "source_take_id": in.SourceTakeID, "source_take_revision": origin.SourceTakeRevision, "source_take_status": origin.SourceTakeStatus, "sha256": in.SHA256, "source_digest": digest, "basis_revisions": domain.DecodeRow(pins), "command_id": x.c.CommandID})
}
