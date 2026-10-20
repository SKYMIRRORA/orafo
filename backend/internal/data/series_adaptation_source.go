package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type SeriesAssetVerifierV1 func(context.Context, Principal, domain.SeriesAssetPinV1) (domain.SeriesAssetProofV1, error)
type SeriesFontVerifierV1 func(context.Context, string) (domain.SeriesFontProofV1, error)
type seriesSourceVerifierKey struct{}
type seriesSourceVerifiers struct {
	asset SeriesAssetVerifierV1
	font  SeriesFontVerifierV1
}

func WithSeriesSourceVerifiersV1(ctx context.Context, asset SeriesAssetVerifierV1, font SeriesFontVerifierV1) context.Context {
	return context.WithValue(ctx, seriesSourceVerifierKey{}, seriesSourceVerifiers{asset, font})
}
func seriesSourceUnavailable(e error, message string) error {
	var de *domain.Error
	if errors.Is(e, pgx.ErrNoRows) || errors.As(e, &de) && (de.Code == "not_found" || de.Code == "scope_mismatch") {
		return domain.E("series_source_unavailable", message)
	}
	return e
}
func seriesChanged(message string) error { return domain.E("series_source_changed", message) }
func seriesReadAsset(ctx context.Context, tx pgx.Tx, p Principal, project, id string) (domain.SeriesAssetPinV1, error) {
	var v domain.SeriesAssetPinV1
	e := tx.QueryRow(ctx, `SELECT id::text,project_id::text,sha256,size,mime_type,name FROM assets WHERE id=$1 AND project_id=$2 AND workspace_id=$3`, id, project, p.WorkspaceID).Scan(&v.AssetID, &v.ProjectID, &v.SHA256, &v.Size, &v.MIMEType, &v.Name)
	return v, seriesSourceUnavailable(e, "固定原件当前不可读取")
}
func seriesFreezeAssets(ctx context.Context, tx pgx.Tx, p Principal, project string, ids map[string]bool) ([]domain.SeriesFrozenAssetV1, error) {
	verify, _ := ctx.Value(seriesSourceVerifierKey{}).(seriesSourceVerifiers)
	out := []domain.SeriesFrozenAssetV1{}
	if len(ids) > 128 {
		return out, domain.E("series_source_unavailable", "本次原作品依赖超过完整核验范围")
	}
	if len(ids) > 0 && verify.asset == nil {
		return out, domain.E("series_source_unavailable", "实际原件校验服务不可用")
	}
	ordered := []string{}
	for id := range ids {
		ordered = append(ordered, id)
	}
	sort.Strings(ordered)
	for _, id := range ordered {
		pin, e := seriesReadAsset(ctx, tx, p, project, id)
		if e != nil {
			return out, e
		}
		proof, e := verify.asset(ctx, p, pin)
		if e != nil {
			return out, e
		}
		a := domain.SeriesFrozenAssetV1{Pin: pin, Proof: proof}
		if e = a.Validate(project); e != nil {
			return out, e
		}
		out = append(out, a)
	}
	return out, nil
}
func seriesFreezeFonts(ctx context.Context, wants map[string]string) ([]domain.SeriesFontProofV1, error) {
	verify, _ := ctx.Value(seriesSourceVerifierKey{}).(seriesSourceVerifiers)
	out := []domain.SeriesFontProofV1{}
	ids := []string{}
	if len(wants) > 16 || len(wants) > 0 && verify.font == nil {
		return out, domain.E("series_source_unavailable", "原字体的实际字节校验不可用")
	}
	for id := range wants {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p, e := verify.font(ctx, id)
		if e != nil {
			return out, e
		}
		if p.FontID != id || !domain.ValidSHA256(p.SHA256) || (wants[id] != "" && wants[id] != p.SHA256) {
			return out, domain.E("series_source_unavailable", "原字体文件与固定版本不一致")
		}
		out = append(out, p)
	}
	return out, nil
}

