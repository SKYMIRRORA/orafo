package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
	"orafo/internal/gateway"
)

func TestBuiltinSettingImageV102PreservesLegacyHashesAndScopedPromptSources(t *testing.T) {
	for ref, want := range map[string]string{"orafo.setting-image-sample@1.0.0": "c60d7f36a1b124c952ceb3ea92566666d0ca61a91cf2460dd732c21b6524bac1", "orafo.setting-image-sample@1.0.1": "5035347e80f35db0ad1c5038d2608d720c5d761b0fdd781b455bd9af3dc18e66"} {
		s, e := ResolveSkill(ref)
		if e != nil || methodSkillHash(s) != want {
			t.Fatal("published version changed", ref, e)
		}
		if strings.Contains(string(marshal(s.Execution)), `"size"`) {
			t.Fatal("new zero-value field changed old canonical JSON")
		}
	}
	s := builtinSettingImageSampleV102()
	_, in := settingImageRequest(t)
	in.SkillRef = methodRef(s)
	in.Budget.MaxOutputTokens = 8192
	in.Bindings["sourceText"] = Binding{Value: "ORIGINAL_SOURCE_ONLY_IN_TEXT_STAGE", Source: "user"}
	compiled, e := CompileSkillInvocation(s, in)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(compiled.Spec.Tasks[0].Goal, "ORIGINAL_SOURCE_ONLY_IN_TEXT_STAGE") || strings.Contains(compiled.Spec.Tasks[1].Goal, "ORIGINAL_SOURCE_ONLY_IN_TEXT_STAGE") {
		t.Fatal("original source duplicated into image stage or removed from text stage")
	}
	if compiled.Spec.Tasks[1].Size != "1536x864" || compiled.Spec.Tasks[0].Size != "" {
		t.Fatal("explicit image size contract missing")
	}
	if !ValidateMethod(s, nil).Valid {
		t.Fatal("1.0.2 invalid")
	}
	writeSettingImageWire(t, "definition-v102", s)
	old := builtinSettingImageSampleV101()
	onlySize := diffClone(old)
	onlySize.Execution.Stages[1].Size = "1536x864"
	diffs := methodDifferences(old, onlySize, nil, nil)
	if len(diffs) != 1 || diffs[0].Kind != "execution.stage.size.changed" || diffs[0].Before != nil || diffs[0].After != "1536x864" || !strings.Contains(diffs[0].Name, "图像尺寸") {
		t.Fatal("size-only change hidden", diffs)
	}
	s.Execution.Stages[0].Size = "1536x864"
	if validateMethodExecution(s) == nil {
		t.Fatal("text stage accepted image control")
	}
	legacy := ProductionTaskSpec{LocalID: "old", Recipe: "provider.image"}
	if strings.Contains(string(marshal(legacy)), `"size"`) {
		t.Fatal("legacy task canonical changed")
	}
	for _, size := range []string{"1536x863", "0x0", "16:9"} {
		if validateProductionImageSize("provider.image", size) == nil {
			t.Fatal("invalid size accepted", size)
		}
	}
}

func TestProductionImageSizeUsesActualPixelsNotMetadata(t *testing.T) {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 16, 16)))
	result := gateway.Result{Artifacts: []gateway.Artifact{{MIME: "image/png", Data: b.Bytes(), Provenance: map[string]any{"decodedWidth": 1536, "decodedHeight": 864}}}}
	run := Run{ProductionTaskID: "explicit-stage", Modality: "image", Size: "1536x864"}
	if problem := productionImageDimensions(run, result); problem == nil || problem.Code != "IMAGE_SIZE_CONTRACT_MISMATCH" {
		t.Fatal("trusted metadata over actual bytes", problem)
	}
	run.Size = ""
	if problem := productionImageDimensions(run, result); problem != nil {
		t.Fatal("legacy stage gained a size promise", problem)
	}
}

