package domain

import (
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"strings"
)

const ComicMethodProfileV1 = "comic-structure-v1"
const ComicMethodRefV1 = "orafo.comic-structure@0.1.0"

// This limited contract creates editable structure, never completed drawings.
type ComicMethodExecutionV1 struct {
	SchemaVersion int    `json:"schemaVersion"`
	Adapter       string `json:"adapter"`
	PackageSHA256 string `json:"packageSHA256"`
}

func (v ComicMethodExecutionV1) Validate() error {
	if v.SchemaVersion != 1 || v.Adapter != ComicMethodProfileV1 || !ValidSHA256(v.PackageSHA256) {
		return E("comic_method_invalid", "漫画结构执行合同无效")
	}
	return nil
}

type ComicMethodSourceSelectionV1 struct {
	Kind          string `json:"kind"`
	EntityID      string `json:"entityId"`
	ResourceID    string `json:"resourceId"`
	Revision      int64  `json:"revision"`
	ContentSHA256 string `json:"contentSHA256"`
}
type ComicMethodSourceV1 struct {
	Selection      ComicMethodSourceSelectionV1 `json:"selection"`
	EntityRevision int64                        `json:"entityRevision"`
	Title          string                       `json:"title"`
	Text           string                       `json:"text"`
	Blocks         []ScriptBlock                `json:"blocks"`
	Digest         string                       `json:"digest"`
}
type ComicMethodInputV1 struct {
	Source             ComicMethodSourceSelectionV1 `json:"source"`
	Goal               string                       `json:"goal"`
	PageWidth          int                          `json:"pageWidth"`
	PageHeight         int                          `json:"pageHeight"`
	ReadingDirection   string                       `json:"readingDirection"`
	FontSize           int                          `json:"fontSize"`
	MaxOutputTokens    int                          `json:"maxOutputTokens"`
	MaxDurationSeconds int                          `json:"maxDurationSeconds"`
}

func (v ComicMethodSourceSelectionV1) Validate() error {
	if !ValidID(v.EntityID) || !ValidID(v.ResourceID) || v.Revision < 1 || !ValidSHA256(v.ContentSHA256) || (v.Kind != "entity-content" && v.Kind != "script-document") || v.Kind == "entity-content" && v.EntityID != v.ResourceID {
		return E("comic_source_invalid", "需要固定实际文稿身份、修订与内容摘要")
	}
	return nil
}
func (v ComicMethodInputV1) Validate() error {
	if e := v.Source.Validate(); e != nil {
		return e
	}
	if strings.TrimSpace(v.Goal) == "" || !comicText(v.Goal, 2000) || v.PageWidth < 640 || v.PageWidth > 4096 || v.PageHeight < 960 || v.PageHeight > 4096 || (v.ReadingDirection != "ltr" && v.ReadingDirection != "rtl" && v.ReadingDirection != "vertical") || v.FontSize < 16 || v.FontSize > 48 || v.MaxOutputTokens < 1024 || v.MaxOutputTokens > 16384 || v.MaxDurationSeconds < 60 || v.MaxDurationSeconds > 14400 {
		return E("comic_method_invalid", "需要明确一页六格的目标、页面、字号与有限预算")
	}
	return nil
}

type ComicMethodTextV1 struct {
	Role string `json:"role"`
	Text string `json:"text"`
}
type ComicMethodPanelV1 struct {
	Key          string              `json:"key"`
	Title        string              `json:"title"`
	Narrative    string              `json:"narrative"`
	VisualAction string              `json:"visualAction"`
	Texts        []ComicMethodTextV1 `json:"texts"`
}
type ComicMethodProposalV1 struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Title         string               `json:"title"`
	Panels        []ComicMethodPanelV1 `json:"panels"`
}

func (v ComicMethodProposalV1) Validate() error {
	if v.SchemaVersion != 1 || strings.TrimSpace(v.Title) == "" || !comicText(v.Title, 120) || len(v.Panels) != 6 {
		return E("comic_proposal_invalid", "提案必须完整包含一页六格，不能截断或冒充已绘制")
	}
	for i, p := range v.Panels {
		if p.Key != fmt.Sprintf("p%d", i+1) || strings.TrimSpace(p.Title) == "" || !comicText(p.Title, 120) || strings.TrimSpace(p.Narrative) == "" || !comicText(p.Narrative, 1000) || strings.TrimSpace(p.VisualAction) == "" || !comicText(p.VisualAction, 2000) || p.Texts == nil || len(p.Texts) > 3 {
			return E("comic_proposal_invalid", "六格顺序、叙事或视觉动作无效")
		}
		for _, t := range p.Texts {
			if (t.Role != "dialogue" && t.Role != "narration" && t.Role != "sound-effect") || strings.TrimSpace(t.Text) == "" || !comicText(t.Text, 400) {
				return E("comic_proposal_invalid", "格中文字需明确类型及完整有限正文")
			}
		}
	}
	return nil
}
func ComicMethodID(id, label string) string {
	return uuid.NewSHA1(uuid.MustParse(id), []byte("comic-structure-v1:"+label)).String()
}
func ComicMethodHash(v any) string { b, _ := json.Marshal(v); return ScriptHash(string(b)) }

