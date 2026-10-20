package harness

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/artboard"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type InterviewCoverRequestV1 struct {
	SchemaVersion int    `json:"schemaVersion"`
	InvocationID  string `json:"invocationId"`
	BranchID      string `json:"branchId"`
	OperationID   string `json:"operationId"`
}

func (v *InterviewCoverRequestV1) UnmarshalJSON(raw []byte) error {
	type p InterviewCoverRequestV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"schemaVersion", "invocationId", "branchId", "operationId"})
}
func (v InterviewCoverRequestV1) Validate() error {
	if v.SchemaVersion != 1 || !domain.ValidProjectRecipeID(v.InvocationID) || !domain.ValidProjectRecipeID(v.BranchID) || !domain.ValidProjectRecipeID(v.OperationID) {
		return domain.E("interview_cover_invalid", "封面制作需要保留完整原动作身份")
	}
	return nil
}

type InterviewCoverPlanV1 struct {
	SchemaVersion   int                         `json:"schemaVersion"`
	Kind            string                      `json:"kind"`
	Request         InterviewCoverRequestV1     `json:"request"`
	Scope           data.InterviewMethodScopeV1 `json:"scope"`
	MethodRevision  int64                       `json:"methodRevision"`
	ProgramBranchID string                      `json:"programBranchId"`
	DesignID        string                      `json:"designId"`
	DesignRevision  int64                       `json:"designRevision"`
	DesignDigest    string                      `json:"designDigest"`
	SourceDigest    string                      `json:"sourceDigest"`
	AdoptionDigest  string                      `json:"adoptionDigest"`
	Profile         artboard.Profile            `json:"profile"`
	Render          artboard.Request            `json:"render"`
	Digest          string                      `json:"digest"`
}

func (v *InterviewCoverPlanV1) UnmarshalJSON(raw []byte) error {
	type p InterviewCoverPlanV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"schemaVersion", "kind", "request", "scope", "methodRevision", "programBranchId", "designId", "designRevision", "designDigest", "sourceDigest", "adoptionDigest", "profile", "render", "digest"})
}
func InterviewCoverPlanDigest(v InterviewCoverPlanV1) string {
	v.Digest = ""
	return domain.InterviewMethodHash(v)
}
func (v InterviewCoverPlanV1) Validate() error {
	if v.SchemaVersion != 1 || v.Kind != "interview-cover-preview" || v.Request.Validate() != nil || v.Digest != InterviewCoverPlanDigest(v) || v.MethodRevision < 1 || v.DesignRevision < 1 || v.Scope.BranchID != v.Request.BranchID || v.DesignID != domain.InterviewMethodID(v.Request.InvocationID, "program-cover") || v.ProgramBranchID != domain.InterviewMethodID(v.Request.InvocationID, "program-branch") || v.Render.RenderID != domain.InterviewMethodID(v.Request.OperationID, "cover-render") || v.Render.ProfileDigest != v.Profile.Digest || v.Render.SchemaVersion != 1 {
		return domain.E("interview_cover_invalid", "封面完整预览无法核验")
	}
	for _, h := range []string{v.DesignDigest, v.SourceDigest, v.AdoptionDigest, v.Profile.Digest, v.Profile.ModuleSHA256} {
		if !domain.ValidSHA256(h) {
			return domain.E("interview_cover_invalid", "封面原始资料摘要缺失")
		}
	}
	return nil
}