func TestBuiltinSettingImageV102PGSizeWireAndActualOutputContract(t *testing.T) {
	for _, match := range []bool{true, false} {
		name := "actual_1536x864"
		if !match {
			name = "mismatched_pixels"
		}
		t.Run(name, func(t *testing.T) {
			f, _, base := invocationPGFixture(t)
			ctx := context.Background()
			calls := 0
			var seen map[string]any
			width, height := 1536, 864
			if !match {
				width, height = 16, 16
			}
			var b bytes.Buffer
			_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, width, height)))
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				_ = json.NewDecoder(r.Body).Decode(&seen)
				_ = json.NewEncoder(w).Encode(map[string]any{"id": "synthetic-dimension-receipt", "base_resp": map[string]any{"status_code": 0}, "data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(b.Bytes())}}})
			}))
			defer provider.Close()
			f.a.Gateway.Image = gateway.Channel{Endpoint: provider.URL, Model: "image-01", APIKey: "synthetic-only", AllowHTTP: true}
			f.a.Gateway.ImageProtocol = "minimax"
			s := builtinSettingImageSampleV102()
			_, in := settingImageRequest(t)
			in.SkillRef = methodRef(s)
			in.InvocationID = uuid.NewString()
			in.BranchID = base.BranchID
			in.Targets = base.Targets
			in.Budget.MaxOutputTokens = 8192
			id := uuid.NewString()
			old := builtinSettingImageSampleV101()
			methodApply(t, f, methodPreviewCommand(t, f, "install.add", id, methodRef(old)))
			original := methodApply(t, f, methodPreviewCommand(t, f, "install.enable", id, methodRef(old)))
			var lockBefore, lockAfter []byte
			if e := f.s.Pool.QueryRow(ctx, `SELECT payload FROM runtime_method_dependency_locks WHERE id=$1`, original.DependencyLockID).Scan(&lockBefore); e != nil {
				t.Fatal(e)
			}
			api := httptest.NewServer(f.svc.Handler())
			defer api.Close()
			query := url.Values{"projectId": {f.project.ID}, "kind": {"install.select_version"}, "installId": {id}, "targetRef": {methodRef(s)}}
			selectionResponse, e := api.Client().Get(api.URL + "/method-installs/preview?" + query.Encode())
			if e != nil {
				t.Fatal(e)
			}
			var selection MethodInstallPreview
			if e = json.NewDecoder(selectionResponse.Body).Decode(&selection); e != nil || selectionResponse.StatusCode != http.StatusOK || !selection.Ready {
				t.Fatal("actual size preview", e, selectionResponse.StatusCode)
			}
			selectionResponse.Body.Close()
			diff := requireDiff(t, selection.Differences, "execution.stage.size.changed")
			if diff.Before != nil || diff.After != "1536x864" || !strings.Contains(diff.Name, "图像尺寸") {
				t.Fatal(diff)
			}
			writeSettingImageWire(t, "method-preview-v101-to-v102-"+name, selection)
			lock := methodApply(t, f, methodPreviewCommand(t, f, "install.select_version", id, methodRef(s)))
			if e := f.s.Pool.QueryRow(ctx, `SELECT payload FROM runtime_method_dependency_locks WHERE id=$1`, original.DependencyLockID).Scan(&lockAfter); e != nil || !bytes.Equal(lockBefore, lockAfter) {
				t.Fatal("old dependency lock changed", e)
			}
			in.MethodSelection = MethodSelection{InstallID: id, ExpectedRevision: lock.Revision, DependencyLockID: lock.DependencyLockID}
			response, e := api.Client().Post(api.URL+"/projects/"+f.project.ID+"/skill-invocation-preview", "application/json", bytes.NewReader(marshal(in)))
			if e != nil {
				t.Fatal(e)
			}
			defer response.Body.Close()
			var preview SkillInvocationPreviewV1
			if e = json.NewDecoder(response.Body).Decode(&preview); e != nil || response.StatusCode != 200 || preview.Compilation.Spec.Tasks[1].Size != "1536x864" {
				t.Fatal("actual preview omitted dimensions", e, response.StatusCode)
			}
			writeSettingImageWire(t, "preview-v102-"+name, preview)
			writeSettingImageWire(t, "request-v102-"+name, in)
			admission, e := f.a.Repo.CreateSkillInvocation(ctx, f.scope, CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway)
			if e != nil || admission.State != "accepted" {
				t.Fatal(admission, e)
			}
			tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
			if e != nil || len(tick.Dispatch) != 1 {
				t.Fatal(tick, e)
			}
			if result := invocationExecute(t, f, tick.Dispatch[0]); result.Outcome != "completed" {
				t.Fatal(result)
			}
			invocationAccept(t, f, in.InvocationID, "setting")
			tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
			if e != nil || len(tick.Dispatch) != 1 {
				t.Fatal(tick, e)
			}
			run, e := f.a.Repo.Get(ctx, tick.Dispatch[0].RunID)
			if e != nil || run.Size != "1536x864" {
				t.Fatal("frozen size lost before provider", e)
			}
			result := invocationExecute(t, f, tick.Dispatch[0])
			if calls != 1 || seen["width"] != float64(1536) || seen["height"] != float64(864) {
				t.Fatal("actual provider controls wrong", calls, seen)
			}
			prompt, _ := seen["prompt"].(string)
			if strings.Count(prompt, "LOCAL HTTP MOCK candidate") != 1 || utf8.RuneCountInString(prompt) > 1500 {
				t.Fatal("accepted source duplicated or oversized", len(prompt))
			}
			writeSettingImageWire(t, "actual-provider-request-v102-"+name, seen)
			var imageArtifacts int
			if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM production_artifacts WHERE run_id=$1 AND contract_passed`, run.ID).Scan(&imageArtifacts); e != nil {
				t.Fatal(e)
			}
			if match {
				if result.Outcome != "completed" || imageArtifacts != 1 {
					t.Fatal(result, imageArtifacts)
				}
			} else {
				if result.Outcome != "failed" || !strings.Contains(result.Reason, "IMAGE_SIZE_CONTRACT_MISMATCH") || imageArtifacts != 0 {
					t.Fatal("wrong pixel output became candidate", result, imageArtifacts)
				}
				attempt, e := f.a.Repo.Attempt(ctx, run.ID+"-step-0001")
				if e != nil || len(attempt.Result.ArtifactRefs) != 0 || attempt.Result.Outcome != "confirmed_failed" {
					t.Fatal("mismatch registered asset or lost outcome", e, attempt.Result)
				}
				saved, e := f.a.loadSpool(attempt.OperationID)
				if e != nil || len(saved.Artifacts) != 1 || !bytes.Equal(saved.Artifacts[0].Data, b.Bytes()) {
					t.Fatal("original mismatched bytes not preserved", e)
				}
				attempt.Result = saved
				recovered, e := f.a.finalize(ctx, run, attempt)
				if e != nil || recovered.Outcome != "failed" || !strings.Contains(recovered.Reason, "IMAGE_SIZE_CONTRACT_MISMATCH") || len(recovered.Result.ArtifactRefs) != 0 || calls != 1 {
					t.Fatal("spool recovery bypassed pixel contract or reposted", recovered, e)
				}
			}
			writeSettingImageWire(t, "image-result-v102-"+name, result)
		})
	}
}
