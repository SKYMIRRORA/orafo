package domain

import (
	"encoding/json"
	"sort"
)

type ComicRenderScopeV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	ActorID     string `json:"actorId"`
}
type ComicRenderDocumentV1 struct {
	EntityID   string            `json:"entityId"`
	Revision   int64             `json:"revision"`
	Properties ComicPropertiesV1 `json:"properties"`
}
type ComicRenderDependencyV1 struct {
	ResourceType  string `json:"resourceType"`
	ResourceID    string `json:"resourceId"`
	Revision      int64  `json:"revision"`
	ContentSHA256 string `json:"contentSHA256"`
}
type ComicRenderAssetV1 struct {
	AssetID  string `json:"assetId"`
	SHA256   string `json:"sha256"`
	MIMEType string `json:"mimeType"`
	Size     int64  `json:"size"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}
type ComicRenderAnchorV1 struct {
	PanelEntityID string `json:"panelEntityId"`
	ComicAnchorStateV1
}
type ComicRenderSourceV1 struct {
	SchemaVersion int                       `json:"schemaVersion"`
	Kind          string                    `json:"kind"`
	Scope         ComicRenderScopeV1        `json:"scope"`
	Book          ComicRenderDocumentV1     `json:"book"`
	Page          ComicRenderDocumentV1     `json:"page"`
	Panels        []ComicRenderDocumentV1   `json:"panels"`
	Assets        []ComicRenderAssetV1      `json:"assets"`
	Dependencies  []ComicRenderDependencyV1 `json:"dependencies"`
	AnchorStates  []ComicRenderAnchorV1     `json:"anchorStates"`
	Digest        string                    `json:"digest"`
}
type ComicRenderOutputV1 struct {
	Mode              string `json:"mode"`
	MIMEType          string `json:"mimeType"`
	Width             int    `json:"width"`
	Height            int    `json:"height"`
	SHA256            string `json:"sha256"`
	Bytes             int64  `json:"bytes"`
	TransparentCanvas bool   `json:"transparentCanvas"`
}
type ComicRenderResultV1 struct {
	SchemaVersion          int                   `json:"schemaVersion"`
	Kind                   string                `json:"kind"`
	RenderID               string                `json:"renderId"`
	SourceDigest           string                `json:"sourceDigest"`
	ProfileDigest          string                `json:"profileDigest"`
	InputDigest            string                `json:"inputDigest"`
	Outputs                []ComicRenderOutputV1 `json:"outputs"`
	BlockedNetworkAttempts int                   `json:"blockedNetworkAttempts"`
}

type ComicRenderSourceRequestV1 struct {
	SchemaVersion int    `json:"schemaVersion"`
	BranchID      string `json:"branchId"`
	PageID        string `json:"pageId"`
}
type ComicRenderPackageRequestV1 struct {
	SchemaVersion int `json:"schemaVersion"`
	// RenderID correlates this download request; it is not a durable receipt.
	RenderID       string `json:"renderId"`
	BranchID       string `json:"branchId"`
	PageID         string `json:"pageId"`
	SourceDigest   string `json:"sourceDigest"`
	SnapshotSHA256 string `json:"snapshotSHA256"`
	ProfileDigest  string `json:"profileDigest"`
}
type ComicRenderBudgetV1 struct {
	MaxWallSeconds     int   `json:"maxWallSeconds"`
	MaxTotalPixels     int64 `json:"maxTotalPixels"`
	MaxInputBytes      int64 `json:"maxInputBytes"`
	MaxOutputBytes     int64 `json:"maxOutputBytes"`
	MaxPackageBytes    int64 `json:"maxPackageBytes"`
	ProviderOperations int   `json:"providerOperations"`
}
type ComicRenderAvailabilityV1 struct {
	Ready           bool     `json:"ready"`
	Code            string   `json:"code"`
	ProfileDigest   string   `json:"profileDigest,omitempty"`
	RendererVersion string   `json:"rendererVersion,omitempty"`
	FontFamilies    []string `json:"fontFamilies"`
}
type ComicRenderSourceReplyV1 struct {
	SchemaVersion  int                       `json:"schemaVersion"`
	Kind           string                    `json:"kind"`
	Source         ComicRenderSourceV1       `json:"source"`
	SnapshotSHA256 string                    `json:"snapshotSHA256"`
	Budget         ComicRenderBudgetV1       `json:"budget"`
	Renderer       ComicRenderAvailabilityV1 `json:"renderer"`
}

func (v *ComicRenderSourceRequestV1) UnmarshalJSON(raw []byte) error {
	type plain ComicRenderSourceRequestV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"schemaVersion", "branchId", "pageId"}); e != nil {
		return e
	}
	*v = ComicRenderSourceRequestV1(x)
	return nil
}
func (v ComicRenderSourceRequestV1) Validate() error {
	if v.SchemaVersion != 1 || !ValidProjectRecipeID(v.BranchID) || !ValidProjectRecipeID(v.PageID) {
		return E("invalid_argument", "漫画来源请求无效")
	}
	return nil
}
func (v *ComicRenderPackageRequestV1) UnmarshalJSON(raw []byte) error {
	type plain ComicRenderPackageRequestV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"schemaVersion", "renderId", "branchId", "pageId", "sourceDigest", "snapshotSHA256", "profileDigest"}); e != nil {
		return e
	}
	*v = ComicRenderPackageRequestV1(x)
	return nil
}
func (v ComicRenderPackageRequestV1) Validate() error {
	if e := (ComicRenderSourceRequestV1{v.SchemaVersion, v.BranchID, v.PageID}).Validate(); e != nil {
		return e
	}
	if !ValidProjectRecipeID(v.RenderID) || !ValidSHA256(v.SourceDigest) || !ValidSHA256(v.SnapshotSHA256) || !ValidSHA256(v.ProfileDigest) {
		return E("invalid_argument", "漫画导出固定摘要无效")
	}
	return nil
}

func ComicRenderSourceDigest(s ComicRenderSourceV1) string {
	s.Digest = ""
	b, _ := json.Marshal(s)
	return ScriptHash(string(b))
}
func comicRenderInvalid() error {
	return E("comic_render_source_invalid", "漫画合成原件、依赖或预算无法核对")
}

// CompileComicRenderSource consumes an actual scoped Snapshot supplied by the
// authorized store. The returned immutable projection is not an editable head.
func CompileComicRenderSource(s Snapshot, actor, pageID string) (ComicRenderSourceV1, error) {
	out := ComicRenderSourceV1{SchemaVersion: 1, Kind: "comic-render-source", Scope: ComicRenderScopeV1{s.Project.WorkspaceID, s.Project.ID, s.Project.BranchID, actor}, Panels: []ComicRenderDocumentV1{}, Assets: []ComicRenderAssetV1{}, Dependencies: []ComicRenderDependencyV1{}, AnchorStates: []ComicRenderAnchorV1{}}
	for _, id := range []string{actor, pageID, out.Scope.WorkspaceID, out.Scope.ProjectID, out.Scope.BranchID} {
		if !ValidProjectRecipeID(id) {
			return out, comicRenderInvalid()
		}
	}
	if e := ValidateComicGraph(s.Entities, s.Assets, s.Takes); e != nil {
		return out, e
	}
	entities := map[string]Row{}
	assets := map[string]Row{}
	takes := map[string]Row{}
	for _, r := range s.Entities {
		entities[String(r, "id")] = r
	}
	for _, r := range s.Assets {
		assets[String(r, "id")] = r
	}
	for _, r := range s.Takes {
		takes[String(r, "id")] = r
	}
	deps := map[string]bool{}
	add := func(kind string, r Row) error {
		id := String(r, "id")
		if id == "" {
			return comicRenderInvalid()
		}
		key := kind + ":" + id
		if !deps[key] {
			b, e := json.Marshal(r)
			if e != nil {
				return e
			}
			out.Dependencies = append(out.Dependencies, ComicRenderDependencyV1{kind, id, int64(Number(r, "revision")), ScriptHash(string(b))})
			deps[key] = true
		}
		return nil
	}
	doc := func(id, role string) (ComicRenderDocumentV1, error) {
		r := entities[id]
		p, ok, e := ComicPropertiesFrom(r["properties"])
		if e != nil || !ok || p.Comic.Role != role || Number(r, "revision") < 1 {
			return ComicRenderDocumentV1{}, comicRenderInvalid()
		}
		if e = add("entity", r); e != nil {
			return ComicRenderDocumentV1{}, e
		}
		return ComicRenderDocumentV1{id, int64(Number(r, "revision")), p}, nil
	}
	var e error
	out.Page, e = doc(pageID, "page")
	if e != nil {
		return out, e
	}
	out.Book, e = doc(out.Page.Properties.Comic.Page.BookEntityID, "book")
	if e != nil {
		return out, e
	}
	panels := map[string]bool{}
	wanted := map[string]bool{}
	for _, l := range out.Page.Properties.Elements {
		if l.Placement != nil && !l.Placement.Empty {
			panels[l.Placement.SourceEntityID] = true
		}
	}
	ids := []string{}
	for id := range panels {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p, e := doc(id, "panel")
		if e != nil {
			return out, e
		}
		out.Panels = append(out.Panels, p)
	}
	boards := append([]ComicRenderDocumentV1{out.Page}, out.Panels...)
	for _, d := range boards {
		for _, l := range d.Properties.Elements {
			if l.Type == "image" {
				wanted[l.AssetID] = true
			}
			if l.ImageSource != nil {
				if e = add("take", takes[l.ImageSource.TakeID]); e != nil {
					return out, e
				}
			}
		}
		if p := d.Properties.Comic.Panel; p != nil {
			if p.ShotEntityID != "" {
				if e = add("entity", entities[p.ShotEntityID]); e != nil {
					return out, e
				}
			}
			for _, a := range p.Anchors {
				if e = add("entity", entities[a.SpeakerEntityID]); e != nil {
					return out, e
				}
				if e = add("take", takes[a.Source.TakeID]); e != nil {
					return out, e
				}
				if e = add("asset", assets[a.Source.AssetID]); e != nil {
					return out, e
				}
			}
			for _, a := range ComicAnchorStates(d.Properties, s.Entities) {
				out.AnchorStates = append(out.AnchorStates, ComicRenderAnchorV1{d.EntityID, a})
			}
		}
	}
	ids = nil
	for id := range wanted {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var total int64
	for _, id := range ids {
		r := assets[id]
		a := ComicRenderAssetV1{id, String(r, "sha256"), String(r, "mimeType"), int64(Number(r, "size")), int(Number(r, "width")), int(Number(r, "height"))}
		if !ValidSHA256(a.SHA256) || a.Size < 1 || a.Width < 1 || a.Height < 1 || int64(a.Width)*int64(a.Height) > 32000000 || (a.MIMEType != "image/png" && a.MIMEType != "image/jpeg") {
			return out, comicRenderInvalid()
		}
		total += a.Size
		if total > 100<<20 {
			return out, comicRenderInvalid()
		}
		if e = add("asset", r); e != nil {
			return out, e
		}
		out.Assets = append(out.Assets, a)
	}
	sort.Slice(out.Dependencies, func(i, j int) bool {
		a, b := out.Dependencies[i], out.Dependencies[j]
		return a.ResourceType+":"+a.ResourceID < b.ResourceType+":"+b.ResourceID
	})
	out.Digest = ComicRenderSourceDigest(out)
	return out, out.Validate()
}

func (s ComicRenderSourceV1) Validate() error {
	if s.SchemaVersion != 1 || s.Kind != "comic-render-source" || !ValidSHA256(s.Digest) || ComicRenderSourceDigest(s) != s.Digest || len(s.Panels) > 256 || len(s.Assets) > 256 || s.Page.Properties.Validate("design") != nil || s.Page.Properties.Comic.Page == nil || s.Book.Properties.Validate("sequence") != nil || s.Book.Properties.Comic.Book == nil || s.Page.Properties.Comic.Page.BookEntityID != s.Book.EntityID {
		return comicRenderInvalid()
	}
	for _, id := range []string{s.Scope.ActorID, s.Scope.WorkspaceID, s.Scope.ProjectID, s.Scope.BranchID, s.Page.EntityID, s.Book.EntityID} {
		if !ValidProjectRecipeID(id) {
			return comicRenderInvalid()
		}
	}
	if s.Page.Revision < 1 || s.Book.Revision < 1 {
		return comicRenderInvalid()
	}
	panels := map[string]ComicPropertiesV1{}
	assets := map[string]bool{}
	pixels := int64(s.Page.Properties.Width) * int64(s.Page.Properties.Height)
	layers := len(s.Page.Properties.Elements)
	for _, p := range s.Panels {
		if !ValidProjectRecipeID(p.EntityID) || p.Revision < 1 || p.Properties.Validate("panel") != nil || p.Properties.Comic.Panel == nil || panels[p.EntityID].Comic.SchemaVersion != 0 {
			return comicRenderInvalid()
		}
		panels[p.EntityID] = p.Properties
		pixels += int64(p.Properties.Width) * int64(p.Properties.Height)
		layers += len(p.Properties.Elements)
	}
	// All three outputs must fit the advertised fixed local budget.
	if pixels*3 > 128000000 || layers > 2048 {
		return E("comic_render_budget_exceeded", "本页三层合成超过128M累计像素或2048图层上限")
	}
	seen := map[string]bool{}
	for _, l := range s.Page.Properties.Elements {
		if p := l.Placement; p != nil && !p.Empty {
			source, ok := panels[p.SourceEntityID]
			if !ok {
				return comicRenderInvalid()
			}
			seen[p.SourceEntityID] = true
			if c := p.SourceCrop; c != nil && (c.X+c.Width > float64(source.Width) || c.Y+c.Height > float64(source.Height)) {
				return comicRenderInvalid()
			}
		}
	}
	if len(seen) != len(panels) {
		return comicRenderInvalid()
	}
	for _, d := range append([]ComicRenderDocumentV1{s.Page}, s.Panels...) {
		for _, l := range d.Properties.Elements {
			if l.Type == "image" {
				assets[l.AssetID] = true
			}
		}
	}
	if len(assets) != len(s.Assets) {
		return comicRenderInvalid()
	}
	var bytes int64
	for _, a := range s.Assets {
		if !assets[a.AssetID] || !ValidSHA256(a.SHA256) || a.Size < 1 || a.Width < 1 || a.Height < 1 || int64(a.Width)*int64(a.Height) > 32000000 || (a.MIMEType != "image/png" && a.MIMEType != "image/jpeg") {
			return comicRenderInvalid()
		}
		delete(assets, a.AssetID)
		bytes += a.Size
	}
	if bytes > 100<<20 {
		return comicRenderInvalid()
	}
	return nil
}
