package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"strings"
)

type CharacterMethodPackagePreviewV1 struct {
	SchemaVersion int                                     `json:"schemaVersion"`
	InvocationID  string                                  `json:"invocationId"`
	Revision      int64                                   `json:"revision"`
	SourceDigest  string                                  `json:"sourceDigest"`
	Plan          domain.CharacterMethodViewPlanV1        `json:"plan"`
	Manifest      domain.CharacterMethodPackageManifestV1 `json:"manifest"`
}
type CharacterMethodPackageReceiptV1 struct {
	SchemaVersion  int                                     `json:"schemaVersion"`
	Kind           string                                  `json:"kind"`
	State          string                                  `json:"state"`
	InvocationID   string                                  `json:"invocationId"`
	MessageID      string                                  `json:"messageId"`
	Request        *domain.CharacterMethodPackageRequestV1 `json:"request,omitempty"`
	RequestHash    string                                  `json:"requestHash"`
	CommandID      string                                  `json:"commandId"`
	PackageID      string                                  `json:"packageId,omitempty"`
	AssetID        string                                  `json:"assetId,omitempty"`
	TakeID         string                                  `json:"takeId,omitempty"`
	SHA256         string                                  `json:"sha256,omitempty"`
	Size           int64                                   `json:"size,omitempty"`
	ManifestDigest string                                  `json:"manifestDigest,omitempty"`
	Revision       int64                                   `json:"revision"`
	Result         *domain.Result                          `json:"result,omitempty"`
	Code           string                                  `json:"code,omitempty"`
	Message        string                                  `json:"message,omitempty"`
}
type CharacterMethodArchiveVerifier func(context.Context, Principal, domain.Row, domain.CharacterMethodViewPlanV1, domain.CharacterMethodPackageManifestV1) error
type characterMethodArchiveVerifierKey struct{}

func WithCharacterMethodArchiveVerifier(ctx context.Context, v CharacterMethodArchiveVerifier) context.Context {
	return context.WithValue(ctx, characterMethodArchiveVerifierKey{}, v)
}

