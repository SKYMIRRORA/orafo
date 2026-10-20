package harness

import (
	"context"
	"fmt"
	"testing"
)

func TestMethodInstallPGPaginationKeepsEarlyVersionsAndAllInstalls(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	s := methodFixtureSkill(t, f)
	early := methodEnabled(t, f, s)
	// Bulk fixtures preserve real table shape while avoiding 200 irrelevant
	// authoring validations. Every page is read through the actual repository.
	for n := 0; n < 205; n++ {
		copy := s
		copy.ID = fmt.Sprintf("project.paging-%03d", n)
		copy.Title = fmt.Sprintf("分页方法 %03d", n)
		if _, e := f.s.Pool.Exec(ctx, `INSERT INTO runtime_skill_versions(id,version,workspace_id,project_id,actor_id,status,definition,validation) VALUES($1,$2,$3,$4,$5,'published',$6,'{}')`, copy.ID, copy.Version, f.p.WorkspaceID, f.project.ID, f.p.UserID, marshal(copy)); e != nil {
			t.Fatal(e)
		}
		if _, e := f.s.Pool.Exec(ctx, `INSERT INTO runtime_skill_installs(id,workspace_id,project_id,source_namespace,skill_id,selected_version,status,created_by,updated_by) VALUES($1,$2,$3,'project',$4,$5,'disabled',$6,$6)`, fmt.Sprintf("paging-install-%03d", n), f.p.WorkspaceID, f.project.ID, copy.ID, copy.Version, f.p.UserID); e != nil {
			t.Fatal(e)
		}
	}
	for n := 1; n <= 105; n++ {
		copy := s
		copy.Version = fmt.Sprintf("1.1.%d", n)
		if _, e := f.s.Pool.Exec(ctx, `INSERT INTO runtime_skill_versions(id,version,workspace_id,project_id,actor_id,status,definition,validation) VALUES($1,$2,$3,$4,$5,'published',$6,'{}')`, copy.ID, copy.Version, f.p.WorkspaceID, f.project.ID, f.p.UserID, marshal(copy)); e != nil {
			t.Fatal(e)
		}
	}
	seen := map[string]bool{}
	cursor := ""
	for {
		page, next, e := f.a.Repo.MethodInstallPage(ctx, f.scope, f.a.Gateway, cursor, "")
		if e != nil || len(page) > 50 {
			t.Fatal(e, len(page))
		}
		for _, v := range page {
			if seen[v.Install.ID] {
				t.Fatal("duplicate page identity")
			}
			seen[v.Install.ID] = true
		}
		if next == "" {
			break
		}
		if next == cursor {
			t.Fatal("cursor stuck")
		}
		cursor = next
	}
	if len(seen) != 206 || !seen[early.InstallID] {
		t.Fatal("installation truncated", len(seen))
	}
	versions := map[string]bool{}
	cursor = ""
	for {
		page, e := f.a.Repo.MethodSourcePage(ctx, f.scope, s.ID, cursor)
		if e != nil || len(page.Versions) > 50 {
			t.Fatal(e, len(page.Versions))
		}
		for _, v := range page.Versions {
			if versions[v.Version] {
				t.Fatal("duplicate version")
			}
			versions[v.Version] = true
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if len(versions) != 106 || !versions[s.Version] {
		t.Fatal("early published version unavailable", len(versions))
	}
	catalog := map[string]bool{}
	cursor = ""
	for {
		page, e := f.a.Repo.MethodSourcePage(ctx, f.scope, "", cursor)
		if e != nil {
			t.Fatal(e)
		}
		for _, v := range page.Sources {
			if catalog[v.ID] {
				t.Fatal("duplicate source")
			}
			catalog[v.ID] = true
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	expectedCatalog := map[string]bool{s.ID: true}
	for n := 0; n < 205; n++ {
		expectedCatalog[fmt.Sprintf("project.paging-%03d", n)] = true
	}
	for _, builtin := range BuiltinSkills() {
		expectedCatalog[builtin.ID] = true
	}
	if len(catalog) != len(expectedCatalog) {
		t.Fatal("source catalogue truncated", len(catalog), len(expectedCatalog))
	}
	for id := range expectedCatalog {
		if !catalog[id] {
			t.Fatal("source catalogue omitted expected identity", id)
		}
	}
	one, next, e := f.a.Repo.MethodInstallPage(ctx, f.scope, f.a.Gateway, "", "project.paging-204")
	if e != nil || len(one) != 1 || next != "" || one[0].Install.SkillID != "project.paging-204" {
		t.Fatal(one, next, e)
	}
	preview, e := f.a.Repo.MethodInstallPreview(ctx, f.scope, "install.select_version", early.InstallID, methodRef(s), f.a.Gateway)
	if e != nil || !preview.Ready {
		t.Fatal("earliest explicit version cannot be reselected", preview, e)
	}
	if f.calls.Load() != 0 {
		t.Fatal("pagination called provider")
	}
}
