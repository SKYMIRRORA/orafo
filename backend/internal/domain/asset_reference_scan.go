package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"

	"github.com/google/uuid"
)

const AssetReferenceScanVersion = "orafo-asset-reference-diagnostic-v1"

// Limits may be lowered for diagnostics; they never authorize a larger scan.
type AssetReferenceScanLimits struct {
	Records     int   `json:"records"`
	Bytes       int64 `json:"bytes"`
	RecordBytes int   `json:"recordBytes"`
	References  int   `json:"references"`
}

func DefaultAssetReferenceScanLimits() AssetReferenceScanLimits {
	return AssetReferenceScanLimits{Records: 20000, Bytes: 32 << 20, RecordBytes: 1 << 20, References: 20000}
}
func (v AssetReferenceScanLimits) Validate() error {
	m := DefaultAssetReferenceScanLimits()
	if v.Records < 1 || v.Records > m.Records || v.Bytes < 1 || v.Bytes > m.Bytes || v.RecordBytes < 1 || v.RecordBytes > m.RecordBytes || v.References < 1 || v.References > m.References {
		return E("invalid_argument", "引用扫描预算无效")
	}
	return nil
}

type AssetReferenceEvidence struct {
	Kind       string `json:"kind"`
	Table      string `json:"table"`
	RecordID   string `json:"recordId"`
	BranchID   string `json:"branchId,omitempty"`
	Path       string `json:"path"`
	ViaTakeID  string `json:"viaTakeId,omitempty"`
	Resolution string `json:"resolution,omitempty"`
}
type AssetReferenceProtection struct {
	AssetID  string                   `json:"assetId"`
	SHA256   string                   `json:"sha256"`
	Size     int64                    `json:"size"`
	State    string                   `json:"state"` // protected; no deletion eligibility exists here
	Evidence []AssetReferenceEvidence `json:"evidence"`
}
type AssetReferenceIssue struct {
	Code     string `json:"code"`
	Table    string `json:"table,omitempty"`
	RecordID string `json:"recordId,omitempty"`
	Path     string `json:"path,omitempty"`
}
type AssetReferenceCoveragePart struct {
	Kind    string   `json:"kind"`
	Status  string   `json:"status"` // complete/incomplete/not-scanned for this exact extractor only
	Records int      `json:"records"`
	Bytes   int64    `json:"bytes"`
	Reasons []string `json:"reasons"`
}
type AssetReferenceScanResult struct {
	SchemaVersion            int                          `json:"schemaVersion"`
	ScannerVersion           string                       `json:"scannerVersion"`
	ProjectID                string                       `json:"projectId"`
	AsOfSnapshot             string                       `json:"asOfSnapshot"`
	Complete                 bool                         `json:"complete"` // Always false in G1: not all authoritative domains are covered.
	SchemaCoverage           string                       `json:"schemaCoverage"`
	PhysicalClosure          string                       `json:"physicalClosure"`
	Reclaimability           string                       `json:"reclaimability"`
	ReclaimableOriginalBytes *int64                       `json:"reclaimableOriginalBytes"`
	Limits                   AssetReferenceScanLimits     `json:"limits"`
	Coverage                 []AssetReferenceCoveragePart `json:"coverage"`
	Assets                   []AssetReferenceProtection   `json:"assets"`
	Issues                   []AssetReferenceIssue        `json:"issues"`
}

// Facts are private scanner inputs. They contain only identifiers and immutable
// identity facts, never original JSON, prompts, URLs, keys or cross-scope data.
type AssetReferenceFact struct {
	Kind      string
	ID        string
	AssetID   string
	TakeID    string
	TakeScope string // Private resolution namespace for one frozen BranchState.
	Path      string
	SHA256    string
	Size      *int64
}
type AssetReferenceExtraction struct {
	Facts    []AssetReferenceFact
	Issues   []AssetReferenceIssue
	Complete bool
}
type assetRefExtractor struct {
	project, workspace string
	max                int
	out                AssetReferenceExtraction
}

func (x *assetRefExtractor) issue(code, at string) {
	x.out.Complete = false
	// JSON input is bounded, but a damaged array must not create an unbounded report.
	if len(x.out.Issues) < 64 {
		x.out.Issues = append(x.out.Issues, AssetReferenceIssue{Code: code, Path: at})
	}
}
func (x *assetRefExtractor) add(f AssetReferenceFact) {
	if len(x.out.Facts) >= x.max {
		x.issue("reference_limit", f.Path)
		return
	}
	x.out.Facts = append(x.out.Facts, f)
}
func assetRefObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	var v map[string]json.RawMessage
	if json.Unmarshal(raw, &v) != nil || v == nil {
		return nil, false
	}
	return v, true
}
func assetRefID(raw json.RawMessage) (string, bool) {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	v, err := uuid.Parse(s)
	return v.String(), err == nil
}

