package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func writeSettingImageWire(t *testing.T, name string, value any) {
	t.Helper()
	if dir := os.Getenv("ORAFO_BUILTIN_WIRE_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		body, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, name+".json"), append(body, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func settingImageRequest(t *testing.T) (Skill, SkillInvocationRequestV1) {
	t.Helper()
	s, err := ResolveSkill("orafo.setting-image-sample@1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	in := invocationRequestFixture(s)
	in.Goal = "整理一份设定并制作一张待检查的图片"
	in.Bindings = map[string]Binding{
		"sourceText": {Value: "雨后小书店的木窗与手写营业牌", Source: "user", Revision: 1},
		"audience":   {Value: "喜欢安静日常的成年读者", Source: "user", Revision: 1},
	}
	return s, in
}

func TestBuiltinSettingImageDefinitionDefaultsAndExplicitScalars(t *testing.T) {
	s, in := settingImageRequest(t)
	if validation := ValidateMethod(s, nil); !validation.Valid {
		t.Fatal(validation)
	}
	if len(s.Execution.Stages) != 2 || !s.Execution.Stages[0].RequiresReview || !s.Execution.Stages[1].RequiresReview || len(s.Tools) != 0 {
		t.Fatal("bounded human-reviewed stages lost")
	}
	before := string(marshal(in))
	compiled, err := CompileSkillInvocation(s, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range compiled.Spec.Tasks {
		for _, value := range []string{"雨后小书店", "成年读者", "画面气质：克制写实", "细节程度：3 级", "保留朴素日常感：true"} {
			if !strings.Contains(task.Goal, value) {
				t.Fatal("declared input/default not compiled", task.LocalID, value)
			}
		}
	}
	if before != string(marshal(in)) {
		t.Fatal("defaults mutated original request")
	}
	if compiled.Spec.Tasks[1].DependsOn[0] != "setting" || compiled.TextInputs["picture"][0].StageID != "setting" {
		t.Fatal("accepted upstream handoff missing")
	}
	writeSettingImageWire(t, "definition", s)
	writeSettingImageWire(t, "default-compilation", compiled)
	in.Bindings["tone"] = Binding{Value: "柔和手绘", Source: "user"}
	in.Bindings["detail"] = Binding{Value: float64(0), Unit: "级", Source: "user"}
	in.Bindings["plain"] = Binding{Value: false, Source: "user"}
	s.Inputs = append(s.Inputs, Variable{Name: "optionalNote", Type: "text", Default: &Binding{Value: "fallback-marker", Source: "method-default"}})
	s.Instructions += "\n补充：{{optionalNote}}"
	in.Bindings["optionalNote"] = Binding{Value: "", Source: "user"}
	compiled, err = CompileSkillInvocation(s, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range compiled.Spec.Tasks {
		if !strings.Contains(task.Goal, "细节程度：0 级") || !strings.Contains(task.Goal, "保留朴素日常感：false") || strings.Contains(task.Goal, "fallback-marker") {
			t.Fatal("explicit zero/false/empty replaced by defaults")
		}
	}
	old, _ := ResolveSkill("orafo.research-draft@1.0.0")
	if methodSkillHash(old) != "59410934b89ea03a73ca7df892543c84e4c5242e05a2c865e7cff2b68f8af58d" {
		t.Fatal("legacy published hash changed")
	}
	for _, old := range BuiltinSkills() {
		if old.ID != "orafo.setting-image-sample" && old.Execution != nil {
			t.Fatal("legacy execution silently changed")
		}
	}
}

func TestBuiltinSettingImageRejectsInvalidDeclaredDefaultsBeforePublishing(t *testing.T) {
	for name, mutate := range map[string]func(*Skill){
		"enum":       func(s *Skill) { s.Inputs[2].Default.Value = "未声明气质" },
		"unit":       func(s *Skill) { s.Inputs[3].Default.Unit = "秒" },
		"non-finite": func(s *Skill) { s.Inputs[3].Default.Value = math.NaN() },
		"boolean":    func(s *Skill) { s.Inputs[4].Default.Value = "false" },
	} {
		t.Run(name, func(t *testing.T) {
			s, in := settingImageRequest(t)
			mutate(&s)
			// Explicit overrides cannot conceal an invalid published declaration.
			in.Bindings["tone"] = Binding{Value: "克制写实"}
			in.Bindings["detail"] = Binding{Value: float64(3), Unit: "级"}
			in.Bindings["plain"] = Binding{Value: false}
			if ValidateMethod(s, nil).Valid {
				t.Fatal("invalid default passed publication validation")
			}
			if _, err := CompileSkillInvocation(s, in); err == nil {
				t.Fatal("invalid declared default reached compilation")
			}
		})
	}
	s, in := settingImageRequest(t)
	in.Bindings["detail"] = Binding{Value: float64(3), Unit: "秒", Source: "user"}
	if _, err := CompileSkillInvocation(s, in); err == nil {
		t.Fatal("explicit wrong unit accepted")
	}
}

func TestBuiltinSettingImagePGInstalledPreviewAdmissionAndAuthority(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	f.svc.SetStoryOutlineReauthenticate(func(req *http.Request, edit bool) (string, string, error) {
		if err := productionAuthority(req.Context(), f.s.Pool, f.scope, f.p.UserID, edit); err != nil {
			return "", "", err
		}
		return f.p.WorkspaceID, f.p.UserID, nil
	})
	f.a.Gateway.Image = gateway.Channel{Endpoint: f.a.Gateway.Text.Endpoint, Model: "mock-image", APIKey: "mock-only", AllowHTTP: true}
	s, in := settingImageRequest(t)
	page, err := f.a.Repo.MethodSourcePage(ctx, f.scope, s.ID, "")
	if err != nil || len(page.Versions) != 5 || page.Versions[0].Version != "1.0.4" || page.Versions[1].Version != "1.0.3" || page.Versions[2].Version != "1.0.2" || page.Versions[3].Version != "1.0.1" || page.Versions[4].Version != "1.0.0" {
		t.Fatal("actual builtin not discoverable", page, err)
	}
	writeSettingImageWire(t, "source-page", page)
	installID := uuid.NewString()
	added := methodApply(t, f, methodPreviewCommand(t, f, "install.add", installID, methodRef(s)))
	picture := uuid.NewString()
	_, err = f.s.Execute(ctx, f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.create", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Payload: marshal(domain.Row{"id": picture, "type": "image", "title": "单图试样落点", "content": ""})})
	if err != nil {
		t.Fatal(err)
	}
	in.BranchID = f.project.BranchID
	in.Targets = map[string]SkillInvocationTargetV1{"writing": {ObjectID: f.scope.ObjectIDs[0], ExpectedRevision: 1}, "picture": {ObjectID: picture, ExpectedRevision: 1}}
	in.MethodSelection = MethodSelection{InstallID: installID, ExpectedRevision: added.Revision, DependencyLockID: uuid.NewString()}
	prefix := "/projects/" + f.project.ID
	if response := f.http(http.MethodPost, prefix+"/skill-invocation-preview", in); response.Code == 200 {
		t.Fatal("disabled install previewed generation")
	}
	enabled := methodApply(t, f, methodPreviewCommand(t, f, "install.enable", installID, methodRef(s)))
	in.MethodSelection = MethodSelection{InstallID: installID, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}
	response := f.http(http.MethodPost, prefix+"/skill-invocation-preview", in)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	var preview SkillInvocationPreviewV1
	if err = json.Unmarshal(response.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.DependencyLock.Skill.Inputs[4].Default.Value != true || preview.DependencyLock.Skill.Inputs[3].Default.Unit != "级" {
		t.Fatal("preview lost frozen default origin")
	}
	writeSettingImageWire(t, "request", in)
	writeSettingImageWire(t, "preview", preview)
	request := CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}
	response = f.http(http.MethodPost, prefix+"/skill-invocations", request)
	if response.Code != 202 {
		t.Fatal(response.Code, response.Body.String())
	}
	writeSettingImageWire(t, "create", request)
	response = f.http(http.MethodGet, prefix+"/branches/"+in.BranchID+"/skill-invocation-admissions/"+in.InvocationID, nil)
	var receipt SkillInvocationAdmissionV1
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &receipt) != nil || receipt.State != "accepted" || receipt.RequestHash != imageHash([]byte(receipt.CanonicalRequest)) {
		t.Fatal("full original admission missing", response.Code)
	}
	if _, inserted := receipt.Request.Request.Bindings["plain"]; inserted {
		t.Fatal("default was forged into original user request")
	}
	writeSettingImageWire(t, "accepted", receipt)
	if f.calls.Load() != 0 {
		t.Fatal("preview/admission called provider")
	}
	if _, err = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); err != nil {
		t.Fatal(err)
	}
	in.InvocationID = uuid.NewString()
	if response = f.http(http.MethodPost, prefix+"/skill-invocation-preview", in); response.Code != http.StatusForbidden {
		t.Fatal("viewer bypassed existing permission", response.Code, response.Body.String())
	}
}

func TestBuiltinSettingImagePGInvalidDefaultCannotBePublished(t *testing.T) {
	f := newPromptFixture(t)
	f.a.Gateway.Image = gateway.Channel{Endpoint: f.a.Gateway.Text.Endpoint, Model: "mock-image", APIKey: "mock-only", AllowHTTP: true}
	s, _ := settingImageRequest(t)
	s.ID = "project.invalid-default-" + uuid.NewString()
	s.Inputs[4].Default.Value = "not-a-boolean"
	_, err := f.a.Repo.SaveSkill(context.Background(), f.p.WorkspaceID, f.project.ID, f.p.UserID, s, f.a.Gateway)
	var runtimeErr *RuntimeError
	if !errors.As(err, &runtimeErr) || runtimeErr.Code != "METHOD_VALIDATION_FAILED" {
		t.Fatal("invalid declaration bypassed publication validation", err)
	}
	var count int
	if err = f.s.Pool.QueryRow(context.Background(), `SELECT count(*) FROM runtime_skill_versions WHERE id=$1`, s.ID).Scan(&count); err != nil || count != 0 {
		t.Fatal("invalid default persisted as a published method", count, err)
	}
	if f.calls.Load() != 0 {
		t.Fatal("invalid declaration called provider")
	}
}

func TestSkillInvocationPGTargetLocationsNeverBecomeImplicitMaterial(t *testing.T) {
	f, _, in := invocationPGFixture(t)
	ctx := context.Background()
	const titleMarker = "TARGET_TITLE_NOT_MATERIAL"
	const bodyMarker = "TARGET_BODY_NOT_MATERIAL"
	const explicitMarker = "EXPLICIT_SCALAR_ALSO_IN_OLD_TARGET"
	// The same bytes may be legitimate explicit input: do not scrub by value.
	in.Bindings["audience"] = Binding{Value: explicitMarker, Source: "user", Revision: 1}
	for _, target := range in.Targets {
		if _, err := f.s.Pool.Exec(ctx, `UPDATE creative_entities SET title=$2,content=$3 WHERE id=$1`, target.ObjectID, titleMarker, bodyMarker+" "+explicitMarker); err != nil {
			t.Fatal(err)
		}
	}
	assertMaterial := func(phase string, value string) {
		t.Helper()
		if strings.Contains(value, titleMarker) || strings.Contains(value, bodyMarker) {
			t.Fatal(phase + ": output target content injected into provider material")
		}
		if strings.Count(value, explicitMarker) != 1 {
			t.Fatal(phase + ": explicit scalar was lost, duplicated or scrubbed")
		}
	}
	assertChildGoals := func(phase string) {
		t.Helper()
		p, err := f.a.Repo.Production(ctx, in.InvocationID)
		if err != nil {
			t.Fatal(err)
		}
		for _, task := range p.Tasks {
			var raw []byte
			if err = f.s.Pool.QueryRow(ctx, `SELECT data FROM runtime_runs WHERE id=$1`, task.RunID).Scan(&raw); err != nil {
				t.Fatal(err)
			}
			var run Run
			if err = json.Unmarshal(raw, &run); err != nil {
				t.Fatal(err)
			}
			assertMaterial(phase+"/"+task.Spec.LocalID, run.Goal)
			if len(run.Scope.ObjectIDs) != 1 || run.Scope.ObjectIDs[0] != task.Spec.TargetObjectID || task.Frozen.ObjectRevision != 1 || task.Frozen.Title != titleMarker || !strings.Contains(task.Frozen.Content, bodyMarker) {
				t.Fatal("target identity/frozen guard was removed")
			}
			legacy := productionChildRun(p, task)
			if !strings.Contains(legacy.Goal, titleMarker) || !strings.Contains(legacy.Goal, bodyMarker) {
				t.Fatal("ordinary Production semantics changed")
			}
			if string(marshal(run.Brief)) != string(marshal(task.Frozen.Brief)) {
				t.Fatal("Brief guard lost")
			}
		}
	}
	// A local synthetic image transport exercises the production gateway/asset
	// registration. It is not a provider quality or live-model acceptance claim.
	var imageCalls atomic.Int32
	var seenPrompt string
	var pngData bytes.Buffer
	png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		imageCalls.Add(1)
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		seenPrompt, _ = body["prompt"].(string)
		w.Header().Set("Content-Type", "application/json")
		if imageCalls.Load() == 1 {
			w.WriteHeader(400)
			w.Write([]byte(`{"error":{"message":"synthetic known rejection"}}`))
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(pngData.Bytes())}}})
	}))
	defer server.Close()
	// Reinstall the same published source against the actual synthetic endpoint.
	methodApply(t, f, methodPreviewCommand(t, f, "install.disable", in.MethodSelection.InstallID, ""))
	f.a.Gateway.Image.Endpoint = server.URL
	enable := methodPreviewCommand(t, f, "install.enable", in.MethodSelection.InstallID, in.SkillRef)
	lock := methodApply(t, f, enable)
	in.MethodSelection.ExpectedRevision = lock.Revision
	in.MethodSelection.DependencyLockID = lock.DependencyLockID
	preview, e := f.a.Repo.PreviewSkillInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	admission, e := f.a.Repo.CreateSkillInvocation(ctx, f.scope, CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway)
	if e != nil || admission.State != "accepted" {
		t.Fatal(admission, e)
	}
	assertChildGoals("initial")
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	first := tick.Dispatch[0]
	result := invocationExecute(t, f, first)
	if result.Outcome != "completed" {
		t.Fatal(result)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 {
		t.Fatal(tick, e)
	}
	if imageCalls.Load() != 0 {
		t.Fatal("image called before human review")
	}
	confirm := invocationAccept(t, f, in.InvocationID, "outline")
	read, e := f.a.Repo.SkillInvocationInput(ctx, f.scope, in.InvocationID, confirm.MessageID)
	if e != nil || read.State != "received" || string(marshal(read.Request)) != string(marshal(confirm)) {
		t.Fatal(read, e)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	second := tick.Dispatch[0]
	result = invocationExecute(t, f, second)
	if result.Outcome != "failed" {
		t.Fatal(result)
	}
	assertMaterial("initial image provider request", seenPrompt)
	if !strings.Contains(seenPrompt, "LOCAL HTTP MOCK candidate") {
		t.Fatal("actual accepted text bytes absent", seenPrompt)
	}
	original, e := f.a.Repo.SkillInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	if original.PackageState == "complete" || len(original.Results) != 1 {
		t.Fatalf("%+v", original)
	}
	firstProof := string(marshal(original.Results[0]))
	var task ProductionTask
	for _, v := range original.Plan.Tasks {
		if v.Spec.LocalID == "picture" {
			task = v
		}
	}
	redo := SkillInvocationInputV1{SchemaVersion: 1, MessageID: uuid.NewString(), InvocationID: in.InvocationID, Kind: "redo", StageID: "picture", TaskID: task.ID, Generation: task.Generation, RunID: task.RunID, ExpectedPlanRevision: original.Plan.Revision, ExpectedTaskRevision: task.Revision, Text: "只重做这一张，保持已确认设定", ExpectedObjectRevision: 1}
	if _, e = f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, redo); e != nil {
		t.Fatal(e)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if tick.Dispatch[0].TaskID != second.TaskID || tick.Dispatch[0].Generation != 2 || tick.Dispatch[0].RunID == second.RunID {
		t.Fatal("not a target-only new generation", tick)
	}
	assertChildGoals("redo")
	result = invocationExecute(t, f, tick.Dispatch[0])
	if result.Outcome != "completed" {
		t.Fatal(result)
	}
	assertMaterial("redo image provider request", seenPrompt)
	if !strings.Contains(seenPrompt, "LOCAL HTTP MOCK candidate") {
		t.Fatal("redo dropped accepted upstream asset bytes")
	}
	after, e := f.a.Repo.SkillInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || string(marshal(after.Results[0])) != firstProof || after.PackageState == "complete" {
		t.Fatal(after, e)
	}
	invocationAccept(t, f, in.InvocationID, "picture")
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil {
		t.Fatal(e)
	}
	done, e := f.a.Repo.SkillInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || done.PackageState != "complete" || len(done.Results) != 2 || string(marshal(done.Results[0])) != firstProof {
		t.Fatal(done, e)
	}
	settled, e := f.a.Repo.SkillInvocationInput(ctx, f.scope, in.InvocationID, confirm.MessageID)
	if e != nil {
		t.Fatal(e)
	}
	missing, e := f.a.Repo.SkillInvocationInput(ctx, f.scope, in.InvocationID, uuid.NewString())
	if e != nil {
		t.Fatal(e)
	}
	if settled.State != "applied" || missing.State != "not_found" {
		t.Fatal("input recovery regressed", settled.State, missing.State)
	}
	if f.calls.Load() != 1 || imageCalls.Load() != 2 {
		t.Fatal("unexpected provider retries", f.calls.Load(), imageCalls.Load())
	}
}
