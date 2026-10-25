package data

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type CreativeToolReceipt struct {
	SchemaVersion    int                        `json:"schemaVersion"`
	OperationID      string                     `json:"operationId"`
	Profile          string                     `json:"profile"`
	ProjectID        string                     `json:"projectId"`
	BranchID         string                     `json:"branchId"`
	TargetEntityID   string                     `json:"targetEntityId"`
	ScriptDocumentID string                     `json:"scriptDocumentId,omitempty"`
	State            string                     `json:"state"`
	Steps            []domain.CreativeToolStep  `json:"steps"`
	GenerationPrompt string                     `json:"generationPrompt"`
	ReferenceAssetID string                     `json:"referenceAssetId,omitempty"`
	Request          domain.CreativeToolRequest `json:"request"`
}

type creativeToolCreationIntentKey struct{}

// This hook is a no-op for ordinary project creation. The private context can
// only be made by PrepareCreativeTool, and commits the complete recovery intent
// atomically with the original project.create in the existing command ledger.
func recordCreativeToolCreationIntent(ctx context.Context, tx pgx.Tx, p Principal, operation, project, branch string) error {
	in, ok := ctx.Value(creativeToolCreationIntentKey{}).(domain.CreativeToolRequest)
	if !ok {
		return nil
	}
	if in.OperationID != operation || in.Profile == "image-to-anime" {
		return domain.E("scope_mismatch", "创作工具恢复意图与创建操作不一致")
	}
	raw, _ := json.Marshal(in)
	result, _ := json.Marshal(creativeReceipt(in, project, branch, "requires_input"))
	_, e := tx.Exec(ctx, `INSERT INTO commands(id,workspace_id,project_id,branch_id,actor_id,type,request_hash,payload,result,changes,correlation_id) VALUES($1,$2,$3,$4,$5,'creative.tool.intent',$6,$7,$8,'[]'::jsonb,$9)`, domain.CreativeToolDerivedID(operation, "intent:"+p.WorkspaceID+":"+p.UserID), p.WorkspaceID, project, branch, p.UserID, domain.CreativeToolDigest(in), raw, result, operation)
	return e
}

func creativeReceipt(in domain.CreativeToolRequest, project, branch, state string) CreativeToolReceipt {
	target := domain.CreativeToolDerivedID(in.OperationID, "script")
	if domain.CreativeToolImage(in.Profile) {
		target = domain.CreativeToolDerivedID(in.OperationID, "image")
	}
	r := CreativeToolReceipt{SchemaVersion: 1, OperationID: in.OperationID, Profile: in.Profile, ProjectID: project, BranchID: branch, TargetEntityID: target, State: state, Steps: []domain.CreativeToolStep{}, GenerationPrompt: domain.CompileCreativeToolPrompt(in), ReferenceAssetID: in.ReferenceAssetID, Request: in}
	if state != "prepared" {
		return r
	}
	if domain.CreativeToolImage(in.Profile) {
		r.Steps = append(r.Steps, domain.CreativeToolStep{ID: "image", Label: "生成图片", Action: "runtime.image", EntityID: target, Status: "ready"}, domain.CreativeToolStep{ID: "image-review", Label: "核对并采用图片", Action: "review.take", EntityID: target, Status: "pending", Reason: "生成后核对实际原件，采用须本人确认"})
		return r
	}
	r.ScriptDocumentID = domain.CreativeToolDerivedID(in.OperationID, "script-document")
	r.Steps = append(r.Steps, domain.CreativeToolStep{ID: "plan", Label: "生成制作方案", Action: "runtime.text", EntityID: target, Status: "ready"}, domain.CreativeToolStep{ID: "script-review", Label: "审阅剧本并拆分镜头", Action: "script.review", EntityID: target, Status: "pending", Reason: "模型提案与原稿分开，须审阅后写入正文"}, domain.CreativeToolStep{ID: "character", Label: "角色设定图", Action: "runtime.image", EntityID: domain.CreativeToolDerivedID(in.OperationID, "character"), Status: "ready"})
	for i := 0; i < in.DurationSeconds/5; i++ {
		r.Steps = append(r.Steps, domain.CreativeToolStep{ID: fmt.Sprintf("shot-%d", i+1), Label: fmt.Sprintf("第%d镜首帧与视频", i+1), Action: "shot.production", EntityID: domain.CreativeToolDerivedID(in.OperationID, fmt.Sprintf("shot-%d", i+1)), Status: "pending", Reason: "先填写并审阅镜头，再生成及采用首帧；视频保留原首帧门槛"})
	}
	r.Steps = append(r.Steps, domain.CreativeToolStep{ID: "edit", Label: "声音、字幕与时间线", Action: "timeline.edit", EntityID: target, Status: "pending", Reason: "只使用实际生成和上传的候选"}, domain.CreativeToolStep{ID: "delivery", Label: "检查实际成片", Action: "delivery.review", EntityID: target, Status: "blocked", Reason: "须满足原成片导出、真实文件和人工验收条件"})
	return r
}

