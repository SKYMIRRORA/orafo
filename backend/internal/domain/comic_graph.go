package domain

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
)

// ValidateComicGraph checks original Entity/Take/Asset identities, never a second head.
// Anchor source pins may be historical; alignment is computed against the current layer.
func ValidateComicGraph(entities, assets, takes []Row) error {
	es := map[string]Row{}
	as := map[string]Row{}
	ts := map[string]Row{}
	docs := map[string]ComicPropertiesV1{}
	for _, r := range entities {
		es[String(r, "id")] = r
	}
	for _, r := range assets {
		as[String(r, "id")] = r
	}
	for _, r := range takes {
		ts[String(r, "id")] = r
	}
	for _, r := range entities {
		p, ok, e := ComicPropertiesFrom(r["properties"])
		if e != nil {
			return e
		}
		if !ok {
			continue
		}
		if e = p.Validate(String(r, "type")); e != nil {
			return e
		}
		docs[String(r, "id")] = p
	}
	if len(docs) > 512 {
		return E("invalid_argument", "单分支漫画对象超过512个")
	}
	checkPin := func(pin ComicImagePinV1) error {
		a, t := as[pin.AssetID], ts[pin.TakeID]
		if a == nil || !comicImageMIME(String(a, "mimeType")) || t == nil || String(t, "assetId") != pin.AssetID || String(a, "sha256") != pin.SHA256 || Number(a, "width") != float64(pin.Width) || Number(a, "height") != float64(pin.Height) {
			return E("scope_mismatch", "漫画固定图源与实际Take/Asset不一致")
		}
		return nil
	}
	for id, p := range docs {
		if p.Comic.Book != nil {
			for _, page := range p.Comic.Book.PageOrder {
				q, ok := docs[page]
				if !ok || q.Comic.Page == nil || q.Comic.Page.BookEntityID != id {
					return E("scope_mismatch", "页序必须引用同一本作品的实际Page")
				}
			}
		}
		if page := p.Comic.Page; page != nil {
			q, ok := docs[page.BookEntityID]
			if !ok || q.Comic.Book == nil {
				return E("scope_mismatch", "Page缺少实际Book")
			}
			found := false
			for _, v := range q.Comic.Book.PageOrder {
				found = found || v == id
			}
			if !found {
				return E("scope_mismatch", "Page必须进入所属Book的明确页序")
			}
		}
		for _, l := range p.Elements {
			if es[l.ID] != nil {
				return E("invalid_argument", "局部图层ID不能冒用Entity身份")
			}
			if l.Type == "image" {
				if as[l.AssetID] == nil || !comicImageMIME(String(as[l.AssetID], "mimeType")) {
					return E("scope_mismatch", "图层资产不在原项目")
				}
				if l.ImageSource != nil {
					if e := checkPin(*l.ImageSource); e != nil {
						return e
					}
				}
			}
			if v := l.Placement; v != nil && !v.Empty {
				q, ok := docs[v.SourceEntityID]
				if !ok || q.Comic.Panel == nil {
					return E("scope_mismatch", "页格只能使用实际Comic Panel")
				}
				if r := v.SourceCrop; r != nil && (r.X+r.Width > float64(q.Width) || r.Y+r.Height > float64(q.Height)) {
					return E("invalid_argument", "页内裁切超出源Panel像素范围")
				}
			}
		}
		if panel := p.Comic.Panel; panel != nil {
			if panel.ShotEntityID != "" && String(es[panel.ShotEntityID], "type") != "shot" {
				return E("scope_mismatch", "Panel的Shot引用不是原镜头对象")
			}
			for _, a := range panel.Anchors {
				speaker := es[a.SpeakerEntityID]
				if String(speaker, "type") != "character" || Number(speaker, "revision") < float64(a.SpeakerRevision) {
					return E("scope_mismatch", "人物锚必须保留真实角色版本")
				}
				if es[a.ID] != nil {
					return E("invalid_argument", "局部锚ID不能冒用Entity身份")
				}
				if e := checkPin(a.Source); e != nil {
					return e
				}
			}
		}
	}
	return nil
}

type ComicAnchorStateV1 struct {
	AnchorID string `json:"anchorId"`
	State    string `json:"state"`
	Reason   string `json:"reason"`
}

