package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"
	"unicode/utf8"
)

// IDs are stable across ordering changes. ContentRevision is assigned by the
// server and includes semantic references, never the display scene number.
type ScriptBlock struct {
	ID              string   `json:"id"`
	Kind            string   `json:"kind"`
	Text            string   `json:"text"`
	SceneID         string   `json:"sceneId,omitempty"`
	SpeakerEntityID string   `json:"speakerEntityId,omitempty"`
	CueBlockID      string   `json:"cueBlockId,omitempty"`
	ContentRevision int64    `json:"contentRevision"`
	Lineage         []string `json:"lineage,omitempty"`
}
type ScriptScene struct {
	ID               string `json:"id"`
	HeadingBlockID   string `json:"headingBlockId"`
	Number           string `json:"number"`
	LocationEntityID string `json:"locationEntityId,omitempty"`
}
type ScriptAnchor struct {
	SourceScriptID       string `json:"sourceScriptId,omitempty"`
	SourceBranchID       string `json:"sourceBranchId,omitempty"`
	BlockSHA256          string `json:"blockSha256,omitempty"`
	BlockID              string `json:"blockId"`
	BlockContentRevision int64  `json:"blockContentRevision"`
	ScriptRevision       int64  `json:"scriptRevision"`
	Start                int    `json:"start"`
	End                  int    `json:"end"`
	OffsetUnit           string `json:"offsetUnit"`
	Quote                string `json:"quote"`
	SHA256               string `json:"sha256"`
}
type ScriptRequirement struct {
	ID          string       `json:"id"`
	Revision    int64        `json:"revision"`
	Text        string       `json:"text"`
	Anchor      ScriptAnchor `json:"anchor"`
	Disposition string       `json:"disposition"`
	Reason      string       `json:"reason,omitempty"`
}
type ScriptLink struct {
	ID             string `json:"id"`
	Revision       int64  `json:"revision"`
	RequirementID  string `json:"requirementId"`
	TargetEntityID string `json:"targetEntityId"`
	TargetTitle    string `json:"targetTitle"`
	TakeID         string `json:"takeId,omitempty"`
	Deleted        bool   `json:"deleted,omitempty"`
}
type ScriptConfirmation struct {
	ID                  string       `json:"id"`
	RequirementID       string       `json:"requirementId"`
	RequirementRevision int64        `json:"requirementRevision"`
	LinkID              string       `json:"linkId"`
	LinkRevision        int64        `json:"linkRevision"`
	Anchor              ScriptAnchor `json:"anchor"`
	TakeID              string       `json:"takeId"`
	AssetID             string       `json:"assetId"`
	SHA256              string       `json:"sha256"`
	AdoptedTakeID       string       `json:"adoptedTakeId"`
	ActorID             string       `json:"actorId"`
	Reason              string       `json:"reason"`
	NeedsReview         bool         `json:"needsReview,omitempty"`
}
type ScriptProposal struct {
	ID                  string       `json:"id"`
	RequirementID       string       `json:"requirementId"`
	RequirementRevision int64        `json:"requirementRevision"`
	Anchor              ScriptAnchor `json:"anchor"`
	Title               string       `json:"title"`
	Description         string       `json:"description"`
	DurationSeconds     float64      `json:"durationSeconds"`
	State               string       `json:"state"`
	TargetEntityID      string       `json:"targetEntityId"`
	LinkID              string       `json:"linkId"`
	AppliedCommandID    string       `json:"appliedCommandId,omitempty"`
}
type ScriptDocument struct {
	StoryState        *StoryState                `json:"storyState,omitempty"`
	SubjectReferences []ScriptSubjectReferenceV1 `json:"subjectReferences,omitempty"`
	SchemaVersion     int                        `json:"schemaVersion"`
	Blocks            []ScriptBlock              `json:"blocks"`
	Scenes            []ScriptScene              `json:"scenes"`
	Requirements      []ScriptRequirement        `json:"requirements"`
	Links             []ScriptLink               `json:"links"`
	Confirmations     []ScriptConfirmation       `json:"confirmations"`
	Proposals         []ScriptProposal           `json:"proposals"`
	RetiredBlockIDs   []string                   `json:"retiredBlockIds,omitempty"`
}
type ScriptOriginal struct {
	Source         *ScriptFileSource `json:"source,omitempty"`
	EntityRevision int64             `json:"entityRevision"`
	Content        string            `json:"content"`
	RichText       any               `json:"richText,omitempty"`
	SHA256         string            `json:"sha256"`
}