func decodeCreativeToolPayload(raw []byte) (domain.CreativeToolRequest, error) {
	var in domain.CreativeToolRequest
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(&in); e != nil {
		return in, domain.E("invalid_argument", "创作工具请求字段不正确")
	}
	if e := d.Decode(new(any)); e != io.EOF {
		return in, domain.E("invalid_argument", "创作工具请求只能有一个对象")
	}
	return domain.NormalizeCreativeToolRequest(in)
}

func (s *Store) PrepareCreativeTool(ctx context.Context, p Principal, in domain.CreativeToolRequest) (CreativeToolReceipt, error) {
	in, e := domain.NormalizeCreativeToolRequest(in)
	if e != nil {
		return CreativeToolReceipt{}, e
	}
	if !CanEdit(p) {
		return CreativeToolReceipt{}, domain.E("forbidden", "当前身份不能准备创作工程")
	}
	prior, e := s.CreativeToolReceipt(ctx, p, in.OperationID)
	if e == nil {
		if domain.CreativeToolDigest(prior.Request) != domain.CreativeToolDigest(in) {
			return CreativeToolReceipt{}, domain.E("idempotency_conflict", "此操作已用于其他创作资料，请保留原回执")
		}
		if prior.State == "prepared" {
			return prior, nil
		}
	}
	if e != nil {
		var de *domain.Error
		if !errors.As(e, &de) || de.Code != "not_found" {
			return CreativeToolReceipt{}, e
		}
	}
	var project, branch string
	if in.Profile == "image-to-anime" {
		project, branch = in.SourceProjectID, in.SourceBranchID
	} else {
		pr, err := s.CreateProjectOperation(context.WithValue(ctx, creativeToolCreationIntentKey{}, in), p, in.Title, "blank", domain.CreativeToolDescription(in), in.OperationID)
		if err != nil {
			return CreativeToolReceipt{}, err
		}
		project, branch = pr.ID, pr.BranchID
	}
	snap, e := s.SnapshotBranch(ctx, p, project, branch)
	if e != nil {
		return CreativeToolReceipt{}, e
	}
	if len(snap.Brief) == 0 {
		return CreativeToolReceipt{}, domain.E("invalid_state", "工程简报不可核对，请保留原操作")
	}
	briefID := domain.String(snap.Brief, "id")
	ids := creativeEntityIDs(in)
	revs := map[string]int64{project: 1, branch: 1, briefID: 1}
	if in.Profile == "image-to-anime" {
		revs = map[string]int64{project: snap.Project.Revision, branch: snap.Project.BranchHeadRevision}
	}
	for _, id := range ids {
		revs[id] = 0
		revs[domain.CreativeToolDerivedID(in.OperationID, "board:"+id)] = 0
	}
	if !domain.CreativeToolImage(in.Profile) {
		revs[domain.CreativeToolDerivedID(in.OperationID, "script-document")] = 0
	}
	payload, _ := json.Marshal(in)
	c := domain.Command{CommandID: domain.CreativeToolDerivedID(in.OperationID, "command:"+p.WorkspaceID+":"+p.UserID), Type: domain.CreativeToolPrepare, SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: ids}, ExpectedRevisions: revs, Payload: payload, CorrelationID: in.OperationID}
	if !domain.CreativeToolImage(in.Profile) {
		if snap.Project.Revision != 1 || len(snap.Entities) != 0 {
			return CreativeToolReceipt{}, domain.E("revision_conflict", "原工程已有修改，请保留内容并回到原工程")
		}
		proof, cleanup, err := s.creativeToolInitialTimelineLease(ctx, p, project, branch, snap.Project.TimelineID)
		if err != nil {
			return CreativeToolReceipt{}, err
		}
		defer cleanup()
		c.EditLeases = []domain.EditLeaseProof{proof}
	}
	if _, e = s.Execute(ctx, p, c); e != nil {
		return CreativeToolReceipt{}, e
	}
	return s.CreativeToolReceipt(ctx, p, in.OperationID)
}