// Initial preview resolves current selection once. All later execution uses
// the persisted snapshot and VerifyFrozenSeriesMasterTx, never a new head.
func ResolveSeriesMasterTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, selection domain.SeriesMasterSelectionV1) (domain.SeriesFrozenMasterV1, error) {
	out := domain.SeriesFrozenMasterV1{SchemaVersion: 1, Kind: "series-adaptation-master", Scope: domain.SeriesScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}, Selection: selection, Assets: []domain.SeriesFrozenAssetV1{}, Fonts: []domain.SeriesFontProofV1{}}
	if e := selection.Validate(); e != nil {
		return out, e
	}
	if e := storySourceAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	assetIDs := map[string]bool{}
	fonts := map[string]string{}
	switch selection.Kind {
	case "media":
		m := selection.Media
		var er, tr int64
		var asset, sha string
		e := tx.QueryRow(ctx, `SELECT e.revision,t.revision,a.id::text,a.sha256 FROM creative_entities e JOIN takes t ON t.entity_id=e.id JOIN assets a ON a.id=t.asset_id WHERE e.id=$1 AND t.id=$2 AND e.project_id=$3 AND t.project_id=$3 AND a.project_id=$3 AND e.branch_id=$4 AND t.branch_id=$4 AND e.workspace_id=$5 AND t.workspace_id=$5 AND a.workspace_id=$5`, m.EntityID, m.TakeID, project, branch, p.WorkspaceID).Scan(&er, &tr, &asset, &sha)
		if e != nil {
			return out, seriesSourceUnavailable(e, "所选原媒体当前不可读取")
		}
		if er != m.EntityRevision || tr != m.TakeRevision || asset != m.AssetID || sha != m.SHA256 {
			return out, seriesChanged("所选原媒体版本已经变化，请重新读取要固定的原件")
		}
		assetIDs[asset] = true
		out.MediaTranscript, e = resolveSeriesMediaTextTx(ctx, tx, p, project, branch, *m)
		if e != nil {
			return out, e
		}
	case "program":
		row, snap, e := deliveryRender(ctx, tx, project, branch, selection.Program.RenderID)
		if e != nil {
			return out, e
		}
		version, digest, scope, output, e := storyFixedRender(row, snap)
		if e != nil {
			return out, domain.E("series_source_unavailable", "原成片的实际报告、计划或编辑源不完整")
		}
		if scope.WorkspaceID != p.WorkspaceID || digest != selection.Program.PlanDigest {
			return out, seriesChanged("所选原成片计划不同")
		}
		editable, _, e := DeliverySourceProject(snap)
		if e != nil {
			return out, e
		}
		assetID := domain.String(row, "asset_id")
		asset, e := seriesReadAsset(ctx, tx, p, project, assetID)
		if e != nil {
			return out, e
		}
		report := domain.DecodeRow(domain.DecodeRow(row["report"])["output"])
		if domain.String(report, "sha256") != asset.SHA256 || int64(domain.Number(report, "size")) != asset.Size || asset.MIMEType != "video/mp4" {
			return out, domain.E("series_source_unavailable", "原成片输出字节与实际报告不同")
		}
		assetIDs[assetID] = true
		for _, a := range editable.Assets {
			assetIDs[domain.String(a, "id")] = true
		}
		var options struct {
			RenderPlan struct {
				Fonts []domain.RenderFont `json:"fonts"`
			} `json:"renderPlan"`
		}
		if e = json.Unmarshal(marshalJSON(row["options"]), &options); e != nil {
			return out, e
		}
		for _, f := range options.RenderPlan.Fonts {
			if _, dup := fonts[f.ID]; dup {
				return out, domain.E("series_source_unavailable", "原成片字体清单重复")
			}
			fonts[f.ID] = f.SHA256
		}
		out.Program = &domain.SeriesProgramSnapshotV1{RenderID: selection.Program.RenderID, SchemaVersion: version, PlanDigest: digest, SnapshotDigest: scope.SnapshotDigest, AssetID: assetID, Output: output, Editable: editable}
	case "design":
		s := selection.Design
		row, e := filmRow(ctx, tx, "creative_entities", s.EntityID, project, branch)
		if e != nil {
			return out, seriesSourceUnavailable(e, "原设计当前不可读取")
		}
		if domain.String(row, "workspace_id") != p.WorkspaceID || domain.String(row, "type") != "design" || int64(domain.Number(row, "revision")) != s.Revision {
			return out, seriesChanged("所选原设计版本已经变化")
		}
		props, e := seriesDesignProperties(row["properties"])
		if e != nil {
			return out, e
		}
		digest, e := domain.SeriesDesignDocumentDigestV1(props)
		if e != nil {
			return out, e
		}
		if digest != s.DocumentSHA256 {
			return out, seriesChanged("原图层与所选版本不同")
		}
		out.Design = &domain.SeriesDesignSnapshotV1{EntityID: s.EntityID, Revision: s.Revision, Title: domain.String(row, "title"), Properties: props, DocumentSHA256: digest}
		for _, l := range props.Elements {
			if l.Type == "image" {
				assetIDs[l.AssetID] = true
			}
			if l.Type == "text" {
				fonts[l.FontFamily] = ""
			}
		}
	}
	var e error
	out.Assets, e = seriesFreezeAssets(ctx, tx, p, project, assetIDs)
	if e != nil {
		return out, e
	}
	out.Fonts, e = seriesFreezeFonts(ctx, fonts)
	if e != nil {
		return out, e
	}
	_, e = domain.SeriesMasterDigestV1(out)
	return out, e
}

// The only normalized field is an existing deterministic asset URL cache;
// arbitrary URLs and unsupported properties cannot be silently dropped.
func seriesDesignProperties(v any) (domain.SeriesDesignDocumentV1, error) {
	var out domain.SeriesDesignDocumentV1
	var props domain.Row
	if e := json.Unmarshal(marshalJSON(v), &props); e != nil {
		return out, e
	}
	// Normalize only the deterministic cache in the cloned JSON graph.
	if layers, ok := props["elements"].([]any); ok {
		for _, v := range layers {
			layer, ok := v.(map[string]any)
			if !ok {
				continue
			}
			if url, yes := layer["url"]; yes {
				if layer["type"] != "image" || url != "/api/v1/assets/"+domain.String(domain.Row(layer), "assetId")+"/file" {
					return out, domain.E("series_source_unavailable", "原图层含未固定的外部图片")
				}
				delete(layer, "url")
			}
		}
	}
	e := json.Unmarshal(marshalJSON(props), &out)
	return out, e
}