func ScriptHash(s string) string { v := sha256.Sum256([]byte(s)); return hex.EncodeToString(v[:]) }

// ScriptDocumentSHA256 identifies the canonical structured document, including
// its stable block identities and revisions. It is distinct from plain text SHA.
func ScriptDocumentSHA256(d ScriptDocument) string {
	raw, _ := json.Marshal(d)
	return ScriptHash(string(raw))
}
func ScriptText(d ScriptDocument) string {
	parts := make([]string, len(d.Blocks))
	for i, b := range d.Blocks {
		parts[i] = b.Text
	}
	return strings.Join(parts, "\n\n")
}
func ScriptBlockEqual(a, b ScriptBlock) bool {
	a.ContentRevision = 0
	b.ContentRevision = 0
	return reflect.DeepEqual(a, b)
}
func ScriptAnchorCurrent(d ScriptDocument, a ScriptAnchor) bool {
	for _, b := range d.Blocks {
		if b.ID == a.BlockID {
			r := []rune(b.Text)
			return b.ContentRevision == a.BlockContentRevision && (a.BlockSHA256 == "" || ScriptHash(b.Text) == a.BlockSHA256) && a.OffsetUnit == "unicode_scalar" && a.Start >= 0 && a.End > a.Start && a.End <= len(r) && string(r[a.Start:a.End]) == a.Quote && ScriptHash(a.Quote) == a.SHA256
		}
	}
	return false
}
func ValidateScript(d ScriptDocument) error {
	if e := ValidateStoryState(d.StoryState); e != nil {
		return e
	}
	if e := validateScriptSubjects(d); e != nil {
		return e
	}
	if d.SchemaVersion != 1 || len(d.Blocks) > 5000 || len(d.Scenes) > 1000 || len(d.Requirements) > 5000 || len(d.Links) > 10000 || len(d.Confirmations) > 20000 || len(d.Proposals) > 5000 || len(d.RetiredBlockIDs) > 20000 {
		return E("invalid_argument", "剧本结构或数量超出范围")
	}
	ids := map[string]bool{}
	add := func(id string) bool {
		if !ValidID(id) || ids[id] {
			return false
		}
		ids[id] = true
		return true
	}
	for _, s := range d.SubjectReferences {
		if !add(s.ID) {
			return E("invalid_argument", "主体关联身份与剧本内容身份重复")
		}
	}
	for _, id := range d.RetiredBlockIDs {
		if !add(id) {
			return E("invalid_argument", "已删除块身份不正确或被重复使用")
		}
	}
	blocks := map[string]ScriptBlock{}
	scenes := map[string]ScriptScene{}
	requirements := map[string]bool{}
	links := map[string]ScriptLink{}
	for _, s := range d.Scenes {
		if !add(s.ID) || strings.TrimSpace(s.Number) == "" || utf8.RuneCountInString(s.Number) > 30 {
			return E("invalid_argument", "场次身份或显示场号不正确")
		}
		scenes[s.ID] = s
	}
	for _, b := range d.Blocks {
		if !add(b.ID) || b.ContentRevision < 1 || utf8.RuneCountInString(b.Text) > 100000 || !utf8.ValidString(b.Text) || !scriptKind(b.Kind) {
			return E("invalid_argument", "剧本块身份、类型或正文不正确")
		}
		blocks[b.ID] = b
		if b.SceneID != "" {
			if _, ok := scenes[b.SceneID]; !ok {
				return E("invalid_argument", "剧本块引用了不存在的场次")
			}
		}
		if b.SpeakerEntityID != "" && !ValidID(b.SpeakerEntityID) {
			return E("invalid_argument", "角色引用无效")
		}
	}
	for _, s := range d.Scenes {
		b, ok := blocks[s.HeadingBlockID]
		if !ok || b.Kind != "scene" || b.SceneID != s.ID {
			return E("invalid_argument", "场次标题必须指向本场次的场次块")
		}
	}
	for _, b := range d.Blocks {
		if b.CueBlockID != "" {
			c, ok := blocks[b.CueBlockID]
			if !ok || c.Kind != "character" || c.SceneID != b.SceneID {
				return E("invalid_argument", "对白提示人物需引用同场次人物块")
			}
		}
		if b.Kind == "scene" {
			s, ok := scenes[b.SceneID]
			if !ok || s.HeadingBlockID != b.ID {
				return E("invalid_argument", "场次块须有对应的稳定场次身份")
			}
		}
	}
	for _, r := range d.Requirements {
		if !add(r.ID) || r.Revision < 1 || strings.TrimSpace(r.Text) == "" || utf8.RuneCountInString(r.Text) > 1000 || !(r.Disposition == "active" || r.Disposition == "intentionally_omitted" || r.Disposition == "retired") || r.Disposition != "active" && strings.TrimSpace(r.Reason) == "" {
			return E("invalid_argument", "覆盖要求或省略理由不正确")
		}
		if !ValidID(r.Anchor.BlockID) || r.Anchor.ScriptRevision < 1 || r.Anchor.BlockContentRevision < 1 || r.Anchor.OffsetUnit != "unicode_scalar" || r.Anchor.Start < 0 || r.Anchor.End <= r.Anchor.Start || utf8.RuneCountInString(r.Anchor.Quote) != r.Anchor.End-r.Anchor.Start || ScriptHash(r.Anchor.Quote) != r.Anchor.SHA256 {
			return E("invalid_argument", "原文锚点不正确")
		}
		requirements[r.ID] = true
	}
	for _, l := range d.Links {
		if !add(l.ID) || l.Revision < 1 || !requirements[l.RequirementID] || !ValidID(l.TargetEntityID) || l.TakeID != "" && !ValidID(l.TakeID) {
			return E("invalid_argument", "覆盖关联不正确")
		}
		links[l.ID] = l
	}
	for _, c := range d.Confirmations {
		l, ok := links[c.LinkID]
		if !add(c.ID) || !ok || l.RequirementID != c.RequirementID || !ValidID(c.TakeID) || !ValidID(c.AssetID) || c.RequirementRevision < 1 || c.LinkRevision < 1 || strings.TrimSpace(c.Reason) == "" {
			return E("invalid_argument", "人工覆盖证据不完整")
		}
	}
	for _, p := range d.Proposals {
		if !add(p.ID) || !requirements[p.RequirementID] || p.RequirementRevision < 1 || !ValidID(p.TargetEntityID) || !ValidID(p.LinkID) || strings.TrimSpace(p.Title) == "" || utf8.RuneCountInString(p.Title) > 200 || utf8.RuneCountInString(p.Description) > 10000 || p.DurationSeconds <= 0 || p.DurationSeconds > 3600 || !(p.State == "proposed" || p.State == "applied") {
			return E("invalid_argument", "补镜提案不正确")
		}
	}
	return nil
}
func scriptKind(k string) bool {
	switch k {
	case "scene", "action", "character", "dialogue", "parenthetical", "transition", "raw":
		return true
	}
	return false
}

