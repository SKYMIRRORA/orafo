package harness_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"orafo/internal/artboard"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/httpapi"
	"orafo/internal/media"
	"orafo/internal/objectstore"
)

func TestSeriesPublicFivePGInstalledCompletePackageAndActualImport(t *testing.T) {
	ctx := context.Background()
	x := harness.SeriesPublicFiveFixtureForTest(t)
	plans := media.NewPlanService(x.Store, x.Assets)
	defer plans.Close()
	server := &httpapi.Server{Store: x.Store, Assets: x.Assets, Media: plans, DomainMethods: &harness.Service{Repo: x.Repo}}
	renderer := artboard.Renderer{NodePath: "/usr/local/bin/node", Directory: os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")}
	profile, e := renderer.Profile(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = server.ConfigureProductVisualMethods(ctx, renderer.Directory, profile.Digest); e != nil {
		t.Fatal(e)
	}
	if e = server.ConfigureSeriesAdaptationMethods(); e != nil {
		t.Fatal(e)
	}
	v := x.Invocation
	request := domain.SeriesPackageRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, PackageID: domain.ID(), BranchID: x.Scope.BranchID, ExpectedRevision: v.Revision, MasterDigest: v.Plan.MasterDigest}
	prepared, e := server.SeriesLocal.PrepareSeriesPackage(ctx, x.Scope, request)
	if e != nil {
		t.Fatal(e)
	}
	if len(prepared.Plan.Manifest.Variants) != 5 {
		t.Fatal("five exact originals absent")
	}
	repeated, e := server.SeriesLocal.PrepareSeriesPackage(ctx, x.Scope, request)
	if e != nil || !reflect.DeepEqual(prepared, repeated) {
		t.Fatal("fixed public package changed", e)
	}
	file, e := x.Assets.Path(domain.String(prepared.Asset, "storage_key"))
	if e != nil {
		t.Fatal(e)
	}
	z, e := zip.OpenReader(file)
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	entries := map[string][]byte{}
	readzip := func(files []*zip.File) map[string][]byte {
		out := map[string][]byte{}
		for _, f := range files {
			r, e := f.Open()
			if e != nil {
				t.Fatal(e)
			}
			b, e := io.ReadAll(r)
			r.Close()
			if e != nil {
				t.Fatal(e)
			}
			if _, exists := out[f.Name]; exists {
				t.Fatal("duplicate ZIP path")
			}
			out[f.Name] = b
		}
		return out
	}
	entries = readzip(z.File)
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
		b, e := cmd.Output()
		if e != nil {
			t.Fatal(e, stderr.String())
		}
		return b
	}
	roundtrips := []domain.Row{}
	totalWAV := 0
	for _, variant := range v.Variants {
		prefix := "versions/" + variant.Key + "/"
		var mixed *harness.SeriesAssemblyCandidateV1
		for _, g := range v.AssemblyGenerations {
			if g.VariantKey == variant.Key {
				mixed = g.Candidate
			}
		}
		if variant.Spec.AudioPolicy == "dub" {
			if mixed == nil || domain.ScriptHash(string(entries[prefix+"dubbing.wav"])) != mixed.Candidate.SHA256 {
				t.Fatal("original full PCM missing")
			}
			var alignment domain.SeriesAssemblyPlanV1
			e = json.Unmarshal(entries[prefix+"audio-alignment.json"], &alignment)
			if e != nil || !reflect.DeepEqual(alignment, mixed.Plan) {
				t.Fatal("fixed WAV timings changed", e)
			}
		}
		raw := entries[prefix+"source.orafo.zip"]
		nested, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if e != nil {
			t.Fatal(e)
		}
		content := readzip(nested.File)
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
		if _, e = data.ValidateArchiveGraph(snapshot); e != nil {
			t.Fatal(e)
		}
		staged := map[string]domain.Row{}
		originalWAV := 0
		for _, asset := range manifest.Assets {
			b, ok := content[asset.Path]
			if !ok || int64(len(b)) != asset.Size || domain.ScriptHash(string(b)) != asset.SHA256 {
				t.Fatal("nested original bytes differ")
			}
			if mixed != nil {
				for _, part := range mixed.Plan.Source.Parts {
					if asset.ID == part.Candidate.AssetID {
						originalWAV++
						p, e := x.Assets.Resolve(ctx, x.Principal, asset.ID)
						if e != nil {
							t.Fatal(e)
						}
						actual, e := os.ReadFile(p)
						if e != nil || !bytes.Equal(actual, b) {
							t.Fatal("original sentence WAV changed", e)
						}
					}
				}
			}
			row, e := x.Assets.PrepareArchive(ctx, x.Principal, filepath.Base(asset.Path), asset.SHA256, asset.Size, bytes.NewReader(b))
			if e != nil {
				t.Fatal(e)
			}
			staged[asset.ID] = row
		}
		if mixed != nil && originalWAV != 2 {
			t.Fatal("missing original paid sentence WAV")
		}
		totalWAV += originalWAV
		imported, e := x.Store.ImportProject(ctx, x.Principal, domain.ID(), domain.ScriptHash(string(raw)), "实际公开五版可编辑源", snapshot, staged, content["audit.json"])
		if e != nil {
			t.Fatal(e)
		}
		actual, e := x.Store.Snapshot(ctx, x.Principal, imported.Project.ID)
		if e != nil {
			t.Fatal(e)
		}
		candidate, e := x.Assets.Resolve(ctx, x.Principal, variant.Adopted.Candidate.AssetID)
		if e != nil {
			t.Fatal(e)
		}
		proof := domain.Row{"variantKey": variant.Key, "importedProjectId": imported.Project.ID, "kind": variant.Spec.Kind, "originalSentenceWAVs": originalWAV, "actualImportAndRender": true}
		if variant.Spec.Kind == "video" {
			compiled, e := plans.Compiler.CompileV3(ctx, actual, media.Options{Mode: "final", Width: variant.Spec.Width, Height: variant.Spec.Height}, plans.Resolver(x.Principal))
			if e != nil {
				t.Fatal(e)
			}
			rendered := filepath.Join(t.TempDir(), "imported.mp4")
			if _, e = media.RenderFromPlanV3(ctx, compiled, plans.Resolver(x.Principal), rendered, plans.Compiler); e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(decode(candidate, false), decode(rendered, false)) {
				t.Fatal("actual imported full video RGB changed")
			}
			proof["fullRGBExact"] = true
			if mixed != nil || variant.Spec.AudioPolicy == "preserve" {
				if !bytes.Equal(decode(candidate, true), decode(rendered, true)) {
					t.Fatal("actual imported full audio PCM changed")
				}
				proof["fullPCMExact"] = true
			}
			h, n, e := objectstore.HashFileContext(ctx, rendered)
			if e != nil {
				t.Fatal(e)
			}
			proof["renderSHA256"] = h
			proof["renderBytes"] = n
		} else {
			if len(actual.Entities) != 1 {
				t.Fatal("editable board graph missing")
			}
			var board domain.SeriesDesignDocumentV1
			if e = json.Unmarshal(mustSeriesPublicJSON(t, actual.Entities[0]["properties"]), &board); e != nil {
				t.Fatal(e)
			}
			digest, e := domain.SeriesDesignDocumentDigestV1(board)
			if e != nil {
				t.Fatal(e)
			}
			selection := domain.SeriesMasterSelectionV1{Kind: "design", Design: &domain.SeriesDesignSelectionV1{EntityID: domain.String(actual.Entities[0], "id"), Revision: int64(domain.Number(actual.Entities[0], "revision")), DocumentSHA256: digest}}
			sourceCtx := data.WithSeriesSourceVerifiersV1(ctx, x.Repo.SeriesAssetVerifier, x.Repo.SeriesFontVerifier)
			master, e := x.Store.SeriesMasterPreview(sourceCtx, x.Principal, actual.Project.ID, actual.Project.BranchID, selection)
			if e != nil {
				t.Fatal(e)
			}
			input := v.Plan.Input
			input.Source = selection
			input.Variants = []domain.SeriesVariantSpecV1{variant.Spec}
			plan, e := domain.CompileSeriesAdaptationInitialPlanV1(domain.ID(), input, master, 1)
			if e != nil {
				t.Fatal(e)
			}
			draft := domain.SeriesVariantDraftV1{SchemaVersion: 1, VariantKey: variant.Key, MasterDigest: plan.MasterDigest, TargetText: []domain.SeriesTextUnitV1{}, Alignment: []domain.SeriesAlignmentLinkV1{}, Omitted: []domain.SeriesOmittedUnitV1{}, Pieces: []domain.SeriesTimePieceV1{}, Visuals: []domain.SeriesPieceVisualV1{}, Captions: []domain.SeriesCaptionPlacementV1{}, EmbeddedText: "editable-only", EmbeddedTextConfirmed: true, Board: &board}
			for _, s := range plan.TextUnits {
				u := s.Unit
				draft.TargetText = append(draft.TargetText, u)
				ref := domain.SeriesUnitRefV1{ID: u.ID, Revision: u.Revision, TextSHA256: u.TextSHA256}
				draft.Alignment = append(draft.Alignment, domain.SeriesAlignmentLinkV1{ID: domain.ID(), Source: []domain.SeriesUnitRefV1{ref}, Target: []domain.SeriesUnitRefV1{ref}, MeaningConfirmed: true})
			}
			compiled, e := media.CompileSeriesBoardV1(ctx, plan, []domain.SeriesProtectionV1{}, draft, domain.ID(), profile, nil, plans.LoadSeriesImageV1(x.Principal))
			if e != nil {
				t.Fatal(e)
			}
			rendered, e := renderer.Render(ctx, compiled.Request)
			if e != nil {
				t.Fatal(e)
			}
			originalPNG, e := os.ReadFile(candidate)
			if e != nil || !bytes.Equal(originalPNG, rendered.PNG) {
				t.Fatal("actual imported board PNG changed", e)
			}
			proof["fullPNGExact"] = true
			proof["renderSHA256"] = domain.ScriptHash(string(rendered.PNG))
			proof["renderBytes"] = len(rendered.PNG)
		}
		roundtrips = append(roundtrips, proof)
	}
	if totalWAV != 4 || len(roundtrips) != 5 {
		t.Fatal("five editable outputs or four original WAVs absent")
	}
	unchanged, e := x.Store.Snapshot(ctx, x.Principal, x.Scope.ProjectID)
	if e != nil || !reflect.DeepEqual(original, unchanged) {
		t.Fatal("import changed original", e)
	}
	publish := domain.SeriesStepRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: x.Scope.BranchID, ExpectedRevision: v.Revision, ExpectedPlanDigest: prepared.Plan.Digest, Kind: "package-publish", Package: &domain.SeriesPackageAcceptanceV1{Plan: prepared.Plan, ArchiveSHA256: prepared.ArchiveSHA256, ArchiveSize: prepared.ArchiveSize}}
	publishCtx, e := server.SeriesLocal.SeriesPackageStepContext(data.WithSeriesSourceVerifiersV1(ctx, x.Repo.SeriesAssetVerifier, x.Repo.SeriesFontVerifier), x.Scope, publish)
	if e != nil {
		t.Fatal(e)
	}
	p, e := x.Store.PreviewSeriesAdaptationStep(publishCtx, x.Principal, x.Scope.ProjectID, publish)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := x.Store.ExecuteSeriesAdaptationStep(publishCtx, x.Principal, x.Scope.ProjectID, domain.SeriesExecuteStepV1{Plan: p})
	if e != nil || receipt.State != "applied" {
		t.Fatal(receipt, e)
	}
	got, e := x.Store.SeriesAdaptationStepReceipt(ctx, x.Principal, x.Scope.ProjectID, x.Scope.BranchID, v.InvocationID, publish.OperationID)
	if e != nil || !reflect.DeepEqual(got, receipt) {
		t.Fatal("original publication receipt changed", e)
	}
	final, e := x.Repo.SeriesAdaptationInvocation(ctx, x.Scope, v.InvocationID)
	if e != nil || final.Stage != "complete" || len(final.Packages) != 1 {
		t.Fatal("five-version publication absent", e)
	}
	x.Invocation = final
	harness.SeriesPublicFiveHistoryForTest(t, x)
	final = x.Invocation
	history, e := x.Repo.SeriesAdaptationHistory(ctx, x.Scope, "", 50)
	if e != nil || len(history.Items) != 1 || !history.Items[0].HasCompletePackage || history.Items[0].AdoptedVariants != 5 {
		t.Fatal("installed public history does not retain package", e)
	}
	if dir := os.Getenv("ORAFO_SERIES_SPEECH_WIRE"); dir != "" {
		out := filepath.Join(dir, t.Name())
		if e = os.MkdirAll(out, 0700); e != nil {
			t.Fatal(e)
		}
		for name, value := range map[string]any{"package": prepared, "publication": receipt, "final-projection": final, "history": history, "proof": domain.Row{"variants": 5, "actualFiles": len(entries), "originalSentenceWAVs": 4, "actualPublicInstallation": true, "originalRepoHistoryAndReceiptGET": true, "originalParentSucceeded": final.RunState == harness.Succeeded, "roundtrips": roundtrips, "realProviderCalls": 0, "syntheticTTSAndASROnly": true, "realAudioListened": false, "TemporalAccepted": false, "browserAccepted": false, "completeMethod": false}} {
			if e = os.WriteFile(filepath.Join(out, name+".json"), mustSeriesPublicJSON(t, value), 0600); e != nil {
				t.Fatal(e)
			}
		}
		raw, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(out, "complete-public-five.zip"), raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func mustSeriesPublicJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
