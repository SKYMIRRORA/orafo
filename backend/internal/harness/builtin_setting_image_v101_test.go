package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestBuiltinSettingImageV101ImmutableVersionAndDeclaredBudget(t *testing.T) {
	old, err := ResolveSkill("orafo.setting-image-sample@1.0.0")
	if err != nil || methodSkillHash(old) != "c60d7f36a1b124c952ceb3ea92566666d0ca61a91cf2460dd732c21b6524bac1" {
		t.Fatal("published 1.0.0 changed", err)
	}
	s, err := ResolveSkill("orafo.setting-image-sample@1.0.1")
	if err != nil || !ValidateMethod(s, nil).Valid {
		t.Fatal("new version invalid", err)
	}
	if methodSkillHash(old) == methodSkillHash(s) || old.Execution.Stages[0].Budget.MaxOutputTokens != 1000 || s.Execution.Stages[0].Budget.MaxOutputTokens != 4096 || s.Execution.Stages[1].Budget.MaxOutputTokens != 1000 {
		t.Fatal("version/budget declarations lost")
	}
	if !strings.Contains(s.Execution.Stages[0].Instructions, "300—500") || !strings.Contains(s.Execution.Stages[0].Instructions, "完整") {
		t.Fatal("bounded complete output instructions lost")
	}
	_, in := settingImageRequest(t)
	in.SkillRef = methodRef(s)
	for _, cap := range []int{4096, 5095, 5096, 8192} {
		in.Budget.MaxOutputTokens = cap
		compiled, e := CompileSkillInvocation(s, in)
		if cap < 5096 {
			if e == nil {
				t.Fatal("insufficient total cap silently raised", cap)
			}
			continue
		}
		if e != nil || compiled.Spec.Budget.MaxOutputTokens != cap || compiled.Spec.Tasks[0].Budget.MaxOutputTokens != 4096 || compiled.Spec.Tasks[1].Budget.MaxOutputTokens != 1000 {
			t.Fatal("declared budget changed", cap, e)
		}
	}
	writeSettingImageWire(t, "definition-v101", s)
	writeSettingImageWire(t, "definition-v100-unchanged", old)
}

