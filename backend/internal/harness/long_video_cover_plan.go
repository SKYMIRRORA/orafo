package harness

import (
	"context"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/artboard"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type LongVideoCoverRequestV1 struct {
	SchemaVersion   int    `json:"schemaVersion"`
	InvocationID    string `json:"invocationId"`
	BranchID        string `json:"branchId"`
	VariantBranchID string `json:"variantBranchId"`
	OperationID     string `json:"operationId"`
	UsageID         string `json:"usageId"`
	SourceTick      int64  `json:"sourceTick"`
	Title           string `json:"title"`
}

func (v *LongVideoCoverRequestV1) UnmarshalJSON(raw []byte) error {
	type p LongVideoCoverRequestV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"schemaVersion", "invocationId", "branchId", "variantBranchId", "operationId", "usageId", "sourceTick", "title"})
}
func (v LongVideoCoverRequestV1) Validate() error {
	if v.SchemaVersion != 1 || v.SourceTick < 0 || v.SourceTick > 3600000 || strings.TrimSpace(v.Title) == "" || utf8.RuneCountInString(v.Title) > 120 || strings.ContainsRune(v.Title, 0) {
		return domain.E("long_video_cover_invalid", "封面需要实际选帧时点与1至120字标题")
	}
	for _, id := range []string{v.InvocationID, v.BranchID, v.VariantBranchID, v.OperationID, v.UsageID} {
		if !domain.ValidID(id) {
			return domain.E("long_video_cover_invalid", "封面需要完整原方法、独立方案、片段与操作身份")
		}
	}
	return nil
}

type LongVideoCoverPlanV1 struct {
	SchemaVersion   int                                `json:"schemaVersion"`
	Kind            string                             `json:"kind"`
	Request         LongVideoCoverRequestV1            `json:"request"`
	Scope           data.LongVideoMethodScopeV1        `json:"scope"`
	MethodRevision  int64                              `json:"methodRevision"`
	AdoptionDigest  string                             `json:"adoptionDigest"`
	SourceDigest    string                             `json:"sourceDigest"`
	Media           domain.TranscriptSource            `json:"media"`
	Proof           domain.LongVideoMethodMediaProofV1 `json:"proof"`
	UsageRevision   int64                              `json:"usageRevision"`
	UsageDigest     string                             `json:"usageDigest"`
	SourceStartTick int64                              `json:"sourceStartTick"`
	SourceEndTick   int64                              `json:"sourceEndTick"`
	Visual          domain.ClipVisual                  `json:"visual"`
	Width           int                                `json:"width"`
	Height          int                                `json:"height"`
	DesignID        string                             `json:"designId"`
	Profile         artboard.Profile                   `json:"profile"`
	Digest          string                             `json:"digest"`
}

func (v *LongVideoCoverPlanV1) UnmarshalJSON(raw []byte) error {
	type p LongVideoCoverPlanV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"schemaVersion", "kind", "request", "scope", "methodRevision", "adoptionDigest", "sourceDigest", "media", "proof", "usageRevision", "usageDigest", "sourceStartTick", "sourceEndTick", "visual", "width", "height", "designId", "profile", "digest"})
}
func LongVideoCoverPlanDigest(v LongVideoCoverPlanV1) string {
	v.Digest = ""
	return domain.LongVideoMethodHash(v)
}
func (v LongVideoCoverPlanV1) Validate() error {
	if v.SchemaVersion != 1 || v.Kind != "long-video-cover-preview" || v.Request.Validate() != nil || v.Digest != LongVideoCoverPlanDigest(v) || v.MethodRevision < 1 || v.UsageRevision < 1 || v.Scope.BranchID != v.Request.BranchID || v.DesignID != domain.LongVideoMethodID(v.Request.OperationID, "cover-design") || v.Visual.Validate() != nil || v.Request.SourceTick < v.SourceStartTick || v.Request.SourceTick >= v.SourceEndTick || v.SourceStartTick < 0 || v.SourceEndTick > v.Media.DurationTick || !((v.Width == 1080 && v.Height == 1920) || (v.Width == 1920 && v.Height == 1080)) {
		return domain.E("long_video_cover_invalid", "封面完整计划与实际原片切口无法核对")
	}
	for _, h := range []string{v.AdoptionDigest, v.SourceDigest, v.UsageDigest, v.Profile.Digest, v.Profile.ModuleSHA256, v.Media.SHA256, v.Proof.SHA256, v.Proof.ProbeSHA256} {
		if !domain.ValidSHA256(h) {
			return domain.E("long_video_cover_invalid", "原片、当前切口或固定Canvas环境摘要缺失")
		}
	}
	return nil
}
func PreviewLongVideoCoverTx(ctx context.Context, tx pgx.Tx, p data.Principal, project string, in LongVideoCoverRequestV1, profile artboard.Profile, newWork bool) (out LongVideoCoverPlanV1, e error) {
	if e = in.Validate(); e != nil {
		return out, e
	}
	if profile.SchemaVersion != 1 || profile.RendererVersion != "orafo-artboard-canvas-v1" || !domain.ValidSHA256(profile.Digest) || !domain.ValidSHA256(profile.ModuleSHA256) || len(profile.Fonts) != 2 {
		return out, domain.E("long_video_cover_unavailable", "固定Canvas与字体环境不可核对")
	}
	material, e := data.ResolveLongVideoVariantTx(ctx, tx, p, project, in.BranchID, in.InvocationID, in.VariantBranchID, newWork)
	if e != nil {
		return out, e
	}
	clip, visual, start, end, e := data.LongVideoCoverUsage(material, in.UsageID, in.SourceTick)
	if e != nil {
		return out, e
	}
	width, height := 1920, 1080
	if material.Output.Format == "vertical" {
		width, height = 1080, 1920
	}
	out = LongVideoCoverPlanV1{SchemaVersion: 1, Kind: "long-video-cover-preview", Request: in, Scope: material.Scope, MethodRevision: material.MethodRevision, AdoptionDigest: material.AdoptionDigest, SourceDigest: material.Source.Digest, Media: material.Source.Media, Proof: material.Source.Proof, UsageRevision: int64(domain.Number(clip, "revision")), UsageDigest: domain.LongVideoMethodHash(clip), SourceStartTick: start, SourceEndTick: end, Visual: visual, Width: width, Height: height, DesignID: domain.LongVideoMethodID(in.OperationID, "cover-design"), Profile: profile}
	out.Digest = LongVideoCoverPlanDigest(out)
	return out, out.Validate()
}
func SameLongVideoCoverIntent(a, b LongVideoCoverPlanV1) bool {
	a.MethodRevision = 0
	b.MethodRevision = 0
	a.Digest = ""
	b.Digest = ""
	return reflect.DeepEqual(a, b)
}

// This predicts the original asset.import identity so the fixed renderer input
// can be spooled before publication. No caller treats it as an existing Asset;
// the activity must compare the IDs returned by the real registration command.
func longVideoArtifactIDs(workspace, project, operation string) (asset, take, entity string) {
	command := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:artifact:"+workspace+":"+project+":"+operation)).String()
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":asset")).String(), uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":take")).String(), uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":entity")).String()
}