// Preparing the creator's brand-new timeline uses the same presence and lease
// admission as the editor. It never requests takeover and releases before reply.
func (s *Store) creativeToolInitialTimelineLease(ctx context.Context, p Principal, project, branch, timeline string) (domain.EditLeaseProof, func(), error) {
	noop := func() {}
	var random [32]byte
	if _, e := rand.Read(random[:]); e != nil {
		return domain.EditLeaseProof{}, noop, e
	}
	client, token := domain.ID(), hex.EncodeToString(random[:])
	if _, e := s.HeartbeatPresence(ctx, p, project, client, domain.PresenceHeartbeat{ClientToken: token, BranchID: branch, Sequence: 1, State: domain.PresenceState{Surface: "overview", Activity: "viewing", Selection: []string{}}}); e != nil {
		return domain.EditLeaseProof{}, noop, e
	}
	leave := func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = s.LeavePresence(cleanup, p, project, client, token)
	}
	current, e := s.EditLease(ctx, p, project, "timeline", timeline)
	if e != nil {
		leave()
		return domain.EditLeaseProof{}, noop, e
	}
	lease, e := s.ApplyLeaseAction(ctx, p, project, "timeline", timeline, domain.LeaseAction{OperationID: domain.ID(), Action: "acquire", ClientID: client, ClientToken: token, Token: token, ExpectedGeneration: current.Generation})
	if e != nil {
		leave()
		return domain.EditLeaseProof{}, noop, e
	}
	if lease.Proof == nil {
		leave()
		return domain.EditLeaseProof{}, noop, domain.E("lease_required", "新工程时间线暂由其他窗口编辑，请回原工程核对")
	}
	cleanup := func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = s.ApplyLeaseAction(c, p, project, "timeline", timeline, domain.LeaseAction{OperationID: domain.ID(), Action: "release", ClientID: client, ClientToken: token, Token: token, ExpectedGeneration: lease.Proof.Generation})
		leave()
	}
	return *lease.Proof, cleanup, nil
}