// Aliases are explicit historic row shapes. Conflicting snake/camel values fail
// closed instead of depending on JSON map iteration order.
func assetRefField(v map[string]json.RawMessage, snake, camel string) (json.RawMessage, string, bool) {
	a, aok := v[snake]
	b, bok := v[camel]
	if snake == camel {
		return a, snake, aok
	}
	if aok && bok {
		ai, av := assetRefID(a)
		bi, bv := assetRefID(b)
		if !(av && bv && ai == bi) && !bytes.Equal(bytes.TrimSpace(a), bytes.TrimSpace(b)) {
			return nil, "", false
		}
	}
	if aok {
		return a, snake, true
	}
	return b, camel, bok
}
func (x *assetRefExtractor) row(kind string, raw json.RawMessage, at string) {
	v, ok := assetRefObject(raw)
	if !ok {
		x.issue("invalid_row", at)
		return
	}
	for _, scope := range []struct{ snake, camel, want string }{{"project_id", "projectId", x.project}, {"workspace_id", "workspaceId", x.workspace}} {
		if _, a := v[scope.snake]; !a {
			if _, b := v[scope.camel]; !b {
				continue
			}
		}
		r, _, exists := assetRefField(v, scope.snake, scope.camel)
		id, valid := assetRefID(r)
		if !exists || !valid || id != scope.want {
			x.issue("scope_mismatch", at)
			return
		}
	}
	id, ok := assetRefID(v["id"])
	if !ok {
		x.issue("invalid_identity", at+"/id")
		return
	}
	switch kind {
	case "asset":
		f := AssetReferenceFact{Kind: "asset", ID: id, AssetID: id, Path: at + "/id"}
		if s, exists := v["sha256"]; exists {
			if json.Unmarshal(s, &f.SHA256) != nil || !ValidSHA256(f.SHA256) {
				x.issue("invalid_content_identity", at+"/sha256")
				f.SHA256 = ""
			}
		}
		if s, exists := v["size"]; exists {
			var n int64
			if json.Unmarshal(s, &n) != nil || n <= 0 {
				x.issue("invalid_content_identity", at+"/size")
			} else {
				f.Size = &n
			}
		}
		x.add(f)
	case "take":
		r, key, exists := assetRefField(v, "asset_id", "assetId")
		asset, valid := assetRefID(r)
		if !exists || !valid {
			x.issue("invalid_identity", at+"/assetId")
			return
		}
		x.add(AssetReferenceFact{Kind: "take", ID: id, AssetID: asset, TakeID: id, Path: at + "/" + key})
	case "clip":
		r, key, exists := assetRefField(v, "take_id", "takeId")
		var rowKind string
		_ = json.Unmarshal(v["kind"], &rowKind)
		if rowKind == "graphic" {
			if exists && !bytes.Equal(bytes.TrimSpace(r), []byte("null")) {
				x.issue("invalid_clip_reference", at+"/takeId")
				return
			}
			var value any
			if json.Unmarshal(v["graphic"], &value) != nil {
				x.issue("invalid_graphic_reference", at+"/graphic")
				return
			}
			g, err := GraphicClipFrom(value)
			if err != nil || g == nil {
				x.issue("invalid_graphic_reference", at+"/graphic")
				return
			}
			for i, layer := range g.Design.Document.Elements {
				if layer.AssetID != nil {
					x.add(AssetReferenceFact{Kind: "graphic", ID: id, AssetID: *layer.AssetID, Path: fmt.Sprintf("%s/graphic/design/document/elements/%d/assetId", at, i)})
				}
			}
			if source := g.Anchor.Source; source != nil {
				x.add(AssetReferenceFact{Kind: "graphic", ID: id, AssetID: source.AssetID, SHA256: source.AssetSHA256, Path: at + "/graphic/anchor/assetId"})
			} else if source := g.Anchor.Absolute.PreviousSource; source != nil {
				x.add(AssetReferenceFact{Kind: "graphic", ID: id, AssetID: source.AssetID, SHA256: source.AssetSHA256, Path: at + "/graphic/anchor/previousSource/assetId"})
			}
			return
		}
		if rowKind == "placeholder" && (!exists || bytes.Equal(bytes.TrimSpace(r), []byte("null"))) {
			return
		}
		take, valid := assetRefID(r)
		if !exists || !valid || rowKind != "media" {
			x.issue("invalid_clip_reference", at+"/takeId")
			return
		}
		x.add(AssetReferenceFact{Kind: "clip", ID: id, TakeID: take, Path: at + "/" + key})
	default:
		x.issue("resource_not_scanned", at)
	}
}

