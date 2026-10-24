package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/creativeteam"
	"orafo/internal/drama"
	"orafo/internal/gateway"
)

func dramaPolicyTestScope() Scope {
	return Scope{WorkspaceID: "11111111-1111-4111-8111-111111111111", ProjectID: "22222222-2222-4222-8222-222222222222", BranchID: "33333333-3333-4333-8333-333333333333", ActorID: "44444444-4444-4444-8444-444444444444"}
}
func TestDramaPreparePolicyPureCapsIdentityAndNoProfessionalPrompt(t *testing.T) {
	scope := dramaPolicyTestScope()
	target := "55555555-5555-4555-8555-555555555555"
	task, _ := drama.Task("episode.draft")
	legacy, e := assembleDramaPreparePolicy(scope, target, task, creativeteam.RuntimeBinding{Legacy: true})
	if e != nil || !legacy.Available || legacy.DefinitionSource != "legacy_builtin" || legacy.DefinitionRef != nil || len(legacy.Limits) != 11 {
		t.Fatal(legacy, e)
	}
	for key, value := range creativeteam.HardLimits() {
		if legacy.Limits[key] != int(value) {
			t.Fatal("legacy hard ceiling drift", key)
		}
	}
	d := creativeTeamTestDefinition("episode_writer", "developer-only-private-professional-text")
	d.Limits["maxModelSteps"] = 2
	d.Limits["outputTokenLimit"] = 1200
	d.Limits["deadlineMs"] = 120000
	ref := creativeteam.Ref{Kind: creativeteam.DefinitionKind, ID: d.PersonaID, Revision: 3, Digest: creativeteam.Digest(marshal(d))}
	team := creativeteam.RuntimeBinding{DefinitionRef: &ref, Definition: &d, MemberName: "林序"}
	policy, e := assembleDramaPreparePolicy(scope, target, task, team)
	if e != nil || policy.DefinitionSource != "creative_team" || policy.DefinitionRef == nil || *policy.DefinitionRef != ref || policy.Limits["maxModelSteps"] != 2 || policy.Limits["outputTokenLimit"] != 1200 || policy.Limits["deadlineMs"] != 120000 || policy.PolicyDigest == legacy.PolicyDigest {
		t.Fatal(policy, e)
	}
	if strings.Contains(string(marshal(policy)), d.ProfessionalPrompt) || strings.Contains(string(marshal(policy)), "professionalPrompt") {
		t.Fatal("public policy leaked private definition")
	}
	for _, changed := range []Scope{{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, ActorID: uuid.NewString()}, {WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: uuid.NewString(), ActorID: scope.ActorID}, {WorkspaceID: scope.WorkspaceID, ProjectID: uuid.NewString(), BranchID: scope.BranchID, ActorID: scope.ActorID}} {
		other, e := assembleDramaPreparePolicy(changed, target, task, team)
		if e != nil || other.PolicyDigest == policy.PolicyDigest {
			t.Fatal("policy digest not scoped", other, e)
		}
	}
	other, e := assembleDramaPreparePolicy(scope, uuid.NewString(), task, team)
	if e != nil || other.PolicyDigest == policy.PolicyDigest {
		t.Fatal("policy digest omitted target", other, e)
	}
	other, e = assembleDramaPreparePolicy(scope, target, task, team)
	if e != nil || other.PolicyDigest != policy.PolicyDigest {
		t.Fatal("same policy is unstable", other, e)
	}
	for _, bad := range []creativeteam.RuntimeBinding{{Legacy: true, Definition: &d}, {DefinitionRef: &ref}, {DefinitionRef: &ref, Definition: &d, Legacy: true}} {
		if _, e = assembleDramaPreparePolicy(scope, target, task, bad); e == nil {
			t.Fatal("malformed binding became public ready policy")
		}
	}
	short := d
	short.Limits = map[string]int64{}
	for key, value := range d.Limits {
		short.Limits[key] = value
	}
	short.Limits["deadlineMs"] = 500
	shortRef := ref
	shortRef.Digest = creativeteam.Digest(marshal(short))
	if _, e = assembleDramaPreparePolicy(scope, target, task, creativeteam.RuntimeBinding{Definition: &short, DefinitionRef: &shortRef}); e == nil {
		t.Fatal("subsecond cap advertised an impossible integer-second budget")
	}
	task.TaskType = "final_qc.evidence_review"
	if _, e = assembleDramaPreparePolicy(scope, target, task, team); e == nil {
		t.Fatal("unimplemented task advertised")
	}
}