// CreativeToolReceipt only reads the original command. It never resumes a write.
func (s *Store) CreativeToolReceipt(ctx context.Context, p Principal, operation string) (CreativeToolReceipt, error) {
	if !domain.ValidID(operation) {
		return CreativeToolReceipt{}, domain.E("invalid_argument", "原操作标识无效")
	}
	var project, branch string
	var raw []byte
	e := s.Pool.QueryRow(ctx, `SELECT project_id::text,branch_id::text,payload FROM commands WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 AND type=$4`, domain.CreativeToolDerivedID(operation, "command:"+p.WorkspaceID+":"+p.UserID), p.WorkspaceID, p.UserID, domain.CreativeToolPrepare).Scan(&project, &branch, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		var digest string
		ce := s.Pool.QueryRow(ctx, `SELECT project_id::text,branch_id::text,payload,request_hash FROM commands WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 AND type='creative.tool.intent'`, domain.CreativeToolDerivedID(operation, "intent:"+p.WorkspaceID+":"+p.UserID), p.WorkspaceID, p.UserID).Scan(&project, &branch, &raw, &digest)
		if errors.Is(ce, pgx.ErrNoRows) {
			return CreativeToolReceipt{}, domain.E("not_found", "尚未找到原创作工具回执，请保留原操作标识")
		}
		if ce != nil {
			return CreativeToolReceipt{}, ce
		}
		if ce = s.CheckProject(ctx, p, project); ce != nil {
			return CreativeToolReceipt{}, ce
		}
		in, ce := decodeCreativeToolPayload(raw)
		if ce != nil {
			return CreativeToolReceipt{}, ce
		}
		if in.OperationID != operation || domain.CreativeToolDigest(in) != digest {
			return CreativeToolReceipt{}, domain.E("invalid_state", "原创作工具恢复资料不可核对")
		}
		return creativeReceipt(in, project, branch, "requires_input"), nil
	}
	if e != nil {
		return CreativeToolReceipt{}, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return CreativeToolReceipt{}, e
	}
	in, e := decodeCreativeToolPayload(raw)
	if e != nil {
		return CreativeToolReceipt{}, e
	}
	return creativeReceipt(in, project, branch, "prepared"), nil
}

func creativeEntityIDs(in domain.CreativeToolRequest) []string {
	if domain.CreativeToolImage(in.Profile) {
		return []string{domain.CreativeToolDerivedID(in.OperationID, "image")}
	}
	ids := []string{domain.CreativeToolDerivedID(in.OperationID, "script"), domain.CreativeToolDerivedID(in.OperationID, "character"), domain.CreativeToolDerivedID(in.OperationID, "location"), domain.CreativeToolDerivedID(in.OperationID, "plan")}
	if in.Product != "" {
		ids = append(ids, domain.CreativeToolDerivedID(in.OperationID, "product"))
	}
	for i := 0; i < in.DurationSeconds/5; i++ {
		ids = append(ids, domain.CreativeToolDerivedID(in.OperationID, fmt.Sprintf("shot-%d", i+1)))
	}
	return ids
}

