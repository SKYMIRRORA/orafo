package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
	"reflect"
	"regexp"
	"strings"
)

type personalImageFrozen struct {
	Proposal      PersonalProposal `json:"proposal"`
	Configuration string           `json:"configuration"`
	BriefRevision int64            `json:"briefRevision"`
}

func personalImageIntent(text string) bool {
	text = regexp.MustCompile("“[^”]*”|「[^」]*」|『[^』]*』|\"[^\"]*\"|`[^`]*`").ReplaceAllString(text, " ")
	if regexp.MustCompile(`(?:不要|别|不用|无需|先不|暂不|不想|禁止).{0,8}(?:生成|制作|画|出图)`).MatchString(text) {
		return false
	}
	if regexp.MustCompile(`(?:[2-9]|两|二|三|四|五|六|七|八|九|十)\s*张`).MatchString(text) {
		return false
	}
	return regexp.MustCompile(`(?:生成|制作|出|画|绘制).{0,12}(?:图片|图像|图|画面|海报)|(?:画|出)\s*(?:一|1)?\s*张`).MatchString(text)
}
func personalImageSize(ratio string) string {
	return map[string]string{"16:9": "1536x864", "9:16": "864x1536", "1:1": "1024x1024", "4:5": "1024x1280", "4:3": "1152x864", "3:4": "864x1152", "2.35:1": "1536x656"}[ratio]
}
func (a *Activities) proposePersonalImage(ctx context.Context, run Run, callID, prompt string) (PersonalProposal, error) {
	var empty PersonalProposal
	b := run.PersonalAgent
	if !personalImageIntent(run.Goal) || b.ProjectID == "" || b.TargetObjectID == "" {
		return empty, personalError("PERSONAL_IMAGE_SCOPE_REQUIRED", "只有明确要求为当前卡制作一张图时才能准备提案")
	}
	if a.Gateway == nil {
		return empty, personalError("CAPABILITY_UNAVAILABLE", "图片服务尚未就绪")
	}
	_, configuration, e := a.Gateway.MethodConfiguration("image.generate")
	if e != nil {
		return empty, personalError("CAPABILITY_UNAVAILABLE", "图片服务尚未就绪")
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	scope := Scope{WorkspaceID: run.Scope.WorkspaceID, ActorID: run.Scope.ActorID, ProjectID: b.ProjectID, BranchID: b.BranchID}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return empty, e
	}
	current, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, run.ID))
	if e != nil {
		return empty, e
	}
	if current.Control != "" || current.State != Running || current.PlanRevision != run.PlanRevision {
		return empty, personalError("CONTROL_PENDING", "本轮已停止准备制作提案")
	}
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte("orafo-personal-image:"+run.ID+":"+callID)).String()
	var existing []byte
	e = tx.QueryRow(ctx, `SELECT data FROM personal_agent_proposals WHERE id=$1`, id).Scan(&existing)
	if e == nil {
		var frozen personalImageFrozen
		if json.Unmarshal(existing, &frozen) != nil {
			return empty, personalError("PERSONAL_PROPOSAL_INVALID", "原提案无法核验")
		}
		if frozen.Proposal.Prompt != prompt {
			return empty, personalError("IDEMPOTENCY_CONFLICT", "工具身份已用于另一提案")
		}
		return frozen.Proposal, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return empty, e
	}
	var other bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM personal_agent_proposals WHERE run_id=$1)`, run.ID).Scan(&other); e != nil {
		return empty, e
	}
	if other {
		return empty, personalError("PERSONAL_IMAGE_LIMIT", "本轮只准备一份单张图片提案")
	}
	var targetRevision, briefRevision int64
	var ratio, kind, targetTitle string
	if e = tx.QueryRow(ctx, `SELECT e.revision,e.type,left(e.title,120),b.revision,b.aspect_ratio FROM creative_entities e JOIN briefs b ON b.project_id=e.project_id AND b.branch_id=e.branch_id WHERE e.id::text=$1 AND e.project_id::text=$2 AND e.branch_id::text=$3 AND e.workspace_id::text=$4 FOR SHARE OF e,b`, b.TargetObjectID, b.ProjectID, b.BranchID, run.Scope.WorkspaceID).Scan(&targetRevision, &kind, &targetTitle, &briefRevision, &ratio); e != nil {
		return empty, e
	}
	if targetRevision != b.TargetRevision {
		return empty, personalError("PERSONAL_TARGET_CONFLICT", "当前卡已更新，请按新内容重新准备提案")
	}
	if kind != "design" && kind != "shot" && kind != "image" && kind != "character" && kind != "location" {
		return empty, personalError("PERSONAL_IMAGE_TARGET_INVALID", "请先选中画面、图文、人物或场景卡")
	}
	size := personalImageSize(ratio)
	if size == "" || !gateway.ImageSizeAllowed(a.Gateway.ImageProtocol, size) {
		return empty, personalError("CONTROL_UNSUPPORTED", "当前图片服务不支持项目画幅")
	}
	proposal := PersonalProposal{ID: id, Revision: 1, RunID: run.ID, Kind: "image", ProjectID: b.ProjectID, BranchID: b.BranchID, TargetObjectID: b.TargetObjectID, TargetRevision: targetRevision, Prompt: prompt, Size: size, State: "pending", ChildRunID: uuid.NewSHA1(uuid.NameSpaceOID, []byte("orafo-personal-image-child:"+id)).String(), ArtifactRefs: []string{}, DeliveryState: "waiting_approval"}
	proposal.TargetTitle = targetTitle
	frozen := personalImageFrozen{Proposal: proposal, Configuration: configuration, BriefRevision: briefRevision}
	if e = freezePersonalImageQuote(a.Gateway, &frozen); e != nil {
		return empty, e
	}
	proposal = frozen.Proposal
	if _, e = tx.Exec(ctx, `INSERT INTO personal_agent_proposals(id,conversation_id,run_id,tool_call_id,data,child_run_id) VALUES($1,$2,$3,$4,$5,$6)`, id, b.ConversationID, run.ID, callID, marshal(frozen), proposal.ChildRunID); e != nil {
		return empty, e
	}
	if e = appendEvent(ctx, tx, run.ID, "personal.image.proposed", map[string]any{"proposalId": id, "count": 1, "targetObjectId": proposal.TargetObjectID, "generationStarted": false}); e != nil {
		return empty, e
	}
	if e = tx.Commit(ctx); e != nil {
		return empty, e
	}
	return proposal, nil
}
func scanPersonalProposal(row rowScanner) (p PersonalProposal, f personalImageFrozen, e error) {
	var raw []byte
	e = row.Scan(&p.ID, &p.Revision, &p.State, &p.ChildRunID, &p.CreatedAt, &raw)
	if e != nil {
		return
	}
	if e = json.Unmarshal(raw, &f); e != nil {
		return
	}
	saved := p
	p = f.Proposal
	p.ID = saved.ID
	p.Revision = saved.Revision
	p.State = saved.State
	p.ChildRunID = saved.ChildRunID
	p.CreatedAt = saved.CreatedAt
	p.ArtifactRefs = []string{}
	return
}

const personalProposalColumns = `id,revision,state,child_run_id,created_at,data`

func (r *Repository) personalProposals(ctx context.Context, runID string) ([]PersonalProposal, error) {
	rows, e := r.Pool.Query(ctx, `SELECT `+personalProposalColumns+` FROM personal_agent_proposals WHERE run_id=$1 ORDER BY created_at,id`, runID)
	if e != nil {
		return nil, e
	}
	out := []PersonalProposal{}
	for rows.Next() {
		p, _, e := scanPersonalProposal(rows)
		if e != nil {
			rows.Close()
			return nil, e
		}
		out = append(out, p)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	for i := range out {
		if e = r.projectPersonalProposal(ctx, &out[i]); e != nil {
			return nil, e
		}
	}
	return out, nil
}
func (r *Repository) projectPersonalProposal(ctx context.Context, p *PersonalProposal) error {
	p.ArtifactRefs = []string{}
	if p.State == "rejected" {
		p.DeliveryState = "rejected"
		return nil
	}
	if p.State == "pending" {
		p.DeliveryState = "waiting_approval"
		return nil
	}
	child, e := r.Get(ctx, p.ChildRunID)
	if errors.Is(e, pgx.ErrNoRows) {
		p.DeliveryState = "unknown"
		return nil
	}
	if e != nil {
		return e
	}
	p.ChildRun = &child
	switch child.State {
	case Succeeded:
		for _, ref := range child.Result.ArtifactRefs {
			if !strings.HasPrefix(ref, "take:") {
				continue
			}
			var assetID string
			e = r.Pool.QueryRow(ctx, `SELECT a.id::text FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id::text=$1 AND t.entity_id::text=$2 AND t.project_id::text=$3 AND t.branch_id::text=$4 AND a.mime_type IN('image/png','image/jpeg','image/webp') AND a.size>0`, strings.TrimPrefix(ref, "take:"), p.TargetObjectID, p.ProjectID, p.BranchID).Scan(&assetID)
			if errors.Is(e, pgx.ErrNoRows) {
				continue
			}
			if e != nil {
				return e
			}
			p.ArtifactRefs = append(p.ArtifactRefs, ref, "asset:"+assetID)
		}
		p.DeliveryState = "unknown"
		if len(p.ArtifactRefs) > 0 {
			p.DeliveryState = "candidate_ready"
		}
	case Failed:
		p.DeliveryState = "failed"
	case Cancelled:
		p.DeliveryState = "cancelled"
	case WaitingExternal, Interrupted, WaitingInput, WaitingApproval, Paused, Pausing, CancelRequested:
		p.DeliveryState = "unknown"
	case Queued, Running:
		p.DeliveryState = "producing"
	default:
		p.DeliveryState = "unknown"
	}
	return nil
}

// Called by the ordinary image admission inside its original transaction. A
// confirmed proposal is a fence, not a second generation implementation.
func (r *Repository) lockPersonalImageChild(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.PersonalImageProposalID == "" {
		return nil
	}
	p, f, e := scanPersonalProposal(tx.QueryRow(ctx, `SELECT `+personalProposalColumns+` FROM personal_agent_proposals WHERE child_run_id=$1 FOR UPDATE`, run.ID))
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	var owner, workspace string
	if e = tx.QueryRow(ctx, `SELECT c.actor_id,c.workspace_id FROM personal_agent_conversations c JOIN personal_agent_proposals p ON p.conversation_id=c.id WHERE p.id=$1`, p.ID).Scan(&owner, &workspace); e != nil {
		return e
	}
	if p.State != "confirmed" || run.Scope.ActorID != owner || run.Scope.WorkspaceID != workspace || run.Scope.ProjectID != p.ProjectID || run.Scope.BranchID != p.BranchID || !reflect.DeepEqual(run.Scope.ObjectIDs, []string{p.TargetObjectID}) || run.Goal != p.Prompt || run.Size != p.Size || run.Modality != "image" || run.Mode != "delegate" || run.Budget.MaxSteps != 1 || run.Budget.MaxImages != 1 {
		return personalError("PERSONAL_PROPOSAL_CONFLICT", "制作请求与原确认提案不一致")
	}
	var target, brief int64
	if e = tx.QueryRow(ctx, `SELECT e.revision,b.revision FROM creative_entities e JOIN briefs b ON b.project_id=e.project_id AND b.branch_id=e.branch_id WHERE e.id::text=$1 AND e.project_id::text=$2 AND e.branch_id::text=$3 FOR SHARE OF e,b`, p.TargetObjectID, p.ProjectID, p.BranchID).Scan(&target, &brief); e != nil {
		return e
	}
	if target != p.TargetRevision || brief != f.BriefRevision {
		return personalError("PERSONAL_TARGET_CONFLICT", "目标或项目画幅已变化，请重新准备提案")
	}
	return nil
}
