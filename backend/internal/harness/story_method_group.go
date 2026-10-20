package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"time"
)

type StoryMethodGroupActionV1 struct {
	SchemaVersion              int    `json:"schemaVersion"`
	InvocationID               string `json:"invocationId"`
	MessageID                  string `json:"messageId"`
	BranchID                   string `json:"branchId"`
	GroupID                    string `json:"groupId"`
	ExpectedInvocationRevision int64  `json:"expectedInvocationRevision"`
	ExpectedGroupRevision      int64  `json:"expectedGroupRevision"`
	SourceDigest               string `json:"sourceDigest"`
}

func (a StoryMethodGroupActionV1) validate(scope Scope) error {
	for _, id := range []string{a.InvocationID, a.MessageID, a.BranchID, a.GroupID} {
		if !domain.ValidProjectRecipeID(id) {
			return invocationError("STORY_METHOD_GROUP_INVALID", "原阶段身份不完整")
		}
	}
	if a.SchemaVersion != 1 || a.BranchID != scope.BranchID || a.ExpectedInvocationRevision < 1 || a.ExpectedGroupRevision < 1 || !domain.ValidSHA256(a.SourceDigest) {
		return invocationError("STORY_METHOD_GROUP_INVALID", "请核对当前阶段与原稿版本")
	}
	return nil
}

type StoryMethodGroupProofV1 struct {
	ItemID        string `json:"itemId"`
	EntityID      string `json:"entityId"`
	Generation    int    `json:"generation"`
	ResultID      string `json:"resultId"`
	CheckerDigest string `json:"checkerDigest"`
	TakeID        string `json:"takeId"`
	AssetID       string `json:"assetId"`
	SHA256        string `json:"sha256"`
}
type StoryMethodGroupCheckV1 struct {
	SchemaVersion int                            `json:"schemaVersion"`
	Kind          string                         `json:"kind"`
	Scope         SkillInvocationScopeV1         `json:"scope"`
	Action        StoryMethodGroupActionV1       `json:"action"`
	Stage         string                         `json:"stage"`
	NoSubjects    bool                           `json:"noSubjects"`
	Proofs        []StoryMethodGroupProofV1      `json:"proofs"`
	Editing       *domain.StoryMethodEditCheckV1 `json:"editing,omitempty"`
	Blockers      []string                       `json:"blockers"`
	Ready         bool                           `json:"ready"`
	Digest        string                         `json:"digest"`
}
type StoryMethodGroupRequestV1 struct {
	Action        StoryMethodGroupActionV1        `json:"action"`
	Kind          string                          `json:"kind"`
	Shot          *domain.FilmEntityRefV1         `json:"shot"`
	NoSubjects    bool                            `json:"noSubjects"`
	CheckerDigest string                          `json:"checkerDigest"`
	Reason        string                          `json:"reason"`
	Silent        *domain.StoryMethodSilentEditV1 `json:"silent,omitempty"`
}
type StoryMethodGroupReceiptV1 struct {
	SchemaVersion    int                        `json:"schemaVersion"`
	Kind             string                     `json:"kind"`
	ActionType       string                     `json:"actionType"`
	State            string                     `json:"state"`
	Scope            SkillInvocationScopeV1     `json:"scope"`
	InvocationID     string                     `json:"invocationId"`
	MessageID        string                     `json:"messageId"`
	Request          *StoryMethodGroupRequestV1 `json:"request"`
	CanonicalRequest string                     `json:"canonicalRequest"`
	RequestHash      string                     `json:"requestHash"`
	Check            *StoryMethodGroupCheckV1   `json:"check"`
	ResultID         string                     `json:"resultId"`
	ItemID           string                     `json:"itemId"`
	RecordedAt       *time.Time                 `json:"recordedAt"`
}

