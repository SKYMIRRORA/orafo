package domain

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"path"
	"reflect"
	"regexp"
	"strings"
	"time"
)

const ResearchMethodPackageMaxBytesV1 int64 = 100 << 20

var researchPackageVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)

type ResearchMethodPackageRequestV1 struct {
	Action    ResearchMethodActionV1 `json:"action"`
	Name      string                 `json:"name"`
	Version   string                 `json:"version"`
	Confirmed bool                   `json:"confirmed"`
	Reason    string                 `json:"reason"`
}

func (v ResearchMethodPackageRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if !researchText(v.Name, 400, false) || !researchPackageVersion.MatchString(v.Version) || !v.Confirmed || !researchText(v.Reason, 4000, false) {
		return E("research_delivery_invalid", "请命名固定稿、明确数字版本与核对理由；固定保存不是公开发布")
	}
	return nil
}
func (v *ResearchMethodPackageRequestV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodPackageRequestV1
	if e := DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"action", "name", "version", "confirmed", "reason"}, nil); e != nil {
		return e
	}
	return v.Validate()
}

type ResearchMethodPackageManifestV1 struct {
	SchemaVersion int                           `json:"schemaVersion"`
	Kind          string                        `json:"kind"`
	Scope         ResearchMethodScopeV1         `json:"scope"`
	InvocationID  string                        `json:"invocationId"`
	Name          string                        `json:"name"`
	Version       string                        `json:"version"`
	PlanDigest    string                        `json:"planDigest"`
	WorkingDigest string                        `json:"workingDigest"`
	Delivery      ResearchMethodDeliveryDraftV1 `json:"delivery"`
	Digest        string                        `json:"digest"`
}

func CompileResearchMethodPackageV1(scope ResearchMethodScopeV1, in ResearchMethodPackageRequestV1, plan ResearchMethodInitialPlanV1, w ResearchMethodWorkingStateV1) (out ResearchMethodPackageManifestV1, files map[string][]byte, e error) {
	if e = in.Validate(); e != nil {
		return
	}
	for _, id := range []string{scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID} {
		if !ValidProjectRecipeID(id) {
			e = E("research_delivery_invalid", "固定包范围不完整")
			return
		}
	}
	if scope.BranchID != in.Action.BranchID || in.Action.SourcesDigest != plan.SourcesDigest {
		e = E("research_source_changed", "固定包与原资料范围不同")
		return
	}
	actual, err := CompileResearchMethodInitialPlanV1(plan.Input, plan.Sources)
	if err != nil {
		e = err
		return
	}
	if !reflect.DeepEqual(actual, plan) {
		e = E("research_record_unverifiable", "原计划不能完整核对")
		return
	}
	if e = w.Validate(plan); e != nil {
		return
	}
	if w.Outline == nil || w.OutlineReview == nil || w.Draft == nil || w.DraftReview == nil {
		e = E("research_delivery_incomplete", "请先完成当前大纲、全文与所选转译的人工核对")
		return
	}
	if w.Draft.Text.BranchID != scope.BranchID {
		e = E("research_text_scope_conflict", "原稿与固定包方案不同")
		return
	}
	m := ResearchMethodEvidenceManifestV1{SchemaVersion: 1, VerificationScope: "author-reviewed-source-support-not-independent-truth", Input: plan.Input, Sources: plan.Sources, Claims: w.Claims, Reviews: w.ClaimReviews, Outline: *w.Outline, OutlineReview: *w.OutlineReview, Draft: *w.Draft, DraftReview: *w.DraftReview, Translations: w.Translations, TranslationReviews: w.TranslationReviews}
	delivery, bytes, err := CompileResearchMethodDeliveryV1(m)
	if err != nil {
		e = err
		return
	}
	out = ResearchMethodPackageManifestV1{SchemaVersion: 1, Kind: "research-fixed-package", Scope: scope, InvocationID: in.Action.InvocationID, Name: in.Name, Version: in.Version, PlanDigest: plan.Digest, WorkingDigest: ResearchMethodWorkingStateDigestV1(w), Delivery: delivery}
	raw, _ := json.Marshal(out)
	out.Digest = ScriptHash(string(raw))
	files = bytes
	return
}

type researchPackageWriter struct {
	w        io.Writer
	n, limit int64
}

func (w *researchPackageWriter) Write(b []byte) (int, error) {
	if int64(len(b)) > w.limit-w.n {
		return 0, E("research_delivery_too_large", "固定ZIP实际总字节超过100MiB，未截断原文")
	}
	n, e := w.w.Write(b)
	w.n += int64(n)
	return n, e
}

// Every member is a server-compiled exact byte sequence. ZIP timestamp, order,
// permissions and compression method are fixed so recovery is reproducible.
func WriteResearchMethodPackageV1(ctx context.Context, target io.Writer, m ResearchMethodPackageManifestV1, files map[string][]byte, limit int64) error {
	if limit < 1 || limit > ResearchMethodPackageMaxBytesV1 {
		return E("research_delivery_invalid", "固定包字节上限无效")
	}
	cp := m
	cp.Digest = ""
	raw, _ := json.Marshal(cp)
	dc := m.Delivery
	dc.Digest = ""
	draw, _ := json.Marshal(dc)
	if m.SchemaVersion != 1 || m.Kind != "research-fixed-package" || m.Digest != ScriptHash(string(raw)) || m.Delivery.Digest != ScriptHash(string(draw)) || len(files) != len(m.Delivery.Files) || len(files) < 6 {
		return E("research_delivery_invalid", "固定包清单或完整文件集合不同")
	}
	seen := map[string]bool{}
	for _, f := range m.Delivery.Files {
		body, ok := files[f.Name]
		if !ok || seen[f.Name] || f.Name == "package.json" || path.Base(f.Name) != f.Name || strings.Contains(f.Name, "\\") || f.Name == "." || !researchText(f.Name, 200, false) || int64(len(body)) != f.Size || ScriptHash(string(body)) != f.SHA256 {
			return E("research_delivery_changed", "实际文件成员、字节或校验与原清单不同")
		}
		seen[f.Name] = true
	}
	w := &researchPackageWriter{w: target, limit: limit}
	zw := zip.NewWriter(w)
	write := func(name string, body []byte) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		header := &zip.FileHeader{Name: name, Method: zip.Store}
		header.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
		header.SetMode(0600)
		member, e := zw.CreateHeader(header)
		if e != nil {
			return e
		}
		_, e = member.Write(body)
		return e
	}
	raw, e := json.MarshalIndent(m, "", "  ")
	if e != nil {
		return e
	}
	if e = write("package.json", append(raw, '\n')); e != nil {
		return e
	}
	for _, f := range m.Delivery.Files {
		if e = write(f.Name, files[f.Name]); e != nil {
			return e
		}
	}
	if e = zw.Close(); e != nil {
		return e
	}
	return ctx.Err()
}
func ResearchMethodPackageBytesV1(ctx context.Context, m ResearchMethodPackageManifestV1, files map[string][]byte) (string, int64, error) {
	h := sha256.New()
	w := &researchPackageWriter{w: h, limit: ResearchMethodPackageMaxBytesV1}
	e := WriteResearchMethodPackageV1(ctx, w, m, files, ResearchMethodPackageMaxBytesV1)
	if e != nil {
		return "", 0, e
	}
	return hex.EncodeToString(h.Sum(nil)), w.n, nil
}
