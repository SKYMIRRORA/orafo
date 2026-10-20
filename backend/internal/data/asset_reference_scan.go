package data

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type assetReferenceSource struct{ kind, table, column, sql string }

var assetReferenceSources = []assetReferenceSource{
	{"project_ownership", "assets", "", `SELECT id,workspace_id,''::text branch_id,jsonb_build_object('id',id,'sha256',sha256,'size',size) payload FROM assets WHERE project_id=$1`},
	{"branch_snapshot_inventory", "branches", "base_snapshot", `SELECT b.id,b.workspace_id,b.id::text branch_id,jsonb_build_object('baseBranchId',b.base_branch_id,'baseRevision',b.base_head_revision,'baseInScope',EXISTS(SELECT 1 FROM branches parent WHERE parent.id=b.base_branch_id AND parent.project_id=b.project_id AND parent.workspace_id=b.workspace_id),'snapshot',b.base_snapshot) payload FROM branches b WHERE b.project_id=$1`},
	{"current_take_assets", "takes", "", `SELECT id,workspace_id,branch_id::text,jsonb_build_object('assetId',asset_id) payload FROM takes WHERE project_id=$1`},
	{"current_clip_takes", "clips", "", `SELECT id,workspace_id,branch_id::text,jsonb_build_object('takeId',take_id,'kind',kind,'graphic',graphic) payload FROM clips WHERE project_id=$1`},
	{"replacement_takes", "clip_replacement_plans", "", `SELECT id,workspace_id,branch_id::text,jsonb_build_object('oldTakeId',old_take_id,'newTakeId',new_take_id) payload FROM clip_replacement_plans WHERE project_id=$1`},
	{"export_output_assets", "media_exports", "", `SELECT id,workspace_id,''::text branch_id,jsonb_build_object('assetId',asset_id) payload FROM media_exports WHERE project_id=$1`},
	{"checkpoint_snapshot_inventory", "checkpoints", "snapshot", `SELECT id,workspace_id,branch_id::text,snapshot payload FROM checkpoints WHERE project_id=$1`},
	{"review_snapshot_inventory", "review_rounds", "snapshot", `SELECT id,workspace_id,branch_id::text,snapshot payload FROM review_rounds WHERE project_id=$1`},
	{"export_snapshot_inventory", "media_exports", "snapshot", `SELECT id,workspace_id,''::text branch_id,snapshot payload FROM media_exports WHERE project_id=$1`},
	{"command_change_asset_take_clip_rows", "commands", "changes", `SELECT id,workspace_id,branch_id::text,changes payload FROM commands WHERE project_id=$1`},
}
var assetReferenceUnscanned = []string{
	"schema_fingerprint", "snapshot_other_resource_fields", "command_payload_result_and_other_resources",
	"entity_revisions_and_domain_events", "entity_properties_and_reference_bindings", "fixed_delivery_manifests_and_source_packages",
	"accepted_render_options_and_reports", "brief_revisions_and_requirement_changes", "transcripts_captions_paper_edits",
	"script_speech_and_revisions", "brand_pins_details_and_lineage", "collections_organization_and_use_records",
	"runtime_attempts_inputs_results_receipts", "production_generations_handoffs", "prompt_method_experiment_snapshots",
	"uploads_imports_staging_and_unregistered_outputs", "project_import_mapping_and_derivatives", "lifecycle_events",
	"operational_io_holds", "shares_backups_external_copies", "physical_storage_ownership_closure",
}

type assetReferencePending struct {
	take     string
	evidence domain.AssetReferenceEvidence
	part     int
}
type assetReferenceScan struct {
	ctx                        context.Context
	tx                         pgx.Tx
	p                          Principal
	project                    string
	out                        *domain.AssetReferenceScanResult
	assets                     map[string]int
	branches                   map[string]bool
	takes                      map[string]map[string]bool
	pending                    []assetReferencePending
	records, facts, references int
	bytes                      int64
}