// Current membership is always checked. New titles, selected Takes or entity
// revisions do not erase a fixed readable original; missing/rebound/hash-changed
// original resources do. This function grants no new operation permission.
func VerifyFrozenSeriesMasterTx(ctx context.Context, tx pgx.Tx, p Principal, v domain.SeriesFrozenMasterV1) error {
	if _, e := domain.SeriesMasterDigestV1(v); e != nil {
		return e
	}
	scope := v.Scope
	if p.WorkspaceID != scope.WorkspaceID {
		return domain.E("not_found", "固定主作品不属于当前工作区")
	}
	if e := storySourceAccess(ctx, tx, p, scope.ProjectID, scope.BranchID, false); e != nil {
		return e
	}
	verify, _ := ctx.Value(seriesSourceVerifierKey{}).(seriesSourceVerifiers)
	for _, a := range v.Assets {
		current, e := seriesReadAsset(ctx, tx, p, scope.ProjectID, a.Pin.AssetID)
		if e != nil {
			return e
		}
		if current.SHA256 != a.Pin.SHA256 || current.Size != a.Pin.Size {
			return domain.E("series_source_unavailable", "固定原件字节已经不可核验")
		}
		if verify.asset == nil {
			return domain.E("series_source_unavailable", "实际原件校验服务不可用")
		}
		proof, e := verify.asset(ctx, p, a.Pin)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(proof, a.Proof) {
			return domain.E("series_source_unavailable", "原件实际媒体证明不同")
		}
	}
	fonts := map[string]string{}
	for _, f := range v.Fonts {
		fonts[f.FontID] = f.SHA256
	}
	if _, e := seriesFreezeFonts(ctx, fonts); e != nil {
		return e
	}
	switch v.Selection.Kind {
	case "media":
		m := v.Selection.Media
		var found bool
		e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM takes t JOIN creative_entities e ON e.id=t.entity_id WHERE t.id=$1 AND e.id=$2 AND t.asset_id=$3 AND e.project_id=$4 AND t.project_id=$4 AND e.branch_id=$5 AND t.branch_id=$5 AND e.workspace_id=$6 AND t.workspace_id=$6)`, m.TakeID, m.EntityID, m.AssetID, scope.ProjectID, scope.BranchID, scope.WorkspaceID).Scan(&found)
		if e != nil {
			return e
		}
		if !found {
			return domain.E("series_source_unavailable", "固定原Take与资产绑定不可读取")
		}
		if e = verifyFrozenSeriesMediaTextTx(ctx, tx, p, scope, *m, v.MediaTranscript); e != nil {
			return e
		}
	case "design":
		row, e := filmRow(ctx, tx, "creative_entities", v.Design.EntityID, scope.ProjectID, scope.BranchID)
		if e != nil {
			return seriesSourceUnavailable(e, "固定设计的原对象不可读取")
		}
		if domain.String(row, "workspace_id") != scope.WorkspaceID || domain.String(row, "type") != "design" {
			return domain.E("series_source_unavailable", "固定设计的原对象范围不同")
		}
	case "program":
		row, snap, e := deliveryRender(ctx, tx, scope.ProjectID, scope.BranchID, v.Program.RenderID)
		if e != nil {
			return e
		}
		version, digest, rs, output, e := storyFixedRender(row, snap)
		if e != nil {
			return domain.E("series_source_unavailable", "原成片证明无法读取")
		}
		editable, _, e := DeliverySourceProject(snap)
		if e != nil {
			return e
		}
		if version != v.Program.SchemaVersion || digest != v.Program.PlanDigest || rs.SnapshotDigest != v.Program.SnapshotDigest || domain.String(row, "asset_id") != v.Program.AssetID || !reflect.DeepEqual(output, v.Program.Output) || string(marshalJSON(editable)) != string(marshalJSON(v.Program.Editable)) {
			return domain.E("series_source_unavailable", "原成片或原编辑源证明已经不同")
		}
		var actual domain.SeriesAssetPinV1
		for _, a := range v.Assets {
			if a.Pin.AssetID == v.Program.AssetID {
				actual = a.Pin
			}
		}
		report := domain.DecodeRow(domain.DecodeRow(row["report"])["output"])
		if domain.String(report, "sha256") != actual.SHA256 || int64(domain.Number(report, "size")) != actual.Size {
			return domain.E("series_source_unavailable", "原成片报告与实际字节不同")
		}
	}
	return nil
}

// Store preview performs no writes, reservations, provider calls or dispatch.
func (s *Store) SeriesMasterPreview(ctx context.Context, p Principal, project, branch string, v domain.SeriesMasterSelectionV1) (domain.SeriesFrozenMasterV1, error) {
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return domain.SeriesFrozenMasterV1{}, e
	}
	defer tx.Rollback(ctx)
	return ResolveSeriesMasterTx(ctx, tx, p, project, branch, v)
}