func ComicAnchorStates(p ComicPropertiesV1, entities []Row) []ComicAnchorStateV1 {
	out := []ComicAnchorStateV1{}
	if p.Comic.Panel == nil {
		return out
	}
	speakers := map[string]int64{}
	for _, e := range entities {
		speakers[String(e, "id")] = int64(Number(e, "revision"))
	}
	for _, a := range p.Comic.Panel.Anchors {
		state, reason := "needs_alignment", "原图源已变化，保留人物身份与旧坐标待明确校准"
		for _, l := range p.Elements {
			if l.ID == a.ImageLayerID && l.AssetID == a.Source.AssetID && l.ImageSource != nil && *l.ImageSource == a.Source {
				state, reason = "source_bound", "坐标绑定当前固定图源；这不代表已经人工检查尾线或遮挡"
			}
		}
		if speakers[a.SpeakerEntityID] != a.SpeakerRevision {
			state, reason = "source_changed", "角色设定版本已变化，需要核对原人物绑定"
		}
		out = append(out, ComicAnchorStateV1{a.ID, state, reason})
	}
	return out
}

type ComicUseV1 struct {
	PageEntityID string `json:"pageEntityId"`
	PlacementID  string `json:"placementId"`
	ReadingIndex int    `json:"readingIndex"`
}

func ComicUses(panel string, entities []Row) []ComicUseV1 {
	out := []ComicUseV1{}
	for _, e := range entities {
		p, ok, err := ComicPropertiesFrom(e["properties"])
		if err != nil || !ok || p.Comic.Page == nil {
			continue
		}
		for i, id := range p.Comic.Page.ReadingOrder {
			for _, l := range p.Elements {
				if l.ID == id && l.Placement != nil && l.Placement.SourceEntityID == panel {
					out = append(out, ComicUseV1{String(e, "id"), id, i})
				}
			}
		}
	}
	return out
}

// RevertComicParts preserves every unrelated current component and checks revisions
// even when a later edit restored the exact same value (ABA).
func RevertComicParts(before, after, current ComicPropertiesV1) (ComicPropertiesV1, error) {
	b, a, c := ComicParts(before), ComicParts(after), ComicParts(current)
	keys := map[string]bool{}
	for k := range b {
		keys[k] = true
	}
	for k := range a {
		keys[k] = true
	}
	desired := map[string]any{}
	for k, v := range c {
		desired[k] = v
	}
	for k := range keys {
		if comicEqual(b[k], a[k]) {
			continue
		}
		if !comicEqual(c[k], a[k]) || current.Comic.PartRevisions[k] != after.Comic.PartRevisions[k] {
			return current, E("undo_conflict", fmt.Sprintf("漫画部件%s已有后续修改，未覆盖", k))
		}
		if v, ok := b[k]; ok {
			desired[k] = v
		} else {
			delete(desired, k)
		}
	}
	// Reconstruct via typed components; no arbitrary client JSON path execution.
	next := current
	meta, ok := desired["metadata"].(comicMetadata)
	if !ok {
		return current, comicBad()
	}
	next.Width, next.Height, next.Background = meta.Width, meta.Height, meta.Background
	next.Comic = meta.Comic
	next.Comic.PartRevisions = current.Comic.PartRevisions
	if next.Comic.Book != nil {
		copy := *next.Comic.Book
		next.Comic.Book = &copy
		copy.PageOrder = comicStringArray(desired["pageOrder"])
	}
	if next.Comic.Page != nil {
		copy := *next.Comic.Page
		next.Comic.Page = &copy
		copy.ReadingOrder = comicStringArray(desired["readingOrder"])
	}
	next.Elements = []ComicLayerV1{}
	for _, id := range comicStringArray(desired["layerOrder"]) {
		l, ok := desired["layer:"+id].(ComicLayerV1)
		if !ok {
			return current, comicBad()
		}
		next.Elements = append(next.Elements, l)
	}
	if next.Comic.Panel != nil {
		copy := *next.Comic.Panel
		next.Comic.Panel = &copy
		copy.Anchors = []ComicAnchorV1{}
		for _, id := range comicStringArray(desired["anchorOrder"]) {
			v, ok := desired["anchor:"+id].(ComicAnchorV1)
			if !ok {
				return current, comicBad()
			}
			copy.Anchors = append(copy.Anchors, v)
		}
	}
	return next, nil
}

func comicEqual(a, b any) bool                 { return reflect.DeepEqual(a, b) }
func jsonMarshalComic(v any) ([]byte, error)   { return json.Marshal(v) }
func jsonUnmarshalComic(b []byte, v any) error { return json.Unmarshal(b, v) }
func comicStringArray(v any) []string {
	if a, ok := v.([]string); ok {
		return a
	}
	raw, _ := json.Marshal(v)
	var a []string
	_ = json.Unmarshal(raw, &a)
	return a
}
func comicSortedKeys(m map[string]any) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func comicImageMIME(v string) bool { return v == "image/png" || v == "image/jpeg" || v == "image/webp" }