// No image layer or approved flag is synthesized. Every text remains a layer.
func CompileComicMethodDocumentV1(invocation string, in ComicMethodInputV1, proposal ComicMethodProposalV1, x float64) (ComicRequestV1, error) {
	out := ComicRequestV1{SchemaVersion: 1, Edits: []ComicEditV1{}, Reason: "作者核对六格结构后采用；画面尚待制作"}
	if !ValidID(invocation) || in.Validate() != nil || proposal.Validate() != nil || !comicNum(x, -1e6, 1e6) {
		return out, E("comic_method_invalid", "原结构与页面参数无效")
	}
	id := func(s string) string { return ComicMethodID(invocation, s) }
	book, page := id("book"), id("page")
	doc := func(role string) ComicDocumentV1 {
		return ComicDocumentV1{SchemaVersion: 1, Role: role, PartRevisions: map[string]int64{}}
	}
	bp := ComicPropertiesV1{Comic: doc("book")}
	bp.Comic.Book = &ComicBookV1{Format: "page", PageOrder: []string{page}, ReadingDirection: in.ReadingDirection, MinimumFontPx: float64(in.FontSize), SafeInsetPx: 24}
	out.Edits = append(out.Edits, ComicEditV1{EntityID: book, Create: &ComicCreateV1{Type: "sequence", Title: proposal.Title, BoardItemID: id("board:book"), X: x, Y: 0}, Properties: bp})
	pp := ComicPropertiesV1{Width: in.PageWidth, Height: in.PageHeight, Background: "#ffffff", Elements: []ComicLayerV1{}, Comic: doc("page")}
	pp.Comic.Page = &ComicPageV1{BookEntityID: book, ReadingOrder: []string{}}
	width, height := float64(in.PageWidth-72)/2, float64(in.PageHeight-96)/3
	for i, p := range proposal.Panels {
		panel, placement := id("panel:"+p.Key), id("placement:"+p.Key)
		col, row := i%2, i/2
		if in.ReadingDirection == "rtl" {
			col = 1 - col
		}
		if in.ReadingDirection == "vertical" {
			col, row = i/3, i%3
		}
		pp.Elements = append(pp.Elements, ComicLayerV1{ID: placement, Type: "panel", X: 24 + float64(col)*(width+24), Y: 24 + float64(row)*(height+24), Width: width, Height: height, Opacity: 1, Placement: &ComicPlacementV1{SourceEntityID: panel, ClipToFrame: true, Fit: "contain", BorderColor: "#000000", BorderWidth: 2}})
		pp.Comic.Page.ReadingOrder = append(pp.Comic.Page.ReadingOrder, placement)
		panelProps := ComicPropertiesV1{Width: int(width), Height: int(height), Background: "transparent", Elements: []ComicLayerV1{}, Comic: doc("panel")}
		panelProps.Comic.Panel = &ComicPanelV1{VisualAction: p.VisualAction, Anchors: []ComicAnchorV1{}}
		for j, t := range p.Texts {
			panelProps.Elements = append(panelProps.Elements, ComicLayerV1{ID: id(fmt.Sprintf("text:%s:%d", p.Key, j)), Type: "text", X: 16, Y: 16 + float64(j)*(height-32)/3, Width: width - 32, Height: (height - 32) / 3, Opacity: 1, Text: t.Text, FontFamily: "Noto Sans CJK SC", FontSize: float64(in.FontSize), FontWeight: 400, LineHeight: 1.4, Color: "#000000", ComicRole: t.Role})
		}
		out.Edits = append(out.Edits, ComicEditV1{EntityID: panel, Create: &ComicCreateV1{Type: "panel", Title: p.Title, BoardItemID: id("board:" + p.Key), X: x + 696 + float64(i%3)*348, Y: float64(i/3) * 288}, Properties: panelProps})
	}
	out.Edits = append(out.Edits, ComicEditV1{EntityID: page, Create: &ComicCreateV1{Type: "design", Title: proposal.Title + " · 第1页", BoardItemID: id("board:page"), X: x + 348, Y: 0}, Properties: pp})
	for _, e := range out.Edits {
		if err := e.Properties.Validate(e.Create.Type); err != nil {
			return out, err
		}
	}
	return out, nil
}
func (v *ComicMethodExecutionV1) UnmarshalJSON(b []byte) error {
	type p ComicMethodExecutionV1
	return StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "adapter", "packageSHA256"})
}
func (v *ComicMethodSourceSelectionV1) UnmarshalJSON(b []byte) error {
	type p ComicMethodSourceSelectionV1
	return StrictFilmJSON(b, (*p)(v), []string{"kind", "entityId", "resourceId", "revision", "contentSHA256"})
}
func (v *ComicMethodInputV1) UnmarshalJSON(b []byte) error {
	type p ComicMethodInputV1
	return StrictFilmJSON(b, (*p)(v), []string{"source", "goal", "pageWidth", "pageHeight", "readingDirection", "fontSize", "maxOutputTokens", "maxDurationSeconds"})
}
func (v *ComicMethodProposalV1) UnmarshalJSON(b []byte) error {
	type p ComicMethodProposalV1
	return StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "title", "panels"})
}
func (v *ComicMethodPanelV1) UnmarshalJSON(b []byte) error {
	type p ComicMethodPanelV1
	return StrictFilmJSON(b, (*p)(v), []string{"key", "title", "narrative", "visualAction", "texts"})
}
func (v *ComicMethodTextV1) UnmarshalJSON(b []byte) error {
	type p ComicMethodTextV1
	return StrictFilmJSON(b, (*p)(v), []string{"role", "text"})
}