func (in StoryMethodGroupRequestV1) validate(scope Scope) error {
	if e := in.Action.validate(scope); e != nil {
		return e
	}
	if strings.TrimSpace(in.Reason) == "" || len(in.Reason) > 8000 {
		return invocationError("STORY_METHOD_GROUP_INVALID", "请说明本次阶段选择或核对结论")
	}
	switch in.Kind {
	case "select-sample":
		if in.Silent == nil && in.Shot != nil && domain.ValidProjectRecipeID(in.Shot.EntityID) && in.Shot.Revision > 0 && !in.NoSubjects && in.CheckerDigest == "" {
			return nil
		}
	case "accept-group":
		if in.Silent == nil && in.Shot == nil && domain.ValidSHA256(in.CheckerDigest) {
			return nil
		}
	case "bind-silent-edit":
		if in.Silent != nil && in.Shot == nil && !in.NoSubjects && in.CheckerDigest == "" && domain.ValidProjectRecipeID(in.Silent.BriefID) && in.Silent.BriefRevision > 0 && domain.ValidSHA256(in.Silent.BriefDigest) {
			return in.Silent.Context.Validate()
		}
	}
	return invocationError("STORY_METHOD_GROUP_INVALID", "阶段操作内容不完整或混合了不同操作")
}
func (v *StoryMethodGroupRequestV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodGroupRequestV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"action", "kind", "shot", "noSubjects", "checkerDigest", "reason"}); e != nil {
		return e
	}
	*v = StoryMethodGroupRequestV1(p)
	return nil
}
func storyGroupCanonical(scope Scope, in StoryMethodGroupRequestV1) (string, string) {
	raw := marshal(struct {
		Scope   SkillInvocationScopeV1    `json:"scope"`
		Request StoryMethodGroupRequestV1 `json:"request"`
	}{invocationIdentity(scope), in})
	return string(raw), imageHash(raw)
}