// ParseScript preserves every source paragraph as raw by default. Fountain
// elements are recognized only when explicit and unambiguous; original input
// remains available separately, including CRLF and unsupported constructs.
func ParseScript(text string, fountain bool) ScriptDocument {
	d := ScriptDocument{SchemaVersion: 1, Blocks: []ScriptBlock{}, Scenes: []ScriptScene{}, Requirements: []ScriptRequirement{}, Links: []ScriptLink{}, Confirmations: []ScriptConfirmation{}, Proposals: []ScriptProposal{}}
	currentScene, cue := "", ""
	paragraphs := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n")
	for _, p := range paragraphs {
		if p == "" {
			continue
		}
		lines := strings.Split(p, "\n")
		kind := "raw"
		if fountain {
			first := strings.TrimSpace(lines[0])
			upper := strings.ToUpper(first)
			switch {
			case strings.HasPrefix(first, ".") && !strings.HasPrefix(first, ".."), strings.HasPrefix(upper, "INT. "), strings.HasPrefix(upper, "EXT. "), strings.HasPrefix(upper, "INT./EXT. "), strings.HasPrefix(upper, "I/E. "):
				kind = "scene"
			case strings.HasPrefix(first, "!"):
				kind = "action"
			case strings.HasPrefix(first, ">") && !strings.HasSuffix(first, "<"):
				kind = "transition"
			case strings.HasPrefix(first, "@") && len(lines) > 1:
				b := ScriptBlock{ID: ID(), Kind: "character", Text: strings.TrimPrefix(lines[0], "@"), SceneID: currentScene, ContentRevision: 1}
				d.Blocks = append(d.Blocks, b)
				cue = b.ID
				for _, line := range lines[1:] {
					k := "dialogue"
					if strings.HasPrefix(strings.TrimSpace(line), "(") && strings.HasSuffix(strings.TrimSpace(line), ")") {
						k = "parenthetical"
					}
					d.Blocks = append(d.Blocks, ScriptBlock{ID: ID(), Kind: k, Text: line, SceneID: currentScene, CueBlockID: cue, ContentRevision: 1})
				}
				continue
			}
		}
		b := ScriptBlock{ID: ID(), Kind: kind, Text: p, SceneID: currentScene, ContentRevision: 1}
		if kind == "scene" {
			currentScene = ID()
			b.SceneID = currentScene
			d.Scenes = append(d.Scenes, ScriptScene{ID: currentScene, HeadingBlockID: b.ID, Number: scriptNumber(len(d.Scenes) + 1)})
		}
		d.Blocks = append(d.Blocks, b)
	}
	return d
}
func scriptNumber(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

type ScriptCoverageState struct {
	RequirementID string `json:"requirementId"`
	Planning      string `json:"planning"`
	Material      string `json:"material"`
	Review        string `json:"review"`
	SourceCurrent bool   `json:"sourceCurrent"`
	BrokenLinks   int    `json:"brokenLinks"`
}

func ScriptCoverageStates(d ScriptDocument, entities, takes, assets []Row) []ScriptCoverageState {
	entityMap, takeMap, assetMap, adopted := map[string]Row{}, map[string]Row{}, map[string]Row{}, map[string]string{}
	for _, r := range entities {
		entityMap[String(r, "id")] = r
	}
	for _, r := range takes {
		takeMap[String(r, "id")] = r
		if r["selected"] == true {
			adopted[String(r, "entityId")] = String(r, "id")
		}
	}
	for _, r := range assets {
		assetMap[String(r, "id")] = r
	}
	out := []ScriptCoverageState{}
	for _, r := range d.Requirements {
		s := ScriptCoverageState{RequirementID: r.ID, Planning: "unplanned", Material: "none", Review: "unconfirmed", SourceCurrent: ScriptAnchorCurrent(d, r.Anchor)}
		hadEvidence, valid := false, false
		for _, l := range d.Links {
			if l.RequirementID != r.ID || l.Deleted {
				continue
			}
			target, ok := entityMap[l.TargetEntityID]
			if !ok || (target["type"] != "shot" && target["type"] != "panel") {
				s.BrokenLinks++
				continue
			}
			s.Planning = "linked"
			takeID := l.TakeID
			if takeID == "" {
				takeID = adopted[l.TargetEntityID]
			}
			t, ok := takeMap[takeID]
			if !ok || String(t, "entityId") != l.TargetEntityID {
				if takeID != "" {
					if s.Material != "available" {
						s.Material = "missing"
					}
				}
				continue
			}
			a, ok := assetMap[String(t, "assetId")]
			if !ok || String(a, "sha256") == "" {
				if s.Material != "available" {
					s.Material = "missing"
				}
				continue
			}
			s.Material = "available"
			for _, c := range d.Confirmations {
				if c.RequirementID != r.ID || c.LinkID != l.ID {
					continue
				}
				hadEvidence = true
				if !c.NeedsReview && s.SourceCurrent && r.Disposition == "active" && c.RequirementRevision == r.Revision && c.LinkRevision == l.Revision && c.TakeID == l.TakeID && c.AssetID == String(a, "id") && c.SHA256 == String(a, "sha256") && c.AdoptedTakeID == adopted[l.TargetEntityID] && reflect.DeepEqual(c.Anchor, r.Anchor) {
					valid = true
				}
			}
		}
		for _, c := range d.Confirmations {
			if c.RequirementID == r.ID {
				hadEvidence = true
			}
		}
		if valid {
			s.Review = "confirmed"
		} else if hadEvidence || !s.SourceCurrent {
			s.Review = "needs_review"
		}
		out = append(out, s)
	}
	return out
}
