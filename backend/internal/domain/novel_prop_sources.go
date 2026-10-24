package domain

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"
)

type NovelPropScope struct {
	ProjectID string `json:"projectId"`
	BranchID  string `json:"branchId"`
	ScriptID  string `json:"scriptId"`
}

type NovelPropEvidence struct {
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	Quote string `json:"quote"`
}

// This is a versioned provenance pointer. It is not a second canon document or
// evidence that the server has semantically reviewed the quoted original.
type NovelPropSource struct {
	Scope           NovelPropScope      `json:"scope"`
	SourceHash      string              `json:"sourceHash"`
	ChapterRevision int64               `json:"chapterRevision"`
	CanonHash       string              `json:"canonHash"`
	CanonEntityID   string              `json:"canonEntityId"`
	Evidence        []NovelPropEvidence `json:"evidence"`
	BasisRevisions  map[string]int64    `json:"basisRevisions,omitempty"`
}

func ParseNovelPropSources(value any) ([]NovelPropSource, error) {
	bad := func() ([]NovelPropSource, error) {
		return nil, E("invalid_argument", "小说道具来源需要完整身份、版本、原文锚点与资料版本")
	}
	raw, err := json.Marshal(value)
	if err != nil || len(raw) == 0 || len(raw) > 2<<20 || raw[0] != '[' {
		return bad()
	}
	var sources []NovelPropSource
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&sources) != nil || d.Decode(new(any)) != io.EOF || len(sources) > 64 {
		return bad()
	}
	for _, source := range sources {
		if !ValidProjectRecipeID(source.Scope.ProjectID) || !ValidProjectRecipeID(source.Scope.BranchID) || !ValidProjectRecipeID(source.Scope.ScriptID) || !ValidSHA256(source.SourceHash) || !ValidSHA256(source.CanonHash) || source.ChapterRevision < 1 || source.ChapterRevision > 9007199254740991 || strings.TrimSpace(source.CanonEntityID) != source.CanonEntityID || source.CanonEntityID == "" || utf8.RuneCountInString(source.CanonEntityID) > 300 || len(source.Evidence) == 0 {
			return bad()
		}
		for _, proof := range source.Evidence {
			if proof.Start < 0 || proof.End <= proof.Start || proof.End > 9007199254740991 || proof.Quote == "" || utf8.RuneCountInString(proof.Quote) > 1200 {
				return bad()
			}
		}
		if len(source.BasisRevisions) > 3 {
			return bad()
		}
		for id, revision := range source.BasisRevisions {
			if !ValidProjectRecipeID(id) || revision < 1 || revision > 9007199254740991 {
				return bad()
			}
		}
	}
	return sources, nil
}