func (s *assetReferenceScan) issue(part int, code, record, path string) {
	p := &s.out.Coverage[part]
	p.Status = "incomplete"
	found := false
	for _, v := range p.Reasons {
		if v == code {
			found = true
			break
		}
	}
	if !found {
		p.Reasons = append(p.Reasons, code)
	}
	if len(s.out.Issues) < 256 {
		s.out.Issues = append(s.out.Issues, domain.AssetReferenceIssue{Code: code, Table: assetReferenceSources[part].table, RecordID: record, Path: path})
	}
}
func (s *assetReferenceScan) evidence(part int, asset string, e domain.AssetReferenceEvidence) {
	i, ok := s.assets[asset]
	if !ok {
		s.issue(part, "asset_outside_scanned_inventory", e.RecordID, e.Path)
		return
	}
	if s.references >= s.out.Limits.References {
		s.issue(part, "reference_limit", e.RecordID, e.Path)
		return
	}
	s.out.Assets[i].Evidence = append(s.out.Assets[i].Evidence, e)
	s.references++
}
func (s *assetReferenceScan) fact(part int, f domain.AssetReferenceFact, e domain.AssetReferenceEvidence) {
	if s.facts >= s.out.Limits.References {
		s.issue(part, "reference_limit", e.RecordID, e.Path)
		return
	}
	s.facts++
	e.Path += f.Path
	if f.Kind == "clip" {
		e.ViaTakeID = f.TakeID
		if f.TakeScope != "" {
			e.Resolution = "branch_state_logical_take"
		}
		s.pending = append(s.pending, assetReferencePending{f.TakeScope + "/" + f.TakeID, e, part})
		return
	}
	if f.Kind == "take" {
		key := f.TakeScope + "/" + f.TakeID
		if s.takes[key] == nil {
			s.takes[key] = map[string]bool{}
		}
		s.takes[key][f.AssetID] = true
		e.ViaTakeID = f.TakeID
		if f.TakeScope != "" {
			e.Resolution = "branch_state_logical_take"
		}
	}
	if i, ok := s.assets[f.AssetID]; ok {
		a := s.out.Assets[i]
		if f.SHA256 != "" && f.SHA256 != a.SHA256 || f.Size != nil && *f.Size != a.Size {
			s.issue(part, "content_identity_mismatch", e.RecordID, e.Path)
		}
	}
	s.evidence(part, f.AssetID, e)
}
func assetReferenceCanonical(s string) (string, bool) {
	v, e := uuid.Parse(s)
	return v.String(), e == nil
}
func (s *assetReferenceScan) consume(part int, id, branch string, raw []byte) {
	spec := assetReferenceSources[part]
	e := domain.AssetReferenceEvidence{Kind: spec.kind, Table: spec.table, RecordID: id, BranchID: branch}
	if spec.kind == "branch_snapshot_inventory" {
		s.branches[id] = true
		var base struct {
			Branch   *string         `json:"baseBranchId"`
			Revision *int64          `json:"baseRevision"`
			InScope  bool            `json:"baseInScope"`
			Snapshot json.RawMessage `json:"snapshot"`
		}
		if json.Unmarshal(raw, &base) != nil {
			s.issue(part, "invalid_branch_state", id, "/base_snapshot")
			return
		}
		// Only an actual root branch may have the documented empty base.
		if base.Branch == nil && base.Revision == nil && bytes.Equal(bytes.TrimSpace(base.Snapshot), []byte("{}")) {
			return
		}
		if base.Branch == nil || base.Revision == nil || !base.InScope {
			s.issue(part, "branch_state_scope_mismatch", id, "/base_snapshot")
			return
		}
		e.Path = "/base_snapshot"
		extracted := domain.ExtractAssetBranchStateReferencesV1(base.Snapshot, s.project, s.p.WorkspaceID, *base.Branch, *base.Revision, s.out.Limits.References-s.facts)
		for _, v := range extracted.Issues {
			s.issue(part, v.Code, id, e.Path+v.Path)
		}
		for _, f := range extracted.Facts {
			f.TakeScope = "branch-base/" + id
			s.fact(part, f, e)
		}
		return
	}
	if spec.column == "snapshot" || spec.column == "changes" {
		var extracted domain.AssetReferenceExtraction
		if spec.column == "changes" {
			extracted = domain.ExtractAssetCommandReferencesV1(raw, s.project, s.p.WorkspaceID, s.out.Limits.References-s.facts)
		} else {
			extracted = domain.ExtractAssetSnapshotReferencesV1(raw, s.project, s.p.WorkspaceID, s.out.Limits.References-s.facts)
			e.Path = "/" + spec.column
		}
		for _, v := range extracted.Issues {
			s.issue(part, v.Code, id, e.Path+v.Path)
		}
		for _, f := range extracted.Facts {
			s.fact(part, f, e)
		}
		return
	}
	var r struct {
		ID      string          `json:"id"`
		SHA     string          `json:"sha256"`
		Size    int64           `json:"size"`
		Asset   *string         `json:"assetId"`
		Take    *string         `json:"takeId"`
		Kind    string          `json:"kind"`
		Graphic json.RawMessage `json:"graphic"`
		Old     string          `json:"oldTakeId"`
		New     string          `json:"newTakeId"`
	}
	if json.Unmarshal(raw, &r) != nil {
		s.issue(part, "invalid_projection", id, "")
		return
	}
	switch spec.kind {
	case "project_ownership":
		if r.ID != id || !domain.ValidSHA256(r.SHA) || r.Size < 1 {
			s.issue(part, "invalid_asset_identity", id, "")
			return
		}
		if s.references >= s.out.Limits.References {
			s.issue(part, "reference_limit", id, "")
			return
		}
		s.assets[id] = len(s.out.Assets)
		e.Path = "/project_id"
		s.out.Assets = append(s.out.Assets, domain.AssetReferenceProtection{AssetID: id, SHA256: r.SHA, Size: r.Size, State: "protected", Evidence: []domain.AssetReferenceEvidence{e}})
		s.references++
	case "current_take_assets", "export_output_assets":
		if r.Asset == nil {
			if spec.kind == "current_take_assets" {
				s.issue(part, "invalid_identity", id, "/asset_id")
			}
			return
		}
		a, ok := assetReferenceCanonical(*r.Asset)
		if !ok {
			s.issue(part, "invalid_identity", id, "/asset_id")
			return
		}
		f := domain.AssetReferenceFact{Kind: "asset", AssetID: a, Path: "/asset_id"}
		if spec.kind == "current_take_assets" {
			f.Kind = "take"
			f.TakeID = id
		}
		s.fact(part, f, e)
	case "current_clip_takes":
		if r.Kind == "graphic" && r.Take == nil {
			g, err := domain.GraphicClipFrom(r.Graphic)
			if err != nil || g == nil {
				s.issue(part, "invalid_graphic_reference", id, "/graphic")
				return
			}
			for i, l := range g.Design.Document.Elements {
				if l.AssetID != nil {
					s.fact(part, domain.AssetReferenceFact{Kind: "graphic", AssetID: *l.AssetID, Path: fmt.Sprintf("/graphic/design/document/elements/%d/assetId", i)}, e)
				}
			}
			source := g.Anchor.Source
			path := "/graphic/anchor/assetId"
			if source == nil {
				source = g.Anchor.Absolute.PreviousSource
				path = "/graphic/anchor/previousSource/assetId"
			}
			if source != nil {
				s.fact(part, domain.AssetReferenceFact{Kind: "graphic", AssetID: source.AssetID, SHA256: source.AssetSHA256, Path: path}, e)
			}
			return
		}
		if r.Kind == "placeholder" && r.Take == nil {
			return
		}
		if r.Kind != "media" || r.Take == nil {
			s.issue(part, "invalid_clip_reference", id, "/take_id")
			return
		}
		t, ok := assetReferenceCanonical(*r.Take)
		if !ok {
			s.issue(part, "invalid_identity", id, "/take_id")
			return
		}
		s.fact(part, domain.AssetReferenceFact{Kind: "clip", TakeID: t, Path: "/take_id"}, e)
	case "replacement_takes":
		for _, v := range []struct{ id, path string }{{r.Old, "/old_take_id"}, {r.New, "/new_take_id"}} {
			t, ok := assetReferenceCanonical(v.id)
			if !ok {
				s.issue(part, "invalid_identity", id, v.path)
				continue
			}
			s.fact(part, domain.AssetReferenceFact{Kind: "clip", TakeID: t, Path: v.path}, e)
		}
	}
}
func (s *assetReferenceScan) read(part int) error {
	spec := assetReferenceSources[part]
	p := &s.out.Coverage[part]
	remaining := s.out.Limits.Records - s.records
	if remaining <= 0 {
		s.issue(part, "record_limit", "", "")
		return nil
	}
	if s.bytes >= s.out.Limits.Bytes {
		s.issue(part, "byte_limit", "", "")
		return nil
	}
	p.Status = "complete"
	// The CASE bounds bytes transferred for each JSON value. LIMIT reads one
	// extra identity as a truncation sentinel; it is never treated as completion.
	q := `SELECT r.id::text,r.workspace_id::text,r.branch_id,octet_length(r.payload::text),CASE WHEN octet_length(r.payload::text)<=$2 THEN r.payload ELSE NULL END FROM (` + spec.sql + `) r ORDER BY r.id LIMIT $3`
	rows, err := s.tx.Query(s.ctx, q, s.project, s.out.Limits.RecordBytes, remaining+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err = s.ctx.Err(); err != nil {
			return err
		}
		if s.records >= s.out.Limits.Records {
			s.issue(part, "record_limit", "", "")
			break
		}
		var id, workspace, branch string
		var n int64
		var raw []byte
		if err = rows.Scan(&id, &workspace, &branch, &n, &raw); err != nil {
			return err
		}
		s.records++
		p.Records++
		if workspace != s.p.WorkspaceID {
			s.issue(part, "scope_mismatch", "", "")
			continue
		}
		if n > int64(s.out.Limits.RecordBytes) || raw == nil {
			s.issue(part, "record_byte_limit", id, "")
			continue
		}
		if s.bytes+n > s.out.Limits.Bytes {
			s.issue(part, "byte_limit", id, "")
			break
		}
		s.bytes += n
		p.Bytes += n
		if branch != "" && spec.table != "branches" && !s.branches[branch] {
			s.issue(part, "branch_outside_scanned_inventory", id, "")
			branch = ""
		}
		s.consume(part, id, branch, raw)
	}
	return rows.Err()
}
func (s *assetReferenceScan) resolve() {
	for _, r := range s.pending {
		set := s.takes[r.take]
		if len(set) == 0 {
			s.issue(r.part, "take_outside_scanned_inventory", r.evidence.RecordID, r.evidence.Path)
			continue
		}
		ids := make([]string, 0, len(set))
		for id := range set {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		if len(ids) > 1 {
			s.issue(r.part, "take_asset_identity_ambiguous", r.evidence.RecordID, r.evidence.Path)
		}
		for _, a := range ids {
			e := r.evidence
			if e.Resolution == "" {
				e.Resolution = "current_or_historical_take"
			}
			s.evidence(r.part, a, e)
			if s.references >= s.out.Limits.References {
				break
			}
		}
	}
}

// AssetReferenceScan is an as-of project diagnostic, never GC authorization.
// G1 covers direct ownership plus specific historical inventories/changed rows.
// Every error discards partial output. Neither this method nor its helpers write
// business state, inspect object storage, or call a provider.
func (s *Store) AssetReferenceScan(ctx context.Context, p Principal, project string, limits domain.AssetReferenceScanLimits) (out domain.AssetReferenceScanResult, err error) {
	defer func() {
		if err != nil {
			out = domain.AssetReferenceScanResult{}
			var de *domain.Error
			if !errors.As(err, &de) {
				err = domain.E("asset_reference_scan_unavailable", "引用扫描未能完整读取，请重新检查")
			}
		}
	}()
	if err = limits.Validate(); err != nil {
		return out, err
	}
	var ok bool
	if project, ok = assetReferenceCanonical(project); !ok {
		return out, domain.E("invalid_argument", "项目身份无效")
	}
	if p.WorkspaceID, ok = assetReferenceCanonical(p.WorkspaceID); !ok {
		return out, domain.E("forbidden", "引用扫描账号范围无效")
	}
	if p.UserID, ok = assetReferenceCanonical(p.UserID); !ok || p.TokenScope != "" && p.TokenScope != "read" && p.TokenScope != "write" {
		return out, domain.E("forbidden", "引用扫描账号范围无效")
	}
	bounded, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	tx, err := s.Pool.BeginTx(bounded, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(context.Background())
	member, err := projectListMember(bounded, tx, p)
	if err != nil {
		return out, err
	}
	var allowed bool
	if err = tx.QueryRow(bounded, `SELECT EXISTS(SELECT 1 FROM projects WHERE id=$1 AND workspace_id=$2)`, project, p.WorkspaceID).Scan(&allowed); err != nil {
		return out, err
	}
	if !allowed {
		return out, domain.E("not_found", "项目不存在或无权访问")
	}
	out = domain.AssetReferenceScanResult{SchemaVersion: 1, ScannerVersion: domain.AssetReferenceScanVersion, ProjectID: project, Complete: false, SchemaCoverage: "not-scanned", PhysicalClosure: "not-authorized", Reclaimability: "not-determined", Limits: limits, Coverage: []domain.AssetReferenceCoveragePart{}, Assets: []domain.AssetReferenceProtection{}, Issues: []domain.AssetReferenceIssue{}}
	if err = tx.QueryRow(bounded, `SELECT txid_current_snapshot()::text`).Scan(&out.AsOfSnapshot); err != nil {
		return out, err
	}
	for _, spec := range assetReferenceSources {
		out.Coverage = append(out.Coverage, domain.AssetReferenceCoveragePart{Kind: spec.kind, Status: "not-scanned", Reasons: []string{}})
	}
	for _, kind := range assetReferenceUnscanned {
		out.Coverage = append(out.Coverage, domain.AssetReferenceCoveragePart{Kind: kind, Status: "not-scanned", Reasons: []string{"outside_g1_extractor_scope"}})
	}
	scan := assetReferenceScan{ctx: bounded, tx: tx, p: p, project: project, out: &out, assets: map[string]int{}, branches: map[string]bool{}, takes: map[string]map[string]bool{}}
	for i := range assetReferenceSources {
		if err = scan.read(i); err != nil {
			return out, err
		}
	}
	scan.resolve()
	domain.SortAssetReferenceResult(&out)
	if err = bounded.Err(); err != nil {
		return out, err
	}
	if err = tx.Commit(bounded); err != nil {
		return out, err
	}
	// Recheck outside the MVCC snapshot, so revocation/role changes committed
	// while history was being read do not publish the earlier authorized result.
	current, err := projectListMember(bounded, s.Pool, p)
	if err != nil {
		return out, err
	}
	if current != member {
		return out, domain.E("forbidden", "引用扫描读取权限已变化")
	}
	if err = s.CheckProject(bounded, p, project); err != nil {
		return out, err
	}
	return out, bounded.Err()
}