func TestDramaPreparedPublicUsesOriginalSnapshotAndOmitsTeamInternals(t *testing.T) {
	d := creativeTeamTestDefinition("episode_writer", "private-professional-never-returned")
	r := creativeteam.Recipe{WorkType: "short_drama", Description: "private-full-team-recipe"}
	original := DramaPrepared{CommandID: uuid.NewString(), RoleID: "episode_writer", InputDigest: strings.Repeat("a", 64), CreativeTeam: &creativeteam.RuntimeBinding{Definition: &d, Recipe: &r}, InputVector: map[string]any{"original": "kept"}, Resources: []DramaFrozenResource{{InputRefID: "script-source", Data: json.RawMessage(`{"original":"source"}`)}}, DefinitionSourceDigest: strings.Repeat("b", 64), PreparationPolicy: &DramaPreparePolicy{PolicyDigest: strings.Repeat("c", 64), DefinitionSource: "creative_team"}}
	public := dramaPreparedPublic(original)
	raw := marshal(public)
	for _, private := range []string{"creativeTeam", "professionalPrompt", d.ProfessionalPrompt, r.Description} {
		if bytes.Contains(raw, []byte(private)) {
			t.Fatal("private configuration leaked", private, string(raw))
		}
	}
	if public.CommandID != original.CommandID || public.InputDigest != original.InputDigest || public.DefinitionSourceDigest != original.DefinitionSourceDigest || public.PreparationPolicy.PolicyDigest != original.PreparationPolicy.PolicyDigest || !reflect.DeepEqual(public.Resources, original.Resources) || !reflect.DeepEqual(public.InputVector, original.InputVector) {
		t.Fatal("original public preparation changed")
	}
	original.PreparationPolicy = nil
	if dramaPreparedPublic(original).PreparationPolicy != nil {
		t.Fatal("legacy prepare was silently filled with current policy")
	}
}

func TestDramaPreparePolicyHTTPRejectsMalformedQueryBeforeStorage(t *testing.T) {
	s := &Service{}
	valid := "projectId=" + uuid.NewString() + "&branchId=" + uuid.NewString() + "&targetObjectId=" + uuid.NewString() + "&taskType=episode.draft"
	for _, query := range []string{valid + "&taskType=script.audit", valid + "&professionalPrompt=secret", strings.Replace(valid, "branchId=", "omittedBranch=", 1), "projectId=%zz", strings.Replace(valid, "taskType=episode.draft", "taskType=", 1)} {
		w := httptest.NewRecorder()
		s.dramaPreparePolicyHTTP(w, httptest.NewRequest("GET", "/drama-agents/v1/prepare-policy?"+query, nil))
		if w.Code != 400 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("malformed query reached storage or was cached", w.Code, w.Body.String())
		}
	}
}