func TestBuiltinSettingImageV101PGExplicitInstallPreviewAndOriginalAdmission(t *testing.T) {
	f, _, base := invocationPGFixture(t)
	ctx := context.Background()
	old, in := settingImageRequest(t)
	in.Targets = base.Targets
	in.BranchID = base.BranchID
	in.Budget.MaxOutputTokens = 8192
	oldID := uuid.NewString()
	methodApply(t, f, methodPreviewCommand(t, f, "install.add", oldID, methodRef(old)))
	oldLock := methodApply(t, f, methodPreviewCommand(t, f, "install.enable", oldID, methodRef(old)))
	in.MethodSelection = MethodSelection{InstallID: oldID, ExpectedRevision: oldLock.Revision, DependencyLockID: oldLock.DependencyLockID}
	preview, e := f.a.Repo.PreviewSkillInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	oldRequest := CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}
	original, e := f.a.Repo.CreateSkillInvocation(ctx, f.scope, oldRequest, f.a.Gateway)
	if e != nil || original.State != "accepted" {
		t.Fatal(original, e)
	}
	page, e := f.a.Repo.MethodSourcePage(ctx, f.scope, old.ID, "")
	if e != nil || len(page.Versions) != 5 || page.Versions[0].Version != "1.0.4" || page.Versions[1].Version != "1.0.3" || page.Versions[2].Version != "1.0.2" || page.Versions[3].Version != "1.0.1" || page.Versions[4].Version != "1.0.0" {
		t.Fatal(page, e)
	}
	writeSettingImageWire(t, "version-page-two-fixed-versions", page)
	afterCursor, e := f.a.Repo.MethodSourcePage(ctx, f.scope, old.ID, "1.0.1")
	if e != nil || len(afterCursor.Versions) != 1 || afterCursor.Versions[0].Version != "1.0.0" {
		t.Fatal(afterCursor, e)
	}
	catalog, e := f.a.Repo.MethodSourcePage(ctx, f.scope, "", "")
	if e != nil {
		t.Fatal(e)
	}
	n := 0
	for _, source := range catalog.Sources {
		if source.ID == old.ID {
			n++
			if source.AvailableVersions != 5 {
				t.Fatal(source)
			}
		}
	}
	if n != 1 {
		t.Fatal("catalog duplicated method identity", n)
	}
	oldPreview, e := f.a.Repo.PreviewSkillInvocation(ctx, f.scope, oldRequest.Request, f.a.Gateway)
	if e != nil || oldPreview.DependencyLock.Skill.Version != "1.0.0" || oldPreview.DependencyLock.Skill.Execution.Stages[0].Budget.MaxOutputTokens != 1000 {
		t.Fatal("catalog silently upgraded old installation", e)
	}
	// One project has one install identity per method. Changing that selection
	// is explicit; already admitted invocations retain their original lock.
	s, _ := ResolveSkill("orafo.setting-image-sample@1.0.1")
	newID := oldID
	newLock := methodApply(t, f, methodPreviewCommand(t, f, "install.select_version", newID, methodRef(s)))
	in.InvocationID = uuid.NewString()
	in.SkillRef = methodRef(s)
	in.MethodSelection = MethodSelection{InstallID: newID, ExpectedRevision: newLock.Revision, DependencyLockID: newLock.DependencyLockID}
	prefix := "/projects/" + f.project.ID
	in.Budget.MaxOutputTokens = 4096
	bad := f.http(http.MethodPost, prefix+"/skill-invocation-preview", in)
	if bad.Code == 200 {
		t.Fatal("insufficient total admitted")
	}
	in.Budget.MaxOutputTokens = 8192
	response := f.http(http.MethodPost, prefix+"/skill-invocation-preview", in)
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &preview) != nil {
		t.Fatal(response.Code, response.Body.String())
	}
	if preview.DependencyLock.Skill.Version != "1.0.1" || preview.DependencyLock.Skill.Execution.Stages[0].Budget.MaxOutputTokens != 4096 {
		t.Fatal("preview lost fixed new version")
	}
	request := CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}
	response = f.http(http.MethodPost, prefix+"/skill-invocations", request)
	if response.Code != 202 {
		t.Fatal(response.Code, response.Body.String())
	}
	get := f.http(http.MethodGet, prefix+"/branches/"+in.BranchID+"/skill-invocation-admissions/"+in.InvocationID, nil)
	var receipt SkillInvocationAdmissionV1
	if get.Code != 200 || json.Unmarshal(get.Body.Bytes(), &receipt) != nil || receipt.State != "accepted" || receipt.RequestHash != imageHash([]byte(receipt.CanonicalRequest)) || receipt.Request.Request.SkillRef != methodRef(s) {
		t.Fatal("new original receipt invalid", get.Code)
	}
	oldAgain, e := f.a.Repo.SkillInvocationAdmission(ctx, f.scope, oldRequest.Request.InvocationID)
	if e != nil || string(marshal(oldAgain)) != string(marshal(original)) {
		t.Fatal("old admitted request was upgraded", e)
	}
	if methodSkillHash(oldPreview.DependencyLock.Skill) != "c60d7f36a1b124c952ceb3ea92566666d0ca61a91cf2460dd732c21b6524bac1" {
		t.Fatal("prior frozen lock changed")
	}
	writeSettingImageWire(t, "preview-v101", preview)
	writeSettingImageWire(t, "create-v101", request)
	writeSettingImageWire(t, "admission-v101", receipt)
	writeSettingImageWire(t, "admission-v100-unchanged", oldAgain)
	if f.calls.Load() != 0 {
		t.Fatal("preview/admission invoked provider")
	}
}