func characterPackageCanonical(p Principal, project string, in domain.CharacterMethodPackageRequestV1) (string, string) {
	b := marshalJSON(struct {
		WorkspaceID, ProjectID, ActorID string
		Request                         domain.CharacterMethodPackageRequestV1
	}{p.WorkspaceID, project, p.UserID, in})
	return string(b), Hash(string(b))
}
func characterPackageReady(ctx context.Context, tx pgx.Tx, p Principal, project string, a domain.CharacterMethodActionV1, name, version string) (CharacterMethodRecordV1, CharacterMethodPackagePreviewV1, error) {
	var out CharacterMethodPackagePreviewV1
	r, e := CharacterMethodRecordTx(ctx, tx, p, project, a.BranchID, a.InvocationID, true)
	if e != nil {
		return r, out, e
	}
	if r.Stage != "package" || r.Revision != a.ExpectedRevision || r.SourceDigest != a.SourceDigest {
		return r, out, domain.E("character_method_package_changed", "原包阶段、来源或修订号已变化")
	}
	var ready bool
	e = tx.QueryRow(ctx, `SELECT p.control='' AND EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=i.dependency_lock->>'installId' AND s.status='enabled' AND s.workspace_id=$2 AND s.project_id=$3 AND s.dependency_lock_id=i.dependency_lock->>'id') AND now()<i.created_at+make_interval(secs=>(i.input->'budget'->>'maxDurationSeconds')::integer) AND NOT EXISTS(SELECT 1 FROM character_method_generations g WHERE g.invocation_id=i.invocation_id AND g.state IN('queued','running','unknown')) AND NOT EXISTS(SELECT 1 FROM character_method_actions x WHERE x.invocation_id=i.invocation_id AND x.state='received' AND x.message_id<>$4) FROM character_method_invocations i JOIN production_plans p ON p.id=i.invocation_id WHERE i.invocation_id=$1`, a.InvocationID, p.WorkspaceID, project, a.MessageID).Scan(&ready)
	if e != nil {
		return r, out, e
	}
	if !ready {
		return r, out, domain.E("character_method_action_conflict", "原运行仍待核对、方法已停用或时限已到，未发布固定包")
	}
	source, e := ResolveCharacterMethodSourceTx(ctx, tx, p, project, r.SourceRequest)
	if e != nil {
		return r, out, e
	}
	if source.SourceDigest != r.SourceDigest {
		return r, out, domain.E("character_method_source_changed", "原身份或来源发生方法外修改")
	}
	var raw []byte
	var digest string
	var plan domain.CharacterMethodViewPlanV1
	if e = tx.QueryRow(ctx, `SELECT plan,digest FROM character_method_view_plans WHERE invocation_id=$1`, a.InvocationID).Scan(&raw, &digest); e != nil {
		return r, out, e
	}
	if e = json.Unmarshal(raw, &plan); e != nil {
		return r, out, e
	}
	compiled, e := domain.CompileCharacterMethodViewPlanV1(r.Source, plan.Request)
	if e != nil {
		return r, out, e
	}
	if !reflect.DeepEqual(compiled, plan) || plan.Digest != digest || plan.Request.InvocationID != a.InvocationID {
		return r, out, domain.E("character_method_unverifiable", "原固定视图计划无法核对")
	}
	rows, e := tx.Query(ctx, `SELECT g.candidate,v.review FROM character_method_items i JOIN character_method_generations g ON g.item_id=i.id AND g.generation=i.generation JOIN character_method_reviews v ON v.item_id=i.id AND v.generation=i.generation WHERE i.invocation_id=$1 AND i.kind='view' AND i.state='accepted' AND g.state='accepted' AND v.decision='accepted' ORDER BY i.ordinal,i.id`, a.InvocationID)
	if e != nil {
		return r, out, e
	}
	candidates := []domain.CharacterMethodCandidateV1{}
	reviews := []domain.CharacterMethodReviewV1{}
	for rows.Next() {
		var cRaw, rRaw []byte
		if e = rows.Scan(&cRaw, &rRaw); e != nil {
			rows.Close()
			return r, out, e
		}
		var c struct {
			Candidate *domain.CharacterMethodCandidateV1 `json:"candidate"`
		}
		var review domain.CharacterMethodReviewV1
		if e = json.Unmarshal(cRaw, &c); e != nil {
			rows.Close()
			return r, out, e
		}
		if e = json.Unmarshal(rRaw, &review); e != nil {
			rows.Close()
			return r, out, e
		}
		if c.Candidate == nil {
			rows.Close()
			return r, out, domain.E("character_method_unverifiable", "实际候选证明缺失")
		}
		candidates = append(candidates, *c.Candidate)
		reviews = append(reviews, review)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return r, out, e
	}
	manifest, e := domain.CompileCharacterMethodPackageV1(plan, name, version, candidates, reviews)
	if e != nil {
		return r, out, e
	}
	pins := []domain.CharacterMethodImagePinV1{plan.Request.Direction.Candidate}
	for _, c := range candidates {
		pins = append(pins, c.Image)
	}
	for _, pin := range pins {
		actual, err := CharacterMethodOriginalImageTx(ctx, tx, p, r.Source.Scope, pin.TakeID)
		if err != nil {
			return r, out, err
		}
		if actual != pin {
			return r, out, domain.E("character_method_source_changed", "包中的原图版本或实际字节已变化")
		}
	}
	var used bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_method_packages WHERE project_id=$1 AND branch_id=$2 AND character_id=$3 AND name=$4 AND version=$5)`, project, a.BranchID, r.Source.Character.ID, name, version).Scan(&used); e != nil {
		return r, out, e
	}
	if used {
		return r, out, domain.E("character_method_package_conflict", "这个角色包名称和版本已经固定，不能覆盖")
	}
	out = CharacterMethodPackagePreviewV1{SchemaVersion: 1, InvocationID: a.InvocationID, Revision: r.Revision, SourceDigest: r.SourceDigest, Plan: plan, Manifest: manifest}
	return r, out, nil
}
func (s *Store) PreviewCharacterMethodPackage(ctx context.Context, p Principal, project string, a domain.CharacterMethodActionV1, name, version string) (CharacterMethodPackagePreviewV1, error) {
	var out CharacterMethodPackagePreviewV1
	if e := a.Validate(); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = characterMethodParentLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = characterMethodActionProject(ctx, tx, p, project, a.BranchID); e != nil {
		return out, e
	}
	_, out, e = characterPackageReady(ctx, tx, p, project, a, name, version)
	return out, e
}
func readCharacterPackageReceipt(ctx context.Context, q querier, id, message string) (CharacterMethodPackageReceiptV1, error) {
	out := CharacterMethodPackageReceiptV1{SchemaVersion: 1, Kind: "character-method-package-receipt", State: "not_found", InvocationID: id, MessageID: message, Code: "CHARACTER_METHOD_RECORD_UNAVAILABLE", Message: "未读到原发布记录；不能据此声称没有发生，请保留原编号核对"}
	var raw []byte
	var canonical, hash, state, command string
	e := q.QueryRow(ctx, `SELECT canonical_request,request_hash,state,command_id::text,receipt FROM character_method_actions WHERE invocation_id=$1 AND message_id=$2 AND kind='package.publish'`, id, message).Scan(&canonical, &hash, &state, &command, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	out = CharacterMethodPackageReceiptV1{}
	if e = json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if out.SchemaVersion != 1 || out.Kind != "character-method-package-receipt" || out.InvocationID != id || out.MessageID != message || out.Request == nil || out.RequestHash != hash || Hash(canonical) != hash || out.CommandID != command || out.State != state {
		return out, domain.E("character_method_unverifiable", "原固定包收据不完整")
	}
	var body struct {
		WorkspaceID, ProjectID, ActorID string
		Request                         domain.CharacterMethodPackageRequestV1
	}
	if json.Unmarshal([]byte(canonical), &body) != nil || !reflect.DeepEqual(body.Request, *out.Request) {
		return out, domain.E("character_method_unverifiable", "原发布请求与收据不一致")
	}
	return out, nil
}
func (s *Store) CharacterMethodPackageReceipt(ctx context.Context, p Principal, project, branch, id, message string) (CharacterMethodPackageReceiptV1, error) {
	var out CharacterMethodPackageReceiptV1
	if e := characterMethodParentScope(ctx, s.Pool, p, project, branch, id, false); e != nil {
		return out, e
	}
	out, e := readCharacterPackageReceipt(ctx, s.Pool, id, message)
	if e != nil {
		return out, e
	}
	if e = characterMethodSourceAccess(ctx, s.Pool, p, project, branch); e != nil {
		return CharacterMethodPackageReceiptV1{}, e
	}
	return out, nil
}

func characterPackageCommand(p Principal, project string, record CharacterMethodRecordV1, in domain.CharacterMethodPackageRequestV1, asset domain.Row) domain.Command {
	commandID := domain.CharacterMethodDerivedID(in.Action.MessageID, "command", "package.publish")
	assetID := domain.CharacterMethodDerivedID(commandID, "asset", "zip")
	takeID := domain.CharacterMethodDerivedID(commandID, "take", "zip")
	cp := domain.DecodeRow(asset)
	cp["id"] = assetID
	cp["metadata"] = domain.Row{"kind": "character-package", "manifestDigest": in.ExpectedManifestDigest, "invocationId": in.Action.InvocationID, "name": in.Name, "version": in.Version}
	body := domain.Row{"asset": cp, "take": domain.Row{"id": takeID, "entity_id": record.Source.Character.ID, "asset_id": assetID, "label": in.Name + " " + in.Version, "provenance": domain.Row{"kind": "character-package", "manifestDigest": in.ExpectedManifestDigest, "invocationId": in.Action.InvocationID, "operationId": domain.CharacterMethodDerivedID(in.Action.MessageID, "operation", "package.publish")}}}
	return domain.Command{SchemaVersion: 1, CommandID: commandID, CorrelationID: in.Action.MessageID, Type: "asset.import", WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: in.Action.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{record.Source.Character.ID}}, ExpectedRevisions: map[string]int64{}, Payload: marshalJSON(body)}
}
func (s *Store) ReserveCharacterMethodPackage(ctx context.Context, p Principal, project string, in domain.CharacterMethodPackageRequestV1, asset domain.Row) (CharacterMethodPackageReceiptV1, error) {
	var out CharacterMethodPackageReceiptV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	a := in.Action
	if e = characterMethodParentLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = characterMethodActionProject(ctx, tx, p, project, a.BranchID); e != nil {
		return out, e
	}
	if e = characterMethodParentScope(ctx, tx, p, project, a.BranchID, a.InvocationID, true); e != nil {
		return out, e
	}
	canonical, hash := characterPackageCanonical(p, project, in)
	var kind string
	e = tx.QueryRow(ctx, `SELECT kind FROM character_method_actions WHERE message_id=$1`, a.MessageID).Scan(&kind)
	if e == nil {
		if kind != "package.publish" {
			return out, domain.E("character_method_action_conflict", "原消息已登记其他动作")
		}
		old, err := readCharacterPackageReceipt(ctx, tx, a.InvocationID, a.MessageID)
		if err != nil {
			return out, err
		}
		if old.RequestHash != hash {
			return out, domain.E("character_method_action_conflict", "原发布身份必须保留完整请求")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	record, preview, e := characterPackageReady(ctx, tx, p, project, a, in.Name, in.Version)
	if e != nil {
		return out, e
	}
	if preview.Manifest.Digest != in.ExpectedManifestDigest {
		return out, domain.E("character_method_package_changed", "原发布清单已经变化")
	}
	verify, _ := ctx.Value(characterMethodArchiveVerifierKey{}).(CharacterMethodArchiveVerifier)
	if verify == nil {
		return out, domain.E("character_method_package_unverified", "实际ZIP字节核验暂不可用")
	}
	if e = verify(ctx, p, asset, preview.Plan, preview.Manifest); e != nil {
		return out, e
	}
	command := characterPackageCommand(p, project, record, in, asset)
	out = CharacterMethodPackageReceiptV1{SchemaVersion: 1, Kind: "character-method-package-receipt", State: "received", InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, RequestHash: hash, CommandID: command.CommandID}
	if _, e = tx.Exec(ctx, `INSERT INTO character_method_actions(message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,command_id,command,receipt) VALUES($1,$2,$3,'package.publish',$4,$5,'received',$6,$7,$8,$9)`, a.MessageID, a.InvocationID, p.UserID, canonical, hash, domain.CharacterMethodDerivedID(a.MessageID, "operation", "package.publish"), command.CommandID, marshalJSON(command), marshalJSON(out)); e != nil {
		return CharacterMethodPackageReceiptV1{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return CharacterMethodPackageReceiptV1{}, e
	}
	return out, nil
}

type characterMethodPackageBridge struct {
	request domain.CharacterMethodPackageRequestV1
	record  CharacterMethodRecordV1
	preview CharacterMethodPackagePreviewV1
	asset   domain.Row
	command domain.Command
}

func (b *characterMethodPackageBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	var id, actor, project, branch, workspace string
	e := tx.QueryRow(ctx, `SELECT a.invocation_id,a.actor_id,p.project_id,p.branch_id,p.workspace_id FROM character_method_actions a JOIN production_plans p ON p.id=a.invocation_id WHERE a.command_id=$1 AND a.kind='package.publish'`, c.CommandID).Scan(&id, &actor, &project, &branch, &workspace)
	if e != nil {
		return e
	}
	if id != b.request.Action.InvocationID || actor != p.UserID || project != c.ProjectID || branch != c.BranchID || workspace != p.WorkspaceID {
		return domain.E("forbidden", "原包命令不属于当前制作范围")
	}
	return characterMethodParentLock(ctx, tx, id)
}
func (b *characterMethodPackageBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	receipt, e := readCharacterPackageReceipt(ctx, tx, b.request.Action.InvocationID, b.request.Action.MessageID)
	if e != nil {
		return e
	}
	_, hash := characterPackageCanonical(p, c.ProjectID, b.request)
	if receipt.State != "received" || receipt.RequestHash != hash || receipt.CommandID != c.CommandID {
		return domain.E("character_method_action_conflict", "原发布消息或内容已变化")
	}
	b.record, b.preview, e = characterPackageReady(ctx, tx, p, c.ProjectID, b.request.Action, b.request.Name, b.request.Version)
	if e != nil {
		return e
	}
	if b.preview.Manifest.Digest != b.request.ExpectedManifestDigest {
		return domain.E("character_method_package_changed", "原清单或人工检查已变化")
	}
	var body struct {
		Asset domain.Row `json:"asset"`
	}
	if e = json.Unmarshal(c.Payload, &body); e != nil {
		return e
	}
	b.asset = body.Asset
	expected := characterPackageCommand(p, c.ProjectID, b.record, b.request, b.asset)
	actual := c
	actual.EditLeases = nil
	if !sameTextRevisionJSON(marshalJSON(expected), marshalJSON(actual)) {
		return domain.E("character_method_action_conflict", "发布命令与原清单不一致")
	}
	verify, _ := ctx.Value(characterMethodArchiveVerifierKey{}).(CharacterMethodArchiveVerifier)
	if verify == nil {
		return domain.E("character_method_package_unverified", "原ZIP实际字节核验不可用")
	}
	if e = verify(ctx, p, b.asset, b.preview.Plan, b.preview.Manifest); e != nil {
		return e
	}
	b.command = c
	return ConsumeCharacterMethodBudgetTx(ctx, tx, &b.record, "package.publish")
}
func (b *characterMethodPackageBridge) prepare(x *commandTx) {}
func (b *characterMethodPackageBridge) verifyChanges(x *commandTx) error {
	assetID := domain.String(b.asset, "id")
	takeID := domain.CharacterMethodDerivedID(b.command.CommandID, "take", "zip")
	for _, change := range x.changes {
		if change.Before != nil {
			return domain.E("character_method_action_conflict", "固定包不得覆盖已有资产")
		}
		if change.ResourceType == "asset" && change.ResourceID == assetID {
			continue
		}
		if change.ResourceType == "assetMetadata" && domain.String(change.After, "asset_id") == assetID && domain.String(change.After, "display_name") == domain.String(b.asset, "name") {
			continue
		}
		if change.ResourceType == "take" && change.ResourceID == takeID && domain.String(change.After, "entity_id") == b.record.Source.Character.ID {
			continue
		}
		return domain.E("character_method_action_conflict", "包发布改变了原范围外数据")
	}
	return nil
}
func (b *characterMethodPackageBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	a := b.request.Action
	id := domain.CharacterMethodDerivedID(a.MessageID, "package", "fixed")
	asset := domain.String(b.asset, "id")
	take := domain.CharacterMethodDerivedID(c.CommandID, "take", "zip")
	sum := domain.String(b.asset, "sha256")
	size := int64(domain.Number(b.asset, "size"))
	if _, e := tx.Exec(ctx, `INSERT INTO character_method_packages(id,invocation_id,action_id,workspace_id,project_id,branch_id,character_id,name,version,manifest,manifest_digest,asset_id,sha256,size,published_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`, id, a.InvocationID, a.MessageID, p.WorkspaceID, c.ProjectID, a.BranchID, b.record.Source.Character.ID, b.request.Name, b.request.Version, marshalJSON(b.preview.Manifest), b.preview.Manifest.Digest, asset, sum, size, p.UserID); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `UPDATE character_method_invocations SET stage='complete',state='succeeded',reason='',updated_at=now() WHERE invocation_id=$1`, a.InvocationID); e != nil {
		return e
	}
	_, hash := characterPackageCanonical(p, c.ProjectID, b.request)
	receipt := CharacterMethodPackageReceiptV1{SchemaVersion: 1, Kind: "character-method-package-receipt", State: "applied", InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &b.request, RequestHash: hash, CommandID: c.CommandID, PackageID: id, AssetID: asset, TakeID: take, SHA256: sum, Size: size, ManifestDigest: b.preview.Manifest.Digest, Revision: b.record.Revision, Result: &result}
	_, e := tx.Exec(ctx, `UPDATE character_method_actions SET state='applied',receipt=$2,applied_at=now() WHERE message_id=$1 AND state='received'`, a.MessageID, marshalJSON(receipt))
	return e
}
func (s *Store) ExecuteCharacterMethodPackage(ctx context.Context, p Principal, project string, in domain.CharacterMethodPackageRequestV1, asset domain.Row, leases []domain.EditLeaseProof) (CharacterMethodPackageReceiptV1, error) {
	receipt, e := s.ReserveCharacterMethodPackage(ctx, p, project, in, asset)
	if e != nil || receipt.State != "received" {
		return receipt, e
	}
	var raw []byte
	if e = s.Pool.QueryRow(ctx, `SELECT command FROM character_method_actions WHERE message_id=$1 AND command_id=$2`, in.Action.MessageID, receipt.CommandID).Scan(&raw); e != nil {
		return receipt, e
	}
	var command domain.Command
	if e = json.Unmarshal(raw, &command); e != nil {
		return receipt, e
	}
	command.EditLeases = leases
	_, e = s.execute(ctx, p, command, &characterMethodPackageBridge{request: in})
	if e != nil {
		var de *domain.Error
		if errors.As(e, &de) && strings.HasPrefix(de.Code, "character_method_") && de.Code != "character_method_package_unverified" && de.Code != "character_method_unverifiable" {
			settled, err := s.rejectCharacterPackage(ctx, p, project, in, e)
			if err != nil {
				return receipt, err
			}
			if settled.State == "rejected" {
				return settled, nil
			}
		}
		return receipt, e
	}
	return s.CharacterMethodPackageReceipt(ctx, p, project, in.Action.BranchID, in.Action.InvocationID, in.Action.MessageID)
}
func (s *Store) rejectCharacterPackage(ctx context.Context, p Principal, project string, in domain.CharacterMethodPackageRequestV1, cause error) (CharacterMethodPackageReceiptV1, error) {
	var out CharacterMethodPackageReceiptV1
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	a := in.Action
	if e = characterMethodParentLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = characterMethodActionProject(ctx, tx, p, project, a.BranchID); e != nil {
		return out, e
	}
	out, e = readCharacterPackageReceipt(ctx, tx, a.InvocationID, a.MessageID)
	if e != nil {
		return out, e
	}
	_, hash := characterPackageCanonical(p, project, in)
	if out.State != "received" || out.RequestHash != hash {
		return out, nil
	}
	var committed bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, out.CommandID).Scan(&committed); e != nil {
		return out, e
	}
	if committed {
		return out, domain.E("character_method_unverifiable", "原命令已有记录，保留原发布身份核对")
	}
	var de *domain.Error
	if !errors.As(cause, &de) {
		return out, cause
	}
	out.State = "rejected"
	out.Code = de.Code
	out.Message = de.Message
	if _, e = tx.Exec(ctx, `UPDATE character_method_actions SET state='rejected',receipt=$2,applied_at=now() WHERE message_id=$1`, a.MessageID, marshalJSON(out)); e != nil {
		return CharacterMethodPackageReceiptV1{}, e
	}
	return out, tx.Commit(ctx)
}
