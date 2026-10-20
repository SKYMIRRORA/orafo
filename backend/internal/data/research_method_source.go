package data

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type ResearchMethodTextLoader func(context.Context, Principal, domain.ResearchMethodAssetSourceV1) ([]byte, error)
type researchMethodTextLoaderKey struct{}

func WithResearchMethodTextLoader(ctx context.Context, loader ResearchMethodTextLoader) context.Context {
	return context.WithValue(ctx, researchMethodTextLoaderKey{}, loader)
}

func researchMethodSourceAccess(ctx context.Context, q querier, p Principal, project, branch string) error {
	for _, id := range []string{p.UserID, p.WorkspaceID, project, branch} {
		if !domain.ValidProjectRecipeID(id) {
			return domain.E("research_source_invalid", "资料读取范围无效")
		}
	}
	if p.TokenScope != "" && p.TokenScope != "read" && p.TokenScope != "write" {
		return domain.E("forbidden", "凭据范围无效")
	}
	if _, e := collaborationAccess(ctx, q, p, project, false, false); e != nil {
		return e
	}
	_, e := branchRow(ctx, q, project, branch)
	return e
}
func researchSourceLookupError(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("research_source_unavailable", "原资料已不可读取；不会改用其他版本")
	}
	return e
}

// This resolver reads a particular saved revision, not today's head. The live
// document/entity must still exist in the same branch and current access is
// rechecked. A historical snapshot is never an authority to bypass revocation.
func researchScriptOriginal(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, ref domain.ResearchMethodScriptSourceV1) ([]byte, domain.ResearchMethodSourceProofV1, error) {
	proof := domain.ResearchMethodSourceProofV1{Kind: "saved-script-revision"}
	var raw []byte
	var entity string
	e := tx.QueryRow(ctx, `SELECT r.id::text,r.command_id::text,r.snapshot,d.entity_id::text FROM script_revisions r JOIN script_documents d ON d.id=r.script_id AND d.workspace_id=r.workspace_id AND d.project_id=r.project_id AND d.branch_id=r.branch_id JOIN creative_entities e ON e.id=d.entity_id AND e.workspace_id=d.workspace_id AND e.project_id=d.project_id AND e.branch_id=d.branch_id AND e.type='script' WHERE r.workspace_id=$1 AND r.project_id=$2 AND r.branch_id=$3 AND r.script_id=$4 AND r.revision=$5`, p.WorkspaceID, project, branch, ref.ScriptID, ref.Revision).Scan(&proof.ScriptRevisionID, &proof.ScriptCommandID, &raw, &entity)
	if e != nil {
		return nil, proof, researchSourceLookupError(e)
	}
	var row domain.Row
	if json.Unmarshal(raw, &row) != nil || domain.String(row, "id") != ref.ScriptID || domain.String(row, "workspace_id") != p.WorkspaceID || domain.String(row, "project_id") != project || domain.String(row, "branch_id") != branch || domain.String(row, "entity_id") != entity || int64(domain.Number(row, "revision")) != ref.Revision || !domain.ValidProjectRecipeID(proof.ScriptRevisionID) || !domain.ValidProjectRecipeID(proof.ScriptCommandID) {
		return nil, proof, domain.E("research_source_unavailable", "保存稿历史身份或范围不一致")
	}
	doc, e := decodeScript(row)
	if e != nil {
		return nil, proof, e
	}
	if e = domain.ValidateScript(doc); e != nil {
		return nil, proof, e
	}
	text := domain.ScriptText(doc)
	if ref.BlockID != "" {
		found := false
		for _, b := range doc.Blocks {
			if b.ID == ref.BlockID {
				text = b.Text
				found = true
				break
			}
		}
		if !found {
			return nil, proof, domain.E("research_source_unavailable", "原修订中不存在所选段落")
		}
	}
	proof.SnapshotSHA256 = Hash(string(marshalJSON(filmSemanticRow(row))))
	if domain.ScriptHash(text) != ref.SHA256 {
		return nil, proof, domain.E("research_source_changed", "原保存稿字节与选择时的校验值不同")
	}
	return []byte(text), proof, nil
}
func researchOriginalTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, ref domain.ResearchMethodSourceRefV1) ([]byte, domain.ResearchMethodSourceProofV1, error) {
	proof := domain.ResearchMethodSourceProofV1{SourceID: ref.SourceID, Kind: ref.Kind}
	if e := ref.Validate(); e != nil {
		return nil, proof, e
	}
	switch ref.Kind {
	case "provided-text":
		return []byte(ref.Provided.Text), proof, nil
	case "script-revision":
		body, pr, e := researchScriptOriginal(ctx, tx, p, project, branch, *ref.Script)
		pr.SourceID = ref.SourceID
		return body, pr, e
	case "text-asset":
		var name, sum, contentType string
		var size int64
		e := tx.QueryRow(ctx, `SELECT name,sha256,size,mime_type FROM assets WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, ref.Asset.AssetID, p.WorkspaceID, project).Scan(&name, &sum, &size, &contentType)
		if e != nil {
			return nil, proof, researchSourceLookupError(e)
		}
		if name != ref.Asset.Name || sum != ref.Asset.SHA256 || size != ref.Asset.Size {
			return nil, proof, domain.E("research_source_changed", "原文本文件身份或字节校验已变化")
		}
		mediaType, _, mimeError := mime.ParseMediaType(contentType)
		if mimeError != nil || (mediaType != "text/plain" && mediaType != "text/markdown" && mediaType != "text/x-markdown" && mediaType != "application/octet-stream") {
			return nil, proof, domain.E("research_source_unsupported", "此原件不是支持的文本类型")
		}
		use, e := LoadAssetUseRecords(ctx, tx, p, project, []domain.AssetUseIdentity{{AssetID: ref.Asset.AssetID, SHA256: sum, Size: size}}, false)
		if e != nil {
			return nil, proof, e
		}
		now, e := AssetUseDatabaseTime(ctx, tx)
		if e != nil {
			return nil, proof, e
		}
		evaluation := domain.EvaluateAssetUse(use[0], domain.AssetUseContext{Purpose: "unspecified", Commercial: "unspecified"}, false, now)
		proof.AssetUseRecord = &use[0]
		proof.UseEvaluation = &evaluation
		loader, _ := ctx.Value(researchMethodTextLoaderKey{}).(ResearchMethodTextLoader)
		if loader == nil {
			return nil, proof, domain.E("research_source_unverified", "原文本字节读取服务尚不可用")
		}
		body, e := loader(ctx, p, *ref.Asset)
		if e != nil {
			return nil, proof, e
		}
		if int64(len(body)) != size || domain.ScriptHash(string(body)) != sum {
			return nil, proof, domain.E("research_source_changed", "实际原文件字节与固定记录不同")
		}
		return body, proof, nil
	}
	return nil, proof, domain.E("research_source_invalid", "来源类型无效")
}

func ResolveResearchMethodSourcesTx(ctx context.Context, tx pgx.Tx, p Principal, project string, r domain.ResearchMethodSourcePreviewRequestV1) (domain.ResearchMethodSourcePreviewV1, error) {
	out := domain.ResearchMethodSourcePreviewV1{SchemaVersion: 1, Scope: domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: r.BranchID, ActorID: p.UserID}, Sources: []domain.ResearchMethodSourceSnapshotV1{}, Proofs: []domain.ResearchMethodSourceProofV1{}, NoSources: r.NoSources}
	if r.SchemaVersion != 1 || r.Sources == nil || len(r.Sources) > domain.ResearchMethodMaxSourcesV1 || r.NoSources != (len(r.Sources) == 0) {
		return out, domain.E("research_source_invalid", "请明确资料集合或无资料声明")
	}
	if e := researchMethodSourceAccess(ctx, tx, p, project, r.BranchID); e != nil {
		return out, e
	}
	for _, ref := range r.Sources {
		body, proof, e := researchOriginalTx(ctx, tx, p, project, r.BranchID, ref)
		if e != nil {
			return out, e
		}
		snapshot, e := domain.CompileResearchMethodSourceV1(ref, body)
		if e != nil {
			return out, e
		}
		out.Sources = append(out.Sources, snapshot)
		out.Proofs = append(out.Proofs, proof)
	}
	if e := domain.ValidateResearchMethodSourcesV1(out.Sources, r.NoSources); e != nil {
		return out, e
	}
	raw, _ := json.Marshal(out)
	out.Digest = Hash(string(raw))
	return out, nil
}
func (s *Store) PreviewResearchMethodSources(ctx context.Context, p Principal, project string, r domain.ResearchMethodSourcePreviewRequestV1) (domain.ResearchMethodSourcePreviewV1, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var out domain.ResearchMethodSourcePreviewV1
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	out, e = ResolveResearchMethodSourcesTx(ctx, tx, p, project, r)
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = researchMethodSourceAccess(ctx, s.Pool, p, project, r.BranchID); e != nil {
		return domain.ResearchMethodSourcePreviewV1{}, e
	}
	return out, nil
}
func (s *Store) ResearchMethodOriginalPage(ctx context.Context, p Principal, project, branch string, ref domain.ResearchMethodSourceRefV1, start, limit int) (domain.ResearchMethodOriginalPageV1, error) {
	var out domain.ResearchMethodOriginalPageV1
	if start < 0 || limit < 1 || limit > 4096 {
		return out, domain.E("research_source_range_invalid", "原文分页需明确0起始位置与1–4096字符页长")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = researchMethodSourceAccess(ctx, tx, p, project, branch); e != nil {
		return out, e
	}
	body, _, e := researchOriginalTx(ctx, tx, p, project, branch, ref)
	if e != nil {
		return out, e
	}
	originalSHA := domain.ScriptHash(string(body))
	removed := ref.Kind == "text-asset" && bytes.HasPrefix(body, []byte{0xef, 0xbb, 0xbf})
	if removed {
		body = body[3:]
	}
	if len(body) > domain.ScriptFileMaxBytes || !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0 {
		return out, domain.E("research_source_unsupported", "原文件不能完整按UTF-8文本读取")
	}
	runes := []rune(string(body))
	if start > len(runes) {
		return out, domain.E("research_source_range_invalid", "原文分页位置超出完整文本")
	}
	end := start + limit
	if end > len(runes) {
		end = len(runes)
	}
	out = domain.ResearchMethodOriginalPageV1{SchemaVersion: 1, SourceID: ref.SourceID, OriginalSHA256: originalSHA, TextSHA256: domain.ScriptHash(string(body)), BOMRemoved: removed, OffsetUnit: "unicode_scalar", Start: start, End: end, TotalCharacters: len(runes), Text: string(runes[start:end])}
	if end < len(runes) {
		out.NextStart = &end
	}
	if e = tx.Commit(ctx); e != nil {
		return domain.ResearchMethodOriginalPageV1{}, e
	}
	if e = researchMethodSourceAccess(ctx, s.Pool, p, project, branch); e != nil {
		return domain.ResearchMethodOriginalPageV1{}, e
	}
	return out, nil
}
