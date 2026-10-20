package harness

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"testing"
)

func TestNarrationPackagePGActualWAVSRTEditableArchiveFullReceiptAndCompletion(t *testing.T) {
	m := narrationTestMixedAndAdopted(t)
	f, v, ctx := m.f, m.v, m.ctx
	in := domain.NarrationPackageRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest}
	plan, e := f.s.PreviewNarrationPackage(ctx, f.p, f.project.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	same, e := f.s.PreviewNarrationPackage(ctx, f.p, f.project.ID, in)
	if e != nil || !reflect.DeepEqual(same, plan) {
		t.Fatal("read-only package unstable", e)
	}
	prepared, e := m.files.PrepareNarrationPackage(ctx, f.p, plan)
	if e != nil {
		t.Fatal(e)
	}
	// Staging only stores immutable bytes. No package, Asset or Take is created.
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM narration_method_packages WHERE invocation_id=$1`, v.InvocationID).Scan(&count); e != nil || count != 0 {
		t.Fatal("preview/stage published package", e)
	}
	op := domain.NarrationStepOperationV1{Kind: "package-publish", Package: &domain.NarrationPackageAcceptanceV1{PlanDigest: plan.Digest, ArchiveSHA256: domain.String(prepared.Asset, "sha256"), ArchiveSize: int64(domain.Number(prepared.Asset, "size")), Confirmed: false}}
	publishCtx := data.WithNarrationPreparedPackage(ctx, prepared, m.files.VerifyNarrationPackageArchive)
	if _, e = f.s.PreviewNarrationMethodStep(publishCtx, f.p, f.project.ID, narrationStepRequest(v, op)); e == nil {
		t.Fatal("unconfirmed package accepted")
	}
	op.Package.Confirmed = true
	// No private staging proof, a fully rehashed different manifest, or stale
	// current source facts may publish even though a ZIP was already prepared.
	counts := func() string {
		t.Helper()
		var raw []byte
		if e := f.s.Pool.QueryRow(ctx, `SELECT jsonb_build_array((SELECT count(*) FROM assets),(SELECT count(*) FROM takes),(SELECT count(*) FROM commands),(SELECT count(*) FROM narration_method_packages))`).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		return string(raw)
	}
	originalCounts := counts()
	if _, e = f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, narrationStepRequest(v, op)); e == nil {
		t.Fatal("package published without server staging context")
	}
	var forged domain.NarrationPackagePlanV1
	if e = json.Unmarshal(marshal(plan), &forged); e != nil {
		t.Fatal(e)
	}
	forged.Manifest.SubtitleDigest = strings.Repeat("c", 64)
	manifest, _ := json.MarshalIndent(forged.Manifest, "", "  ")
	text := string(manifest) + "\n"
	forged.ManifestSHA256 = domain.ScriptHash(text)
	forged.Files[len(forged.Files)-1].Text = &text
	forged.Files[len(forged.Files)-1].Size = int64(len(text))
	forged.Files[len(forged.Files)-1].SHA256 = forged.ManifestSHA256
	forged.Digest = ""
	forged.Digest = domain.ScriptHash(string(marshal(forged)))
	if e = domain.ValidateNarrationPackagePlanV1(forged); e != nil {
		t.Fatal("negative fixture is not independently hash-valid", e)
	}
	wrong, e := m.files.PrepareNarrationPackage(ctx, f.p, forged)
	if e != nil {
		t.Fatal(e)
	}
	wrongOp := domain.NarrationStepOperationV1{Kind: "package-publish", Package: &domain.NarrationPackageAcceptanceV1{PlanDigest: forged.Digest, ArchiveSHA256: domain.String(wrong.Asset, "sha256"), ArchiveSize: int64(domain.Number(wrong.Asset, "size")), Confirmed: true}}
	if _, e = f.s.PreviewNarrationMethodStep(data.WithNarrationPreparedPackage(ctx, wrong, m.files.VerifyNarrationPackageArchive), f.p, f.project.ID, narrationStepRequest(v, wrongOp)); e == nil {
		t.Fatal("different hash-valid manifest substituted for current complete checker")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE takes SET selected=false WHERE id=$1`, m.proof.Mix.TakeID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.PreviewNarrationMethodStep(publishCtx, f.p, f.project.ID, narrationStepRequest(v, op)); e == nil {
		t.Fatal("staged ZIP survived changed actual adoption")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE takes SET selected=true WHERE id=$1`, m.proof.Mix.TakeID); e != nil {
		t.Fatal(e)
	}
	transcript := v.CurrentAlignments[0].Transcript
	var oldDoc []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT document FROM transcripts WHERE id=$1`, transcript.ID).Scan(&oldDoc); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE transcripts SET document=jsonb_set(document,'{segments,0,alignment}','"text_changed"') WHERE id=$1`, transcript.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.PreviewNarrationMethodStep(publishCtx, f.p, f.project.ID, narrationStepRequest(v, op)); e == nil {
		t.Fatal("staged ZIP survived changed caption review")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE transcripts SET document=$2 WHERE id=$1`, transcript.ID, oldDoc); e != nil {
		t.Fatal(e)
	}
	if counts() != originalCounts {
		t.Fatal("rejected staging checks published business rows")
	}
	v, receipt := narrationStepApplyContext(publishCtx, t, f, v, op)
	if v.Stage != "complete" || receipt.Result == nil {
		t.Fatal("complete package not actual applied", v.Stage)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || !tick.Done || len(tick.Dispatch) != 0 {
		t.Fatal("original Production did not finish", tick, e)
	}
	parent, e := f.a.Repo.Get(ctx, v.RunID)
	if e != nil || parent.State != Succeeded {
		t.Fatal("parent state not completed", parent.State, e)
	}
	var assetID, takeID, sha string
	var size int64
	e = f.s.Pool.QueryRow(ctx, `SELECT asset_id::text,take_id::text,sha256,size FROM narration_method_packages WHERE invocation_id=$1 AND command_id=$2`, v.InvocationID, receipt.Result.CommandID).Scan(&assetID, &takeID, &sha, &size)
	if e != nil {
		t.Fatal(e)
	}
	file, e := m.files.Resolve(ctx, f.p, assetID)
	if e != nil {
		t.Fatal(e)
	}
	archive, e := zip.OpenReader(file)
	if e != nil {
		t.Fatal(e)
	}
	defer archive.Close()
	if len(archive.File) != len(plan.Files) {
		t.Fatal("package missing original parts")
	}
	all := map[string][]byte{}
	for _, f := range archive.File {
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(r)
		_ = r.Close()
		if e != nil {
			t.Fatal(e)
		}
		all[f.Name] = b
	}
	audio, e := m.files.LoadNarrationAudio(ctx, f.p, f.project.ID, m.proof.Mix.AssetID)
	if e != nil || !bytes.Equal(all["mix.wav"], audio) {
		t.Fatal("archived WAV was changed/reencoded", e)
	}
	if strings.Count(string(all["subtitles.srt"]), " --> ") != 6 || strings.Contains(string(all["subtitles.srt"]), "font") || !bytes.Contains(all["subtitle-style.json"], []byte("SRT只含文字与时间")) || !bytes.Equal(all["source.md"], []byte(v.Plan.Source.Selection.Manuscript.Text)) {
		t.Fatal("SRT/style/original contents differed")
	}
	if sha != op.Package.ArchiveSHA256 || size != op.Package.ArchiveSize || takeID == m.proof.Mix.TakeID {
		t.Fatal("package archive/original mix identities confused")
	}
	var selected bool
	if e = f.s.Pool.QueryRow(ctx, `SELECT selected FROM takes WHERE id=$1`, m.proof.Mix.TakeID).Scan(&selected); e != nil || !selected {
		t.Fatal("publishing archive changed original adopted mix")
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT selected FROM takes WHERE id=$1`, takeID).Scan(&selected); e != nil || selected {
		t.Fatal("archive pretended to be adopted audio")
	}
	got, e := f.s.NarrationMethodStepReceipt(context.Background(), f.p, f.project.ID, f.scope.BranchID, v.InvocationID, receipt.MessageID)
	if e != nil || !reflect.DeepEqual(got, receipt) {
		t.Fatal("package GET recovery differs", e)
	}
	if m.tts.Load() != 3 || m.asr.calls != 3 {
		t.Fatal("packaging issued provider requests")
	}
}
