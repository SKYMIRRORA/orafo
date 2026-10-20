package domain

import (
	"encoding/json"
	"math/big"
	"sort"
	"strings"
)

type SeriesScopeV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	ActorID     string `json:"actorId"`
}
type SeriesAssetPinV1 struct {
	AssetID   string `json:"assetId"`
	ProjectID string `json:"projectId"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	MIMEType  string `json:"mimeType"`
	Name      string `json:"name"`
}

// Filled only by the server's authorized file reader and actual media probe.
// No duration, waveform or dimensions supplied by a browser are evidence.
type SeriesAssetProofV1 struct {
	AssetSHA256 string         `json:"assetSHA256"`
	Size        int64          `json:"size"`
	Streams     []RenderStream `json:"streams"`
	Image       *RenderImage   `json:"image,omitempty"`
}
type SeriesFrozenAssetV1 struct {
	Pin   SeriesAssetPinV1   `json:"pin"`
	Proof SeriesAssetProofV1 `json:"proof"`
}
type SeriesFontProofV1 struct {
	FontID string `json:"fontId"`
	SHA256 string `json:"sha256"`
}
type SeriesProgramSnapshotV1 struct {
	RenderID       string       `json:"renderId"`
	SchemaVersion  int          `json:"schemaVersion"`
	PlanDigest     string       `json:"planDigest"`
	SnapshotDigest string       `json:"snapshotDigest"`
	AssetID        string       `json:"assetId"`
	Output         RenderOutput `json:"output"`
	// Exactly the old render's editable graph, never the current project graph.
	Editable Snapshot `json:"editable"`
}
type SeriesDesignSnapshotV1 struct {
	EntityID       string                 `json:"entityId"`
	Revision       int64                  `json:"revision"`
	Title          string                 `json:"title"`
	Properties     SeriesDesignDocumentV1 `json:"properties"`
	DocumentSHA256 string                 `json:"documentSHA256"`
}
type SeriesFrozenMasterV1 struct {
	SchemaVersion   int                         `json:"schemaVersion"`
	Kind            string                      `json:"kind"`
	Scope           SeriesScopeV1               `json:"scope"`
	Selection       SeriesMasterSelectionV1     `json:"selection"`
	Assets          []SeriesFrozenAssetV1       `json:"assets"`
	Fonts           []SeriesFontProofV1         `json:"fonts"`
	Program         *SeriesProgramSnapshotV1    `json:"program,omitempty"`
	Design          *SeriesDesignSnapshotV1     `json:"design,omitempty"`
	MediaTranscript *SeriesTranscriptSnapshotV1 `json:"mediaTranscript,omitempty"`
}

func (v SeriesScopeV1) Validate() error {
	for _, id := range []string{v.WorkspaceID, v.ProjectID, v.BranchID, v.ActorID} {
		if !ValidProjectRecipeID(id) {
			return seriesInvalid("制作范围不完整")
		}
	}
	return nil
}
func (v SeriesFrozenAssetV1) Validate(project string) error {
	a, p := v.Pin, v.Proof
	if !ValidProjectRecipeID(a.AssetID) || a.ProjectID != project || !ValidSHA256(a.SHA256) || a.Size < 1 || a.Size > 1<<30 || p.AssetSHA256 != a.SHA256 || p.Size != a.Size || p.Streams == nil {
		return seriesInvalid("固定原件字节与实际媒体证明不一致")
	}
	if strings.HasPrefix(a.MIMEType, "image/") {
		if p.Image == nil || !p.Image.Static || p.Image.Width < 1 || p.Image.Height < 1 || p.Image.Orientation != 1 || (a.MIMEType != "image/png" && a.MIMEType != "image/jpeg") {
			return seriesInvalid("原图必须有实际静态图片证明")
		}
	} else if strings.HasPrefix(a.MIMEType, "video/") || strings.HasPrefix(a.MIMEType, "audio/") {
		if p.Image != nil || len(p.Streams) == 0 {
			return seriesInvalid("原媒体缺少实际轨道")
		}
	} else {
		return seriesInvalid("本次原件媒体类型不受支持")
	}
	seen := map[int]bool{}
	for _, s := range p.Streams {
		if seen[s.Index] || s.Index < 0 || (s.Type != "audio" && s.Type != "video") || s.Timebase.Numerator <= 0 || s.Timebase.Denominator <= 0 || (p.Image == nil && s.DurationPTS <= 0) || (p.Image != nil && (s.Type != "video" || s.Width != p.Image.Width || s.Height != p.Image.Height)) {
			return seriesInvalid("原媒体轨道证明不完整")
		}
		seen[s.Index] = true
		if s.Type == "video" && (s.Width < 1 || s.Height < 1) || s.Type == "audio" && (s.SampleRate < 1 || s.Channels < 1) {
			return seriesInvalid("原媒体轨道尺寸或声音信息不完整")
		}
	}
	return nil
}

// Media range is relative to the start of the decoded stream. The proof keeps
// the original PTS/timebase; conversion never rounds an unavailable tail up.
func SeriesStreamCoversRangeV1(s RenderStream, r SeriesTimeRangeV1) bool {
	if seriesSourceRange(r) != nil || s.DurationPTS <= 0 || s.Timebase.Numerator <= 0 || s.Timebase.Denominator <= 0 {
		return false
	}
	n := new(big.Int).Mul(big.NewInt(s.DurationPTS), big.NewInt(s.Timebase.Numerator))
	n.Mul(n, big.NewInt(1000))
	end := new(big.Int).Mul(big.NewInt(r.EndTick), big.NewInt(s.Timebase.Denominator))
	return n.Cmp(end) >= 0
}
func SeriesMasterDigestV1(v SeriesFrozenMasterV1) (string, error) {
	if v.SchemaVersion != 1 || v.Kind != "series-adaptation-master" {
		return "", seriesInvalid("固定主作品版本不完整")
	}
	if e := v.Scope.Validate(); e != nil {
		return "", e
	}
	if e := v.Selection.Validate(); e != nil {
		return "", e
	}
	if v.Selection.Kind != "media" && v.MediaTranscript != nil {
		return "", seriesInvalid("只有所选原媒体可以绑定原转录")
	}
	if v.Assets == nil || len(v.Assets) > 128 {
		return "", seriesInvalid("固定原件清单不完整或过多")
	}
	if v.Fonts == nil || len(v.Fonts) > 16 {
		return "", seriesInvalid("原字体证明不完整")
	}
	fontMap := map[string]bool{}
	previousFont := ""
	for _, f := range v.Fonts {
		if f.FontID <= previousFont || !ValidSHA256(f.SHA256) {
			return "", seriesInvalid("原字体身份或字节摘要无效")
		}
		previousFont = f.FontID
		fontMap[f.FontID] = true
	}
	byID := map[string]SeriesFrozenAssetV1{}
	prior := ""
	for _, a := range v.Assets {
		if a.Pin.AssetID <= prior {
			return "", seriesInvalid("固定原件必须唯一并有稳定次序")
		}
		prior = a.Pin.AssetID
		if e := a.Validate(v.Scope.ProjectID); e != nil {
			return "", e
		}
		byID[a.Pin.AssetID] = a
	}
	var rangeToCheck *SeriesTimeRangeV1
	var mediaID string
	switch v.Selection.Kind {
	case "media":
		if v.Program != nil || v.Design != nil || len(v.Assets) != 1 || len(v.Fonts) != 0 {
			return "", seriesInvalid("固定媒体联合不一致")
		}
		m := v.Selection.Media
		if _, e := SeriesMediaTextUnitsV1(*m, v.MediaTranscript); e != nil {
			return "", e
		}
		a, ok := byID[m.AssetID]
		if !ok || a.Pin.SHA256 != m.SHA256 {
			return "", seriesInvalid("所选原资产不在固定清单")
		}
		rangeToCheck = &m.Range
		mediaID = m.AssetID
	case "program":
		p, s := v.Program, v.Selection.Program
		if p == nil || v.Design != nil || p.RenderID != s.RenderID || p.PlanDigest != s.PlanDigest || !ValidSHA256(p.PlanDigest) || !ValidSHA256(p.SnapshotDigest) || p.SchemaVersion < 2 || p.SchemaVersion > 5 || p.Editable.Project.ID != v.Scope.ProjectID || p.Editable.Project.WorkspaceID != v.Scope.WorkspaceID || p.Editable.Project.BranchID != v.Scope.BranchID || p.Output.Mode != "final" || p.Output.Width < 1 || p.Output.Height < 1 {
			return "", seriesInvalid("固定成片与编辑源证明不一致")
		}
		if _, ok := byID[p.AssetID]; !ok {
			return "", seriesInvalid("缺少原成片的实际文件证明")
		}
		rangeToCheck = &s.Range
		mediaID = p.AssetID
		for _, a := range p.Editable.Assets {
			pin, ok := byID[String(a, "id")]
			if !ok || pin.Pin.SHA256 != String(a, "sha256") || pin.Pin.Size != int64(Number(a, "size")) {
				return "", seriesInvalid("编辑源依赖没有完整原件证明")
			}
		}
	case "design":
		d, s := v.Design, v.Selection.Design
		if d == nil || v.Program != nil || d.EntityID != s.EntityID || d.Revision != s.Revision || d.DocumentSHA256 != s.DocumentSHA256 {
			return "", seriesInvalid("固定设计版本不一致")
		}
		if e := d.Properties.Validate(); e != nil {
			return "", e
		}
		raw, e := json.Marshal(d.Properties)
		if e != nil || ScriptHash(string(raw)) != d.DocumentSHA256 {
			return "", seriesInvalid("原图层摘要不一致")
		}
		wanted := map[string]bool{}
		wantedFonts := map[string]bool{}
		for _, l := range d.Properties.Elements {
			if l.Type == "image" {
				wanted[l.AssetID] = true
				if a, ok := byID[l.AssetID]; !ok || a.Proof.Image == nil {
					return "", seriesInvalid("原图层缺少实际图片")
				}
			}
			if l.Type == "text" {
				wantedFonts[l.FontFamily] = true
				if !fontMap[l.FontFamily] {
					return "", seriesInvalid("原文字缺少实际字体")
				}
			}
		}
		if len(wanted) != len(byID) || len(wantedFonts) != len(fontMap) {
			return "", seriesInvalid("固定清单包含无关图片或字体")
		}
	}
	if rangeToCheck != nil {
		a := byID[mediaID]
		video := false
		for _, s := range a.Proof.Streams {
			if s.Type == "video" && SeriesStreamCoversRangeV1(s, *rangeToCheck) {
				video = true
				if v.Program != nil && (s.Width != v.Program.Output.Width || s.Height != v.Program.Output.Height) {
					return "", seriesInvalid("原成片实际尺寸与计划不同")
				}
			}
		}
		if !video {
			return "", seriesInvalid("实际原片未完整覆盖所选时间范围")
		}
	}
	raw, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	return ScriptHash(string(raw)), nil
}
func SortSeriesAssetsV1(v []SeriesFrozenAssetV1) {
	sort.Slice(v, func(i, j int) bool { return v[i].Pin.AssetID < v[j].Pin.AssetID })
}
