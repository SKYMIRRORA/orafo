package harness_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/httpapi"
	"orafo/internal/media"
	"orafo/internal/objectstore"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSeriesAssemblyPGCompleteTwoVersionPackageOriginalWAVAndImport(t *testing.T) {
	ctx := context.Background()
	x := harness.SeriesDubbingFirstVariantFixtureForTest(t)
	harness.SeriesDubbingCompleteTwoVersionsForTest(t, x)
	plans := media.NewPlanService(x.Store, x.Assets)
	defer plans.Close()
	server := &httpapi.Server{Store: x.Store, Assets: x.Assets, Media: plans, DomainMethods: &harness.Service{Repo: x.Repo}}
	if e := server.ConfigureSeriesAdaptationMethods(); e != nil {
		t.Fatal(e)
	}
	v := x.Invocation
	request := domain.SeriesPackageRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, PackageID: domain.ID(), BranchID: x.Scope.BranchID, ExpectedRevision: v.Revision, MasterDigest: v.Plan.MasterDigest}
	prepared, e := server.SeriesLocal.PrepareSeriesPackage(ctx, x.Scope, request)
	if e != nil {
		t.Fatal(e)
	}
	if len(prepared.Plan.Manifest.Variants) != 2 || len(prepared.Plan.Files) != 19 {
		t.Fatal("full two-version manifest files missing", len(prepared.Plan.Files))
	}
	repeated, e := server.SeriesLocal.PrepareSeriesPackage(ctx, x.Scope, request)
	if e != nil || !reflect.DeepEqual(repeated, prepared) {
		t.Fatal("same fixed complete package changed", e)
	}
	packageFile, e := x.Assets.Path(domain.String(prepared.Asset, "storage_key"))
	if e != nil {
		t.Fatal(e)
	}
	z, e := zip.OpenReader(packageFile)
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	entries := map[string][]byte{}
	for _, f := range z.File {
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(r)
		r.Close()
		if e != nil {
			t.Fatal(e)
		}
		entries[f.Name] = b
	}
	original, e := x.Store.Snapshot(ctx, x.Principal, x.Scope.ProjectID)
	if e != nil {
		t.Fatal(e)
	}
	decode := func(file string, audio bool) []byte {
		args := []string{"-v", "error", "-i", file}
		if audio {
			args = append(args, "-map", "0:a:0", "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", "-f", "s16le", "pipe:1")
		} else {
			args = append(args, "-map", "0:v:0", "-pix_fmt", "rgb24", "-f", "rawvideo", "pipe:1")
		}
		cmd := exec.CommandContext(ctx, "ffmpeg", args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		raw, e := cmd.Output()
		if e != nil {
			t.Fatal(e, stderr.String())
		}
		return raw
	}
	roundtrips := []domain.Row{}
	for _, variant := range v.Variants {
		prefix := "versions/" + variant.Key + "/"
		var fixed harness.SeriesAssemblyCandidateV1
		for _, g := range v.AssemblyGenerations {
			if g.VariantKey == variant.Key && g.Candidate != nil {
				fixed = *g.Candidate
			}
		}
		if fixed.Candidate.AssetID == "" || domain.ScriptHash(string(entries[prefix+"dubbing.wav"])) != fixed.Candidate.SHA256 {
			t.Fatal("full WAV differs from original fixed assembly")
		}
		var alignment domain.SeriesAssemblyPlanV1
		if e = json.Unmarshal(entries[prefix+"audio-alignment.json"], &alignment); e != nil || !reflect.DeepEqual(alignment, fixed.Plan) {
			t.Fatal("actual alignment manifest changed", e)
		}
		raw := entries[prefix+"source.orafo.zip"]
		nested, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if e != nil {
			t.Fatal(e)
		}
		content := map[string][]byte{}
		for _, f := range nested.File {
			r, e := f.Open()
			if e != nil {
				t.Fatal(e)
			}
			b, e := io.ReadAll(r)
			r.Close()
			if e != nil {
				t.Fatal(e)
			}
			content[f.Name] = b
		}
		var snapshot domain.Snapshot
		var manifest struct {
			Assets []struct {
				ID     string `json:"id"`
				Path   string `json:"path"`
				SHA256 string `json:"sha256"`
				Size   int64  `json:"size"`
			} `json:"assets"`
		}
		if e = json.Unmarshal(content["project.orafo.json"], &snapshot); e != nil {
			t.Fatal(e)
		}
		if e = json.Unmarshal(content["manifest.json"], &manifest); e != nil {
			t.Fatal(e)
		}
		if len(snapshot.Assets) != 4 || len(manifest.Assets) != 4 || len(snapshot.Captions) != 4 {
			t.Fatal("nested editable archive lost original WAVs or actual captions")
		}
		if _, e = data.ValidateArchiveGraph(snapshot); e != nil {
			t.Fatal(e)
		}
		staged := map[string]domain.Row{}
		originalWAVs := 0
		for _, asset := range manifest.Assets {
			b, ok := content[asset.Path]
			if !ok || int64(len(b)) != asset.Size || domain.ScriptHash(string(b)) != asset.SHA256 {
				t.Fatal("nested archive asset full bytes differ")
			}
			for _, part := range fixed.Plan.Source.Parts {
				if asset.ID == part.Candidate.AssetID {
					originalWAVs++
					path, e := x.Assets.Resolve(ctx, x.Principal, asset.ID)
					if e != nil {
						t.Fatal(e)
					}
					actual, e := os.ReadFile(path)
					if e != nil || !bytes.Equal(actual, b) {
						t.Fatal("paid original sentence WAV changed", e)
					}
				}
			}
			row, e := x.Assets.PrepareArchive(ctx, x.Principal, filepath.Base(asset.Path), asset.SHA256, asset.Size, bytes.NewReader(b))
			if e != nil {
				t.Fatal(e)
			}
			staged[asset.ID] = row
		}
		if originalWAVs != 2 {
			t.Fatal("both original sentence WAVs must survive source archive")
		}
		var audit domain.Row
		if e = json.Unmarshal(content["audit.json"], &audit); e != nil {
			t.Fatal(e)
		}
		imported, e := x.Store.ImportProject(ctx, x.Principal, domain.ID(), domain.ScriptHash(string(raw)), "实际多版包可编辑源导入", snapshot, staged, content["audit.json"])
		if e != nil {
			t.Fatal(e)
		}
		actual, e := x.Store.Snapshot(ctx, x.Principal, imported.Project.ID)
		if e != nil {
			t.Fatal(e)
		}
		compiled, e := plans.Compiler.CompileV3(ctx, actual, media.Options{Mode: "final", Width: variant.Spec.Width, Height: variant.Spec.Height}, plans.Resolver(x.Principal))
		if e != nil {
			t.Fatal(e)
		}
		rendered := filepath.Join(t.TempDir(), "imported-"+variant.Key+".mp4")
		if _, e = media.RenderFromPlanV3(ctx, compiled, plans.Resolver(x.Principal), rendered, plans.Compiler); e != nil {
			t.Fatal(e)
		}
		originalOutput, e := x.Assets.Resolve(ctx, x.Principal, variant.Adopted.Candidate.AssetID)
		if e != nil {
			t.Fatal(e)
		}
		if !bytes.Equal(decode(originalOutput, false), decode(rendered, false)) || !bytes.Equal(decode(originalOutput, true), decode(rendered, true)) {
			t.Fatal("nested archive import changed full decoded RGB/PCM")
		}
		h, n, e := objectstore.HashFileContext(ctx, rendered)
		if e != nil || n <= 0 {
			t.Fatal(e)
		}
		roundtrips = append(roundtrips, domain.Row{"variantKey": variant.Key, "importedProjectId": imported.Project.ID, "renderSHA256": h, "renderBytes": n, "originalSentenceWAVs": originalWAVs, "actualImportAndRender": true})
	}
	unchanged, e := x.Store.Snapshot(ctx, x.Principal, x.Scope.ProjectID)
	if e != nil || !reflect.DeepEqual(original, unchanged) {
		t.Fatal("importing complete editable package changed original project", e)
	}
	publish := domain.SeriesStepRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: x.Scope.BranchID, ExpectedRevision: v.Revision, VariantKey: "", ExpectedVariantRevision: 0, ExpectedPlanDigest: prepared.Plan.Digest, Kind: "package-publish", Package: &domain.SeriesPackageAcceptanceV1{Plan: prepared.Plan, ArchiveSHA256: prepared.ArchiveSHA256, ArchiveSize: prepared.ArchiveSize}}
	publishCtx, e := server.SeriesLocal.SeriesPackageStepContext(data.WithSeriesSourceVerifiersV1(ctx, x.Repo.SeriesAssetVerifier, x.Repo.SeriesFontVerifier), x.Scope, publish)
	if e != nil {
		t.Fatal(e)
	}
	plan, e := x.Store.PreviewSeriesAdaptationStep(publishCtx, x.Principal, x.Scope.ProjectID, publish)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := x.Store.ExecuteSeriesAdaptationStep(publishCtx, x.Principal, x.Scope.ProjectID, domain.SeriesExecuteStepV1{Plan: plan})
	if e != nil || receipt.State != "applied" {
		t.Fatal(receipt, e)
	}
	got, e := x.Store.SeriesAdaptationStepReceipt(ctx, x.Principal, x.Scope.ProjectID, x.Scope.BranchID, v.InvocationID, publish.OperationID)
	if e != nil || !reflect.DeepEqual(got, receipt) {
		t.Fatal("original package receipt changed", e)
	}
	final, e := x.Repo.SeriesAdaptationInvocation(ctx, x.Scope, v.InvocationID)
	if e != nil || final.Stage != "complete" || len(final.Packages) != 1 || final.Packages[0].SHA256 != prepared.ArchiveSHA256 {
		t.Fatal("original full package projection missing", e)
	}
	if dir := os.Getenv("ORAFO_SERIES_SPEECH_WIRE"); dir != "" {
		out := filepath.Join(dir, t.Name())
		if e = os.MkdirAll(out, 0700); e != nil {
			t.Fatal(e)
		}
		for name, value := range map[string]any{"full-package": prepared, "publication": receipt, "final-projection": final, "proof": domain.Row{"variants": 2, "actualFiles": 19, "originalSentenceWAVs": 4, "nestedArchivesUseOriginalWriter": true, "sameRequestArchiveStable": true, "roundtrips": roundtrips, "providerCalls": 0, "syntheticTTSAndASROnly": true, "realAudioListened": false, "publicFiveVersionsComplete": false, "installHistoryComplete": false, "completeMethod": false}} {
			b, e := json.MarshalIndent(value, "", "  ")
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(out, name+".json"), b, 0600); e != nil {
				t.Fatal(e)
			}
		}
		b, e := os.ReadFile(packageFile)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(out, "complete-two-version.zip"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