// The existing parent lock precedes project/source resources. The entire
// original source is checked; no outline-origin placeholder is synthesized.
func storyGroupSourceTx(ctx context.Context, tx pgx.Tx, scope Scope, a StoryMethodGroupActionV1) (domain.StoryMethodSourceSnapshotV1, string, error) {
	var source domain.StoryMethodSourceSnapshotV1
	if e := a.validate(scope); e != nil {
		return source, "", e
	}
	var actor, workspace, project, branch, stage, state, control, digest string
	var iv, gv int64
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT p.actor_id::text,p.workspace_id::text,p.project_id::text,p.branch_id::text,i.revision,i.control,g.stage_key,g.state,g.revision,s.snapshot,s.snapshot_digest FROM story_method_invocations i JOIN production_plans p ON p.id=i.invocation_id JOIN story_method_groups g ON g.invocation_id=i.invocation_id JOIN story_method_source_lineage s ON s.id=i.source_head_id WHERE i.invocation_id=$1 AND g.id=$2`, a.InvocationID, a.GroupID).Scan(&actor, &workspace, &project, &branch, &iv, &control, &stage, &state, &gv, &raw, &digest)
	if e != nil {
		return source, "", e
	}
	if actor != scope.ActorID || workspace != scope.WorkspaceID || project != scope.ProjectID || branch != scope.BranchID {
		return source, "", pgx.ErrNoRows
	}
	if iv != a.ExpectedInvocationRevision || gv != a.ExpectedGroupRevision || digest != a.SourceDigest || control != "" || state == "blocked" || state == "accepted" {
		return source, "", invocationError("STORY_METHOD_GROUP_CONFLICT", "原阶段或来源已经变化；已确认阶段不能被覆盖")
	}
	if e = json.Unmarshal(raw, &source); e != nil {
		return source, "", e
	}
	pin, e := domain.StoryMethodSnapshotDigest(source)
	if e != nil || pin != digest {
		return source, "", invocationError("STORY_METHOD_UNVERIFIABLE", "原稿摘要无法核对")
	}
	current, e := data.ResolveStoryMethodSourceTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, source.Source)
	if e != nil {
		return source, "", e
	}
	pin, e = domain.StoryMethodSnapshotDigest(current)
	if e != nil || pin != digest {
		return source, "", invocationError("STORY_METHOD_SOURCE_CHANGED", "原稿存在方法外修改，请保留原记录核对")
	}
	var ready bool
	e = tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM story_method_groups b JOIN story_method_groups g ON b.invocation_id=g.invocation_id WHERE g.id=$1 AND b.ordinal<g.ordinal AND (b.state<>'accepted' OR b.accepted_result_id IS NULL))`, a.GroupID).Scan(&ready)
	if e != nil {
		return source, "", e
	}
	if !ready {
		return source, "", invocationError("STORY_METHOD_GROUP_CONFLICT", "前序阶段还没有全部明确接收")
	}
	return source, stage, nil
}
func checkStoryMethodGroupTx(ctx context.Context, tx pgx.Tx, scope Scope, a StoryMethodGroupActionV1, noSubjects bool) (StoryMethodGroupCheckV1, error) {
	out := StoryMethodGroupCheckV1{SchemaVersion: 1, Kind: "story-method-group-check", Scope: invocationIdentity(scope), Action: a, NoSubjects: noSubjects, Proofs: []StoryMethodGroupProofV1{}, Blockers: []string{}}
	source, stage, e := storyGroupSourceTx(ctx, tx, scope, a)
	if e != nil {
		return out, e
	}
	out.Stage = stage
	if stage == "sound-edit" {
		if noSubjects {
			return out, invocationError("STORY_METHOD_GROUP_INVALID", "声音与剪辑必须按原明确路线核对")
		}
		check, err := data.CheckStoryMethodEditTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, a.InvocationID, a.GroupID, source)
		if err != nil {
			return out, err
		}
		out.Editing = &check
		out.Blockers = append(out.Blockers, check.Blockers...)
		out.Ready = check.Ready
		out.Digest = textRevisionHash(out)
		return out, nil
	}
	if stage != "direction" && stage != "sample" && stage != "coverage" {
		return out, invocationError("STORY_METHOD_GROUP_INVALID", "此阶段必须使用其专用原件检查")
	}
	expected := map[string]bool{}
	if stage == "direction" {
		for _, v := range source.ReferencedEntities {
			expected[v.ID] = true
		}
	} else if stage == "coverage" {
		for _, v := range source.OrderedShots {
			expected[v.Entity.ID] = true
		}
	}
	if noSubjects && (stage != "direction" || len(expected) != 0) {
		return out, invocationError("STORY_METHOD_GROUP_INVALID", "有明确角色或场景时不能跳过方向核对")
	}
	if stage == "direction" && len(expected) == 0 && !noSubjects {
		out.Blockers = append(out.Blockers, "请明确确认本片没有独立角色或场景方向，而不是以空列表通过")
	}
	var inputRaw []byte
	if e = tx.QueryRow(ctx, `SELECT input FROM story_method_invocations WHERE invocation_id=$1`, a.InvocationID).Scan(&inputRaw); e != nil {
		return out, e
	}
	var input domain.StoryMethodInputV1
	if e = json.Unmarshal(inputRaw, &input); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT i.id::text,i.entity_id::text,i.generation,i.state,i.selected_result_id::text,r.checker_digest,r.proof FROM story_method_items i LEFT JOIN story_method_results r ON r.id=i.selected_result_id AND r.invocation_id=i.invocation_id WHERE i.invocation_id=$1 AND i.group_id=$2 ORDER BY i.ordinal,i.id`, a.InvocationID, a.GroupID)
	if e != nil {
		return out, e
	}
	type item struct {
		id             string
		entity         *string
		generation     int
		state          string
		result, digest *string
		raw            []byte
	}
	items := []item{}
	for rows.Next() {
		var v item
		if e = rows.Scan(&v.id, &v.entity, &v.generation, &v.state, &v.result, &v.digest, &v.raw); e != nil {
			rows.Close()
			return out, e
		}
		items = append(items, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if stage == "sample" {
		if len(items) != 1 || items[0].entity == nil {
			out.Blockers = append(out.Blockers, "请明确选择并制作一镜样片")
		} else {
			for _, v := range source.OrderedShots {
				if v.Entity.ID == *items[0].entity {
					expected[v.Entity.ID] = true
				}
			}
		}
	}
	if len(items) != len(expected) || stage != "direction" && len(expected) == 0 {
		out.Blockers = append(out.Blockers, "实际条目与本片原稿不完整对应")
	}
	seen := map[string]bool{}
	for _, i := range items {
		if i.entity == nil || !expected[*i.entity] || seen[*i.entity] {
			out.Blockers = append(out.Blockers, "存在重复或不属于本片的制作条目")
			continue
		}
		seen[*i.entity] = true
		if i.state != "accepted" || i.result == nil || i.digest == nil || len(i.raw) == 0 {
			out.Blockers = append(out.Blockers, "仍有实际候选没有明确接收")
			continue
		}
		var c StoryMethodCandidateCheckV1
		if json.Unmarshal(i.raw, &c) != nil || !c.Ready || c.Scope != domain.StoryMethodSourceScopeV1(invocationIdentity(scope)) || c.Request.Action.InvocationID != a.InvocationID || c.Digest != *i.digest {
			return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原候选接收证明不完整")
		}
		pin := c.Digest
		c.Digest = ""
		if textRevisionHash(c) != pin {
			return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原候选证明摘要不一致")
		}
		c.Digest = pin
		if e = data.StoryMethodCandidateOwnerTx(ctx, tx, domain.StoryMethodSourceScopeV1(invocationIdentity(scope)), a.InvocationID, a.GroupID, i.id, i.generation, *i.result, c); e != nil {
			return out, e
		}
		if e = data.StoryMethodMediaLineageTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, a.InvocationID, c.Request.Action.SourceDigest, a.SourceDigest); e != nil {
			return out, e
		}
		var matches, selected bool
		e = tx.QueryRow(ctx, `SELECT a.id=$6 AND a.sha256=$7 AND a.size=$8 AND a.width=$9 AND a.height=$10 AND a.duration_ms=$11 AND a.mime_type=$12,t.selected FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.entity_id=$2 AND t.workspace_id=$3 AND t.project_id=$4 AND t.branch_id=$5 FOR SHARE OF t,a`, c.Request.TakeID, *i.entity, scope.WorkspaceID, scope.ProjectID, scope.BranchID, c.AssetID, c.SHA256, c.Size, c.Width, c.Height, c.DurationMS, c.MIME).Scan(&matches, &selected)
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
		if !matches {
			return out, invocationError("STORY_METHOD_GROUP_CONFLICT", "已经接收的实际媒体文件发生变化")
		}
		if !selected {
			out.Blockers = append(out.Blockers, "已经核对的候选还没有明确采用")
		}
		if stage == "coverage" {
			for _, shot := range source.OrderedShots {
				if shot.Entity.ID == *i.entity {
					if shot.CoverageReviewRequired || len(shot.Links) == 0 {
						out.Blockers = append(out.Blockers, "本镜头仍有原文覆盖未明确核对")
					}
					for _, link := range shot.Links {
						if !link.Deleted && link.TakeID != c.Request.TakeID {
							out.Blockers = append(out.Blockers, "原文关联没有固定到已核对的本镜候选")
						}
					}
				}
			}
		}
		want := "image/"
		if stage != "direction" && input.Visual == "video" {
			want = "video/"
		}
		if !strings.HasPrefix(c.MIME, want) {
			out.Blockers = append(out.Blockers, "本次视觉路线所需的真实媒体类型尚未齐全")
		}
		out.Proofs = append(out.Proofs, StoryMethodGroupProofV1{ItemID: i.id, EntityID: *i.entity, Generation: i.generation, ResultID: *i.result, CheckerDigest: pin, TakeID: c.Request.TakeID, AssetID: c.AssetID, SHA256: c.SHA256})
	}
	out.Ready = len(out.Blockers) == 0
	out.Digest = textRevisionHash(out)
	return out, nil
}
func (s *Service) CheckStoryMethodGroup(ctx context.Context, scope Scope, a StoryMethodGroupActionV1, noSubjects bool) (StoryMethodGroupCheckV1, error) {
	var out StoryMethodGroupCheckV1
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storyMethodLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	return checkStoryMethodGroupTx(ctx, tx, scope, a, noSubjects)
}

func scanStoryGroupReceipt(row pgx.Row) (StoryMethodGroupReceiptV1, error) {
	var out StoryMethodGroupReceiptV1
	var raw []byte
	var c, h, state string
	if e := row.Scan(&c, &h, &state, &raw); e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "story-method-action-receipt" || out.ActionType != "group-action" || out.State != "applied" || state != "applied" || out.Request == nil || out.RecordedAt == nil || out.CanonicalRequest != c || out.RequestHash != h {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原阶段操作回执不完整")
	}
	scope := Scope{WorkspaceID: out.Scope.WorkspaceID, ProjectID: out.Scope.ProjectID, BranchID: out.Scope.BranchID, ActorID: out.Scope.ActorID}
	pc, ph := storyGroupCanonical(scope, *out.Request)
	if out.Request.validate(scope) != nil || pc != c || ph != h || out.InvocationID != out.Request.Action.InvocationID || out.MessageID != out.Request.Action.MessageID {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原阶段操作内容与身份不一致")
	}
	if out.Request.Kind == "accept-group" {
		if out.Check == nil || !out.Check.Ready || out.Check.Digest != out.Request.CheckerDigest || !domain.ValidProjectRecipeID(out.ResultID) {
			return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原阶段确认缺少实际核验")
		}
		v := *out.Check
		v.Digest = ""
		if textRevisionHash(v) != out.Check.Digest {
			return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原阶段确认摘要不一致")
		}
	}
	return out, nil
}
func (s *Service) ApplyStoryMethodGroup(ctx context.Context, scope Scope, in StoryMethodGroupRequestV1) (StoryMethodGroupReceiptV1, error) {
	var out StoryMethodGroupReceiptV1
	if e := in.validate(scope); e != nil {
		return out, e
	}
	a := in.Action
	c, h := storyGroupCanonical(scope, in)
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storyMethodLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "story-method-action:"+a.MessageID); e != nil {
		return out, e
	}
	prior, e := scanStoryGroupReceipt(tx.QueryRow(ctx, `SELECT canonical_request,request_hash,state,receipt FROM story_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if prior.CanonicalRequest != c {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原阶段操作身份已绑定其他内容")
		}
		return prior, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	source, stage, e := storyGroupSourceTx(ctx, tx, scope, a)
	if e != nil {
		return out, e
	}
	at := time.Now().UTC()
	out = StoryMethodGroupReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "group-action", State: "applied", Scope: invocationIdentity(scope), InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, CanonicalRequest: c, RequestHash: h, RecordedAt: &at}
	if in.Kind == "select-sample" {
		if stage != "sample" {
			return out, invocationError("STORY_METHOD_GROUP_INVALID", "只有样片阶段可以选择样片镜头")
		}
		var existing int
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM story_method_items WHERE group_id=$1`, a.GroupID).Scan(&existing); e != nil {
			return out, e
		}
		if existing != 0 {
			return out, invocationError("STORY_METHOD_GROUP_CONFLICT", "样片原选择已保存，不能替换或丢弃原操作")
		}
		var chosen *domain.StoryMethodShotSourceV1
		for i := range source.OrderedShots {
			if source.OrderedShots[i].Entity.ID == in.Shot.EntityID && source.OrderedShots[i].Entity.Revision == in.Shot.Revision {
				chosen = &source.OrderedShots[i]
			}
		}
		if chosen == nil {
			return out, invocationError("STORY_METHOD_GROUP_CONFLICT", "样片必须是当前原稿中的真实镜头及版本")
		}
		out.ItemID = domain.StoryMethodDerivedID(a.InvocationID, "item/sample", chosen.Entity.ID)
		ids := []string{}
		for _, r := range chosen.Requirements {
			ids = append(ids, r.ID)
		}
		if _, e = tx.Exec(ctx, `INSERT INTO story_method_items(id,invocation_id,group_id,item_key,ordinal,kind,entity_id,requirement_ids,state) VALUES($1,$2,$3,$4::text,0,'shot',$4::uuid,$5,'waiting_input')`, out.ItemID, a.InvocationID, a.GroupID, chosen.Entity.ID, marshal(ids)); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO story_method_item_generations(item_id,generation,source_digest) VALUES($1,1,$2)`, out.ItemID, a.SourceDigest); e != nil {
			return out, e
		}
	} else if in.Kind == "bind-silent-edit" {
		if stage != "sound-edit" {
			return out, invocationError("STORY_METHOD_GROUP_INVALID", "无旁白路线须在声音剪辑阶段明确")
		}
		// Insert the durable action before its metadata FK, within this same transaction.
	} else {
		check, e := checkStoryMethodGroupTx(ctx, tx, scope, a, in.NoSubjects)
		if e != nil {
			return out, e
		}
		if !check.Ready || check.Digest != in.CheckerDigest {
			return out, invocationError("STORY_METHOD_GROUP_CONFLICT", "本组仍有未确认候选或核对内容已经变化")
		}
		out.Check = &check
		out.ResultID = domain.StoryMethodDerivedID(a.MessageID, "result", "group")
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_actions(message_id,invocation_id,actor_id,canonical_request,request_hash,state,receipt,applied_at) VALUES($1,$2,$3,$4,$5,'applied',$6,$7)`, a.MessageID, a.InvocationID, scope.ActorID, c, h, marshal(out), at); e != nil {
		return out, e
	}
	if in.Kind == "bind-silent-edit" {
		out.ItemID, e = data.BindStoryMethodSilentTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, a.InvocationID, a.GroupID, a.MessageID, *in.Silent)
		if e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `UPDATE story_method_actions SET receipt=$2 WHERE message_id=$1`, a.MessageID, marshal(out)); e != nil {
			return out, e
		}
	}
	if in.Kind == "accept-group" {
		if out.Check.Editing != nil {
			if _, e = tx.Exec(ctx, `UPDATE story_method_items SET state='accepted',revision=revision+1,reason=$3 WHERE id=$1 AND group_id=$2 AND state='waiting_input'`, out.Check.Editing.ItemID, a.GroupID, in.Reason); e != nil {
				return out, e
			}
		}
		if _, e = tx.Exec(ctx, `INSERT INTO story_method_results(id,invocation_id,group_id,generation,action_id,actor_id,checker_digest,proof,reason) VALUES($1,$2,$3,1,$4,$5,$6,$7,$8)`, out.ResultID, a.InvocationID, a.GroupID, a.MessageID, scope.ActorID, out.Check.Digest, marshal(out.Check), in.Reason); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `UPDATE story_method_groups SET state='accepted',accepted_result_id=$2,blockers='[]',revision=revision+1 WHERE id=$1`, a.GroupID, out.ResultID); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `UPDATE story_method_groups SET state='waiting_input',revision=revision+1 WHERE invocation_id=$1 AND ordinal=(SELECT ordinal+1 FROM story_method_groups WHERE id=$2) AND state='blocked'`, a.InvocationID, a.GroupID); e != nil {
			return out, e
		}
	} else {
		if _, e = tx.Exec(ctx, `UPDATE story_method_groups SET blockers='[]',revision=revision+1 WHERE id=$1`, a.GroupID); e != nil {
			return out, e
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_invocations SET revision=revision+1 WHERE invocation_id=$1`, a.InvocationID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, a.InvocationID, "orafo-plan-"+a.InvocationID, a.MessageID); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (r *Repository) StoryMethodGroupReceipt(ctx context.Context, scope Scope, id, message string) (StoryMethodGroupReceiptV1, error) {
	out := StoryMethodGroupReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "group-action", State: "not_found", Scope: invocationIdentity(scope), InvocationID: id, MessageID: message}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(message) {
		return out, invocationError("STORY_METHOD_GROUP_INVALID", "原阶段身份不完整")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	var actor string
	if e = tx.QueryRow(ctx, `SELECT actor_id::text FROM production_plans WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&actor); e != nil {
		return out, e
	}
	if actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	saved, e := scanStoryGroupReceipt(tx.QueryRow(ctx, `SELECT canonical_request,request_hash,state,receipt FROM story_method_actions WHERE invocation_id=$1 AND message_id=$2 AND actor_id=$3`, id, message, scope.ActorID))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if saved.Scope != invocationIdentity(scope) || saved.InvocationID != id || saved.MessageID != message {
		return out, pgx.ErrNoRows
	}
	return saved, nil
}
