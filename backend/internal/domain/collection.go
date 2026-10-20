package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"sort"
	"strings"
	"unicode/utf8"
)

const CollectionMemberLimit = 2000
const CollectionRuleLimit = 20

type CollectionRule struct {
	Field    string   `json:"field"`
	Operator string   `json:"operator"`
	Values   []string `json:"values"`
}
type CollectionDefinition struct {
	MemberKind  string           `json:"memberKind,omitempty"`
	Version     int              `json:"version"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Mode        string           `json:"mode"`
	Match       string           `json:"match"`
	Rules       []CollectionRule `json:"rules"`
	PinnedIDs   []string         `json:"pinnedIds"`
	ExcludedIDs []string         `json:"excludedIds"`
	Order       []string         `json:"order"`
}
type CollectionMember struct {
	ID                string `json:"id"`
	Revision          int64  `json:"revision"`
	Title             string `json:"title"`
	Type              string `json:"type"`
	Manual            bool   `json:"manual"`
	Matched           bool   `json:"matched"`
	HasCandidate      bool   `json:"hasCandidate"`
	HasSelected       bool   `json:"hasSelected"`
	HasUsage          bool   `json:"hasUsage"`
	Placements        int    `json:"placements"`
	VisiblePlacements int    `json:"visiblePlacements"`
}
type CollectionResolution struct {
	Members            []CollectionMember `json:"members"`
	Excluded           []CollectionMember `json:"excluded"`
	MissingPinnedIDs   []string           `json:"missingPinnedIds"`
	MissingExcludedIDs []string           `json:"missingExcludedIds"`
	Digest             string             `json:"digest"`
}

func DecodeCollectionDefinition(raw []byte) (CollectionDefinition, error) {
	var v CollectionDefinition
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(&v); e != nil {
		return v, E("invalid_collection", "集合定义包含未知字段或不正确的数据类型")
	}
	if e := d.Decode(new(any)); e != io.EOF {
		return v, E("invalid_collection", "集合定义只能包含一个完整对象")
	}
	return v, v.Validate()
}
func (v CollectionDefinition) Validate() error {
	if (v.Version != 1 && v.Version != 2) || !utf8.ValidString(v.Name) || strings.TrimSpace(v.Name) == "" || utf8.RuneCountInString(v.Name) > 120 || !utf8.ValidString(v.Description) || utf8.RuneCountInString(v.Description) > 2000 {
		return E("invalid_collection", "集合名称需为1至120字符，说明最多2000字符")
	}
	if v.Version == 1 && v.MemberKind != "" {
		return E("invalid_collection", "旧版集合只接受作品对象定义")
	}
	if v.Version == 2 && (v.MemberKind != "asset" || v.Mode != "manual" || v.Match != "all" || v.Rules == nil || v.PinnedIDs == nil || v.ExcludedIDs == nil || v.Order == nil || len(v.Rules) != 0 || len(v.ExcludedIDs) != 0) {
		return E("invalid_collection", "素材集合仅支持固定手动成员")
	}
	if v.Mode != "manual" && v.Mode != "dynamic" && v.Mode != "mixed" {
		return E("invalid_collection", "请选择手动、动态或混合集合")
	}
	if v.Match != "all" && v.Match != "any" {
		return E("invalid_collection", "请选择满足全部或任一条件")
	}
	if len(v.Rules) > CollectionRuleLimit {
		return E("invalid_collection", "一个集合最多20条筛选条件")
	}
	for _, ids := range [][]string{v.PinnedIDs, v.ExcludedIDs, v.Order} {
		if len(ids) > CollectionMemberLimit {
			return E("invalid_collection", "集合引用上限为2000个对象")
		}
		seen := map[string]bool{}
		for _, id := range ids {
			if !ValidID(id) || seen[id] {
				return E("invalid_collection", "对象引用需为不重复的固定身份")
			}
			seen[id] = true
		}
	}
	if v.Version == 2 {
		members := map[string]bool{}
		for _, id := range v.PinnedIDs {
			members[id] = true
		}
		for _, id := range v.Order {
			if !members[id] {
				return E("invalid_collection", "素材集合排序不能引用集合外的原件")
			}
		}
	}
	for _, r := range v.Rules {
		if len(r.Values) == 0 {
			return E("invalid_collection", "每条条件需要明确的值")
		}
		switch r.Field {
		case "type":
			if (r.Operator != "one_of" && r.Operator != "not_one_of") || len(r.Values) > 14 {
				return E("invalid_collection", "对象类型仅支持属于或不属于所选类型")
			}
			seen := map[string]bool{}
			for _, kind := range r.Values {
				if !collectionEntityType(kind) || seen[kind] {
					return E("invalid_collection", "筛选类型不存在或重复")
				}
				seen[kind] = true
			}
		case "title", "content":
			if (r.Operator != "contains" && r.Operator != "not_contains") || len(r.Values) != 1 || !utf8.ValidString(r.Values[0]) || strings.TrimSpace(r.Values[0]) == "" || utf8.RuneCountInString(r.Values[0]) > 200 {
				return E("invalid_collection", "文字条件需要1至200字符的字面子串")
			}
		case "hasCandidate", "hasSelected", "hasUsage":
			if r.Operator != "is" || len(r.Values) != 1 || (r.Values[0] != "true" && r.Values[0] != "false") {
				return E("invalid_collection", "状态条件仅支持明确的是或否")
			}
		default:
			return E("invalid_collection", "此筛选字段尚未支持")
		}
	}
	return nil
}
func collectionEntityType(v string) bool {
	switch v {
	case "note", "text", "script", "character", "location", "shot", "design", "audio", "video", "image", "reference", "sequence", "panel", "product", "prop":
		return true
	}
	return false
}

// ResolveCollection reads only the authorized branch snapshot. It never stores
// a live query in a Run or mutates adoption, timeline order, or board positions.
func ResolveCollection(v CollectionDefinition, s Snapshot) (CollectionResolution, error) {
	out := CollectionResolution{Members: []CollectionMember{}, Excluded: []CollectionMember{}, MissingPinnedIDs: []string{}, MissingExcludedIDs: []string{}}
	if e := v.Validate(); e != nil {
		return out, e
	}
	items := map[string]CollectionMember{}
	content := map[string]string{}
	if v.MemberKind == "asset" {
		metadata := map[string]Row{}
		for _, m := range s.AssetMetadata {
			metadata[String(m, "assetId")] = m
		}
		for _, a := range s.Assets {
			id := String(a, "id")
			m := metadata[id]
			title := String(m, "displayName")
			if title == "" {
				title = String(a, "name")
			}
			items[id] = CollectionMember{ID: id, Revision: int64(Number(m, "revision")), Title: title, Type: String(a, "mimeType")}
		}
	}
	for _, e := range s.Entities {
		if v.MemberKind == "asset" {
			break
		}
		id := String(e, "id")
		items[id] = CollectionMember{ID: id, Revision: int64(Number(e, "revision")), Title: String(e, "title"), Type: String(e, "type")}
		content[id] = String(e, "content")
	}
	for _, t := range s.Takes {
		id := String(t, "entityId")
		m, ok := items[id]
		if !ok {
			continue
		}
		m.HasCandidate = m.HasCandidate || (String(t, "status") == "candidate" && t["selected"] != true)
		m.HasSelected = m.HasSelected || t["selected"] == true
		items[id] = m
	}
	for _, c := range s.Clips {
		id := String(c, "entityId")
		m, ok := items[id]
		if !ok {
			continue
		}
		m.HasUsage = true
		items[id] = m
	}
	for _, b := range s.BoardItems {
		id := String(b, "entityId")
		m, ok := items[id]
		if !ok {
			continue
		}
		m.Placements++
		if b["hidden"] != true {
			m.VisiblePlacements++
		}
		items[id] = m
	}
	pinned, excluded := map[string]bool{}, map[string]bool{}
	for _, id := range v.PinnedIDs {
		pinned[id] = true
		if _, ok := items[id]; !ok {
			out.MissingPinnedIDs = append(out.MissingPinnedIDs, id)
		}
	}
	for _, id := range v.ExcludedIDs {
		excluded[id] = true
		if _, ok := items[id]; !ok {
			out.MissingExcludedIDs = append(out.MissingExcludedIDs, id)
		}
	}
	for id, m := range items {
		m.Manual = v.Mode != "dynamic" && pinned[id]
		m.Matched = v.Mode != "manual" && collectionRulesMatch(v, m, content[id])
		if excluded[id] {
			out.Excluded = append(out.Excluded, m)
		} else if m.Manual || m.Matched {
			out.Members = append(out.Members, m)
		}
	}
	if len(out.Members) > CollectionMemberLimit {
		return out, E("collection_too_large", "当前结果超过2000个对象，请收窄条件；不会截取部分后冒充完整结果")
	}
	rank := map[string]int{}
	for i, id := range v.Order {
		rank[id] = i
	}
	less := func(a, b CollectionMember) bool {
		ai, aok := rank[a.ID]
		bi, bok := rank[b.ID]
		if aok != bok {
			return aok
		}
		if aok && ai != bi {
			return ai < bi
		}
		return a.ID < b.ID
	}
	sort.Slice(out.Members, func(i, j int) bool { return less(out.Members[i], out.Members[j]) })
	sort.Slice(out.Excluded, func(i, j int) bool { return out.Excluded[i].ID < out.Excluded[j].ID })
	// Definition and full rendered membership make this a review token, not a
	// provider authorization. Membership state changes must be reviewed again.
	b, _ := json.Marshal(struct {
		Definition                     CollectionDefinition
		Members                        []CollectionMember
		Excluded                       []CollectionMember
		MissingPinned, MissingExcluded []string
	}{v, out.Members, out.Excluded, out.MissingPinnedIDs, out.MissingExcludedIDs})
	h := sha256.Sum256(b)
	out.Digest = hex.EncodeToString(h[:])
	return out, nil
}
func collectionRulesMatch(v CollectionDefinition, m CollectionMember, content string) bool {
	if len(v.Rules) == 0 {
		return true
	}
	for _, r := range v.Rules {
		match := false
		switch r.Field {
		case "type":
			for _, t := range r.Values {
				if m.Type == t {
					match = true
				}
			}
			if r.Operator == "not_one_of" {
				match = !match
			}
		case "title", "content":
			text := m.Title
			if r.Field == "content" {
				text = content
			}
			match = strings.Contains(strings.ToLower(text), strings.ToLower(r.Values[0]))
			if r.Operator == "not_contains" {
				match = !match
			}
		case "hasCandidate":
			match = m.HasCandidate == (r.Values[0] == "true")
		case "hasSelected":
			match = m.HasSelected == (r.Values[0] == "true")
		case "hasUsage":
			match = m.HasUsage == (r.Values[0] == "true")
		}
		if v.Match == "any" && match {
			return true
		}
		if v.Match == "all" && !match {
			return false
		}
	}
	return v.Match == "all"
}