// Compiler inputs are original saved domain rows and a server-fixed Canvas
// profile. HTTP callers cannot pass their own image paths, bytes or fonts.
func PreviewInterviewCoverTx(ctx context.Context, tx pgx.Tx, p data.Principal, project string, in InterviewCoverRequestV1, profile artboard.Profile, newWork bool) (out InterviewCoverPlanV1, e error) {
	if e = in.Validate(); e != nil {
		return
	}
	seq, e := data.InterviewMethodSequenceTx(ctx, tx, p, project, in.BranchID, in.InvocationID, "program", newWork)
	if e != nil {
		return out, e
	}
	if profile.SchemaVersion != 1 || profile.RendererVersion != "orafo-artboard-canvas-v1" || !domain.ValidSHA256(profile.Digest) || !domain.ValidSHA256(profile.ModuleSHA256) || len(profile.Fonts) != 2 {
		return out, domain.E("interview_cover_unavailable", "固定画板渲染环境尚不可核对")
	}
	id := domain.InterviewMethodID(in.InvocationID, "program-cover")
	var revision int64
	var raw []byte
	if e = tx.QueryRow(ctx, `SELECT revision,properties FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND type='design' FOR SHARE`, id, p.WorkspaceID, project, seq.BranchID).Scan(&revision, &raw); e != nil {
		return
	}
	var props domain.Row
	if e = json.Unmarshal(raw, &props); e != nil {
		return
	}
	if e = domain.ValidateEntityProperties("design", props); e != nil {
		return
	}
	board, e := interviewCoverBoard(props, profile, in.InvocationID)
	if e != nil {
		return out, e
	}
	render := artboard.Request{SchemaVersion: 1, RenderID: domain.InterviewMethodID(in.OperationID, "cover-render"), ProfileDigest: profile.Digest, Board: board, Images: []artboard.Image{}, Fonts: []artboard.FontSelection{}, ProtectedImages: []artboard.ProtectedImage{}}
	used := map[string]bool{}
	for _, l := range board.Elements {
		if l.Type == "text" && !used[l.FontID] {
			for _, f := range profile.Fonts {
				if f.ID == l.FontID {
					render.Fonts = append(render.Fonts, artboard.FontSelection{FontID: f.ID, SHA256: f.SHA256})
					used[f.ID] = true
				}
			}
			if !used[l.FontID] {
				return out, domain.E("interview_cover_invalid", "保存设计使用了未固定字体")
			}
		}
	}
	out = InterviewCoverPlanV1{SchemaVersion: 1, Kind: "interview-cover-preview", Request: in, Scope: seq.Scope, MethodRevision: seq.MethodRevision, ProgramBranchID: seq.BranchID, DesignID: id, DesignRevision: revision, DesignDigest: domain.InterviewMethodHash(props), SourceDigest: seq.SourceDigest, AdoptionDigest: seq.OriginalAdoptionDigest, Profile: profile, Render: render}
	out.Digest = InterviewCoverPlanDigest(out)
	return out, out.Validate()
}
func interviewCoverBoard(props domain.Row, profile artboard.Profile, inv string) (out artboard.Board, e error) {
	bad := func() (artboard.Board, error) {
		return out, domain.E("interview_cover_invalid", "封面需保留三个可读文字层、明确颜色、固定字体和完整画幅")
	}
	if domain.Number(props, "width") != 1080 || domain.Number(props, "height") != 1080 {
		return bad()
	}
	out = artboard.Board{Width: 1080, Height: 1080, Background: domain.String(props, "background"), Elements: []artboard.Layer{}}
	var layers []domain.Row
	if json.Unmarshal(marshal(props["elements"]), &layers) != nil || len(layers) != 3 {
		return bad()
	}
	seen := map[string]bool{}
	for _, raw := range layers {
		var l struct {
			ID                                     string `json:"id"`
			Type                                   string `json:"type"`
			X, Y, Width, Height, Opacity, Rotation float64
			Hidden                                 bool
			Text, FontFamily, Color                string
			FontSize, LetterSpacing, LineHeight    float64
			FontWeight                             int
		}
		if json.Unmarshal(marshal(raw), &l) != nil || l.Type != "text" || l.Hidden || strings.TrimSpace(l.Text) == "" || l.Opacity != 1 || l.Rotation != 0 || l.FontSize < 18 || l.FontSize > 100 || l.X < 0 || l.Y < 0 || l.X+l.Width > 1080 || l.Y+l.Height > 1080 {
			return bad()
		}
		valid := false
		for _, k := range []string{"cover-label", "cover-title", "cover-subtitle"} {
			valid = valid || l.ID == domain.InterviewMethodID(inv, k)
		}
		if !valid || seen[l.ID] {
			return bad()
		}
		seen[l.ID] = true
		known := map[string]bool{}
		for _, k := range []string{"id", "type", "x", "y", "width", "height", "opacity", "rotation", "hidden", "text", "fontFamily", "color", "fontSize", "letterSpacing", "lineHeight", "fontWeight"} {
			known[k] = true
		}
		for k := range raw {
			if !known[k] {
				return bad()
			}
		}
		fontID := ""
		switch l.FontFamily {
		case "Noto Sans CJK SC", "sans-serif":
			fontID = "noto-sans-sc-v1"
		case "Noto Serif CJK SC", "serif":
			fontID = "noto-serif-sc-v1"
		default:
			return bad()
		}
		out.Elements = append(out.Elements, artboard.Layer{ID: l.ID, Type: l.Type, X: l.X, Y: l.Y, Width: l.Width, Height: l.Height, Opacity: l.Opacity, Rotation: l.Rotation, Text: l.Text, FontID: fontID, Color: l.Color, FontSize: l.FontSize, FontWeight: l.FontWeight, LetterSpacing: l.LetterSpacing, LineHeight: l.LineHeight})
	}
	return out, nil
}
func SameInterviewCoverIntent(a, b InterviewCoverPlanV1) bool {
	a.MethodRevision = 0
	b.MethodRevision = 0
	a.DesignRevision = 0
	b.DesignRevision = 0
	a.Digest = ""
	b.Digest = ""
	return reflect.DeepEqual(a, b)
}
