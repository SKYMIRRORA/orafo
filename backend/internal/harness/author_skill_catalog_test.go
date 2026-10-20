package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func catalogSave(t *testing.T, f *promptFixture, id, version, status string) Skill {
	t.Helper()
	skill := BuiltinSkills()[0]
	skill.ID = id
	skill.Version = version
	skill.Title = "有来源的旧稿 " + version
	skill.Status = status
	if status == "revoked" || status == "deprecated" {
		skill.Status = "published"
	}
	saved, e := f.a.Repo.SaveSkill(context.Background(), f.scope.WorkspaceID, f.scope.ProjectID, f.scope.ActorID, skill, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if status == "revoked" || status == "deprecated" {
		if e = f.a.Repo.UpdateSkillStatus(context.Background(), f.scope, id, version, status); e != nil {
			t.Fatal(e)
		}
		saved.Status = status
	}
	return saved
}

func catalogState(t *testing.T, f *promptFixture) []byte {
	t.Helper()
	var raw []byte
	e := f.s.Pool.QueryRow(context.Background(), `SELECT jsonb_build_object('skills',coalesce((SELECT jsonb_agg(to_jsonb(s) ORDER BY id,version) FROM runtime_skill_versions s),'[]'::jsonb),'runs',coalesce((SELECT jsonb_agg(to_jsonb(s) ORDER BY id) FROM runtime_runs s),'[]'::jsonb),'installs',coalesce((SELECT jsonb_agg(to_jsonb(s) ORDER BY id) FROM runtime_skill_installs s),'[]'::jsonb),'commands',(SELECT count(*) FROM commands),'events',(SELECT count(*) FROM domain_events))`).Scan(&raw)
	if e != nil {
		t.Fatal(e)
	}
	return raw
}

func TestAuthorSkillCatalogPGAllVersionsFamiliesAndOriginalGuards(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	id := "project.long-history"
	want := map[string]Skill{}
	for i := 0; i < 107; i++ {
		v := fmt.Sprintf("1.0.%03d", i)
		status := []string{"draft", "published", "revoked", "deprecated"}[i%4]
		want[v] = catalogSave(t, f, id, v, status)
	}
	for i := 0; i < 103; i++ {
		catalogSave(t, f, fmt.Sprintf("project.family-%03d", i), "1.0.0", "draft")
	}
	// Equal timestamps must not drop or duplicate entries across pages.
	if _, e := f.s.Pool.Exec(ctx, `UPDATE runtime_skill_versions SET created_at='2025-01-01T00:00:00Z'`); e != nil {
		t.Fatal(e)
	}
	before := catalogState(t, f)
	seen := map[string]bool{}
	cursor := ""
	for {
		page, e := f.a.Repo.AuthorSkillCatalog(ctx, f.scope, id, "", cursor, 17)
		if e != nil {
			t.Fatal(e)
		}
		if len(page.Versions) > 17 || len(page.Sources) != 0 || page.HasMore != (page.NextCursor != "") {
			t.Fatal(page)
		}
		for _, s := range page.Versions {
			if seen[s.Version] || !reflect.DeepEqual(s, want[s.Version]) {
				t.Fatal("changed/duplicate version", s)
			}
			seen[s.Version] = true
		}
		if !page.HasMore {
			break
		}
		cursor = page.NextCursor
	}
	if len(seen) != 107 {
		t.Fatal("recent-100 truncation remains", len(seen))
	}
	families := map[string]bool{}
	expectedFamilies := map[string]int{id: 107}
	for i := 0; i < 103; i++ {
		expectedFamilies[fmt.Sprintf("project.family-%03d", i)] = 1
	}
	// The published registry is authoritative for current builtins. Verify the
	// complete family identity/count projection, rather than freezing how many
	// unrelated methods existed when this pagination fixture was first written.
	for _, builtin := range BuiltinSkills() {
		expectedFamilies[builtin.ID]++
	}
	cursor = ""
	for {
		page, e := f.a.Repo.AuthorSkillCatalog(ctx, f.scope, "", "", cursor, 19)
		if e != nil {
			t.Fatal(e)
		}
		for _, s := range page.Sources {
			if families[s.ID] {
				t.Fatal("duplicate family")
			}
			families[s.ID] = true
			if expectedFamilies[s.ID] == 0 || s.AvailableVersions != expectedFamilies[s.ID] {
				t.Fatal("family identity or exact version count changed", s, expectedFamilies[s.ID])
			}
		}
		if !page.HasMore {
			break
		}
		cursor = page.NextCursor
	}
	if len(families) != len(expectedFamilies) {
		t.Fatal("family page omitted stored or builtin family", len(families), len(expectedFamilies))
	}
	for family := range expectedFamilies {
		if !families[family] {
			t.Fatal("family page omitted exact stored or builtin identity", family)
		}
	}
	for _, v := range []string{"1.0.000", "1.0.002", "1.0.106"} {
		s, e := f.a.Repo.AuthorSkillVersion(ctx, f.scope, id, v)
		if e != nil || !reflect.DeepEqual(s, want[v]) {
			t.Fatal(s, e)
		}
		if _, e = f.a.Repo.Skill(ctx, f.scope.WorkspaceID, f.scope.ProjectID, id+"@"+v); e == nil {
			t.Fatal("author GET loosened invocation guard", v)
		}
	}
	page, e := f.a.Repo.AuthorSkillCatalog(ctx, f.scope, "", "旧稿 1.0.000", "", 50)
	if e != nil || len(page.Sources) != 1 || page.Sources[0].AvailableVersions != 107 {
		t.Fatal("search count concealed other versions", page, e)
	}
	if _, e = f.a.Repo.AuthorSkillVersion(ctx, f.scope, id, "missing"); e != pgx.ErrNoRows {
		t.Fatal("missing exact version fell back", e)
	}
	if !bytes.Equal(before, catalogState(t, f)) || f.calls.Load() != 0 {
		t.Fatal("catalog mutated state/called provider")
	}
}

func TestAuthorSkillCatalogHTTPExactRecoveryPermissionsAndCursorScope(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	old := catalogSave(t, f, "project.old-draft", "1.0.0", "draft")
	for i := 0; i < 101; i++ {
		catalogSave(t, f, fmt.Sprintf("project.new-%03d", i), "1.0.0", "draft")
	}
	other, err := f.s.CreateProject(ctx, f.p, "隔离目录", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	base := "/skills/catalog?projectId=" + f.project.ID
	exact := "/skills/version?projectId=" + f.project.ID + "&skillId=" + old.ID + "&version=" + old.Version
	before := catalogState(t, f)
	call := func(path string, status int) []byte {
		t.Helper()
		w := f.http("GET", path, nil)
		if w.Code != status {
			t.Fatalf("GET %s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	var first AuthorSkillCatalogPage
	raw := call(base+"&limit=5", 200)
	if e := json.Unmarshal(raw, &first); e != nil || !first.HasMore {
		t.Fatal(first, e)
	}
	var saved Skill
	exactRaw := call(exact, 200)
	if e := json.Unmarshal(exactRaw, &saved); e != nil || !reflect.DeepEqual(saved, old) {
		t.Fatal(saved, e)
	}
	for _, q := range []string{"&limit=0", "&limit=51", "&limit=abc", "&cursor=%25", "&skillId=" + old.ID + "&cursor=" + url.QueryEscape(first.NextCursor), "&q=changed&cursor=" + url.QueryEscape(first.NextCursor)} {
		call(base+q, 400)
	}
	for _, missing := range []string{exact + "x", "/skills/version?projectId=" + f.project.ID + "&skillId=" + old.ID} {
		status := 404
		if strings.HasSuffix(missing, old.ID) {
			status = 400
		}
		call(missing, status)
	}
	call("/skills/version?projectId="+other.ID+"&skillId="+old.ID+"&version="+old.Version, 404)
	call("/skills/catalog?projectId="+other.ID+"&cursor="+url.QueryEscape(first.NextCursor), 400)
	// Keep current read rights after downgrade, but no author mutation rights.
	if _, e := f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	call(exact, 200)
	if w := f.http("POST", "/skills", skillBody{ProjectID: f.project.ID, Skill: old}); w.Code != 403 {
		t.Fatal("viewer acquired author rights", w.Code, w.Body.String())
	}
	if !bytes.Equal(before, catalogState(t, f)) || f.calls.Load() != 0 {
		t.Fatal("catalog/exact retrieval wrote business state")
	}
	if dir := os.Getenv("ORAFO_AUTHOR_CATALOG_WIRE"); dir != "" {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		for name, b := range map[string][]byte{"catalog-page.json": raw, "exact-old-draft.json": exactRaw} {
			if e := os.WriteFile(filepath.Join(dir, name), b, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	call(exact, 401)
	if _, e := f.a.Repo.AuthorSkillVersion(ctx, f.scope, old.ID, old.Version); e == nil {
		t.Fatal("direct repo read ignored revocation")
	}
	// Cursor content is data only; no alternate workspace is authorized by it.
	var cur authorSkillCursor
	b, _ := base64.RawURLEncoding.DecodeString(first.NextCursor)
	_ = json.Unmarshal(b, &cur)
	cur.WorkspaceID = domain.ID()
	if _, _, e := authorSkillPageInput(f.scope, "", "", base64.RawURLEncoding.EncodeToString(marshal(cur)), 20); e == nil {
		t.Fatal("cross-workspace cursor accepted")
	}
}

func TestAuthorSkillCatalogFreshSessionAfterRead(t *testing.T) {
	f := newPromptFixture(t)
	old := catalogSave(t, f, "project.original-session", "1.0.0", "draft")
	n := 0
	f.svc.SetStoryOutlineReauthenticate(func(r *http.Request, edit bool) (string, string, error) {
		n++
		if edit {
			t.Fatal("read requested write authority")
		}
		if n == 2 {
			return "", "", &RuntimeError{"UNAUTHORIZED", "expired after read"}
		}
		return f.p.WorkspaceID, f.p.UserID, nil
	})
	w := f.http("GET", "/skills/version?projectId="+f.project.ID+"&skillId="+old.ID+"&version="+old.Version, nil)
	if w.Code != 401 || strings.Contains(w.Body.String(), old.Instructions) {
		t.Fatal("expired identity received original draft", w.Code, w.Body.String())
	}
}