func (x *commandTx) prepareCreativeTool() error {
	in, e := decodeCreativeToolPayload(x.c.Payload)
	if e != nil {
		return e
	}
	if x.c.CommandID != domain.CreativeToolDerivedID(in.OperationID, "command:"+x.p.WorkspaceID+":"+x.p.UserID) || x.c.CorrelationID != in.OperationID || !reflect.DeepEqual(x.c.Scope.EntityIDs, creativeEntityIDs(in)) {
		return domain.E("scope_mismatch", "创作工具身份与冻结操作不一致")
	}
	if x.c.ExpectedRevisions[x.c.ProjectID] != int64(domain.Number(x.project, "revision")) || x.c.ExpectedRevisions[x.c.BranchID] != int64(domain.Number(x.project, "branch_head_revision")) {
		return domain.E("revision_conflict", "工程或方案已变化，请回原工程核对")
	}
	if in.Profile == "image-to-anime" {
		if in.SourceProjectID != x.c.ProjectID || in.SourceBranchID != x.c.BranchID {
			return domain.E("scope_mismatch", "原图须留在获准的原工程和方案中")
		}
		var valid bool
		if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM assets a JOIN takes t ON t.asset_id=a.id JOIN creative_entities e ON e.id=t.entity_id WHERE a.id=$1 AND a.workspace_id=$2 AND a.project_id=$3 AND e.id=$4 AND e.branch_id=$5 AND a.mime_type IN ('image/png','image/jpeg') AND a.size BETWEEN 1 AND 10000000 AND COALESCE(a.metadata->>'purpose','')<>'mask' AND NOT EXISTS(SELECT 1 FROM asset_trash at WHERE at.asset_id=a.id AND at.trashed))`, in.ReferenceAssetID, x.p.WorkspaceID, x.c.ProjectID, in.SourceEntityID, x.c.BranchID).Scan(&valid); e != nil {
			return e
		}
		if !valid {
			return domain.E("forbidden", "原图不在当前授权工程与对象中，或格式和大小不支持")
		}
	} else {
		var original bool
		if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1 AND project_id=$2 AND actor_id=$3 AND type='project.create')`, projectCreationCommandID(x.p, in.OperationID), x.c.ProjectID, x.p.UserID).Scan(&original); e != nil {
			return e
		}
		if !original || domain.Number(x.project, "revision") != 1 || domain.Number(x.project, "branch_head_revision") != 1 || domain.String(x.project, "description") != domain.CreativeToolDescription(in) {
			return domain.E("scope_mismatch", "准备只允许写入此操作的原创建工程")
		}
		var count int
		if e = x.tx.QueryRow(x.ctx, `SELECT count(*) FROM creative_entities WHERE project_id=$1 AND branch_id=$2`, x.c.ProjectID, x.c.BranchID).Scan(&count); e != nil {
			return e
		}
		if count != 0 {
			return domain.E("revision_conflict", "原工程已有修改，保留内容并回到原工程继续")
		}
		var briefID string
		if e = x.tx.QueryRow(x.ctx, `SELECT id::text FROM briefs WHERE project_id=$1 AND branch_id=$2`, x.c.ProjectID, x.c.BranchID).Scan(&briefID); e != nil {
			return e
		}
		b, e := x.load("brief", briefID, true)
		if e != nil {
			return e
		}
		d := domain.BriefDocument{SchemaVersion: 1, OriginalStatement: in.Prompt, Goal: domain.CreativeToolName(in.Profile) + "：" + in.Prompt, Audience: in.Audience, KeyMessage: in.SellingPoints, Channel: in.CallToAction, AspectRatio: in.Ratio, DurationSeconds: in.DurationSeconds, Style: in.Style, Facts: []domain.BriefFact{}, Constraints: []domain.GoalConstraint{}, Questions: []domain.OpenQuestion{}, Deliverables: []domain.DeliverableRequirement{}}
		format, role := "mp4", "video"
		if domain.CreativeToolImage(in.Profile) {
			format, role = "png", "other"
		}
		d.Deliverables = append(d.Deliverables, domain.DeliverableRequirement{ID: domain.CreativeToolDerivedID(in.OperationID, "deliverable"), Title: in.Title, Format: format, Role: role, Quantity: 1, Required: true, AspectRatio: in.Ratio, DurationSeconds: in.DurationSeconds, Quality: "实际文件、人工核对与采用分别确认；准备工程不是成片完成", AssetIDs: []string{}})
		if in.Product != "" {
			d.Facts = append(d.Facts, domain.BriefFact{ID: domain.CreativeToolDerivedID(in.OperationID, "product-fact"), Field: "product", Value: in.Product, Kind: "setting", Status: "assumed", Source: domain.BriefSource{Kind: "user", Label: "用户填写的商品资料"}})
		}
		if e = x.writeBrief(b, d); e != nil {
			return e
		}
		if !domain.CreativeToolImage(in.Profile) {
			// The blank aggregate avoids the unrelated default four-shot template;
			// once these real narrative objects commit, the existing frontend must
			// reopen it through the original agent/narrative workbench mapping.
			if e = x.update("project", x.project, domain.Row{"kind": "narrative"}); e != nil {
				return e
			}
		}
	}
	create := func(slot, kind, title, content string, props domain.Row, xpos, ypos int) error {
		id := domain.CreativeToolDerivedID(in.OperationID, slot)
		if e := domain.ValidateEntityProperties(kind, props); e != nil {
			return e
		}
		if e := x.insert("entity", domain.Row{"id": id, "type": kind, "title": title, "content": content, "properties": props}); e != nil {
			return e
		}
		return x.insert("boardItem", domain.Row{"id": domain.CreativeToolDerivedID(in.OperationID, "board:"+id), "board_id": x.project["board_id"], "entity_id": id, "x": xpos, "y": ypos})
	}
	prompt := domain.CompileCreativeToolPrompt(in)
	base := func() domain.Row {
		return domain.Row{"schemaVersion": 1, "aspectRatio": in.Ratio, "style": in.Style, "notes": "创作工具准备稿，待人工核对；没有生成或采用素材"}
	}
	if domain.CreativeToolImage(in.Profile) {
		props := base()
		props["prompt"] = prompt
		return create("image", "image", in.Title, "", props, 80, 80)
	}
	if e = create("script", "script", in.Title+" · 剧本", in.Script, base(), 80, 80); e != nil {
		return e
	}
	// One raw block preserves the supplied bytes verbatim, including CRLF and whitespace.
	d := domain.ParseScript("", false)
	if in.Script != "" {
		d.Blocks = []domain.ScriptBlock{{ID: domain.CreativeToolDerivedID(in.OperationID, "script-block"), Kind: "raw", Text: in.Script, ContentRevision: 1}}
	}
	if e = domain.ValidateScript(d); e != nil {
		return e
	}
	if e = x.insert("scriptDocument", domain.Row{"id": domain.CreativeToolDerivedID(in.OperationID, "script-document"), "entity_id": domain.CreativeToolDerivedID(in.OperationID, "script"), "original_document": asRow(domain.ScriptOriginal{EntityRevision: 1, Content: in.Script, SHA256: domain.ScriptHash(in.Script)}), "document": asRow(d)}); e != nil {
		return e
	}
	character := in.Subject
	if character == "" {
		character = "待依据审阅后的剧本填写角色身份、外貌及一致性要求"
	}
	props := base()
	props["prompt"] = character
	if e = create("character", "character", "角色设定 · 待核对", character, props, 80, 500); e != nil {
		return e
	}
	if e = create("location", "location", "场景设定 · 待填写", "待依据剧本确定空间关系与场景不变项", base(), 80, 900); e != nil {
		return e
	}
	if e = create("plan", "note", "制作计划与步骤", prompt, base(), 460, 80); e != nil {
		return e
	}
	if in.Product != "" {
		if e = create("product", "product", "商品资料 · 用户输入", in.Product, base(), 460, 500); e != nil {
			return e
		}
	}
	var track string
	if e = x.tx.QueryRow(x.ctx, `SELECT id::text FROM tracks WHERE project_id=$1 AND branch_id=$2 AND kind='video' ORDER BY sort_order LIMIT 1`, x.c.ProjectID, x.c.BranchID).Scan(&track); e != nil {
		return e
	}
	for i := 0; i < in.DurationSeconds/5; i++ {
		slot := fmt.Sprintf("shot-%d", i+1)
		props := base()
		props["durationSeconds"], props["shotNumber"] = 5, i+1
		if e = create(slot, "shot", fmt.Sprintf("%02d · 待填写镜头", i+1), "", props, 860+(i%3)*360, 80+(i/3)*440); e != nil {
			return e
		}
		clip := domain.CreativeToolDerivedID(in.OperationID, "clip:"+slot)
		if e = x.insert("clip", domain.Row{"id": clip, "timeline_id": x.project["timeline_id"], "entity_id": domain.CreativeToolDerivedID(in.OperationID, slot), "kind": "placeholder", "track_id": track, "start_tick": i * 5000, "source_in_tick": 0, "duration_tick": 5000, "source_timebase": 1000, "timebase": 1000, "playback_rate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1}); e != nil {
			return e
		}
	}
	return nil
}