func TestDramaPreparePolicyPGCurrentCapsZeroWritesAndAuthority(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("她打开信封，读到一句相反的消息。")
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	counts := func() []int {
		t.Helper()
		v := make([]int, 4)
		if e := s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM drama_agent_prepares),(SELECT count(*) FROM creative_team_commands)`).Scan(&v[0], &v[1], &v[2], &v[3]); e != nil {
			t.Fatal(e)
		}
		return v
	}
	before := counts()
	legacy, e := a.Repo.DramaPreparePolicy(ctx, scope, target, "episode.draft")
	if e != nil || legacy.DefinitionSource != "legacy_builtin" {
		t.Fatal(legacy, e)
	}
	if !reflect.DeepEqual(before, counts()) {
		t.Fatal("policy GET wrote business state")
	}
	d := creativeTeamTestDefinition("episode_writer", "private policy body")
	d.Limits["maxModelSteps"] = 2
	d.Limits["maxContextBytes"] = 120000
	d.Limits["outputTokenLimit"] = 1200
	d.Limits["deadlineMs"] = 120000
	ref := creativeTeamTestPublish(t, s, p, d, 0, 0)
	before = counts()
	policy, e := a.Repo.DramaPreparePolicy(ctx, scope, target, "episode.draft")
	if e != nil || policy.DefinitionRef == nil || *policy.DefinitionRef != ref || policy.Limits["maxModelSteps"] != 2 || policy.PolicyDigest == legacy.PolicyDigest {
		t.Fatal(policy, e)
	}
	if !reflect.DeepEqual(before, counts()) {
		t.Fatal("custom policy GET wrote business state")
	}
	if _, e = a.Repo.DramaPreparePolicy(ctx, scope, target, "final_qc.evidence_review"); e == nil {
		t.Fatal("unavailable task returned ready")
	}
	if _, e = a.Repo.DramaPreparePolicy(ctx, scope, uuid.NewString(), "episode.draft"); e == nil {
		t.Fatal("missing target returned ready")
	}
	wrong := scope
	wrong.BranchID = uuid.NewString()
	if _, e = a.Repo.DramaPreparePolicy(ctx, wrong, target, "episode.draft"); e == nil {
		t.Fatal("other branch returned target policy")
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.DramaPreparePolicy(ctx, scope, target, "episode.draft"); e == nil {
		t.Fatal("revoked member read preparation policy")
	}
}

func TestDramaPreparePolicyPGDefinitionStopAndArchivedTarget(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("她把信折回原样。")
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	ref := creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition("episode_writer", "保留原作品与任务权限。"), 0, 0)
	if _, e := s.ActCreativeTeamDocument(ctx, p, ref.Kind, ref.ID, creativeteam.ActionInput{CommandID: uuid.NewString(), Action: "disable", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 1}); e != nil {
		t.Fatal(e)
	}
	if _, e := a.Repo.DramaPreparePolicy(ctx, scope, target, "episode.draft"); e == nil {
		t.Fatal("explicitly disabled definition returned ready")
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, project.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := a.Repo.DramaPreparePolicy(ctx, scope, target, "script.audit"); e == nil {
		t.Fatal("archived project returned ready legacy policy")
	}
}

func TestDramaPreparePolicyPGHTTPStaleDigestAndOriginalPublicRecovery(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("她发现信中只留下了落款。")
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: "http://127.0.0.1:1", Model: "prepare-policy-never-dispatched", APIKey: "isolated-no-send", AllowHTTP: true}}
	_, route, e := a.Gateway.MethodConfiguration("text.generate")
	if e != nil {
		t.Fatal(e)
	}
	handler := personalTestService(t, a, p).Handler()
	get := func(path string) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatalf("GET %s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	policyPath := "/drama-agents/v1/prepare-policy?projectId=" + project.ID + "&branchId=" + project.BranchID + "&targetObjectId=" + target + "&taskType=episode.draft"
	var legacy DramaPreparePolicy
	if e = json.Unmarshal(get(policyPath), &legacy); e != nil || legacy.DefinitionSource != "legacy_builtin" {
		t.Fatal(legacy, e)
	}
	persona, _ := creativeteam.PersonaByID("episode_writer")
	d := persona.Definition
	d.ProfessionalPrompt = "private-professional-version-one-never-returned"
	firstRef := creativeTeamTestPublish(t, s, p, d, 0, 0)
	stale := dramaE2EPrepare(target, "episode.draft")
	stale.ExpectedPolicyDigest = legacy.PolicyDigest
	if _, e = a.Repo.PrepareDrama(ctx, scope, stale, route); e == nil {
		t.Fatal("GET-to-POST configuration change bypassed expectedPolicyDigest")
	}
	var count int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM drama_agent_prepares`).Scan(&count); e != nil || count != 0 {
		t.Fatal("stale policy request persisted preparation", count, e)
	}
	var policy DramaPreparePolicy
	if e = json.Unmarshal(get(policyPath), &policy); e != nil || policy.DefinitionRef == nil || *policy.DefinitionRef != firstRef {
		t.Fatal(policy, e)
	}
	in := dramaE2EPrepare(target, "episode.draft")
	in.ExpectedPolicyDigest = policy.PolicyDigest
	// Match the ordinary creator's original requested budget against the current
	// policy; all three budget-coupled limits stay equal after the intersection.
	for key, value := range in.Limits {
		if cap, ok := policy.Limits[key]; ok && value > cap {
			in.Limits[key] = cap
		}
	}
	in.Budget.MaxSteps = in.Limits["maxModelSteps"]
	in.Budget.MaxOutputTokens = in.Limits["outputTokenLimit"]
	in.Budget.MaxDurationSeconds = in.Limits["deadlineMs"] / 1000
	in.Limits["deadlineMs"] = in.Budget.MaxDurationSeconds * 1000
	input := dramaPrepareHTTP{ProjectID: project.ID, BranchID: project.BranchID, DramaPrepareRequest: in}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("POST", "/drama-agents/v1/plans/prepare", bytes.NewReader(marshal(input))))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	firstWire := append([]byte{}, w.Body.Bytes()...)
	var prepared DramaPreparedPublic
	if e = json.Unmarshal(firstWire, &prepared); e != nil || prepared.PreparationPolicy == nil || prepared.PreparationPolicy.PolicyDigest != policy.PolicyDigest {
		t.Fatal(prepared, e)
	}
	if prepared.Request.Limits["maxContextBytes"] != 131072 || prepared.Request.Budget.MaxOutputTokens != prepared.Request.Limits["outputTokenLimit"] || prepared.Request.Budget.MaxSteps != prepared.Request.Limits["maxModelSteps"] || prepared.Request.Budget.MaxDurationSeconds*1000 != prepared.Request.Limits["deadlineMs"] {
		t.Fatal("default activated definition or creator budget intersection drift", prepared.Request)
	}
	for _, secret := range []string{"creativeTeam", "professionalPrompt", d.ProfessionalPrompt} {
		if bytes.Contains(firstWire, []byte(secret)) {
			t.Fatal("ordinary prepare exposed developer definition", secret)
		}
	}
	var stored []byte
	if e = s.Pool.QueryRow(ctx, `SELECT snapshot FROM drama_agent_prepares WHERE command_id=$1`, in.CommandID).Scan(&stored); e != nil || !bytes.Contains(stored, []byte(d.ProfessionalPrompt)) {
		t.Fatal("private original snapshot lost professional section", e)
	}
	d.ProfessionalPrompt = "private-professional-version-two"
	creativeTeamTestPublish(t, s, p, d, 1, 1)
	originalWire := get("/drama-agents/v1/prepares/" + in.CommandID + "?projectId=" + project.ID + "&branchId=" + project.BranchID)
	if !bytes.Equal(bytes.TrimSpace(firstWire), bytes.TrimSpace(originalWire)) {
		t.Fatal("original preparation recovery recomputed new active policy", string(originalWire))
	}
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&count); e != nil || count != 0 {
		t.Fatal("policy/prepare/read created an unapproved Runtime", count, e)
	}
}