// Reject duplicate keys, trailing values and excessive nesting before structural
// decoding. encoding/json alone would silently accept the last duplicate key.
func assetRefJSON(raw []byte) bool {
	if len(raw) == 0 || len(raw) > DefaultAssetReferenceScanLimits().RecordBytes {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var value func(int) bool
	value = func(depth int) bool {
		if depth > 64 {
			return false
		}
		t, err := d.Token()
		if err != nil {
			return false
		}
		b, container := t.(json.Delim)
		if !container {
			return true
		}
		switch b {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				k, e := d.Token()
				if e != nil {
					return false
				}
				s, ok := k.(string)
				if !ok || seen[s] {
					return false
				}
				seen[s] = true
				if !value(depth + 1) {
					return false
				}
			}
		case '[':
			for d.More() {
				if !value(depth + 1) {
					return false
				}
			}
		default:
			return false
		}
		end, e := d.Token()
		return e == nil && ((b == '{' && end == json.Delim('}')) || (b == '[' && end == json.Delim(']')))
	}
	if !value(0) {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}
func newAssetRefExtractor(project, workspace string, max int) *assetRefExtractor {
	return &assetRefExtractor{project: project, workspace: workspace, max: max, out: AssetReferenceExtraction{Facts: []AssetReferenceFact{}, Issues: []AssetReferenceIssue{}, Complete: true}}
}

// ExtractAssetSnapshotReferencesV1 extracts only assets/takes/clips inventories.
// Complete means these inventories were examined, not that all Snapshot fields
// or all asset reference domains were decoded.
func ExtractAssetSnapshotReferencesV1(raw []byte, project, workspace string, max int) AssetReferenceExtraction {
	x := newAssetRefExtractor(project, workspace, max)
	if max < 1 || !assetRefJSON(raw) {
		x.issue("invalid_or_unbounded_json", "")
		return x.out
	}
	v, ok := assetRefObject(raw)
	if !ok {
		x.issue("invalid_snapshot", "")
		return x.out
	}
	p, ok := assetRefObject(v["project"])
	if !ok {
		x.issue("snapshot_scope_unknown", "/project")
	} else {
		id, valid := assetRefID(p["id"])
		if !valid || id != project {
			x.issue("scope_mismatch", "/project/id")
			return x.out
		}
		if !x.workspaceScope(p, "/project") {
			return x.out
		}
	}
	for _, part := range []struct{ field, kind string }{{"assets", "asset"}, {"takes", "take"}, {"clips", "clip"}} {
		a, exists := v[part.field]
		if !exists {
			if part.field == "assets" {
				x.issue("snapshot_assets_missing", "/assets")
			}
			continue
		}
		var values []json.RawMessage
		if json.Unmarshal(a, &values) != nil || values == nil {
			x.issue("invalid_snapshot_inventory", "/"+part.field)
			continue
		}
		for i, row := range values {
			if i >= 20000 {
				x.issue("inventory_limit", "/"+part.field)
				break
			}
			x.row(part.kind, row, fmt.Sprintf("/%s/%d", part.field, i))
		}
	}
	return x.out
}

func (x *assetRefExtractor) workspaceScope(v map[string]json.RawMessage, at string) bool {
	_, snake := v["workspace_id"]
	_, camel := v["workspaceId"]
	if !snake && !camel {
		return true // Historic project projections did not all carry workspace.
	}
	raw, _, exists := assetRefField(v, "workspace_id", "workspaceId")
	id, valid := assetRefID(raw)
	if !exists || !valid || id != x.workspace {
		x.issue("scope_mismatch", at+"/workspaceId")
		return false
	}
	return true
}

// A stored branch base is BranchState, not Snapshot. Its object rows omit the
// physical id and use logical take IDs. The caller must isolate their resolution
// to this exact frozen state; unrelated current/historic takes cannot fill gaps.
func ExtractAssetBranchStateReferencesV1(raw []byte, project, workspace, baseBranch string, baseRevision int64, max int) AssetReferenceExtraction {
	x := newAssetRefExtractor(project, workspace, max)
	if max < 1 || !assetRefJSON(raw) {
		x.issue("invalid_or_unbounded_json", "")
		return x.out
	}
	v, ok := assetRefObject(raw)
	if !ok {
		x.issue("invalid_branch_state", "")
		return x.out
	}
	branch, valid := assetRefID(v["branchId"])
	var revision int64
	if _, err := uuid.Parse(baseBranch); err != nil || !valid || branch != baseBranch || baseRevision < 1 || json.Unmarshal(v["headRevision"], &revision) != nil || revision != baseRevision {
		x.issue("branch_state_identity_mismatch", "")
		return x.out
	}
	for key := range v {
		if key != "branchId" && key != "headRevision" && key != "objects" {
			x.issue("branch_state_field_not_scanned", "")
		}
	}
	objects, ok := assetRefObject(v["objects"])
	if !ok {
		x.issue("invalid_branch_objects", "/objects")
		return x.out
	}
	keys := make([]string, 0, len(objects))
	for key := range objects {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for i, key := range keys {
		at := "/objects" // Do not echo unknown keys or resource names as content.
		if i >= 20000 {
			x.issue("inventory_limit", "/objects")
			break
		}
		obj, valid := assetRefObject(objects[key])
		if !valid {
			x.issue("invalid_branch_object", at)
			continue
		}
		for field := range obj {
			if field != "resourceType" && field != "logicalId" && field != "resourceId" && field != "revision" && field != "data" {
				x.issue("branch_object_field_not_scanned", at)
			}
		}
		var kind string
		logical, logicalOK := assetRefID(obj["logicalId"])
		_, resourceOK := assetRefID(obj["resourceId"])
		var objectRevision int64
		if json.Unmarshal(obj["resourceType"], &kind) != nil || !logicalOK || !resourceOK || key != kind+"/"+logical || json.Unmarshal(obj["revision"], &objectRevision) != nil || objectRevision < 1 {
			x.issue("branch_object_identity_mismatch", at)
			continue
		}
		if kind != "take" && kind != "clip" {
			x.issue("resource_not_scanned", at)
			continue
		}
		at += "/" + kind + "~1" + logical
		row, valid := assetRefObject(obj["data"])
		if !valid {
			x.issue("invalid_row", at+"/data")
			continue
		}
		if _, exists := row["id"]; exists {
			x.issue("branch_object_identity_mismatch", at+"/data/id")
			continue
		}
		if _, snake := row["branch_id"]; snake || row["branchId"] != nil {
			r, _, exists := assetRefField(row, "branch_id", "branchId")
			id, valid := assetRefID(r)
			if !exists || !valid || id != baseBranch {
				x.issue("scope_mismatch", at+"/data/branchId")
				continue
			}
		}
		row["id"] = obj["logicalId"]
		encoded, _ := json.Marshal(row)
		x.row(kind, encoded, at+"/data")
	}
	return x.out
}
func ExtractAssetCommandReferencesV1(raw []byte, project, workspace string, max int) AssetReferenceExtraction {
	x := newAssetRefExtractor(project, workspace, max)
	if max < 1 || !assetRefJSON(raw) {
		x.issue("invalid_or_unbounded_json", "")
		return x.out
	}
	var changes []json.RawMessage
	if json.Unmarshal(raw, &changes) != nil || changes == nil {
		x.issue("invalid_changes", "/changes")
		return x.out
	}
	for i, rawChange := range changes {
		at := fmt.Sprintf("/changes/%d", i)
		if i >= 20000 {
			x.issue("inventory_limit", at)
			break
		}
		v, ok := assetRefObject(rawChange)
		if !ok {
			x.issue("invalid_change", at)
			continue
		}
		var kind string
		if json.Unmarshal(v["resourceType"], &kind) != nil {
			x.issue("invalid_resource_type", at)
			continue
		}
		if kind != "asset" && kind != "take" && kind != "clip" {
			x.issue("resource_not_scanned", at)
			continue
		}
		resource, valid := assetRefID(v["resourceId"])
		if !valid {
			x.issue("invalid_identity", at+"/resourceId")
			continue
		}
		for _, side := range []string{"before", "after"} {
			r, exists := v[side]
			if !exists {
				x.issue("invalid_change", at+"/"+side)
				continue
			}
			if bytes.Equal(bytes.TrimSpace(r), []byte("null")) {
				continue
			}
			row, ok := assetRefObject(r)
			if !ok {
				x.issue("invalid_row", at+"/"+side)
				continue
			}
			id, ok := assetRefID(row["id"])
			if !ok || id != resource {
				x.issue("change_identity_mismatch", at+"/"+side)
				continue
			}
			x.row(kind, r, at+"/"+side)
		}
	}
	return x.out
}
func SortAssetReferenceResult(v *AssetReferenceScanResult) {
	sort.Slice(v.Assets, func(i, j int) bool { return v.Assets[i].AssetID < v.Assets[j].AssetID })
	for i := range v.Assets {
		sort.Slice(v.Assets[i].Evidence, func(a, b int) bool {
			x, y := v.Assets[i].Evidence[a], v.Assets[i].Evidence[b]
			return x.Table+"/"+x.RecordID+"/"+x.Path+"/"+x.ViaTakeID < y.Table+"/"+y.RecordID+"/"+y.Path+"/"+y.ViaTakeID
		})
	}
}
