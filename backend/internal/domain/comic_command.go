package domain

import (
	"encoding/json"
	"strings"
)

const ComicCommand = "comic.document.apply"

type ComicEditV1 struct {
	EntityID   string            `json:"entityId"`
	Create     *ComicCreateV1    `json:"create,omitempty"`
	Properties ComicPropertiesV1 `json:"properties"`
}
type ComicCreateV1 struct {
	Type        string  `json:"type"`
	Title       string  `json:"title"`
	BoardItemID string  `json:"boardItemId"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
}
type ComicRequestV1 struct {
	SchemaVersion         int           `json:"schemaVersion"`
	Edits                 []ComicEditV1 `json:"edits,omitempty"`
	UndoOriginalCommandID string        `json:"undoOriginalCommandId,omitempty"`
	Reason                string        `json:"reason"`
}
type ComicPayloadV1 struct {
	Request    ComicRequestV1 `json:"request"`
	PlanDigest string         `json:"planDigest"`
}
type ComicDependencyV1 struct {
	ResourceType string `json:"resourceType"`
	ResourceID   string `json:"resourceId"`
	Revision     int64  `json:"revision"`
	SHA256       string `json:"sha256"`
}
type ComicPlanV1 struct {
	SchemaVersion      int                 `json:"schemaVersion"`
	Kind               string              `json:"kind"`
	Command            Command             `json:"command"`
	Changes            []Change            `json:"changes"`
	Dependencies       []ComicDependencyV1 `json:"dependencies"`
	RequiredEditLeases []LeaseResource     `json:"requiredEditLeases"`
	Digest             string              `json:"digest"`
}

func DecodeComicPayload(raw []byte) (ComicPayloadV1, error) {
	var v ComicPayloadV1
	if e := json.Unmarshal(raw, &v); e != nil {
		return v, e
	}
	r := v.Request
	if r.SchemaVersion != 1 || !comicText(r.Reason, 400) || strings.TrimSpace(r.Reason) == "" || len(r.Edits) > 80 || ((len(r.Edits) == 0) == (r.UndoOriginalCommandID == "")) || v.PlanDigest != "" && !comicSHA.MatchString(v.PlanDigest) {
		return v, comicBad()
	}
	if r.UndoOriginalCommandID != "" && !ValidProjectRecipeID(r.UndoOriginalCommandID) {
		return v, comicBad()
	}
	seen := map[string]bool{}
	for _, e := range r.Edits {
		if !ValidProjectRecipeID(e.EntityID) || seen[e.EntityID] {
			return v, comicBad()
		}
		seen[e.EntityID] = true
		if c := e.Create; c != nil {
			if !ValidProjectRecipeID(c.BoardItemID) || seen[c.BoardItemID] || strings.TrimSpace(c.Title) == "" || !comicText(c.Title, 200) || !comicNum(c.X, -1e6, 1e6) || !comicNum(c.Y, -1e6, 1e6) || e.Properties.Validate(c.Type) != nil {
				return v, comicBad()
			}
			seen[c.BoardItemID] = true
		}
	}
	return v, nil
}
func CanonicalComicPayload(raw []byte) (json.RawMessage, error) {
	v, e := DecodeComicPayload(raw)
	if e != nil {
		return nil, e
	}
	return json.Marshal(v)
}
func (v *ComicPayloadV1) UnmarshalJSON(raw []byte) error {
	type plain ComicPayloadV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"request", "planDigest"}); e != nil {
		return e
	}
	*v = ComicPayloadV1(x)
	return nil
}
func (v *ComicRequestV1) UnmarshalJSON(raw []byte) error {
	type plain ComicRequestV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"schemaVersion", "reason"}); e != nil {
		return e
	}
	*v = ComicRequestV1(x)
	return nil
}
func (v *ComicEditV1) UnmarshalJSON(raw []byte) error {
	type plain ComicEditV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"entityId", "properties"}); e != nil {
		return e
	}
	*v = ComicEditV1(x)
	return nil
}
func (v *ComicCreateV1) UnmarshalJSON(raw []byte) error {
	type plain ComicCreateV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"type", "title", "boardItemId", "x", "y"}); e != nil {
		return e
	}
	*v = ComicCreateV1(x)
	return nil
}
