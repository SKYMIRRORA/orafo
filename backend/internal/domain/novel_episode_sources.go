package domain

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"unicode/utf8"
)

const NovelEpisodeLinkCommand = "novel.episode.link"
const NovelEpisodePropReuseCommand = "novel.episode.prop.reuse"

type NovelEpisodeLinkInput struct {
	ID              string `json:"id"`
	ParentProjectID string `json:"parentProjectId"`
	ParentBranchID  string `json:"parentBranchId"`
	ParentScriptID  string `json:"parentScriptId"`
	HandoffNoteID   string `json:"handoffNoteId"`
}
type NovelEpisodePropReuseInput struct {
	ID             string  `json:"id"`
	EntityID       string  `json:"entityId"`
	LinkID         string  `json:"linkId"`
	SourceEntityID string  `json:"sourceEntityId"`
	SourceTakeID   string  `json:"sourceTakeId"`
	AssetID        string  `json:"assetId"`
	SHA256         string  `json:"sha256"`
	Label          string  `json:"label,omitempty"`
	X              float64 `json:"x,omitempty"`
	Y              float64 `json:"y,omitempty"`
}

func DecodeNovelEpisodeCommand(kind string, raw json.RawMessage) (json.RawMessage, error) {
	bad := func() (json.RawMessage, error) {
		return nil, E("invalid_argument", "分集来源需要明确的原交接、道具和原件身份")
	}
	decode := func(v any) bool {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		return d.Decode(v) == nil && d.Decode(new(any)) == io.EOF
	}
	if kind == NovelEpisodeLinkCommand {
		var in NovelEpisodeLinkInput
		if !decode(&in) {
			return bad()
		}
		for _, id := range []string{in.ID, in.ParentProjectID, in.ParentBranchID, in.ParentScriptID, in.HandoffNoteID} {
			if !ValidProjectRecipeID(id) {
				return bad()
			}
		}
		return json.Marshal(in)
	}
	if kind == NovelEpisodePropReuseCommand {
		var in NovelEpisodePropReuseInput
		if !decode(&in) {
			return bad()
		}
		for _, id := range []string{in.ID, in.EntityID, in.LinkID, in.SourceEntityID, in.SourceTakeID, in.AssetID} {
			if !ValidProjectRecipeID(id) {
				return bad()
			}
		}
		if !ValidSHA256(in.SHA256) || utf8.RuneCountInString(in.Label) > 300 || math.IsNaN(in.X) || math.IsNaN(in.Y) || math.IsInf(in.X, 0) || math.IsInf(in.Y, 0) || math.Abs(in.X) > 1000000 || math.Abs(in.Y) > 1000000 {
			return bad()
		}
		return json.Marshal(in)
	}
	return bad()
}
